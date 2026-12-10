package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

// withCommentsAndTags adds the seeder's comments (1 and 2 on post 1, 3 on post 2) and tags
// (php, go, laravel; go linked to post 1 with the note "main").
func withCommentsAndTags(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	ctx := client.Context()
	now := time.Now().UTC()
	for _, c := range []struct {
		post int
		body string
	}{{1, "First!"}, {1, "Thanks for writing this."}, {2, "Looking forward to the review."}} {
		if err := db.Table("comments").Insert(ctx, db.Values{"post_id": c.post, "body": c.body, "created_at": now, "updated_at": now}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"php", "go", "laravel"} {
		if err := db.Table("tags").Insert(ctx, db.Values{"name": name, "created_at": now, "updated_at": now}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Table("post_tag").Insert(ctx, db.Values{"post_id": 1, "tag_id": 2, "note": "main"}); err != nil {
		t.Fatal(err)
	}
}

func cellTexts(rows []map[string]any, column string) []string {
	var texts []string
	for _, row := range rows {
		cell, _ := row["cells"].(map[string]any)[column].(map[string]any)
		texts = append(texts, fmt.Sprint(cell["state"]))
	}
	return texts
}

// statValue is a stat card's value by label in a stats widget schema.
func statValue(widget map[string]any, label string) any {
	for _, stat := range widget["stats"].([]any) {
		if stat := stat.(map[string]any); stat["label"] == label {
			return stat["value"]
		}
	}
	return nil
}

func TestTheDashboard(t *testing.T) {
	client, _ := panel(t)

	res := client.Get("/admin").AssertOK().
		AssertProp("page.title", "Dashboard").
		AssertProp("page.class", `AlfaSix\Alfakit\Pages\Dashboard`).
		AssertProp("alfakit.navigation.0.items.0.label", "Dashboard").
		AssertProp("alfakit.navigation.0.items.0.url", "/admin").
		AssertProp("alfakit.navigationState.active", []any{"0.0"}).
		// The filters form, then the widgets: lazy placeholders until the deferred load.
		AssertProp("page.content.0.type", "Form").
		AssertProp("page.content.0.actions.0.name", "applyFilters").
		AssertPropMissing("page.content.0.actions.1").
		AssertProp("page.content.1.type", "Widgets").
		AssertProp("page.content.1.widgets.0.lazy", true).
		AssertProp("page.content.1.widgets.2.type", "TableWidget").
		AssertDeferredIn("alfakitLazy", "alfakitLazy").
		AssertPropMissing("alfakitLazy")

	lazy := res.LoadDeferredGroups("alfakitLazy").AssertOK().AssertPropMissing("page")
	stats := lazy.Prop[map[string]any]("alfakitLazy.widget:post-stats")
	if statValue(stats, "Posts") != float64(12) {
		t.Errorf("posts stat: %v", stats)
	}
	lazy.AssertProp("alfakitLazy.widget:posts-by-status.chartType", "bar").
		AssertProp("alfakitLazy.widget:posts-by-status.filter", "all").
		AssertProp("alfakitLazy.widget:latest-posts.component", "widget:latest-posts").
		AssertProp("alfakitLazy.widget:latest-posts.table.identifier", "latest-posts").
		AssertProp("alfakitLazy.widget:latest-posts.table.pagination.perPage", 5)

	// Nested resources have no navigation item.
	for _, group := range res.Prop[[]map[string]any]("alfakit.navigation") {
		for _, item := range group["items"].([]any) {
			if item.(map[string]any)["url"] == "/admin/comments" {
				t.Error("comments in the navigation")
			}
		}
	}
}

func TestChartFiltersAndTableWidgetsReloadInPlace(t *testing.T) {
	client, _ := panel(t)

	// A partial reload of the page (the chart's filter, the table widget's paging) renders
	// lazy widgets in place.
	res := client.Get("/admin?widgetFilters[posts-by-status]=featured&latest-posts_page=2&latest-posts_search=Post").
		ReloadOnly("page").AssertOK()
	grid := res.Prop[map[string]any]("page.content.1")
	for _, widget := range grid["widgets"].([]any) {
		widget := widget.(map[string]any)
		if widget["lazy"] != nil {
			t.Errorf("%v is a placeholder", widget["id"])
		}
		switch widget["id"] {
		case "posts-by-status":
			if widget["filter"] != "featured" {
				t.Errorf("chart filter: %v", widget["filter"])
			}
			// Posts 4, 8 and 12 are featured: statuses review, published, draft.
			if fmt.Sprint(widget["data"].(map[string]any)["datasets"].([]any)[0].(map[string]any)["data"]) != "[1 1 1]" {
				t.Errorf("chart data: %v", widget["data"])
			}
		case "latest-posts":
			table := widget["table"].(map[string]any)
			if page := table["pagination"].(map[string]any)["currentPage"]; page != float64(2) {
				t.Errorf("table widget page: %v", page)
			}
			if table["search"] != "Post" {
				t.Errorf("table widget search: %v", table["search"])
			}
		}
	}
	// The page's own query keys are not the table widget's.
	client.Get("/admin?page=2").ReloadOnly("page").AssertProp("page.content.1.widgets.2.table.pagination.currentPage", 1)
}

func TestPollsRenderOnlyTheNamedWidgets(t *testing.T) {
	client, _ := panel(t)

	res := client.WithHeader("X-Alfakit-Poll", "widget:post-stats, widget:unknown").Get("/admin").
		AssertPropMissing("alfakitPoll").
		ReloadOnly("alfakitPoll").AssertOK().AssertPropMissing("page")
	polled := res.Prop[map[string]any]("alfakitPoll")
	if len(polled) != 1 || polled["widget:post-stats"] == nil {
		t.Errorf("poll: %v", polled)
	}
}

func TestDashboardFiltersInTheSession(t *testing.T) {
	client, _ := panel(t)
	board := token(t, client, "/admin")
	json := jsonClient(client)

	// Invalid filters: 422 with the field's error.
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": board, "action": "applyFilters", "data": map[string]any{"status": "deleted"}}).
		AssertUnprocessable().AssertJSONPath("errors.status.0", "The selected status is invalid.")

	visit(t, client.From("/admin").WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{"token": board, "action": "applyFilters", "data": map[string]any{"status": "draft"}}).
		AssertRedirect("/admin")

	res := client.Get("/admin").AssertOK().
		AssertProp("page.content.0.state.status", "draft").
		AssertProp("page.content.0.actions.1.name", "resetFilters")
	stats := res.LoadDeferredGroups("alfakitLazy").Prop[map[string]any]("alfakitLazy.widget:post-stats")
	if statValue(stats, "Posts") != float64(4) {
		t.Errorf("draft posts: %v", stats)
	}

	visit(t, client.From("/admin").WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{"token": board, "action": "resetFilters"}).
		AssertRedirect("/admin")
	client.Get("/admin").AssertProp("page.content.0.state.status", nil).AssertPropMissing("page.content.0.actions.1")

	// Unknown dashboard actions and widget actions are refused.
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": board, "action": "delete"}).AssertNotFound()
	list := token(t, client, "/admin/posts")
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "component": "widget:posts-per-status", "action": "delete", "record": "1"}).AssertNotFound()
	client.AssertDatabaseHas("posts", db.Values{"id": 1})
}

func TestListFooterWidgets(t *testing.T) {
	client, _ := panel(t)

	res := client.Get("/admin/posts").AssertOK().
		AssertProp("page.content.0.type", "Table").
		AssertProp("page.content.1.type", "Widgets").
		AssertProp("page.content.1.key", "footerWidgets").
		AssertProp("page.content.1.widgets.0.lazy", true)
	stats := res.LoadDeferredGroups("alfakitLazy").Prop[map[string]any]("alfakitLazy.widget:posts-per-status")
	// Posts n%3: 0 draft (3, 6, 9, 12), 1 review, 2 published.
	if statValue(stats, "Drafts") != float64(4) || statValue(stats, "In review") != float64(4) {
		t.Errorf("per status: %v", stats)
	}
}

func TestRelationManagersOnTheEditPage(t *testing.T) {
	client, _ := panel(t)
	withCommentsAndTags(t, client)

	res := client.Get("/admin/posts/1/edit").AssertOK().
		AssertProp("page.content.0.type", "Form").
		AssertProp("page.content.1.type", "RelationManagers").
		AssertProp("page.content.1.managers.0", map[string]any{"type": "RelationManager", "key": "relationManager:comments", "component": "relationManager:comments", "title": "Comments", "lazy": true}).
		AssertProp("page.content.1.managers.1.title", "Tags").
		AssertDeferredIn("alfakitLazy", "alfakitLazy")

	lazy := res.LoadDeferredGroups("alfakitLazy").AssertOK().
		AssertProp("alfakitLazy.relationManager:comments.table.identifier", "comments-relation-manager").
		AssertProp("alfakitLazy.relationManager:comments.table.heading", "Comments").
		AssertProp("alfakitLazy.relationManager:comments.table.headerActions.0.label", "New comment").
		AssertProp("alfakitLazy.relationManager:comments.table.records.0.actions.0.name", "edit").
		AssertProp("alfakitLazy.relationManager:tags.table.headerActions.0.name", "attach").
		AssertProp("alfakitLazy.relationManager:tags.table.records.0.cells.note.state", "main")
	comments := lazy.Prop[[]map[string]any]("alfakitLazy.relationManager:comments.table.records")
	if got := fmt.Sprint(cellTexts(comments, "body")); got != "[Thanks for writing this. First!]" {
		t.Errorf("post 1's comments: %s", got)
	}

	// The manager's own query keys: search and page.
	client.Get("/admin/posts/1/edit?comments-relation-manager_search=first&search=thanks").ReloadOnly("page").
		AssertProp("page.content.1.managers.0.table.search", "first").
		AssertProp("page.content.1.managers.0.table.pagination.total", 1)

	// A poll refreshes the named manager.
	polled := client.WithHeader("X-Alfakit-Poll", "relationManager:comments").Get("/admin/posts/1/edit").
		ReloadOnly("alfakitPoll").Prop[map[string]any]("alfakitPoll")
	if len(polled) != 1 || polled["relationManager:comments"] == nil {
		t.Errorf("poll: %v", polled)
	}
}

func TestRelationManagerActions(t *testing.T) {
	client, _ := panel(t)
	withCommentsAndTags(t, client)
	edit := token(t, client, "/admin/posts/1/edit")
	// JSON requests get the action's result; Inertia visits go back to the page.
	json := jsonClient(client.From("/admin/posts/1/edit"))
	action := func(body map[string]any) map[string]any {
		body["token"] = edit
		return body
	}
	modal := func(values url.Values) string {
		values.Set("token", edit)
		return "/admin/_alfakit/actions/modal?" + values.Encode()
	}

	// Create: the form's errors, then a comment under post 1 whatever the data says.
	json.Get(modal(url.Values{"component": {"relationManager:comments"}, "action": {"create"}})).AssertOK().
		AssertJSONPath("heading", "Create comment").
		AssertJSONPath("form.components.0.statePath", "body").
		AssertJSONPath("submitLabel", "Create")
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:comments", "action": "create", "data": map[string]any{}})).
		AssertUnprocessable().AssertJSONPath("errors.body.0", "The body field is required.")
	visit(t, client.From("/admin/posts/1/edit").WithoutRedirects(), "/admin/_alfakit/actions", action(map[string]any{
		"component": "relationManager:comments", "action": "create", "data": map[string]any{"body": "From a test", "post_id": 2},
	})).AssertRedirect("/admin/posts/1/edit")
	client.AssertDatabaseHas("comments", db.Values{"body": "From a test", "post_id": 1})

	// Edit: the modal is filled from the record; another post's comment is not found.
	json.Get(modal(url.Values{"component": {"relationManager:comments"}, "action": {"edit"}, "record": {"1"}})).AssertOK().
		AssertJSONPath("heading", "Edit First!").AssertJSONPath("form.state.body", "First!").AssertJSONPath("record", 1)
	json.Get(modal(url.Values{"component": {"relationManager:comments"}, "action": {"edit"}, "record": {"3"}})).AssertNotFound()
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:comments", "action": "edit", "record": 1, "data": map[string]any{"body": "Edited", "post_id": 2}})).
		AssertOK()
	client.AssertDatabaseHas("comments", db.Values{"id": 1, "body": "Edited", "post_id": 1})

	// Delete: a confirmation; another post's comment is not found.
	json.Get(modal(url.Values{"component": {"relationManager:comments"}, "action": {"delete"}, "record": {"2"}})).AssertOK().
		AssertJSONPath("requiresConfirmation", true).
		AssertJSONPath("heading", "Delete Thanks for writing this.").
		AssertJSONPath("submitLabel", "Delete")
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:comments", "action": "delete", "record": 3})).AssertNotFound()
	client.AssertDatabaseHas("comments", db.Values{"id": 3})
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:comments", "action": "delete", "record": 2})).AssertOK()
	client.AssertDatabaseMissing("comments", db.Values{"id": 2})

	// Attach: only tags not attached yet are offered; an attached tag is no longer offered,
	// so attaching it again is refused (422) and one link stays.
	json.Get(modal(url.Values{"component": {"relationManager:tags"}, "action": {"attach"}})).AssertOK().
		AssertJSONPath("form.components.0.options", []any{map[string]any{"value": "3", "label": "laravel"}, map[string]any{"value": "1", "label": "php"}})
	// Its searchable select searches through the options endpoint, which resolves the modal's
	// form as the action runs (Vue and Svelte search as soon as the select opens).
	options := func(values url.Values) string {
		values.Set("token", edit)
		values.Set("component", "action:relationManager:tags.attach")
		values.Set("path", "recordId")
		return "/admin/_alfakit/schema/options?" + values.Encode()
	}
	json.Get(options(url.Values{"search": {"lar"}})).AssertOK().
		AssertJSONPath("options", []any{map[string]any{"value": "3", "label": "laravel"}})
	json.Get(options(url.Values{"values[]": {"1"}})).AssertOK().AssertJSONPath("labels.1", "php")
	json.Get(strings.Replace(options(url.Values{}), "tags.attach", "tags.nope", 1)).AssertNotFound()
	// Its form refreshes there too (live fields in action modals).
	json.PostJSON("/admin/_alfakit/schema/refresh", map[string]any{"token": edit, "component": "action:relationManager:tags.attach", "path": "recordId", "state": map[string]any{"recordId": "3"}}).
		AssertOK().AssertJSONPath("state.recordId", "3").AssertJSONPath("components.0.statePath", "recordId")
	json.Get(strings.Replace(options(url.Values{}), "relationManager%3Atags.attach", "field%3Ax%3A%3Ay.attach", 1)).AssertNotFound()
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:tags", "action": "attach", "data": map[string]any{}})).
		AssertUnprocessable().AssertJSONPath("errors.recordId.0", "The tag field is required.")
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:tags", "action": "attach", "data": map[string]any{"recordId": "1"}})).
		AssertOK()
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:tags", "action": "attach", "data": map[string]any{"recordId": "1"}})).
		AssertUnprocessable()
	count, err := db.Table("post_tag").WhereEq("post_id", 1).WhereEq("tag_id", 1).Count(client.Context())
	if err != nil || count != 1 {
		t.Errorf("links after attaching twice: %d %v", count, err)
	}
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:tags", "action": "attach", "data": map[string]any{"recordId": "99"}})).AssertUnprocessable()

	// Create through a belongs-to-many: a tag linked to the post.
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:tags", "action": "create", "data": map[string]any{"name": "fresh"}})).
		AssertOK()
	client.AssertDatabaseHas("post_tag", db.Values{"post_id": 1, "tag_id": 4})

	// Detach: the tag stays.
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:tags", "action": "detach", "record": "1"})).
		AssertOK()
	client.AssertDatabaseMissing("post_tag", db.Values{"post_id": 1, "tag_id": 1})
	client.AssertDatabaseHas("tags", db.Values{"id": 1})

	// Unknown managers and actions; a manager on a list page's token.
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:authors", "action": "create"})).AssertNotFound()
	json.PostJSON("/admin/_alfakit/actions", action(map[string]any{"component": "relationManager:comments", "action": "attach"})).AssertNotFound()
	list := token(t, client, "/admin/posts")
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "component": "relationManager:comments", "action": "delete", "record": 1}).AssertNotFound()
}

