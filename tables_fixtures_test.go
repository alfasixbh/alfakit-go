package alfakit

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// memorySource is a DataSource over rows in memory, with the semantics of the fixtures'
// SQLite database: LIKE search (case-insensitive), NULLs first when ascending, then the key
// newest first. It stands in for TableSource, whose SQL the playground's tests cover.
type memorySource struct {
	rows      []map[string]any
	relations map[string]memoryRelation
}

type memoryRelation struct {
	foreignKey string
	rows       []map[string]any
}

func (m *memorySource) related(row map[string]any, name string) map[string]any {
	relation := m.relations[name]
	for _, candidate := range relation.rows {
		if keyString(candidate["id"]) == keyString(row[relation.foreignKey]) && row[relation.foreignKey] != nil {
			return candidate
		}
	}
	return nil
}

func (m *memorySource) value(row map[string]any, column string) any {
	if name, attribute, ok := strings.Cut(column, "."); ok {
		if related := m.related(row, name); related != nil {
			return related[attribute]
		}
		return nil
	}
	return row[column]
}

func (m *memorySource) matching(query ListQuery) []map[string]any {
	var found []map[string]any
	for _, row := range m.rows {
		if row["deleted_at"] != nil {
			continue
		}
		ok := true
		for _, constraint := range query.Constraints {
			if constraint.Kind != ConstraintSearch {
				continue
			}
			for term := range strings.FieldsSeq(strings.ToLower(constraint.Term)) {
				if !slices.ContainsFunc(constraint.Columns, func(column string) bool {
					text, _ := textOf(m.value(row, column))
					return strings.Contains(strings.ToLower(text), term)
				}) {
					ok = false
				}
			}
		}
		if ok {
			found = append(found, row)
		}
	}
	return found
}

func (m *memorySource) Count(_ context.Context, query ListQuery) (int, error) {
	return len(m.matching(query)), nil
}

func (m *memorySource) List(_ context.Context, query ListQuery) ([]*Record, error) {
	rows := m.matching(query)
	slices.SortStableFunc(rows, func(a, b map[string]any) int {
		if query.Sort != nil {
			if c := compareValues(m.value(a, query.Sort.Column), m.value(b, query.Sort.Column)); c != 0 {
				if query.Sort.Descending {
					return -c
				}
				return c
			}
			if query.Sort.Descending {
				return -compareValues(a["id"], b["id"])
			}
			return compareValues(a["id"], b["id"])
		}
		return -compareValues(a["id"], b["id"])
	})
	start := min((query.Page-1)*query.PerPage, len(rows))
	end := min(start+query.PerPage, len(rows))
	var records []*Record
	for _, row := range rows[start:end] {
		attributes := map[string]any{}
		for key, value := range row {
			attributes[key] = value
		}
		for _, name := range query.With {
			if related := m.related(row, name); related != nil {
				attributes[name] = related
			} else {
				attributes[name] = nil
			}
		}
		records = append(records, NewRecord(row["id"], attributes))
	}
	return records, nil
}

func compareValues(a, b any) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	}
	if x, ok := a.(int64); ok {
		if y, ok := b.(int64); ok {
			return cmp.Compare(x, y)
		}
	}
	x, _ := textOf(a)
	y, _ := textOf(b)
	return strings.Compare(x, y)
}

func (m *memorySource) Find(context.Context, any, []string) (*Record, error) { return nil, nil }
func (m *memorySource) Create(context.Context, map[string]any) (any, error) {
	return nil, ErrNotSupported
}
func (m *memorySource) Update(context.Context, any, map[string]any) error { return ErrNotSupported }
func (m *memorySource) Delete(context.Context, any) error                 { return ErrNotSupported }

