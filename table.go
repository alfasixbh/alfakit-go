package alfakit

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

// TableGroup is a way to group a table's rows: by a column (or `author.name`), with a
// label. PHP: Tables\Grouping\Group.
type TableGroup struct {
	column      string
	label       string
	collapsible bool
}

// NewTableGroup groups rows by a column.
func NewTableGroup(column string) *TableGroup { return &TableGroup{column: column} }

// Label sets the label (default: made from the column).
func (g *TableGroup) Label(label string) *TableGroup { g.label = label; return g }

// Collapsible lets the user collapse the group's rows.
func (g *TableGroup) Collapsible() *TableGroup { g.collapsible = true; return g }

// LabelText is the label.
func (g *TableGroup) LabelText() string {
	if g.label != "" {
		return g.label
	}
	return LabelFromName(g.column, true)
}

// keyOf is a record's group ("" without a value).
func (g *TableGroup) keyOf(r *Record) string { return phpString(attributeState(r, g.column)) }

// persistence says which parts of a table's state the session keeps (nil: follow all).
type persistence struct {
	all                                                            bool
	filters, search, columnSearches, sort, perPage, columns, group *bool
}

// Table is what a list page shows: columns over a data source's records, with search,
// filters, sort, pagination, groups, summaries, selection and actions. PHP: Tables\Table.
type Table struct {
	columns                   []Column
	filters                   []TableFilter
	recordActions             []ActionItem
	recordActionsPosition     string
	headerActions             []ActionItem
	bulkActions               []ActionItem
	emptyStateActions         []ActionItem
	actionOwner               *ActionOwner
	constraints               []Constraint
	heading                   string
	description               string
	modelLabel                string
	pluralModelLabel          string
	defaultSort               *Sort
	noDefaultKeySort          bool
	defaultSortOptionLabel    string
	unpaginated               bool
	pageOptions               []any
	defaultPageOption         any
	searchPlaceholder         string
	searchDebounce            int
	searchOnBlur              bool
	searchable                *bool
	searchAttributes          []string
	noSplitSearchTerms        bool
	splitIndividualTerms      bool
	filtersLayout             string
	filtersFormColumns        any
	filtersFormWidth          string
	filtersFormMaxHeight      string
	hiddenFilterIndicators    bool
	deferFilters              bool
	filtersResetPosition      string
	striped                   bool
	stackedOnMobile           bool
	pollingInterval           string
	deferLoading              bool
	loadingSkeleton           bool
	extremePaginationLinks    bool
	recordURL                 func(r *Record) string
	openRecordURLInNewTab     bool
	recordClickAction         string
	recordClasses             func(r *Record) string
	selectable                *bool
	maxSelectableRecords      int
	selectCurrentPageOnly     bool
	recordSelectable          func(r *Record) bool
	keepSelectionWhenFiltered bool
	reorderColumn             string
	reorderDescending         bool
	beforeReordering          []func(order []string)
	afterReordering           []func(order []string)
	paginatedWhileReordering  bool
	reorderableColumns        bool
	// reorderDenied hides the reorder button from a user the resource refuses `update`
	// (the reorder endpoint answers them 403); records keep the reorder column's order.
	reorderDenied            bool
	columnOrder              []string
	emptyStateHeading        string
	emptyStateDescription    string
	emptyStateIcon           string
	groups                   []*TableGroup
	defaultGroup             string
	defaultGroupDirection    string
	groupingSettingsHidden   bool
	groupingDirectionHidden  bool
	collapsedGroupsByDefault bool
	noPageSummary            bool
	noAllTableSummary        bool
	persist                  persistence
	identifier               string
	columnManagerColumns     any
	columnManagerLayout      string
	virtualizeThreshold      int
}

// NewTable returns a table of columns.
func NewTable(columns ...Column) *Table {
	return &Table{columns: columns, pageOptions: []any{10, 25, 50, 100}, recordActionsPosition: "after-columns",
		searchDebounce: 500, filtersLayout: "dropdown", virtualizeThreshold: 50}
}

// Columns sets the columns.
func (t *Table) Columns(columns ...Column) *Table { t.columns = columns; return t }

// PushColumns adds columns after the others.
func (t *Table) PushColumns(columns ...Column) *Table {
	t.columns = append(t.columns, columns...)
	return t
}

// Filters sets the filters (NewSelectFilter, NewTernaryFilter, NewTrashedFilter, NewFilter).
func (t *Table) Filters(filters ...TableFilter) *Table { t.filters = filters; return t }

// PushFilters adds filters after the others.
func (t *Table) PushFilters(filters ...TableFilter) *Table {
	t.filters = append(t.filters, filters...)
	return t
}

// FiltersLayout is `dropdown` (default), `modal`, `above-content`,
// `above-content-collapsible`, `below-content`, `before-content`,
// `before-content-collapsible`, `after-content` or `after-content-collapsible`.
func (t *Table) FiltersLayout(layout string) *Table { t.filtersLayout = layout; return t }

// FiltersFormColumns is the filters form's columns: a number (from `lg`) or columns per
// breakpoint (`alfakit.Columns{"sm": 2, "xl": 3}`).
func (t *Table) FiltersFormColumns(columns any) *Table {
	t.filtersFormColumns = columnsOf(columns, nil)
	return t
}

// FiltersFormWidth is the filters dropdown's width (`sm` … `7xl`, `full`, `screen`).
func (t *Table) FiltersFormWidth(width string) *Table { t.filtersFormWidth = width; return t }

// FiltersFormMaxHeight is a CSS length (`400px`, `50vh`); anything else is ignored.
func (t *Table) FiltersFormMaxHeight(height string) *Table {
	t.filtersFormMaxHeight = ""
	for _, unit := range []string{"px", "rem", "em", "vh", "dvh", "svh", "lvh", "%"} {
		if number, ok := strings.CutSuffix(height, unit); ok {
			if _, err := strconv.ParseFloat(strings.TrimRight(number, "abcdefghijklmnopqrstuvwxyz"), 64); err == nil {
				t.filtersFormMaxHeight = height
			}
		}
	}
	return t
}

// HiddenFilterIndicators leaves out the indicators of active filters.
func (t *Table) HiddenFilterIndicators() *Table { t.hiddenFilterIndicators = true; return t }

// DeferFilters applies the filters when the user presses "Apply".
func (t *Table) DeferFilters() *Table { t.deferFilters = true; return t }

