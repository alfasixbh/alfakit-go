package alfakit

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// pageRequest is what every panel request resolves first: the user, the resource and its
// scope.
type pageRequest struct {
	user     PanelUser
	resource Resource
	scope    *Scope
}

func (p *Panel) resolve(r *web.Request, slug string) (*pageRequest, *web.Response) {
	visit := p.visit(r)
	if visit.User == nil {
		return nil, web.Abort(http.StatusUnauthorized)
	}
	resource := p.FindResource(slug)
	// Nested resources have no top-level pages: they are reached through their parent.
	if resource == nil || isNested(resource) {
		return nil, web.Abort(http.StatusNotFound)
	}
	scope := p.Scope(visit).WithSource(resource.Source())
	return &pageRequest{user: *visit.User, resource: resource, scope: scope}, nil
}

// findRecord reads a record by the key a URL or request names, or answers 404.
func findRecord(r *web.Request, resource Resource, key any) (*Record, *web.Response) {
	if keyString(key) == "" {
		return nil, web.Abort(http.StatusNotFound)
	}
	record, err := resource.Source().Find(r, key, nil)
	if err != nil {
		return nil, web.Fail(err)
	}
	if record == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	return record, nil
}

func (p *Panel) editURL(resource Resource, record *Record) string {
	return p.URL(resource.Slug() + "/" + record.KeyString() + "/edit")
}

func (p *Panel) viewURL(resource Resource, record *Record) string {
	return p.URL(resource.Slug() + "/" + record.KeyString())
}

// infolistOf is the resource's infolist for a scope, or nil when it has no view page.
func infolistOf(resource Resource, s *Scope) *Infolist {
	if infolisted, ok := resource.(Infolisted); ok {
		return infolisted.Infolist(s.WithOperation(OperationView))
	}
	return nil
}

// hasViewPage reports whether the resource has a view page (an infolist).
func hasViewPage(resource Resource) bool {
	_, ok := resource.(Infolisted)
	return ok
}

// canView reports whether the resource has a view page the scope's user may open for the
// scope's record (PHP: `hasPage('view') && canView($record)`).
func canView(resource Resource, s *Scope) bool {
	return infolistOf(resource, s) != nil && Can(resource, AbilityView, s.WithOperation(OperationView))
}

// headerActionsFor are a resource page's header actions: the resource's own
// (HeaderActioned), else "New …" on the list, View (when the resource has a view page) and
// Delete on the edit page, as PHP's generated edit page, and Edit on the view page.
func (p *Panel) headerActionsFor(resource Resource, page string, s *Scope) []ActionItem {
	if _, ok := resource.(HeaderActioned); ok {
		return headerActionsOf(resource, page, s)
	}
	switch page {
	case "edit":
		if hasViewPage(resource) {
			return []ActionItem{NewViewAction(), NewDeleteAction()}
		}
		return []ActionItem{NewDeleteAction()}
	case "view":
		return []ActionItem{NewEditAction()}
	}
	return headerActionsOf(resource, page, s)
}

// tableFor is the resource's table for a scope, with the panel's defaults: labels, row
// links to the edit (or view) page, View (with a view page), Edit and Delete as row actions
// when the resource sets none, and the resource as the owner of its actions.
func (p *Panel) tableFor(resource Resource, s *Scope) *Table {
	table := resource.Table(s)
	if table.modelLabel == "" {
		table.ModelLabel(resource.ModelLabel())
	}
	if table.pluralModelLabel == "" {
		table.PluralModelLabel(PluralModelLabelOf(resource))
	}
	canUpdate := Can(resource, AbilityUpdate, s)
	// The reorder endpoint refuses a user who may not update (403): don't offer the button.
	table.reorderDenied = !canUpdate
	viewable := canView(resource, s)
	switch {
	case table.recordURL != nil:
	case canUpdate:
		table.RecordURL(func(r *Record) string { return p.editURL(resource, r) })
	case viewable:
		table.RecordURL(func(r *Record) string { return p.viewURL(resource, r) })
	}
	if len(table.recordActions) == 0 {
		if hasViewPage(resource) {
			table.recordActions = append(table.recordActions, NewViewAction())
		}
		table.recordActions = append(table.recordActions, NewEditAction(), NewDeleteAction())
	}
	if table.actionOwner == nil {
		table.actionOwner = p.resourceOwner(resource, nil)
	}
	return table
}

