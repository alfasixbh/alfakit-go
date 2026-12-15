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

// owner is the nested resource as the owner of its actions: its pages under the parent
// record, its records (the parent's related records only) and its authorisation.
// pageRecord is the key of the page's own record, or nil.
func (n *nested) owner(pageRecord any) *ActionOwner {
	owner := &ActionOwner{
		ModelLabel:       n.resource.ModelLabel(),
		PluralModelLabel: PluralModelLabelOf(n.resource),
		Source:           n.source,
		Form:             n.resource.Form,
		Can:              func(ability Ability, s *Scope) bool { return Can(n.resource, ability, s) },
		PageRecord:       pageRecord,
		URL: func(page string, record *Record) string {
			switch {
			case page == "index":
				return n.base
			case page == "create":
				return n.base + "/create"
			case page == "edit" && record != nil:
				return n.editURL(record)
			}
			return ""
		},
	}
	if titled, ok := n.resource.(RecordTitled); ok {
		owner.RecordTitleAttribute = titled.RecordTitleAttribute()
	}
	return owner
}

// table is the resource's table with the nested pages' defaults: row links and Edit to the
// nested edit page, Delete, and the nested resource as the owner of its actions.
func (n *nested) table(s *Scope) *Table {
	table := n.resource.Table(s)
	if table.modelLabel == "" {
		table.ModelLabel(n.resource.ModelLabel())
	}
	if table.pluralModelLabel == "" {
		table.PluralModelLabel(PluralModelLabelOf(n.resource))
	}
	if table.recordURL == nil && Can(n.resource, AbilityUpdate, s) {
		table.RecordURL(n.editURL)
	}
	if len(table.recordActions) == 0 {
		table.recordActions = []ActionItem{NewEditAction(), NewDeleteAction()}
	}
	if table.actionOwner == nil {
		table.actionOwner = n.owner(nil)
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
	block, err := table.Load(r, n.source, ParseTableState(r.URL.RawQuery, table.identifier), scope)
	if err != nil {
		return web.Fail(err)
	}
	block["key"], block["component"] = "table", "table"

	actions := ActionSchemas(headerActionsOf(n.resource, "list", scope), NewActionContext(scope).WithOwner(table.actionOwner))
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
	block = wizardForm(n.resource, block, scope)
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
	block = wizardForm(n.resource, block, scope)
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

// nestedForm runs a nested create or edit page's form button (`create`, `save`).
func (p *Panel) nestedForm(r *web.Request, c PageContext, params actionParams) *web.Response {
	n, fail := p.fromContext(r, c)
	if fail != nil {
		return fail
	}
	data := params.data
	if c.Page == "create" {
		scope := n.scope(p, r).WithOperation(OperationCreate).WithState(data)
		if !Can(n.resource, AbilityCreate, scope) {
			return web.Abort(http.StatusForbidden)
		}
		values, invalid, files, err := n.resource.Form(scope).ValidateForSave(r, data, scope)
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
		if err := files.Commit(r); err != nil {
			return web.Fail(err)
		}
		notify(r, params.action, scope.T("forms.actions.created"))
		return web.Redirect(n.base + "/" + keyString(key) + "/edit")
	}

	record, fail := n.find(r, c.Record)
	if fail != nil {
		return fail
	}
	scope := n.scope(p, r).WithOperation(OperationEdit).WithRecord(record).WithState(data)
	if !Can(n.resource, AbilityUpdate, scope) {
		return web.Abort(http.StatusForbidden)
	}
	values, invalid, files, err := n.resource.Form(scope).ValidateForSave(r, data, scope)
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
	if err := files.Commit(r); err != nil {
		return web.Fail(err)
	}
	notify(r, params.action, scope.T("forms.actions.saved"))
	return web.Redirect(n.editURL(record))
}