// FiltersResetActionPosition is `header` or `footer` (default).
func (t *Table) FiltersResetActionPosition(position string) *Table {
	t.filtersResetPosition = position
	if position == "footer" {
		t.filtersResetPosition = ""
	}
	return t
}

// RecordActions are the actions (and groups) of each row (default on a resource: View,
// Edit and Delete).
func (t *Table) RecordActions(actions ...ActionItem) *Table { t.recordActions = actions; return t }

// RecordActionsPosition is `after-columns` (default), `before-columns`, `before-cells` or
// `after-cells`.
func (t *Table) RecordActionsPosition(position string) *Table {
	t.recordActionsPosition = position
	return t
}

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

// EmptyStateActions are the actions shown when there are no records.
func (t *Table) EmptyStateActions(actions ...ActionItem) *Table {
	t.emptyStateActions = actions
	return t
}

// ModifyQueryUsing adds constraints every list of the table has.
func (t *Table) ModifyQueryUsing(constraints ...Constraint) *Table {
	t.constraints = append(t.constraints, constraints...)
	return t
}

// Heading is shown above the table.
func (t *Table) Heading(heading string) *Table { t.heading = heading; return t }

// Description is shown under the heading.
func (t *Table) Description(description string) *Table { t.description = description; return t }

// ModelLabel names one record ("post").
func (t *Table) ModelLabel(label string) *Table { t.modelLabel = label; return t }

// PluralModelLabel names records ("posts"; default: the model label's plural).
func (t *Table) PluralModelLabel(label string) *Table { t.pluralModelLabel = label; return t }

// DefaultSort orders the list when the request names no sortable column ("asc" or "desc").
func (t *Table) DefaultSort(column, direction string) *Table {
	t.defaultSort = &Sort{Column: column, Descending: strings.EqualFold(direction, "desc")}
	return t
}

// DefaultKeySort breaks ties between equal sort values by the key (default true).
func (t *Table) DefaultKeySort(enabled bool) *Table { t.noDefaultKeySort = !enabled; return t }

// DefaultSortOptionLabel names the default order in the sort menu.
func (t *Table) DefaultSortOptionLabel(label string) *Table {
	t.defaultSortOptionLabel = label
	return t
}

// Paginated sets the page sizes the user may choose.
func (t *Table) Paginated(options ...int) *Table {
	t.unpaginated = false
	t.pageOptions = make([]any, len(options))
	for i, option := range options {
		t.pageOptions[i] = option
	}
	return t
}

// PaginationPageOptions sets the page sizes, "all" included: `PaginationPageOptions(10, 25, "all")`.
func (t *Table) PaginationPageOptions(options ...any) *Table { t.pageOptions = options; return t }

// Unpaginated lists every record on one page.
func (t *Table) Unpaginated() *Table { t.unpaginated = true; return t }

// DefaultPerPage is the page size before the user chooses one.
func (t *Table) DefaultPerPage(perPage int) *Table { t.defaultPageOption = perPage; return t }

// DefaultPerPageAll lists every record until the user chooses a page size.
func (t *Table) DefaultPerPageAll() *Table { t.defaultPageOption = "all"; return t }

// ExtremePaginationLinks shows first and last page links.
func (t *Table) ExtremePaginationLinks() *Table { t.extremePaginationLinks = true; return t }

// SearchPlaceholder is shown in the empty search box.
func (t *Table) SearchPlaceholder(text string) *Table { t.searchPlaceholder = text; return t }

// SearchDebounce is how long the search waits after typing, in milliseconds (default 500).
func (t *Table) SearchDebounce(milliseconds int) *Table { t.searchDebounce = milliseconds; return t }

// SearchOnBlur searches when the box loses focus rather than while typing.
func (t *Table) SearchOnBlur() *Table { t.searchOnBlur = true; return t }

// Searchable shows (or, with false, hides) the search box whatever the columns say.
func (t *Table) Searchable(searchable bool) *Table { t.searchable = &searchable; return t }

// SearchAttributes also searches these attributes, which are not shown as columns
// (`slug`, `author.email`).
func (t *Table) SearchAttributes(attributes ...string) *Table {
	t.searchAttributes = attributes
	return t
}

// SplitSearchTerms splits the search into words, each of which must match (default true).
func (t *Table) SplitSearchTerms(split bool) *Table { t.noSplitSearchTerms = !split; return t }

// SplitIndividualSearchTerms splits the columns' own searches into words.
func (t *Table) SplitIndividualSearchTerms(split bool) *Table {
	t.splitIndividualTerms = split
	return t
}

// Striped shades every other row.
func (t *Table) Striped() *Table { t.striped = true; return t }

// StackedOnMobile shows rows as cards on small screens.
func (t *Table) StackedOnMobile() *Table { t.stackedOnMobile = true; return t }

// Poll reloads the records every interval ("10s").
func (t *Table) Poll(interval string) *Table { t.pollingInterval = interval; return t }

// DeferLoading loads the page without records; the renderer asks for them right after.
func (t *Table) DeferLoading() *Table { t.deferLoading = true; return t }

// LoadingSkeleton shows placeholder rows while loading.
func (t *Table) LoadingSkeleton() *Table { t.loadingSkeleton = true; return t }

// RecordURL makes each row a link ("" for none; unsafe URLs are dropped).
func (t *Table) RecordURL(url func(r *Record) string) *Table { t.recordURL = url; return t }

// OpenRecordURLInNewTab opens the rows' links in a new tab.
func (t *Table) OpenRecordURLInNewTab() *Table { t.openRecordURLInNewTab = true; return t }

// RecordClickAction makes clicking a row run a record action, by name. PHP: recordAction().
func (t *Table) RecordClickAction(name string) *Table { t.recordClickAction = name; return t }

// RecordClasses are CSS classes per row.
func (t *Table) RecordClasses(classes func(r *Record) string) *Table {
	t.recordClasses = classes
	return t
}

// Selectable shows the selection checkboxes (true) or never (false); by default they show
// when a bulk action is visible.
func (t *Table) Selectable(selectable bool) *Table { t.selectable = &selectable; return t }

// MaxSelectableRecords is the most records a bulk action may receive.
func (t *Table) MaxSelectableRecords(max int) *Table { t.maxSelectableRecords = max; return t }

// SelectCurrentPageOnly lets "select all" select the page's records only.
func (t *Table) SelectCurrentPageOnly() *Table { t.selectCurrentPageOnly = true; return t }

