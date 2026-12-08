package alfakit

import (
	"strconv"
	"strings"
)

// tableStateKeys are the state keys whose presence in the request counts: session
// persistence restores only the absent ones.
var tableStateKeys = []string{"search", "sort", "filters", "columnSearch", "group", "groupDirection", "perPage", "columns"}

// TableState is a table's state, from the query string as the renderers write it (`search`,
// `sort`, `direction`, `page`, `perPage`, `filters[…]`, `columnSearch[…]`, `columns[]`,
// `group`, `groupDirection`, `reordering`, `activeTab`), each key prefixed with the table's
// query-string identifier when it has one (`posts_search`). Nothing in it reaches SQL
// unchecked: the table matches names against its columns, filters and groups. PHP:
// Tables\TableState.
type TableState struct {
	Search string
	Sort   string
	// Direction is "asc", "desc" or "" (none or not valid).
	Direction string
	// Filters are each filter's form state by filter name (`{"value": "draft"}`), in the
	// request's order.
	Filters *QueryMap
	// ColumnSearches are the columns' own searches by column name.
	ColumnSearches *QueryMap
	// Page is 1-based.
	Page int
	// PerPage is a page size or "all", as requested ("" for none).
	PerPage string
	// ToggledColumns are the toggleable columns shown, when HasToggledColumns.
	ToggledColumns    []string
	HasToggledColumns bool
	// LoadDeferred is an Inertia partial reload: a DeferLoading table loads its records.
	LoadDeferred bool
	// Group is the requested group; HasGroup with an empty Group is explicitly none.
	Group          string
	HasGroup       bool
	GroupDirection string
	// Present are the state keys the request carried, even empty.
	Present []string
	// Reordering is the reorder mode of a reorderable table.
	Reordering bool
	// ActiveTab is the list tab, part of the selection fingerprint.
	ActiveTab string

	filtersRestored bool
}

// Descending reports whether the request asks for descending order.
func (s TableState) Descending() bool { return s.Direction == "desc" }

// IsPresent reports whether the request carried a state key.
func (s TableState) IsPresent(key string) bool {
	for _, present := range s.Present {
		if present == key {
			return true
		}
	}
	return false
}

// ParseTableState reads a table's state from a raw query string; identifier is the table's
// query-string identifier ("" for none).
func ParseTableState(rawQuery, identifier string) TableState {
	return TableStateFromQuery(ParseQuery(rawQuery), identifier)
}

// TableStateFromQuery reads a table's state from a parsed query string.
func TableStateFromQuery(query *QueryMap, identifier string) TableState {
	key := func(name string) string {
		if identifier != "" {
			return identifier + "_" + name
		}
		return name
	}
	scalar := func(name string) (string, bool) {
		value, ok := query.Get(key(name))
		if !ok {
			return "", false
		}
		text, isText := value.(string)
		return text, isText
	}
	direction := func(name string) string {
		text, _ := scalar(name)
		switch d := strings.ToLower(text); d {
		case "asc", "desc":
			return d
		}
		return ""
	}

	state := TableState{Direction: direction("direction"), GroupDirection: direction("groupDirection"), Page: 1,
		Filters: NewQueryMap(), ColumnSearches: NewQueryMap()}
	if search, ok := scalar("search"); ok {
		state.Search = strings.TrimSpace(search)
	}
	state.Sort, _ = scalar("sort")
	if page, ok := scalar("page"); ok {
		if n, err := strconv.ParseFloat(strings.TrimSpace(page), 64); err == nil && n > 1 {
			state.Page = int(n)
		}
	}
	state.PerPage, _ = scalar("perPage")
	state.ActiveTab, _ = scalar("activeTab")
	if reordering, ok := scalar("reordering"); ok {
		state.Reordering = validateBool(reordering)
	}

	// `?filters[0][value]=x` and `?filters[status]=draft` are not filter state.
	if filters, ok := query.Get(key("filters")); ok {
		if filters, ok := filters.(*QueryMap); ok {
			for _, name := range filters.Keys() {
				value, _ := filters.Get(name)
				if form, ok := value.(*QueryMap); ok && !allDigits(name) {
					state.Filters.Set(name, form)
				}
			}
		}
	}
	if searches, ok := query.Get(key("columnSearch")); ok {
		if searches, ok := searches.(*QueryMap); ok {
			for _, name := range searches.Keys() {
				value, _ := searches.Get(name)
				if text, ok := value.(string); ok && !allDigits(name) && strings.TrimSpace(text) != "" {
					state.ColumnSearches.Set(name, strings.TrimSpace(text))
				}
			}
		}
	}
	if columns, ok := query.Get(key("columns")); ok {
		state.HasToggledColumns = true
		state.ToggledColumns = []string{}
		for _, item := range listItems(columns) {
			if text, ok := item.(string); ok && text != "" {
				state.ToggledColumns = append(state.ToggledColumns, text)
			}
		}
	}
	if _, ok := query.Get(key("group")); ok {
		state.HasGroup = true
		group, _ := scalar("group")
		state.Group = strings.TrimSpace(group)
	}
	for _, name := range tableStateKeys {
		if _, ok := query.Get(key(name)); ok {
			state.Present = append(state.Present, name)
		}
	}
	return state
}

func allDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
