package alfakit

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/validation/rule"

	"github.com/alfasixbh/alfakit-go/internal/testdb"
)

// The table fixtures (testdata/fixtures/tables) ran the PHP package over a seeded SQLite
// database (tables/README.md, "Seed data"). These tests seed the same rows into a SQLite
// file, render the same table through TableSource, and compare the JSON, which covers the
// SQL each state runs (search, filters, sort, groups, summaries) by the records it keeps.

const fixtureNow = "2026-01-15 12:00:00"

// createFixtureTables creates the fixtures' tables with the schema builder, so they get each
// database's own types (a boolean is `boolean` on PostgreSQL, `tinyint(1)` elsewhere).
func createFixtureTables(ctx context.Context) error {
	for _, create := range []func() error{
		func() error {
			return schema.Create(ctx, "users", func(table *schema.Blueprint) {
				table.ID()
				table.String("name")
				table.String("email")
				table.String("password")
				table.DateTime("created_at").Nullable()
				table.DateTime("updated_at").Nullable()
			})
		},
		func() error {
			return schema.Create(ctx, "categories", func(table *schema.Blueprint) {
				table.ID()
				table.String("name")
				table.String("slug")
				table.DateTime("created_at").Nullable()
				table.DateTime("updated_at").Nullable()
			})
		},
		func() error {
			return schema.Create(ctx, "posts", func(table *schema.Blueprint) {
				table.ID()
				table.String("title")
				table.String("slug").Nullable()
				table.Integer("author_id").Nullable()
				table.Integer("category_id").Nullable()
				table.Boolean("is_published").Default(false)
				table.Integer("rating").Nullable()
				table.String("status").Nullable()
				table.DateTime("published_at").Nullable()
				table.Text("content").Nullable()
				table.Text("meta").Nullable()
				table.Text("tags_list").Nullable()
				table.Text("images").Nullable()
				table.DateTime("created_at").Nullable()
				table.DateTime("updated_at").Nullable()
				table.DateTime("deleted_at").Nullable()
			})
		},
		func() error {
			return schema.Create(ctx, "comments", func(table *schema.Blueprint) {
				table.ID()
				table.Integer("post_id")
				table.String("author_name")
				table.Text("body")
				table.Integer("sort").Nullable()
				table.DateTime("created_at").Nullable()
				table.DateTime("updated_at").Nullable()
			})
		},
	} {
		if err := create(); err != nil {
			return err
		}
	}
	return nil
}

