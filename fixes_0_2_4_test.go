package alfakit

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestEntriesDecodeJSONText: a KeyValue or Repeater field saves JSON text, which a source
// without `Cast(…, CastJSON)` hands back as a string. The entries read it as the fields do,
// instead of showing "—".
func TestEntriesDecodeJSONText(t *testing.T) {
	record := NewRecord(int64(1), map[string]any{
		"id":    int64(1),
		"meta":  `{"color":"red","size":"L"}`,
		"items": []byte(`[{"name":"Pen","qty":2},{"name":"Ink","qty":1}]`),
		"note":  "plain text",
	})
	scope := viewScope(record, "en")
	schemas := Schemas([]Component{
		NewKeyValueEntry("meta"),
		NewRepeatableEntry("items", NewTextEntry("name")),
		NewKeyValueEntry("note"),
	}, scope, "")

	encoded, _ := json.Marshal(schemas[0])
	if !strings.Contains(string(encoded), `"state":{"color":"red","size":"L"}`) {
		t.Errorf("key-value entry of JSON text: %s", encoded)
	}
	items, _ := schemas[1]["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("repeatable entry of JSON text: want 2 items, got %#v", schemas[1]["items"])
	}
	for i, want := range []string{"Pen", "Ink"} {
		if encoded, _ := json.Marshal(items[i]); !strings.Contains(string(encoded), want) {
			t.Errorf("item %d: want %s in %s", i, want, encoded)
		}
	}
	// Text that is not JSON stays what it was: an empty key-value list.
	assertJSON(t, "plain text", schemas[2]["state"], []any{})
}

// TestRowActionFormDefaults: a row action's modal fields that the record does not have start
// at their Default, as PHP's Schema::fill() hydrates them; the record's own attributes
// (even null ones) are kept.
func TestRowActionFormDefaults(t *testing.T) {
	product := NewRecord(int64(1), map[string]any{"id": int64(1), "name": "Pen", "stock": int64(0), "note": nil})
	restock := NewAction("restock").Form(
		NewTextInput("quantity").Integer().Default(10),
		NewTextInput("stock").Integer().Default(99),
		NewTextInput("note").Default("none"),
		NewTextInput("reason"),
	)
	c := NewActionContext(NewScope("admin", PanelUser{})).WithRecord(product)
	modal, err := ActionModal([]*Action{restock}, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	form, _ := modal["form"].(Map)
	if form == nil {
		t.Fatalf("no form in the modal: %v", modal)
	}
	assertJSON(t, "modal state", form["state"], map[string]any{"quantity": 10, "stock": 0, "note": nil, "reason": nil})
}
