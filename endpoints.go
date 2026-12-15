package alfakit

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// The action endpoints (PHP `ActionController`):
//
//   - `POST _alfakit/actions` runs an action: page header actions, the create and edit
//     pages' form buttons, table header, record and bulk actions (`records` / `allRecords`),
//     nested modal actions (`parent>child`, with the parents' `mountedData`), with the modal
//     form's `data` and `arguments`. Inertia visits are redirected (with the result in the
//     next page's flash), JSON requests get `{result}` (or a 422);
//   - `GET|POST _alfakit/actions/modal` describes an action's modal;
//   - `GET _alfakit/actions/download/{id}` serves a file a handler sent, once.
//
// The context token says which page the request comes from; the request only names the
// component (`table`), the action path and the records, which are looked up again.

// downloadLifetime is how long a download link works.
const downloadLifetime = 5 * time.Minute

// actionParams are an action request's parameters, from a JSON body or a query string.
type actionParams struct {
	token       string
	component   string
	action      string
	record      any
	records     []any
	allRecords  bool
	bulk        bool
	data        map[string]any
	arguments   map[string]any
	mountedData []map[string]any
	password    *string
	// tableQuery is the table state "select all" sees: the page's (`tableQuery`), then the
	// request's own keys.
	tableQuery string
	// input is the whole request (a field action's `ownerState`).
	input map[string]any
}

// inputTruthy is Laravel's `$request->boolean()`: 1, "1", true, "true", "on", "yes".
func inputTruthy(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case float64:
		return v == 1
	case string:
		return v == "1" || v == "true" || v == "on" || v == "yes"
	}
	return false
}

func inputObject(value any) map[string]any {
	if object, ok := value.(map[string]any); ok {
		return object
	}
	return map[string]any{}
}

// inputScalar is a record key from the request: text or a number.
func inputScalar(value any) any {
	switch value.(type) {
	case string, float64:
		if keyString(value) != "" {
			return value
		}
	}
	return nil
}

// actionTableStateKeys are the table state a request may carry beside `tableQuery`.
var actionTableStateKeys = []string{"search", "sort", "direction", "page", "perPage"}

func paramsFrom(input map[string]any) actionParams {
	params := actionParams{
		data:       inputObject(input["data"]),
		arguments:  inputObject(input["arguments"]),
		record:     inputScalar(input["record"]),
		allRecords: inputTruthy(input["allRecords"]),
		input:      input,
	}
	params.token, _ = input["token"].(string)
	params.component, _ = input["component"].(string)
	params.action, _ = input["action"].(string)
	_, hasRecords := input["records"]
	params.bulk = inputTruthy(input["bulk"]) || hasRecords
	if records, ok := input["records"].([]any); ok {
		for _, key := range records {
			if key := inputScalar(key); key != nil {
				params.records = append(params.records, key)
			}
		}
	}
	if parents, ok := input["mountedData"].([]any); ok {
		for _, state := range parents {
			params.mountedData = append(params.mountedData, inputObject(state))
		}
	}
	if password, ok := input[PasswordConfirmationInput].(string); ok {
		params.password = &password
	}
	// "Select all" sees the table as the page shows it (filters included): `tableQuery`,
	// then the request's own keys, which win as the later ones.
	raw, _ := input["tableQuery"].(string)
	parts := []string{tableQuery(raw)}
	for _, key := range actionTableStateKeys {
		switch value := input[key].(type) {
		case string, float64:
			text, _ := textOf(value)
			parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(text))
		}
	}
	params.tableQuery = strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), "&")
	return params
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

