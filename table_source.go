package alfakit

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// BelongsTo is a belongs-to relationship of a table: `author` → `users` by `author_id`.
type BelongsTo struct {
	Name       string
	Table      string
	ForeignKey string
	OwnerKey   string
	// TitleColumn names a related record in select options.
	TitleColumn string
}

// TableSource is a database table as a [DataSource], through Laravel Go's query builder on
// the request's connection. Only column names the resource declares (its columns and
// fields) reach SQL; request text is only ever a bound value.
type TableSource struct {
	table       string
	key         string
	softDeletes bool
	timestamps  bool
	belongsTo   []BelongsTo
}

// NewTableSource reads and writes a table with an `id` key and timestamps.
func NewTableSource(table string) *TableSource {
	return &TableSource{table: table, key: "id", timestamps: true}
}

// Key sets the primary key column.
func (t *TableSource) Key(column string) *TableSource { t.key = column; return t }

// SoftDeletes deletes by setting `deleted_at`, and lists leave those records out.
func (t *TableSource) SoftDeletes() *TableSource { t.softDeletes = true; return t }

// WithoutTimestamps leaves `created_at` and `updated_at` alone.
func (t *TableSource) WithoutTimestamps() *TableSource { t.timestamps = false; return t }

// BelongsTo declares a relationship: `author` → `users` by `author_id`, named by `name`.
func (t *TableSource) BelongsTo(name, table, foreignKey, titleColumn string) *TableSource {
	t.belongsTo = append(t.belongsTo, BelongsTo{Name: name, Table: table, ForeignKey: foreignKey, OwnerKey: "id", TitleColumn: titleColumn})
	return t
}

// TableName is the table.
func (t *TableSource) TableName() string { return t.table }

func (t *TableSource) relation(name string) *BelongsTo {
	for i := range t.belongsTo {
		if t.belongsTo[i].Name == name {
			return &t.belongsTo[i]
		}
	}
	return nil
}

// column qualifies a column: `title` → `posts.title`.
func (t *TableSource) column(name string) string {
	return t.table + "." + name
}

func (t *TableSource) base(trashed Trashed) *db.Query {
	q := db.Table(t.table)
	if !t.softDeletes {
		return q
	}
	switch trashed {
	case WithoutTrashed:
		return q.WhereNull(t.column("deleted_at"))
	case OnlyTrashed:
		return q.WhereNotNull(t.column("deleted_at"))
	}
	return q
}

// filtered is the base query with the constraints applied.
func (t *TableSource) filtered(query ListQuery) *db.Query {
	q := t.base(query.Trashed)
	for _, constraint := range query.Constraints {
		switch constraint.Kind {
		case ConstraintEquals:
			q = q.WhereEq(t.column(constraint.Column), constraint.Value)
		case ConstraintIn:
			q = q.WhereIn(t.column(constraint.Column), constraint.Values)
		case ConstraintNull:
			q = q.WhereNull(t.column(constraint.Column))
		case ConstraintNotNull:
			q = q.WhereNotNull(t.column(constraint.Column))
		case ConstraintCustom:
			if constraint.Query != nil {
				q = constraint.Query(q)
			}
		case ConstraintSearch:
			// Every word must be in one of the columns (PHP splitSearchTerms).
			for term := range strings.FieldsSeq(constraint.Term) {
				q = t.search(q, constraint.Columns, term)
			}
		}
	}
	return q
}

// search adds `(col like ? or … or exists (related like ?))` for one word, with LIKE's
// wildcards escaped by `!` as the PHP package does.
func (t *TableSource) search(q *db.Query, columns []string, term string) *db.Query {
	pattern := "%" + escapeLike(term) + "%"
	return q.WhereGroupOn(func(conn *db.DB, group *db.Query) *db.Query {
		dialect := conn.Dialect()
		like := func(column string) string {
			if dialect == db.MySQL || dialect == db.MariaDB {
				return "lower(" + dialect.Quote(column) + ") like lower(?) escape '!'"
			}
			return dialect.Quote(column) + " like ? escape '!'"
		}
		for _, column := range columns {
			name, attribute, nested := strings.Cut(column, ".")
			if !nested {
				group = group.OrWhereRaw(like(t.column(column)), pattern)
				continue
			}
			relation := t.relation(name)
			if relation == nil {
				continue
			}
			related := db.Table(relation.Table).
				WhereColumn(relation.Table+"."+relation.OwnerKey, "=", t.column(relation.ForeignKey)).
				WhereRaw(like(relation.Table+"."+attribute), pattern)
			group = group.OrWhereGroup(func(inner *db.Query) *db.Query { return inner.WhereExists(related) })
		}
		return group
	})
}

