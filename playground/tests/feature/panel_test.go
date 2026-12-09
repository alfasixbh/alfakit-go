package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// panel signs in a user and adds posts 1…12 (author: the user), as the seeder does.
func panel(t *testing.T) (*laraveltest.Client, models.User) {
	client := tests.New(t)
	user := client.Create(factories.User, func(u *models.User) { u.Name = "Ada Admin" })
	other := client.Create(factories.User, func(u *models.User) { u.Name = "Bob Writer" })
	statuses := []string{"draft", "review", "published"}
	for n := 1; n <= 12; n++ {
		author := user.ID
		if n == 12 {
			author = other.ID
		}
		now := time.Now().UTC()
		err := db.Table("posts").Insert(client.Context(), db.Values{
			"title": fmt.Sprintf("Post %d", n), "body": "Body", "status": statuses[n%3],
			"is_featured": n%4 == 0, "author_id": author, "created_at": now, "updated_at": now,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return client.ActingAs(&user), user
}

// asVisit is a client that posts as Inertia visits do, as @alfakit/react does. Pages are
// read with full visits (the page object is in the HTML), which need no asset version.
func asVisit(client *laraveltest.Client) *laraveltest.Client {
	return client.WithHeader("X-Inertia", "true").WithHeader("X-Requested-With", "XMLHttpRequest").
		WithHeader("Accept", "text/html, application/xhtml+xml")
}

// visit posts JSON as an Inertia visit does: Accept text/html, so errors redirect back.
func visit(t *testing.T, client *laraveltest.Client, path string, body any) *webtest.Response {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return asVisit(client).PostBody(path, "application/json", raw)
}

func titles(t *testing.T, client *laraveltest.Client, path string) []string {
	t.Helper()
	res := client.Get(path).AssertOK()
	records := res.Prop[[]map[string]any]("page.content.0.records")
	var found []string
	for _, record := range records {
		cells := record["cells"].(map[string]any)
		found = append(found, cells["title"].(map[string]any)["state"].(string))
	}
	return found
}

func TestGuestsGoToTheSignInPage(t *testing.T) {
	tests.New(t).WithoutRedirects().Get("/admin/posts").AssertRedirect("/admin/login")
	tests.New(t).WithHeader("Accept", "application/json").Get("/admin/posts").AssertUnauthorized()
}

func TestTheListPage(t *testing.T) {
	client, user := panel(t)

	res := client.Get("/admin/posts").AssertOK().
		AssertProp("alfakit.id", "admin").
		AssertProp("alfakit.user.name", "Ada Admin").
		AssertProp("page.title", "Posts").
		AssertProp("page.content.0.type", "Table").
		AssertProp("page.content.0.pagination.total", 12).
		AssertProp("page.headerActions.0.url", "/admin/posts/create").
		AssertProp("page.content.0.records.0.actions.0.name", "view").
		AssertProp("page.content.0.records.0.actions.2.name", "delete")
	if res.Prop[string]("page.token") == "" {
		t.Fatal("no token")
	}
	first := res.Prop[[]map[string]any]("page.content.0.records")[0]["cells"].(map[string]any)
	if author := first["author.name"].(map[string]any)["state"]; author != "Bob Writer" {
		t.Errorf("author column: %v", author)
	}
	_ = user
}

func TestSearchAndSortRunInSQL(t *testing.T) {
	client, _ := panel(t)

	if got := titles(t, client, "/admin/posts?search=post+1&sort=title"); fmt.Sprint(got) != "[Post 1 Post 10 Post 11 Post 12]" {
		t.Errorf("search: %v", got)
	}
	// Every word must match a column; the author's name is searched through the relationship.
	if got := titles(t, client, "/admin/posts?search=bob+post"); fmt.Sprint(got) != "[Post 12]" {
		t.Errorf("search by author: %v", got)
	}
	// LIKE wildcards in the search are text.
	for _, search := range []string{"%25", "_", "%5C", "!", "Post_1", "Post%251"} {
		if got := titles(t, client, "/admin/posts?search="+search); len(got) != 0 {
			t.Errorf("wildcard search %s: %v", search, got)
		}
	}
	if got := titles(t, client, "/admin/posts?sort=title&direction=desc&perPage=25"); got[0] != "Post 9" || len(got) != 12 {
		t.Errorf("sort: %v", got)
	}
	if got := titles(t, client, "/admin/posts?sort=author.name&direction=desc"); got[0] != "Post 12" {
		t.Errorf("sort by relationship: %v", got)
	}
	// A column that is not sortable (or SQL) is ignored: newest first.
	if got := titles(t, client, "/admin/posts?sort=body;drop+table+posts"); got[0] != "Post 12" {
		t.Errorf("unknown sort: %v", got)
	}
	client.Get("/admin/posts?page=99").AssertOK().AssertProp("page.content.0.pagination.currentPage", 2)
}

func token(t *testing.T, client *laraveltest.Client, path string) string {
	t.Helper()
	return client.Get(path).AssertOK().Prop[string]("page.token")
}

// TestFormErrorsReachTheNextPage checks that validation errors survive the redirect back,
// with the panel's Inertia middleware in place of the application's.
func TestFormErrorsReachTheNextPage(t *testing.T) {
	client, _ := panel(t)
	create := token(t, client, "/admin/posts/create")

	visit(t, client.From("/admin/posts/create").WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{"title": "", "status": "nope"}}).
		AssertRedirect("/admin/posts/create")

	client.Get("/admin/posts/create").AssertOK().
		AssertProp("errors.title", "The title field is required.").
		AssertProp("errors.status", "The selected status is invalid.")

	// A JSON request gets a 422 with the errors.
	client.WithHeader("Accept", "application/json").
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{}}).
		AssertUnprocessable().
		AssertJSONPath("errors.title.0", "The title field is required.")
}

