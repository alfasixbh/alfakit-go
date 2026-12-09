package alfakit

import (
	"encoding/json"
	"net/http"
	"net/url"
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
// Both act on the form the token and `component` name (see schemaTarget) and authorise like
// the page or modal that shows it; options also serve a table's filters form
// (`{owner}.filters`, see filterOptions).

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

// schemaTarget is the form a schema request names: the scope it is built in (operation,
// record, user; without the browser's state) and how to build it for a scope.
type schemaTarget struct {
	scope *Scope
	build func(s *Scope) *Form
}

// schemaTarget finds the form a request's token and `component` name, as PHP's
// ResolvesSchemas does, after the checks of the page or modal that shows it:
//
//   - `form` (or none): the create or edit page's form, or the dashboard's filters form
//     (`action:filter` when the filters are in a slide-over);
//   - `action:{owner}.{name}`: an action's modal form (`action:table.edit`,
//     `action:relationManager:tags.attach`, `action:create`), found as running the action
//     finds it, with the request's `record`, `records` and `bulk`; hidden, unauthorised or
//     disabled actions are refused (403);
//   - `action:field:{schema}::{key}.{name}`: the modal form of an action on the field at
//     `key` of the schema `{schema}` (itself one of the above), built with the owning form's
//     state (`ownerState`); a hidden field is not found, a disabled one refused.
//
// input is the request's body, or its query string.
func (p *Panel) schemaTarget(r *web.Request, input map[string]any) (*schemaTarget, *web.Response) {
	token, _ := input["token"].(string)
	component, _ := input["component"].(string)
	if c, _, fail := p.openContext(r, token); fail != nil {
		return nil, fail
	} else if c.Page == pageDashboard {
		return p.dashboardFiltersTarget(r, component)
	}
	if reference, ok := strings.CutPrefix(component, "action:"); ok {
		return p.schemaActionTarget(r, token, reference, input)
	}
	return p.schemaPageTarget(r, token, component)
}

// dashboardFiltersTarget is the dashboard's filters form: inline (`form`) or in the filter
// action's slide-over (`action:filter`).
func (p *Panel) dashboardFiltersTarget(r *web.Request, component string) (*schemaTarget, *web.Response) {
	board := p.dashboard
	if board == nil || board.filtersForm == nil || p.users.current(r) == nil {
		return nil, web.Abortf(http.StatusNotFound, "Schema [%s] not found.", component)
	}
	inline := board.filtersLayout == FiltersAsForm && (component == "" || component == "form")
	slideOver := board.filtersLayout == FiltersAsAction && (component == "action:filter" || component == "action:page.filter")
	if !inline && !slideOver {
		return nil, web.Abortf(http.StatusNotFound, "Schema [%s] not found.", component)
	}
	return &schemaTarget{scope: p.Scope(p.visit(r)).WithOperation(OperationCreate), build: board.filtersForm}, nil
}

// schemaPageTarget is the create or edit page's form the token names.
func (p *Panel) schemaPageTarget(r *web.Request, token, component string) (*schemaTarget, *web.Response) {
	c, _, fail := p.openContext(r, token)
	if fail != nil {
		return nil, fail
	}
	if component == "" {
		component = "form"
	}
	if component != "form" {
		return nil, web.Abortf(http.StatusNotFound, "Schema [%s] not found.", component)
	}
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return nil, fail
	}
	scope := req.scope
	switch c.Page {
	case "create":
		scope = scope.WithOperation(OperationCreate)
		if !Can(req.resource, AbilityCreate, scope) {
			return nil, web.Abort(http.StatusForbidden)
		}
	case "edit":
		record, fail := findRecord(r, req.resource, c.Record)
		if fail != nil {
			return nil, fail
		}
		scope = scope.WithOperation(OperationEdit).WithRecord(record)
		if !Can(req.resource, AbilityUpdate, scope) {
			return nil, web.Abort(http.StatusForbidden)
		}
	default:
		return nil, web.Abortf(http.StatusNotFound, "Schema [%s] not found.", component)
	}
	return &schemaTarget{scope: scope, build: req.resource.Form}, nil
}

