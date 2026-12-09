package alfakit

import (
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// parseQuery reads a query string with PHP's bracket syntax (`records[0]=1&arguments[step]=2`)
// into JSON-like values, the way the renderers' `buildQuery()` writes them: objects whose
// keys are 0, 1, 2… become lists. Values stay text.
func parseQuery(raw string) map[string]any {
	root := map[string]any{}
	for pair := range strings.SplitSeq(strings.TrimPrefix(raw, "?"), "&") {
		if pair == "" {
			continue
		}
		rawKey, rawValue, _ := strings.Cut(pair, "=")
		key, err := url.QueryUnescape(rawKey)
		if err != nil {
			continue
		}
		value, err := url.QueryUnescape(rawValue)
		if err != nil {
			continue
		}
		insertPath(root, keyPath(key), value)
	}
	if object, ok := listify(root).(map[string]any); ok {
		return object
	}
	return root
}

// keyPath splits `records[0]` into ["records", "0"].
func keyPath(key string) []string {
	open := strings.IndexByte(key, '[')
	if open <= 0 {
		return []string{key}
	}
	path := []string{key[:open]}
	rest := key[open:]
	for strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			break
		}
		path = append(path, rest[1:end])
		rest = rest[end+1:]
	}
	return path
}

func insertPath(target map[string]any, path []string, value string) {
	key := path[0]
	if key == "" {
		key = strconv.Itoa(len(target))
	}
	if len(path) == 1 {
		target[key] = value
		return
	}
	next, ok := target[key].(map[string]any)
	if !ok {
		next = map[string]any{}
		target[key] = next
	}
	insertPath(next, path[1:], value)
}

// listify turns objects keyed 0, 1, 2… into lists, recursively.
func listify(value any) any {
	object, ok := value.(map[string]any)
	if !ok {
		return value
	}
	keys := make([]string, 0, len(object))
	for key, item := range object {
		object[key] = listify(item)
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return object
	}
	sort.Slice(keys, func(i, j int) bool {
		a, _ := strconv.Atoi(keys[i])
		b, _ := strconv.Atoi(keys[j])
		return a < b
	})
	for i, key := range keys {
		if key != strconv.Itoa(i) {
			return object
		}
	}
	list := make([]any, len(keys))
	for i, key := range keys {
		list[i] = object[key]
	}
	return list
}
