package alfakit

import (
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// QueryMap is a query string parsed the way PHP's parse_str() parses it, in the order the
// keys came: `filters[status][value]=draft` nests, `columns[]=a&columns[]=b` appends under
// keys "0", "1", `+` is a space. Values are strings or nested *QueryMap. A table's state
// keeps this order because PHP's selection fingerprint hashes it.
type QueryMap struct {
	keys   []string
	values map[string]any
}

// NewQueryMap returns an empty map.
func NewQueryMap() *QueryMap { return &QueryMap{values: map[string]any{}} }

// ParseQuery parses a raw query string (`?` optional) as PHP's parse_str() does.
func ParseQuery(raw string) *QueryMap {
	root := NewQueryMap()
	for pair := range strings.SplitSeq(strings.TrimPrefix(raw, "?"), "&") {
		if pair == "" {
			continue
		}
		rawKey, rawValue, _ := strings.Cut(pair, "=")
		key := urlDecode(rawKey)
		value := urlDecode(rawValue)
		base, rest := key, ""
		if open := strings.IndexByte(key, '['); open > 0 {
			base, rest = key[:open], key[open:]
		}
		// PHP turns spaces and dots of the base name into underscores.
		base = strings.NewReplacer(" ", "_", ".", "_").Replace(base)
		var path []*string
		for strings.HasPrefix(rest, "[") {
			end := strings.IndexByte(rest, ']')
			if end < 0 {
				break
			}
			segment := rest[1:end]
			if segment == "" {
				path = append(path, nil)
			} else {
				path = append(path, &segment)
			}
			rest = rest[end+1:]
		}
		root.insert(&base, path, value)
	}
	return root
}

func (m *QueryMap) insert(key *string, path []*string, value string) {
	name := m.nextIndex()
	if key != nil {
		name = *key
	}
	if len(path) == 0 {
		m.Set(name, value)
		return
	}
	child, ok := m.values[name].(*QueryMap)
	if !ok {
		child = NewQueryMap()
		m.Set(name, child)
	}
	child.insert(path[0], path[1:], value)
}

func (m *QueryMap) nextIndex() string {
	next := 0
	for _, key := range m.keys {
		if n, err := strconv.Atoi(key); err == nil && n >= next {
			next = n + 1
		}
	}
	return strconv.Itoa(next)
}

// Set adds or replaces a key (a new key goes last).
func (m *QueryMap) Set(key string, value any) {
	if m.values == nil {
		m.values = map[string]any{}
	}
	if _, ok := m.values[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.values[key] = value
}

// Get is a key's value (a string or a *QueryMap).
func (m *QueryMap) Get(key string) (any, bool) {
	if m == nil {
		return nil, false
	}
	value, ok := m.values[key]
	return value, ok
}

// Delete removes a key.
func (m *QueryMap) Delete(key string) {
	if m == nil {
		return
	}
	if _, ok := m.values[key]; !ok {
		return
	}
	delete(m.values, key)
	for i, k := range m.keys {
		if k == key {
			m.keys = append(m.keys[:i], m.keys[i+1:]...)
			break
		}
	}
}

// Keys are the keys in order.
func (m *QueryMap) Keys() []string {
	if m == nil {
		return nil
	}
	return m.keys
}

// Len is how many keys there are.
func (m *QueryMap) Len() int {
	if m == nil {
		return 0
	}
	return len(m.keys)
}

// Clone copies the map (nested maps too).
func (m *QueryMap) Clone() *QueryMap {
	c := NewQueryMap()
	for _, key := range m.Keys() {
		value := m.values[key]
		if nested, ok := value.(*QueryMap); ok {
			value = nested.Clone()
		}
		c.Set(key, value)
	}
	return c
}

// isList reports whether the keys are 0, 1, … in order (a PHP list).
func (m *QueryMap) isList() bool {
	for i, key := range m.Keys() {
		if key != strconv.Itoa(i) {
			return false
		}
	}
	return true
}

// Value is the map as plain Go values, the way PHP's JSON shows a parsed query: keys 0..n
// become a []any, the rest a map[string]any.
func (m *QueryMap) Value() any {
	if m.Len() > 0 && m.isList() {
		items := make([]any, 0, m.Len())
		for _, key := range m.keys {
			items = append(items, plainValue(m.values[key]))
		}
		return items
	}
	out := make(map[string]any, m.Len())
	for _, key := range m.Keys() {
		out[key] = plainValue(m.values[key])
	}
	return out
}

func plainValue(value any) any {
	if nested, ok := value.(*QueryMap); ok {
		return nested.Value()
	}
	return value
}

// MarshalJSON writes the map as PHP's json_encode() would: a list for keys 0..n or no keys.
func (m *QueryMap) MarshalJSON() ([]byte, error) {
	return []byte(phpJSON(m)), nil
}

// urlDecode is PHP's urldecode(): `+` is a space, `%XX` a byte, a stray `%` stays.
func urlDecode(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '+':
			out.WriteByte(' ')
		case c == '%' && i+2 < len(text):
			if b, err := strconv.ParseUint(text[i+1:i+3], 16, 8); err == nil {
				out.WriteByte(byte(b))
				i += 2
			} else {
				out.WriteByte('%')
			}
		default:
			out.WriteByte(c)
		}
	}
	return strings.ToValidUTF8(out.String(), "�")
}

