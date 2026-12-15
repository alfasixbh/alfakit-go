package alfakit

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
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

// TestSelectListsEverythingWithoutCodes: Currencies(), Languages() and Timezones() without
// codes offer the full lists, as PHP's currencies(), languages() and timezones() do; with
// codes they keep the codes' order.
func TestSelectListsEverythingWithoutCodes(t *testing.T) {
	scope := NewScope("admin", PanelUser{}).WithOperation(OperationCreate)
	optionsOf := func(f *Select) []map[string]any {
		options, _ := f.ToSchema(&SchemaContext{Scope: scope})["options"].([]map[string]any)
		return options
	}
	labelOf := func(options []map[string]any, value string) string {
		for _, m := range options {
			if m["value"] == value {
				label, _ := m["label"].(string)
				return label
			}
		}
		return ""
	}

	currencies := optionsOf(NewSelect("currency").Currencies())
	if len(currencies) < 150 {
		t.Fatalf("Currencies(): %d options", len(currencies))
	}
	if got := labelOf(currencies, "BHD"); got != "Bahraini Dinar (BHD)" {
		t.Errorf("BHD: %q", got)
	}
	if first := currencies[0]["label"]; first != "Afghan Afghani (AFN)" {
		t.Errorf("first currency by name: %v", first)
	}
	languages := optionsOf(NewSelect("language").Languages())
	if len(languages) < 150 {
		t.Fatalf("Languages(): %d options", len(languages))
	}
	if got := labelOf(languages, "ar"); got != "Arabic · العربية" {
		t.Errorf("ar: %q", got)
	}
	if got := labelOf(languages, "en"); got != "English" {
		t.Errorf("en: %q", got)
	}
	zones := optionsOf(NewSelect("timezone").Timezones())
	if len(zones) < 300 {
		t.Fatalf("Timezones(): %d options", len(zones))
	}
	if got := labelOf(zones, "UTC"); got != "UTC (UTC+00:00)" {
		t.Errorf("UTC: %q", got)
	}
	if first := zones[0]["value"]; first != "Pacific/Midway" && first != "Pacific/Niue" && first != "Pacific/Pago_Pago" {
		t.Errorf("zones by offset: first %v", first)
	}

	// With codes: those only, in the given order.
	assertJSON(t, "chosen currencies", optionsOf(NewSelect("currency").Currencies("USD", "BHD")),
		[]any{map[string]any{"value": "USD", "label": "US Dollar (USD)"}, map[string]any{"value": "BHD", "label": "Bahraini Dinar (BHD)"}})
	if got := len(optionsOf(NewSelect("timezone").Timezones("Asia/Bahrain", "Europe/Berlin"))); got != 2 {
		t.Errorf("chosen zones: %d", got)
	}
}

// reorderResource is a reorderable posts list whose Can allows update or not.
type reorderResource struct{ update bool }

func (reorderResource) Slug() string       { return "posts" }
func (reorderResource) ModelLabel() string { return "post" }
func (reorderResource) Source() DataSource { return fixturePostsSource() }
func (reorderResource) Form(*Scope) *Form  { return NewForm() }
func (reorderResource) Table(*Scope) *Table {
	return posts().Columns(titleColumn()).Reorderable("rating", "asc")
}
func (r reorderResource) Can(a Ability, _ *Scope) bool { return a != AbilityUpdate || r.update }

// TestReorderNeedsUpdate: the table is sent as reorderable only to a user the resource lets
// update (the reorder endpoint answers the others 403); the order stays the reorder column's.
func TestReorderNeedsUpdate(t *testing.T) {
	ctx := fixtureDB(t)
	p := fxPanel()
	for _, update := range []bool{true, false} {
		resource := reorderResource{update: update}
		s := NewScope("admin", ada()).WithContext(ctx)
		table := p.tableFor(resource, s)
		state := ParseTableState("reordering=1", table.Identifier())
		schema, err := table.Load(ctx, resource.Source(), state, s)
		if err != nil {
			t.Fatal(err)
		}
		if got := schema["reorderable"] == true; got != update {
			t.Errorf("update %v: reorderable %v", update, got)
		}
		if got := schema["reordering"] == true; got != update {
			t.Errorf("update %v: reordering %v", update, got)
		}
	}
}