// CheckIfRecordIsSelectableUsing says which records can be selected.
func (t *Table) CheckIfRecordIsSelectableUsing(check func(r *Record) bool) *Table {
	t.recordSelectable = check
	return t
}

// DeselectAllRecordsWhenFiltered clears the selection when the filters or the search
// change (default true).
func (t *Table) DeselectAllRecordsWhenFiltered(deselect bool) *Table {
	t.keepSelectionWhenFiltered = !deselect
	return t
}

// Reorderable lets the user drag records into order, numbered in column ("asc" or "desc").
func (t *Table) Reorderable(column, direction string) *Table {
	t.reorderColumn, t.reorderDescending = column, strings.EqualFold(direction, "desc")
	return t
}

// BeforeReordering runs before a new order is saved, with the posted keys.
func (t *Table) BeforeReordering(hook func(order []string)) *Table {
	t.beforeReordering = append(t.beforeReordering, hook)
	return t
}

// AfterReordering runs after a new order is saved, with the posted keys.
func (t *Table) AfterReordering(hook func(order []string)) *Table {
	t.afterReordering = append(t.afterReordering, hook)
	return t
}

// PaginatedWhileReordering keeps the pages in reorder mode (by default it lists every
// record).
func (t *Table) PaginatedWhileReordering() *Table { t.paginatedWhileReordering = true; return t }

// ReorderableColumns lets the user drag columns into another order (kept in the session).
func (t *Table) ReorderableColumns() *Table { t.reorderableColumns = true; return t }

// WithColumnOrder is the user's column order (from the session).
func (t *Table) WithColumnOrder(order []string) *Table { t.columnOrder = order; return t }

// HasReorderableColumns reports whether the user may reorder the columns.
func (t *Table) HasReorderableColumns() bool { return t.reorderableColumns }

// IsReorderable reports whether the user may reorder the records.
func (t *Table) IsReorderable() bool { return t.reorderColumn != "" }

// ColumnManagerColumns is the column manager's columns (2, or per breakpoint).
func (t *Table) ColumnManagerColumns(columns any) *Table {
	if _, ok := columns.(map[string]any); !ok {
		columns = Map{"default": columns}
	}
	t.columnManagerColumns = columns
	return t
}

// ColumnManagerLayout is `dropdown` (default) or `modal`.
func (t *Table) ColumnManagerLayout(layout string) *Table {
	t.columnManagerLayout = layout
	if layout == "dropdown" {
		t.columnManagerLayout = ""
	}
	return t
}

// EmptyStateHeading is shown when there are no records ("No posts").
func (t *Table) EmptyStateHeading(text string) *Table { t.emptyStateHeading = text; return t }

// EmptyStateDescription is shown under the empty state's heading.
func (t *Table) EmptyStateDescription(text string) *Table { t.emptyStateDescription = text; return t }

// EmptyStateIcon is the empty state's icon (default "inbox").
func (t *Table) EmptyStateIcon(icon string) *Table { t.emptyStateIcon = icon; return t }

// Virtualize renders the rows as a virtual list above this many (default 50; 0 never).
func (t *Table) Virtualize(threshold int) *Table { t.virtualizeThreshold = threshold; return t }

// Groups are the ways to group the rows.
func (t *Table) Groups(groups ...*TableGroup) *Table { t.groups = groups; return t }

// GroupsBy groups by columns with their default labels.
func (t *Table) GroupsBy(columns ...string) *Table {
	t.groups = nil
	for _, column := range columns {
		t.groups = append(t.groups, NewTableGroup(column))
	}
	return t
}

// DefaultGroup is the group until the user picks another (direction "" for ascending); a
// group not yet in Groups is added.
func (t *Table) DefaultGroup(group *TableGroup, direction string) *Table {
	if !slices.ContainsFunc(t.groups, func(g *TableGroup) bool { return g.column == group.column }) {
		t.groups = append(t.groups, group)
	}
	t.defaultGroup, t.defaultGroupDirection = group.column, strings.ToLower(direction)
	return t
}

// GroupingSettingsHidden hides the group picker (the default group stays).
func (t *Table) GroupingSettingsHidden() *Table { t.groupingSettingsHidden = true; return t }

// GroupingDirectionSettingHidden hides the group direction picker.
func (t *Table) GroupingDirectionSettingHidden() *Table { t.groupingDirectionHidden = true; return t }

// CollapsedGroupsByDefault collapses the groups until the user opens them.
func (t *Table) CollapsedGroupsByDefault() *Table { t.collapsedGroupsByDefault = true; return t }

// Summaries says which summaries show: the page's and the whole table's (both by default).
func (t *Table) Summaries(page, allTable bool) *Table {
	t.noPageSummary, t.noAllTableSummary = !page, !allTable
	return t
}

// QueryStringIdentifier prefixes the table's query-string keys (`posts_search`), for
// several tables on a page.
func (t *Table) QueryStringIdentifier(identifier string) *Table { t.identifier = identifier; return t }

// Identifier is the query-string identifier.
func (t *Table) Identifier() string { return t.identifier }

// PersistInSession keeps filters, search, column searches, sort, page size, columns and
// group in the session.
func (t *Table) PersistInSession() *Table { t.persist.all = true; return t }

func on() *bool { v := true; return &v }

// PersistFiltersInSession keeps the filters in the session.
func (t *Table) PersistFiltersInSession() *Table { t.persist.filters = on(); return t }

// PersistSearchInSession keeps the search in the session.
func (t *Table) PersistSearchInSession() *Table { t.persist.search = on(); return t }

// PersistColumnSearchesInSession keeps the column searches in the session.
func (t *Table) PersistColumnSearchesInSession() *Table { t.persist.columnSearches = on(); return t }

// PersistSortInSession keeps the sort in the session.
func (t *Table) PersistSortInSession() *Table { t.persist.sort = on(); return t }

// PersistRecordsPerPageInSession keeps the page size in the session.
func (t *Table) PersistRecordsPerPageInSession() *Table { t.persist.perPage = on(); return t }

// PersistColumnsInSession keeps the toggled columns in the session.
func (t *Table) PersistColumnsInSession() *Table { t.persist.columns = on(); return t }

// PersistGroupInSession keeps the group in the session.
func (t *Table) PersistGroupInSession() *Table { t.persist.group = on(); return t }

