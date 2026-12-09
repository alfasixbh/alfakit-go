package alfakit

import (
	"net/http"

	"go.laravel.com/web"
)

// Nested resources: a resource whose records belong to another resource's record, managed at
// `/posts/{post}/comments` (list), `…/create` and `…/{record}/edit`. The parent comes from
// the URL on pages and from the token on the endpoints; the records are read and written
// through the parent's related source, so a record of another parent is not found.

// ParentResource is where a nested resource sits: the parent resource's slug and the
// has-many relationship (declared on the parent's source) that holds this resource's
// records.
type ParentResource struct {
	Resource     string
	Relationship string
}

// NestedResource is a resource nested under another resource's records
// (`/posts/{post}/comments`). It has no top-level pages and no navigation item.
type NestedResource interface {
	Parent() ParentResource
}

// isNested reports whether a resource is nested under another.
func isNested(resource Resource) bool {
	_, nested := resource.(NestedResource)
	return nested
}

// nested is a nested resource under one parent record.
type nested struct {
	user         PanelUser
	root         *Scope // the request's panel scope (language, formatting)
	parent       Resource
	parentRecord *Record
	resource     Resource
	source       DataSource
	// base is the list's URL: `/admin/posts/1/comments`.
	base string
}

func (n *nested) editURL(record *Record) string { return n.base + "/" + record.KeyString() + "/edit" }

// scope is a scope of the nested resource for the request, its options from its source.
func (n *nested) scope(*Panel, *web.Request) *Scope {
	return n.root.WithSource(n.source)
}

// breadcrumbs are the parent's list, the parent record and this resource's list.
func (n *nested) breadcrumbs(p *Panel) []Map {
	return []Map{
		{"label": upperFirst(PluralModelLabelOf(n.parent)), "url": p.URL(n.parent.Slug())},
		{"label": RecordTitle(n.parent, n.parentRecord), "url": p.editURL(n.parent, n.parentRecord)},
		{"label": upperFirst(PluralModelLabelOf(n.resource)), "url": n.base},
	}
}

// token is the page's context token, naming the parent record.
func (n *nested) token(p *Panel, r *web.Request, page string, record any) (string, error) {
	return PageContext{
		Panel: p.id, Resource: n.resource.Slug(), Page: page, Record: record, User: n.user.KeyString(),
		Parent: []any{n.parent.Slug(), n.parentRecord.Key},
	}.Seal(r)
}

// table is the resource's table with the nested pages' defaults: row links and Edit to the
// nested edit page, Delete.
func (n *nested) table(s *Scope) *Table {
	table := n.resource.Table(s)
	if table.modelLabel == "" {
		table.ModelLabel(n.resource.ModelLabel())
	}
	if table.pluralModelLabel == "" {
		table.PluralModelLabel(PluralModelLabelOf(n.resource))
	}
	canUpdate := Can(n.resource, AbilityUpdate, s)
	if table.recordURL == nil && canUpdate {
		table.RecordURL(n.editURL)
	}
	if len(table.recordActions) == 0 {
		if canUpdate {
			table.recordActions = append(table.recordActions, NewEditAction(n.editURL).Label(s.T("actions.edit.label")))
		}
		if Can(n.resource, AbilityDelete, s) {
			table.recordActions = append(table.recordActions, NewDeleteAction().Label(s.T("actions.delete.label")))
		}
	}
	return table
}

// resolveNested is the nested resource child under parent's record key: 404 when the
// parent record or the nesting does not exist, 403 when the user may not view the parent.
func (p *Panel) resolveNested(r *web.Request, parentSlug string, parentKey any, childSlug string) (*nested, *web.Response) {
	v := p.visit(r)
	if v.User == nil {
		return nil, web.Abort(http.StatusUnauthorized)
	}
	user, root := *v.User, p.Scope(v)
	resource := p.FindResource(childSlug)
	nesting, ok := resource.(NestedResource)
	if !ok || nesting.Parent().Resource != parentSlug {
		return nil, web.Abort(http.StatusNotFound)
	}
	parent := p.FindResource(parentSlug)
	if parent == nil || isNested(parent) {
		return nil, web.Abort(http.StatusNotFound)
	}
	parentRecord, fail := findRecord(r, parent, parentKey)
	if fail != nil {
		return nil, fail
	}
	scope := root.WithRecord(parentRecord)
	if !Can(parent, AbilityView, scope) {
		return nil, web.Abort(http.StatusForbidden)
	}
	var source DataSource
	if relating, ok := parent.Source().(RelatingSource); ok {
		source = relating.Related(nesting.Parent().Relationship, parentRecord.Key)
	}
	if source == nil {
		// A nesting through an undeclared relationship is a programming error.
		return nil, web.Abort(http.StatusInternalServerError)
	}
	base := p.URL(parent.Slug() + "/" + parentRecord.KeyString() + "/" + resource.Slug())
	return &nested{user: user, root: root, parent: parent, parentRecord: parentRecord, resource: resource, source: source, base: base}, nil
}

