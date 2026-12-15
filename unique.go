package alfakit

import (
	"go.laravel.com/db"
	"go.laravel.com/validation/rule"
)

// uniqueRule is a field's Unique: the table and column the value must not be in yet.
type uniqueRule struct{ table, column string }

// Unique refuses a value the table's column already holds ("The email has already been
// taken."), ignoring the form's own record on edit: PHP's `unique(ignoreRecord: true)`, the
// form the generators write for a uniquely indexed column. column defaults to the field's
// name. The record is ignored by the key of the resource's or relation manager's
// TableSource when it reads the same table (else by `id`, as PHP's `ignoreRecord` uses the
// model's key); a create form, or a source on another table, ignores nothing. For other
// conditions write the rule yourself: `.Rule(alfakit.NewRule("unique:users,email",
// rule.Unique("users", "email").Where("team_id", id)))`.
//
// Back the column with a unique index too: two requests can pass the check at once, and the
// index makes the second save fail (a danger toast, not a 500).
func (f *fieldBase[T]) Unique(table string, column ...string) T {
	u := &uniqueRule{table: table}
	if len(column) > 0 {
		u.column = column[0]
	}
	f.unique = u
	return f.self
}

// rule is the Laravel Go rule for a scope: the record ignored when there is one.
func (u *uniqueRule) rule(field string, s *Scope) Rule {
	column := u.column
	if column == "" {
		column = field
	}
	check := rule.Unique(u.table, column)
	if s != nil && s.Record != nil && s.Record.Key != nil {
		key, ignore := "id", true
		if s.shared != nil {
			if table, sourceKey, ok := sourceTable(s.shared.source); ok {
				key, ignore = sourceKey, table == u.table
			}
		}
		if ignore {
			id := s.Record.Key
			check = check.WhereGroup(func(q *db.Query) *db.Query { return q.Where(key, "<>", id) })
		}
	}
	return NewRule("unique:"+u.table+","+column, check)
}

// sourceTable is the table and key column of a table source or a relation manager's related
// source.
func sourceTable(source DataSource) (table, key string, ok bool) {
	switch src := source.(type) {
	case *TableSource:
		return src.table, src.key, true
	case *RelatedSource:
		if src.relation.Related != nil {
			return src.relation.Related.table, src.relation.Related.key, true
		}
	}
	return "", "", false
}