func (p *Panel) list(r *web.Request) *web.Response {
	req, fail := p.resolve(r, r.PathValue("resource"))
	if fail != nil {
		return fail
	}
	resource, scope := req.resource, req.scope
	if !Can(resource, AbilityViewAny, scope) {
		return web.Abort(http.StatusForbidden)
	}

	table := p.withColumnOrder(r, resource.Slug(), req.user, p.tableFor(resource, scope))
	block, err := table.Load(r, resource.Source(), p.tableState(r, resource.Slug(), req.user, table), scope)
	if err != nil {
		return web.Fail(err)
	}
	block["key"], block["component"] = "table", "table"

	actions := ActionSchemas(p.headerActionsFor(resource, "list", scope), NewActionContext(scope).WithOwner(table.actionOwner))

	token, err := PageContext{Panel: p.id, Resource: resource.Slug(), Page: "list", User: req.user.KeyString()}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	title := upperFirst(PluralModelLabelOf(resource))
	content, props, err := listWidgets(r, scope, resource, block)
	if err != nil {
		return web.Fail(err)
	}

	return p.renderWith(scope, Map{
		"class":         resource.Slug() + "/list",
		"layout":        "app",
		"title":         title,
		"heading":       title,
		"breadcrumbs":   []Map{{"label": title, "url": p.URL(resource.Slug())}, {"label": scope.T("panel.resources.list")}},
		"headerActions": actions,
		"content":       content,
		"token":         token,
	}, props)
}

func (p *Panel) create(r *web.Request) *web.Response {
	req, fail := p.resolve(r, r.PathValue("resource"))
	if fail != nil {
		return fail
	}
	resource := req.resource
	scope := req.scope.WithOperation(OperationCreate)
	if !Can(resource, AbilityCreate, scope) {
		return web.Abort(http.StatusForbidden)
	}

	// Conditions read the state (`VisibleWhen` on another field's value): build the form
	// again for the state it fills.
	state := resource.Form(scope).DefaultState(scope)
	scope = scope.WithState(state)
	form := resource.Form(scope)
	listURL := p.URL(resource.Slug())
	block := form.Block(scope, state, formActions(scope, "create", scope.T("forms.actions.create"), listURL))
	block = wizardForm(resource, block, scope)
	token, err := PageContext{Panel: p.id, Resource: resource.Slug(), Page: "create", User: req.user.KeyString()}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	title := scope.T("panel.resources.create.title", "label", resource.ModelLabel())

	return p.render(scope, withoutEmpty(Map{
		"class":         resource.Slug() + "/create",
		"layout":        "app",
		"title":         title,
		"heading":       title,
		"breadcrumbs":   []Map{{"label": upperFirst(PluralModelLabelOf(resource)), "url": listURL}, {"label": scope.T("panel.resources.create.breadcrumb")}},
		"headerActions": ActionSchemas(p.headerActionsFor(resource, "create", scope), NewActionContext(scope).WithOwner(p.resourceOwner(resource, nil))),
		"content":       []Map{block},
		"token":         token,
	}))
}

func (p *Panel) edit(r *web.Request) *web.Response {
	req, fail := p.resolve(r, r.PathValue("resource"))
	if fail != nil {
		return fail
	}
	resource := req.resource
	record, fail := findRecord(r, resource, r.PathValue("record"))
	if fail != nil {
		return fail
	}
	scope := req.scope.WithOperation(OperationEdit).WithRecord(record)
	if !Can(resource, AbilityUpdate, scope) {
		return web.Abort(http.StatusForbidden)
	}
	p.rememberRecent(r, req.user, resource, record, "edit")

	state := resource.Form(scope).StateOf(record, scope)
	scope = scope.WithState(state)
	form := resource.Form(scope)
	listURL := p.URL(resource.Slug())
	block := form.Block(scope, form.StateOf(record, scope), formActions(scope, "save", scope.T("forms.actions.save"), listURL))
	block = wizardForm(resource, block, scope)
	token, err := PageContext{Panel: p.id, Resource: resource.Slug(), Page: "edit", Record: record.Key, User: req.user.KeyString()}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	name := RecordTitle(resource, record)
	title := scope.T("panel.resources.edit.title", "label", name)
	crumb := Map{"label": name}
	if canView(resource, scope) {
		crumb["url"] = p.viewURL(resource, record)
	}
	headerActions := ActionSchemas(p.headerActionsFor(resource, "edit", scope), NewActionContext(scope).WithOwner(p.resourceOwner(resource, record.Key)).WithRecord(record))
	content, props, err := relationManagersBlock(r, resource, scope, record, []Map{block})
	if err != nil {
		return web.Fail(err)
	}

	return p.renderWith(scope, withoutEmpty(Map{
		"class":         resource.Slug() + "/edit",
		"layout":        "app",
		"title":         title,
		"heading":       title,
		"breadcrumbs":   []Map{{"label": upperFirst(PluralModelLabelOf(resource)), "url": listURL}, crumb, {"label": scope.T("panel.resources.edit.breadcrumb")}},
		"headerActions": headerActions,
		"content":       content,
		"token":         token,
		"record":        record.Key,
	}), props)
}

