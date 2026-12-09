package alfakit

import (
	"context"
	"slices"
	"strings"
)

// Table is what a list page shows: columns over a data source's records, with search, sort,
// pagination and actions. PHP: Tables\Table.
type Table struct {
	columns           []Column
	recordActions     []ActionItem
	headerActions     []ActionItem
	bulkActions       []ActionItem
	actionOwner       *ActionOwner
	defaultSort       *Sort
	perPage           int
	pageOptions       []int
	searchPlaceholder string
	searchDebounce    int
	searchOnBlur      bool
	emptyHeading      string
	modelLabel        string
	pluralModelLabel  string
	recordURL         func(r *Record) string
}

// NewTable returns a table of columns.
func NewTable(columns ...Column) *Table {
	return &Table{columns: columns, pageOptions: []int{10, 25, 50, 100}}
}

// Columns sets the columns.
func (t *Table) Columns(columns ...Column) *Table { t.columns = columns; return t }

// RecordActions are the actions (and groups) of each row (default on a resource: Edit and
// Delete).
func (t *Table) RecordActions(actions ...ActionItem) *Table { t.recordActions = actions; return t }

// HeaderActions are the actions above the table (a toolbar).
func (t *Table) HeaderActions(actions ...ActionItem) *Table { t.headerActions = actions; return t }

// BulkActions run on the selected rows (bulk actions and BulkActionGroups); rows get
// checkboxes.
func (t *Table) BulkActions(actions ...ActionItem) *Table { t.bulkActions = actions; return t }

// ToolbarActions are header and bulk actions together: items whose actions are all bulk
// actions go to the bulk actions, the others above the table (PHP `toolbarActions()`).
func (t *Table) ToolbarActions(actions ...ActionItem) *Table {
	t.headerActions, t.bulkActions = nil, nil
	for _, item := range actions {
		flat := item.flatActions()
		bulk := len(flat) > 0
		for _, action := range flat {
			bulk = bulk && action.IsBulk()
		}
		if bulk {
			t.bulkActions = append(t.bulkActions, item)
		} else {
			t.headerActions = append(t.headerActions, item)
		}
	}
	return t
}

// ActionOwner sets what the table's actions belong to (the page showing the table sets the
// resource; a relation manager sets itself).
func (t *Table) ActionOwner(owner *ActionOwner) *Table { t.actionOwner = owner; return t }

// DefaultSort orders the list when the request names no sortable column ("asc" or "desc").
func (t *Table) DefaultSort(column, direction string) *Table {
	t.defaultSort = &Sort{Column: column, Descending: direction == "desc"}
	return t
}

// Paginated sets the page sizes the user may choose.
func (t *Table) Paginated(options ...int) *Table { t.pageOptions = options; return t }

// DefaultPerPage is the page size before the user chooses one.
func (t *Table) DefaultPerPage(perPage int) *Table { t.perPage = perPage; return t }

// SearchPlaceholder is shown in the empty search box.
func (t *Table) SearchPlaceholder(text string) *Table { t.searchPlaceholder = text; return t }

// SearchDebounce is how long the search waits after typing, in milliseconds (default 500).
func (t *Table) SearchDebounce(milliseconds int) *Table { t.searchDebounce = milliseconds; return t }

// SearchOnBlur searches when the box loses focus rather than while typing.
func (t *Table) SearchOnBlur() *Table { t.searchOnBlur = true; return t }

// EmptyStateHeading is shown when there are no records ("No posts").
func (t *Table) EmptyStateHeading(text string) *Table { t.emptyHeading = text; return t }

// ModelLabel names one record ("post").
func (t *Table) ModelLabel(label string) *Table { t.modelLabel = label; return t }

// PluralModelLabel names records ("posts"; default: the model label's plural).
func (t *Table) PluralModelLabel(label string) *Table { t.pluralModelLabel = label; return t }

// RecordURL makes each row a link.
func (t *Table) RecordURL(url func(r *Record) string) *Table { t.recordURL = url; return t }

// GetRecordActions are the row actions.
func (t *Table) GetRecordActions() []ActionItem { return t.recordActions }

// GetHeaderActions are the header actions.
func (t *Table) GetHeaderActions() []ActionItem { return t.headerActions }

// GetBulkActions are the bulk actions.
func (t *Table) GetBulkActions() []ActionItem { return t.bulkActions }

func (t *Table) plural() string {
	if t.pluralModelLabel != "" {
		return t.pluralModelLabel
	}
	return Pluralize(t.modelLabel)
}

func (t *Table) visibleColumns(s *Scope) []Column {
	var visible []Column
	for _, column := range t.columns {
		if column.Visible(s) {
			visible = append(visible, column)
		}
	}
	return visible
}

// defaultPerPage is the page size without a valid request: the default, 10 when offered,
// or the first option.
func (t *Table) defaultPerPage() int {
	if t.perPage > 0 {
		return t.perPage
	}
	if len(t.pageOptions) == 0 || slices.Contains(t.pageOptions, 10) {
		return 10
	}
	return t.pageOptions[0]
}

