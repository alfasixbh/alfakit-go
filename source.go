package alfakit

import (
	"context"
	"errors"

	"go.laravel.com/db"
)

// ErrNotSupported is returned by a data source for an operation it does not offer.
var ErrNotSupported = errors.New("alfakit: the data source does not support this")

// ConstraintKind is what a [Constraint] checks.
type ConstraintKind int

// The kinds of constraint.
const (
	// ConstraintEquals: Column = Value.
	ConstraintEquals ConstraintKind = iota
	// ConstraintIn: Column is one of Values.
	ConstraintIn
	// ConstraintSearch: every word of Term is in one of Columns (case-insensitive).
	ConstraintSearch
	// ConstraintNull: Column is null.
	ConstraintNull
	// ConstraintNotNull: Column is not null.
	ConstraintNotNull
	// ConstraintCustom: Query changes a [TableSource]'s query builder.
	ConstraintCustom
)

// Constraint is a condition on the records of a list, from a search or a filter. Column
// names come from a resource's declared columns, never from the request.
type Constraint struct {
	Kind    ConstraintKind
	Column  string
	Columns []string
	Value   any
	Values  []any
	Term    string
	Query   func(q *db.Query) *db.Query
}

// Equals is Column = value.
func Equals(column string, value any) Constraint {
	return Constraint{Kind: ConstraintEquals, Column: column, Value: value}
}

// In is Column in values.
func In(column string, values ...any) Constraint {
	return Constraint{Kind: ConstraintIn, Column: column, Values: values}
}

// Search matches records where every word of term is in one of the columns.
func Search(columns []string, term string) Constraint {
	return Constraint{Kind: ConstraintSearch, Columns: columns, Term: term}
}

// IsNull is Column is null.
func IsNull(column string) Constraint { return Constraint{Kind: ConstraintNull, Column: column} }

// IsNotNull is Column is not null.
func IsNotNull(column string) Constraint { return Constraint{Kind: ConstraintNotNull, Column: column} }

// CustomConstraint changes a TableSource's query builder.
func CustomConstraint(query func(q *db.Query) *db.Query) Constraint {
	return Constraint{Kind: ConstraintCustom, Query: query}
}

// Trashed says which soft-deleted records a list includes.
type Trashed int

// Soft-deleted records: left out (default), included, or alone.
const (
	WithoutTrashed Trashed = iota
	WithTrashed
	OnlyTrashed
)

// Sort is a list's order.
type Sort struct {
	Column     string
	Descending bool
}

// ListQuery is what a list page asks a data source for.
type ListQuery struct {
	Constraints []Constraint
	// Sort is the requested order, or nil for the source's default (newest key first).
	Sort    *Sort
	Page    int
	PerPage int
	// With are the relationships to load (`author` for an `author.name` column).
	With    []string
	Trashed Trashed
}

// DataSource reads and writes a resource's records. [TableSource] reads a database table;
// an application may implement DataSource itself (models with their own events or storage).
type DataSource interface {
	// List is a page of records. Page is 1-based and already within the last page.
	List(ctx context.Context, query ListQuery) ([]*Record, error)
	// Count is how many records match the constraints, for pagination.
	Count(ctx context.Context, query ListQuery) (int, error)
	// Find is a record by key with its relationships loaded, or nil when there is none.
	Find(ctx context.Context, key any, with []string) (*Record, error)
	// Create saves a new record and returns its key.
	Create(ctx context.Context, attributes map[string]any) (any, error)
	// Update saves a record's changed attributes.
	Update(ctx context.Context, key any, attributes map[string]any) error
	// Delete deletes a record (to the trash when the source soft-deletes).
	Delete(ctx context.Context, key any) error
}

// OptionsQuery asks for the options of a belongs-to relationship.
type OptionsQuery struct {
	Relation       string
	TitleAttribute string
	Search         string
	// Keys, when set, limits the options to these keys (labels of chosen values).
	Keys []any
	// Limit is the most options returned; 0 for all.
	Limit int
}

// OptionsSource is a data source that offers its relationships' records as select options.
type OptionsSource interface {
	Options(ctx context.Context, query OptionsQuery) ([]Option, error)
}

// SoftDeletingSource is a data source whose deletes can be undone.
type SoftDeletingSource interface {
	IsSoftDeleting() bool
	Restore(ctx context.Context, key any) error
	ForceDelete(ctx context.Context, key any) error
}
