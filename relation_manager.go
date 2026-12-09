package alfakit

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// Relation managers: the has-many and belongs-to-many records of a resource's record, in a
// table under its edit page, with their own create, edit, delete, attach and detach actions
// (in modals). The relationship is declared on the resource's [TableSource] (HasMany,
// BelongsToMany); the manager reads and writes it through [RelatingSource.Related], so every
// record it touches belongs to the parent:
//
//	func (Posts) Relations() []*alfakit.RelationManager {
//		return []*alfakit.RelationManager{alfakit.NewRelationManager("comments").ModelLabels("comment", "comments").
//			Form(func(*alfakit.Scope) *alfakit.Form { return alfakit.NewForm(alfakit.NewTextarea("body").Required()) }).
//			Table(func(*alfakit.Scope) *alfakit.Table {
//				return alfakit.NewTable(alfakit.NewTextColumn("body")).
//					HeaderActions(alfakit.NewRelationCreateAction("comment")).
//					RecordActions(alfakit.NewRelationEditAction(), alfakit.NewRelationDeleteAction())
//			})}
//	}

// English UI strings of relation managers (translatable later).
const (
	relationNew      = "New"
	relationCreate   = "Create"
	relationEdit     = "Edit"
	relationSave     = "Save"
	relationDelete   = "Delete"
	relationAttach   = "Attach"
	relationDetach   = "Detach"
	relationCancel   = "Cancel"
	relationCreated  = "Created"
	relationSaved    = "Saved"
	relationDeleted  = "Deleted"
	relationAttached = "Attached"
	relationDetached = "Detached"
)

// relationManagerPrefix starts the component of a relation manager: `relationManager:comments`.
const relationManagerPrefix = "relationManager:"

// RelationManaged is a resource with relation managers under its records' edit page.
type RelationManaged interface {
	Relations() []*RelationManager
}

// RelationManager is a table of a record's related records under its edit page.
// PHP: Resources\RelationManagers\RelationManager.
type RelationManager struct {
	relationship         string
	title                string
	modelLabel           string
	pluralModelLabel     string
	recordTitleAttribute string
	eager                bool
	form                 func(s *Scope) *Form
	table                func(s *Scope) *Table
}

// NewRelationManager is a manager of the relationship named relationship on the resource's
// source.
func NewRelationManager(relationship string) *RelationManager {
	return &RelationManager{relationship: relationship}
}

// Title is the tab and table heading (default: the relationship, as a label).
func (m *RelationManager) Title(title string) *RelationManager { m.title = title; return m }

// ModelLabels name one related record and several ("comment", "comments").
func (m *RelationManager) ModelLabels(singular, plural string) *RelationManager {
	m.modelLabel, m.pluralModelLabel = singular, plural
	return m
}

// RecordTitleAttribute names a related record in modal headings.
func (m *RelationManager) RecordTitleAttribute(attribute string) *RelationManager {
	m.recordTitleAttribute = attribute
	return m
}

// Lazy managers (the default) load right after the page.
func (m *RelationManager) Lazy(lazy bool) *RelationManager { m.eager = !lazy; return m }

// Form builds the create and edit modals' form per request.
func (m *RelationManager) Form(form func(s *Scope) *Form) *RelationManager { m.form = form; return m }

// Table builds the table per request; its header and record actions are the manager's.
func (m *RelationManager) Table(table func(s *Scope) *Table) *RelationManager {
	m.table = table
	return m
}

// Relationship is the relationship's name on the parent's source.
func (m *RelationManager) Relationship() string { return m.relationship }

// IsLazy reports whether the manager loads right after the page.
func (m *RelationManager) IsLazy() bool { return !m.eager }

// Component is the component the renderer and the endpoints name: `relationManager:comments`.
func (m *RelationManager) Component() string { return relationManagerPrefix + m.relationship }

// Identifier is the table's query-string prefix: `comments-relation-manager_page=2`.
func (m *RelationManager) Identifier() string { return m.relationship + "-relation-manager" }

