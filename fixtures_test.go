package alfakit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fixtureCase is one case of a golden fixture generated from the PHP package
// (testdata/fixtures/<area>/<Class>.json; see testdata/README.md).
type fixtureCase map[string]any

// loadCases reads a fixture's cases by name.
func loadCases(t *testing.T, path string) map[string]fixtureCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "fixtures", path))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []fixtureCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	cases := map[string]fixtureCase{}
	for _, c := range fixture.Cases {
		name, _ := c["name"].(string)
		cases[name] = c
	}
	return cases
}

// caseOf is a named case, failing the test when the fixture no longer has it.
func caseOf(t *testing.T, cases map[string]fixtureCase, name string) fixtureCase {
	t.Helper()
	c, ok := cases[name]
	if !ok {
		t.Fatalf("the fixture has no case %q", name)
	}
	return c
}

// normal is a value as JSON decodes it (maps, lists, float64), so Go values and fixtures
// compare as parsed JSON: key order and number types do not matter.
func normal(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// assertJSON compares a Go value with a fixture's JSON.
func assertJSON(t *testing.T, what string, got, want any) {
	t.Helper()
	g, w := normal(t, got), normal(t, want)
	if !reflect.DeepEqual(g, w) {
		gotJSON, _ := json.MarshalIndent(g, "", "  ")
		wantJSON, _ := json.MarshalIndent(w, "", "  ")
		t.Errorf("%s differs from the PHP fixture\n got: %s\nwant: %s", what, gotJSON, wantJSON)
	}
}

// pick keeps some keys of a map.
func pick(m map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, key := range keys {
		if value, ok := m[key]; ok {
			out[key] = value
		}
	}
	return out
}

// without drops keys of a map.
func without(m map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for key, value := range m {
		out[key] = value
	}
	for _, key := range keys {
		delete(out, key)
	}
	return out
}
