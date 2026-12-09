package alfakit

import (
	"context"
	"net/url"
	"testing"
)

// Relation managers against the PHP package's page fixture (testdata/fixtures/pages/
// RelationManager.json). PHP names a manager's component after its class
// (`relationManager:FxPages\CommentsRelationManager`); here it is the relationship
// (`relationManager:comments`), so `key` and `component` are left out of the comparison.
// The fixture's relation group and the tags manager's pivot column (a belongs-to-many over
// SQL) are covered by the playground's feature tests.

func withoutKeys(m map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	for _, k := range keys {
		delete(out, k)
	}
	return out
}

func fixtureCommentsManager() *RelationManager {
	return NewRelationManager("comments").ModelLabels("comment", "comments").RecordTitleAttribute("body").
		Form(func(*Scope) *Form { return NewForm(NewTextarea("body").Required()) }).
		Table(func(*Scope) *Table {
			return NewTable(NewTextColumn("body")).
				HeaderActions(NewCreateAction()).
				RecordActions(NewEditAction(), NewDeleteAction())
		})
}

func TestRelationManagerMatchesPHP(t *testing.T) {
	cases := loadCases(t, "pages/RelationManager.json")
	page := caseOf(t, cases, "relation managers on the edit page (props.page.relationManagers)")
	props := page["response"].(map[string]any)["body"].(map[string]any)["props"].(map[string]any)
	content := props["page"].(map[string]any)["content"].([]any)
	lazy := content[1].(map[string]any)["managers"].([]any)[0].(map[string]any)
	manager := fixtureCommentsManager()
	assertJSON(t, "lazy manager", withoutKeys(manager.LazySchema(), "key", "component"), withoutKeys(lazy, "key", "component"))

	partial := caseOf(t, cases, "relation managers on the edit page (props.page.relationManagers) — partial reload of deferred group 'alfakitLazy'")
	partialProps := partial["response"].(map[string]any)["body"].(map[string]any)["props"].(map[string]any)
	want := partialProps["alfakitLazy"].(map[string]any)[`relationManager:FxPages\CommentsRelationManager`].(map[string]any)

	// Newest first, as the default order lists them (the in-memory source does not sort).
	comments := newFxSource(
		map[string]any{"id": int64(2), "post_id": int64(1), "body": "Thanks", "deleted_at": nil},
		map[string]any{"id": int64(1), "post_id": int64(1), "body": "Nice post", "deleted_at": nil},
	)
	owner := manager.Owner(nil, int64(1), comments, nil)
	got, err := manager.Schema(context.Background(), NewScope("admin", PanelUser{Key: int64(1)}), owner, url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, "comments manager", withoutKeys(got, "key", "component"), withoutKeys(want, "key", "component"))
}

func TestTableWidgetPlaceholderMatchesPHP(t *testing.T) {
	assertJSON(t, "lazy_placeholder", LazyWidgetSchema(NewTableWidget("fx-widgets-latest-orders")),
		widgetJSON(t, "table-widget", "lazy_placeholder"))
}
