package alfakit

import (
	"context"
	"testing"
)

// TestRepeaterValidation checks that item fields are validated under their item path and
// saved through their own dehydration.
func TestRepeaterValidation(t *testing.T) {
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationCreate)
	form := NewForm(NewRepeater("items").Schema(NewTextInput("name").Required(), NewTextInput("qty").Integer().MaxValue(10)))

	_, invalid, err := form.Validate(context.Background(), map[string]any{
		"items": []any{map[string]any{"name": "Pen", "qty": "2"}, map[string]any{"name": "", "qty": "20"}},
	}, scope)
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "errors", FirstMessages(invalid), map[string]string{
		"items.1.name": "The name field is required.",
		"items.1.qty":  "The qty field must not be greater than 10.",
	})

	data := map[string]any{"items": []any{map[string]any{"name": "Pen", "qty": "2"}}}
	values, invalid, err := form.Validate(context.Background(), data, scope)
	if err != nil || len(invalid) > 0 {
		t.Fatal(invalid, err)
	}
	assertJSON(t, "saved", values, map[string]any{"items": []any{map[string]any{"name": "Pen", "qty": 2}}})
}

// TestAfterStateUpdated checks $get/$set in an afterStateUpdated callback, also inside a
// repeater item.
func TestAfterStateUpdated(t *testing.T) {
	slugify := func(u *StateUpdate) { u.Set("slug", Slug(u.Text())) }
	form := NewForm(
		NewTextInput("title").AfterStateUpdated(slugify), NewTextInput("slug"),
		NewRepeater("items").Schema(NewTextInput("title").AfterStateUpdated(slugify), NewTextInput("slug")),
	)
	state := map[string]any{"title": "Hello World", "slug": nil, "items": []any{map[string]any{"title": "Item One", "slug": nil}}}
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationCreate).WithState(state)
	for _, path := range []string{"title", "items.0.title"} {
		field := form.FieldAt(path, scope)
		field.(fieldState).afterStateUpdated(newStateUpdate(state, scope, path, nil))
	}
	assertJSON(t, "state", state, map[string]any{"title": "Hello World", "slug": "hello-world",
		"items": []any{map[string]any{"title": "Item One", "slug": "item-one"}}})
}