func TestCreateEditAndDelete(t *testing.T) {
	client, user := panel(t)
	create := token(t, client, "/admin/posts/create")

	res := visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": create, "action": "create",
		"data": map[string]any{"title": "  Fresh  ", "status": "review", "is_featured": true, "author_id": fmt.Sprint(user.ID), "body": ""},
	}).AssertFound()
	client.AssertDatabaseHas("posts", db.Values{"title": "Fresh", "status": "review", "is_featured": true, "author_id": user.ID, "body": nil})
	// A resource with a view page lands there after creating.
	view := res.Header.Get("Location")
	client.Get(view).AssertOK().
		AssertProp("page.title", "Fresh").
		AssertFlash("alfakitNotifications.0.title", "Created")
	edit := view + "/edit"

	page := client.Get(edit).AssertOK().
		AssertProp("page.title", "Edit Fresh").
		AssertProp("page.content.0.state.is_featured", true)
	save := page.Prop[string]("page.token")

	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": save, "action": "save", "data": map[string]any{"title": "Renamed", "status": "published", "is_featured": false},
	}).AssertRedirect(edit)
	client.AssertDatabaseHas("posts", db.Values{"title": "Renamed", "status": "published", "is_featured": false})

	list := token(t, client, "/admin/posts")
	var key any
	for _, record := range client.Get("/admin/posts?search=Renamed").Prop[[]map[string]any]("page.content.0.records") {
		key = record["key"]
	}
	client.WithHeader("Accept", "application/json").
		Get("/admin/_alfakit/actions/modal?" + url.Values{"token": {list}, "component": {"table"}, "action": {"delete"}, "record": {fmt.Sprint(key)}}.Encode()).
		AssertOK().
		AssertJSON(map[string]any{
			"name": "delete", "heading": "Delete Renamed", "description": "Are you sure you would like to do this?",
			"icon": "trash-2", "iconColor": "danger", "width": "sm", "autofocus": true, "closeByClickingAway": true,
			"closeByEscaping": true, "closeButton": true, "submitLabel": "Delete", "cancelLabel": "Cancel",
			"submitColor": "danger", "requiresConfirmation": true, "record": key,
		})

	// Row actions name their component (`table`), as PHP's contract has it. The record
	// arrives as text from the browser.
	visit(t, client.From("/admin/posts").WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": list, "component": "table", "action": "delete", "record": fmt.Sprint(key),
	}).AssertRedirect("/admin/posts")
	client.AssertDatabaseMissing("posts", db.Values{"title": "Renamed"})

	json := client.WithHeader("Accept", "application/json")
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "component": "table", "action": "delete", "record": "999"}).AssertNotFound()
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "component": "table", "action": "edit", "record": "1"}).AssertBadRequest()
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "action": "nope", "record": "1"}).AssertNotFound()
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "record": "1"}).AssertBadRequest()
}