func escapeLike(text string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(text)
}

// Count is how many records match.
func (t *TableSource) Count(ctx context.Context, query ListQuery) (int, error) {
	return t.filtered(query).Count(ctx)
}

// List is a page of records, sorted by the requested column (a related column through a
// sub-select) and then by key, newest first.
func (t *TableSource) List(ctx context.Context, query ListQuery) ([]*Record, error) {
	perPage := max(query.PerPage, 1)
	page := max(query.Page, 1)
	q := t.filtered(query).Select(t.table + ".*")

	if sort := query.Sort; sort != nil {
		name, attribute, nested := strings.Cut(sort.Column, ".")
		switch {
		case !nested:
			q = q.OrderByDirection(t.column(sort.Column), direction(sort.Descending))
		case t.relation(name) != nil:
			relation := t.relation(name)
			sub := db.Table(relation.Table).Select(relation.Table+"."+attribute).
				WhereColumn(relation.Table+"."+relation.OwnerKey, "=", t.column(relation.ForeignKey)).Limit(1)
			if sort.Descending {
				q = q.OrderBySubDesc(sub)
			} else {
				q = q.OrderBySub(sub)
			}
		}
		// Ties are broken by the key in the same direction, as the PHP package does.
		if sort.Column != t.key {
			q = q.OrderByDirection(t.column(t.key), direction(sort.Descending))
		}
	} else {
		q = q.OrderByDesc(t.column(t.key))
	}

	records, err := t.records(ctx, q.Limit(perPage).Offset((page-1)*perPage))
	if err != nil {
		return nil, err
	}
	if err := t.load(ctx, records, query.With); err != nil {
		return nil, err
	}
	return records, nil
}

func direction(descending bool) db.Direction {
	if descending {
		return db.Desc
	}
	return db.Asc
}

// Find is a record by key (trashed included), or nil.
func (t *TableSource) Find(ctx context.Context, key any, with []string) (*Record, error) {
	records, err := t.records(ctx, t.base(WithTrashed).WhereEq(t.column(t.key), key).Limit(1))
	if err != nil || len(records) == 0 {
		return nil, err
	}
	if err := t.load(ctx, records, with); err != nil {
		return nil, err
	}
	return records[0], nil
}

// Create inserts a record and returns its key.
func (t *TableSource) Create(ctx context.Context, attributes map[string]any) (any, error) {
	values := db.Values{}
	for column, value := range attributes {
		values[column] = columnValue(value)
	}
	if t.timestamps {
		now := date.Now(ctx).UTC()
		values["created_at"], values["updated_at"] = now, now
	}
	return db.Table(t.table).InsertGetID(ctx, values)
}

// columnValue is how a value is stored: lists and maps (repeaters, tags, key-values,
// translations) as JSON text, as Laravel's `array` casts store them.
func columnValue(value any) any {
	switch value.(type) {
	case []any, []string, map[string]any, map[string]string, []map[string]any:
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil
		}
		return string(encoded)
	}
	return value
}

// Update saves a record's attributes.
func (t *TableSource) Update(ctx context.Context, key any, attributes map[string]any) error {
	values := db.Values{}
	for column, value := range attributes {
		values[column] = columnValue(value)
	}
	if t.timestamps {
		values["updated_at"] = date.Now(ctx).UTC()
	}
	if len(values) == 0 {
		return nil
	}
	_, err := db.Table(t.table).WhereEq(t.key, key).Update(ctx, values)
	return err
}