// TitleText is the tab and table heading.
func (m *RelationManager) TitleText() string {
	if m.title != "" {
		return m.title
	}
	return LabelFromName(m.relationship, false)
}

// ModelLabel names one related record ("comment").
func (m *RelationManager) ModelLabel() string {
	if m.modelLabel != "" {
		return m.modelLabel
	}
	return strings.TrimSuffix(m.relationship, "s")
}

// PluralModelLabel names the related records ("comments").
func (m *RelationManager) PluralModelLabel() string {
	if m.pluralModelLabel != "" {
		return m.pluralModelLabel
	}
	return m.relationship
}

// buildForm is the create and edit modals' form for a scope.
func (m *RelationManager) buildForm(s *Scope) *Form {
	if m.form == nil {
		return NewForm()
	}
	return m.form(s)
}

// buildTable is the table for a scope, with the manager's labels.
func (m *RelationManager) buildTable(s *Scope) *Table {
	table := NewTable()
	if m.table != nil {
		table = m.table(s)
	}
	if table.modelLabel == "" {
		table.ModelLabel(m.ModelLabel())
	}
	if table.pluralModelLabel == "" {
		table.PluralModelLabel(m.PluralModelLabel())
	}
	return table
}

// recordTitle names a related record in headings.
func (m *RelationManager) recordTitle(record *Record) string {
	if m.recordTitleAttribute != "" {
		if title := record.Text(m.recordTitleAttribute); title != "" {
			return title
		}
	}
	return record.KeyString()
}

// LazySchema is the stand-in of a lazy manager until its schema arrives.
func (m *RelationManager) LazySchema() Map {
	return Map{"type": "RelationManager", "key": m.Component(), "component": m.Component(), "title": m.TitleText(), "lazy": true}
}

// Schema is the manager with its table of the parent's related records
// (`RelationManagerSchema`).
func (m *RelationManager) Schema(ctx context.Context, s *Scope, related DataSource, query url.Values) (Map, error) {
	table := m.buildTable(s)
	block, err := table.Load(ctx, related, TableStateFrom(prefixedQuery(query, m.Identifier())), s)
	if err != nil {
		return nil, err
	}
	var headerActions []Map
	for _, action := range table.headerActions {
		if action.IsVisible(nil, s) {
			headerActions = append(headerActions, action.ToSchema(nil, s))
		}
	}
	return Map{
		"type": "RelationManager", "key": m.Component(), "component": m.Component(), "title": m.TitleText(),
		"table": embeddedTable(block, m.Identifier(), m.TitleText(), headerActions),
	}, nil
}

// NewRelationCreateAction opens a modal with the manager's form and creates a related
// record (the parent's key set).
func NewRelationCreateAction(modelLabel string) *Action {
	return NewAction("create").Label(relationNew + " " + modelLabel).Color("primary").Button().RequiresConfirmation().
		Action(func(call *ActionCall) (ActionResult, error) {
			if _, err := call.Source.Create(call.Context(), call.Data); err != nil {
				return ActionResult{}, err
			}
			return Notify(relationCreated), nil
		})
}

// NewRelationEditAction opens a modal with the manager's form filled from the record, and
// saves it.
func NewRelationEditAction() *Action {
	return NewAction("edit").Label(relationEdit).Icon("pencil").Color("primary").RequiresConfirmation().
		Action(func(call *ActionCall) (ActionResult, error) {
			if call.Record == nil {
				return ActionResult{}, notFound()
			}
			if err := call.Source.Update(call.Context(), call.Record.Key, call.Data); err != nil {
				return ActionResult{}, err
			}
			return Notify(relationSaved), nil
		})
}

// NewRelationDeleteAction deletes the related record after a confirmation.
func NewRelationDeleteAction() *Action {
	return NewAction("delete").Label(relationDelete).Icon("trash-2").Color("danger").
		Modal(Modal{SubmitLabel: relationDelete}).
		ModalHeadingUsing(func(_ *Record, title string) string { return relationDelete + " " + title }).
		Action(func(call *ActionCall) (ActionResult, error) {
			if call.Record == nil {
				return ActionResult{}, notFound()
			}
			if err := call.Source.Delete(call.Context(), call.Record.Key); err != nil {
				return ActionResult{}, err
			}
			return Notify(relationDeleted), nil
		})
}

