package alfakit

import (
	"fmt"
	"strconv"
	"time"
)

// Record is one row, keyed by column name. Resources are described at runtime, so rows are
// not typed structs; the application's models stay behind a [DataSource]. A loaded
// belongs-to relationship is a nested map under the relationship's name (`author`).
type Record struct {
	Key        any
	Attributes map[string]any
}

// NewRecord returns a record with its key and attributes.
func NewRecord(key any, attributes map[string]any) *Record {
	if attributes == nil {
		attributes = map[string]any{}
	}
	return &Record{Key: key, Attributes: attributes}
}

// Get is an attribute by dotted path: `title`, or `author.name` for a loaded relationship.
func (r *Record) Get(path string) any {
	if r == nil {
		return nil
	}
	value, _ := lookup(r.Attributes, path)
	return value
}

// Text is the attribute as display text, or "" for null and missing.
func (r *Record) Text(path string) string {
	text, _ := textOf(r.Get(path))
	return text
}

// KeyString is the key as the string a URL and the client use.
func (r *Record) KeyString() string {
	return keyString(r.Key)
}

// keyString is a key as text: 7 → "7", "abc" → "abc".
func keyString(key any) string {
	text, _ := textOf(key)
	return text
}

// textOf is a scalar as text, and false for nil and values that are not scalars.
func textOf(value any) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", false
	case string:
		return v, true
	case []byte:
		return string(v), true
	case bool:
		if v {
			return "1", true
		}
		return "0", true
	case int:
		return strconv.Itoa(v), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case int32:
		return strconv.FormatInt(int64(v), 10), true
	case uint64:
		return strconv.FormatUint(v, 10), true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32), true
	case time.Time:
		return v.UTC().Format("2006-01-02 15:04:05"), true
	case fmt.Stringer:
		return v.String(), true
	}
	return fmt.Sprint(value), true
}

// truthy reads a stored flag: true, 1, "1", "true".
func truthy(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case nil:
		return false
	case string:
		return v == "1" || v == "true"
	case []byte:
		return string(v) == "1" || string(v) == "true"
	case float64:
		return v != 0
	}
	text, ok := textOf(value)
	return ok && text != "0" && text != ""
}