// resourceOwner is a resource as the owner of its actions: labels, form, page URLs and
// authorisation. pageRecord is the key of the page's own record, or nil.
func (p *Panel) resourceOwner(resource Resource, pageRecord any) *ActionOwner {
	owner := &ActionOwner{
		ModelLabel:       resource.ModelLabel(),
		PluralModelLabel: PluralModelLabelOf(resource),
		Source:           resource.Source(),
		Form:             resource.Form,
		Can:              func(ability Ability, s *Scope) bool { return Can(resource, ability, s) },
		PageRecord:       pageRecord,
		URL: func(page string, record *Record) string {
			switch {
			case page == "index":
				return p.URL(resource.Slug())
			case page == "create":
				return p.URL(resource.Slug() + "/create")
			case page == "edit" && record != nil:
				return p.editURL(resource, record)
			case page == "view" && record != nil && hasViewPage(resource):
				return p.viewURL(resource, record)
			}
			return ""
		},
	}
	if titled, ok := resource.(RecordTitled); ok {
		owner.RecordTitleAttribute = titled.RecordTitleAttribute()
	}
	return owner
}

// located is the action a request names, the context it runs in, the selected records,
// and the list the root action came from (to find a `replaceMountedAction` sibling).
type located struct {
	chain    []*Action
	context  *ActionContext
	records  []*Record
	siblings []ActionItem
	// ownerForm is a field action's owning form, built for the browser's state.
	ownerForm *Form
}

func unresolved(action, component string) *web.Response {
	if component == "" {
		component = "page"
	}
	return web.Abortf(http.StatusNotFound, "Action [%s] could not be resolved for component [%s].", action, component)
}

// locate finds the action of a request on the token's page: a custom page's header
// actions, a relation manager's, a nested resource's or a resource's.
func (p *Panel) locate(r *web.Request, c PageContext, params actionParams) (*located, *web.Response) {
	if params.action == "" {
		return nil, web.Abortf(http.StatusBadRequest, "Missing action name.")
	}
	if reference, ok := strings.CutPrefix(params.component, "field:"); ok {
		// An action on a field (prefix, suffix or hint): found in the field's form.
		return p.fieldAction(r, params.token, reference, params.action, params.input, stateInput(params.input["state"]))
	}
	switch {
	case strings.HasPrefix(c.Page, customPagePrefix):
		return p.locatePageAction(r, c, params)
	case strings.HasPrefix(params.component, relationManagerPrefix):
		return p.locateManagerAction(r, c, params)
	case c.Parent != nil:
		n, fail := p.fromContext(r, c)
		if fail != nil {
			return nil, fail
		}
		return locateOwned(r, c, params, n.scope(p, r), ownedPages{
			source:  n.source,
			owner:   n.owner,
			table:   n.table,
			headers: func(page string, s *Scope) []ActionItem { return headerActionsOf(n.resource, page, s) },
		})
	}
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return nil, fail
	}
	resource := req.resource
	return locateOwned(r, c, params, req.scope, ownedPages{
		source:  resource.Source(),
		owner:   func(pageRecord any) *ActionOwner { return p.resourceOwner(resource, pageRecord) },
		table:   func(s *Scope) *Table { return p.tableFor(resource, s) },
		headers: func(page string, s *Scope) []ActionItem { return p.headerActionsFor(resource, page, s) },
	})
}

// ownedPages are what the actions of a resource's pages (or a nested resource's) are found
// in: its records, its actions' owner, its table and its pages' header actions.
type ownedPages struct {
	source  DataSource
	owner   func(pageRecord any) *ActionOwner
	table   func(s *Scope) *Table
	headers func(page string, s *Scope) []ActionItem
}

