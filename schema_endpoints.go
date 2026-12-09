package alfakit

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.laravel.com/web"
)

// The endpoints of live forms (PHP: SchemaController's refresh and options):
//
//   - `POST _alfakit/schema/refresh` `{token, component, state, path, old}`: runs the
//     afterStateUpdated callbacks of the field at `path` with the browser's state, builds
//     the form again for the new state and answers with the whole form (components, state,
//     columns). Fingerprints are not computed, so the browser replaces the whole form.
//   - `GET _alfakit/schema/options` `?token&component&path&search` (or `values[n]`, or an
//     icon picker's `set` and `page`; `state` is the form's state as JSON): options of a
//     searchable select, labels of chosen values, or a page of icons.
//
// Both act on the create or edit page the token names and authorise like the page.

// refreshRequest is the body of `POST _alfakit/schema/refresh`.
type refreshRequest struct {
	Token     string         `json:"token"`
	Component string         `json:"component"`
	State     map[string]any `json:"state"`
	Path      string         `json:"path"`
	Old       any            `json:"old"`
	// HasOld is whether the body has `old` (an explicit null is not a missing `old`).
	HasOld bool `json:"-"`
}

// schemaPageForm is the scope and form of the page a token names, for the browser's state.
func (p *Panel) schemaPageForm(r *web.Request, token, component string, sent map[string]any) (Resource, *Scope, *Form, *web.Response) {
	c, _, fail := p.openContext(r, token)
	if fail != nil {
		return nil, nil, nil, fail
	}
	if component == "" {
		component = "form"
	}
	if component != "form" {
		return nil, nil, nil, web.Abortf(http.StatusNotFound, "Schema [%s] not found.", component)
	}
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return nil, nil, nil, fail
	}
	scope := req.scope
	switch c.Page {
	case "create":
		scope = scope.WithOperation(OperationCreate)
		if !Can(req.resource, AbilityCreate, scope) {
			return nil, nil, nil, web.Abort(http.StatusForbidden)
		}
	case "edit":
		record, fail := findRecord(r, req.resource, c.Record)
		if fail != nil {
			return nil, nil, nil, fail
		}
		scope = scope.WithOperation(OperationEdit).WithRecord(record)
		if !Can(req.resource, AbilityUpdate, scope) {
			return nil, nil, nil, web.Abort(http.StatusForbidden)
		}
	default:
		return nil, nil, nil, web.Abortf(http.StatusNotFound, "Schema [%s] not found.", component)
	}
	scope, form := buildForState(req.resource, scope, sent)
	return req.resource, scope, form, nil
}

// schemaActionForm is the modal form of the action `action:{owner}.{name}` names (PHP
// ResolvesSchemas), resolved as when it runs (the request's record, `records` and `bulk`), for
// the browser's state: a searchable select in an action's modal searches its options here.
// Field actions (`action:field:…`) are not served.
func (p *Panel) schemaActionForm(r *web.Request, component string, sent map[string]any) (*Scope, *Form, *web.Response) {
	params := paramsFrom(parseQuery(r.URL.RawQuery))
	params.component, params.action = "page", component
	if dot := strings.LastIndexByte(component, '.'); dot >= 0 {
		params.component, params.action = component[:dot], component[dot+1:]
	}
	if strings.HasPrefix(params.component, "field:") || strings.HasPrefix(params.component, "widget:") {
		return nil, nil, web.Abortf(http.StatusNotFound, "Schema [action:%s] not found.", component)
	}
	c, _, fail := p.openContext(r, params.token)
	if fail != nil {
		return nil, nil, fail
	}
	if p.users.current(r) == nil {
		return nil, nil, web.Abort(http.StatusUnauthorized)
	}
	found, fail := p.locate(r, c, params)
	if fail != nil {
		return nil, nil, fail
	}
	action := found.chain[len(found.chain)-1]
	context := action.contextFor(found.context.WithArguments(action.arguments))
	// As when it runs: hidden, unauthorised or disabled actions expose neither their form
	// nor its options.
	if !action.IsVisible(context) || !action.IsAuthorized(context) || action.IsDisabled(context) || !ancestorsAllow(found.chain, context) {
		return nil, nil, web.Abort(http.StatusForbidden)
	}
	form := action.resolveForm(context)
	if form == nil {
		return nil, nil, web.Abortf(http.StatusNotFound, "Schema [action:%s] not found.", component)
	}
	scope := context.Scope
	if context.Record != nil {
		scope = scope.WithRecord(context.Record)
	}
	if sent == nil {
		sent = map[string]any{}
	}
	return scope.WithState(sent), form, nil
}

