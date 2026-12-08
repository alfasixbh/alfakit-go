package alfakit

import "slices"

// persistedStateKeys are the state keys the session keeps, in PHP's order.
func (t *Table) persistedStateKeys() []string {
	resolve := func(setting *bool) bool {
		if setting != nil {
			return *setting
		}
		return t.persist.all
	}
	keys := []string{}
	for _, entry := range []struct {
		key     string
		setting *bool
	}{
		{"filters", t.persist.filters}, {"search", t.persist.search}, {"columnSearch", t.persist.columnSearches},
		{"sort", t.persist.sort}, {"perPage", t.persist.perPage}, {"columns", t.persist.columns}, {"group", t.persist.group},
	} {
		if resolve(entry.setting) {
			keys = append(keys, entry.key)
		}
	}
	return keys
}

// PersistsState reports whether the session keeps some of the table's state.
func (t *Table) PersistsState() bool { return len(t.persistedStateKeys()) > 0 }

// ApplyPersistedState restores the state the request left out from what the session stored,
// and returns the state with what to store now (nil when nothing changed).
func (t *Table) ApplyPersistedState(state TableState, stored map[string]any) (TableState, map[string]any) {
	keys := t.persistedStateKeys()
	if len(keys) == 0 {
		return state, nil
	}
	next := map[string]any{}
	for key, value := range stored {
		next[key] = value
	}
	changed := false
	pair := func(value any) (string, string, bool) {
		items, ok := value.([]any)
		if !ok || len(items) == 0 {
			return "", "", false
		}
		first, ok := items[0].(string)
		if !ok {
			return "", "", false
		}
		direction := ""
		if len(items) > 1 {
			if d, ok := items[1].(string); ok && (d == "asc" || d == "desc") {
				direction = d
			}
		}
		return first, direction, true
	}
	orNil := func(text string) any {
		if text == "" {
			return nil
		}
		return text
	}

	for _, key := range keys {
		if state.IsPresent(key) {
			switch key {
			case "filters":
				next[key] = state.Filters.Value()
			case "search":
				next[key] = orNil(state.Search)
			case "columnSearch":
				next[key] = state.ColumnSearches.Value()
			case "sort":
				if state.Sort == "" {
					next[key] = nil
				} else {
					next[key] = []any{state.Sort, orNil(state.Direction)}
				}
			case "perPage":
				next[key] = orNil(state.PerPage)
			case "columns":
				next[key] = listItems(state.ToggledColumns)
			default:
				if !state.HasGroup {
					next[key] = nil
				} else {
					next[key] = []any{state.Group, orNil(state.GroupDirection)}
				}
			}
			changed = true
			continue
		}
		value, ok := stored[key]
		if !ok {
			continue
		}
		switch key {
		case "filters":
			state.Filters = queryMapOf(value)
			state.filtersRestored = true
		case "search":
			state.Search, _ = value.(string)
		case "columnSearch":
			searches := NewQueryMap()
			if m, ok := value.(map[string]any); ok {
				names := make([]string, 0, len(m))
				for name := range m {
					names = append(names, name)
				}
				slices.Sort(names)
				for _, name := range names {
					if text, ok := m[name].(string); ok {
						searches.Set(name, text)
					}
				}
			}
			state.ColumnSearches = searches
		case "sort":
			state.Sort, state.Direction, _ = pair(value)
		case "perPage":
			state.PerPage = phpString(value)
		case "columns":
			if items, ok := value.([]any); ok {
				state.HasToggledColumns = true
				state.ToggledColumns = []string{}
				for _, item := range items {
					if text, ok := item.(string); ok {
						state.ToggledColumns = append(state.ToggledColumns, text)
					}
				}
			}
		default:
			requested := state.GroupDirection
			group, direction, ok := pair(value)
			state.Group, state.GroupDirection, state.HasGroup = group, direction, ok
			// A new direction for the stored group keeps the group.
			if state.IsPresent("groupDirection") && ok {
				state.GroupDirection = requested
				next["group"] = []any{state.Group, orNil(state.GroupDirection)}
				changed = true
			}
		}
	}
	if !changed {
		return state, nil
	}
	return state, next
}

// queryMapOf turns stored plain values back into a *QueryMap (keys sorted).
func queryMapOf(value any) *QueryMap {
	out := NewQueryMap()
	switch v := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			out.Set(key, queryValueOf(v[key]))
		}
	case []any:
		for _, item := range v {
			out.Set(out.nextIndex(), queryValueOf(item))
		}
	}
	return out
}

func queryValueOf(value any) any {
	switch value.(type) {
	case map[string]any, []any:
		return queryMapOf(value)
	}
	return value
}
