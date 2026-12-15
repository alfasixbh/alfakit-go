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

// TestUniqueIgnoresTheRecordOnEdit: Unique(table, column) refuses a value the column holds
// already, except the form's own record's (by the source's key) on edit; a create form, a
// relation manager's create (no record) and a source on another table ignore nothing.
func TestUniqueIgnoresTheRecordOnEdit(t *testing.T) {
	ctx := fixtureDB(t)
	users := NewTableSource("users")
	form := NewForm(NewTextInput("email").Email().Required().Unique("users"))
	ada := NewRecord(int64(1), map[string]any{"id": int64(1), "email": "ada@example.com"})
	base := NewScope("admin", PanelUser{}).WithContext(ctx)

	for name, c := range map[string]struct {
		scope *Scope
		email string
		taken bool
	}{
		"create, taken":                 {base.WithSource(users).WithOperation(OperationCreate), "ada@example.com", true},
		"create, free":                  {base.WithSource(users).WithOperation(OperationCreate), "new@example.com", false},
		"edit, own value":               {base.WithSource(users).WithOperation(OperationEdit).WithRecord(ada), "ada@example.com", false},
		"edit, another's value":         {base.WithSource(users).WithOperation(OperationEdit).WithRecord(ada), "bob@example.com", true},
		"edit without a known source":   {base.WithOperation(OperationEdit).WithRecord(ada), "ada@example.com", false},
		"edit, source on another table": {base.WithSource(NewTableSource("posts")).WithRecord(ada), "ada@example.com", true},
		"relation manager create":       {base.WithSource(&RelatedSource{relation: Relation{Related: users}}), "ada@example.com", true},
		"relation manager edit":         {base.WithSource(&RelatedSource{relation: Relation{Related: users}}).WithRecord(ada), "ada@example.com", false},
	} {
		_, errs, err := form.Validate(ctx, map[string]any{"email": c.email}, c.scope)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		messages := errs.Messages("email")
		got := len(messages) > 0
		if got != c.taken {
			t.Errorf("%s: taken = %v, want %v (%v)", name, got, c.taken, errs)
		}
		if got && messages[0] != "The email has already been taken." {
			t.Errorf("%s: message %q", name, messages[0])
		}
	}

	// Another key column: the record is ignored by it.
	keyed := NewForm(NewTextInput("email").Unique("users", "email"))
	byEmail := NewRecord("ada@example.com", map[string]any{"email": "ada@example.com"})
	_, errs, err := keyed.Validate(ctx, map[string]any{"email": "ada@example.com"}, base.WithSource(NewTableSource("users").Key("email")).WithRecord(byEmail))
	if err != nil || len(errs) > 0 {
		t.Errorf("record keyed by email: %v %v", errs, err)
	}
	names := []string{}
	for _, r := range keyed.Rules(base)["email"].Rules {
		names = append(names, r.Name)
	}
	assertJSON(t, "rule names", names, []string{"string", "unique:users,email"})
}

// TestNavigationIconsResolveHeroicons: a Heroicon name from NavigationIcon() (resources and
// pages), a navigation group, a menu item or a panel item reaches the sidebar as its Lucide
// name, as PHP's Icons::resolve() does for navigation.
func TestNavigationIconsResolveHeroicons(t *testing.T) {
	posts := fxPosts(1)
	posts.icon = "heroicon-o-document-text"
	p := fxPanel().Resource(posts).Page(fxPage{slug: "reports", title: "Reports", icon: "heroicon-o-sparkles"}).
		NavigationGroups(NewNavigationGroup("Content").Icon("heroicon-o-user-group")).
		NavigationItems(NewNavigationItem("Docs").URL("https://example.com").Icon("heroicon-o-book-open").ActiveIcon("heroicon-s-book-open")).
		UserMenuItems(NewMenuItem("Billing").URL("/billing").Icon("heroicon-o-credit-card"))
	user := ada()
	shared := p.Shared(Visit{User: &user, Path: "/admin"})
	encoded, _ := json.Marshal(shared)
	for _, want := range []string{`"icon":"file-text"`, `"icon":"sparkles"`, `"icon":"users"`, `"icon":"book-open"`, `"icon":"credit-card"`} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("want %s in the navigation", want)
		}
	}
	if strings.Contains(string(encoded), "heroicon-") {
		t.Errorf("unresolved Heroicon names in %s", encoded)
	}
}