// view is a record's view page (`/{panel}/{slug}/{record}`): the resource's infolist, with
// Edit as a header action. Resources without an infolist have none (404).
func (p *Panel) view(r *web.Request) *web.Response {
	req, fail := p.resolve(r, r.PathValue("resource"))
	if fail != nil {
		return fail
	}
	resource := req.resource
	bare := req.scope.WithOperation(OperationView)
	infolist := infolistOf(resource, bare)
	if infolist == nil {
		return web.Abort(http.StatusNotFound)
	}
	key := r.PathValue("record")
	if key == "" {
		return web.Abort(http.StatusNotFound)
	}
	// The relationships the entries read (`author.name`) are loaded with the record.
	record, err := resource.Source().Find(r, key, infolist.Relations(bare))
	if err != nil {
		return web.Fail(err)
	}
	if record == nil {
		return web.Abort(http.StatusNotFound)
	}
	scope := bare.WithRecord(record)
	if !Can(resource, AbilityView, scope) {
		return web.Abort(http.StatusForbidden)
	}
	p.rememberRecent(r, req.user, resource, record, "view")
	if built := infolistOf(resource, scope); built != nil {
		infolist = built
	}

	headerActions := ActionSchemas(p.headerActionsFor(resource, "view", scope), NewActionContext(scope).WithOwner(p.resourceOwner(resource, record.Key)).WithRecord(record))
	token, err := PageContext{Panel: p.id, Resource: resource.Slug(), Page: "view", Record: record.Key, User: req.user.KeyString()}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	name := RecordTitle(resource, record)

	return p.render(scope, withoutEmpty(Map{
		"class":         resource.Slug() + "/view",
		"layout":        "app",
		"title":         name,
		"heading":       name,
		"breadcrumbs":   []Map{{"label": upperFirst(PluralModelLabelOf(resource)), "url": p.URL(resource.Slug())}, {"label": name}},
		"headerActions": headerActions,
		"content":       []Map{infolist.Block(scope)},
		"token":         token,
		"record":        record.Key,
	}))
}

// withoutEmpty drops a page's empty header actions, as PHP's page props leave them out.
func withoutEmpty(page Map) Map {
	if actions, ok := page["headerActions"].([]Map); ok && len(actions) == 0 {
		delete(page, "headerActions")
	}
	return page
}

// formActions are a form page's submit and cancel buttons.
func formActions(s *Scope, name, label, cancelURL string) []Map {
	return []Map{
		{"type": "Action", "name": name, "label": label, "color": "primary", "variant": "button", "hasAction": true, "keyBindings": []string{"mod+s"}},
		{"type": "Action", "name": "cancel", "label": s.T("forms.actions.cancel"), "color": "gray", "variant": "button", "url": cancelURL},
	}
}

// render answers with the panel page, or with the first error met while building it.
func (p *Panel) render(s *Scope, page Map) *web.Response {
	return p.renderWith(s, page, nil)
}

// renderWith renders a page with more props: deferred (`alfakitLazy`) or optional
// (`alfakitPoll`) ones.
func (p *Panel) renderWith(s *Scope, page Map, extra inertia.Props) *web.Response {
	if err := s.Err(); err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{"page": page}
	for name, prop := range extra {
		props[name] = prop
	}
	return inertia.Render(pageComponent, props)
}
