package alfakit

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// actionRequest is the body of `POST _alfakit/actions`.
type actionRequest struct {
	Token     string   `json:"token"`
	Action    string   `json:"action"`
	Component string   `json:"component"`
	Record    any      `json:"record"`
	Data      formData `json:"data"`
}

// formData is a form's state. A form without fields has PHP's empty array as its state,
// which the renderers send back as `[]`.
type formData map[string]any

func (d *formData) UnmarshalJSON(raw []byte) error {
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '[' {
		var list []any
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return err
		}
		if len(list) > 0 {
			return errors.New("alfakit: form data is a list")
		}
		*d = formData{}
		return nil
	}
	var values map[string]any
	if err := json.Unmarshal(raw, &values); err != nil {
		return err
	}
	*d = values
	return nil
}

// openContext checks the request's token for this panel and user.
// A guest's tokens are those of the guest pages (no user); a token issued to a user is
// refused to anyone else, guests included.
func (p *Panel) openContext(r *web.Request, token string) (PageContext, PanelUser, *web.Response) {
	var user PanelUser
	if current := p.users.current(r); current != nil {
		user = *current
	}
	c, err := OpenToken(r, token, p.id, user.KeyString())
	if err != nil {
		var refused *TokenError
		if errors.As(err, &refused) && refused.Message != "" {
			return c, user, web.Abortf(refused.Status, "%s", refused.Message)
		}
		if errors.As(err, &refused) {
			return c, user, web.Abort(refused.Status)
		}
		return c, user, web.Abort(http.StatusBadRequest)
	}
	return c, user, nil
}

// action is `POST _alfakit/actions`: runs a form's submit or a row action, as an Inertia
// visit (or a JSON request).
func (p *Panel) action(r *web.Request) *web.Response {
	body, err := r.JSON[actionRequest]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	c, user, fail := p.openContext(r, body.Token)
	if fail != nil {
		return fail
	}
	if body.Action == "" {
		return web.Abort(http.StatusBadRequest)
	}
	data := map[string]any(body.Data)
	if data == nil {
		data = map[string]any{}
	}
	switch {
	case isGuestPage(c.Page) || c.Page == pageProfile || c.Page == pageEmailVerification:
		return p.authAction(r, c.Page, body.Action, data)
	case p.users.current(r) == nil:
		return web.Abort(http.StatusUnauthorized)
	case strings.HasPrefix(c.Page, customPagePrefix):
		return p.pageAction(r, c, body.Action, data)
	case c.Page == pageDashboard:
		return p.dashboardAction(r, body.Action, data)
	case strings.HasPrefix(body.Component, relationManagerPrefix):
		return p.relationManagerAction(r, c, user, body)
	case c.Parent != nil:
		return p.nestedAction(r, c, body)
	case strings.HasPrefix(body.Component, "widget:"):
		// Actions inside widgets (table widget rows, a chart's empty state) are not served
		// yet: never run a resource's action for them.
		return web.Abort(http.StatusNotFound)
	}
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return fail
	}
	resource := req.resource

	switch {
	case c.Page == "create" && body.Action == "create":
		scope := req.scope.WithOperation(OperationCreate).WithState(data)
		if !Can(resource, AbilityCreate, scope) {
			return web.Abort(http.StatusForbidden)
		}
		values, invalid, err := resource.Form(scope).Validate(r, data, scope)
		if err == nil {
			err = scope.Err() // a relationship's options could not be loaded
		}
		if err != nil {
			return web.Fail(err)
		}
		if len(invalid) > 0 {
			return web.InvalidErrors(invalid)
		}
		key, err := resource.Source().Create(r, values)
		if err != nil {
			return web.Fail(err)
		}
		notify(r, body.Action, req.scope.T("forms.actions.created"))
		created := NewRecord(key, nil)
		if canView(resource, req.scope.WithRecord(created)) {
			return web.Redirect(p.viewURL(resource, created))
		}
		return web.Redirect(p.editURL(resource, created))

	case c.Page == "edit" && body.Action == "save":
		record, fail := findRecord(r, resource, c.Record)
		if fail != nil {
			return fail
		}
		scope := req.scope.WithOperation(OperationEdit).WithRecord(record).WithState(data)
		if !Can(resource, AbilityUpdate, scope) {
			return web.Abort(http.StatusForbidden)
		}
		values, invalid, err := resource.Form(scope).Validate(r, data, scope)
		if err == nil {
			err = scope.Err()
		}
		if err != nil {
			return web.Fail(err)
		}
		if len(invalid) > 0 {
			return web.InvalidErrors(invalid)
		}
		if err := resource.Source().Update(r, record.Key, values); err != nil {
			return web.Fail(err)
		}
		notify(r, body.Action, req.scope.T("forms.actions.saved"))
		return web.Redirect(p.editURL(resource, record))

	case c.Page == "list":
		// A row action names its record; the token only says which list it came from.
		if keyString(body.Record) == "" {
			return web.Abort(http.StatusBadRequest)
		}
		record, fail := findRecord(r, resource, body.Record)
		if fail != nil {
			return fail
		}
		scope := req.scope.WithRecord(record)
		action := p.tableFor(resource, scope).RecordAction(body.Action)
		switch {
		case action == nil:
			return web.Abort(http.StatusNotFound)
		case !action.IsVisible(record, scope):
			return web.Abort(http.StatusForbidden)
		case action.Handler() == nil:
			// A link: nothing to run.
			return web.Abort(http.StatusBadRequest)
		case action.Name() == "delete" && !Can(resource, AbilityDelete, scope):
			return web.Abort(http.StatusForbidden)
		}
		result, err := action.Handler()(&ActionCall{Scope: scope, Record: record, Data: data, Source: resource.Source(), Request: r})
		if err != nil {
			return web.Fail(err)
		}
		notify(r, body.Action, result.Notification)
		if result.Redirect != "" {
			return web.Redirect(result.Redirect)
		}
		return web.Back()
	}

	return web.Abort(http.StatusNotFound)
}

