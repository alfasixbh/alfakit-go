package alfakit

import (
	"context"
	"errors"

	"go.laravel.com/db"
)

// ErrNotSupported is returned by a data source for an operation it does not offer.
var ErrNotSupported = errors.New("alfakit: the data source does not support this")

// ErrRecordNotListed is returned when a request names a record the table does not list.
var ErrRecordNotListed = errors.New("alfakit: the table does not list this record")

// ConstraintKind is what a [Constraint] checks.
type ConstraintKind int

// The kinds of constraint.
const (
	// ConstraintEquals: Column = Value.
	ConstraintEquals ConstraintKind = iota
	// ConstraintIn: Column is one of Values.
	ConstraintIn
	// ConstraintSearch: Term is in one of Columns (case-insensitive).
	ConstraintSearch
	// ConstraintNull: Column is null.
	ConstraintNull
	// ConstraintNotNull: Column is not null.
	ConstraintNotNull
	// ConstraintCustom: Query changes a [TableSource]'s query builder.
	ConstraintCustom
	// ConstraintCompare: Column Operator Value (`!=`, `<`, `<=`, `>`, `>=`).
	ConstraintCompare
	// ConstraintAll: every one of Inner holds.
	ConstraintAll
	// ConstraintAny: one of Inner holds; none matches nothing.
	ConstraintAny
	// ConstraintNot: Inner[0] does not hold (equals, in, null, not null, has).
	ConstraintNot
	// ConstraintHas: the record has the related record of Relation matching Inner
	// (`whereHas`); Not(Has(…)) is `whereDoesntHave`.
	ConstraintHas
	// ConstraintKeys: the record's key is one of Values.
	ConstraintKeys
)

// Constraint is a condition on the records of a list, from a search or a filter. Column
// names come from a resource's declared columns, never from the request. A column may be a
// belongs-to path, `author.name`: a [TableSource] reads it through the relationship
// (`exists (select * from users where users.id = posts.author_id and users.name …)`).
type Constraint struct {
	Kind     ConstraintKind
	Column   string
	Columns  []string
	Value    any
	Values   []any
	Term     string
	Operator string
	Relation string
	Inner    []Constraint
	Query    func(q *db.Query) *db.Query
}

// Equals is Column = value.
func Equals(column string, value any) Constraint {
	return Constraint{Kind: ConstraintEquals, Column: column, Value: value}
}

// In is Column in values.
func In(column string, values ...any) Constraint {
	return Constraint{Kind: ConstraintIn, Column: column, Values: values}
}

// Search matches records where term is in one of the columns (case-insensitive; `%`, `_`
// and `!` match only themselves).
func Search(columns []string, term string) Constraint {
	return Constraint{Kind: ConstraintSearch, Columns: columns, Term: term}
}

// IsNull is Column is null.
func IsNull(column string) Constraint { return Constraint{Kind: ConstraintNull, Column: column} }

// IsNotNull is Column is not null.
func IsNotNull(column string) Constraint { return Constraint{Kind: ConstraintNotNull, Column: column} }

// Compare is Column operator value; operator is one of `=`, `!=`, `<`, `<=`, `>`, `>=`.
func Compare(column, operator string, value any) Constraint {
	return Constraint{Kind: ConstraintCompare, Column: column, Operator: operator, Value: value}
}

// AllOf holds when every constraint holds.
func AllOf(constraints ...Constraint) Constraint {
	return Constraint{Kind: ConstraintAll, Inner: constraints}
}

// AnyOf holds when one of the constraints holds (none matches nothing).
func AnyOf(constraints ...Constraint) Constraint {
	return Constraint{Kind: ConstraintAny, Inner: constraints}
}

// Not holds when the constraint does not (equals, in, null, not null and has).
func Not(constraint Constraint) Constraint {
	return Constraint{Kind: ConstraintNot, Inner: []Constraint{constraint}}
}

// Has holds when the record has the related record of a belongs-to relationship matching
// the constraints (on the related table's columns).
func Has(relation string, constraints ...Constraint) Constraint {
	return Constraint{Kind: ConstraintHas, Relation: relation, Inner: constraints}
}

// Keys holds for the records with these keys.
func Keys(keys ...any) Constraint { return Constraint{Kind: ConstraintKeys, Values: keys} }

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
	Sort *Sort
	// ThenBy are orders after Sort (a column sorted by several columns).
	ThenBy []Sort
	// GroupOrder comes before every other order, so a group's rows are together.
	GroupOrder *Sort
	// NoKeyTiebreak leaves out the key order that breaks ties (`defaultKeySort(false)`).
	NoKeyTiebreak bool
	Page          int
	// PerPage is the page size; 0 lists every record.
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

// Aggregate is a summary function of a column.
type Aggregate string

// The aggregates of table summaries.
const (
	AggregateSum     Aggregate = "sum"
	AggregateAverage Aggregate = "avg"
	AggregateCount   Aggregate = "count"
	AggregateMin     Aggregate = "min"
	AggregateMax     Aggregate = "max"
)

// AggregateRow is one result of an aggregate: the group's value (nil without grouping) and
// the aggregate.
type AggregateRow struct {
	Group any
	Value any
}

// AggregateSource is a data source that computes column summaries over the records a
// query's constraints match (its order and page are ignored), per value of groupBy when it
// is not "".
type AggregateSource interface {
	Aggregate(ctx context.Context, query ListQuery, function Aggregate, column, groupBy string) ([]AggregateRow, error)
}

// SoftDeletingSource is a data source whose deletes can be undone.
type SoftDeletingSource interface {
	IsSoftDeleting() bool
	Restore(ctx context.Context, key any) error
	ForceDelete(ctx context.Context, key any) error
}