// fixturePosts are the table fixtures' rows (tables/generate.php, Seed::run).
func fixturePosts() *memorySource {
	post := func(id int64, title string, author any, rating any, status string, publishedAt any, content any) map[string]any {
		return map[string]any{"id": id, "title": title, "slug": strings.ToLower(strings.Fields(title)[0]), "author_id": author,
			"rating": rating, "status": status, "published_at": publishedAt, "content": content, "deleted_at": nil}
	}
	return &memorySource{
		rows: []map[string]any{
			post(1, "Alpha", int64(1), int64(5), "published", "2026-01-05 10:00:00", "First **post**"),
			post(2, "Beta", int64(2), int64(3), "draft", nil, nil),
			post(3, "Gamma", int64(1), int64(1), "draft", "2026-02-01 09:00:00", "Third"),
			post(4, "Delta", nil, nil, "archived", nil, nil),
			post(5, "Epsilon 50%_off", int64(2), int64(4), "published", "2026-01-10 08:30:00", nil),
			{"id": int64(6), "title": "Zeta (trashed)", "slug": "zeta", "author_id": int64(1), "rating": int64(2), "status": "draft", "deleted_at": "2026-01-15 12:00:00"},
		},
		relations: map[string]memoryRelation{"author": {foreignKey: "author_id", rows: []map[string]any{
			{"id": int64(1), "name": "Ada", "email": "ada@example.com"},
			{"id": int64(2), "name": "Bob", "email": "bob@example.com"},
		}}},
	}
}

var tableCases = map[string]func() *Table{
	"minimal (no sort: primary key desc)": func() *Table { return NewTable(NewTextColumn("title")) },
	"model() instead of query()":          func() *Table { return NewTable(NewTextColumn("title")).DefaultSort("title", "asc") },
	"modelLabel and pluralModelLabel": func() *Table {
		return NewTable(NewTextColumn("title")).ModelLabel("article").PluralModelLabel("articles").DefaultSort("id", "asc")
	},
	"modelLabel only (plural derived)": func() *Table {
		return NewTable(NewTextColumn("title")).ModelLabel("person").DefaultSort("id", "asc")
	},
	"search: split terms (default), every term must match some column": searchable3,
	"search: surrounding whitespace is trimmed, blank is no search":    searchable3,
	"search: like wildcards are escaped":                               searchableTitle,
	"search: case (sqlite like is case-insensitive for ASCII)":         searchableTitle,
	"search: hidden searchable column is not searched": func() *Table {
		return NewTable(NewTextColumn("title").Searchable(), NewTextColumn("slug").Searchable().Hidden()).DefaultSort("id", "asc")
	},
	"search: placeholder, debounce, on blur": func() *Table {
		return NewTable(NewTextColumn("title").Searchable()).SearchPlaceholder("Find posts").SearchDebounce(250).SearchOnBlur().DefaultSort("id", "asc")
	},
	"sort: requested column":                            sortable4,
	"sort: relationship column (correlated sub-select)": sortable4,
	"sort: unsortable column falls back to defaultSort": func() *Table { return sortable4().DefaultSort("rating", "desc") },
	"sort: invalid direction becomes asc":               sortable4,
	"sort: defaultSort on a column that is not shown": func() *Table {
		return NewTable(NewTextColumn("title")).DefaultSort("published_at", "desc")
	},
	"pagination: perPage not in options falls back": func() *Table {
		return NewTable(NewTextColumn("title")).Paginated(2, 5).DefaultSort("id", "asc")
	},
	"pagination: page past the end shows the last page": func() *Table {
		return NewTable(NewTextColumn("title")).Paginated(2).DefaultSort("id", "asc")
	},
	"pagination: paginated([3, 6]) sets options": func() *Table {
		return NewTable(NewTextColumn("title")).Paginated(3, 6).DefaultSort("id", "asc")
	},
	"pagination: defaultPaginationPageOption": func() *Table {
		return NewTable(NewTextColumn("title")).Paginated(2, 4).DefaultPerPage(4).DefaultSort("id", "asc")
	},
}

// Table fixture cases not ported yet (the other 120-odd cases are filters, groups,
// summaries, bulk actions, column types, layouts, saved views…), noted where a case looks
// in scope:
//   - "pagination: page 2 of 2-per-page": page option "all" is not ported.

func searchable3() *Table {
	return NewTable(NewTextColumn("title").Searchable(), NewTextColumn("content").Searchable(), NewTextColumn("author.name").Searchable()).DefaultSort("id", "asc")
}