// NewAttachAction (belongs-to-many) opens a modal to pick a record that is not attached yet
// and links it.
func NewAttachAction() *Action {
	return NewAction("attach").Label(relationAttach).Icon("link").Color("gray").Button().RequiresConfirmation().
		Action(func(call *ActionCall) (ActionResult, error) {
			attacher, ok := call.Source.(AttachingSource)
			if !ok {
				return ActionResult{}, ErrNotSupported
			}
			pivot := map[string]any{}
			for key, value := range call.Data {
				if key != "recordId" {
					pivot[key] = value
				}
			}
			if err := attacher.Attach(call.Context(), call.Data["recordId"], pivot); err != nil {
				return ActionResult{}, err
			}
			return Notify(relationAttached), nil
		})
}

// NewDetachAction (belongs-to-many) unlinks the record after a confirmation (the record
// stays).
func NewDetachAction() *Action {
	return NewAction("detach").Label(relationDetach).Icon("unlink").Color("danger").
		Modal(Modal{SubmitLabel: relationDetach}).
		ModalHeadingUsing(func(_ *Record, title string) string { return relationDetach + " " + title }).
		Action(func(call *ActionCall) (ActionResult, error) {
			attacher, ok := call.Source.(AttachingSource)
			if !ok {
				return ActionResult{}, ErrNotSupported
			}
			if call.Record == nil {
				return ActionResult{}, notFound()
			}
			if err := attacher.Detach(call.Context(), call.Record.Key); err != nil {
				return ActionResult{}, err
			}
			return Notify(relationDetached), nil
		})
}

// relatedSource is the parent's records of a manager's relationship; an undeclared
// relationship is a programming error (500).
func relatedSource(resource Resource, m *RelationManager, parent *Record) (DataSource, error) {
	if relating, ok := resource.Source().(RelatingSource); ok {
		if related := relating.Related(m.relationship, parent.Key); related != nil {
			return related, nil
		}
	}
	return nil, &web.Error{Status: http.StatusInternalServerError, Message: "alfakit: the relationship " + m.relationship + " is not declared on the resource's source"}
}

// relationManagersBlock appends the relation managers block to an edit page's content and
// returns the props that load lazy managers (`alfakitLazy`) and refresh polled ones
// (`alfakitPoll`).
func relationManagersBlock(r *web.Request, resource Resource, s *Scope, record *Record, content []Map) ([]Map, inertia.Props, error) {
	managed, ok := resource.(RelationManaged)
	if !ok {
		return content, nil, nil
	}
	managers := managed.Relations()
	if len(managers) == 0 {
		return content, nil, nil
	}
	query := r.URL.Query()
	inPlace := isPartialReload(r)
	// A partial reload that does not ask for the page (the lazy load itself) skips the tables.
	wantsPage := wantsProp(r, "page")
	schemas := make([]Map, 0, len(managers))
	for _, manager := range managers {
		if (inPlace || !manager.IsLazy()) && wantsPage {
			related, err := relatedSource(resource, manager, record)
			if err != nil {
				return nil, nil, err
			}
			schema, err := manager.Schema(r, s, related, query)
			if err != nil {
				return nil, nil, err
			}
			schemas = append(schemas, schema)
			continue
		}
		schemas = append(schemas, manager.LazySchema())
	}
	content = append(content, Map{"type": "RelationManagers", "key": "relationManagers", "managers": schemas})

	render := func(ctx context.Context, include func(*RelationManager) bool) (Map, error) {
		components := Map{}
		for _, manager := range managers {
			if !include(manager) {
				continue
			}
			related, err := relatedSource(resource, manager, record)
			if err != nil {
				return nil, err
			}
			schema, err := manager.Schema(ctx, s, related, query)
			if err != nil {
				return nil, err
			}
			components[manager.Component()] = schema
		}
		return components, nil
	}
	props := inertia.Props{}
	for _, manager := range managers {
		if manager.IsLazy() {
			// Also on partial reloads: the one that loads the lazy managers asks for this prop.
			props[LazyProp] = inertia.Defer(func(ctx context.Context) (Map, error) {
				return render(ctx, (*RelationManager).IsLazy)
			}, LazyProp)
			break
		}
	}
	if targets := pollTargets(r); len(targets) > 0 {
		props[PollProp] = inertia.Optional(func(ctx context.Context) (Map, error) {
			return render(ctx, func(m *RelationManager) bool { return slices.Contains(targets, m.Component()) })
		})
	}
	return content, props, nil
}