// GetRecordActions are the row actions.
func (t *Table) GetRecordActions() []ActionItem { return t.recordActions }

// GetHeaderActions are the header actions.
func (t *Table) GetHeaderActions() []ActionItem { return t.headerActions }

// GetBulkActions are the bulk actions.
func (t *Table) GetBulkActions() []ActionItem { return t.bulkActions }

// GetEmptyStateActions are the empty state's actions.
func (t *Table) GetEmptyStateActions() []ActionItem { return t.emptyStateActions }

// Column is a column by name, or nil.
func (t *Table) Column(name string) Column {
	for _, column := range t.columns {
		if column.Name() == name {
			return column
		}
	}
	return nil
}

func (t *Table) modelLabelText(s *Scope) string {
	return orDefault(t.modelLabel, translatorOf(s).T("tables.record"))
}

func (t *Table) plural(s *Scope) string {
	switch {
	case t.pluralModelLabel != "":
		return t.pluralModelLabel
	case t.modelLabel != "":
		return Pluralize(t.modelLabel)
	}
	return translatorOf(s).T("tables.records")
}

func (t *Table) visibleFilters(s *Scope) []TableFilter {
	var visible []TableFilter
	for _, filter := range t.filters {
		if !filter.IsHidden(s) {
			visible = append(visible, filter)
		}
	}
	return visible
}

// shownColumns are the columns not hidden for the scope.
func (t *Table) shownColumns(s *Scope) []Column {
	var shown []Column
	for _, column := range t.columns {
		if !column.IsHidden(s) {
			shown = append(shown, column)
		}
	}
	return shown
}

// visibleColumns are the shown columns the column manager has not toggled off.
func (t *Table) visibleColumns(s *Scope, state TableState) []Column {
	var visible []Column
	for _, column := range t.shownColumns(s) {
		shared := column.shared()
		switch {
		case !shared.toggleable:
		case state.HasToggledColumns:
			if !slices.Contains(state.ToggledColumns, shared.name) {
				continue
			}
		case shared.toggledHiddenByDefault:
			continue
		}
		visible = append(visible, column)
	}
	return visible
}

// ordered puts the user's column order first, then the rest as declared.
func (t *Table) ordered(columns []Column) []Column {
	if !t.reorderableColumns || len(t.columnOrder) == 0 {
		return columns
	}
	var ordered []Column
	for _, name := range t.columnOrder {
		for _, column := range columns {
			if column.Name() == name {
				ordered = append(ordered, column)
			}
		}
	}
	for _, column := range columns {
		if !slices.Contains(ordered, column) {
			ordered = append(ordered, column)
		}
	}
	return ordered
}

// SanitizeColumnOrder is the column order to store: known, shown column names, each once.
func (t *Table) SanitizeColumnOrder(s *Scope, requested []any) []string {
	order := []string{}
	for _, item := range requested {
		name, ok := item.(string)
		if !ok || slices.Contains(order, name) {
			continue
		}
		if column := t.Column(name); column != nil && !column.IsHidden(s) {
			order = append(order, name)
		}
	}
	return order
}

func (t *Table) hasToggleableColumns() bool {
	return slices.ContainsFunc(t.columns, func(c Column) bool { return c.shared().toggleable })
}

func (t *Table) isSearchable(s *Scope) bool {
	if t.searchable != nil {
		return *t.searchable
	}
	return len(t.searchAttributes) > 0 || slices.ContainsFunc(t.shownColumns(s), func(c Column) bool { return c.shared().isGloballySearchable() })
}

// IsSelectionEnabled reports whether the selection checkboxes show: by default when a bulk
// action is visible.
func (t *Table) IsSelectionEnabled(s *Scope) bool {
	if t.selectable != nil {
		return *t.selectable
	}
	c := t.actionContext(s)
	for _, item := range t.bulkActions {
		if item.IsVisible(c) {
			return true
		}
	}
	return false
}

// actionContext is the context of the table's actions: the scope and the actions' owner.
func (t *Table) actionContext(s *Scope) *ActionContext {
	return NewActionContext(s).WithOwner(t.actionOwner)
}

// MaxSelectable is the most records a bulk action may receive (0 for no limit).
func (t *Table) MaxSelectable() int { return t.maxSelectableRecords }

// IsRecordSelectable reports whether a record can be selected.
func (t *Table) IsRecordSelectable(r *Record) bool {
	if t.selectable != nil && !*t.selectable {
		return false
	}
	return t.recordSelectable == nil || t.recordSelectable(r)
}

func (t *Table) unpaginatedForReordering(state TableState) bool {
	return t.offersReordering() && state.Reordering && !t.paginatedWhileReordering
}

// offersReordering reports whether the user is offered the reorder button: a reorderable
// table they may update.
func (t *Table) offersReordering() bool { return t.IsReorderable() && !t.reorderDenied }

// effectiveFilterState is the filters' state: the request's, or each filter's default
// until the filters are given (or restored from the session).
func (t *Table) effectiveFilterState(s *Scope, state TableState) *QueryMap {
	filters := NewQueryMap()
	for _, name := range state.Filters.Keys() {
		value, _ := state.Filters.Get(name)
		filters.Set(name, value)
	}
	given := state.filtersRestored || state.IsPresent("filters")
	for _, filter := range t.visibleFilters(s) {
		if _, ok := filters.Get(filter.Name()); !ok && !given && filter.filterShared().defaultState != nil {
			filters.Set(filter.Name(), filter.filterShared().defaultState)
		}
	}
	return filters
}

// filterState is one filter's state, completed by the filter.
func (t *Table) filterState(filter TableFilter, filters *QueryMap, s *Scope) FilterState {
	state := FilterState{}
	switch value := plainOf(filters, filter.Name()).(type) {
	case map[string]any:
		state = value
	}
	return filter.completeState(state, s)
}

func plainOf(m *QueryMap, key string) any {
	value, _ := m.Get(key)
	if nested, ok := value.(*QueryMap); ok {
		return nested.Value()
	}
	return value
}

// grouping is the group the rows are grouped by, with its direction.
func (t *Table) grouping(state TableState) (*TableGroup, bool) {
	find := func(column string) *TableGroup {
		for _, group := range t.groups {
			if group.column == column {
				return group
			}
		}
		return nil
	}
	defaultGroup := find(t.defaultGroup)
	group := defaultGroup
	if state.HasGroup && !t.groupingSettingsHidden {
		if state.Group == "" {
			group = nil
		} else if requested := find(state.Group); requested != nil {
			group = requested
		}
	}
	if group == nil {
		return nil, false
	}
	descending := group == defaultGroup && t.defaultGroupDirection == "desc"
	if !t.groupingDirectionHidden && state.GroupDirection != "" {
		descending = state.GroupDirection == "desc"
	}
	return group, descending
}