// Query is the list query for a state. Column names from the request are used only when a
// visible column declares them sortable or searchable, so nothing else reaches SQL.
func (t *Table) Query(state TableState, s *Scope) ListQuery {
	query := ListQuery{Page: max(state.Page, 1), PerPage: t.defaultPerPage()}
	if slices.Contains(t.pageOptions, state.PerPage) {
		query.PerPage = state.PerPage
	}

	columns := t.visibleColumns(s)
	if state.Search != "" {
		var searchable []string
		for _, column := range columns {
			if column.IsSearchable() {
				searchable = append(searchable, column.Name())
			}
		}
		if len(searchable) > 0 {
			query.Constraints = append(query.Constraints, Search(searchable, state.Search))
		}
	}

	for _, column := range columns {
		if column.IsSortable() && column.Name() == state.Sort {
			query.Sort = &Sort{Column: column.Name(), Descending: state.Descending}
		}
	}
	if query.Sort == nil && t.defaultSort != nil {
		sort := *t.defaultSort
		query.Sort = &sort
	}

	for _, column := range columns {
		if relation, _, nested := strings.Cut(column.Name(), "."); nested && !slices.Contains(query.With, relation) {
			query.With = append(query.With, relation)
		}
	}
	return query
}

// Load runs the table's query against a data source and returns the table in the schema
// contract (`TableSchema`, without the page's `key` and `component`).
func (t *Table) Load(ctx context.Context, source DataSource, state TableState, s *Scope) (Map, error) {
	query := t.Query(state, s)
	total, err := source.Count(ctx, query)
	if err != nil {
		return nil, err
	}
	lastPage := max(1, (total+query.PerPage-1)/query.PerPage)
	query.Page = min(query.Page, lastPage)
	records, err := source.List(ctx, query)
	if err != nil {
		return nil, err
	}
	return t.schema(state, query, records, total, s), nil
}

func (t *Table) schema(state TableState, query ListQuery, records []*Record, total int, s *Scope) Map {
	columns := t.visibleColumns(s)
	columnSchemas := []Map{}
	names := []string{}
	searchable := false
	for _, column := range columns {
		columnSchemas = append(columnSchemas, column.ToSchema(s))
		names = append(names, column.Name())
		searchable = searchable || column.IsSearchable()
	}

	tableContext := NewActionContext(s).WithOwner(t.actionOwner)
	headerActions := ActionSchemas(t.headerActions, tableContext)
	bulkActions := ActionSchemas(t.bulkActions, tableContext)
	rows := []Map{}
	for _, record := range records {
		cells := Map{}
		for _, column := range columns {
			cells[column.Name()] = column.Cell(record, s)
		}
		row := Map{"key": record.Key, "selectable": true, "cells": cells}
		if t.recordURL != nil {
			putString(row, "url", t.recordURL(record))
		}
		if actions := ActionSchemas(t.recordActions, tableContext.WithRecord(record)); len(actions) > 0 {
			row["actions"] = actions
		}
		rows = append(rows, row)
	}

	lastPage := max(1, (total+query.PerPage-1)/query.PerPage)
	from, to := 0, 0
	if total > 0 && len(records) > 0 {
		from = (query.Page-1)*query.PerPage + 1
		to = from + len(records) - 1
	}
	placeholder := t.searchPlaceholder
	if placeholder == "" {
		placeholder = "Search"
	}
	debounce := t.searchDebounce
	if debounce == 0 {
		debounce = 500
	}
	plural := t.plural()
	heading := t.emptyHeading
	if heading == "" {
		heading = "No " + plural
	}

	table := Map{
		"type":                  "Table",
		"modelLabel":            t.modelLabel,
		"pluralModelLabel":      plural,
		"columns":               columnSchemas,
		"visibleColumns":        names,
		"filtersLayout":         "dropdown",
		"recordActionsPosition": "after-columns",
		"records":               rows,
		"pagination": Map{
			"currentPage": query.Page, "lastPage": lastPage, "perPage": query.PerPage,
			"total": total, "from": from, "to": to, "pageOptions": list(t.pageOptions),
		},
		"searchPlaceholder": placeholder,
		"searchDebounce":    debounce,
		"emptyState":        Map{"heading": heading, "description": nil, "icon": "inbox", "actions": nil},
		"virtualize":        Map{"threshold": 50},
	}
	if len(headerActions) > 0 {
		table["headerActions"] = headerActions
	}
	if len(bulkActions) > 0 {
		table["bulkActions"] = bulkActions
		table["selectable"] = true
	}
	putBool(table, "searchable", searchable)
	putBool(table, "searchOnBlur", t.searchOnBlur)
	// The renderer reads its own state back: without `search` the box would empty itself.
	putString(table, "search", state.Search)
	if query.Sort != nil {
		direction := "asc"
		if query.Sort.Descending {
			direction = "desc"
		}
		table["sort"] = Map{"column": query.Sort.Column, "direction": direction}
	}
	return table
}
