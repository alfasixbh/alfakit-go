package alfakit

import "maps"

// ActionContext is what an action is shown and run for: the request's scope, the record
// (a table row, or the record of an edit page), the arguments, and the owner (the resource,
// table or relation manager the action belongs to). PHP closures that take `$record`,
// `$arguments` or `$model` become functions of the context.
type ActionContext struct {
	// Scope is the request: panel, user, operation, the page's record, the form state.
	Scope *Scope
	// Record is the record the action is for, or nil.
	Record *Record
	// Arguments are the action's `Arguments()` and the request's.
	Arguments map[string]any
	// Owner is what the action belongs to, or nil (a custom page's action).
	Owner *ActionOwner
}

// NewActionContext returns a context for a scope, without a record or owner.
func NewActionContext(s *Scope) *ActionContext {
	return &ActionContext{Scope: s, Arguments: map[string]any{}}
}

// WithRecord returns a copy of the context for a record.
func (c *ActionContext) WithRecord(record *Record) *ActionContext {
	copied := *c
	copied.Record = record
	return &copied
}

// WithOwner returns a copy of the context with an owner.
func (c *ActionContext) WithOwner(owner *ActionOwner) *ActionContext {
	copied := *c
	copied.Owner = owner
	return &copied
}

// WithArguments returns a copy of the context with arguments.
func (c *ActionContext) WithArguments(arguments map[string]any) *ActionContext {
	copied := *c
	copied.Arguments = maps.Clone(arguments)
	if copied.Arguments == nil {
		copied.Arguments = map[string]any{}
	}
	return &copied
}

// RecordTitle names the context's record as the owner does (`Delete :label`), or "".
func (c *ActionContext) RecordTitle() string {
	if c.Record == nil {
		return ""
	}
	if c.Owner != nil {
		return c.Owner.RecordTitle(c.Record)
	}
	return c.Record.KeyString()
}

// ModelLabel is the owner's model label (`post`), or "".
func (c *ActionContext) ModelLabel() string {
	if c.Owner == nil {
		return ""
	}
	return c.Owner.ModelLabel
}

// RelationshipKind is the kind of a relation manager's relationship.
type RelationshipKind int

// The kinds of relationship a relation manager manages.
const (
	// HasMany: Associate and Dissociate set and clear the related records' foreign key.
	HasMany RelationshipKind = iota
	// BelongsToMany: Attach and Detach add and remove pivot rows.
	BelongsToMany
)

// Relationship is what a relation manager manages, for Associate, Dissociate, Attach and
// Detach (and Create, which links the new record to the parent).
type Relationship struct {
	// Name is the relationship's name on the parent's data source (`comments`, `tags`).
	Name string
	// Parent is the parent record's key (the record of the page the manager is on).
	Parent any
	// ParentSource links and unlinks related records ([RelationshipSource]).
	ParentSource DataSource
	// Kind is HasMany or BelongsToMany.
	Kind RelationshipKind
	// Options are the records Associate and Attach offer.
	Options []Option
}

// ActionOwner is what an action belongs to: a resource's page or table, or a relation
// manager. Prebuilt actions read their labels, URLs, form, data source and authorisation
// from it.
type ActionOwner struct {
	// ModelLabel names one record: "post".
	ModelLabel string
	// PluralModelLabel names records: "posts".
	PluralModelLabel string
	// RecordTitleAttribute names a record in headings (`title`); "" uses its key.
	RecordTitleAttribute string
	// Source is where the records come from.
	Source DataSource
	// Form builds the form of Create, Edit and View modals when the owner has no page for them.
	Form func(s *Scope) *Form
	// URL is a page of the owner (`index`, `create`, `edit`, `view`) for a record or nil;
	// "" when there is none.
	URL func(page string, record *Record) string
	// Can checks an ability for a scope (with the record, when there is one). Nil allows all.
	Can func(ability Ability, s *Scope) bool
	// PageRecord is the key of the page's own record (edit and view pages), so deleting it
	// leaves the page.
	PageRecord any
	// Relationship is a relation manager's relationship, or nil.
	Relationship *Relationship
}

// RecordTitle names a record: its title attribute, or its key.
func (o *ActionOwner) RecordTitle(record *Record) string {
	if o.RecordTitleAttribute != "" {
		if title := record.Text(o.RecordTitleAttribute); title != "" {
			return title
		}
	}
	return record.KeyString()
}

// Allows reports whether the user may do something, for a scope.
func (o *ActionOwner) Allows(ability Ability, s *Scope) bool {
	return o == nil || o.Can == nil || o.Can(ability, s)
}

// PageURL is a page of the owner, or "".
func (o *ActionOwner) PageURL(page string, record *Record) string {
	if o == nil || o.URL == nil {
		return ""
	}
	return o.URL(page, record)
}