// locateOwned finds a page header action or a table action of a resource's pages.
func locateOwned(r *web.Request, c PageContext, params actionParams, scope *Scope, pages ownedPages) (*located, *web.Response) {
	switch c.Page {
	case "create":
		scope = scope.WithOperation(OperationCreate)
	case "edit":
		scope = scope.WithOperation(OperationEdit)
	case "view":
		scope = scope.WithOperation(OperationView)
	}
	var pageRecord *Record
	if keyString(c.Record) != "" {
		var fail *web.Response
		if pageRecord, fail = findIn(r, pages.source, c.Record); fail != nil {
			return nil, fail
		}
		scope = scope.WithRecord(pageRecord)
	}

	found := &located{}
	switch params.component {
	case "", "page":
		var key any
		if pageRecord != nil {
			key = pageRecord.Key
		}
		found.siblings = pages.headers(c.Page, scope)
		found.context = NewActionContext(scope).WithOwner(pages.owner(key)).WithRecord(pageRecord)
	case "table":
		if c.Page != "list" {
			return nil, unresolved(params.action, params.component)
		}
		table := pages.table(scope)
		var fail *web.Response
		if found, fail = locateInTable(r, table, pages.source, scope, params); fail != nil {
			return nil, fail
		}
	default:
		return nil, unresolved(params.action, params.component)
	}
	return found.find(params)
}

// locateInTable finds a header, record or bulk action of a table whose rows come from
// source (the records are always looked up there, never trusted from the request).
func locateInTable(r *web.Request, table *Table, source DataSource, scope *Scope, params actionParams) (*located, *web.Response) {
	found := &located{context: NewActionContext(scope).WithOwner(table.actionOwner)}
	switch {
	case params.bulk:
		if !table.IsSelectionEnabled(scope) {
			return nil, web.Abort(http.StatusForbidden)
		}
		state := ParseTableState(params.tableQuery, table.identifier)
		records, err := table.SelectedRecords(r, source, params.records, params.allRecords, state, scope)
		if refused, ok := tableErrorOf(err); ok {
			return nil, web.JSON(Map{"message": refused.Message}).WithStatus(refused.Status)
		}
		if err != nil {
			return nil, web.Fail(err)
		}
		found.siblings, found.records = table.bulkActions, records
	case params.record != nil:
		record, fail := findRow(r, table, source, params.record)
		if fail != nil {
			return nil, fail
		}
		found.siblings = table.recordActions
		found.context = found.context.WithRecord(record)
	default:
		found.siblings = table.headerActions
	}
	return found, nil
}

// find resolves the request's action path among the located siblings.
func (found *located) find(params actionParams) (*located, *web.Response) {
	found.chain = FindAction(found.siblings, params.action)
	if found.chain == nil || (params.component != "" && params.component != "page" && found.chain[0].IsBulk() != params.bulk) {
		return nil, unresolved(params.action, params.component)
	}
	return found, nil
}

// findIn reads a record by key from a source, or answers 404.
func findIn(r *web.Request, source DataSource, key any) (*Record, *web.Response) {
	if keyString(key) == "" {
		return nil, web.Abort(http.StatusNotFound)
	}
	record, err := source.Find(r, key, nil)
	if err != nil {
		return nil, web.Fail(err)
	}
	if record == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	return record, nil
}

// findRow reads a row by key among the records the table lists (its own constraints, trashed
// rows included), or answers 404.
func findRow(r *web.Request, table *Table, source DataSource, key any) (*Record, *web.Response) {
	if !isScalar(key) || keyString(key) == "" {
		return nil, web.Abort(http.StatusNotFound)
	}
	records, err := table.RecordsByKeys(r, source, []any{key})
	if err != nil {
		return nil, web.Fail(err)
	}
	if len(records) == 0 {
		return nil, web.Abort(http.StatusNotFound)
	}
	return records[0], nil
}

// wantsJSON reports whether the request wants JSON rather than an Inertia visit.
func wantsJSON(r *web.Request) bool {
	return r.Header.Get("X-Inertia") == "" && strings.Contains(r.Header.Get("Accept"), "json")
}

