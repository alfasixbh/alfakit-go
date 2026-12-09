package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/webtest"
)

// TestFieldActionModalForm checks the modal form of an action on a field (the post title's
// "Suggest" hint action, `field:form::title`): its live fields refresh, its searchable select
// searches, and it runs; an unknown action or field is not found.
func TestFieldActionModalForm(t *testing.T) {
	client, _ := panel(t)
	create := token(t, client, "/admin/posts/create")
	json := jsonClient(client.From("/admin/posts/create"))
	owner := map[string]any{"title": "Draft", "status": "draft"}
	ownerJSON := string(mustJSON(t, owner))

	res := json.PostJSON("/admin/_alfakit/schema/refresh", map[string]any{
		"token": create, "component": "action:field:form::title.suggestTitle", "ownerState": owner,
		"path": "angle", "state": map[string]any{"topic": "go", "angle": "generics", "preview": nil},
	}).AssertOK().JSON[map[string]any]()
	if state := res["state"].(map[string]any); state["preview"] != "Why generics" || state["topic"] != "go" {
		t.Errorf("refreshed state: %v", state)
	}

	options := func(component string, query url.Values) map[string]any {
		query.Set("token", create)
		query.Set("component", component)
		query.Set("ownerState", ownerJSON)
		return json.Get("/admin/_alfakit/schema/options?" + query.Encode()).AssertOK().JSON[map[string]any]()
	}
	found := options("action:field:form::title.suggestTitle", url.Values{"path": {"topic"}, "search": {"lar"}})
	assertJSONEqual(t, "options", found["options"], []any{map[string]any{"value": "laravel", "label": "Laravel"}})
	labels := options("action:field:form::title.suggestTitle", url.Values{"path": {"topic"}, "values[0]": {"rust"}})
	assertJSONEqual(t, "labels", labels["labels"], map[string]any{"rust": "Rust"})

	assertMessage(t, json.Get("/admin/_alfakit/schema/options?"+url.Values{"token": {create}, "component": {"action:field:form::title.nope"}, "path": {"topic"}}.Encode()).
		AssertNotFound(), "Action [nope] not found on the field.")
	json.Get("/admin/_alfakit/schema/options?" + url.Values{"token": {create}, "component": {"action:field:form::body.suggestTitle"}, "path": {"topic"}}.Encode()).AssertNotFound()
	json.Get("/admin/_alfakit/schema/options?" + url.Values{"token": {create}, "component": {"action:field:form::missing.suggestTitle"}, "path": {"topic"}}.Encode()).AssertNotFound()
	json.Get("/admin/_alfakit/schema/options?" + url.Values{"token": {create}, "component": {"action:field:nope::title.suggestTitle"}, "path": {"topic"}}.Encode()).AssertNotFound()

	// Its modal opens from the field.
	json.Get("/admin/_alfakit/actions/modal?"+url.Values{"token": {create}, "component": {"field:form::title"}, "action": {"suggestTitle"}, "state": {ownerJSON}}.Encode()).
		AssertOK().AssertJSONPath("heading", "Suggest a title").AssertJSONPath("form.components.0.statePath", "topic")
	// The action runs from the field, with its form validated.
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "component": "field:form::title", "action": "suggestTitle", "state": owner, "data": map[string]any{}}).
		AssertUnprocessable()
	// It answers with JSON (PHP HandlesFieldActions): the owning form and the notifications.
	ran := json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "component": "field:form::title", "action": "suggestTitle", "state": owner, "data": map[string]any{"topic": "go"}}).
		AssertOK().AssertJSONPath("status", "success").AssertJSONPath("form.state.title", "Draft").JSON[map[string]any]()
	if notes, _ := ran["notifications"].([]any); len(notes) != 1 || notes[0].(map[string]any)["title"] != "Suggested a title about go" {
		t.Errorf("notifications: %v", ran["notifications"])
	}
}