// effectiveSort is the order: the requested column when it is shown and sortable, else
// the default (none while ordered by the reorder column).
func (t *Table) effectiveSort(s *Scope, state TableState) *Sort {
	if column := t.Column(state.Sort); state.Sort != "" && column != nil && !column.IsHidden(s) && column.IsSortable() {
		return &Sort{Column: state.Sort, Descending: state.Descending()}
	}
	if t.IsReorderable() || t.defaultSort == nil {
		return nil
	}
	sort := *t.defaultSort
	return &sort
}

// perPage is the page size: the requested one when offered, the default, 10, or the first
// option; 0 for "all".
func (t *Table) perPage(state TableState) int {
	size := func(option any) int {
		if n, ok := option.(int); ok {
			return n
		}
		return 0
	}
	if state.PerPage != "" {
		for _, option := range t.pageOptions {
			if phpString(option) == state.PerPage {
				return size(option)
			}
		}
	}
	if t.defaultPageOption != nil {
		return size(t.defaultPageOption)
	}
	if len(t.pageOptions) == 0 || slices.Contains(t.pageOptions, any(10)) {
		return 10
	}
	return size(t.pageOptions[0])
}

func splitTerms(search string, words bool) []string {
	if words {
		return strings.Fields(search)
	}
	if search = strings.TrimSpace(search); search != "" {
		return []string{search}
	}
	return nil
}

// Query is the list query of a state: constraints from the table, filters, search and
// column searches; the order; the relationships to load. Names from the request are used
// only when a column, filter or group declares them, so nothing else reaches SQL.
func (t *Table) Query(state TableState, s *Scope) ListQuery {
	query := ListQuery{Constraints: slices.Clone(t.constraints), Page: max(state.Page, 1), NoKeyTiebreak: t.noDefaultKeySort}
	filters := t.effectiveFilterState(s, state)
	for _, filter := range t.visibleFilters(s) {
		applyFilter(filter, t.filterState(filter, filters, s), &query)
	}

	if search := strings.TrimSpace(state.Search); search != "" && (t.searchable == nil || *t.searchable) {
		var columns []string
		for _, column := range t.shownColumns(s) {
			if column.shared().isGloballySearchable() {
				columns = append(columns, column.shared().searchColumnsOrOwn()...)
			}
		}
		columns = append(columns, t.searchAttributes...)
		if len(columns) > 0 {
			for _, term := range splitTerms(search, !t.noSplitSearchTerms) {
				query.Constraints = append(query.Constraints, Search(columns, term))
			}
		}
	}

	for _, name := range state.ColumnSearches.Keys() {
		column := t.Column(name)
		if column == nil || column.IsHidden(s) || !column.shared().isIndividuallySearchable() {
			continue
		}
		split := t.splitIndividualTerms
		if column.shared().splitIndividualSearch != nil {
			split = *column.shared().splitIndividualSearch
		}
		term, _ := state.ColumnSearches.Get(name)
		for _, part := range splitTerms(phpString(term), split) {
			query.Constraints = append(query.Constraints, Search(column.shared().searchColumnsOrOwn(), part))
		}
	}

	if group, descending := t.grouping(state); group != nil {
		query.GroupOrder = &Sort{Column: group.column, Descending: descending}
	}

	if sort := t.effectiveSort(s, state); sort != nil {
		columns := []string{sort.Column}
		if column := t.Column(sort.Column); column != nil {
			columns = column.shared().sortColumnsOrOwn()
		}
		query.Sort = &Sort{Column: columns[0], Descending: sort.Descending}
		for _, column := range columns[1:] {
			query.ThenBy = append(query.ThenBy, Sort{Column: column, Descending: sort.Descending})
		}
	} else if t.IsReorderable() {
		query.Sort = &Sort{Column: t.reorderColumn, Descending: t.reorderDescending}
	}

	var with []string
	add := func(relation string) {
		if !slices.Contains(with, relation) {
			with = append(with, relation)
		}
	}
	for _, column := range t.columns {
		for _, relation := range column.shared().relationships() {
			add(relation)
		}
	}
	for _, group := range t.groups {
		if i := strings.LastIndexByte(group.column, '.'); i > 0 {
			add(group.column[:i])
		}
	}
	query.With = with
	return query
}

// context loads the options of the relationships the columns and filters show.
func (t *Table) context(ctx context.Context, s *Scope, source DataSource) (*columnContext, error) {
	c := &columnContext{relationOptions: map[string][]Option{}, scope: s, owner: t.actionOwner}
	var relations []string
	for _, column := range t.columns {
		if preload, ok := column.(relationColumn); ok {
			relations = append(relations, preload.relationsToPreload()...)
		}
	}
	for _, filter := range t.visibleFilters(s) {
		if preload, ok := filter.(relationColumn); ok {
			relations = append(relations, preload.relationsToPreload()...)
		}
	}
	options, ok := source.(OptionsSource)
	for _, relation := range relations {
		if _, loaded := c.relationOptions[relation]; loaded || !ok {
			continue
		}
		found, err := options.Options(ctx, OptionsQuery{Relation: relation})
		if err != nil {
			return nil, err
		}
		c.relationOptions[relation] = found
	}
	return c, nil
}

// selectionScope is the selection's fingerprint: a change of filters, search, column
// searches or tab clears the selection.
func (t *Table) selectionScope(state TableState) any {
	if t.keepSelectionWhenFiltered {
		return nil
	}
	fingerprint := []any{state.Filters, optionalString(state.Search), state.ColumnSearches, optionalString(state.ActiveTab)}
	return md5Hex(phpJSON(fingerprint))[:12]
}

// RecordsByKeys reads records again with the table's constraints (trashed ones included),
// so a request reaches only records the table lists.
func (t *Table) RecordsByKeys(ctx context.Context, source DataSource, keys []any) ([]*Record, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	query := ListQuery{Constraints: append(slices.Clone(t.constraints), Keys(keys...)), Trashed: WithTrashed, Page: 1, NoKeyTiebreak: true}
	return source.List(ctx, query)
}