func TestNestedResources(t *testing.T) {
	client, _ := panel(t)
	withCommentsAndTags(t, client)

	res := client.Get("/admin/posts/1/comments").AssertOK().
		AssertProp("page.title", "Comments").
		AssertProp("page.breadcrumbs.0.url", "/admin/posts").
		AssertProp("page.breadcrumbs.1.label", "Post 1").
		AssertProp("page.breadcrumbs.2.url", "/admin/posts/1/comments").
		AssertProp("page.headerActions.0.url", "/admin/posts/1/comments/create").
		AssertProp("page.content.0.pagination.total", 2).
		AssertProp("page.content.0.records.0.url", "/admin/posts/1/comments/2/edit")
	list := res.Prop[string]("page.token")

	client.Get("/admin/posts/1/comments/create").AssertOK().AssertProp("page.title", "Create comment")
	client.Get("/admin/posts/1/comments/1/edit").AssertOK().AssertProp("page.title", "Edit First!").AssertProp("page.content.0.state.body", "First!")

	// Another parent's record, a missing parent, top-level pages and undeclared nestings: 404.
	for _, path := range []string{"/admin/posts/1/comments/3/edit", "/admin/posts/99/comments", "/admin/comments", "/admin/comments/create", "/admin/comments/1/edit", "/admin/posts/1/authors", "/admin/posts/1/posts"} {
		client.Get(path).AssertNotFound()
	}

	// Create and save under the parent.
	create := token(t, client, "/admin/posts/1/comments/create")
	json := jsonClient(client)
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{}}).
		AssertUnprocessable().AssertJSONPath("errors.body.0", "The body field is required.")
	created := visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{"body": "Nested", "post_id": 2}}).
		AssertFound().Header.Get("Location")
	if created != "/admin/posts/1/comments/4/edit" {
		t.Errorf("redirect after create: %s", created)
	}
	client.AssertDatabaseHas("comments", db.Values{"id": 4, "body": "Nested", "post_id": 1})
	save := token(t, client, created)
	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{"token": save, "action": "save", "data": map[string]any{"body": "Nested, edited"}}).
		AssertRedirect(created)
	client.AssertDatabaseHas("comments", db.Values{"id": 4, "body": "Nested, edited", "post_id": 1})

	// Row actions: another parent's comment is not found, the parent's is deleted.
	json.Get("/admin/_alfakit/actions/modal?"+url.Values{"token": {list}, "component": {"table"}, "action": {"delete"}, "record": {"1"}}.Encode()).AssertOK().
		AssertJSONPath("heading", "Delete First!")
	json.Get("/admin/_alfakit/actions/modal?" + url.Values{"token": {list}, "component": {"table"}, "action": {"delete"}, "record": {"3"}}.Encode()).AssertNotFound()
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "component": "table", "action": "delete", "record": "3"}).AssertNotFound()
	client.AssertDatabaseHas("comments", db.Values{"id": 3})
	visit(t, client.From("/admin/posts/1/comments").WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{"token": list, "component": "table", "action": "delete", "record": "1"}).
		AssertRedirect("/admin/posts/1/comments")
	client.AssertDatabaseMissing("comments", db.Values{"id": 1})
}

