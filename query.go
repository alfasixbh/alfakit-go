package alfakit

// parseQuery reads a query string with PHP's bracket syntax (`records[0]=1&arguments[step]=2`)
// into JSON-like values, the way the renderers' `buildQuery()` writes them: objects whose
// keys are 0, 1, 2… become lists. Values stay text. It is ParseQuery's map as plain values.
func parseQuery(raw string) map[string]any {
	query := ParseQuery(raw)
	out := make(map[string]any, query.Len())
	for _, key := range query.Keys() {
		value, _ := query.Get(key)
		out[key] = plainValue(value)
	}
	return out
}