// SelectedRecords are the records a bulk action runs on: the posted keys among the records
// the table lists (or, with all, every record matching the state), keeping the selectable
// ones. Selecting more than MaxSelectableRecords answers a *TableError with status 422.
func (t *Table) SelectedRecords(ctx context.Context, source DataSource, keys []any, all bool, state TableState, s *Scope) ([]*Record, error) {
	var records []*Record
	var err error
	if all {
		records, err = t.AllFilteredRecords(ctx, source, state, s)
	} else {
		var scalars []any
		for _, key := range keys {
			if isScalar(key) {
				scalars = append(scalars, key)
			}
		}
		records, err = t.RecordsByKeys(ctx, source, scalars)
	}
	if err != nil {
		return nil, err
	}
	selected := []*Record{}
	for _, record := range records {
		if t.IsRecordSelectable(record) {
			selected = append(selected, record)
		}
	}
	if t.maxSelectableRecords > 0 && len(selected) > t.maxSelectableRecords {
		message := translatorOf(s).Choice("tables.selection.max_exceeded", t.maxSelectableRecords, "count", strconv.Itoa(t.maxSelectableRecords))
		return nil, &TableError{Status: 422, Message: message}
	}
	return selected, nil
}

// AllFilteredRecords are every record matching a state's filters and search (a bulk
// action's "select all").
func (t *Table) AllFilteredRecords(ctx context.Context, source DataSource, state TableState, s *Scope) ([]*Record, error) {
	query := t.Query(state, s)
	query.Page, query.PerPage, query.With = 1, 0, nil
	return source.List(ctx, query)
}

// Load reads the page of records for a state and returns the table in the schema contract
// (`TableSchema`, without the page's `key` and `component`).
func (t *Table) Load(ctx context.Context, source DataSource, state TableState, s *Scope) (Map, error) {
	if state.Filters == nil {
		state.Filters = NewQueryMap()
	}
	if state.ColumnSearches == nil {
		state.ColumnSearches = NewQueryMap()
	}
	c, err := t.context(ctx, s, source)
	if err != nil {
		return nil, err
	}
	deferred := t.deferLoading && !state.LoadDeferred
	group, groupDescending := t.grouping(state)
	visible := t.visibleColumns(s, state)
	filters := t.visibleFilters(s)
	filterState := t.effectiveFilterState(s, state)
	query := t.Query(state, s)
	perPage := t.perPage(state)
	unpaginated := t.unpaginated || perPage == 0 || t.unpaginatedForReordering(state)
	if !unpaginated {
		query.PerPage = perPage
	}

	var records []*Record
	total := 0
	if !deferred {
		if !unpaginated {
			if total, err = source.Count(ctx, query); err != nil {
				return nil, err
			}
			query.Page = min(query.Page, max(1, (total+perPage-1)/perPage))
		}
		if records, err = source.List(ctx, query); err != nil {
			return nil, err
		}
		if unpaginated {
			total = len(records)
		}
	}

	m := Map{"type": "Table", "modelLabel": t.modelLabelText(s), "pluralModelLabel": t.plural(s)}
	putString(m, "identifier", t.identifier)
	putString(m, "heading", t.heading)
	putString(m, "description", t.description)

	columnSchemas := []Map{}
	for _, column := range t.ordered(t.shownColumns(s)) {
		columnSchemas = append(columnSchemas, columnSchema(column, c))
	}
	m["columns"] = columnSchemas
	names := []string{}
	for _, column := range t.ordered(visible) {
		names = append(names, column.Name())
	}
	m["visibleColumns"] = names
	putBool(m, "reorderableColumns", t.reorderableColumns)
	putBool(m, "toggleableColumns", t.hasToggleableColumns())

	if len(filters) > 0 {
		schemas := []Map{}
		for _, filter := range filters {
			schemas = append(schemas, filterSchema(filter, s, c))
		}
		m["filters"] = schemas
	}
	m["filtersLayout"] = t.filtersLayout
	putBool(m, "deferFilters", t.deferFilters)
	explicit := t.persistedStateKeys()
	if !slices.Contains(explicit, "filters") && slices.ContainsFunc(filters, func(f TableFilter) bool { return f.filterShared().defaultState != nil }) {
		explicit = append(explicit, "filters")
	}
	if len(explicit) > 0 {
		m["persistedState"] = explicit
	}
	putValue(m, "filtersFormColumns", t.filtersFormColumns)
	putString(m, "filtersFormWidth", t.filtersFormWidth)
	putString(m, "filtersFormMaxHeight", t.filtersFormMaxHeight)
	putBool(m, "hiddenFilterIndicators", t.hiddenFilterIndicators)
	if filterState.Len() > 0 {
		m["filterState"] = filterState.Value()
	}
	indicators := []Map{}
	for _, filter := range filters {
		for _, indicator := range filterIndicators(filter, t.filterState(filter, filterState, s), c) {
			entry := Map{"filter": filter.Name(), "label": indicator.label}
			putString(entry, "removeField", indicator.removeField)
			if indicator.notRemovable {
				entry["removable"] = false
			}
			indicators = append(indicators, entry)
		}
	}
	if len(indicators) > 0 {
		m["filterIndicators"] = indicators
	}
	if actions := ActionSchemas(t.headerActions, t.actionContext(s)); len(actions) > 0 {
		m["headerActions"] = actions
	}
	if bulk := ActionSchemas(t.bulkActions, t.actionContext(s)); len(bulk) > 0 {
		m["bulkActions"] = bulk
	}
	m["recordActionsPosition"] = t.recordActionsPosition
	putString(m, "recordAction", t.recordClickAction)

	if !deferred {
		rows := []Map{}
		for index, record := range records {
			rows = append(rows, t.row(record, s, RowLoop{Index: index, Count: len(records)}, visible, group, c))
		}
		m["records"] = rows
		if pagination := t.pagination(state, query, len(records), total, unpaginated); pagination != nil {
			m["pagination"] = pagination
		}
	}
	if sort := t.effectiveSort(s, state); sort != nil {
		direction := "asc"
		if sort.Descending {
			direction = "desc"
		}
		m["sort"] = Map{"column": sort.Column, "direction": direction}
	}
	putString(m, "defaultSortOptionLabel", t.defaultSortOptionLabel)
	if t.hasToggleableColumns() || t.reorderableColumns {
		putString(m, "columnManagerLayout", t.columnManagerLayout)
		putValue(m, "columnManagerColumns", t.columnManagerColumns)
	}
	putString(m, "filtersResetActionPosition", t.filtersResetPosition)
	putBool(m, "extremePaginationLinks", t.extremePaginationLinks)
	putBool(m, "loadingSkeleton", t.loadingSkeleton)
	// The renderer reads its own state back: without `search` the box would empty itself.
	putString(m, "search", state.Search)
	if state.ColumnSearches.Len() > 0 {
		m["columnSearches"] = state.ColumnSearches.Value()
	}
	putBool(m, "searchable", t.isSearchable(s))
	putBool(m, "stackedOnMobile", t.stackedOnMobile)
	m["searchPlaceholder"] = orDefault(t.searchPlaceholder, s.T("tables.search.placeholder"))
	m["searchDebounce"] = t.searchDebounce
	putBool(m, "searchOnBlur", t.searchOnBlur)
	putBool(m, "striped", t.striped)
	if t.IsSelectionEnabled(s) {
		m["selectable"] = true
		putBool(m, "selectCurrentPageOnly", t.selectCurrentPageOnly)
		if t.maxSelectableRecords > 0 {
			m["maxSelectableRecords"] = t.maxSelectableRecords
		}
		putValue(m, "selectionScope", t.selectionScope(state))
	} else {
		putBool(m, "selectCurrentPageOnly", t.selectCurrentPageOnly)
	}
	putString(m, "pollingInterval", t.pollingInterval)
	if t.offersReordering() {
		m["reorderable"] = true
		putBool(m, "reordering", state.Reordering)
		putBool(m, "paginatedWhileReordering", t.paginatedWhileReordering)
	}
	putBool(m, "deferLoading", deferred)

	emptyActions := ActionSchemas(t.emptyStateActions, t.actionContext(s))
	m["emptyState"] = Map{
		"heading":     orDefault(t.emptyStateHeading, s.T("tables.empty.heading", "label", t.plural(s))),
		"description": optionalString(t.emptyStateDescription),
		"icon":        orDefault(t.emptyStateIcon, "inbox"),
		"actions":     nil,
	}
	if len(emptyActions) > 0 {
		m["emptyState"].(Map)["actions"] = emptyActions
	}

	if !deferred {
		summaries, err := t.summaries(ctx, s, source, query, records, total, visible, unpaginated)
		if err != nil {
			return nil, err
		}
		putValue(m, "summaries", summaries)
	}
	if t.virtualizeThreshold > 0 {
		m["virtualize"] = Map{"threshold": t.virtualizeThreshold}
	}

	if len(t.groups) > 0 {
		if !t.groupingSettingsHidden {
			groups := []Map{}
			for _, g := range t.groups {
				groups = append(groups, Map{"id": g.column, "label": g.LabelText()})
			}
			m["groups"] = groups
		}
		putBool(m, "groupingDirectionSettingHidden", t.groupingDirectionHidden)
		if group != nil {
			direction := "asc"
			if groupDescending {
				direction = "desc"
			}
			grouping := Map{"group": group.column, "label": group.LabelText(), "direction": direction}
			putBool(grouping, "collapsible", group.collapsible)
			putBool(grouping, "collapsedByDefault", t.collapsedGroupsByDefault)
			m["grouping"] = grouping
			if !deferred {
				recordGroups, err := t.recordGroups(ctx, s, source, query, records, group, visible)
				if err != nil {
					return nil, err
				}
				m["recordGroups"] = recordGroups
			}
		}
	}
	return m, nil
}

