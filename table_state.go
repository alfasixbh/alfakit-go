package alfakit

import (
	"net/url"
	"strconv"
	"strings"
)

// TableState is a table's state, from the query string as the renderers write it
// (`search`, `sort`, `direction`, `page`, `perPage`). Nothing in it reaches SQL unchecked:
// the table matches the sort column against its sortable columns.
type TableState struct {
	Search string
	Sort   string
	// Direction is "asc", "desc" or "" (none or not valid).
	Direction  string
	Descending bool
	Page       int
	PerPage    int
}

// TableStateFrom reads a table's state from a query string.
func TableStateFrom(query url.Values) TableState {
	state := TableState{
		Search: strings.TrimSpace(query.Get("search")),
		Sort:   query.Get("sort"),
	}
	switch direction := strings.ToLower(query.Get("direction")); direction {
	case "asc", "desc":
		state.Direction, state.Descending = direction, direction == "desc"
	}
	if page, err := strconv.Atoi(query.Get("page")); err == nil && page > 0 {
		state.Page = page
	}
	if perPage, err := strconv.Atoi(query.Get("perPage")); err == nil && perPage > 0 {
		state.PerPage = perPage
	}
	return state
}