// notify flashes the toast and the action's result, which the next page carries in its
// `flash`.
func notify(r *web.Request, action, title string) {
	if title != "" {
		inertia.Flash(r, "alfakitNotifications", []Map{{
			"id": randomID(), "title": title, "status": "success", "icon": "circle-check",
			"iconColor": "success", "duration": 6000, "format": "alfakit",
		}})
	}
	inertia.Flash(r, "alfakitAction", Map{"name": action, "status": "success", "closeModal": true})
}

func randomID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// modal is `GET _alfakit/actions/modal`: the confirmation modal of a row action.
func (p *Panel) modal(r *web.Request) *web.Response {
	query := r.URL.Query()
	c, user, fail := p.openContext(r, query.Get("token"))
	if fail != nil {
		return fail
	}
	switch component := query.Get("component"); {
	case c.Page == pageDashboard:
		return p.dashboardModal(r)
	case strings.HasPrefix(component, relationManagerPrefix):
		return p.relationManagerModal(r, c, user)
	case c.Parent != nil:
		return p.nestedModal(r, c)
	case strings.HasPrefix(component, "widget:"):
		return web.Abort(http.StatusNotFound)
	}
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return fail
	}
	if c.Page != "list" || query.Get("record") == "" {
		return web.Abort(http.StatusNotFound)
	}
	record, fail := findRecord(r, req.resource, query.Get("record"))
	if fail != nil {
		return fail
	}
	scope := req.scope.WithRecord(record)
	action := p.tableFor(req.resource, scope).RecordAction(query.Get("action"))
	if action == nil || !action.HasModal() {
		return web.Abort(http.StatusNotFound)
	}
	if !action.IsVisible(record, scope) {
		return web.Abort(http.StatusForbidden)
	}
	return web.JSON(action.ModalSchema(record, RecordTitle(req.resource, record)))
}

// logout signs out and goes to the sign-in page.
func (p *Panel) logout(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(cmpOr(p.login(), "/")).WithStatus(http.StatusSeeOther)
}