// Delete deletes a record, or moves it to the trash.
func (t *TableSource) Delete(ctx context.Context, key any) error {
	q := db.Table(t.table).WhereEq(t.key, key)
	if t.softDeletes {
		_, err := q.Update(ctx, db.Values{"deleted_at": date.Now(ctx).UTC()})
		return err
	}
	_, err := q.Delete(ctx)
	return err
}

// IsSoftDeleting reports whether deletes move records to the trash.
func (t *TableSource) IsSoftDeleting() bool { return t.softDeletes }

// Restore takes a record out of the trash.
func (t *TableSource) Restore(ctx context.Context, key any) error {
	if !t.softDeletes {
		return ErrNotSupported
	}
	_, err := db.Table(t.table).WhereEq(t.key, key).Update(ctx, db.Values{"deleted_at": nil})
	return err
}

// ForceDelete deletes a record for good.
func (t *TableSource) ForceDelete(ctx context.Context, key any) error {
	_, err := db.Table(t.table).WhereEq(t.key, key).Delete(ctx)
	return err
}

// Options are the records of a belongs-to relationship, by title.
func (t *TableSource) Options(ctx context.Context, query OptionsQuery) ([]Option, error) {
	relation := t.relation(query.Relation)
	if relation == nil {
		return nil, nil
	}
	title := relation.TitleColumn
	if query.TitleAttribute != "" {
		title = query.TitleAttribute
	}
	q := db.Table(relation.Table).Select(relation.OwnerKey, title).OrderBy(title)
	if search := strings.TrimSpace(query.Search); search != "" {
		q = q.WhereGroupOn(func(conn *db.DB, group *db.Query) *db.Query {
			return group.WhereRaw(conn.Dialect().Quote(title)+" like ? escape '!'", "%"+escapeLike(search)+"%")
		})
	}
	if len(query.Keys) > 0 {
		q = q.WhereIn(relation.OwnerKey, query.Keys)
	}
	if query.Limit > 0 {
		q = q.Limit(query.Limit)
	}
	rows, err := rowsOf(ctx, q)
	if err != nil {
		return nil, err
	}
	options := make([]Option, 0, len(rows))
	for _, row := range rows {
		label, _ := textOf(row[title])
		options = append(options, Option{Value: row[relation.OwnerKey], Label: label})
	}
	return options, nil
}

func (t *TableSource) records(ctx context.Context, q *db.Query) ([]*Record, error) {
	rows, err := rowsOf(ctx, q)
	if err != nil {
		return nil, err
	}
	records := make([]*Record, 0, len(rows))
	for _, row := range rows {
		records = append(records, NewRecord(row[t.key], row))
	}
	return records, nil
}

// load adds each named belongs-to relationship to the records as a nested map.
func (t *TableSource) load(ctx context.Context, records []*Record, with []string) error {
	for _, name := range with {
		relation := t.relation(name)
		if relation == nil || len(records) == 0 {
			continue
		}
		var keys []any
		for _, record := range records {
			if key := record.Attributes[relation.ForeignKey]; key != nil {
				keys = append(keys, key)
			}
		}
		related := map[string]map[string]any{}
		if len(keys) > 0 {
			rows, err := rowsOf(ctx, db.Table(relation.Table).WhereIn(relation.OwnerKey, keys))
			if err != nil {
				return err
			}
			for _, row := range rows {
				related[keyString(row[relation.OwnerKey])] = row
			}
		}
		for _, record := range records {
			if row, ok := related[keyString(record.Attributes[relation.ForeignKey])]; ok {
				record.Attributes[relation.Name] = row
			} else {
				record.Attributes[relation.Name] = nil
			}
		}
	}
	return nil
}

// rowsOf runs a query and returns its rows as maps keyed by column name: a resource's
// columns are known only at runtime, and Laravel Go's Get scans into structs.
func rowsOf(ctx context.Context, q *db.Query) ([]map[string]any, error) {
	statement, args, err := q.ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.From(ctx).QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRows(rows)
}

func scanRows(rows *sql.Rows) ([]map[string]any, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	found := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(columns))
		for i, column := range columns {
			if bytes, ok := values[i].([]byte); ok {
				row[column] = string(bytes)
			} else {
				row[column] = values[i]
			}
		}
		found = append(found, row)
	}
	return found, rows.Err()
}
