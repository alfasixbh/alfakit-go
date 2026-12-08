package alfakit

// Map is a JSON object of the schema contract.
type Map = map[string]any

// Helpers that leave out a key the way PHP's Serializable::compact() and `?: null` do: a
// flag only when true, text only when not empty, a value only when not nil.

func putBool(m Map, key string, value bool) {
	if value {
		m[key] = true
	}
}

func putString(m Map, key, value string) {
	if value != "" {
		m[key] = value
	}
}

func putValue(m Map, key string, value any) {
	if value != nil {
		m[key] = value
	}
}

func putInt(m Map, key string, value *int) {
	if value != nil {
		m[key] = *value
	}
}

// Columns is how many grid columns children share: a number applies from the `lg`
// breakpoint up (`3` → {"default": 1, "lg": 3}); a map is used as given
// (`alfakit.Columns{"default": 1, "sm": 2, "xl": 4}`).
type Columns = map[string]any

// columnsOf normalises a columns setting (nil: the component's default).
func columnsOf(value any, fallback Columns) any {
	switch v := value.(type) {
	case nil:
		return fallback
	case int:
		return Columns{"default": 1, "lg": v}
	}
	return value
}

// spanOf normalises a column span: `2` → {"lg": 2}, "full" → {"default": "full"}, a map as
// given.
func spanOf(value any) any {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		if v == "full" {
			return Map{"default": "full"}
		}
		return Map{"lg": v}
	case int:
		return Map{"lg": v}
	}
	return value
}

// list returns an empty list instead of nil, so it marshals as [] rather than null.
func list[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

// putMap sets a map unless it is empty (PHP's `$array ?: null`).
func putMap(m Map, key string, value Map) {
	if len(value) > 0 {
		m[key] = value
	}
}