// TestDashboardFiltersInTheURL checks the /reports dashboard: its filters open in a
// slide-over and are kept in the URL.
func TestDashboardFiltersInTheURL(t *testing.T) {
	client, _ := panel(t)
	json := jsonClient(client)

	res := client.Get("/reports").AssertOK().
		AssertProp("page.title", "Reports").
		AssertProp("page.headerActions.0.name", "filter").
		AssertPropMissing("page.headerActions.0.badge").
		AssertProp("page.content.0.type", "Widgets").
		AssertProp("page.content.0.widgets.0.stats.0.value", 12)
	board := res.Prop[string]("page.token")

	// The URL's filters: the widgets read them, the button counts them.
	res = client.Get("/reports?tab=x&filters[status]=draft").AssertOK().
		AssertProp("page.headerActions.0.badge", 1).
		AssertProp("page.content.0.widgets.0.stats.0.value", 4)

	// The slide-over, filled from the page's query (sent as tableQuery).
	json.Get("/reports/_alfakit/actions/modal?"+url.Values{"token": {board}, "action": {"filter"}, "tableQuery": {"tab=x&filters%5Bstatus%5D=draft"}}.Encode()).AssertOK().
		AssertJSONPath("slideOver", true).
		AssertJSONPath("form.state.status", "draft").
		AssertJSONPath("extraFooterActions.0.name", "resetFilters")
	json.Get("/reports/_alfakit/actions/modal?"+url.Values{"token": {board}, "action": {"filter"}}.Encode()).AssertOK().
		AssertJSONPath("form.state.status", nil).
		AssertJSONMissingPath("extraFooterActions")

	// Apply and reset go back to the page with the new filters in its URL.
	from := client.WithoutRedirects().WithHeader("Referer", "http://example.com/reports?tab=x&filters%5Bstatus%5D=draft")
	visit(t, from, "/reports/_alfakit/actions", map[string]any{"token": board, "action": "filter", "data": map[string]any{"status": "review"}}).
		AssertRedirect("/reports?tab=x&filters%5Bstatus%5D=review")
	visit(t, from, "/reports/_alfakit/actions", map[string]any{"token": board, "action": "resetFilters"}).
		AssertRedirect("/reports?tab=x")
	jsonClient(from).PostJSON("/reports/_alfakit/actions", map[string]any{"token": board, "action": "filter", "data": map[string]any{"status": "nope"}}).
		AssertUnprocessable()
	// Another site's referer is not followed.
	visit(t, client.WithoutRedirects().WithHeader("Referer", "https://elsewhere.test/reports"), "/reports/_alfakit/actions", map[string]any{"token": board, "action": "resetFilters"}).
		AssertRedirect("/reports")
}

