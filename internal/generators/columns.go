package generators

import (
	"cmp"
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
	kind     kind
	length   int
	relation *relation
	// literal is the column's literal default as Go code (`true`, `0`, `"draft"`), for the
	// field's Default; "" for none.
	literal string
	// uniqueIn is the column's table when a unique index covers the column alone (PHP's
	// ModelInspector: unique, not primary, one column), else "".
	uniqueIn string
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

// timestamps reports whether the table has `created_at` and `updated_at`.
func (t tableInfo) timestamps() bool { return t.has("created_at") && t.has("updated_at") }

// titleAttributes are tried, in order, for relationship selects and record titles (the PHP
// generator's ModelInspector::TITLE_ATTRIBUTES).
var titleAttributes = []string{"name", "title", "label", "full_name", "email", "subject", "slug", "code"}

// titleAttribute is the column that names a record: name, title, label, email….
func (t tableInfo) titleAttribute() string {
	for _, name := range titleAttributes {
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
	jsonColumns, err := mariaDBJSONColumns(ctx, table)
	if err != nil {
		return tableInfo{}, false, err
	}
	indexes, err := schema.Indexes(ctx, table)
	if err != nil {
		return tableInfo{}, false, err
	}
	unique := map[string]bool{}
	for _, index := range indexes {
		if index.Unique && !index.Primary && len(index.Columns) == 1 {
			unique[index.Columns[0]] = true
		}
	}
	info := tableInfo{table: table}
	for _, c := range columns {
		if jsonColumns[c.Name] {
			c.Type = "json"
		}
		described := describe(ctx, c, keys)
		if unique[c.Name] {
			described.uniqueIn = table
		}
		info.columns = append(info.columns, described)
	}
	return info, true, nil
}

// mariaDBJSONColumns are the columns MariaDB reports as `longtext` that are JSON: MariaDB's
// `json` is an alias of `longtext` with a `json_valid(column)` check, where MySQL 8,
// PostgreSQL and SQLite report `json` itself.
func mariaDBJSONColumns(ctx context.Context, table string) (map[string]bool, error) {
	conn := db.From(ctx)
	if conn.Dialect() != db.MariaDB {
		return nil, nil
	}
	rows, err := conn.QueryContext(ctx, "select check_clause from information_schema.check_constraints where constraint_schema = database() and table_name = ?", table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var clause string
		if err := rows.Scan(&clause); err != nil {
			return nil, err
		}
		if match := jsonCheck.FindStringSubmatch(clause); match != nil {
			found[match[1]] = true
		}
	}
	return found, rows.Err()
}

var jsonCheck = regexp.MustCompile("(?i)^\\s*json_valid\\(`([^`]+)`\\)\\s*$")

// describe decides what a column becomes.
func describe(ctx context.Context, c db.ColumnInfo, keys []db.ForeignKeyInfo) column {
	col := column{name: c.Name, typeName: c.Type, nullable: c.Nullable, length: length(c.Type)}
	if c.Name == "id" || c.AutoIncrement {
		col.kind = kindKey
		return col
	}
	if rel := relationOf(ctx, c.Name, keys); rel != nil {
		col.kind, col.relation = kindRelation, rel
		return col
	}
	col.kind = kindOf(c.Name, c.Type)
	if c.Default != nil {
		col.literal = defaultLiteral(*c.Default, col.kind)
	}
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
	// The name rules of the PHP generator's ModelInspector::kind.
	switch {
	case name == "password":
		return kindPassword
	case strings.Contains(name, "email"):
		return kindEmail
	case containsAny(name, "image", "avatar", "photo", "logo", "picture", "thumbnail"):
		return kindImage
	case containsAny(name, "color", "colour"):
		return kindColor
	case endsWithWord(name, "url", "website", "link"):
		return kindURL
	}
	return kindString
}

func containsAny(name string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

// defaultLiteral is a column's literal default as Go code for a field's Default, as the PHP
// generator's ModelInspector::defaultValue reads it: booleans, numbers and strings. "" for a
// NULL or empty default, an expression the database evaluates (CURRENT_TIMESTAMP, now(),
// nextval(…)), and kinds whose fields take no literal (relations, JSON, dates, files).
func defaultLiteral(raw string, k kind) string {
	switch k {
	case kindKey, kindRelation, kindJSON, kindDate, kindDateTime, kindTime, kindPassword, kindImage:
		return ""
	}
	value := strings.TrimSpace(raw)
	// PostgreSQL casts ('draft'::character varying).
	value = pgCast.ReplaceAllString(value, "")
	// Wrapping parentheses (SQLite).
	for len(value) >= 2 && value[0] == '(' && value[len(value)-1] == ')' {
		value = strings.TrimSpace(value[1 : len(value)-1])
	}
	quoted := strings.TrimPrefix(value, "N")
	switch {
	case len(quoted) >= 2 && quoted[0] == '\'' && quoted[len(quoted)-1] == '\'':
		value = strings.ReplaceAll(quoted[1:len(quoted)-1], "''", "'")
	case value == "" || strings.EqualFold(value, "null"):
		return ""
	case isNumeric(value) || strings.EqualFold(value, "true") || strings.EqualFold(value, "false"):
	case strings.ContainsAny(value, "()") || dbExpression.MatchString(value):
		return ""
	}
	// Anything else is a string default MySQL reports without quotes.
	switch k {
	case kindBoolean:
		switch strings.ToLower(value) {
		case "1", "true", "t", "yes", "on", "b'1'":
			return "true"
		}
		// A false toggle is already off.
		return ""
	case kindInteger:
		if n, err := strconv.ParseInt(value, 10, 64); err == nil {
			return strconv.FormatInt(n, 10)
		}
		return ""
	case kindDecimal:
		if !isNumeric(value) {
			return ""
		}
		if strings.ContainsAny(strings.ToLower(value), ".e") {
			f, _ := strconv.ParseFloat(value, 64)
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
		n, _ := strconv.ParseInt(value, 10, 64)
		return strconv.FormatInt(n, 10)
	}
	if value == "" {
		return ""
	}
	return strconv.Quote(value)
}

var (
	pgCast       = regexp.MustCompile(`::[\w\s\[\]"]+$`)
	dbExpression = regexp.MustCompile(`(?i)^(current_(timestamp|date|time|user)|localtime(stamp)?|now|sysdate|uuid)$`)
)

func isNumeric(value string) bool {
	_, err := strconv.ParseFloat(value, 64)
	return err == nil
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
		if !slices.Contains([]kind{kindKey, kindPassword, kindText, kindRichText, kindJSON}, c.kind) && !slices.Contains([]string{"remember_token", "deleted_at", "email_verified_at"}, c.name) {
			out = append(out, c)
		}
	}
	visible := slices.ContainsFunc(out, func(c column) bool {
		return c.name != "created_at" && c.name != "updated_at" && c.kind != kindRelation && !strings.HasSuffix(c.name, "_id")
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

// field is a column's form field, as the PHP generator's ResourceCodeBuilder writes it.
func field(c column) string {
	name := strconv.Quote(c.name)
	required := ""
	if !c.nullable {
		required = ".Required()"
	}
	maxLength := ""
	if c.kind == kindString || c.kind == kindEmail || c.kind == kindURL {
		maxLength = fmt.Sprintf(".MaxLength(%d)", cmp.Or(c.length, 255))
	}
	defaults := ""
	if c.literal != "" {
		defaults = ".Default(" + c.literal + ")"
	}
	// A uniquely indexed integer, email or text column refuses a taken value, ignoring the
	// record's own on edit (PHP: `->unique(ignoreRecord: true)` on the same kinds).
	if c.uniqueIn != "" && (c.kind == kindInteger || c.kind == kindEmail || c.kind == kindString) {
		required += fmt.Sprintf(".Unique(%q, %q)", c.uniqueIn, c.name)
	}
	switch c.kind {
	case kindRelation:
		return fmt.Sprintf("alfakit.NewSelect(%s).Relationship(%q, %q).Searchable().Preload()%s", name, c.relation.name, c.relation.title, required)
	case kindBoolean:
		return fmt.Sprintf("alfakit.NewToggle(%s)%s", name, defaults)
	case kindRichText:
		return fmt.Sprintf("alfakit.NewRichEditor(%s)%s.ColumnSpanFull()", name, required)
	case kindText:
		return fmt.Sprintf("alfakit.NewTextarea(%s)%s%s.ColumnSpanFull()", name, required, defaults)
	case kindJSON:
		return fmt.Sprintf("alfakit.NewKeyValue(%s).ColumnSpanFull()", name)
	case kindDate:
		return fmt.Sprintf("alfakit.NewDatePicker(%s)%s", name, required)
	case kindDateTime:
		return fmt.Sprintf("alfakit.NewDateTimePicker(%s)%s", name, required)
	case kindTime:
		return fmt.Sprintf("alfakit.NewTimePicker(%s)%s", name, required)
	case kindInteger:
		return fmt.Sprintf("alfakit.NewTextInput(%s).Integer()%s%s", name, required, defaults)
	case kindDecimal:
		return fmt.Sprintf("alfakit.NewTextInput(%s).Numeric()%s%s", name, required, defaults)
	case kindEmail:
		return fmt.Sprintf("alfakit.NewTextInput(%s).Email()%s%s%s", name, maxLength, required, defaults)
	case kindPassword:
		return fmt.Sprintf("alfakit.NewTextInput(%s).Password().Revealable()%s", name, required)
	case kindURL:
		return fmt.Sprintf("alfakit.NewTextInput(%s).URL()%s%s%s", name, maxLength, required, defaults)
	case kindImage:
		// On the public disk, which ImageColumn and ImageEntry load from (`/storage/…`): PHP's
		// generator writes no disk because PHP's default disk is `public`
		// (`alfakit.default_filesystem_disk`); Laravel Go's default disk is private.
		return fmt.Sprintf("alfakit.NewFileUpload(%s).Image().Disk(\"public\")%s", name, required)
	case kindColor:
		return fmt.Sprintf("alfakit.NewColorPicker(%s)%s%s", name, required, defaults)
	}
	return fmt.Sprintf("alfakit.NewTextInput(%s)%s%s%s", name, maxLength, required, defaults)
}

// tableColumn is a column's table column, as the PHP generator's ResourceCodeBuilder writes
// it (a time column is a Time column here).
func tableColumn(c column) string {
	name := strconv.Quote(c.name)
	switch c.kind {
	case kindRelation:
		return fmt.Sprintf("alfakit.NewTextColumn(%q).Label(%q).Searchable().Sortable()", c.relation.name+"."+c.relation.title, headline(c.relation.name))
	case kindBoolean:
		return fmt.Sprintf("alfakit.NewIconColumn(%s).Boolean()", name)
	case kindText:
		return fmt.Sprintf("alfakit.NewTextColumn(%s).Limit(50)", name)
	case kindRichText:
		// Listed as plain text: the stored HTML's tags would show otherwise.
		return fmt.Sprintf("alfakit.NewTextColumn(%s).FormatStateUsing(alfakit.StripTagsState).Limit(50)", name)
	case kindJSON, kindPassword:
		return fmt.Sprintf("alfakit.NewTextColumn(%s).ToggledHiddenByDefault()", name)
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
	if slices.Contains([]string{"name", "title", "email", "slug"}, c.name) {
		return fmt.Sprintf("alfakit.NewTextColumn(%s).Searchable().Sortable()", name)
	}
	return fmt.Sprintf("alfakit.NewTextColumn(%s).Searchable()", name)
}

// filter is a column's table filter ("" for none): a relationship's records, or yes / no /
// all for a boolean (the PHP generator's default filters).
func filter(c column) string {
	switch c.kind {
	case kindRelation:
		return fmt.Sprintf("alfakit.NewSelectFilter(%q).Relationship(%q).Searchable().Preload()", c.name, c.relation.name)
	case kindBoolean:
		return fmt.Sprintf("alfakit.NewTernaryFilter(%q)", c.name)
	}
	return ""
}

// filters are a generated table's filters: one per relationship and boolean column, and the
// trashed filter with soft deletes.
func filters(info tableInfo, softDeletes bool) []string {
	var out []string
	for _, c := range info.columns {
		if code := filter(c); code != "" {
			out = append(out, code)
		}
	}
	if softDeletes {
		out = append(out, "alfakit.NewTrashedFilter()")
	}
	return out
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
		if c.kind != kindKey && c.kind != kindPassword && c.name != "remember_token" && c.name != "deleted_at" {
			out = append(out, c)
		}
	}
	return out
}

// sourceChain is what a generated source declares after NewTableSource: belongs-to
// relationships, casts, soft deletes and timestamps.
func sourceChain(info tableInfo) string {
	var chain strings.Builder
	for _, c := range info.columns {
		if c.relation != nil {
			fmt.Fprintf(&chain, ".\n\tBelongsTo(%q, %q, %q, %q)", c.relation.name, c.relation.table, c.name, c.relation.title)
		}
	}
	chain.WriteString(castChain(info, ".\n\t"))
	if info.softDeletes() {
		chain.WriteString(".\n\tSoftDeletes()")
	}
	if !info.timestamps() {
		chain.WriteString(".\n\tWithoutTimestamps()")
	}
	return chain.String()
}

// castChain casts a table's booleans (SQLite and MySQL store 0 and 1) and JSON columns (the
// KeyValue fields edit maps), each call after sep.
func castChain(info tableInfo, sep string) string {
	var chain strings.Builder
	for _, c := range info.columns {
		switch c.kind {
		case kindBoolean:
			fmt.Fprintf(&chain, "%sCast(%q, alfakit.CastBoolean)", sep, c.name)
		case kindJSON:
			fmt.Fprintf(&chain, "%sCast(%q, alfakit.CastJSON)", sep, c.name)
		}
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
