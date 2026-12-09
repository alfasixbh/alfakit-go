package generators

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// kind is what a database column becomes in a form, a table and an infolist.
type kind string

const (
	kindKey      kind = "key"
	kindRelation kind = "relation"
	kindBoolean  kind = "boolean"
	kindJSON     kind = "json"
	kindText     kind = "text"
	kindRichText kind = "rich text"
	kindDate     kind = "date"
	kindDateTime kind = "date-time"
	kindTime     kind = "time"
	kindInteger  kind = "integer"
	kindDecimal  kind = "decimal"
	kindPassword kind = "password"
	kindEmail    kind = "email"
	kindImage    kind = "image"
	kindColor    kind = "color"
	kindURL      kind = "url"
	kindString   kind = "string"
)

// relation is the belongs-to relationship of a foreign key column (`author_id` →
// `author`, the users table, shown by its name).
type relation struct {
	name, table, title string
}

// column is a database column and what it becomes.
type column struct {
	name     string
	typeName string
	nullable bool
	defaults bool
	kind     kind
	length   int
	relation *relation
}

// tableInfo is a table's columns, read from the database.
type tableInfo struct {
	table   string
	columns []column
}

func (t tableInfo) has(name string) bool {
	return slices.ContainsFunc(t.columns, func(c column) bool { return c.name == name })
}

// softDeletes reports whether the table has `deleted_at`.
func (t tableInfo) softDeletes() bool { return t.has("deleted_at") }

// titleAttribute is the column that names a record: name, title, label, subject or email.
func (t tableInfo) titleAttribute() string {
	for _, name := range []string{"name", "title", "label", "subject", "email"} {
		if t.has(name) {
			return name
		}
	}
	return ""
}

// skippedFormColumns are never in a generated form.
var skippedFormColumns = []string{"created_at", "updated_at", "deleted_at", "remember_token", "email_verified_at"}

// inspect reads a table's columns and foreign keys; ok is false when the table doesn't
// exist.
func inspect(ctx context.Context, table string) (tableInfo, bool, error) {
	exists, err := schema.HasTable(ctx, table)
	if err != nil || !exists {
		return tableInfo{}, false, err
	}
	columns, err := schema.Columns(ctx, table)
	if err != nil {
		return tableInfo{}, false, err
	}
	keys, err := schema.ForeignKeys(ctx, table)
	if err != nil {
		return tableInfo{}, false, err
	}
	info := tableInfo{table: table}
	for _, c := range columns {
		info.columns = append(info.columns, describe(ctx, c, keys))
	}
	return info, true, nil
}

// describe decides what a column becomes.
func describe(ctx context.Context, c db.ColumnInfo, keys []db.ForeignKeyInfo) column {
	col := column{name: c.Name, typeName: c.Type, nullable: c.Nullable, defaults: c.Default != nil || c.AutoIncrement, length: length(c.Type)}
	if c.Name == "id" || c.AutoIncrement {
		col.kind = kindKey
		return col
	}
	if rel := relationOf(ctx, c.Name, keys); rel != nil {
		col.kind, col.relation = kindRelation, rel
		return col
	}
	col.kind = kindOf(c.Name, c.Type)
	return col
}

// relationOf is the relationship of a foreign key column: a declared foreign key, or a
// `<name>_id` column whose `<name>s` table exists.
func relationOf(ctx context.Context, name string, keys []db.ForeignKeyInfo) *relation {
	stem, ok := strings.CutSuffix(name, "_id")
	if !ok || stem == "" {
		return nil
	}
	table := ""
	for _, key := range keys {
		if len(key.Columns) == 1 && key.Columns[0] == name {
			table = key.ForeignTable
		}
	}
	if table == "" {
		guess := plural(stem)
		if exists, err := schema.HasTable(ctx, guess); err != nil || !exists {
			return nil
		}
		table = guess
	}
	title := "id"
	if columns, err := schema.Columns(ctx, table); err == nil {
		info := tableInfo{table: table}
		for _, c := range columns {
			info.columns = append(info.columns, column{name: c.Name})
		}
		if attribute := info.titleAttribute(); attribute != "" {
			title = attribute
		}
	}
	return &relation{name: stem, table: table, title: title}
}

var lengthPattern = regexp.MustCompile(`\((\d+)\)`)

// length is a column type's length: 255 for `varchar(255)`.
func length(typeName string) int {
	match := lengthPattern.FindStringSubmatch(typeName)
	if match == nil {
		return 0
	}
	n, _ := strconv.Atoi(match[1])
	return n
}