// TestTheContextToken checks how the endpoints refuse tokens, as the PHP package does
// (testdata/fixtures/endpoints/context.json).
func TestTheContextToken(t *testing.T) {
	client, _ := panel(t)
	json := client.WithHeader("Accept", "application/json")
	list := token(t, client, "/admin/posts")

	json.PostJSON("/admin/_alfakit/actions", map[string]any{"action": "delete", "record": "1"}).AssertBadRequest()
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": "forged", "action": "delete", "record": "1"}).AssertBadRequest()
	visit(t, client, "/admin/_alfakit/actions", map[string]any{"token": "x", "action": "ping"}).AssertBadRequest()

	// Another panel's token: 403.
	team := token(t, client, "/team/posts")
	json.PostJSON("/admin/_alfakit/actions", map[string]any{"token": team, "action": "delete", "record": "1"}).AssertForbidden()

	// Another user's token: 403.
	other := client.Create(factories.User)
	client.ActingAs(&other).WithHeader("Accept", "application/json").
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "action": "delete", "record": "1"}).AssertForbidden()

	// An old token: 419, with PHP's message.
	client.Travel(25*time.Hour).WithHeader("Accept", "application/json").
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "action": "delete", "record": "1"}).
		AssertStatus(419).AssertJSONPath("message", "This page has expired. Reload it and try again.")
}

// TestPanelsKeepTheirOwnRoutes checks a second panel: its own navigation and token, and its
// resource's authorisation (read-only).
func TestPanelsKeepTheirOwnRoutes(t *testing.T) {
	client, _ := panel(t)

	res := client.Get("/team/posts").AssertOK().
		AssertProp("alfakit.id", "team").
		AssertProp("alfakit.brandName", "Team").
		AssertProp("alfakit.navigation.0.items.0.url", "/team").
		AssertProp("alfakit.navigation.1.items.0.url", "/team/posts").
		AssertProp("alfakit.endpoints.action", "/team/_alfakit/actions").
		AssertProp("page.headerActions", []any{}).
		// Read-only: rows open the view page, and View is the only row action.
		AssertProp("page.content.0.records.0.url", "/team/posts/12").
		AssertProp("page.content.0.records.0.actions.0.name", "view").
		AssertPropMissing("page.content.0.records.0.actions.1")
	list := res.Prop[string]("page.token")

	client.Get("/team/posts/create").AssertForbidden()
	client.Get("/team/posts/1/edit").AssertForbidden()
	client.WithHeader("Accept", "application/json").
		PostJSON("/team/_alfakit/actions", map[string]any{"token": list, "action": "delete", "record": "1"}).
		AssertNotFound()
	client.AssertDatabaseHas("posts", db.Values{"id": 1})
}

func TestSignOut(t *testing.T) {
	client, _ := panel(t)
	visit(t, client.WithoutRedirects(), "/admin/logout", map[string]any{}).AssertRedirect("/admin/login").AssertGuest()
	_ = http.StatusOK
}

// TestEveryAdvertisedEndpointIsServed checks that the panel prop names no internal endpoint
// that no route serves: a renderer that calls one gets a 404 (an unserved endpoint once made
// React retry in a loop). A GET to a POST route answers 405, which proves the route exists.
func TestEveryAdvertisedEndpointIsServed(t *testing.T) {
	client, _ := panel(t)

	endpoints := client.Get("/admin/posts").AssertOK().Prop[map[string]any]("alfakit.endpoints")
	if len(endpoints) == 0 {
		t.Fatal("the panel prop has no endpoints")
	}
	// An endpoint of a feature not ported is a 404, so the check below can tell.
	client.WithHeader("Accept", "application/json").Get("/admin/_alfakit/shortcuts").AssertNotFound()
	for name, url := range endpoints {
		status := client.WithHeader("Accept", "application/json").Get(url.(string)).Status
		if status == http.StatusNotFound {
			t.Errorf("endpoint %s (%s) answers 404: no route serves it", name, url)
		}
	}
}
