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
// table under its edit page, with the prebuilt actions (create, edit, delete, associate,
// dissociate, attach, detach) in modals: the manager is their [ActionOwner]. The relationship is declared on the resource's [TableSource] (HasMany,
// BelongsToMany); the manager reads and writes it through [RelatingSource.Related], so every
// record it touches belongs to the parent:
//
//	func (Posts) Relations() []*alfakit.RelationManager {
//		return []*alfakit.RelationManager{alfakit.NewRelationManager("comments").ModelLabels("comment", "comments").
//			Form(func(*alfakit.Scope) *alfakit.Form { return alfakit.NewForm(alfakit.NewTextarea("body").Required()) }).
//			Table(func(*alfakit.Scope) *alfakit.Table {
//				return alfakit.NewTable(alfakit.NewTextColumn("body")).
//					HeaderActions(alfakit.NewCreateAction()).
//					RecordActions(alfakit.NewEditAction(), alfakit.NewDeleteAction())
//			})}
//	}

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

// RecordTitleAttribute names a related record in modal headings, and in the Associate and
// Attach selects when the relationship declares no title column.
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
// (`RelationManagerSchema`); owner is the manager's owner of its actions (Owner).
func (m *RelationManager) Schema(ctx context.Context, s *Scope, owner *ActionOwner, query url.Values) (Map, error) {
	table := m.buildTable(s).ActionOwner(owner)
	block, err := table.Load(ctx, owner.Source, ParseTableState(query.Encode(), m.Identifier()), s)
	if err != nil {
		return nil, err
	}
	headerActions, _ := block["headerActions"].([]Map)
	return Map{
		"type": "RelationManager", "key": m.Component(), "component": m.Component(), "title": m.TitleText(),
		"table": embeddedTable(block, m.Identifier(), m.TitleText(), headerActions),
	}, nil
}

// Owner is the manager as the owner of its table's actions: its labels and form, the
// related records (related, scoped to the parent) and the relationship the prebuilt
// associate/attach actions link through (on parentSource, a [RelationshipSource]). Associate
// and Attach offer options.
func (m *RelationManager) Owner(parentSource DataSource, parentKey any, related DataSource, options []Option) *ActionOwner {
	kind := HasMany
	if rs, ok := related.(*RelatedSource); ok && rs.relation.Kind == RelationBelongsToMany {
		kind = BelongsToMany
	}
	return &ActionOwner{
		ModelLabel: m.ModelLabel(), PluralModelLabel: m.PluralModelLabel(), RecordTitleAttribute: m.recordTitleAttribute,
		Source: related, Form: m.buildForm,
		Relationship: &Relationship{Name: m.relationship, Parent: parentKey, ParentSource: parentSource, Kind: kind, Options: options},
	}
}

// offersRecords reports whether the manager's table links existing records (Associate,
// Attach), which need the records that may be linked.
func (m *RelationManager) offersRecords(s *Scope) bool {
	table := m.buildTable(s)
	for _, list := range [][]ActionItem{table.headerActions, table.recordActions, table.bulkActions} {
		for _, item := range list {
			for _, action := range item.flatActions() {
				if name := action.Name(); name == "attach" || name == "associate" {
					return true
				}
			}
		}
	}
	return false
}

// ownerFor is a manager's owner on a parent record, with the linkable records when its
// table offers them.
func ownerFor(ctx context.Context, resource Resource, m *RelationManager, s *Scope, parent *Record) (*ActionOwner, error) {
	related, err := relatedSource(resource, m, parent)
	if err != nil {
		return nil, err
	}
	var options []Option
	if m.offersRecords(s) {
		switch attacher := related.(type) {
		case *RelatedSource:
			options, err = attacher.attachableTitled(ctx, m.recordTitleAttribute, "", 0)
		case AttachingSource:
			options, err = attacher.Attachable(ctx, "", 0)
		}
		if err != nil {
			return nil, err
		}
	}
	return m.Owner(resource.Source(), parent.Key, related, options), nil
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
			owner, err := ownerFor(r, resource, manager, s, record)
			if err != nil {
				return nil, nil, err
			}
			schema, err := manager.Schema(r, s, owner, query)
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
			owner, err := ownerFor(ctx, resource, manager, s, record)
			if err != nil {
				return nil, err
			}
			schema, err := manager.Schema(ctx, s, owner, query)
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

// locateManagerAction finds a relation manager's action (`component: relationManager:…`)
// on the parent's edit page. The parent comes from the token, never the request; the user
// must be allowed to edit it, and the records come from the parent's related records only.
func (p *Panel) locateManagerAction(r *web.Request, c PageContext, params actionParams) (*located, *web.Response) {
	manager, owner, scope, fail := p.managerOf(r, c, params.component)
	if fail != nil {
		return nil, fail
	}
	table := manager.buildTable(scope).ActionOwner(owner)
	found, fail := locateInTable(r, table, owner.Source, scope, params)
	if fail != nil {
		return nil, fail
	}
	return found.find(params)
}

// managerOf is the relation manager `component` names on the parent's edit page the token
// names, after the page's checks, with its owner and the scope its table and forms use.
func (p *Panel) managerOf(r *web.Request, c PageContext, component string) (*RelationManager, *ActionOwner, *Scope, *web.Response) {
	if c.Page != "edit" || c.Parent != nil {
		return nil, nil, nil, web.Abort(http.StatusNotFound)
	}
	req, fail := p.resolve(r, c.Resource)
	if fail != nil {
		return nil, nil, nil, fail
	}
	parent, fail := findRecord(r, req.resource, c.Record)
	if fail != nil {
		return nil, nil, nil, fail
	}
	scope := req.scope.WithOperation(OperationEdit).WithRecord(parent)
	if !Can(req.resource, AbilityUpdate, scope) {
		return nil, nil, nil, web.Abort(http.StatusForbidden)
	}
	managed, ok := req.resource.(RelationManaged)
	if !ok {
		return nil, nil, nil, web.Abort(http.StatusNotFound)
	}
	var manager *RelationManager
	for _, candidate := range managed.Relations() {
		if candidate.Component() == component {
			manager = candidate
		}
	}
	if manager == nil {
		return nil, nil, nil, web.Abort(http.StatusNotFound)
	}
	owner, err := ownerFor(r, req.resource, manager, scope, parent)
	if err != nil {
		return nil, nil, nil, web.Fail(err)
	}
	// The manager's forms load their relationships' options from the related source.
	return manager, owner, scope.WithSource(owner.Source), nil
}