// baseType is a column type without its length and modifiers, in lower case.
func baseType(typeName string) string {
	base := strings.ToLower(strings.TrimSpace(typeName))
	if i := strings.IndexAny(base, "( "); i >= 0 {
		base = base[:i]
	}
	return base
}

func endsWithWord(name string, words ...string) bool {
	for _, word := range words {
		if name == word || strings.HasSuffix(name, "_"+word) {
			return true
		}
	}
	return false
}

// kindOf decides a column's kind from its type, then its name.
func kindOf(name, typeName string) kind {
	raw := strings.ToLower(typeName)
	booleanName := strings.HasPrefix(name, "is_") || strings.HasPrefix(name, "has_") || strings.HasPrefix(name, "can_")
	switch baseType(typeName) {
	case "boolean", "bool":
		return kindBoolean
	case "tinyint":
		if strings.Contains(raw, "(1)") || booleanName {
			return kindBoolean
		}
		return kindInteger
	case "json", "jsonb":
		return kindJSON
	case "text", "mediumtext", "longtext", "tinytext":
		if endsWithWord(name, "body", "content", "html") {
			return kindRichText
		}
		return kindText
	case "date":
		return kindDate
	case "datetime", "timestamp", "timestamptz":
		return kindDateTime
	case "time", "timetz":
		return kindTime
	case "integer", "int", "bigint", "smallint", "mediumint", "int2", "int4", "int8":
		if booleanName {
			return kindBoolean
		}
		return kindInteger
	case "decimal", "numeric", "float", "double", "real", "float4", "float8", "money":
		return kindDecimal
	}
	switch {
	case endsWithWord(name, "password"):
		return kindPassword
	case endsWithWord(name, "email"):
		return kindEmail
	case endsWithWord(name, "image", "avatar", "photo", "logo", "picture", "thumbnail"):
		return kindImage
	case endsWithWord(name, "color", "colour"):
		return kindColor
	case endsWithWord(name, "url", "website", "link"):
		return kindURL
	}
	return kindString
}

// formColumns are the columns of a generated form.
func formColumns(info tableInfo) []column {
	var out []column
	for _, c := range info.columns {
		if c.kind != kindKey && c.kind != kindPassword && !slices.Contains(skippedFormColumns, c.name) {
			out = append(out, c)
		}
	}
	return out
}

// tableColumns are the columns of a generated table: no keys, passwords or long text, unless
// nothing else would show.
func tableColumns(info tableInfo) []column {
	var out []column
	for _, c := range info.columns {
		if !slices.Contains([]kind{kindKey, kindPassword, kindText, kindRichText, kindJSON}, c.kind) && c.name != "remember_token" && c.name != "deleted_at" {
			out = append(out, c)
		}
	}
	visible := slices.ContainsFunc(out, func(c column) bool {
		return c.name != "created_at" && c.name != "updated_at" && c.kind != kindRelation
	})
	if !visible {
		for _, c := range info.columns {
			if c.kind == kindText || c.kind == kindRichText {
				return append([]column{c}, out...)
			}
		}
	}
	return out
}

// field is a column's form field.
func field(c column) string {
	name := strconv.Quote(c.name)
	required := ""
	if !c.nullable && !c.defaults && c.kind != kindBoolean {
		required = ".Required()"
	}
	maxLength := ""
	if c.length > 0 && (c.kind == kindString || c.kind == kindEmail || c.kind == kindURL) {
		maxLength = fmt.Sprintf(".MaxLength(%d)", c.length)
	}
	switch c.kind {
	case kindRelation:
		return fmt.Sprintf("alfakit.NewSelect(%s).Relationship(%q, %q).Searchable()%s", name, c.relation.name, c.relation.title, required)
	case kindBoolean:
		return fmt.Sprintf("alfakit.NewToggle(%s)", name)
	case kindRichText:
		return fmt.Sprintf("alfakit.NewRichEditor(%s)%s.ColumnSpanFull()", name, required)
	case kindText, kindJSON:
		return fmt.Sprintf("alfakit.NewTextarea(%s)%s.ColumnSpanFull()", name, required)
	case kindDate:
		return fmt.Sprintf("alfakit.NewDatePicker(%s)%s", name, required)
	case kindDateTime:
		return fmt.Sprintf("alfakit.NewDateTimePicker(%s)%s", name, required)
	case kindTime:
		return fmt.Sprintf("alfakit.NewTimePicker(%s)%s", name, required)
	case kindInteger:
		return fmt.Sprintf("alfakit.NewTextInput(%s).Integer()%s", name, required)
	case kindDecimal:
		return fmt.Sprintf("alfakit.NewTextInput(%s).Numeric()%s", name, required)
	case kindEmail:
		return fmt.Sprintf("alfakit.NewTextInput(%s).Email()%s%s", name, maxLength, required)
	case kindURL:
		return fmt.Sprintf("alfakit.NewTextInput(%s).URL()%s%s", name, maxLength, required)
	case kindColor:
		return fmt.Sprintf("alfakit.NewColorPicker(%s)%s", name, required)
	}
	return fmt.Sprintf("alfakit.NewTextInput(%s)%s%s", name, maxLength, required)
}