// TestNestedPagesMatchPHP compares the nested pages' titles, breadcrumbs and header action
// with the PHP package's fixture (pages/NestedResource.json). The fixture's post is "Hello
// world" and its comment "Nice post"; the playground's are "Post 1" and "First!". PHP's
// parent breadcrumb opens the view page, which is not ported: here it opens the edit page.
func TestNestedPagesMatchPHP(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "fixtures", "pages", "NestedResource.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Request struct {
				URL string `json:"url"`
			} `json:"request"`
			Response struct {
				Status int `json:"status"`
				Body   any `json:"body"`
			} `json:"response"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	local := func(v any) any {
		encoded, _ := json.Marshal(v)
		text := strings.ReplaceAll(string(encoded), `http://localhost`, ``)
		text = strings.NewReplacer(`"Hello world"`, `"Post 1"`, `"Nice post"`, `"First!"`,
			`"Edit Nice post"`, `"Edit First!"`, `"/admin/posts/1"`, `"/admin/posts/1/edit"`).Replace(text)
		var out any
		_ = json.Unmarshal([]byte(text), &out)
		return out
	}
	client, _ := panel(t)
	withCommentsAndTags(t, client)
	if len(fixture.Cases) != 4 {
		t.Fatalf("the fixture has %d cases", len(fixture.Cases))
	}
	for _, c := range fixture.Cases {
		path := strings.TrimPrefix(c.Request.URL, "http://localhost")
		if c.Response.Status == 404 {
			// Comment 2 of the fixture is on post 1; here comment 3 is the other post's.
			client.Get("/admin/posts/1/comments/3/edit").AssertNotFound()
			continue
		}
		page := c.Response.Body.(map[string]any)["props"].(map[string]any)["page"].(map[string]any)
		res := client.Get(path).AssertOK()
		for _, key := range []string{"title", "heading", "breadcrumbs", "headerActions"} {
			if _, ok := page[key]; !ok {
				res.AssertPropMissing("page." + key)
				continue
			}
			want, got := local(page[key]), local(res.Prop[any]("page."+key))
			if fmt.Sprint(want) != fmt.Sprint(got) {
				t.Errorf("%s %s:\n got %v\nwant %v", path, key, got, want)
			}
		}
	}
}