// managerRequest is what an action or modal request of a manager resolves to.
type managerRequest struct {
	manager *RelationManager
	related DataSource
	scope   *Scope
	action  *Action
	record  *Record
}

// resolveManager finds the manager, its parent (from the token, never the request), the
// action and its record (under the parent).
func (p *Panel) resolveManager(r *web.Request, c PageContext, user PanelUser, component, name, recordKey string) (*managerRequest, *web.Response) {
	if c.Page != "edit" {
		return nil, web.Abort(http.StatusNotFound)
	}
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return nil, fail
	}
	parent, fail := findRecord(r, req.resource, c.Record)
	if fail != nil {
		return nil, fail
	}
	scope := req.scope.WithRecord(parent)
	if !Can(req.resource, AbilityUpdate, scope) {
		return nil, web.Abort(http.StatusForbidden)
	}
	managed, ok := req.resource.(RelationManaged)
	if !ok {
		return nil, web.Abort(http.StatusNotFound)
	}
	var manager *RelationManager
	for _, candidate := range managed.Relations() {
		if candidate.Component() == component {
			manager = candidate
		}
	}
	if manager == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	related, err := relatedSource(req.resource, manager, parent)
	if err != nil {
		return nil, web.Fail(err)
	}
	table := manager.buildTable(scope)

	var action *Action
	var record *Record
	if recordKey != "" {
		if record, err = related.Find(r, recordKey, nil); err != nil {
			return nil, web.Fail(err)
		}
		if record == nil {
			return nil, web.Abort(http.StatusNotFound)
		}
		action = table.RecordAction(name)
	} else {
		for _, candidate := range table.headerActions {
			if candidate.Name() == name {
				action = candidate
			}
		}
	}
	if action == nil {
		return nil, web.Abort(http.StatusNotFound)
	}
	if !action.IsVisible(record, scope) {
		return nil, web.Abort(http.StatusForbidden)
	}
	// The manager's forms load their relationships' options from the related source.
	scope = scope.WithSource(related).WithRecord(parent)
	return &managerRequest{manager: manager, related: related, scope: scope, action: action, record: record}, nil
}

// relationManagerAction is `POST _alfakit/actions` for `relationManager:…`: runs a header or
// row action of a manager.
func (p *Panel) relationManagerAction(r *web.Request, c PageContext, user PanelUser, body actionRequest) *web.Response {
	resolved, fail := p.resolveManager(r, c, user, body.Component, body.Action, keyString(body.Record))
	if fail != nil {
		return fail
	}
	data := body.Data
	if data == nil {
		data = map[string]any{}
	}
	switch body.Action {
	case "create", "edit":
		// The manager's form validates (and dehydrates) what create and edit save.
		scope := resolved.scope.WithOperation(OperationCreate)
		if resolved.record != nil {
			scope = resolved.scope.WithOperation(OperationEdit).WithRecord(resolved.record)
		}
		scope = scope.WithState(data)
		values, invalid, err := resolved.manager.buildForm(scope).Validate(r, data, scope)
		if err == nil {
			err = scope.Err()
		}
		if err != nil {
			return web.Fail(err)
		}
		if len(invalid) > 0 {
			return web.InvalidErrors(invalid)
		}
		data = values
	case "attach":
		if keyString(data["recordId"]) == "" {
			return web.Invalid("recordId", "The "+resolved.manager.ModelLabel()+" field is required.")
		}
	}
	if resolved.action.Handler() == nil {
		return web.Abort(http.StatusBadRequest)
	}
	result, err := resolved.action.Handler()(&ActionCall{Scope: resolved.scope, Record: resolved.record, Data: data, Source: resolved.related, Request: r})
	if err != nil {
		return web.Fail(err)
	}
	notify(r, body.Action, result.Notification)
	if result.Redirect != "" {
		return web.Redirect(result.Redirect)
	}
	return web.Back()
}

