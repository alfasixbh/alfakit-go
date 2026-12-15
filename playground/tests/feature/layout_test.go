package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
)

// TestTheViewPage reads a post's view page: the infolist with the author loaded, Edit as a
// header action, and the edit page linking back to it.
func TestTheViewPage(t *testing.T) {
	client, user := panel(t)
	id, err := db.Table("posts").Where("title", "=", "Post 3").Value[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/posts/%d", id)

	res := client.Get(path).AssertOK().
		AssertProp("page.class", "posts/view").
		AssertProp("page.title", "Post 3").
		AssertProp("page.breadcrumbs", []any{map[string]any{"label": "Posts", "url": "/admin/posts"}, map[string]any{"label": "Post 3"}}).
		AssertProp("page.headerActions.0.name", "edit").
		AssertProp("page.headerActions.0.url", path+"/edit").
		AssertProp("page.content.0.type", "Infolist").
		AssertProp("page.content.0.components.0.type", "Section").
		AssertProp("page.content.0.components.0.icon", "file-text").
		AssertProp("page.content.0.components.0.schema.0.state", "Post 3").
		AssertProp("page.content.0.components.0.schema.1.state", user.Name).
		AssertProp("page.content.0.components.0.schema.2.state", "draft").
		AssertProp("page.content.0.components.0.schema.2.color", "gray").
		AssertProp("page.content.0.components.0.schema.3.type", "IconEntry").
		AssertProp("page.content.0.components.1.collapsible", true)
	if res.Prop[string]("page.token") == "" {
		t.Fatal("no token")
	}

	client.Get(path+"/edit").AssertOK().
		AssertProp("page.headerActions.0.name", "view").
		AssertProp("page.headerActions.0.url", path).
		AssertProp("page.breadcrumbs.1.url", path)

	client.Get("/admin/posts/999").AssertNotFound()
	// Drafts have no infolist, so no view page.
	client.Get(fmt.Sprintf("/admin/drafts/%d", id)).AssertNotFound()
	// The read-only panel shows the page without Edit.
	client.Get("/team" + path[len("/admin"):]).AssertOK().AssertPropMissing("page.headerActions")
}

// TestTheWizardAndTabs creates a draft through the wizard (validating each step on the
// server) and edits it in tabs.
func TestTheWizardAndTabs(t *testing.T) {
	client, _ := panel(t)
	page := client.Get("/admin/drafts/create").AssertOK().
		AssertProp("page.content.0.components.0.type", "Wizard").
		AssertProp("page.content.0.components.0.schema.0.type", "Step").
		AssertProp("page.content.0.components.0.schema.0.key", "wizard-0.step-0").
		AssertProp("page.content.0.components.0.schema.0.icon", "square-pen").
		// HasWizardForm: the page's buttons wait for the last step.
		AssertProp("page.content.0.wizard", true)
	create := page.Prop[string]("page.token")
	json := client.WithHeader("Accept", "application/json")

	json.PostJSON("/admin/_alfakit/schema/validate", map[string]any{"token": create, "state": map[string]any{"title": ""}, "step": "wizard-0.step-0"}).
		AssertUnprocessable().
		AssertJSONPath("errors.title.0", "The title field is required.").
		AssertJSONMissingPath("errors.status")
	json.PostJSON("/admin/_alfakit/schema/validate", map[string]any{"token": create, "state": map[string]any{"title": "Wizard"}, "step": "wizard-0.step-0"}).
		AssertNoContent()
	json.PostJSON("/admin/_alfakit/schema/validate", map[string]any{"token": create, "state": map[string]any{}, "step": "wizard-0.step-9"}).
		AssertNotFound()

	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": create, "action": "create", "data": map[string]any{"title": "Wizard", "status": "draft", "is_featured": false},
	}).AssertFound()
	client.AssertDatabaseHas("posts", db.Values{"title": "Wizard", "status": "draft"})

	id, err := db.Table("posts").Where("title", "=", "Wizard").Value[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	edit := client.Get(fmt.Sprintf("/admin/drafts/%d/edit", id)).AssertOK().
		AssertProp("page.content.0.components.0.type", "Callout").
		AssertProp("page.content.0.components.1.type", "Tabs").
		AssertProp("page.content.0.components.1.schema.1.badge", "2").
		AssertProp("page.content.0.state.title", "Wizard").
		AssertPropMissing("page.content.0.wizard")
	save := edit.Prop[string]("page.token")
	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": save, "action": "save", "data": map[string]any{"title": "Tabbed", "status": "review", "is_featured": true},
	}).AssertFound()
	client.AssertDatabaseHas("posts", db.Values{"title": "Tabbed", "status": "review", "is_featured": true})
}