// keyOf is a row's key by its body (keys differ between databases).
func keyOf(t *testing.T, client *laraveltest.Client, table, body string) string {
	t.Helper()
	key, err := db.Table(table).Select("id").WhereEq("body", body).First[int64](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(key)
}

// TestAssociateAndDissociate: the notes relationship is declared without a title column
// (HasMany(name, related, foreignKey)), so Associate names notes by the manager's record
// title attribute (body). As PHP's AssociateAction, it offers only notes of no post (a NULL
// post_id): another post's note is neither offered nor accepted. Dissociating a note clears
// its post_id; dissociating a comment, whose post_id is NOT NULL, is a failure toast, not a
// 500, and the comment stays.
func TestAssociateAndDissociate(t *testing.T) {
	client, _ := panel(t)
	withCommentsAndTags(t, client)
	ctx := client.Context()
	now := time.Now().UTC()
	posts, err := db.Table("posts").OrderBy("id").Limit(2).Pluck[int64](ctx, "id")
	if err != nil || len(posts) != 2 {
		t.Fatalf("posts %v: %v", posts, err)
	}
	for _, note := range []struct {
		post any
		body string
	}{{posts[0], "Check the intro."}, {posts[1], "Second post note."}, {nil, "Loose note."}, {nil, "Another loose note."}} {
		if err := db.Table("notes").Insert(ctx, db.Values{"post_id": note.post, "body": note.body, "created_at": now, "updated_at": now}); err != nil {
			t.Fatal(err)
		}
	}
	page := fmt.Sprintf("/admin/posts/%d/edit", posts[0])
	edit := token(t, client, page)
	json := jsonClient(client.From(page))
	loose, owned := keyOf(t, client, "notes", "Loose note."), keyOf(t, client, "notes", "Second post note.")

	// Associate offers the notes of no post, by body: not post 1's, not post 2's.
	modal := json.Get(modalQuery(url.Values{"token": {edit}, "component": {"relationManager:notes"}, "action": {"associate"}})).AssertOK().
		AssertJSONPath("heading", "Associate note")
	type option struct {
		Value any    `json:"value"`
		Label string `json:"label"`
	}
	options := modal.JSON[struct {
		Form struct {
			Components []struct {
				Options []option `json:"options"`
			} `json:"components"`
		} `json:"form"`
	}]().Form.Components[0].Options
	var offered []string
	for _, o := range options {
		offered = append(offered, fmt.Sprint(o.Value)+"="+o.Label)
	}
	if want := []string{keyOf(t, client, "notes", "Another loose note.") + "=Another loose note.", loose + "=Loose note."}; fmt.Sprint(offered) != fmt.Sprint(want) {
		t.Fatalf("associate options %v, want %v", offered, want)
	}

	// Another post's note is refused (422) and stays on its post; a loose note is associated.
	json.PostJSON(actionsEndpoint, map[string]any{"token": edit, "component": "relationManager:notes", "action": "associate", "data": map[string]any{"recordId": owned}}).
		AssertUnprocessable()
	client.AssertDatabaseHas("notes", db.Values{"body": "Second post note.", "post_id": posts[1]})
	run(t, client, page, map[string]any{"token": edit, "component": "relationManager:notes", "action": "associate", "data": map[string]any{"recordId": loose}}).
		AssertOK().AssertFlash("alfakitNotifications.0.title", "Associated")
	client.AssertDatabaseHas("notes", db.Values{"body": "Loose note.", "post_id": posts[0]})

	// Dissociating a note clears its post_id.
	run(t, client, page, map[string]any{"token": edit, "component": "relationManager:notes", "action": "dissociate", "record": loose}).
		AssertOK().AssertFlash("alfakitNotifications.0.title", "Dissociated")
	client.AssertDatabaseHas("notes", db.Values{"body": "Loose note.", "post_id": nil})

	// comments.post_id is NOT NULL: dissociating fails with a danger toast, the modal closes
	// (cancelled) and the comment stays on its post (PHP's save() throws, a 500).
	first := keyOf(t, client, "comments", "First!")
	run(t, client, page, map[string]any{"token": edit, "component": "relationManager:comments", "action": "dissociate", "record": first}).
		AssertOK().
		AssertFlash("alfakitNotifications.0.title", "The record could not be processed.").
		AssertFlash("alfakitNotifications.0.status", "danger").
		AssertFlash("alfakitAction", map[string]any{"name": "dissociate", "status": "cancelled"})
	client.AssertDatabaseHas("comments", db.Values{"body": "First!", "post_id": posts[0]})
	json.PostJSON(actionsEndpoint, map[string]any{"token": edit, "component": "relationManager:comments", "action": "dissociate", "record": first}).
		AssertOK()
}