// buildForState builds the form for the sent state: read-only and disabled fields (and
// fields the browser does not have yet) keep the server's value.
func buildForState(resource Resource, s *Scope, sent map[string]any) (*Scope, *Form) {
	if sent == nil {
		sent = map[string]any{}
	}
	draft := s.WithState(sent)
	s = s.WithState(resource.Form(draft).ClientState(sent, draft))
	return s, resource.Form(s)
}

// refresh is `POST _alfakit/schema/refresh`.
func (p *Panel) refresh(r *web.Request) *web.Response {
	raw, err := r.JSON[map[string]json.RawMessage]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	var body refreshRequest
	if encoded, err := json.Marshal(raw); err != nil || json.Unmarshal(encoded, &body) != nil {
		return web.Abort(http.StatusBadRequest)
	}
	_, body.HasOld = raw["old"]
	resource, scope, form, fail := p.schemaPageForm(r, body.Token, body.Component, body.State)
	if fail != nil {
		return fail
	}
	if body.Path != "" {
		field := form.FieldAt(body.Path, scope)
		if field != nil && !isDisabled(field, scope) && !isReadOnly(field, scope) {
			old := body.Old
			if !body.HasOld {
				old, _ = lookup(form.ServerState(scope), body.Path)
			}
			state, _ := cloneState(scope.State).(map[string]any)
			if state == nil {
				state = map[string]any{}
			}
			if updated, ok := field.(fieldState); ok {
				updated.afterStateUpdated(newStateUpdate(state, scope, body.Path, old))
			}
			// Conditions may depend on what the callbacks set: build the form again.
			scope, form = buildForState(resource, scope, state)
		}
	}
	if err := scope.Err(); err != nil {
		return web.Fail(err)
	}
	return web.JSON(form.Payload(scope))
}

var valuesKey = regexp.MustCompile(`^values\[(\d*)\]$`)

// schemaOptions is `GET _alfakit/schema/options`.
func (p *Panel) schemaOptions(r *web.Request) *web.Response {
	query := r.URL.Query()
	var sent map[string]any
	if text := query.Get("state"); text != "" {
		_ = json.Unmarshal([]byte(text), &sent)
	}
	var (
		scope *Scope
		form  *Form
		fail  *web.Response
	)
	if owner, ok := strings.CutPrefix(query.Get("component"), "action:"); ok {
		scope, form, fail = p.schemaActionForm(r, owner, sent)
	} else {
		_, scope, form, fail = p.schemaPageForm(r, query.Get("token"), query.Get("component"), sent)
	}
	if fail != nil {
		return fail
	}
	path := query.Get("path")
	field := form.FieldAt(path, scope)
	fieldScope := scope
	if field != nil && field.StatePath() != path {
		field, fieldScope, _ = ItemFieldAt(field, path, scope)
	}

	if picker, ok := field.(*IconPicker); ok {
		page, _ := strconv.Atoi(query.Get("page"))
		return web.JSON(picker.SearchIcons(query.Get("search"), query.Get("set"), max(page, 1)))
	}
	sel, ok := field.(*Select)
	if !ok {
		return web.Abortf(http.StatusNotFound, "Select field not found.")
	}

	type indexed struct {
		index int
		value any
	}
	var values []indexed
	asked := query.Has("values")
	for key, sent := range query {
		if match := valuesKey.FindStringSubmatch(key); match != nil {
			asked = true
			index, _ := strconv.Atoi(match[1])
			for _, value := range sent {
				values = append(values, indexed{index, value})
			}
		}
	}
	if asked {
		sort.SliceStable(values, func(i, j int) bool { return values[i].index < values[j].index })
		keys := make([]any, 0, len(values)+len(query["values"]))
		for _, value := range query["values"] {
			keys = append(keys, value)
		}
		for _, value := range values {
			keys = append(keys, value.value)
		}
		labels := sel.OptionLabels(keys, fieldScope)
		if err := fieldScope.Err(); err != nil {
			return web.Fail(err)
		}
		return web.JSON(Map{"labels": labels})
	}

	if isDisabled(sel, fieldScope) {
		return web.Abort(http.StatusForbidden)
	}
	options := []Map{}
	for _, option := range sel.SearchOptions(query.Get("search"), fieldScope) {
		options = append(options, Map{"value": keyString(option.Value), "label": option.Label})
	}
	if err := fieldScope.Err(); err != nil {
		return web.Fail(err)
	}
	return web.JSON(Map{"options": options})
}
