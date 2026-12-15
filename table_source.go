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

// Cast is how a column's stored value is read (Eloquent's `$casts`).
type Cast int

// The casts of a TableSource's columns.
const (
	// CastBoolean reads 0/1 (SQLite, MySQL) as false/true.
	CastBoolean Cast = iota + 1
	// CastJSON decodes JSON text into maps and lists (`meta`, `tags`).
	CastJSON
)

// TableSource is a database table as a [DataSource], through Laravel Go's query builder on
// the request's connection. Only column names the resource declares (its columns, filters,
// groups and fields) reach SQL; request text is only ever a bound value.
type TableSource struct {
	table       string
	key         string
	softDeletes bool
	timestamps  bool
	belongsTo   []BelongsTo
	// relations are has-many and belongs-to-many relationships (related_source.go).
	relations []Relation
	casts     map[string]Cast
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

// Cast reads a column as another type: `Cast("is_published", alfakit.CastBoolean)`.
func (t *TableSource) Cast(column string, cast Cast) *TableSource {
	if t.casts == nil {
		t.casts = map[string]Cast{}
	}
	t.casts[column] = cast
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
		q = t.apply(q, t.table, constraint, true)
	}
	return q
}

// nothing is a condition no row meets.
func nothing(q *db.Query) *db.Query { return q.WhereRaw("0 = 1") }

// apply adds a constraint on a table's columns. Relationship paths and Has are followed
// only on the source's own table (follow).
func (t *TableSource) apply(q *db.Query, table string, c Constraint, follow bool) *db.Query {
	qualify := func(name string) string {
		if strings.Contains(name, ".") {
			return name
		}
		return table + "." + name
	}
	if follow {
		if relation, inner, ok := t.throughRelation(c); ok {
			return q.WhereExists(t.relatedQuery(relation, inner))
		}
	}
	switch c.Kind {
	case ConstraintEquals:
		return whereEquals(q, qualify(c.Column), c.Value, false)
	case ConstraintIn:
		if len(c.Values) == 0 {
			return nothing(q)
		}
		return q.WhereIn(qualify(c.Column), c.Values)
	case ConstraintNull:
		return q.WhereNull(qualify(c.Column))
	case ConstraintNotNull:
		return q.WhereNotNull(qualify(c.Column))
	case ConstraintCompare:
		switch c.Operator {
		case "=", "!=", "<>", "<", "<=", ">", ">=":
			return q.Where(qualify(c.Column), c.Operator, c.Value)
		}
		return nothing(q)
	case ConstraintSearch:
		return t.search(q, table, c.Columns, c.Term, follow)
	case ConstraintAll:
		return q.WhereGroup(func(group *db.Query) *db.Query {
			for _, inner := range c.Inner {
				group = t.apply(group, table, inner, follow)
			}
			return group
		})
	case ConstraintAny:
		if len(c.Inner) == 0 {
			return nothing(q)
		}
		return q.WhereGroup(func(group *db.Query) *db.Query {
			for _, inner := range c.Inner {
				group = group.OrWhereGroup(func(one *db.Query) *db.Query { return t.apply(one, table, inner, follow) })
			}
			return group
		})
	case ConstraintNot:
		if len(c.Inner) != 1 {
			return q
		}
		inner := c.Inner[0]
		if follow {
			if relation, through, ok := t.throughRelation(inner); ok {
				return q.WhereNotExists(t.relatedQuery(relation, through))
			}
		}
		switch inner.Kind {
		case ConstraintEquals:
			return whereEquals(q, qualify(inner.Column), inner.Value, true)
		case ConstraintIn:
			return q.WhereNotIn(qualify(inner.Column), inner.Values)
		case ConstraintNull:
			return q.WhereNotNull(qualify(inner.Column))
		case ConstraintNotNull:
			return q.WhereNull(qualify(inner.Column))
		case ConstraintHas:
			if relation := t.relation(inner.Relation); follow && relation != nil {
				return q.WhereNotExists(t.relatedQuery(relation, inner.Inner))
			}
		}
		return q
	case ConstraintHas:
		relation := t.relation(c.Relation)
		if !follow || relation == nil {
			// An unknown relationship matches nothing rather than everything.
			return nothing(q)
		}
		return q.WhereExists(t.relatedQuery(relation, c.Inner))
	case ConstraintKeys:
		if len(c.Values) == 0 {
			return nothing(q)
		}
		return q.WhereIn(table+"."+t.key, c.Values)
	case ConstraintCustom:
		if c.Query != nil {
			return c.Query(q)
		}
	}
	return q
}