// row is one record: key, link, selectability, classes, group, cells and record actions.
func (t *Table) row(r *Record, s *Scope, loop RowLoop, columns []Column, group *TableGroup, c *columnContext) Map {
	cells := Map{}
	for _, column := range columns {
		cells[column.Name()] = columnCell(column, r, s, loop, c)
	}
	row := Map{"key": r.Key}
	if t.recordURL != nil {
		if url := safeURL(t.recordURL(r)); url != "" {
			row["url"] = url
			putBool(row, "openUrlInNewTab", t.openRecordURLInNewTab)
		}
	}
	putBool(row, "selectable", t.IsRecordSelectable(r))
	if t.recordClasses != nil {
		putString(row, "classes", t.recordClasses(r))
	}
	if group != nil {
		row["group"] = group.keyOf(r)
	}
	row["cells"] = cells
	if actions := ActionSchemas(t.recordActions, t.actionContext(s).WithRecord(r)); len(actions) > 0 {
		row["actions"] = actions
	}
	return row
}

func (t *Table) pagination(state TableState, query ListQuery, count, total int, unpaginated bool) Map {
	options := t.pageOptions
	if options == nil {
		options = []any{}
	}
	if unpaginated {
		if t.unpaginated || t.unpaginatedForReordering(state) {
			return nil
		}
		from := 0
		if count > 0 {
			from = 1
		}
		return Map{"currentPage": 1, "lastPage": 1, "perPage": "all", "total": count, "from": from, "to": count, "pageOptions": options}
	}
	size := max(query.PerPage, 1)
	last := max(1, (total+size-1)/size)
	current := min(max(query.Page, 1), last)
	from, to := 0, 0
	if count > 0 {
		from = (current-1)*size + 1
		to = from + count - 1
	}
	return Map{"currentPage": current, "lastPage": last, "perPage": size, "total": total, "from": from, "to": to, "pageOptions": options}
}

// summarized are the visible columns with summarizers.
func summarized(columns []Column) []Column {
	var found []Column
	for _, column := range columns {
		if len(column.shared().summarizers) > 0 {
			found = append(found, column)
		}
	}
	return found
}

// summaries are the columns' summaries: `{page?, all?}`, or nil.
func (t *Table) summaries(ctx context.Context, s *Scope, source DataSource, query ListQuery, records []*Record, total int, columns []Column, unpaginated bool) (any, error) {
	columns = summarized(columns)
	aggregates, ok := source.(AggregateSource)
	if len(columns) == 0 || !ok || (t.noPageSummary && t.noAllTableSummary) {
		return nil, nil
	}
	summaries := Map{}
	if !t.noPageSummary && !unpaginated && len(records) > 0 && total > len(records) {
		pageQuery := query
		keys := make([]any, len(records))
		for i, record := range records {
			keys[i] = record.Key
		}
		pageQuery.Constraints = append(slices.Clone(query.Constraints), Keys(keys...))
		values, err := summarize(ctx, s, aggregates, pageQuery, columns, "")
		if err != nil {
			return nil, err
		}
		summaries["page"] = Map{"label": translatorOf(s).T("tables.summaries.page"), "values": values[""]}
	}
	if !t.noAllTableSummary {
		values, err := summarize(ctx, s, aggregates, query, columns, "")
		if err != nil {
			return nil, err
		}
		summaries["all"] = Map{"label": translatorOf(s).T("tables.summaries.all", "label", t.plural(s)), "values": values[""]}
	}
	if len(summaries) == 0 {
		return nil, nil
	}
	return summaries, nil
}

