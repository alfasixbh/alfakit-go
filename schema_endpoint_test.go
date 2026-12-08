package alfakit

import (
	"context"
	"testing"

	"go.laravel.com/validation/rule"
)

// TestWizardStepValidation checks that a step validates only its own fields (PHP:
// internal.schema.validate fixtures: valid 204, invalid 422 with that step's errors only,
// unknown step 404).
func TestWizardStepValidation(t *testing.T) {
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationCreate)
	form := NewForm(NewWizard(
		NewStep("Account", NewTextInput("email").Email().Required()).Key("account"),
		NewStep("Profile", NewTextInput("name").Required()).Key("profile"),
	))
	schemas := Schemas(form.Components, scope, "")

	paths, ok := stepStatePaths(schemas, "account")
	if !ok {
		t.Fatal("the account step was not found")
	}
	assertJSON(t, "paths", paths, []string{"email"})
	if _, ok := stepStatePaths(schemas, "nope"); ok {
		t.Error("an unknown step was found")
	}

	invalid, err := form.ValidateOnly(context.Background(), map[string]any{"email": "a@example.com"}, scope, paths)
	if err != nil || len(invalid) > 0 {
		t.Fatalf("valid step refused: %v %v", invalid, err)
	}
	invalid, err = form.ValidateOnly(context.Background(), map[string]any{"email": "not-an-email", "name": ""}, scope, paths)
	if err != nil {
		t.Fatal(err)
	}
	if len(invalid) != 1 || invalid[0].Field != "email" || invalid[0].Messages[0] != "The email field must be a valid email address." {
		t.Errorf("want only the email error, got %v", invalid)
	}
}

// TestNestedFieldsState checks that fields under a state path or relationship validate,
// hydrate and save at their absolute path, and that relationship fields are not saved.
func TestNestedFieldsState(t *testing.T) {
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationEdit).WithRecord(layoutPost())
	form := NewForm(
		NewGroup(NewTextInput("seo").Rule(NewRule("max:3", rule.Max(3)))).StatePath("meta"),
		NewSection("Author", NewTextInput("name")).Relationship("author"),
	)
	state := form.StateOf(scope.Record, scope)
	assertJSON(t, "state", state, map[string]any{"meta": map[string]any{"seo": "yes", "lang": "en"}, "author": map[string]any{"name": "Ada Lovelace"}})

	values, invalid, err := form.Validate(context.Background(), map[string]any{"meta": map[string]any{"seo": "ok"}, "author": map[string]any{"name": "Ada"}}, scope)
	if err != nil || len(invalid) > 0 {
		t.Fatal(invalid, err)
	}
	assertJSON(t, "saved", values, map[string]any{"meta": map[string]any{"seo": "ok"}})

	_, invalid, _ = form.Validate(context.Background(), map[string]any{"meta": map[string]any{"seo": "toolong"}}, scope)
	if len(invalid) != 1 || invalid[0].Field != "meta.seo" {
		t.Errorf("want a meta.seo error, got %v", invalid)
	}
}