// throughRelation splits a constraint on `author.name` into the relationship and the
// constraint on its own column.
func (t *TableSource) throughRelation(c Constraint) (*BelongsTo, []Constraint, bool) {
	switch c.Kind {
	case ConstraintEquals, ConstraintIn, ConstraintNull, ConstraintNotNull, ConstraintCompare:
	default:
		return nil, nil, false
	}
	name, attribute, nested := strings.Cut(c.Column, ".")
	relation := t.relation(name)
	if !nested || relation == nil {
		return nil, nil, false
	}
	inner := c
	inner.Column = attribute
	return relation, []Constraint{inner}, true
}

// related is `select * from users where users.id = posts.author_id and …`.
func (t *TableSource) relatedQuery(relation *BelongsTo, constraints []Constraint) *db.Query {
	q := db.Table(relation.Table).WhereColumn(relation.Table+"."+relation.OwnerKey, "=", t.column(relation.ForeignKey))
	for _, constraint := range constraints {
		q = t.apply(q, relation.Table, constraint, false)
	}
	return q
}

// whereEquals adds `column = value` (or `<>`). A boolean (a toggle or ternary filter) may
// meet an integer column: SQLite and MySQL store booleans as 0 and 1 and compare either, but
// PostgreSQL has no integer = boolean, so there the column's text is compared with both
// spellings ('1'/'true', '0'/'false'), which fits boolean and integer columns alike.
func whereEquals(q *db.Query, column string, value any, negate bool) *db.Query {
	flag, isBool := value.(bool)
	if !isBool {
		if negate {
			return q.WhereNe(column, value)
		}
		return q.WhereEq(column, value)
	}
	return q.WhereGroupOn(func(conn *db.DB, group *db.Query) *db.Query {
		if conn.Dialect() != db.Postgres {
			if negate {
				return group.WhereNe(column, flag)
			}
			return group.WhereEq(column, flag)
		}
		texts, operator := "('1', 'true')", " in "
		if !flag {
			texts = "('0', 'false')"
		}
		if negate {
			operator = " not in "
		}
		return group.WhereRaw("cast(" + conn.Dialect().Quote(column) + " as text)" + operator + texts)
	})
}