// summarize computes the summarizers of columns per group key ("" without grouping):
// `{group: {column: [{label, value}]}}`.
func summarize(ctx context.Context, s *Scope, source AggregateSource, query ListQuery, columns []Column, groupBy string) (map[string]Map, error) {
	groups := map[string]Map{}
	base := query
	base.Sort, base.ThenBy, base.GroupOrder, base.PerPage = nil, nil, nil, 0
	for _, column := range columns {
		shared := column.shared()
		for _, summarizer := range shared.summarizers {
			attribute := orDefault(summarizer.attribute, shared.name)
			if strings.Contains(attribute, ".") {
				continue
			}
			perGroup := map[string][]any{}
			var order []string
			for _, function := range summarizer.aggregates() {
				rows, err := source.Aggregate(ctx, base, function, attribute, groupBy)
				if err != nil {
					return nil, err
				}
				for _, row := range rows {
					key := ""
					if groupBy != "" {
						key = phpString(row.Group)
					}
					if _, seen := perGroup[key]; !seen {
						order = append(order, key)
					}
					perGroup[key] = append(perGroup[key], row.Value)
				}
			}
			if groupBy == "" && len(perGroup) == 0 {
				for _, function := range summarizer.aggregates() {
					var value any
					if function == AggregateCount {
						value = 0
					}
					perGroup[""] = append(perGroup[""], value)
				}
				order = append(order, "")
			}
			for _, key := range order {
				if groups[key] == nil {
					groups[key] = Map{}
				}
				entries, _ := groups[key][shared.name].([]Map)
				groups[key][shared.name] = append(entries, summarizer.entry(perGroup[key], s))
			}
		}
	}
	return groups, nil
}

func (t *Table) recordGroups(ctx context.Context, s *Scope, source DataSource, query ListQuery, records []*Record, group *TableGroup, columns []Column) ([]Map, error) {
	var keys []string
	for _, record := range records {
		if key := group.keyOf(record); !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	summaries := map[string]Map{}
	if aggregates, ok := source.(AggregateSource); ok && len(summarized(columns)) > 0 && !strings.Contains(group.column, ".") {
		var err error
		if summaries, err = summarize(ctx, s, aggregates, query, summarized(columns), group.column); err != nil {
			return nil, err
		}
	}
	label := group.LabelText()
	found := []Map{}
	for _, key := range keys {
		title := key
		if key == "" {
			title = translatorOf(s).T("tables.grouping.empty")
		}
		entry := Map{"key": key, "title": label + ": " + title}
		if summary := summaries[key]; len(summary) > 0 {
			entry["summary"] = summary
		}
		putBool(entry, "collapsible", group.collapsible)
		found = append(found, entry)
	}
	return found, nil
}

// ReorderRecords saves a reorderable table's new order of the records the renderer sends,
// among the records the table lists: the moved records swap the positions they hold, or,
// with missing or tied positions, every listed record is renumbered. It answers
// ErrNotSupported for a table that is not reorderable, and ErrRecordNotListed for a key
// the table does not list.
func (t *Table) ReorderRecords(ctx context.Context, source DataSource, order []any) error {
	if !t.IsReorderable() {
		return ErrNotSupported
	}
	var keys []string
	for _, key := range order {
		if isScalar(key) {
			if text := phpString(key); !slices.Contains(keys, text) {
				keys = append(keys, text)
			}
		}
	}
	listed, err := source.List(ctx, ListQuery{Constraints: t.constraints, Sort: &Sort{Column: t.reorderColumn, Descending: t.reorderDescending}, Page: 1})
	if err != nil {
		return err
	}
	find := func(key string) *Record {
		for _, record := range listed {
			if record.KeyString() == key {
				return record
			}
		}
		return nil
	}
	var moved []*Record
	for _, key := range keys {
		record := find(key)
		if record == nil {
			return ErrRecordNotListed
		}
		moved = append(moved, record)
	}

	for _, hook := range t.beforeReordering {
		hook(keys)
	}
	if err := t.saveOrder(ctx, source, keys, listed, moved, find); err != nil {
		return err
	}
	for _, hook := range t.afterReordering {
		hook(keys)
	}
	return nil
}

// saveOrder writes the positions of a new order (see ReorderRecords).
func (t *Table) saveOrder(ctx context.Context, source DataSource, keys []string, listed, moved []*Record, find func(string) *Record) error {
	var positions []float64
	distinct := map[string]bool{}
	complete := true
	for _, record := range moved {
		value := record.Attributes[t.reorderColumn]
		number, ok := toFloat(value)
		complete = complete && value != nil && ok
		positions = append(positions, number)
		distinct[phpString(value)] = true
	}
	if complete && len(distinct) == len(positions) {
		slices.Sort(positions)
		if t.reorderDescending {
			slices.Reverse(positions)
		}
		for i, record := range moved {
			if current, _ := toFloat(record.Attributes[t.reorderColumn]); current != positions[i] {
				if err := source.Update(ctx, record.Key, map[string]any{t.reorderColumn: positionValue(positions[i])}); err != nil {
					return err
				}
			}
		}
		return nil
	}

	queue := slices.Clone(keys)
	for index, record := range listed {
		key := record.KeyString()
		if slices.Contains(keys, key) && len(queue) > 0 {
			key, queue = queue[0], queue[1:]
		}
		position := index + 1
		if t.reorderDescending {
			position = len(listed) - index
		}
		target := find(key)
		if phpString(target.Attributes[t.reorderColumn]) != strconv.Itoa(position) {
			if err := source.Update(ctx, target.Key, map[string]any{t.reorderColumn: position}); err != nil {
				return err
			}
		}
	}
	return nil
}

func positionValue(position float64) any {
	if position == float64(int64(position)) {
		return int64(position)
	}
	return position
}