// schemaActionTarget is the modal form of the action `action:{reference}` names.
func (p *Panel) schemaActionTarget(r *web.Request, token, reference string, input map[string]any) (*schemaTarget, *web.Response) {
	owner, name := "page", reference
	if dot := strings.LastIndexByte(reference, '.'); dot >= 0 {
		owner, name = reference[:dot], reference[dot+1:]
	}
	notFound := web.Abortf(http.StatusNotFound, "Schema [action:%s] not found.", reference)
	if name == "" {
		return nil, web.Abortf(http.StatusBadRequest, "Missing action name.")
	}
	if field, ok := strings.CutPrefix(owner, "field:"); ok {
		return p.schemaFieldActionTarget(r, token, field, name, input)
	}
	if strings.HasPrefix(owner, "widget:") {
		return nil, notFound
	}
	c, _, fail := p.openContext(r, token)
	if fail != nil {
		return nil, fail
	}
	if p.users.current(r) == nil {
		return nil, web.Abort(http.StatusUnauthorized)
	}
	params := paramsFrom(input)
	params.component, params.action = owner, name
	found, fail := p.locate(r, c, params)
	if fail != nil {
		return nil, fail
	}
	action := found.chain[len(found.chain)-1]
	context := action.contextFor(found.context.WithArguments(action.arguments))
	if !action.IsVisible(context) || !action.IsAuthorized(context) || action.IsDisabled(context) || !ancestorsAllow(found.chain, context) {
		return nil, web.Abort(http.StatusForbidden)
	}
	return actionFormTarget(action, context, notFound)
}

// schemaFieldActionTarget is the modal form of the action `name` on the field `{schema}::{key}`.
func (p *Panel) schemaFieldActionTarget(r *web.Request, token, reference, name string, input map[string]any) (*schemaTarget, *web.Response) {
	found, fail := p.fieldAction(r, token, reference, name, input, stateInput(input["ownerState"]))
	if fail != nil {
		return nil, fail
	}
	chain, context := found.chain, found.context
	action := chain[len(chain)-1]
	if !action.IsVisible(context) || !action.IsAuthorized(context) || action.IsDisabled(context) || !ancestorsAllow(chain, context) {
		return nil, web.Abort(http.StatusForbidden)
	}
	return actionFormTarget(action, context, web.Abortf(http.StatusNotFound, "Schema [action:field:%s.%s] not found.", reference, name))
}

// fieldAction finds the action `name` (a path, for actions nested in its modal) on the field
// `{schema}::{key}` (PHP resolveFieldAction): the schema is a page form or an action's
// modal form (resolved with the request's record and selection), built with the owning
// form's state (`state` when the action runs or opens, `ownerState` on the schema
// endpoints); a hidden field is not found, a disabled one refused.
func (p *Panel) fieldAction(r *web.Request, token, reference, name string, input, ownerState map[string]any) (*located, *web.Response) {
	if name == "" {
		return nil, web.Abortf(http.StatusBadRequest, "Missing action name.")
	}
	at := strings.LastIndex(reference, "::")
	if at <= 0 || at+2 >= len(reference) || strings.HasPrefix(reference, "field:") {
		return nil, web.Abortf(http.StatusBadRequest, "Malformed field reference.")
	}
	schemaName, key := reference[:at], reference[at+2:]
	owner, fail := p.schemaTarget(r, Map{"token": token, "component": schemaName, "record": input["record"], "records": input["records"], "bulk": input["bulk"], "arguments": input["arguments"]})
	if fail != nil {
		return nil, fail
	}
	scope, form := owner.forState(ownerState)
	var field Field
	for _, candidate := range form.Fields(scope) {
		if candidate.StatePath() == key {
			field = candidate
			break
		}
	}
	if field == nil {
		return nil, web.Abortf(http.StatusNotFound, "Field not found.")
	}
	var chain []*Action
	if actioned, ok := field.(fieldActioned); ok {
		chain = FindAction(actioned.fieldActions(), name)
	}
	if chain == nil {
		return nil, web.Abortf(http.StatusNotFound, "Action [%s] not found on the field.", name)
	}
	// A disabled field's actions are shown disabled and never run.
	if isDisabled(field, scope) {
		return nil, web.Abort(http.StatusForbidden)
	}
	action := chain[len(chain)-1]
	context := action.contextFor(NewActionContext(scope).WithRecord(scope.Record).WithArguments(action.arguments))
	return &located{chain: chain, context: context, ownerForm: form}, nil
}

// actionFormTarget is an action's modal form, built for a scope's state.
func actionFormTarget(action *Action, context *ActionContext, notFound *web.Response) (*schemaTarget, *web.Response) {
	if action.resolveForm(context) == nil {
		return nil, notFound
	}
	scope := context.Scope
	if context.Record != nil {
		scope = scope.WithRecord(context.Record)
	}
	return &schemaTarget{scope: scope, build: func(s *Scope) *Form {
		copied := *context
		copied.Scope = s
		if form := action.resolveForm(&copied); form != nil {
			return form
		}
		return NewForm()
	}}, nil
}

// stateInput is form state sent with a request: an object in a JSON body, or JSON in a
// query string (which would drop nulls and empty arrays).
func stateInput(value any) map[string]any {
	if text, ok := value.(string); ok {
		var decoded map[string]any
		_ = json.Unmarshal([]byte(text), &decoded)
		return decoded
	}
	state, _ := value.(map[string]any)
	return state
}