// urlEncode is a query-string component, percent-encoded.
func urlEncode(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' {
			out.WriteByte(c)
		} else {
			fmt.Fprintf(&out, "%%%02X", c)
		}
	}
	return out.String()
}

// listItems are the items of a list-like value: a list, a parsed `key[]=…`, or one scalar.
func listItems(value any) []any {
	switch v := value.(type) {
	case nil:
		return nil
	case []any:
		return v
	case []string:
		items := make([]any, len(v))
		for i, s := range v {
			items[i] = s
		}
		return items
	case *QueryMap:
		items := make([]any, 0, v.Len())
		for _, key := range v.Keys() {
			items = append(items, plainValue(v.values[key]))
		}
		return items
	case map[string]any:
		items := make([]any, 0, len(v))
		for _, value := range v {
			items = append(items, value)
		}
		return items
	}
	return []any{value}
}

// isScalar reports whether a value is a string, number or bool.
func isScalar(value any) bool {
	switch value.(type) {
	case string, bool, int, int64, int32, float64, float32, uint64, json.Number:
		return true
	}
	return false
}

// phpString is a value as PHP's string cast writes it: null and false are "", true is "1".
func phpString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case bool:
		if v {
			return "1"
		}
		return ""
	case float64:
		return phpFloat(v)
	case float32:
		return phpFloat(float64(v))
	}
	text, _ := textOf(value)
	return text
}

func phpFloat(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatFloat(f, 'f', 0, 64)
	}
	return strconv.FormatFloat(f, 'G', 14, 64)
}

// phpTruthy is PHP's truthiness: null, false, 0, "", "0" and empty lists are false.
func phpTruthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != "" && v != "0"
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	case *QueryMap:
		return v.Len() > 0
	}
	if f, ok := toFloat(value); ok {
		return f != 0
	}
	return true
}

// validateBool is filter_var($value, FILTER_VALIDATE_BOOLEAN): 1, true, on, yes.
func validateBool(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "on", "yes":
			return true
		}
		return false
	}
	f, ok := toFloat(value)
	return ok && f == 1
}

// isBlank reports whether a value is null, "" or an empty list.
func isBlank(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case *QueryMap:
		return v.Len() == 0
	}
	return false
}

// toFloat reads a number: Go numbers, and numeric text.
func toFloat(value any) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	case uint64:
		return float64(v), true
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	case []byte:
		f, err := strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
		return f, err == nil
	}
	return 0, false
}

// phpJSON is a value as PHP's json_encode() writes it (`/` escaped, non-ASCII as \uXXXX,
// keys 0..n as lists), for fingerprints that must match the PHP package's. Go maps are
// written with sorted keys; use *QueryMap where order matters.
func phpJSON(value any) string {
	var out strings.Builder
	writePHPJSON(&out, value)
	return out.String()
}

func writePHPJSON(out *strings.Builder, value any) {
	switch v := value.(type) {
	case nil:
		out.WriteString("null")
	case bool:
		if v {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
	case string:
		writePHPString(out, v)
	case *QueryMap:
		if v.Len() == 0 || v.isList() {
			out.WriteByte('[')
			for i, key := range v.Keys() {
				if i > 0 {
					out.WriteByte(',')
				}
				writePHPJSON(out, v.values[key])
			}
			out.WriteByte(']')
			return
		}
		out.WriteByte('{')
		for i, key := range v.Keys() {
			if i > 0 {
				out.WriteByte(',')
			}
			writePHPString(out, key)
			out.WriteByte(':')
			writePHPJSON(out, v.values[key])
		}
		out.WriteByte('}')
	case []any:
		out.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				out.WriteByte(',')
			}
			writePHPJSON(out, item)
		}
		out.WriteByte(']')
	case []string:
		writePHPJSON(out, listItems(v))
	case map[string]any:
		ordered := NewQueryMap()
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			ordered.Set(key, v[key])
		}
		writePHPJSON(out, ordered)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			out.WriteString("null")
			return
		}
		out.Write(raw)
	}
}

func writePHPString(out *strings.Builder, text string) {
	out.WriteByte('"')
	for _, r := range text {
		switch {
		case r == '"':
			out.WriteString(`\"`)
		case r == '\\':
			out.WriteString(`\\`)
		case r == '/':
			out.WriteString(`\/`)
		case r == '\n':
			out.WriteString(`\n`)
		case r == '\r':
			out.WriteString(`\r`)
		case r == '\t':
			out.WriteString(`\t`)
		case r < 0x20 || r > 0x7e:
			for _, unit := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(out, `\u%04x`, unit)
			}
		default:
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
}

func md5Hex(text string) string {
	sum := md5.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}

func sha1Hex(text string) string {
	sum := sha1.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}