// action is `POST _alfakit/actions`.
func (p *Panel) action(r *web.Request) *web.Response {
	input, err := r.JSON[map[string]any]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	params := paramsFrom(input)
	c, user, fail := p.openContext(r, params.token)
	if fail != nil {
		return fail
	}
	switch {
	case isGuestPage(c.Page) || c.Page == pageProfile || c.Page == pageEmailVerification:
		return p.authAction(r, c.Page, params.action, params.data)
	case p.users.current(r) == nil:
		return web.Abort(http.StatusUnauthorized)
	case c.Page == pageDashboard:
		return p.dashboardAction(r, params.action, params.data)
	case strings.HasPrefix(params.component, "widget:"):
		// Actions inside widgets (table widget rows, a chart's empty state) are not served
		// yet: never run a resource's action for them.
		return web.Abort(http.StatusNotFound)
	}
	if params.component == "" || params.component == "page" {
		if (c.Page == "create" && params.action == "create") || (c.Page == "edit" && params.action == "save") {
			if c.Parent != nil {
				return p.nestedForm(r, c, params)
			}
			return p.pageForm(r, c, params)
		}
	}
	found, fail := p.locate(r, c, params)
	if fail != nil {
		return fail
	}
	action := found.chain[len(found.chain)-1]
	if action.IsLink(found.context) {
		return web.Abortf(http.StatusBadRequest, "The [%s] action opens a URL and cannot be executed.", action.Name())
	}

	notifications := &Notifications{}
	env := RunEnv{
		Request:       r,
		RateLimitKey:  p.id + "|" + c.Resource + "|" + c.Page + "|user:" + user.KeyString(),
		Notifications: notifications,
	}
	outcome, err := ExecuteAction(found.chain, found.context, RunRequest{
		Data: params.data, Arguments: params.arguments, Password: params.password,
		MountedData: params.mountedData, Records: found.records,
	}, env)
	if err != nil {
		return web.Fail(err)
	}
	if outcome.Status == RunInvalid {
		return web.InvalidErrors(outcome.Errors)
	}

	if found.ownerForm != nil {
		return p.fieldActionResponse(r, user, found, outcome, notifications)
	}
	if wantsJSON(r) {
		notifications.Flash(r)
		if outcome.Download != nil {
			return fileResponse(outcome.Download)
		}
		return web.JSON(Map{"result": outcome.Result})
	}

	download := ""
	if outcome.Download != nil {
		if download, err = p.storeDownload(r, user, outcome.Download); err != nil {
			return web.Fail(err)
		}
	}
	var replace Map
	if !outcome.RedirectsItself {
		replace = replacementOf(found, outcome)
	}
	notifications.Flash(r)
	inertia.Flash(r, "alfakitAction", outcome.ActionFlash(replace, download))
	if redirect := safeURL(outcome.Redirect); redirect != "" {
		return followRedirect(r, redirect)
	}
	return back(r, p.URL(""))
}

// back goes to the page the request came from when it is on this application's host,
// otherwise to fallback: a forged Referer cannot send the user elsewhere.
func back(r *web.Request, fallback string) *web.Response {
	for _, candidate := range []string{r.Header.Get("Referer"), previousURL(r)} {
		if sameHost(r, candidate) {
			return web.Redirect(candidate)
		}
	}
	return web.Redirect(fallback)
}

func previousURL(r *web.Request) string {
	if r.HasSession() {
		return r.Session().PreviousURL()
	}
	return ""
}