// search adds `(col like ? or … or exists (related like ?))` for a term, with LIKE's
// wildcards escaped by `!` as the PHP package does.
func (t *TableSource) search(q *db.Query, table string, columns []string, term string, follow bool) *db.Query {
	pattern := "%" + escapeLike(term) + "%"
	return q.WhereGroupOn(func(conn *db.DB, group *db.Query) *db.Query {
		like := func(column string) string { return likeSQL(conn.Dialect(), column) }
		for _, column := range columns {
			name, attribute, nested := strings.Cut(column, ".")
			if !nested {
				group = group.OrWhereRaw(like(table+"."+column), pattern)
				continue
			}
			relation := t.relation(name)
			if !follow || relation == nil {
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

// likeSQL is a case-insensitive `like` of a column, its `%`, `_` and `!` escaped by `!`, as
// the PHP package's SearchQuery::contains writes it: `ilike` on the column as text on
// PostgreSQL (whose `like` tells case apart and won't compare numbers), `lower()` on MySQL
// and MariaDB (a binary or `_bin` collation tells case apart), and SQLite's `like`, which
// ignores ASCII case.
func likeSQL(dialect db.Dialect, column string) string {
	switch dialect {
	case db.MySQL, db.MariaDB:
		return "lower(" + dialect.Quote(column) + ") like lower(?) escape '!'"
	case db.Postgres:
		return "cast(" + dialect.Quote(column) + " as text) ilike ? escape '!'"
	}
	return dialect.Quote(column) + " like ? escape '!'"
}

func escapeLike(text string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(text)
}

// Count is how many records match.
func (t *TableSource) Count(ctx context.Context, query ListQuery) (int, error) {
	return t.filtered(query).Count(ctx)
}

// ordered adds the query's orders: group, sort, then-by, and the key that breaks ties
// (newest first alone, else in the last order's direction), as the PHP package does.
func (t *TableSource) ordered(q *db.Query, query ListQuery) *db.Query {
	var orders []Sort
	if query.GroupOrder != nil {
		orders = append(orders, *query.GroupOrder)
	}
	if query.Sort != nil {
		orders = append(orders, *query.Sort)
	}
	orders = append(orders, query.ThenBy...)

	keyOrdered := false
	for _, sort := range orders {
		name, attribute, nested := strings.Cut(sort.Column, ".")
		relation := t.relation(name)
		switch {
		case nested && relation != nil:
			sub := db.Table(relation.Table).Select(relation.Table+"."+attribute).
				WhereColumn(relation.Table+"."+relation.OwnerKey, "=", t.column(relation.ForeignKey)).Limit(1)
			if sort.Descending {
				q = q.OrderBySubDesc(sub)
			} else {
				q = q.OrderBySub(sub)
			}
		case nested:
			continue
		default:
			q = q.OrderByDirection(t.column(sort.Column), direction(sort.Descending))
			keyOrdered = keyOrdered || sort.Column == t.key
		}
	}
	if query.NoKeyTiebreak || keyOrdered {
		return q
	}
	descending := len(orders) == 0 || orders[len(orders)-1].Descending
	return q.OrderByDirection(t.column(t.key), direction(descending))
}

// List is a page of records (every record when PerPage is 0), in the query's order.
func (t *TableSource) List(ctx context.Context, query ListQuery) ([]*Record, error) {
	q := t.ordered(t.filtered(query).Select(t.table+".*"), query)
	if query.PerPage > 0 {
		page := max(query.Page, 1)
		q = q.Limit(query.PerPage).Offset((page - 1) * query.PerPage)
	}
	records, err := t.records(ctx, q)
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

// Aggregate computes a summary of a column over the matching records, per value of groupBy
// when it is not "".
func (t *TableSource) Aggregate(ctx context.Context, query ListQuery, function Aggregate, column, groupBy string) ([]AggregateRow, error) {
	dialect := db.From(ctx).Dialect()
	target := "count(*)"
	switch function {
	case AggregateSum, AggregateAverage, AggregateMin, AggregateMax:
		target = string(function) + "(" + dialect.Quote(t.column(column)) + ")"
	}
	q := t.filtered(query)
	if groupBy != "" {
		q = q.SelectRaw(dialect.Quote(t.column(groupBy)) + " as alfakit_group, " + target + " as aggregate").GroupBy(t.column(groupBy))
	} else {
		q = q.SelectRaw(target + " as aggregate")
	}
	rows, err := rowsOf(ctx, q)
	if err != nil {
		return nil, err
	}
	found := make([]AggregateRow, 0, len(rows))
	for _, row := range rows {
		found = append(found, AggregateRow{Group: t.cast(groupBy, row["alfakit_group"]), Value: row["aggregate"]})
	}
	return found, nil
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
		values[column] = t.store(column, value)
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
	case emptyKeyValue:
		return "{}"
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
		values[column] = t.store(column, value)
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

// store is a value as a cast column keeps it (JSON as text).
func (t *TableSource) store(column string, value any) any {
	if _, empty := value.(emptyKeyValue); empty {
		return "{}"
	}
	if t.casts[column] == CastJSON && value != nil {
		if _, isText := value.(string); !isText {
			if raw, err := json.Marshal(value); err == nil {
				return string(raw)
			}
		}
	}
	return columnValue(value)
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
			return group.WhereRaw(likeSQL(conn.Dialect(), title), "%"+escapeLike(search)+"%")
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
		for column := range t.casts {
			if value, ok := row[column]; ok {
				row[column] = t.cast(column, value)
			}
		}
		records = append(records, NewRecord(row[t.key], row))
	}
	return records, nil
}

// cast reads a stored value as its column's cast says.
func (t *TableSource) cast(column string, value any) any {
	if value == nil {
		return nil
	}
	switch t.casts[column] {
	case CastBoolean:
		if text, ok := value.(string); ok {
			return text != "" && text != "0" && text != "false"
		}
		return phpTruthy(value)
	case CastJSON:
		if text, ok := value.(string); ok {
			var decoded any
			if json.Unmarshal([]byte(text), &decoded) == nil {
				return decoded
			}
		}
	}
	return value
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
