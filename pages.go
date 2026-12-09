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
	user, ok := p.user(r)
	if !ok {
		return nil, web.Abort(http.StatusUnauthorized)
	}
	resource := p.FindResource(slug)
	if resource == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	scope := NewScope(p.id, user).WithSource(resource.Source())
	scope.Request = r
	return &pageRequest{user: user, resource: resource, scope: scope}, nil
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

func (p *Panel) dashboard(*web.Request) *web.Response {
	if len(p.resources) == 0 {
		return web.Abort(http.StatusNotFound)
	}
	return web.Redirect(p.URL(p.resources[0].Slug()))
}

func (p *Panel) editURL(resource Resource, record *Record) string {
	return p.URL(resource.Slug() + "/" + record.KeyString() + "/edit")
}

// tableFor is the resource's table for a scope, with the panel's defaults: labels, row
// links to the edit page, Edit and Delete as row actions when the resource sets none, and
// the resource as the owner of its actions.
func (p *Panel) tableFor(resource Resource, s *Scope) *Table {
	table := resource.Table(s)
	if table.modelLabel == "" {
		table.ModelLabel(resource.ModelLabel())
	}
	if table.pluralModelLabel == "" {
		table.PluralModelLabel(PluralModelLabelOf(resource))
	}
	if table.recordURL == nil && Can(resource, AbilityUpdate, s) {
		table.RecordURL(func(r *Record) string { return p.editURL(resource, r) })
	}
	if len(table.recordActions) == 0 {
		table.recordActions = []ActionItem{NewEditAction(), NewDeleteAction()}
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

	table := p.tableFor(resource, scope)
	block, err := table.Load(r, resource.Source(), TableStateFrom(r.URL.Query()), scope)
	if err != nil {
		return web.Fail(err)
	}
	block["key"], block["component"] = "table", "table"

	actions := ActionSchemas(headerActionsOf(resource, "list", scope), NewActionContext(scope).WithOwner(table.actionOwner))

	token, err := PageContext{Panel: p.id, Resource: resource.Slug(), Page: "list", User: req.user.KeyString()}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	title := upperFirst(PluralModelLabelOf(resource))

	return p.render(scope, Map{
		"class":         resource.Slug() + "/list",
		"layout":        "app",
		"title":         title,
		"heading":       title,
		"breadcrumbs":   []Map{{"label": title, "url": p.URL(resource.Slug())}, {"label": "List"}},
		"headerActions": actions,
		"content":       []Map{block},
		"token":         token,
	})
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

	form := resource.Form(scope)
	listURL := p.URL(resource.Slug())
	block := form.Block(scope, form.DefaultState(scope), formActions("create", "Create", listURL))
	token, err := PageContext{Panel: p.id, Resource: resource.Slug(), Page: "create", User: req.user.KeyString()}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	title := "Create " + resource.ModelLabel()

	page := Map{
		"class":       resource.Slug() + "/create",
		"layout":      "app",
		"title":       title,
		"heading":     title,
		"breadcrumbs": []Map{{"label": upperFirst(PluralModelLabelOf(resource)), "url": listURL}, {"label": "Create"}},
		"content":     []Map{block},
		"token":       token,
	}
	if actions := ActionSchemas(headerActionsOf(resource, "create", scope), NewActionContext(scope).WithOwner(p.resourceOwner(resource, nil))); len(actions) > 0 {
		page["headerActions"] = actions
	}
	return p.render(scope, page)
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

	form := resource.Form(scope)
	listURL := p.URL(resource.Slug())
	block := form.Block(scope, form.StateOf(record, scope), formActions("save", "Save changes", listURL))
	token, err := PageContext{Panel: p.id, Resource: resource.Slug(), Page: "edit", Record: record.Key, User: req.user.KeyString()}.Seal(r)
	if err != nil {
		return web.Fail(err)
	}
	name := RecordTitle(resource, record)
	title := "Edit " + name

	page := Map{
		"class":       resource.Slug() + "/edit",
		"layout":      "app",
		"title":       title,
		"heading":     title,
		"breadcrumbs": []Map{{"label": upperFirst(PluralModelLabelOf(resource)), "url": listURL}, {"label": name}, {"label": "Edit"}},
		"content":     []Map{block},
		"token":       token,
		"record":      record.Key,
	}
	context := NewActionContext(scope).WithOwner(p.resourceOwner(resource, record.Key)).WithRecord(record)
	if actions := ActionSchemas(headerActionsOf(resource, "edit", scope), context); len(actions) > 0 {
		page["headerActions"] = actions
	}
	return p.render(scope, page)
}

// formActions are a form page's submit and cancel buttons.
func formActions(name, label, cancelURL string) []Map {
	return []Map{
		{"type": "Action", "name": name, "label": label, "color": "primary", "variant": "button", "hasAction": true, "keyBindings": []string{"mod+s"}},
		{"type": "Action", "name": "cancel", "label": "Cancel", "color": "gray", "variant": "button", "url": cancelURL},
	}
}

// render answers with the panel page, or with the first error met while building it.
func (p *Panel) render(s *Scope, page Map) *web.Response {
	if err := s.Err(); err != nil {
		return web.Fail(err)
	}
	return inertia.Render(pageComponent, inertia.Props{"page": page})
}