// findNested is one of the parent's records by key, or a 404.
func (n *nested) find(r *web.Request, key any) (*Record, *web.Response) {
	if keyString(key) == "" {
		return nil, web.Abort(http.StatusNotFound)
	}
	record, err := n.source.Find(r, key, nil)
	if err != nil {
		return nil, web.Fail(err)
	}
	if record == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	return record, nil
}

func (p *Panel) fromPath(r *web.Request) (*nested, *web.Response) {
	return p.resolveNested(r, r.PathValue("resource"), r.PathValue("record"), r.PathValue("child"))
}

// nestedList is `GET /{parent}/{key}/{child}`: the parent record's child records.
func (p *Panel) nestedList(r *web.Request) *web.Response {
	n, fail := p.fromPath(r)
	if fail != nil {
		return fail
	}
	scope := n.scope(p, r)
	if !Can(n.resource, AbilityViewAny, scope) {
		return web.Abort(http.StatusForbidden)
	}
	table := n.table(scope)
	block, err := table.Load(r, n.source, TableStateFrom(r.URL.Query()), scope)
	if err != nil {
		return web.Fail(err)
	}
	block["key"], block["component"] = "table", "table"

	headerActions := table.headerActions
	if len(headerActions) == 0 && Can(n.resource, AbilityCreate, scope) {
		headerActions = []*Action{NewCreateAction(n.resource.ModelLabel(), n.base+"/create").Label(scope.T("actions.create.label", "label", n.resource.ModelLabel()))}
	}
	actions := []Map{}
	for _, action := range headerActions {
		if action.IsVisible(nil, scope) {
			actions = append(actions, action.ToSchema(nil, scope))
		}
	}
	token, err := n.token(p, r, "list", nil)
	if err != nil {
		return web.Fail(err)
	}
	title := upperFirst(PluralModelLabelOf(n.resource))
	return p.render(scope, Map{
		"class":         n.parent.Slug() + "/" + n.resource.Slug() + "/list",
		"layout":        "app",
		"title":         title,
		"heading":       title,
		"breadcrumbs":   append(n.breadcrumbs(p), Map{"label": scope.T("panel.resources.list")}),
		"headerActions": actions,
		"content":       []Map{block},
		"token":         token,
	})
}

// nestedCreate is `GET /{parent}/{key}/{child}/create`.
func (p *Panel) nestedCreate(r *web.Request) *web.Response {
	n, fail := p.fromPath(r)
	if fail != nil {
		return fail
	}
	scope := n.scope(p, r).WithOperation(OperationCreate)
	if !Can(n.resource, AbilityCreate, scope) {
		return web.Abort(http.StatusForbidden)
	}
	form := n.resource.Form(scope)
	block := form.Block(scope, form.DefaultState(scope), formActions(scope, "create", scope.T("forms.actions.create"), n.base))
	token, err := n.token(p, r, "create", nil)
	if err != nil {
		return web.Fail(err)
	}
	title := scope.T("panel.resources.create.title", "label", n.resource.ModelLabel())
	return p.render(scope, Map{
		"class":       n.parent.Slug() + "/" + n.resource.Slug() + "/create",
		"layout":      "app",
		"title":       title,
		"heading":     title,
		"breadcrumbs": append(n.breadcrumbs(p), Map{"label": scope.T("panel.resources.create.breadcrumb")}),
		"content":     []Map{block},
		"token":       token,
	})
}

// nestedEdit is `GET /{parent}/{key}/{child}/{record}/edit`: 404 for a record of another
// parent.
func (p *Panel) nestedEdit(r *web.Request) *web.Response {
	n, fail := p.fromPath(r)
	if fail != nil {
		return fail
	}
	record, fail := n.find(r, r.PathValue("childRecord"))
	if fail != nil {
		return fail
	}
	scope := n.scope(p, r).WithOperation(OperationEdit).WithRecord(record)
	if !Can(n.resource, AbilityUpdate, scope) {
		return web.Abort(http.StatusForbidden)
	}
	form := n.resource.Form(scope)
	block := form.Block(scope, form.StateOf(record, scope), formActions(scope, "save", scope.T("forms.actions.save"), n.base))
	token, err := n.token(p, r, "edit", record.Key)
	if err != nil {
		return web.Fail(err)
	}
	name := RecordTitle(n.resource, record)
	title := scope.T("panel.resources.edit.title", "label", name)
	return p.render(scope, Map{
		"class":       n.parent.Slug() + "/" + n.resource.Slug() + "/edit",
		"layout":      "app",
		"title":       title,
		"heading":     title,
		"breadcrumbs": append(n.breadcrumbs(p), Map{"label": name}, Map{"label": scope.T("panel.resources.edit.breadcrumb")}),
		"content":     []Map{block},
		"token":       token,
		"record":      record.Key,
	})
}