func searchableTitle() *Table {
	return NewTable(NewTextColumn("title").Searchable()).DefaultSort("id", "asc")
}

func sortable4() *Table {
	return NewTable(NewTextColumn("title").Sortable(), NewTextColumn("author.name").Sortable(), NewTextColumn("rating").Sortable(), NewTextColumn("status"))
}

// TestTableFixtures compares tables (columns, records, cells, pagination, search and sort
// state) with the PHP package's JSON for the same rows.
func TestTableFixtures(t *testing.T) {
	fixture := loadCases(t, "tables/Table.json")
	for name, build := range tableCases {
		t.Run(name, func(t *testing.T) {
			c := caseOf(t, fixture, name)
			query, _ := c["state"].(string)
			values, err := url.ParseQuery(query)
			if err != nil {
				t.Fatal(err)
			}
			scope := NewScope("admin", PanelUser{})
			table := build()
			if table.modelLabel == "" {
				table.ModelLabel("post")
			}
			got, err := table.Load(context.Background(), fixturePosts(), TableStateFrom(values), scope)
			if err != nil {
				t.Fatal(err)
			}
			assertJSON(t, "table", got, c["json"])
		})
	}
}

// TestTextColumnFixtures compares TextColumn's schema and cells with the PHP package's, on
// the same rows (each case wraps the column in a table sorted by id).
func TestTextColumnFixtures(t *testing.T) {
	fixture := loadCases(t, "tables/TextColumn.json")
	cases := map[string]*TextColumn{
		"plain":                       NewTextColumn("title"),
		"null state with placeholder": NewTextColumn("rating").Placeholder("n/a"),
		"formatStateUsing": NewTextColumn("title").FormatStateUsing(func(state any, r *Record) any {
			return state.(string) + " (" + r.Text("status") + ")"
		}),
	}
	// Not ported yet: the other 34 cases (badge colors and icons, sizes, copyable, dates,
	// money, numeric, limit, prefix/suffix, markdown, html, lists, boolean, enums, editable
	// columns, relationship lists). "nested json path" needs JSON columns in TableSource.
	for name, column := range cases {
		t.Run(name, func(t *testing.T) {
			c := caseOf(t, fixture, name)
			table := NewTable(column).ModelLabel("post").DefaultSort("id", "asc")
			got, err := table.Load(context.Background(), fixturePosts(), TableState{}, NewScope("admin", PanelUser{}))
			if err != nil {
				t.Fatal(err)
			}
			cells := []Map{}
			for _, record := range got["records"].([]Map) {
				cells = append(cells, Map{"key": record["key"], "cell": record["cells"].(Map)[column.Name()]})
			}
			assertJSON(t, "column", Map{"column": got["columns"].([]Map)[0], "cells": cells}, c["json"])
		})
	}
}

// TestTableStateFixtures compares the query-string reading with PHP's TableState for the
// keys the port reads (sort, direction, search, page, perPage).
func TestTableStateFixtures(t *testing.T) {
	fixture := loadCases(t, "tables/TableState.json")
	for _, name := range []string{
		"empty query", "every key", "user input hardening: arrays where scalars expected",
		"page below 1 / non-numeric; bad directions", "page non-numeric", "empty group is explicit no grouping",
	} {
		t.Run(name, func(t *testing.T) {
			c := caseOf(t, fixture, name)
			query, _ := c["state"].(string)
			values, err := url.ParseQuery(query)
			if err != nil {
				t.Fatal(err)
			}
			state := TableStateFrom(values)
			got := Map{"sortColumn": nil, "sortDirection": nil, "search": nil, "page": max(state.Page, 1), "perPage": nil}
			if state.Sort != "" {
				got["sortColumn"] = state.Sort
			}
			if state.Direction != "" {
				got["sortDirection"] = state.Direction
			}
			if state.Search != "" {
				got["search"] = state.Search
			}
			if state.PerPage > 0 {
				got["perPage"] = strconv.Itoa(state.PerPage) // PHP keeps the query's text
			}
			want := pick(c["json"].(map[string]any), "sortColumn", "sortDirection", "search", "page", "perPage")
			assertJSON(t, "state", got, want)
		})
	}
}