// formModal is a modal with a form (`ActionModalSchema`).
func formModal(s *Scope, name, heading, submit, color string, form Map, record *Record) Map {
	modal := Map{
		"name": name, "heading": heading, "iconColor": color, "width": "2xl", "autofocus": true,
		"closeByClickingAway": true, "closeByEscaping": true, "closeButton": true,
		"submitLabel": submit, "cancelLabel": s.T("actions.modal.cancel"), "submitColor": color, "form": form,
	}
	if record != nil {
		modal["record"] = record.Key
	}
	return modal
}

func formPayload(block Map) Map {
	return Map{"components": block["components"], "state": block["state"], "columns": block["columns"]}
}

// relationManagerModal is `GET _alfakit/actions/modal` for `relationManager:…`: the create
// and edit forms, the attach select, or a confirmation.
func (p *Panel) relationManagerModal(r *web.Request, c PageContext, user PanelUser) *web.Response {
	query := r.URL.Query()
	name := query.Get("action")
	resolved, fail := p.resolveManager(r, c, user, query.Get("component"), name, query.Get("record"))
	if fail != nil {
		return fail
	}
	manager, record := resolved.manager, resolved.record
	switch {
	case name == "create" && record == nil:
		scope := resolved.scope.WithOperation(OperationCreate)
		form := manager.buildForm(scope)
		block := form.Block(scope, form.DefaultState(scope), nil)
		if err := scope.Err(); err != nil {
			return web.Fail(err)
		}
		return web.JSON(formModal(scope, "create", scope.T("actions.create.modal.heading", "label", manager.ModelLabel()), scope.T("actions.create.modal.submit"), "primary", formPayload(block), nil))
	case name == "edit" && record != nil:
		scope := resolved.scope.WithOperation(OperationEdit).WithRecord(record)
		form := manager.buildForm(scope)
		block := form.Block(scope, form.StateOf(record, scope), nil)
		if err := scope.Err(); err != nil {
			return web.Fail(err)
		}
		return web.JSON(formModal(scope, "edit", scope.T("actions.edit.modal.heading", "label", manager.recordTitle(record)), scope.T("actions.edit.modal.submit"), "primary", formPayload(block), record))
	case name == "attach" && record == nil:
		attacher, ok := resolved.related.(AttachingSource)
		if !ok {
			return web.Abort(http.StatusNotFound)
		}
		attachable, err := attacher.Attachable(r, "", 50)
		if err != nil {
			return web.Fail(err)
		}
		options := make([]Map, 0, len(attachable))
		for _, option := range attachable {
			value, _ := textOf(option.Value)
			options = append(options, Map{"value": value, "label": option.Label})
		}
		selectField := Map{
			"type": "Select", "key": "recordId", "label": upperFirst(manager.ModelLabel()), "options": options,
			"selectedLabels": []any{}, "selectablePlaceholder": true, "name": "recordId", "statePath": "recordId", "required": true,
		}
		form := Map{"components": []Map{selectField}, "state": Map{"recordId": nil}, "columns": Columns{"default": 1, "lg": 2}}
		return web.JSON(formModal(resolved.scope, "attach", resolved.scope.T("actions.attach.modal.heading", "label", manager.ModelLabel()), resolved.scope.T("actions.attach.modal.submit"), "gray", form, nil))
	}
	if !resolved.action.HasModal() {
		return web.Abort(http.StatusNotFound)
	}
	title := ""
	if record != nil {
		title = manager.recordTitle(record)
	}
	return web.JSON(resolved.action.ModalSchema(record, title))
}