// TestFieldActionRefusals checks the field and action checks of field actions (the showcase's
// slug and publish date): a hidden field is not found; a disabled field, a hidden action and a
// disabled action are refused, on the action, its modal and the schema endpoints alike.
func TestFieldActionRefusals(t *testing.T) {
	client := showcase(t)
	create := token(t, client, "/admin/showcase-items/create")
	json := jsonClient(client.From("/admin/showcase-items/create"))
	run := func(component, action string, owner map[string]any) int {
		return json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "component": component, "action": action, "state": owner, "data": map[string]any{}}).Status
	}
	modal := func(component, action string, owner map[string]any) int {
		return json.Get("/admin/_alfakit/actions/modal?" + url.Values{"token": {create}, "component": {component}, "action": {action}, "state": {string(mustJSON(t, owner))}}.Encode()).Status
	}
	schema := func(component string, owner map[string]any) (int, int) {
		refresh := json.PostJSON("/admin/_alfakit/schema/refresh", map[string]any{"token": create, "component": component, "ownerState": owner, "state": map[string]any{}}).Status
		options := json.Get("/admin/_alfakit/schema/options?" + url.Values{"token": {create}, "component": {component}, "path": {"x"}, "ownerState": {string(mustJSON(t, owner))}}.Encode()).Status
		return refresh, options
	}

	published := map[string]any{"status": "published"}
	if got := run("field:form::published_at", "now", published); got != 200 {
		t.Errorf("visible field: %d", got)
	}
	// The publish date is hidden unless the item is published.
	draft := map[string]any{"status": "draft"}
	if got := run("field:form::published_at", "now", draft); got != 404 {
		t.Errorf("hidden field: %d", got)
	}
	if got := modal("field:form::published_at", "now", draft); got != 404 {
		t.Errorf("hidden field modal: %d", got)
	}

	for name, c := range map[string]struct {
		owner map[string]any
		want  int
	}{
		"enabled":         {map[string]any{"title": "Hello", "slug": "old"}, 200},
		"disabled field":  {map[string]any{"title": "Hello", "slug": "old", "status": "review"}, 403},
		"hidden action":   {map[string]any{"title": "", "slug": "old"}, 403},
		"disabled action": {map[string]any{"title": "Hello", "slug": "hello"}, 403},
	} {
		if got := run("field:form::slug", "regenerate", c.owner); got != c.want {
			t.Errorf("%s: run %d, want %d", name, got, c.want)
		}
		if c.want == 200 {
			continue
		}
		// As in PHP, a disabled action's modal still opens (its submit is refused).
		if got := modal("field:form::slug", "regenerate", c.owner); got != c.want && name != "disabled action" {
			t.Errorf("%s: modal %d, want %d", name, got, c.want)
		}
		if refresh, options := schema("action:field:form::slug.regenerate", c.owner); refresh != c.want || options != c.want {
			t.Errorf("%s: refresh %d, options %d, want %d", name, refresh, options, c.want)
		}
	}
}

// TestActionModalFormRefresh checks a refresh of a page action's modal form (the posts list's
// "notify"): it answers the action's form for the sent state; an unknown action is not found.
func TestActionModalFormRefresh(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")
	json := jsonClient(client.From("/admin/posts"))
	res := json.PostJSON("/admin/_alfakit/schema/refresh", map[string]any{
		"token": list, "component": "action:notify", "path": "title", "state": map[string]any{"title": "Hi", "message": "There"},
	}).AssertOK().JSON[map[string]any]()
	assertJSONEqual(t, "state", res["state"], map[string]any{"title": "Hi", "message": "There"})
	if components := res["components"].([]any); len(components) != 2 || components[0].(map[string]any)["statePath"] != "title" {
		t.Errorf("components: %v", components)
	}
	json.PostJSON("/admin/_alfakit/schema/refresh", map[string]any{"token": list, "component": "action:page.nope", "state": map[string]any{}}).AssertNotFound()
	// The export action has no form.
	json.PostJSON("/admin/_alfakit/schema/refresh", map[string]any{"token": list, "component": "action:export", "state": map[string]any{}}).AssertNotFound()
}

// TestFilterFormOptions checks the options of a searchable select filter (the articles'
// author filter, `table.filters`): a search, the labels of chosen values, an unknown filter.
func TestFilterFormOptions(t *testing.T) {
	client := articles(t)
	list := token(t, client, "/admin/articles")
	json := jsonClient(client.From("/admin/articles"))
	options := func(query url.Values) *webtest.Response {
		query.Set("token", list)
		if !query.Has("component") {
			query.Set("component", "table.filters")
		}
		return json.Get("/admin/_alfakit/schema/options?" + query.Encode())
	}
	found := options(url.Values{"path": {"author.value"}, "search": {"bob"}}).AssertOK().JSON[map[string]any]()
	if got := found["options"].([]any); len(got) != 1 || got[0].(map[string]any)["label"] != "Bob Writer" {
		t.Errorf("options: %v", got)
	}
	labels := options(url.Values{"path": {"author.value"}, "values[0]": {"__empty"}}).AssertOK().JSON[map[string]any]()
	assertJSONEqual(t, "labels", labels["labels"], map[string]any{"__empty": "No author"})
	options(url.Values{"path": {"nope.value"}, "search": {"a"}}).AssertNotFound()
	options(url.Values{"path": {"is_featured.value"}, "search": {"a"}}).AssertNotFound()
	options(url.Values{"path": {"author.value"}, "component": {"widget:stats.filters"}}).AssertNotFound()
}

func assertJSONEqual(t *testing.T, name string, got, want any) {
	t.Helper()
	if g, w := string(mustJSON(t, got)), string(mustJSON(t, want)); g != w {
		t.Errorf("%s: got %s, want %s", name, g, w)
	}
}

// TestDashboardFiltersForm checks the dashboard's filters form on the schema endpoints: its
// status select's options and a refresh; another component is not found.
func TestDashboardFiltersForm(t *testing.T) {
	client, _ := panel(t)
	dashboard := token(t, client, "/admin")
	json := jsonClient(client.From("/admin"))
	json.Get("/admin/_alfakit/schema/options?"+url.Values{"token": {dashboard}, "component": {"form"}, "path": {"status"}, "values[0]": {"draft"}}.Encode()).
		AssertOK().AssertJSONPath("labels.draft", "Draft")
	json.PostJSON("/admin/_alfakit/schema/refresh", map[string]any{"token": dashboard, "component": "form", "path": "status", "state": map[string]any{"status": "draft"}}).
		AssertOK().AssertJSONPath("state.status", "draft")
	json.PostJSON("/admin/_alfakit/schema/refresh", map[string]any{"token": dashboard, "component": "action:filter", "state": map[string]any{}}).AssertNotFound()
}