// fixtureDB opens a database (testdb: SQLite by default) with the fixtures' seed and returns a context bound to it.
func fixtureDB(t *testing.T) context.Context {
	t.Helper()
	conn := testdb.Open(t)
	ctx := conn.Context(context.Background())
	exec := func(statement string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, statement, args...); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := createFixtureTables(ctx); err != nil {
		t.Fatal(err)
	}
	for _, user := range [][2]string{{"Ada", "ada@example.com"}, {"Bob", "bob@example.com"}} {
		exec(`insert into users (name, email, password, created_at, updated_at) values (?, ?, 'x', ?, ?)`, user[0], user[1], fixtureNow, fixtureNow)
	}
	for _, category := range [][2]string{{"News", "news"}, {"Art", "art"}} {
		exec(`insert into categories (name, slug, created_at, updated_at) values (?, ?, ?, ?)`, category[0], category[1], fixtureNow, fixtureNow)
	}
	type post struct {
		title                      string
		author, category, rating   any
		published                  bool
		status                     string
		publishedAt, content, meta any
		tags, images               any
	}
	for _, p := range []post{
		{"Alpha", 1, 1, 5, true, "published", "2026-01-05 10:00:00", "First **post**", `{"color":"red","priority":2}`, `["php","laravel"]`, `["posts/a.jpg","https://cdn.example.com/b.png"]`},
		{"Beta", 2, 2, 3, false, "draft", nil, nil, nil, `["rust"]`, nil},
		{"Gamma", 1, 2, 1, true, "draft", "2026-02-01 09:00:00", "Third", `{"color":"blue"}`, `[]`, `[]`},
		{"Delta", nil, nil, nil, false, "archived", nil, nil, nil, nil, nil},
		{"Epsilon 50%_off", 2, 1, 4, true, "published", "2026-01-10 08:30:00", nil, nil, nil, nil},
		{"Zeta (trashed)", 1, 2, 2, false, "draft", nil, nil, nil, nil, nil},
	} {
		var deleted any
		if strings.HasPrefix(p.title, "Zeta") {
			deleted = fixtureNow
		}
		exec(`insert into posts (title, slug, author_id, category_id, is_published, rating, status, published_at, content, meta, tags_list, images, created_at, updated_at, deleted_at)
			values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.title, strings.ToLower(strings.Fields(p.title)[0]), p.author, p.category, p.published, p.rating, p.status, p.publishedAt,
			p.content, p.meta, p.tags, p.images, fixtureNow, fixtureNow, deleted)
	}
	for _, c := range []struct {
		post         int
		author, body string
		sort         int
	}{{1, "Carol", "Nice", 1}, {1, "Dan", "Great", 2}, {1, "Eve", "Meh", 3}, {2, "Finn", "Ok", 1}} {
		exec(`insert into comments (post_id, author_name, body, sort, created_at, updated_at) values (?, ?, ?, ?, ?, ?)`, c.post, c.author, c.body, c.sort, fixtureNow, fixtureNow)
	}
	return ctx
}

// fixturePostsSource is the posts table as the PHP Post model reads it (soft deletes,
// casts, relationships). Saves leave the timestamps alone: date.Now needs an application
// context, and no fixture reads them.
func fixturePostsSource() *TableSource {
	return NewTableSource("posts").WithoutTimestamps().SoftDeletes().
		BelongsTo("author", "users", "author_id", "name").
		BelongsTo("category", "categories", "category_id", "name").
		Cast("is_published", CastBoolean).Cast("meta", CastJSON).Cast("tags_list", CastJSON).Cast("images", CastJSON)
}

func fixtureCommentsSource() *TableSource {
	return NewTableSource("comments").WithoutTimestamps().BelongsTo("post", "posts", "post_id", "title")
}

// tableFixtures renders tables against the seeded database.
type tableFixtures struct {
	t     *testing.T
	ctx   context.Context
	cases map[string]map[string]fixtureCase
}

func newTableFixtures(t *testing.T) *tableFixtures {
	return &tableFixtures{t: t, ctx: fixtureDB(t), cases: map[string]map[string]fixtureCase{}}
}

func (f *tableFixtures) scope() *Scope {
	now, _ := time.Parse(time.DateTime, fixtureNow)
	s := NewScope("admin", PanelUser{Key: int64(1), Name: "Ada", Email: "ada@example.com"}).WithContext(f.ctx)
	s.Formatting.Now = now
	return s
}

func (f *tableFixtures) caseOf(file, name string) fixtureCase {
	f.t.Helper()
	if f.cases[file] == nil {
		f.cases[file] = loadCases(f.t, "tables/"+file+".json")
	}
	return caseOf(f.t, f.cases[file], name)
}

func stateOf(c fixtureCase) string {
	state, _ := c["state"].(string)
	return state
}

func (f *tableFixtures) render(table *Table, query string, source DataSource, partial bool) Map {
	f.t.Helper()
	state := ParseTableState(query, table.Identifier())
	state.LoadDeferred = partial
	schema, err := table.Load(f.ctx, source, state, f.scope())
	if err != nil {
		f.t.Fatal(err)
	}
	return schema
}

// table compares a table case: the whole table, or the keys the case picked.
func (f *tableFixtures) table(file, name string, table *Table) {
	f.t.Helper()
	f.tableOn(file, name, table, fixturePostsSource())
}

func (f *tableFixtures) tableOn(file, name string, table *Table, source DataSource) {
	f.t.Helper()
	c := f.caseOf(file, name)
	schema := f.render(table, stateOf(c), source, false)
	want := c["json"]
	if keys, ok := postgresNullKeys[file+" / "+name]; ok && db.From(f.ctx).Dialect() == db.Postgres {
		want = nullsAtTheOtherEnd(want, keys)
	}
	f.compareTable(file+" / "+name, schema, want)
}

// postgresNullKeys are the cases that order by a column some seeded posts leave empty, and
// those posts' keys. PostgreSQL sorts NULL last going up and first going down; SQLite and
// MySQL, where the PHP fixtures come from, do the opposite, and the PHP package (like
// Laravel) leaves each database's order alone. On PostgreSQL these rows, and their "No
// value" group, are expected at the other end.
var postgresNullKeys = map[string][]string{
	"Table / sort: requested column":                            {"4"},      // rating
	"Table / sort: relationship column (correlated sub-select)": {"4"},      // author.name
	"Table / sort: defaultSort on a column that is not shown":   {"2", "4"}, // published_at
	"Table / groups: defaultGroup(Group) adds it to the groups": {"4"},      // rating
	"Table / groups: by relationship":                           {"4"},      // author.name
}

// nullsAtTheOtherEnd moves the records with the given keys, and the group whose key is
// empty, from the start of their lists to the end or from the end to the start.
func nullsAtTheOtherEnd(want any, keys []string) any {
	expected, ok := want.(map[string]any)
	if !ok {
		return want
	}
	moved := map[string]any{}
	for name, value := range expected {
		moved[name] = value
	}
	move := func(list []any, empty func(item map[string]any) bool) []any {
		var rows, nulls []any
		for _, item := range list {
			if object, ok := item.(map[string]any); ok && empty(object) {
				nulls = append(nulls, item)
			} else {
				rows = append(rows, item)
			}
		}
		if len(nulls) == 0 || len(rows) == 0 {
			return list
		}
		if first, ok := list[0].(map[string]any); ok && empty(first) {
			return append(rows, nulls...)
		}
		return append(nulls, rows...)
	}
	if records, ok := expected["records"].([]any); ok {
		moved["records"] = move(records, func(record map[string]any) bool { return slices.Contains(keys, fmt.Sprint(record["key"])) })
	}
	if groups, ok := expected["recordGroups"].([]any); ok {
		moved["recordGroups"] = move(groups, func(group map[string]any) bool { return group["key"] == "" || group["key"] == nil })
	}
	return moved
}

func (f *tableFixtures) compareTable(what string, schema Map, want any) {
	f.t.Helper()
	expected, _ := want.(map[string]any)
	if expected["type"] == "Table" {
		assertTableJSON(f.t, what, schema, expected)
		return
	}
	got := Map{}
	for key := range expected {
		got[key] = schema[key]
	}
	assertTableJSON(f.t, what, got, expected)
}

// column compares a column case: the column wrapped in a table sorted by id, its schema
// and each record's cell.
func (f *tableFixtures) column(file, name string, column Column) {
	f.t.Helper()
	c := f.caseOf(file, name)
	schema := f.render(posts().Columns(column).DefaultSort("id", "asc"), stateOf(c), fixturePostsSource(), false)
	cells := []Map{}
	for _, record := range schema["records"].([]Map) {
		cells = append(cells, Map{"key": record["key"], "cell": record["cells"].(Map)[column.Name()]})
	}
	view := Map{"column": schema["columns"].([]Map)[0], "cells": cells}
	expected, _ := c["json"].(map[string]any)
	for key := range expected {
		if key != "column" && key != "cells" {
			view[key] = schema[key]
		}
	}
	assertTableJSON(f.t, file+" / "+name, view, expected)
}

// filter compares a filter case: the filter wrapped in a table of titles sorted by id, its
// state and indicators, and the records it keeps.
func (f *tableFixtures) filter(file, name string, filter TableFilter) {
	f.t.Helper()
	c := f.caseOf(file, name)
	schema := f.render(posts().Columns(NewTextColumn("title")).Filters(filter).DefaultSort("id", "asc"), stateOf(c), fixturePostsSource(), false)
	keys := []any{}
	for _, record := range schema["records"].([]Map) {
		keys = append(keys, record["key"])
	}
	view := Map{"filter": schema["filters"].([]Map)[0], "filterState": schema["filterState"], "filterIndicators": schema["filterIndicators"], "recordKeys": keys}
	assertTableJSON(f.t, file+" / "+name, view, c["json"])
}

// posts is a table of posts as the fixtures' wrapper builds it.
func posts() *Table { return NewTable().ModelLabel("post") }

func titleColumn() Column { return NewTextColumn("title") }

func statuses() []Option {
	return []Option{{Value: "draft", Label: "Draft"}, {Value: "published", Label: "Published"}}
}

func noopBulk(name string) *Action {
	return NewBulkAction(name).Action(func(*ActionCall) (ActionResult, error) { return ActionResult{}, nil })
}

func published(c *Cell) any { return c.Record.Get("published_at") }

// TestTableStateFixtures compares the query-string reading with PHP's TableState (all
// cases but the partial-reload header, which the list page reads, and `cursor`, a
// pagination mode not ported).
func TestTableStateFixtures(t *testing.T) {
	fixture := loadCases(t, "tables/TableState.json")
	for name, c := range fixture {
		if name == "loadDeferred from the Inertia partial header" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			identifier := ""
			if name == "identifier prefix" {
				identifier = "posts"
			}
			state := ParseTableState(stateOf(c), identifier)
			orNil := func(text string) any {
				if text == "" {
					return nil
				}
				return text
			}
			var group, toggled any
			if state.HasGroup {
				group = state.Group
			}
			if state.HasToggledColumns {
				toggled = state.ToggledColumns
			}
			got := Map{
				"filtersRestored": false, "sortColumn": orNil(state.Sort), "sortDirection": orNil(state.Direction),
				"search": orNil(state.Search), "filters": state.Filters, "columnSearches": state.ColumnSearches,
				"page": state.Page, "perPage": orNil(state.PerPage), "toggledColumns": toggled, "loadDeferred": false,
				"group": group, "groupDirection": orNil(state.GroupDirection), "present": list(state.Present), "reordering": state.Reordering,
			}
			assertTableJSON(t, "state", got, without(c["json"].(map[string]any), "cursor"))
		})
	}
}

// TestTableFixtures compares tables with the PHP package's JSON for the same rows. Not
// ported (cases left out): query/context closures and context(), virtualize options,
// searchUsing, defaultSort closures, simple/cursor/load-more/infinite-scroll pagination,
// filtersFormSchema, toolbarActions and modifyUngroupedRecordActionsUsing, record action
// position combos, selectGroupsOnly, live updates, column manager with toggleable columns,
// trigger action styling, reorderable(condition), groupsOnly, deferTotals, content layouts,
// spreadsheet, records() tables and views. "actions: hidden bulk actions" and
// "deselectAllRecordsWhenFiltered(false)" are covered above.
func TestTableFixtures(t *testing.T) {
	f := newTableFixtures(t)

	// defaults, labels, columns
	f.table("Table", "minimal (no sort: primary key desc)", posts().Columns(titleColumn()))
	f.table("Table", "model() instead of query()", posts().Columns(titleColumn()).DefaultSort("title", "asc"))
	f.table("Table", "pushColumns after columns", posts().Columns(titleColumn()).PushColumns(NewTextColumn("status")).DefaultSort("id", "asc"))
	f.table("Table", "toggleable columns, default visibility", posts().DefaultSort("id", "asc").Columns(titleColumn(),
		NewTextColumn("status").Toggleable(), NewTextColumn("rating").ToggledHiddenByDefault(), NewTextColumn("slug").Hidden()))
	f.table("Table", "toggled columns from the query string", posts().DefaultSort("id", "asc").Columns(titleColumn(),
		NewTextColumn("status").Toggleable(), NewTextColumn("rating").ToggledHiddenByDefault()))
	f.table("Table", "empty columns key hides every toggleable column", posts().DefaultSort("id", "asc").Columns(titleColumn(), NewTextColumn("status").Toggleable()))
	f.table("Table", "modelLabel and pluralModelLabel", NewTable(titleColumn()).ModelLabel("article").PluralModelLabel("articles").DefaultSort("id", "asc"))
	f.table("Table", "modelLabel only (plural derived)", NewTable(titleColumn()).ModelLabel("person").DefaultSort("id", "asc"))
	f.table("Table", "heading and description", posts().Columns(titleColumn()).Heading("Latest posts").Description("Everything published").DefaultSort("id", "asc"))
	f.table("Table", "queryStringIdentifier prefixes state keys", posts().QueryStringIdentifier("posts").Columns(NewTextColumn("title").Searchable().Sortable()).Paginated(2, 5))
	f.table("Table", "virtualize(false)", posts().Columns(titleColumn()).Virtualize(0).DefaultSort("id", "asc"))

	// search
	searched := func() []Column {
		return []Column{NewTextColumn("title").Searchable(), NewTextColumn("content").Searchable(), NewTextColumn("author.name").Searchable()}
	}
	searchedTitle := func() *Table { return posts().Columns(NewTextColumn("title").Searchable()).DefaultSort("id", "asc") }
	f.table("Table", "search: split terms (default), every term must match some column", posts().Columns(searched()...).DefaultSort("id", "asc"))
	f.table("Table", "search: splitSearchTerms(false) searches the phrase", posts().Columns(searched()...).SplitSearchTerms(false).DefaultSort("id", "asc"))
	f.table("Table", "search: surrounding whitespace is trimmed, blank is no search", posts().Columns(searched()...).DefaultSort("id", "asc"))
	f.table("Table", "search: like wildcards are escaped", searchedTitle())
	f.table("Table", "search: case (sqlite like is case-insensitive for ASCII)", searchedTitle())
	f.table("Table", "search: hidden searchable column is not searched", posts().Columns(NewTextColumn("title").Searchable(), NewTextColumn("slug").Searchable().Hidden()).DefaultSort("id", "asc"))
	f.table("Table", "search: table searchable([attributes]) adds unshown attributes", posts().Columns(titleColumn()).SearchAttributes("slug", "author.email").DefaultSort("id", "asc"))
	f.table("Table", "search: searchable(false) disables it", searchedTitle().Searchable(false))
	f.table("Table", "search: searchable(true) without searchable columns shows input, searches nothing", posts().Columns(titleColumn()).Searchable(true).DefaultSort("id", "asc"))
	f.table("Table", "search: placeholder, debounce, on blur", searchedTitle().SearchPlaceholder("Find posts").SearchDebounce(250).SearchOnBlur())
	f.table("Table", "column search: whole phrase by default", posts().Columns(NewTextColumn("title").SearchableIndividually(true), NewTextColumn("author.name").SearchableIndividually(false)).DefaultSort("id", "asc"))
	f.table("Table", "column search: splitIndividualSearchTerms on the table", posts().Columns(NewTextColumn("title").SearchableIndividually(true)).SplitIndividualSearchTerms(true).DefaultSort("id", "asc"))
	f.table("Table", "column search: unknown, hidden or non-individual columns are ignored", posts().Columns(NewTextColumn("title").Searchable(), NewTextColumn("slug").SearchableIndividually(true).Hidden()).DefaultSort("id", "asc"))

	// sort
	sortable := func() *Table {
		return posts().Columns(NewTextColumn("title").Sortable(), NewTextColumn("author.name").Sortable(), NewTextColumn("rating").Sortable(), NewTextColumn("status"))
	}
	f.table("Table", "sort: requested column", sortable())
	f.table("Table", "sort: relationship column (correlated sub-select)", sortable())
	f.table("Table", "sort: unsortable column falls back to defaultSort", sortable().DefaultSort("title", "desc"))
	f.table("Table", "sort: invalid direction becomes asc", sortable())
	f.table("Table", "sort: defaultSort on a column that is not shown", posts().Columns(titleColumn()).DefaultSort("published_at", "desc"))
	f.table("Table", "sort: defaultSortOptionLabel", posts().Columns(NewTextColumn("title").Sortable()).DefaultSortOptionLabel("Newest first"))
	f.table("Table", "sort: defaultKeySort(false)", posts().Columns(NewTextColumn("title").Sortable()).DefaultSort("status", "asc").DefaultKeySort(false))

	// pagination
	f.table("Table", "pagination: page 2 of 2-per-page", posts().Columns(titleColumn()).PaginationPageOptions(2, 5, "all").DefaultSort("id", "asc"))
	f.table("Table", "pagination: perPage not in options falls back", posts().Columns(titleColumn()).Paginated(2, 5).DefaultSort("id", "asc"))
	f.table("Table", "pagination: perPage=all", posts().Columns(titleColumn()).PaginationPageOptions(2, "all").DefaultSort("id", "asc"))
	f.table("Table", "pagination: page past the end shows the last page", posts().Columns(titleColumn()).Paginated(2).DefaultSort("id", "asc"))
	f.table("Table", "pagination: paginated(false)", posts().Columns(titleColumn()).Unpaginated().DefaultSort("id", "asc"))
	f.table("Table", "pagination: paginated([3, 6]) sets options", posts().Columns(titleColumn()).Paginated(3, 6).DefaultSort("id", "asc"))
	f.table("Table", "pagination: defaultPaginationPageOption", posts().Columns(titleColumn()).Paginated(2, 4).DefaultPerPage(4).DefaultSort("id", "asc"))
	f.table("Table", "pagination: extremePaginationLinks", posts().Columns(titleColumn()).ExtremePaginationLinks().DefaultSort("id", "asc"))

	// filters on the table
	twoFilters := func() []TableFilter {
		return []TableFilter{NewSelectFilter("status").Options(statuses()...), NewTernaryFilter("is_published")}
	}
	withFilters := func() *Table { return posts().Columns(titleColumn()).Filters(twoFilters()...).DefaultSort("id", "asc") }
	f.table("Table", "filters: default layout and state", withFilters())
	for name, layout := range map[string]string{
		"filters: layout AboveContent": "above-content", "filters: layout AboveContentCollapsible": "above-content-collapsible",
		"filters: layout BelowContent": "below-content", "filters: layout Modal": "modal", "filters: layout BeforeContent": "before-content",
		"filters: layout BeforeContentCollapsible": "before-content-collapsible", "filters: layout AfterContent": "after-content",
		"filters: layout AfterContentCollapsible": "after-content-collapsible", "filters: filtersLayout(string)": "modal",
	} {
		f.table("Table", name, withFilters().FiltersLayout(layout).Paginated(2))
	}
	f.table("Table", "filters: form columns, width, max height", withFilters().FiltersFormColumns(2).FiltersFormWidth("4xl").FiltersFormMaxHeight("400px"))
	f.table("Table", "filters: form columns array, width string, invalid max height dropped",
		withFilters().FiltersFormColumns(Columns{"sm": 2, "xl": 3}).FiltersFormWidth("2xl").FiltersFormMaxHeight("400px; color: red"))
	f.table("Table", "filters: hiddenFilterIndicators + deferFilters", withFilters().HiddenFilterIndicators().DeferFilters())
	f.table("Table", "filters: pushFilters", posts().Columns(titleColumn()).Filters(NewTernaryFilter("is_published")).PushFilters(NewTrashedFilter()).DefaultSort("id", "asc"))
	publishedDefault := func() *SelectFilter {
		return NewSelectFilter("status").Options(statuses()...).Default(FilterState{"value": "published"})
	}
	f.table("Table", "filters: default applies until filters are given", posts().Columns(titleColumn()).Filters(publishedDefault()).DefaultSort("id", "asc"))
	f.table("Table", "filters: any filters key drops defaults", posts().Columns(titleColumn()).Filters(publishedDefault(), NewTernaryFilter("is_published")).DefaultSort("id", "asc"))
	f.table("Table", "filters: filtersResetActionPosition header", withFilters().FiltersResetActionPosition("header"))
	f.table("Table", "filters: malformed filters state is ignored", withFilters())

	// actions, records, selection
	f.table("Table", "actions: actions() alias + recordActionsPosition(string)",
		posts().Columns(titleColumn()).RecordActions(NewAction("view").URL("/x")).RecordActionsPosition("after-cells").Paginated(2).DefaultSort("id", "asc"))
	f.table("Table", "actions: groupedBulkActions", posts().Columns(titleColumn()).BulkActions(NewBulkActionGroup(noopBulk("delete"), noopBulk("export"))).Paginated(2).DefaultSort("id", "asc"))
	f.table("Table", "actions: hidden bulk actions → not selectable", posts().Columns(titleColumn()).BulkActions(noopBulk("delete").Hidden()).Paginated(2).DefaultSort("id", "asc"))
	f.table("Table", "records: recordUrl, new tab, recordAction, recordClasses", posts().Columns(titleColumn()).DefaultSort("id", "asc").Paginated(2).
		RecordURL(func(r *Record) string { return "/posts/" + r.Text("slug") }).OpenRecordURLInNewTab().RecordClickAction("edit").
		RecordActions(NewAction("edit").Action(func(*ActionCall) (ActionResult, error) { return ActionResult{}, nil })).
		RecordClasses(func(r *Record) string {
			if r.Get("is_published") == true {
				return "bg-green-50"
			}
			return ""
		}))
	f.table("Table", "records: recordUrl(string, newTab) with unsafe URL", posts().Columns(titleColumn()).RecordURL(func(r *Record) string {
		if r.KeyString() == "1" {
			return "javascript:alert(1)"
		}
		return "/ok"
	}).OpenRecordURLInNewTab().Paginated(2).DefaultSort("id", "asc"))
	withBulk := func() *Table {
		return posts().Columns(titleColumn()).BulkActions(noopBulk("delete")).DefaultSort("id", "asc")
	}
	f.table("Table", "selection: selectable() without bulk actions", posts().Columns(titleColumn()).Selectable(true).Paginated(2).DefaultSort("id", "asc"))
	f.table("Table", "selection: selectable(false) with bulk actions", withBulk().Selectable(false).Paginated(2))
	f.table("Table", "selection: max, current page only, per-record check", withBulk().Paginated(5).MaxSelectableRecords(2).SelectCurrentPageOnly().
		CheckIfRecordIsSelectableUsing(func(r *Record) bool { return r.Text("status") != "archived" }))
	f.table("Table", "selection: deselectAllRecordsWhenFiltered(false) → no scope", withBulk().DeselectAllRecordsWhenFiltered(false).Paginated(2))
	f.table("Table", "selection: scope fingerprint includes activeTab", withBulk().Paginated(2))

	// appearance, empty state, deferred loading
	f.table("Table", "appearance: striped, stackedOnMobile, poll, loadingSkeleton", posts().Columns(titleColumn()).Striped().StackedOnMobile().Poll("5s").LoadingSkeleton().Paginated(2).DefaultSort("id", "asc"))
	f.table("Table", "appearance: poll() default interval", posts().Columns(titleColumn()).Poll("10s").Paginated(2).DefaultSort("id", "asc"))
	none := Compare("id", "<", 0)
	f.table("Table", "empty state: custom heading, description, icon, actions", posts().ModifyQueryUsing(none).Columns(titleColumn()).EmptyStateHeading("Nothing yet").
		EmptyStateDescription("Write your first post.").EmptyStateIcon("file-text").EmptyStateActions(NewAction("create").URL("/posts/create")))
	f.table("Table", "empty state: defaults with no rows", posts().ModifyQueryUsing(none).Columns(titleColumn()))
	f.table("Table", "deferLoading: first load has no records", posts().Columns(titleColumn()).DeferLoading().Paginated(2).DefaultSort("id", "asc"))
	deferred := f.caseOf("Table", "deferLoading: Inertia partial reload loads them")
	f.compareTable("deferLoading: Inertia partial reload loads them",
		f.render(posts().Columns(titleColumn()).DeferLoading().Paginated(2).DefaultSort("id", "asc"), "", fixturePostsSource(), true), deferred["json"])
	f.table("Table", "column manager: options ignored without toggleable/reorderable columns",
		posts().Columns(titleColumn()).ColumnManagerLayout("modal").ColumnManagerColumns(Columns{"md": 2}).Paginated(2).DefaultSort("id", "asc"))

	// reordering (comments)
	comments := func() *Table { return NewTable().ModelLabel("comment") }
	f.tableOn("Table", "reorderable: ordered by the reorder column", comments().Columns(NewTextColumn("author_name")).Reorderable("sort", "asc"), fixtureCommentsSource())
	f.tableOn("Table", "reorderable: requested sort wins", comments().Columns(NewTextColumn("author_name").Sortable()).Reorderable("sort", "asc"), fixtureCommentsSource())
	f.tableOn("Table", "reorderable: reordering mode is unpaginated", comments().Columns(NewTextColumn("author_name")).Reorderable("sort", "desc").Paginated(2), fixtureCommentsSource())
	f.tableOn("Table", "reorderable: paginatedWhileReordering", comments().Columns(NewTextColumn("author_name")).Reorderable("sort", "asc").PaginatedWhileReordering().Paginated(2), fixtureCommentsSource())
	f.table("Table", "reorderableColumns: no stored order", posts().Columns(titleColumn(), NewTextColumn("status"), NewTextColumn("rating")).ReorderableColumns().Paginated(2).DefaultSort("id", "asc"))

	// groups and summaries
	f.table("Table", "groups: available, none active", posts().Columns(titleColumn()).Groups(NewTableGroup("status"), NewTableGroup("author.name").Label("Author")).DefaultSort("id", "asc"))
	f.table("Table", "groups: grouped by status desc", posts().Columns(titleColumn()).GroupsBy("status").DefaultSort("id", "asc"))
	f.table("Table", "groups: defaultGroup with direction, collapsed by default", posts().Columns(titleColumn()).Groups(NewTableGroup("status").Collapsible()).
		DefaultGroup(NewTableGroup("status"), "desc").CollapsedGroupsByDefault().DefaultSort("id", "asc"))
	f.table("Table", "groups: defaultGroup(Group) adds it to the groups", posts().Columns(titleColumn()).DefaultGroup(NewTableGroup("rating"), "").DefaultSort("id", "asc"))
	f.table("Table", "groups: explicit empty group overrides the default", posts().Columns(titleColumn()).DefaultGroup(NewTableGroup("status"), "").DefaultSort("id", "asc"))
	f.table("Table", "groups: settings hidden ignore the request", posts().Columns(titleColumn()).GroupsBy("status", "rating").DefaultGroup(NewTableGroup("status"), "").
		GroupingSettingsHidden().GroupingDirectionSettingHidden().DefaultSort("id", "asc"))
	f.table("Table", "groups: by relationship", posts().Columns(titleColumn()).Groups(NewTableGroup("author.name").Label("Author")).DefaultSort("id", "asc"))
	f.table("Table", "summaries: page and all-table", posts().Columns(titleColumn(), NewTextColumn("rating").Summarize(NewSum(), NewAverage())).Paginated(2).DefaultSort("id", "asc"))
	f.table("Table", "summaries: page only when the page holds fewer rows", posts().Columns(NewTextColumn("rating").Summarize(NewSum())).DefaultSort("id", "asc"))
	f.table("Table", "summaries(pageCondition: false)", posts().Columns(NewTextColumn("rating").Summarize(NewSum())).Summaries(false, true).Paginated(2).DefaultSort("id", "asc"))
	f.table("Table", "summaries(allTableCondition: false)", posts().Columns(NewTextColumn("rating").Summarize(NewSum())).Summaries(true, false).Paginated(2).DefaultSort("id", "asc"))
	f.table("Table", "summaries: grouped rows carry group summaries", posts().Columns(NewTextColumn("rating").Summarize(NewSum())).GroupsBy("status").DefaultSort("id", "asc"))

	// session persistence
	persisted := f.caseOf("Table", "persistInSession: request state is stored")
	persisting := posts().Columns(NewTextColumn("title").Searchable().Sortable()).Filters(NewTernaryFilter("is_published")).PersistInSession().Paginated(2, 5)
	_, stored := persisting.ApplyPersistedState(ParseTableState(stateOf(persisted), ""), nil)
	assertTableJSON(t, "persisted state", Map{"stored": stored, "keys": persisting.persistedStateKeys(),
		"persistedState": f.render(persisting, stateOf(persisted), fixturePostsSource(), false)["persistedState"]}, persisted["json"])

	restored := f.caseOf("Table", "persist*InSession: stored state restores absent keys")
	restoring := posts().Columns(NewTextColumn("title").Searchable().Sortable(), NewTextColumn("status").Toggleable()).
		Filters(NewTernaryFilter("is_published")).GroupsBy("status").Paginated(2, 5).
		PersistFiltersInSession().PersistSearchInSession().PersistColumnSearchesInSession().PersistSortInSession().
		PersistRecordsPerPageInSession().PersistColumnsInSession().PersistGroupInSession()
	state, _ := restoring.ApplyPersistedState(ParseTableState(stateOf(restored), ""), map[string]any{
		"filters": map[string]any{"is_published": map[string]any{"value": "1"}}, "search": "a", "sort": []any{"title", "desc"},
		"perPage": float64(5), "columns": []any{}, "group": []any{"status", "desc"}, "columnSearch": []any{},
	})
	schema, err := restoring.Load(f.ctx, fixturePostsSource(), state, f.scope())
	if err != nil {
		t.Fatal(err)
	}
	f.compareTable("persist*InSession: stored state restores absent keys", schema, restored["json"])
}

// TestFilterFixtures compares filters (schema, state, indicators and the records they
// keep). Not ported: filters on hiddenOn/visibleOn contexts, excludeWhenResolvingRecord,
// modifyFormFieldUsing, applyToRecords and options on custom records, enum options,
// belongsToMany relationships, the currencies/languages/timezones helpers, and Filter forms
// with a DatePicker (not ported in forms).
func TestFilterFixtures(t *testing.T) {
	f := newTableFixtures(t)
	three := append(statuses(), Option{Value: "archived", Label: "Archived"})

	f.filter("SelectFilter", "options, single value", NewSelectFilter("status").Options(three...))
	f.filter("SelectFilter", "no value: inactive", NewSelectFilter("status").Options(three...))
	f.filter("SelectFilter", "multiple", NewSelectFilter("status").Options(three...).Multiple())
	f.filter("SelectFilter", "non-scalar values are ignored", NewSelectFilter("status").Options(three...).Multiple())
	f.filter("SelectFilter", "attribute() other column", NewSelectFilter("state").Label("State").Attribute("status").Options(three...))
	f.filter("SelectFilter", "searchable, native(false), preload, optionsLimit, placeholder, selectablePlaceholder(false)",
		NewSelectFilter("status").Options(three...).Searchable().Preload().Placeholder("Any status").SelectablePlaceholder(false))
	f.filter("SelectFilter", "relationship", NewSelectFilter("category").Relationship("category"))
	f.filter("SelectFilter", "relationship multiple with modifyQueryUsing", NewSelectFilter("author").Relationship("author").Multiple().Preload())
	f.filter("SelectFilter", "relationship hasEmptyOption: none selected", NewSelectFilter("author").Relationship("author").HasEmptyOption().EmptyRelationshipOptionLabel("No author"))
	f.filter("SelectFilter", "relationship hasEmptyOption(): none or a value", NewSelectFilter("author").Relationship("author").HasEmptyOption().Multiple())

	f.filter("TernaryFilter", "true", NewTernaryFilter("is_published"))
	f.filter("TernaryFilter", "false", NewTernaryFilter("is_published"))
	f.filter("TernaryFilter", "blank: inactive", NewTernaryFilter("is_published"))
	f.filter("TernaryFilter", "labels, placeholder, native(false), attribute", NewTernaryFilter("live").Attribute("is_published").TrueLabel("Live").FalseLabel("Hidden").Placeholder("Everything"))
	f.filter("TernaryFilter", "nullable: whereNotNull / whereNull", NewTernaryFilter("published_at").Nullable())
	f.filter("TernaryFilter", "boolean() after nullable()", NewTernaryFilter("rating").Nullable().Boolean())
	notArchived := func(q *ListQuery) { q.Constraints = append(q.Constraints, Compare("status", "!=", "archived")) }
	f.filter("TernaryFilter", "queries(true, false, blank)", NewTernaryFilter("rated").Queries(
		func(q *ListQuery) { q.Constraints = append(q.Constraints, Compare("rating", ">=", 3)) },
		func(q *ListQuery) { q.Constraints = append(q.Constraints, Compare("rating", "<", 3)) }, notArchived))
	f.filter("TernaryFilter", "queries blank applies without a value", NewTernaryFilter("rated").Queries(nil, nil, notArchived))

	f.filter("TrashedFilter", "blank: without trashed", NewTrashedFilter())
	f.filter("TrashedFilter", "with trashed", NewTrashedFilter())
	f.filter("TrashedFilter", "only trashed", NewTrashedFilter())
	f.filter("TrashedFilter", "custom name", NewTrashedFilterNamed("deleted"))
	f.tableOn("TrashedFilter", "on a model without soft deletes", NewTable(NewTextColumn("author_name")).ModelLabel("comment").Filters(NewTrashedFilter()).DefaultSort("id", "asc"), fixtureCommentsSource())

	featured := func(FilterState) []Constraint { return []Constraint{Compare("rating", ">=", 4)} }
	f.filter("Filter", "checkbox (default)", NewFilter("featured").Query(featured))
	f.filter("Filter", "inactive checkbox", NewFilter("featured").Query(featured))
	f.filter("Filter", "toggle()", NewFilter("featured").Toggle().Query(featured))
	f.filter("Filter", "checkbox() after toggle()", NewFilter("featured").Toggle().Checkbox())

	f.filter("BaseFilter", "columnSpan array", NewTernaryFilter("is_published").ColumnSpan(Map{"md": 2, "xl": "full"}))
	f.filter("BaseFilter", "label, columnSpan, default, indicateUsing (strings)", NewTernaryFilter("is_published").Label("Published?").ColumnSpan(2).
		Default(FilterState{"value": "1"}).IndicateUsing(func(state FilterState) []*Indicator {
		return []*Indicator{NewIndicator("Pub: " + phpString(state["value"]))}
	}))
	f.table("BaseFilter", "hidden filter is left out", posts().Columns(titleColumn()).Filters(NewTernaryFilter("is_published").Hidden(), NewTrashedFilter()).DefaultSort("id", "asc"))
	f.filter("BaseFilter", "query() closure with $data", NewFilter("rated").Form(NewTextInput("min").Numeric()).Query(func(state FilterState) []Constraint {
		return []Constraint{Compare("rating", ">=", state["min"])}
	}))
	f.filter("BaseFilter", "baseQuery() applies even when inactive", NewFilter("published_only").BaseQuery(func(FilterState) []Constraint {
		return []Constraint{Equals("is_published", true)}
	}))
	f.filter("Indicator", "label() override, removeField, removable(false)", NewTernaryFilter("is_published").IndicateUsing(func(FilterState) []*Indicator {
		return []*Indicator{NewIndicator("x").Label("Published only").RemoveField("value"), NewIndicator("Locked").Removable(false), NewIndicator("plain string")}
	}))
}

// TestColumnFixtures compares every column type's schema and cells. Not ported: label
// closures, hiddenOn/visibleOn table contexts, sortable/searchable query closures and
// closure conditions, nested relationship sorts, counts/exists/aggregate columns, Grid
// column spans, custom column subclasses, enum states (TextColumn/IconColumn/SelectColumn
// helpers), relationship lists (tags.name), editable TextColumns and the spreadsheet,
// remote select options, ImageColumn checkFileExistence and private disks.
func TestColumnFixtures(t *testing.T) {
	f := newTableFixtures(t)

	// TextColumn
	f.column("TextColumn", "plain", NewTextColumn("title"))
	f.column("TextColumn", "null state with placeholder", NewTextColumn("rating").Placeholder("n/a"))
	f.column("TextColumn", "badge, color closure, icon, iconPosition, iconColor", NewTextColumn("status").Badge().ColorUsing(func(c *Cell) string {
		return map[string]string{"draft": "gray", "published": "success"}[c.Text()]
	}).Icon("circle").IconAfter().IconColor("primary"))
	f.column("TextColumn", "size, weight, fontFamily, lineClamp, wrap", NewTextColumn("content").Size("lg").Weight("bold").FontFamily("mono").LineClamp(2).Wrap())
	f.column("TextColumn", "copyable with message and duration", NewTextColumn("slug").Copyable().CopyMessage("Copied!").CopyMessageDuration(1500))
	f.column("TextColumn", "copyable(message:, duration:)", NewTextColumn("slug").Copyable().CopyMessage("Done").CopyMessageDuration(800))
	f.table("TextColumn", "description below / above", posts().Paginated(2).DefaultSort("id", "asc").Columns(
		NewTextColumn("title").DescriptionUsing(func(c *Cell) string { return c.Record.Text("slug") }),
		NewTextColumn("status").Description("Status").DescriptionAbove()))
	f.column("TextColumn", "date()", NewTextColumn("published_at").Date())
	f.column("TextColumn", "date(format, timezone)", NewTextColumn("published_at").DateFormat("d/m/Y H:i").Timezone("Asia/Karachi"))
	f.column("TextColumn", "dateTime()", NewTextColumn("published_at").DateTime())
	f.column("TextColumn", "time()", NewTextColumn("published_at").Time())
	f.column("TextColumn", "timezone()", NewTextColumn("published_at").DateTime().Timezone("America/New_York"))
	f.column("TextColumn", "since()", NewTextColumn("published_at").Since())
	f.table("TextColumn", "isoDate / isoDateTime / isoTime", posts().Paginated(2).DefaultSort("id", "asc").Columns(
		NewTextColumn("a").GetStateUsing(published).IsoDate(""), NewTextColumn("b").GetStateUsing(published).IsoDateTime("LLLL"),
		NewTextColumn("c").GetStateUsing(published).IsoTime("")))
	f.table("TextColumn", "date tooltips", posts().Paginated(1).DefaultSort("id", "asc").Columns(
		NewTextColumn("a").GetStateUsing(published).Since().DateTooltip(""),
		NewTextColumn("b").GetStateUsing(published).Date().DateTimeTooltip(""),
		NewTextColumn("c").GetStateUsing(published).Date().TimeTooltip(""),
		NewTextColumn("d").GetStateUsing(published).Date().IsoDateTooltip(""),
		NewTextColumn("e").GetStateUsing(published).Date().IsoDateTimeTooltip(""),
		NewTextColumn("f").GetStateUsing(published).Date().IsoTimeTooltip(""),
		NewTextColumn("g").GetStateUsing(published).DateTime().SinceTooltip(),
		NewTextColumn("h").GetStateUsing(published).Date().DateTooltip("").Tooltip("explicit wins")))
	f.column("TextColumn", "money()", NewTextColumn("rating").Money("USD"))
	f.column("TextColumn", "money(divideBy, locale, decimals)", NewTextColumn("rating").Money("EUR").DivideBy(100).Locale("de").DecimalPlaces(3))
	f.column("TextColumn", "money(inMinorUnits)", NewTextColumn("rating").Money("JPY").InMinorUnits())
	scaled := func(c *Cell) any {
		if rating, ok := toFloat(c.Record.Get("rating")); ok {
			return rating * 1234.5678
		}
		return nil
	}
	f.column("TextColumn", "numeric()", NewTextColumn("rating").GetStateUsing(scaled).Numeric())
	f.column("TextColumn", "numeric(decimals, separators, max, locale)", NewTextColumn("rating").GetStateUsing(scaled).Numeric().DecimalPlaces(2).Separators(",", ".").MaxDecimalPlaces(3).Locale("de"))
	f.table("TextColumn", "limit / words", posts().Paginated(1).DefaultSort("id", "asc").Columns(
		NewTextColumn("content").Limit(5), NewTextColumn("slug").Limit(3).LimitEnd("..."),
		NewTextColumn("w").State("one two three four").Words(2), NewTextColumn("v").State("one two three").Words(1).LimitEnd(" [more]")))
	f.column("TextColumn", "prefix / suffix", NewTextColumn("rating").Prefix("#").Suffix(" pts"))
	f.column("TextColumn", "markdown", NewTextColumn("content").Markdown())
	f.table("TextColumn", "html (sanitised) and html(sanitize: false)", posts().Paginated(1).DefaultSort("id", "asc").Columns(
		NewTextColumn("a").State("<b>bold</b><script>x()</script>").HTML(), NewTextColumn("b").State("<b>raw</b><script>x()</script>").HTMLUnsanitized()))
	f.column("TextColumn", "list state with separator", NewTextColumn("tags_list").Separator(" | "))
	tags := func(c *Cell) any { return c.Record.Get("tags_list") }
	f.table("TextColumn", "list state: bulleted, listWithLineBreaks, limitList, expandableLimitedList", posts().Paginated(1).DefaultSort("id", "asc").Columns(
		NewTextColumn("tags_list").Bulleted(), NewTextColumn("t2").GetStateUsing(tags).ListWithLineBreaks().LimitList(1).ExpandableLimitedList(),
		NewTextColumn("t3").GetStateUsing(tags).LimitList(1).Badge()))
	f.column("TextColumn", "comma-separated string with separator()", NewTextColumn("csv").State("a,b,c").Separator(",").Badge())
	f.column("TextColumn", "boolean()", NewTextColumn("is_published").Boolean())
	f.column("TextColumn", "formatStateUsing", NewTextColumn("title").FormatStateUsing(func(c *Cell) any {
		return c.Text() + " (" + c.Record.Text("status") + ")"
	}))
	f.column("TextColumn", "nested json path", NewTextColumn("meta.color"))

	// Column (shared)
	f.table("Column", "label from the name (relationship and snake case)", posts().DefaultSort("id", "asc").Columns(NewTextColumn("author.name"), NewTextColumn("published_at"), NewTextColumn("title").Label("Headline")))
	f.table("Column", "hidden / visible / hidden closure", posts().DefaultSort("id", "asc").Columns(titleColumn(), NewTextColumn("slug").Hidden(),
		NewTextColumn("status").VisibleWhen(func(*Scope) bool { return false }), NewTextColumn("rating").HiddenWhen(func(*Scope) bool { return false })))
	f.table("Column", "toggleable(false) and toggled hidden by default", posts().DefaultSort("id", "asc").Columns(titleColumn(), NewTextColumn("status").ToggledHiddenByDefault()))
	f.table("Column", "visibleFrom / hiddenFrom (unknown breakpoints dropped)", posts().DefaultSort("id", "asc").Columns(NewTextColumn("title").VisibleFrom("md"),
		NewTextColumn("status").HiddenFrom("2xl"), NewTextColumn("rating").VisibleFrom("huge")))
	f.column("Column", "sortable([columns]) orders by each", NewTextColumn("title").SortableBy("status", "title"))
	f.column("Column", "searchable([columns]) searches each (or)", NewTextColumn("title").SearchableIn("slug", "author.email"))
	f.column("Column", "forceSearchCaseInsensitive: lower(column) like lower(term)", NewTextColumn("title").Searchable())
	f.column("Column", "forceSearchCaseInsensitive on a relationship column", NewTextColumn("author.name").Searchable())
	f.column("Column", "splitIndividualSearchTerms on the column", NewTextColumn("title").SearchableIndividually(true).SplitIndividualSearchTerms(true))
	f.table("Column", "splitIndividualSearchTerms(false) beats the table setting", posts().DefaultSort("id", "asc").SplitIndividualSearchTerms(true).
		Columns(NewTextColumn("title").SearchableIndividually(true).SplitIndividualSearchTerms(false)))
	f.table("Column", "alignment + vertical alignment", posts().DefaultSort("id", "asc").Columns(NewTextColumn("title").AlignEnd().VerticalAlignment("start"),
		NewTextColumn("status").AlignCenter().VerticalAlignment("center"), NewTextColumn("rating").AlignStart().VerticalAlignment(""),
		NewTextColumn("slug").Alignment("justify").VerticalAlignment("end")))
	f.column("Column", "width, grow(false), wrapHeader, headerTooltip", NewTextColumn("title").Width("12rem").Grow(false).WrapHeader().HeaderTooltip("The title"))
	f.column("Column", "extraHeaderAttributes and extraCellAttributes (merge)", NewTextColumn("title").
		ExtraHeaderAttributes(Map{"class": "w-1"}).ExtraHeaderAttributes(Map{"data-x": "y"}).
		ExtraCellAttributesUsing(func(c *Cell) Map { return Map{"data-id": c.Record.Key} }).ExtraCellAttributes(Map{"class": "font-mono"}))
	f.column("Column", "url + openUrlInNewTab, unsafe urls dropped", NewTextColumn("title").URLUsing(func(c *Cell) string {
		if c.Record.KeyString() == "2" {
			return "javascript:alert(1)"
		}
		return "/posts/" + c.Record.KeyString()
	}).OpenURLInNewTab())
	f.column("Column", "url(string, newTab: true)", NewTextColumn("title").URL("https://example.com/x").OpenURLInNewTab())
	f.table("Column", "action name / Action instance", posts().Paginated(2).DefaultSort("id", "asc").Columns(NewTextColumn("title").Action("edit"), NewTextColumn("status").Action("preview")))
	f.column("Column", "tooltip closure", NewTextColumn("title").TooltipUsing(func(c *Cell) string { return c.Record.Text("status") }))
	f.column("Column", "disabledClick drops url and action", NewTextColumn("title").URL("/x").Action("edit").DisabledClickWhen(func(c *Cell) bool { return c.Record.KeyString() == "1" }))
	f.column("Column", "rowLoop and index in closures", NewTextColumn("title").FormatStateUsing(func(c *Cell) any {
		last := ""
		if c.Row.Last() {
			last = " (last)"
		}
		return fmt.Sprintf("%d/%d %s #%d%s", c.Row.Iteration(), c.Row.Count, c.Text(), c.Row.Index, last)
	}))
	f.table("Column", "getStateUsing / state / default", posts().DefaultSort("id", "asc").Columns(
		NewTextColumn("computed").GetStateUsing(func(c *Cell) any { return strings.ToUpper(c.Record.Text("slug")) }),
		NewTextColumn("fixed").State("same"), NewTextColumn("published_at").Default("never"), NewTextColumn("missing.attr").Default("—")))
	f.column("Column", "summarize() (see Summarizer fixtures)", NewTextColumn("rating").Summarize(NewSum()))

	// IconColumn
	f.column("IconColumn", "boolean defaults", NewIconColumn("is_published").Boolean())
	f.column("IconColumn", "boolean with custom icons/colors", NewIconColumn("is_published").Boolean().TrueIcon("thumbs-up").FalseIcon("thumbs-down").TrueColor("info").FalseColor("gray"))
	f.column("IconColumn", "state is the icon name", NewIconColumn("icon").GetStateUsing(func(c *Cell) any {
		if c.Record.Get("is_published") == true {
			return "heroicon-o-check"
		}
		return "x"
	}))
	draftOr := func(draft, other string) func(c *Cell) string {
		return func(c *Cell) string {
			if c.Text() == "draft" {
				return draft
			}
			return other
		}
	}
	f.column("IconColumn", "icon and color closures, size, wrap", NewIconColumn("status").IconUsing(draftOr("pencil", "circle-check")).ColorUsing(draftOr("gray", "success")).Size("lg").Wrap())
	f.column("IconColumn", "size enum", NewIconColumn("is_published").Boolean().Size("xl"))
	f.column("IconColumn", "list state: one icon per item", NewIconColumn("tags_list").IconUsing(func(c *Cell) string {
		if c.Text() == "php" {
			return "code"
		}
		return "tag"
	}).Color("primary"))
	f.column("IconColumn", "boolean(false) / iconPosition ignored", NewIconColumn("status"))

	// ImageColumn
	disk := func(name string) *ImageColumn { return NewImageColumn(name).DiskURL("http://localhost/storage") }
	f.column("ImageColumn", "list of paths and urls on the public disk", disk("images"))
	f.column("ImageColumn", "appearance: circular, size, height, width, imageWidth/Height, alt", disk("images").Circular().Size(40).Width("8rem").
		ImageWidth(32).ImageHeight(32).AltUsing(func(c *Cell) string { return "Images of " + c.Record.Text("title") }).ExtraImgAttributes(Map{"loading": "lazy"}))
	f.column("ImageColumn", "square", disk("images").Square().Size("2rem"))
	f.column("ImageColumn", "stacked, limit, remaining text, ring, overlap, wrap", disk("images").Stacked().Limit(1).LimitedRemainingText("sm").Ring(2).Overlap(3).Wrap())
	f.column("ImageColumn", "defaultImageUrl", disk("images").DefaultImageURL("/img/placeholder.png"))
	f.column("ImageColumn", "single path state", disk("avatar").GetStateUsing(func(c *Cell) any {
		if c.Record.KeyString() == "1" {
			return "avatars/1.png"
		}
		return nil
	}))

	// ColorColumn
	f.column("ColorColumn", "colour from a json path", NewColorColumn("meta.color"))
	f.column("ColorColumn", "copyable, size, wrap", NewColorColumn("meta.color").Copyable().CopyMessage("Copied colour").CopyMessageDuration(500).Size("sm").Wrap())
	f.column("ColorColumn", "text styles (weight, fontFamily, lineClamp, badge)", NewColorColumn("meta.color").Weight("bold").FontFamily("mono").LineClamp(1).Badge())

	// editable columns
	f.column("ToggleColumn", "plain", NewToggleColumn("is_published"))
	f.column("ToggleColumn", "on/off colors and icons", NewToggleColumn("is_published").OnColor("success").OffColor("danger").OnIcon("check").OffIcon("x"))
	f.column("ToggleColumn", "disabled closure + editable()", NewToggleColumn("is_published").DisabledWhen(func(c *Cell) bool { return c.Record.KeyString() == "1" }))
	f.column("CheckboxColumn", "plain", NewCheckboxColumn("is_published"))
	f.column("CheckboxColumn", "disabled closure", NewCheckboxColumn("is_published").DisabledWhen(func(c *Cell) bool { return c.Record.Text("status") == "archived" }))
	f.column("CheckboxColumn", "disabled for everyone", NewCheckboxColumn("is_published").Disabled())
	f.column("TextInputColumn", "plain", NewTextInputColumn("title"))
	f.column("TextInputColumn", "type number, placeholder, inputMode, step", NewTextInputColumn("rating").Type("number").Placeholder("0").InputMode("decimal").Step(0.5))
	f.column("TextInputColumn", "prefix/suffix (per record) and icons", NewTextInputColumn("rating").PrefixUsing(func(c *Cell) string {
		if c.Record.KeyString() == "1" {
			return "$"
		}
		return ""
	}).Suffix("pts").PrefixIcon("currency-dollar").PrefixIconColor("success").SuffixIcon("star").SuffixIconColor("warning"))
	f.column("TextInputColumn", "prefixIconColor alone", NewTextInputColumn("rating").PrefixIcon("hash").PrefixIconColor("gray"))
	f.column("TextInputColumn", "disabled and editable", NewTextInputColumn("title").DisabledWhen(func(c *Cell) bool { return c.Record.Get("is_published") == true }))

	allStatuses := []Option{{Value: "draft", Label: "Draft"}, {Value: "published", Label: "Published"}, {Value: "archived", Label: "Archived"}}
	f.column("SelectColumn", "static options (native by default)", NewSelectColumn("status").Options(allStatuses...))
	f.column("SelectColumn", "placeholder, selectablePlaceholder(false)", NewSelectColumn("status").Options(allStatuses...).Placeholder("Pick one").SelectablePlaceholder(false))
	f.column("SelectColumn", "searchableOptions, optionsLimit, allowOptionsHtml (local options)", NewSelectColumn("status").Options(allStatuses...).Native(false).SearchableOptions().OptionsLimit(2).AllowOptionsHTML())
	f.column("SelectColumn", "enum options + disableOptionWhen + descriptions/icons/colors", NewSelectColumn("status").RichOptions(
		ColumnOption{Value: "draft", Label: "Draft copy", Description: "Not live", Icon: "pencil"},
		ColumnOption{Value: "published", Label: "Live", Color: "success"},
		ColumnOption{Value: "archived", Label: "Archived", Disabled: true}))
	f.column("SelectColumn", "optionsRelationship preloaded", NewSelectColumn("category_id").OptionsRelationship("category"))
	f.column("SelectColumn", "disabled + editable", NewSelectColumn("status").Options(allStatuses...).DisabledWhen(func(c *Cell) bool { return c.Record.KeyString() == "1" }))
}

// assertTableJSON compares like assertJSON but reports the differing paths, which keeps
// failures on whole tables readable.
func assertTableJSON(t *testing.T, what string, got, want any) {
	t.Helper()
	var diffs []string
	jsonDiff("", normal(t, got), normal(t, want), &diffs)
	if len(diffs) > 0 {
		t.Errorf("%s differs from the PHP fixture:\n  %s", what, strings.Join(diffs, "\n  "))
	}
}

func jsonDiff(path string, got, want any, diffs *[]string) {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			*diffs = append(*diffs, fmt.Sprintf("%s: got %s, want %s", path, diffJSON(got), diffJSON(want)))
			return
		}
		for key, value := range w {
			if _, ok := g[key]; !ok {
				*diffs = append(*diffs, fmt.Sprintf("%s.%s: missing, want %s", path, key, diffJSON(value)))
				continue
			}
			jsonDiff(path+"."+key, g[key], value, diffs)
		}
		for key, value := range g {
			if _, ok := w[key]; !ok {
				*diffs = append(*diffs, fmt.Sprintf("%s.%s: unexpected %s", path, key, diffJSON(value)))
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			*diffs = append(*diffs, fmt.Sprintf("%s: got %s, want %s", path, diffJSON(got), diffJSON(want)))
			return
		}
		for i := range w {
			jsonDiff(fmt.Sprintf("%s[%d]", path, i), g[i], w[i], diffs)
		}
	default:
		if !reflect.DeepEqual(got, want) {
			*diffs = append(*diffs, fmt.Sprintf("%s: got %s, want %s", path, diffJSON(got), diffJSON(want)))
		}
	}
}

func diffJSON(value any) string {
	raw, _ := json.Marshal(value)
	if len(raw) > 300 {
		return string(raw[:300]) + "…"
	}
	return string(raw)
}

// TestSummarizerFixtures compares the summary rows of the built-in summarizers. Not
// ported: using() custom aggregates, query()/hidden()/hiddenLabel() and formatting on
// summarizers, Count::icons(), Range::excludeNull(false) and the minimal differences,
// and aggregate (counts) columns.
func TestSummarizerFixtures(t *testing.T) {
	f := newTableFixtures(t)
	two := func(columns ...Column) *Table {
		return posts().Columns(columns...).Paginated(2).DefaultSort("id", "asc")
	}
	f.table("Sum", "sum with search narrowing", two(NewTextColumn("title").Searchable(), NewTextColumn("rating").Summarize(NewSum())))
	f.table("Sum", "sum of nothing", posts().ModifyQueryUsing(Compare("id", "<", 0)).Columns(NewTextColumn("rating").Summarize(NewSum())))
	f.table("Average", "average (2 decimals max)", two(NewTextColumn("rating").Summarize(NewAverage())))
	f.table("Count", "count rows", two(NewTextColumn("rating").Summarize(NewCount())))
	f.table("Range", "numeric range", two(NewTextColumn("rating").Summarize(NewRange())))
	f.table("Range", "text range without minimal difference", two(NewTextColumn("title").Summarize(NewRange())))
}

// TestTableServerFixtures compares the server side of tables: cell updates, reordering,
// the column order and the selection. Not ported: editable TextColumns and the
// spreadsheet, deferred totals, views, records() tables and remote select options.
func TestTableServerFixtures(t *testing.T) {
	refusal := func(t *testing.T, err error) Map {
		t.Helper()
		refused, ok := tableErrorOf(err)
		if !ok {
			t.Fatalf("expected a refusal, got %v", err)
		}
		return Map{"status": refused.Status, "message": refused.Message}
	}
	throws := func(c fixtureCase) Map {
		thrown := c["throws"].(map[string]any)
		return Map{"status": thrown["status"], "message": thrown["message"]}
	}
	validationErrors := func(t *testing.T, err error) Map {
		t.Helper()
		refused, ok := tableErrorOf(err)
		if !ok || refused.Status != 422 {
			t.Fatalf("expected a validation error, got %v", err)
		}
		return Map{"state": []string{refused.Message}}
	}

	t.Run("cells", func(t *testing.T) {
		f := newTableFixtures(t)
		source := fixturePostsSource()
		find := func(key int) *Record {
			record, err := source.Find(f.ctx, key, nil)
			if err != nil {
				t.Fatal(err)
			}
			return record
		}
		update := func(column Column, key int, state any) (any, error) {
			return posts().Columns(column).UpdateCell(f.ctx, source, f.scope(), column.Name(), find(key), state)
		}

		toggle := NewToggleColumn("is_published").Rules(NewRule("boolean", rule.Boolean)).BeforeStateUpdated(func(any, *Record) {}).AfterStateUpdated(func(any, *Record) {})
		returned, err := update(toggle, 1, 0)
		if err != nil {
			t.Fatal(err)
		}
		assertTableJSON(t, "ToggleColumn updateState", Map{"returned": returned, "stored": find(1).Get("is_published")}, f.caseOf("ToggleColumn", "updateState (server)")["json"])
		_, err = update(NewToggleColumn("is_published"), 1, []any{"x"})
		assertTableJSON(t, "ToggleColumn array state", refusal(t, err), throws(f.caseOf("ToggleColumn", "array state refused (422)")))

		var log []Map
		checkbox := NewCheckboxColumn("is_published").Rules(NewRule("boolean", rule.Boolean)).
			BeforeStateUpdated(func(state any, _ *Record) { log = append(log, Map{"before": state}) }).
			AfterStateUpdated(func(state any, _ *Record) { log = append(log, Map{"after": state}) })
		if returned, err = update(checkbox, 2, "1"); err != nil {
			t.Fatal(err)
		}
		assertTableJSON(t, "CheckboxColumn updateState", Map{"returned": returned, "log": log, "stored": find(2).Get("is_published")},
			f.caseOf("CheckboxColumn", "updateState casts to bool; rules; hooks (server)")["json"])
	})

	t.Run("updateStateUsing and disabled", func(t *testing.T) {
		f := newTableFixtures(t)
		source := fixturePostsSource()
		post, _ := source.Find(f.ctx, 2, nil)
		var seen []any
		column := NewCheckboxColumn("is_published").UpdateStateUsing(func(_ context.Context, r *Record, state any) error {
			seen = []any{r.Key, state}
			return nil
		})
		if _, err := posts().Columns(column).UpdateCell(f.ctx, source, f.scope(), "is_published", post, "yes"); err != nil {
			t.Fatal(err)
		}
		after, _ := source.Find(f.ctx, 2, nil)
		assertTableJSON(t, "CheckboxColumn updateStateUsing", Map{"seen": seen, "stored": after.Get("is_published")}, f.caseOf("CheckboxColumn", "updateStateUsing (server)")["json"])
		_, err := posts().Columns(NewCheckboxColumn("is_published").Disabled()).UpdateCell(f.ctx, source, f.scope(), "is_published", post, true)
		assertTableJSON(t, "CheckboxColumn disabled", refusal(t, err), throws(f.caseOf("CheckboxColumn", "disabled column refuses updates (403)")))
	})

	t.Run("text input and select", func(t *testing.T) {
		f := newTableFixtures(t)
		source := fixturePostsSource()
		find := func(key int) *Record { record, _ := source.Find(f.ctx, key, nil); return record }
		rating := NewTextInputColumn("rating").Type("number").Rules(NewRule("integer", rule.Integer), NewRule("max:10", rule.Max(10))).BeforeStateUpdated(func(any, *Record) {}).AfterStateUpdated(func(any, *Record) {})
		table := posts().Columns(rating)
		number, err := table.UpdateCell(f.ctx, source, f.scope(), "rating", find(1), "7")
		if err != nil {
			t.Fatal(err)
		}
		empty, err := table.UpdateCell(f.ctx, source, f.scope(), "rating", find(2), "")
		if err != nil {
			t.Fatal(err)
		}
		_, err = table.UpdateCell(f.ctx, source, f.scope(), "rating", find(3), "99")
		assertTableJSON(t, "TextInputColumn updateState", Map{"number": number, "empty": empty, "invalid": validationErrors(t, err),
			"stored": Map{"1": find(1).Get("rating"), "2": find(2).Get("rating"), "3": find(3).Get("rating")}},
			f.caseOf("TextInputColumn", "updateState: number cast, empty → null, rules (server)")["json"])

		status := posts().Columns(NewSelectColumn("status").Options(statuses()...).Rules(NewRule("required", rule.Required)))
		ok, err := status.UpdateCell(f.ctx, source, f.scope(), "status", find(2), "published")
		if err != nil {
			t.Fatal(err)
		}
		_, notAnOption := status.UpdateCell(f.ctx, source, f.scope(), "status", find(2), "deleted")
		_, blank := status.UpdateCell(f.ctx, source, f.scope(), "status", find(2), "")
		assertTableJSON(t, "SelectColumn updateState", Map{"ok": ok, "notAnOption": validationErrors(t, notAnOption), "empty": validationErrors(t, blank), "stored": find(2).Get("status")},
			f.caseOf("SelectColumn", "updateState validates against the options (server)")["json"])
	})

	t.Run("reorder", func(t *testing.T) {
		comments := func(direction string) *Table {
			return NewTable(NewTextColumn("author_name")).ModifyQueryUsing(Equals("post_id", 1)).Reorderable("sort", direction)
		}
		rows := func(f *tableFixtures) []Map {
			records, err := fixtureCommentsSource().List(f.ctx, ListQuery{Sort: &Sort{Column: "id"}, Page: 1})
			if err != nil {
				t.Fatal(err)
			}
			out := []Map{}
			for _, r := range records {
				out = append(out, Map{"id": r.Get("id"), "post_id": r.Get("post_id"), "sort": r.Get("sort")})
			}
			return out
		}

		f := newTableFixtures(t)
		var hooks []Map
		table := comments("asc").BeforeReordering(func(order []string) { hooks = append(hooks, Map{"before": order}) }).
			AfterReordering(func(order []string) { hooks = append(hooks, Map{"after": order}) })
		if err := table.ReorderRecords(f.ctx, fixtureCommentsSource(), []any{3, 1, 2}); err != nil {
			t.Fatal(err)
		}
		assertTableJSON(t, "reorder swaps", Map{"hooks": hooks, "rows": rows(f)}, f.caseOf("Table", "reorderRecords: swaps positions of the moved records (server)")["json"])

		f = newTableFixtures(t)
		if _, err := db.From(f.ctx).ExecContext(f.ctx, "update comments set sort = 0"); err != nil {
			t.Fatal(err)
		}
		if err := comments("desc").ReorderRecords(f.ctx, fixtureCommentsSource(), []any{"3", "1"}); err != nil {
			t.Fatal(err)
		}
		assertTableJSON(t, "reorder renumbers", rows(f), f.caseOf("Table", "reorderRecords: tied positions renumber the list (server)")["json"])

		err := comments("asc").ReorderRecords(f.ctx, fixtureCommentsSource(), []any{1, 4})
		if err != ErrRecordNotListed {
			t.Fatalf("a key outside the query: got %v, want ErrRecordNotListed (404)", err)
		}
	})

	t.Run("column order", func(t *testing.T) {
		f := newTableFixtures(t)
		c := f.caseOf("Table", "reorderableColumns: order stored in the session (server + schema)")
		table := posts().Columns(titleColumn(), NewTextColumn("status"), NewTextColumn("rating")).ReorderableColumns().Paginated(2).DefaultSort("id", "asc")
		stored := table.SanitizeColumnOrder(f.scope(), []any{"rating", "nope", "title", "rating"})
		schema := f.render(table.WithColumnOrder(stored), "", fixturePostsSource(), false)
		var names, cells []string
		for _, column := range schema["columns"].([]Map) {
			names = append(names, column["name"].(string))
		}
		for name := range schema["records"].([]Map)[0]["cells"].(Map) {
			cells = append(cells, name)
		}
		slices.Sort(cells)
		want := c["json"].(map[string]any)
		wantCells := slices.Clone(want["firstRowCells"].([]any))
		slices.SortFunc(wantCells, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
		want = without(want, "firstRowCells")
		want["cells"] = wantCells
		assertTableJSON(t, "column order", Map{"persisted": stored, "columns": names, "visibleColumns": schema["visibleColumns"], "cells": cells}, want)
	})

	t.Run("selection", func(t *testing.T) {
		f := newTableFixtures(t)
		c := f.caseOf("Table", "selection: getSelectedRecords keys (server)")
		table := posts().Columns(NewTextColumn("title").Searchable()).BulkActions(noopBulk("delete")).
			CheckIfRecordIsSelectableUsing(func(r *Record) bool { return r.KeyString() != "2" })
		state := ParseTableState(stateOf(c), "")
		keysOf := func(records []*Record, err error) []any {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			keys := []any{}
			for _, r := range records {
				keys = append(keys, r.Key)
			}
			return keys
		}
		assertTableJSON(t, "selected records", Map{
			"keys": keysOf(table.SelectedRecords(f.ctx, fixturePostsSource(), []any{1, 2, 6, []any{"x"}}, false, state, f.scope())),
			"all":  keysOf(table.SelectedRecords(f.ctx, fixturePostsSource(), nil, true, state, f.scope())),
		}, c["json"])

		limited := posts().Columns(titleColumn()).BulkActions(noopBulk("delete")).MaxSelectableRecords(1)
		_, err := limited.SelectedRecords(f.ctx, fixturePostsSource(), []any{1, 2}, false, TableState{}, f.scope())
		assertTableJSON(t, "max selectable", refusal(t, err), throws(f.caseOf("Table", "selection: maxSelectableRecords exceeded (422)")))
	})
}

// TestTableTextsAreTranslated: the table's default texts follow the scope's language.
func TestTableTextsAreTranslated(t *testing.T) {
	ar := NewTranslator("ar")
	s := NewScope("admin", PanelUser{}).WithTranslator(ar)
	table := NewTable(NewTextColumn("title").Searchable()).Filters(NewTrashedFilter(), NewTernaryFilter("featured"))
	got, err := table.Load(context.Background(), newFxSource(), TableState{}, s)
	if err != nil {
		t.Fatal(err)
	}
	if got["searchPlaceholder"] != ar.T("tables.search.placeholder") || got["pluralModelLabel"] != ar.T("tables.records") {
		t.Errorf("search placeholder %v, plural %v", got["searchPlaceholder"], got["pluralModelLabel"])
	}
	if heading := got["emptyState"].(Map)["heading"]; heading != ar.T("tables.empty.heading", "label", ar.T("tables.records")) {
		t.Errorf("empty heading %v", heading)
	}
	filters := got["filters"].([]Map)
	trashed := filters[0]["schema"].([]Map)[0]
	if filters[0]["label"] != ar.T("tables.filters.trashed.label") || trashed["placeholder"] != ar.T("tables.filters.trashed.without") {
		t.Errorf("trashed filter %v", filters[0])
	}
	if NewTrashedFilter().LabelText() != "Deleted records" {
		t.Errorf("LabelText is English: %q", NewTrashedFilter().LabelText())
	}
	if label := NewSum().labelIn(s); label != ar.T("tables.summaries.sum") {
		t.Errorf("sum label %v", label)
	}
}