// tableColumn is a column's table column.
func tableColumn(c column) string {
	name := strconv.Quote(c.name)
	switch c.kind {
	case kindRelation:
		return fmt.Sprintf("alfakit.NewTextColumn(%q).Label(%q).Sortable()", c.relation.name+"."+c.relation.title, headline(c.relation.name))
	case kindBoolean:
		return fmt.Sprintf("alfakit.NewIconColumn(%s).Boolean()", name)
	case kindText, kindRichText:
		return fmt.Sprintf("alfakit.NewTextColumn(%s).Limit(50)", name)
	case kindDate:
		return fmt.Sprintf("alfakit.NewTextColumn(%s).Date().Sortable()", name)
	case kindDateTime:
		if c.name == "created_at" || c.name == "updated_at" {
			return fmt.Sprintf("alfakit.NewTextColumn(%s).DateTime().Sortable().ToggledHiddenByDefault()", name)
		}
		return fmt.Sprintf("alfakit.NewTextColumn(%s).DateTime().Sortable()", name)
	case kindTime:
		return fmt.Sprintf("alfakit.NewTextColumn(%s).Time().Sortable()", name)
	case kindInteger, kindDecimal:
		return fmt.Sprintf("alfakit.NewTextColumn(%s).Numeric().Sortable()", name)
	case kindImage:
		return fmt.Sprintf("alfakit.NewImageColumn(%s)", name)
	case kindColor:
		return fmt.Sprintf("alfakit.NewColorColumn(%s)", name)
	}
	return fmt.Sprintf("alfakit.NewTextColumn(%s).Searchable().Sortable()", name)
}

// entry is a column's infolist entry ("" for none).
func entry(c column) string {
	name := strconv.Quote(c.name)
	switch c.kind {
	case kindPassword, kindKey:
		return ""
	case kindRelation:
		return fmt.Sprintf("alfakit.NewTextEntry(%q).Label(%q)", c.relation.name+"."+c.relation.title, headline(c.relation.name))
	case kindBoolean:
		return fmt.Sprintf("alfakit.NewIconEntry(%s).Boolean()", name)
	case kindRichText:
		return fmt.Sprintf("alfakit.NewTextEntry(%s).HTML().ColumnSpanFull()", name)
	case kindText:
		return fmt.Sprintf("alfakit.NewTextEntry(%s).ColumnSpanFull()", name)
	case kindJSON:
		return fmt.Sprintf("alfakit.NewKeyValueEntry(%s).ColumnSpanFull()", name)
	case kindDate:
		return fmt.Sprintf("alfakit.NewTextEntry(%s).Date()", name)
	case kindDateTime:
		return fmt.Sprintf("alfakit.NewTextEntry(%s).DateTime()", name)
	case kindInteger, kindDecimal:
		return fmt.Sprintf("alfakit.NewTextEntry(%s).Numeric()", name)
	case kindImage:
		return fmt.Sprintf("alfakit.NewImageEntry(%s)", name)
	case kindColor:
		return fmt.Sprintf("alfakit.NewColorEntry(%s)", name)
	}
	return fmt.Sprintf("alfakit.NewTextEntry(%s)", name)
}

// entryColumns are the columns of a generated infolist.
func entryColumns(info tableInfo) []column {
	var out []column
	for _, c := range info.columns {
		if c.name != "remember_token" && c.name != "deleted_at" {
			out = append(out, c)
		}
	}
	return out
}

// sourceChain is what a generated source declares after NewTableSource: belongs-to
// relationships and soft deletes.
func sourceChain(info tableInfo) string {
	var chain strings.Builder
	for _, c := range info.columns {
		if c.relation != nil {
			fmt.Fprintf(&chain, ".\n\tBelongsTo(%q, %q, %q, %q)", c.relation.name, c.relation.table, c.name, c.relation.title)
		}
	}
	if info.softDeletes() {
		chain.WriteString(".\n\tSoftDeletes()")
	}
	return chain.String()
}

// lines indents code lines and ends each with a comma, as arguments of a call.
func lines(code []string, indent int) string {
	pad := strings.Repeat("\t", indent)
	var out []string
	for _, line := range code {
		if line != "" {
			out = append(out, pad+line+",")
		}
	}
	return strings.Join(out, "\n")
}