// forState builds the form for the sent state: read-only and disabled fields (and fields the
// browser does not have yet) keep the server's value.
func (t *schemaTarget) forState(sent map[string]any) (*Scope, *Form) {
	if sent == nil {
		sent = map[string]any{}
	}
	draft := t.scope.WithState(sent)
	s := t.scope.WithState(t.build(draft).ClientState(sent, draft))
	return s, t.build(s)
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
	input := map[string]any{}
	for key, value := range raw {
		var decoded any
		if json.Unmarshal(value, &decoded) == nil {
			input[key] = decoded
		}
	}
	target, fail := p.schemaTarget(r, input)
	if fail != nil {
		return fail
	}
	scope, form := target.forState(body.State)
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
			// Conditions may depend on what the callbacks set: build the form again, keeping
			// what they set (read-only fields included), as PHP applies the client state once.
			scope = target.scope.WithState(state)
			form = target.build(scope)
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
	component := query.Get("component")
	if owner, ok := strings.CutSuffix(component, ".filters"); ok {
		return p.filterOptions(r, query.Get("token"), owner, query)
	}
	input := parseQuery(r.URL.RawQuery)
	input["component"] = component
	target, fail := p.schemaTarget(r, input)
	if fail != nil {
		return fail
	}
	scope, form := target.forState(sent)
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

// filterOptions answers `schema/options` for a table's filters form (`table.filters`,
// `relationManager:{name}.filters`; PHP resolves the table's getFiltersSchema()): the
// options of a searchable select filter at `path` (`{filter}.value` or `{filter}.values`)
// that match `search`, or the labels of `values`. The filter must be visible.
func (p *Panel) filterOptions(r *web.Request, token, owner string, query url.Values) *web.Response {
	table, source, scope, fail := p.filterTable(r, token, owner)
	if fail != nil {
		return fail
	}
	name, field, _ := strings.Cut(query.Get("path"), ".")
	var filter *SelectFilter
	for _, candidate := range table.visibleFilters(scope) {
		if candidate.filterShared().name == name {
			filter, _ = candidate.(*SelectFilter)
		}
	}
	if filter == nil || field != filter.field() {
		return web.Abortf(http.StatusNotFound, "Select field not found.")
	}
	c, err := table.context(r, scope, source)
	if err != nil {
		return web.Fail(err)
	}
	options := filter.allOptions(c)

	var keys []string
	asked := query.Has("values")
	keys = append(keys, query["values"]...)
	type indexed struct {
		index int
		value string
	}
	var numbered []indexed
	for key, sent := range query {
		if match := valuesKey.FindStringSubmatch(key); match != nil {
			asked = true
			index, _ := strconv.Atoi(match[1])
			for _, value := range sent {
				numbered = append(numbered, indexed{index, value})
			}
		}
	}
	if asked {
		sort.SliceStable(numbered, func(i, j int) bool { return numbered[i].index < numbered[j].index })
		for _, value := range numbered {
			keys = append(keys, value.value)
		}
		labels := Map{}
		for _, key := range keys {
			for _, option := range options {
				if phpString(option.Value) == key {
					labels[key] = option.Label
				}
			}
		}
		return web.JSON(Map{"labels": labels})
	}

	search := strings.ToLower(strings.TrimSpace(query.Get("search")))
	found := []Map{}
	for _, option := range options {
		if search == "" || strings.Contains(strings.ToLower(option.Label), search) {
			found = append(found, Map{"value": phpString(option.Value), "label": option.Label})
		}
	}
	return web.JSON(Map{"options": found})
}

// filterTable is the table whose filters form `owner.filters` names: a resource's list
// (`table`) or a relation manager on the parent's edit page (`relationManager:{name}`), with
// the page's checks.
func (p *Panel) filterTable(r *web.Request, token, owner string) (*Table, DataSource, *Scope, *web.Response) {
	if owner == "table" {
		req, table, fail := p.resolveTable(r, tableRequest{Token: token, Component: "table"})
		if fail != nil {
			return nil, nil, nil, fail
		}
		return table, req.resource.Source(), req.scope, nil
	}
	if !strings.HasPrefix(owner, relationManagerPrefix) {
		return nil, nil, nil, web.Abortf(http.StatusNotFound, "Schema [%s.filters] not found.", owner)
	}
	c, _, fail := p.openContext(r, token)
	if fail != nil {
		return nil, nil, nil, fail
	}
	manager, owned, scope, fail := p.managerOf(r, c, owner)
	if fail != nil {
		return nil, nil, nil, fail
	}
	return manager.buildTable(scope).ActionOwner(owned), owned.Source, scope, nil
}