// TestEmptyKeyValueIsStoredAsAnObject: an empty KeyValue saves `{}` into its JSON column
// (with or without CastJSON) and reads back empty; its state stays PHP's `[]`.
func TestEmptyKeyValueIsStoredAsAnObject(t *testing.T) {
	ctx := fixtureDB(t)
	form := NewForm(NewKeyValue("meta"))
	scope := NewScope("admin", PanelUser{}).WithContext(ctx).WithOperation(OperationEdit)
	values, errs, err := form.Validate(ctx, map[string]any{"meta": map[string]any{}}, scope)
	if err != nil || len(errs) > 0 {
		t.Fatal(errs, err)
	}
	assertJSON(t, "dehydrated", values, map[string]any{"meta": []any{}})
	for _, source := range []*TableSource{fixturePostsSource(), fixturePostsSource().Cast("meta", CastJSON)} {
		if err := source.Update(ctx, int64(1), values); err != nil {
			t.Fatal(err)
		}
		stored, err := db.Table("posts").WhereEq("id", 1).Value[string](ctx, "meta")
		if err != nil || stored != "{}" {
			t.Errorf("stored %q, %v", stored, err)
		}
		record, err := source.Find(ctx, int64(1), nil)
		if err != nil {
			t.Fatal(err)
		}
		assertJSON(t, "read back", form.StateOf(record, scope)["meta"], []any{})
	}
}

// TestReplicateWithoutANotNullColumnIsAToast: NewReplicateAction("title") on a table whose
// title is NOT NULL is refused by the database; the user gets a danger toast and the action
// stops (its confirmation closes) instead of a 500, and nothing is written.
func TestReplicateWithoutANotNullColumnIsAToast(t *testing.T) {
	ctx := fixtureDB(t)
	source := fixturePostsSource()
	record, err := source.Find(ctx, int64(1), nil)
	if err != nil || record == nil {
		t.Fatal(record, err)
	}
	before, _ := db.Table("posts").Count(ctx)
	owner := &ActionOwner{ModelLabel: "post", Source: source}
	c := NewActionContext(NewScope("admin", ada()).WithContext(ctx)).WithOwner(owner).WithRecord(record)
	notifications := &Notifications{}
	outcome, err := ExecuteAction([]*Action{NewReplicateAction("title")}, c, RunRequest{}, RunEnv{Notifications: notifications})
	if err != nil {
		t.Fatalf("a 500: %v", err)
	}
	if outcome.Status != RunCancelled {
		t.Errorf("status %v, want cancelled (a confirmation closes)", outcome.Status)
	}
	sent := notifications.Take()
	if encoded, _ := json.Marshal(sent); len(sent) != 1 || !strings.Contains(string(encoded), "The record could not be processed.") || !strings.Contains(string(encoded), "danger") {
		t.Errorf("notifications: %s", encoded)
	}
	if after, _ := db.Table("posts").Count(ctx); after != before {
		t.Errorf("posts %d → %d", before, after)
	}
}

type wizardResource struct{ reorderResource }

func (wizardResource) HasWizardForm(s *Scope) bool { return s.Operation == OperationCreate }

// TestWizardForm: a WizardFormed resource's form block carries `wizard: true` for the
// operations it names (PHP's HasWizard create page); others carry no key.
func TestWizardForm(t *testing.T) {
	create := NewScope("admin", ada()).WithOperation(OperationCreate)
	if block := wizardForm(wizardResource{}, Map{}, create); block["wizard"] != true {
		t.Errorf("create: %v", block)
	}
	if block := wizardForm(wizardResource{}, Map{}, create.WithOperation(OperationEdit)); block["wizard"] != nil {
		t.Errorf("edit: %v", block)
	}
	if block := wizardForm(reorderResource{}, Map{}, create); block["wizard"] != nil {
		t.Errorf("no WizardFormed: %v", block)
	}
}

// deleteResource is a posts resource whose Can allows delete or not.
type deleteResource struct {
	reorderResource
	delete bool
}

func (r deleteResource) Can(a Ability, _ *Scope) bool { return a != AbilityDelete || r.delete }

// TestEditPageDeleteFollowsCan: the default edit page's Delete is sent only to users who may
// delete, and not for a record in the trash.
func TestEditPageDeleteFollowsCan(t *testing.T) {
	ctx := fixtureDB(t)
	p := fxPanel()
	names := func(resource Resource, record *Record) []string {
		s := NewScope("admin", ada()).WithContext(ctx).WithOperation(OperationEdit).WithRecord(record)
		c := NewActionContext(s).WithOwner(p.resourceOwner(resource, record.Key)).WithRecord(record)
		var got []string
		for _, schema := range ActionSchemas(p.headerActionsFor(resource, "edit", s), c) {
			got = append(got, fmt.Sprint(schema["name"]))
		}
		return got
	}
	live := NewRecord(int64(1), map[string]any{"id": int64(1), "title": "One"})
	if got := names(deleteResource{delete: true}, live); !slices.Equal(got, []string{"delete"}) {
		t.Errorf("allowed: %v", got)
	}
	if got := names(deleteResource{delete: false}, live); len(got) != 0 {
		t.Errorf("denied: %v", got)
	}
	trashed := NewRecord(int64(1), map[string]any{"id": int64(1), "title": "One", "deleted_at": "2026-12-01 00:00:00"})
	if got := names(deleteResource{delete: true}, trashed); len(got) != 0 {
		t.Errorf("trashed: %v", got)
	}
}