// sameHost reports whether a URL is a path on this application or an absolute URL on its
// host.
func sameHost(r *web.Request, location string) bool {
	if location == "" || strings.HasPrefix(location, "//") || strings.HasPrefix(location, `/\`) {
		return false
	}
	u, err := url.Parse(location)
	if err != nil {
		return false
	}
	if u.Scheme == "" && u.Host == "" {
		return strings.HasPrefix(location, "/")
	}
	return (u.Scheme == "http" || u.Scheme == "https") && strings.EqualFold(u.Host, r.Host)
}

// replacementOf is the `replaceMountedAction()` sibling that opens next, if the user may
// use it.
func replacementOf(found *located, outcome *RunOutcome) Map {
	if outcome.replace == nil {
		return nil
	}
	var path []string
	for _, parent := range found.chain[:len(found.chain)-1] {
		path = append(path, parent.name)
	}
	path = append(path, outcome.replace.name)
	chain := FindAction(found.siblings, strings.Join(path, PathSeparator))
	if chain == nil {
		return nil
	}
	next := chain[len(chain)-1]
	c := next.contextFor(found.context.WithArguments(outcome.replace.arguments))
	if !next.IsVisible(c) || !next.IsAuthorized(c) {
		return nil
	}
	var arguments any
	if len(outcome.replace.arguments) > 0 {
		arguments = outcome.replace.arguments
	}
	return Map{"name": outcome.replace.name, "arguments": arguments, "hasModal": next.HasModal(c)}
}

// fileResponse is a handler's file as a response.
func fileResponse(d *Download) *web.Response {
	contentType := d.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return web.Attachment(d.Name, bytes.NewReader(d.Body)).WithHeader("Content-Type", contentType)
}

// storedDownload is a handler's file kept for its one-time link.
type storedDownload struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Body  []byte `json:"body"`
}

// storeDownload keeps a handler's file in the cache for a few minutes and returns its
// one-time link.
func (p *Panel) storeDownload(r *web.Request, user PanelUser, d *Download) (string, error) {
	var id [20]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	key := hex.EncodeToString(id[:])
	stored := storedDownload{Owner: user.KeyString(), Name: d.Name, Type: d.ContentType, Body: d.Body}
	if err := cache.Put(r, "alfakit-download:"+key, stored, downloadLifetime); err != nil {
		return "", err
	}
	return p.URL("_alfakit/actions/download/"+key) + "?" + url.Values{"name": {d.Name}}.Encode(), nil
}

// download is `GET _alfakit/actions/download/{download}`: the file, once, to the user who
// ran the action.
func (p *Panel) download(r *web.Request) *web.Response {
	user := p.users.current(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}
	key := "alfakit-download:" + r.PathValue("download")
	stored, found, err := cache.Get[storedDownload](r, key)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	if stored.Owner != user.KeyString() {
		return web.Abort(http.StatusForbidden)
	}
	if err := cache.Forget(r, key); err != nil {
		return web.Fail(err)
	}
	return fileResponse(&Download{Name: stored.Name, ContentType: stored.Type, Body: stored.Body})
}

// modal is `GET|POST _alfakit/actions/modal`: an action's modal.
func (p *Panel) modal(r *web.Request) *web.Response {
	var input map[string]any
	if r.Method == http.MethodPost {
		body, err := r.JSON[map[string]any]()
		if err != nil {
			return web.Abort(http.StatusBadRequest)
		}
		input = body
	} else {
		input = parseQuery(r.URL.RawQuery)
	}
	params := paramsFrom(input)
	c, _, fail := p.openContext(r, params.token)
	if fail != nil {
		return fail
	}
	switch {
	case p.users.current(r) == nil:
		return web.Abort(http.StatusUnauthorized)
	case c.Page == pageDashboard:
		return p.dashboardModal(r)
	case strings.HasPrefix(params.component, "widget:"):
		return web.Abort(http.StatusNotFound)
	}
	found, fail := p.locate(r, c, params)
	if fail != nil {
		return fail
	}
	action := found.chain[len(found.chain)-1]
	arguments := map[string]any{}
	for key, value := range action.arguments {
		arguments[key] = value
	}
	for key, value := range params.arguments {
		arguments[key] = value
	}
	context := action.contextFor(found.context.WithArguments(arguments))
	// Shown-but-unauthorised actions never open, nor do actions inside one that can't.
	if !action.IsVisible(context) || !action.IsAuthorized(context) || !ancestorsAllow(found.chain, context) {
		return web.Abort(http.StatusForbidden)
	}
	modal, err := ActionModal(found.chain, context, r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(modal)
}

// pageForm runs the create and edit pages' form buttons (`create`, `save`).
func (p *Panel) pageForm(r *web.Request, c PageContext, params actionParams) *web.Response {
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return fail
	}
	resource, data := req.resource, params.data

	if c.Page == "create" {
		scope := req.scope.WithOperation(OperationCreate).WithState(data)
		if !Can(resource, AbilityCreate, scope) {
			return web.Abort(http.StatusForbidden)
		}
		values, invalid, files, err := resource.Form(scope).ValidateForSave(r, data, scope)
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
		if isConstraintViolation(err) {
			return constraintRefused(r, req.scope, params.action, err, p.URL(""))
		}
		if err != nil {
			return web.Fail(err)
		}
		if err := files.Commit(r); err != nil {
			return web.Fail(err)
		}
		notify(r, params.action, req.scope.T("forms.actions.created"))
		created := NewRecord(key, nil)
		if canView(resource, req.scope.WithRecord(created)) {
			return web.Redirect(p.viewURL(resource, created))
		}
		return web.Redirect(p.editURL(resource, created))
	}

	record, fail := findRecord(r, resource, c.Record)
	if fail != nil {
		return fail
	}
	scope := req.scope.WithOperation(OperationEdit).WithRecord(record).WithState(data)
	if !Can(resource, AbilityUpdate, scope) {
		return web.Abort(http.StatusForbidden)
	}
	values, invalid, files, err := resource.Form(scope).ValidateForSave(r, data, scope)
	if err == nil {
		err = scope.Err()
	}
	if err != nil {
		return web.Fail(err)
	}
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}
	if err := resource.Source().Update(r, record.Key, values); isConstraintViolation(err) {
		return constraintRefused(r, req.scope, params.action, err, p.URL(""))
	} else if err != nil {
		return web.Fail(err)
	}
	if err := files.Commit(r); err != nil {
		return web.Fail(err)
	}
	notify(r, params.action, req.scope.T("forms.actions.saved"))
	return web.Redirect(p.editURL(resource, record))
}

// constraintRefused answers a create or edit page's save the database refused for a
// constraint (a duplicate on a unique index, a NOT NULL column): a danger toast and the
// action halted, back on the page with the user's input kept, instead of a 500. The uploads
// stay temporary and the error is reported.
func constraintRefused(r *web.Request, s *Scope, action string, err error, fallback string) *web.Response {
	r.Report(err)
	FlashNotifications(r, constraintFailed(s))
	inertia.Flash(r, "alfakitAction", Map{"name": action, "status": string(RunHalted)})
	return back(r, fallback)
}

// notify flashes a success toast titled title (none for "") and the action's result, which
// the next page carries in its `flash`.
func notify(r *web.Request, action, title string) {
	if title != "" {
		FlashNotifications(r, NewNotification().Success().Title(title))
	}
	inertia.Flash(r, "alfakitAction", Map{"name": action, "status": "success", "closeModal": true})
}

// logout signs out and goes to the sign-in page.
func (p *Panel) logout(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(cmpOr(p.login(), "/")).WithStatus(http.StatusSeeOther)
}

// fieldActionResponse is how a field action answers (PHP HandlesFieldActions): JSON with its
// status, result, download link, redirect, the owning form and the notifications it sent,
// which the browser shows from here (there is no page visit to flash them to).
func (p *Panel) fieldActionResponse(r *web.Request, user PanelUser, found *located, outcome *RunOutcome, notifications *Notifications) *web.Response {
	if outcome.Status == RunHalted || outcome.Status == RunCancelled {
		return web.JSON(Map{"status": string(outcome.Status), "notifications": notifications.Take()})
	}
	var download any
	if outcome.Download != nil {
		stored, err := p.storeDownload(r, user, outcome.Download)
		if err != nil {
			return web.Fail(err)
		}
		download = stored
	}
	var redirect any
	if url := safeURL(outcome.Redirect); url != "" {
		redirect = url
	}
	scope := found.context.Scope
	return web.JSON(Map{
		"status":        "success",
		"result":        outcome.Result,
		"download":      download,
		"closeModal":    outcome.CloseModal,
		"redirect":      redirect,
		"form":          found.ownerForm.Payload(scope),
		"notifications": notifications.Take(),
	})
}