// fromContext is the nesting a token names: `[parent slug, parent key]`.
func (p *Panel) fromContext(r *web.Request, c PageContext) (*nested, *web.Response) {
	if len(c.Parent) != 2 {
		return nil, web.Abort(http.StatusBadRequest)
	}
	slug, ok := c.Parent[0].(string)
	if !ok {
		return nil, web.Abort(http.StatusBadRequest)
	}
	return p.resolveNested(r, slug, c.Parent[1], c.Resource)
}

// nestedAction is `POST _alfakit/actions` on a nested resource's page.
func (p *Panel) nestedAction(r *web.Request, c PageContext, body actionRequest) *web.Response {
	n, fail := p.fromContext(r, c)
	if fail != nil {
		return fail
	}
	data := body.Data
	if data == nil {
		data = map[string]any{}
	}
	switch {
	case c.Page == "create" && body.Action == "create":
		scope := n.scope(p, r).WithOperation(OperationCreate).WithState(data)
		if !Can(n.resource, AbilityCreate, scope) {
			return web.Abort(http.StatusForbidden)
		}
		values, invalid, err := n.resource.Form(scope).Validate(r, data, scope)
		if err == nil {
			err = scope.Err()
		}
		if err != nil {
			return web.Fail(err)
		}
		if len(invalid) > 0 {
			return web.InvalidErrors(invalid)
		}
		key, err := n.source.Create(r, values)
		if err != nil {
			return web.Fail(err)
		}
		notify(r, body.Action, scope.T("forms.actions.created"))
		return web.Redirect(n.base + "/" + keyString(key) + "/edit")

	case c.Page == "edit" && body.Action == "save":
		record, fail := n.find(r, c.Record)
		if fail != nil {
			return fail
		}
		scope := n.scope(p, r).WithOperation(OperationEdit).WithRecord(record).WithState(data)
		if !Can(n.resource, AbilityUpdate, scope) {
			return web.Abort(http.StatusForbidden)
		}
		values, invalid, err := n.resource.Form(scope).Validate(r, data, scope)
		if err == nil {
			err = scope.Err()
		}
		if err != nil {
			return web.Fail(err)
		}
		if len(invalid) > 0 {
			return web.InvalidErrors(invalid)
		}
		if err := n.source.Update(r, record.Key, values); err != nil {
			return web.Fail(err)
		}
		notify(r, body.Action, scope.T("forms.actions.saved"))
		return web.Redirect(n.editURL(record))

	case c.Page == "list":
		if keyString(body.Record) == "" {
			return web.Abort(http.StatusBadRequest)
		}
		record, fail := n.find(r, body.Record)
		if fail != nil {
			return fail
		}
		scope := n.scope(p, r).WithRecord(record)
		action := n.table(scope).RecordAction(body.Action)
		switch {
		case action == nil:
			return web.Abort(http.StatusNotFound)
		case !action.IsVisible(record, scope):
			return web.Abort(http.StatusForbidden)
		case action.Handler() == nil:
			return web.Abort(http.StatusBadRequest)
		case action.Name() == "delete" && !Can(n.resource, AbilityDelete, scope):
			return web.Abort(http.StatusForbidden)
		}
		result, err := action.Handler()(&ActionCall{Scope: scope, Record: record, Data: data, Source: n.source, Request: r})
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

// nestedModal is `GET _alfakit/actions/modal` on a nested resource's list: a row action's
// confirmation.
func (p *Panel) nestedModal(r *web.Request, c PageContext) *web.Response {
	query := r.URL.Query()
	if c.Page != "list" || query.Get("record") == "" {
		return web.Abort(http.StatusNotFound)
	}
	n, fail := p.fromContext(r, c)
	if fail != nil {
		return fail
	}
	record, fail := n.find(r, query.Get("record"))
	if fail != nil {
		return fail
	}
	scope := n.scope(p, r).WithRecord(record)
	action := n.table(scope).RecordAction(query.Get("action"))
	if action == nil || !action.HasModal() {
		return web.Abort(http.StatusNotFound)
	}
	if !action.IsVisible(record, scope) {
		return web.Abort(http.StatusForbidden)
	}
	return web.JSON(action.ModalSchema(record, RecordTitle(n.resource, record)))
}
