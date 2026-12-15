package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	alfakit "github.com/alfasixbh/alfakit-go"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/tests"
)

// The playground's actions (admin/posts.go) against the PHP package's endpoint contract
// (testdata/fixtures/endpoints/internal.actions.*.json and internal.notifications.*.json).

const actionsEndpoint = "/admin/_alfakit/actions"

func asJSONClient(client *laraveltest.Client) *laraveltest.Client {
	return client.WithHeader("Accept", "application/json").WithHeader("X-Requested-With", "XMLHttpRequest")
}

// run posts an action as an Inertia visit from a page, expects the 302 back to it, and
// loads that page with a full visit (which needs no asset version) to read the flash.
func run(t *testing.T, client *laraveltest.Client, from string, body map[string]any) *webtest.Response {
	t.Helper()
	visit(t, client.From(from).WithoutRedirects(), actionsEndpoint, body).AssertRedirect(from)
	return client.Get(from)
}

func modalQuery(values url.Values) string { return actionsEndpoint + "/modal?" + values.Encode() }

func TestHeaderActionsAndTheBellAreOnTheListPage(t *testing.T) {
	client, _ := panel(t)
	res := client.Get("/admin/posts").AssertOK().
		AssertProp("page.headerActions.0.name", "create").
		AssertProp("page.headerActions.0.url", "/admin/posts/create").
		AssertProp("page.headerActions.1.name", "export").
		AssertProp("page.headerActions.2.name", "notify").
		AssertProp("page.headerActions.2.label", "Send a notification").
		AssertProp("page.headerActions.3.name", "docs").
		AssertProp("alfakit.databaseNotifications.pollingInterval", "30s").
		AssertProp("alfakit.databaseNotifications.unreadCount", float64(0))
	// Rows: view, edit, delete and the "More" group; the table has bulk actions, so it is
	// selectable.
	res.AssertProp("page.content.0.records.0.actions.0.name", "view").
		AssertProp("page.content.0.records.0.actions.1.name", "edit").
		AssertProp("page.content.0.records.0.actions.2.name", "delete").
		AssertProp("page.content.0.records.0.actions.3.label", "More").
		AssertProp("page.content.0.bulkActions.0.actions.0.name", "publish").
		AssertProp("page.content.0.bulkActions.0.actions.1.name", "delete")

	// The team panel shows no bell and no actions it may not run.
	client.Get("/team/posts").AssertOK().AssertPropMissing("alfakit.databaseNotifications")
}

func TestAModalFormActionValidatesAndRuns(t *testing.T) {
	client, user := panel(t)
	list := token(t, client, "/admin/posts")
	asJSON := asJSONClient(client)

	asJSON.Get(modalQuery(url.Values{"token": {list}, "action": {"notify"}})).AssertOK().
		AssertJSONPath("name", "notify").
		AssertJSONPath("description", "It goes to your bell, and shows as a toast now.").
		AssertJSONPath("submitLabel", "Send").
		AssertJSONPath("form.state.title", "Hello from the playground")

	// JSON: 422 {message, errors}, as "form invalid, JSON: 422 {message, errors}".
	want := endpointCaseOf(t, "internal.actions.execute.json", "form invalid, JSON: 422 {message, errors}")
	asJSON.PostJSON(actionsEndpoint, map[string]any{"token": list, "action": "notify", "data": map[string]any{"title": ""}}).
		AssertStatus(want.Response.Status).AssertExactJSON(want.Response.Body)

	// Inertia: 302 back with the errors in the session.
	visit(t, client.From("/admin/posts").WithoutRedirects(), actionsEndpoint, map[string]any{
		"token": list, "action": "notify", "data": map[string]any{"title": ""},
	}).AssertRedirect("/admin/posts").AssertInvalid("title")

	// JSON: {result}; the handler stored a database notification.
	asJSON.PostJSON(actionsEndpoint, map[string]any{"token": list, "action": "notify", "data": map[string]any{"title": "Hi", "message": "There"}}).
		AssertOK().AssertExactJSON(map[string]any{"result": nil})
	asJSON.Get("/admin/_alfakit/notifications").AssertOK().
		AssertJSONPath("unreadCount", float64(1)).
		AssertJSONPath("notifications.0.title", "Hi").
		AssertJSONPath("notifications.0.body", "There")

	// Inertia: 302 back; the next page has the toast and the action's status.
	run(t, client, "/admin/posts", map[string]any{
		"token": list, "action": "notify", "data": map[string]any{"title": "Again"},
	}).AssertOK().
		AssertFlash("alfakitNotifications.0.title", "Sent: Again").
		AssertFlash("alfakitNotifications.0.status", "success").
		AssertFlash("alfakitAction", map[string]any{"name": "notify", "status": "success", "closeModal": true}).
		AssertProp("alfakit.databaseNotifications.unreadCount", float64(2))
	client.AssertDatabaseCount("notifications", 2).
		AssertDatabaseHas("notifications", db.Values{"notifiable_id": fmt.Sprint(user.ID)})
}

func TestTheActionEndpointRefusesAsPHPDoes(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")
	asJSON := asJSONClient(client)
	post := func(body map[string]any) map[string]any { body["token"] = list; return body }

	missing := endpointCaseOf(t, "internal.actions.execute.json", "missing action name: 400")
	asJSON.PostJSON(actionsEndpoint, post(map[string]any{"action": ""})).AssertStatus(missing.Response.Status).AssertExactJSON(missing.Response.Body)

	// PHP names its page class in the message ("… on [App\…\ListPosts] …"); Go has none.
	asJSON.PostJSON(actionsEndpoint, post(map[string]any{"action": "nope"})).AssertNotFound().
		AssertJSONPath("message", "Action [nope] could not be resolved for component [page].")
	asJSON.PostJSON(actionsEndpoint, post(map[string]any{"action": "notify>nope"})).AssertNotFound()

	link := endpointCaseOf(t, "internal.actions.execute.json", "record action that is a link (edit): 400")
	asJSON.PostJSON(actionsEndpoint, post(map[string]any{"component": "table", "action": "edit", "record": "1"})).
		AssertStatus(link.Response.Status).AssertExactJSON(link.Response.Body)

	unknown := endpointCaseOf(t, "internal.actions.execute.json", "record action: unknown record 404")
	asJSON.PostJSON(actionsEndpoint, post(map[string]any{"component": "table", "action": "delete", "record": "999"})).
		AssertStatus(unknown.Response.Status)

	// Another panel's token, and a read-only panel's hidden delete.
	team := token(t, client, "/team/posts")
	asJSON.PostJSON("/team/_alfakit/actions", map[string]any{"token": team, "component": "table", "action": "delete", "record": "1"}).AssertForbidden()
	client.AssertDatabaseHas("posts", db.Values{"id": 1})
}

// TestBackStaysOnTheApplication: a forged Referer cannot send the user to another host; the
// redirect falls back to the previous page of the session.
func TestBackStaysOnTheApplication(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")
	for _, referer := range []string{"https://evil.example/x", "//evil.example/x", "javascript:alert(1)"} {
		visit(t, client.WithHeader("Referer", referer).WithoutRedirects(), actionsEndpoint, map[string]any{
			"token": list, "action": "notify", "data": map[string]any{"title": "Hi"},
		}).AssertRedirect("/admin/posts")
	}
	// The same host is followed.
	visit(t, client.From("/admin/posts?page=2").WithoutRedirects(), actionsEndpoint, map[string]any{
		"token": list, "action": "notify", "data": map[string]any{"title": "Hi"},
	}).AssertRedirect("/admin/posts?page=2")
}

// TestAnExternalSuccessURLIsAFullPageVisit: a success URL on another host that the action
// allows (external) sends an Inertia visit to a full page load (409 with
// X-Inertia-Location), and a plain request to a 302.
func TestAnExternalSuccessURLIsAFullPageVisit(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")
	res := visit(t, client.From("/admin/posts").WithoutRedirects(), actionsEndpoint, map[string]any{"token": list, "action": "docs"})
	res.AssertStatus(409)
	if got := res.Header.Get("X-Inertia-Location"); got != "https://alfakit.dev/docs" {
		t.Errorf("X-Inertia-Location: %q", got)
	}
	body, _ := json.Marshal(map[string]any{"token": list, "action": "docs"})
	plain := client.From("/admin/posts").WithoutRedirects().WithHeader("Accept", "text/html").
		PostBody(actionsEndpoint, "application/json", body)
	plain.AssertRedirect("https://alfakit.dev/docs")
}

func TestDownloadsComeFromAOneTimeLink(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")

	page := run(t, client, "/admin/posts", map[string]any{"token": list, "action": "export"}).AssertOK().
		AssertFlash("alfakitAction.name", "export").
		AssertFlash("alfakitAction.status", "success")
	link := page.Flash[string]("alfakitAction.download")
	if !strings.Contains(link, "/admin/_alfakit/actions/download/") || !strings.Contains(link, "name=posts.csv") {
		t.Fatalf("download link %q", link)
	}
	path := link[strings.Index(link, "/admin/"):]
	client.Get(path).AssertOK().AssertDownload("posts.csv").AssertSee("id,title").AssertSee("Post 12")
	client.Get(path).AssertNotFound()

	// JSON: the file itself.
	asJSONClient(client).PostJSON(actionsEndpoint, map[string]any{"token": list, "action": "export"}).
		AssertOK().AssertDownload("posts.csv")
}

func TestPasswordConfirmationAndRateLimiting(t *testing.T) {
	client, _ := panel(t)
	edit := token(t, client, "/admin/posts/3/edit")
	asJSON := asJSONClient(client)

	asJSON.Get(modalQuery(url.Values{"token": {edit}, "action": {"archive"}})).AssertOK().
		AssertJSONPath("passwordConfirmation", true)

	none := endpointCaseOf(t, "internal.actions.execute.json", "password confirmation required, none sent")
	asJSON.PostJSON(actionsEndpoint, map[string]any{"token": edit, "action": "archive"}).
		AssertStatus(none.Response.Status).AssertExactJSON(none.Response.Body)
	wrong := endpointCaseOf(t, "internal.actions.execute.json", "password confirmation: wrong password")
	asJSON.PostJSON(actionsEndpoint, map[string]any{"token": edit, "action": "archive", "confirmPassword": "wrong"}).
		AssertStatus(wrong.Response.Status).AssertExactJSON(wrong.Response.Body)

	visit(t, client.From("/admin/posts/3/edit").WithoutRedirects(), actionsEndpoint, map[string]any{
		"token": edit, "action": "archive", "confirmPassword": "password",
	}).AssertRedirect("/admin/posts/3/edit").AssertSessionPresent(alfakit.PasswordConfirmedAt)
	client.AssertDatabaseHas("posts", db.Values{"id": 3, "status": "draft"})

	// Remembered for a minute: the modal asks no password, and the run needs none.
	asJSON.Get(modalQuery(url.Values{"token": {edit}, "action": {"archive"}})).AssertOK().AssertJSONMissingPath("passwordConfirmation")
	run(t, client, "/admin/posts/3/edit", map[string]any{"token": edit, "action": "archive"}).
		AssertOK().AssertFlash("alfakitAction.status", "success")

	// Two runs a minute: the third is refused with the danger toast, as
	// "rate limited: second call".
	run(t, client, "/admin/posts/3/edit", map[string]any{"token": edit, "action": "archive"}).
		AssertOK().
		AssertFlash("alfakitNotifications.0.title", "Too many attempts").
		AssertFlash("alfakitNotifications.0.status", "danger").
		AssertFlash("alfakitNotifications.0.icon", "circle-x").
		AssertFlash("alfakitAction", map[string]any{"name": "archive", "status": "halted"})

	// A minute later it runs again, and the password is asked again.
	client.Travel(2 * time.Minute)
	asJSON.PostJSON(actionsEndpoint, map[string]any{"token": edit, "action": "archive"}).AssertUnprocessable()
}

func TestRowActions(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")
	asJSON := asJSONClient(client)

	// The modal of a row action, as "record action modal (delete) on the resource table".
	asJSON.Get(modalQuery(url.Values{"token": {list}, "component": {"table"}, "action": {"delete"}, "record": {"1"}})).AssertOK().
		AssertJSONPath("heading", "Delete Post 1").AssertJSONPath("requiresConfirmation", true)

	// The group's "feature" action: its label follows the record.
	records := client.Get("/admin/posts?sort=title&direction=asc&search=Post+4").Prop[[]map[string]any]("page.content.0.records")
	group := records[0]["actions"].([]any)[3].(map[string]any)
	if label := group["actions"].([]any)[0].(map[string]any)["label"]; label != "Unfeature" {
		t.Fatalf("post 4 is featured: label %v", label)
	}
	run(t, client, "/admin/posts", map[string]any{"token": list, "component": "table", "action": "feature", "record": "4"}).
		AssertOK().AssertFlash("alfakitNotifications.0.title", "Unfeatured")
	client.AssertDatabaseHas("posts", db.Values{"id": 4, "is_featured": false})

	// Replicate copies the record without is_featured.
	run(t, client, "/admin/posts", map[string]any{"token": list, "component": "table", "action": "replicate", "record": "2"}).
		AssertOK().AssertFlash("alfakitNotifications.0.title", "Replicated")
	client.AssertDatabaseCount("posts", 13)

	// Delete, Inertia: 302 back with the toast.
	visit(t, client.From("/admin/posts").WithoutRedirects(), actionsEndpoint, map[string]any{
		"token": list, "component": "table", "action": "delete", "record": "5",
	}).AssertRedirect("/admin/posts")
	client.AssertDatabaseMissing("posts", db.Values{"id": 5})
}

func TestBulkActions(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")
	asJSON := asJSONClient(client)

	asJSON.Get(modalQuery(url.Values{"token": {list}, "component": {"table"}, "action": {"publish"}, "bulk": {"1"}, "records[0]": {"1"}, "records[1]": {"2"}})).
		AssertOK().AssertJSONPath("name", "publish").AssertJSONPath("requiresConfirmation", true).
		AssertJSONPath("description", "The selected posts go live.")

	run(t, client, "/admin/posts", map[string]any{
		"token": list, "component": "table", "action": "publish", "bulk": true, "records": []string{"1", "2"},
	}).AssertOK().
		AssertFlash("alfakitNotifications.0.title", "Published 2 posts").
		AssertFlash("alfakitAction", map[string]any{"name": "publish", "status": "success", "closeModal": true, "deselectRecords": true})
	client.AssertDatabaseHas("posts", db.Values{"id": 1, "status": "published"}).
		AssertDatabaseHas("posts", db.Values{"id": 2, "status": "published"})

	// Select all matching the search, as "bulk action with allRecords and search".
	run(t, client, "/admin/posts", map[string]any{
		"token": list, "component": "table", "action": "delete", "bulk": true, "allRecords": true, "search": "Post 1",
	}).AssertOK().
		AssertFlash("alfakitNotifications.0.title", "Deleted").
		AssertFlash("alfakitAction", map[string]any{"name": "delete", "status": "success", "closeModal": true, "deselectRecords": true})
	// Post 1, 10, 11 and 12 match.
	client.AssertDatabaseCount("posts", 8)
}

func TestTheNotificationEndpoints(t *testing.T) {
	client, user := panel(t)
	asJSON := asJSONClient(client)
	notifiable := alfakit.UserNotifiable(user.ID)

	first := alfakit.NewNotification().Title("First").Body("Hello").Success()
	if err := first.SendToDatabase(client.Context(), notifiable); err != nil {
		t.Fatal(err)
	}
	client.Travel(time.Minute)
	second := alfakit.NewNotification().Title("Second").Icon("bell").
		Actions(alfakit.NewNotificationAction("view").URL("/admin/posts").MarkAsRead())
	if err := second.SendToDatabase(client.Context(), notifiable); err != nil {
		t.Fatal(err)
	}

	// The shape of "list (latest first), unreadCount, hasMore, page", ids and dates aside.
	want := endpointCaseOf(t, "internal.notifications.index.json", "list (latest first), unreadCount, hasMore, page").Response.Body.(map[string]any)
	list := asJSON.Get("/admin/_alfakit/notifications").AssertOK().
		AssertJSONPath("unreadCount", want["unreadCount"]).
		AssertJSONPath("hasMore", want["hasMore"]).
		AssertJSONPath("page", want["page"])
	got := list.JSON[map[string]any]()["notifications"].([]any)
	for n, item := range want["notifications"].([]any) {
		expected := item.(map[string]any)
		actual := got[n].(map[string]any)
		for key, value := range expected {
			if key == "id" || key == "date" {
				continue
			}
			if !jsonEqual(actual[key], value) {
				t.Errorf("notification %d %s: got %v, want %v", n, key, actual[key], value)
			}
		}
	}
	id := got[1].(map[string]any)["id"].(string)

	page2 := endpointCaseOf(t, "internal.notifications.index.json", "page 2")
	asJSON.Get("/admin/_alfakit/notifications?page=2").AssertOK().AssertExactJSON(page2.Response.Body)
	asJSONClient(tests.New(t)).Get("/admin/_alfakit/notifications").AssertUnauthorized()

	asJSON.PostJSON("/admin/_alfakit/notifications/"+id+"/read", map[string]any{}).AssertOK().
		AssertExactJSON(map[string]any{"ok": true, "unreadCount": 1})
	asJSON.PostJSON("/admin/_alfakit/notifications/"+id+"/read", map[string]any{"unread": true}).AssertOK().
		AssertExactJSON(map[string]any{"ok": true, "unreadCount": 2})
	asJSON.PostJSON("/admin/_alfakit/notifications/nope/read", map[string]any{}).AssertNotFound()

	readAll := endpointCaseOf(t, "internal.notifications.read-all.json", "mark all as read")
	asJSON.PostJSON("/admin/_alfakit/notifications/read-all", map[string]any{}).AssertOK().AssertExactJSON(readAll.Response.Body)
	client.Get("/admin/posts").AssertProp("alfakit.databaseNotifications.unreadCount", float64(0))

	destroy := endpointCaseOf(t, "internal.notifications.destroy-all.json", "delete all")
	asJSON.DeleteJSON("/admin/_alfakit/notifications").AssertOK().AssertExactJSON(destroy.Response.Body)
	client.AssertDatabaseEmpty("notifications")
}

// jsonEqual compares two values as JSON.
func jsonEqual(a, b any) bool {
	var x, y any
	ra, _ := json.Marshal(a)
	rb, _ := json.Marshal(b)
	_ = json.Unmarshal(ra, &x)
	_ = json.Unmarshal(rb, &y)
	return reflect.DeepEqual(x, y)
}

// TestConstraintFailuresAreToasts: a save the database refuses (here a duplicate on a unique
// index added for the test) is a danger toast, not a 500: a replicate (its confirmation
// closes), the create page and the edit page (halted, the input kept). Nothing is written.
func TestConstraintFailuresAreToasts(t *testing.T) {
	client, _ := panel(t)
	if _, err := db.Exec(client.Context(), "create unique index posts_title_unique on posts (title)"); err != nil {
		t.Fatal(err)
	}
	const refused = "The record could not be processed."

	list := token(t, client, "/admin/posts")
	run(t, client, "/admin/posts", map[string]any{"token": list, "component": "table", "action": "replicate", "record": "2"}).
		AssertOK().AssertFlash("alfakitNotifications.0.title", refused).AssertFlash("alfakitNotifications.0.status", "danger").
		AssertFlash("alfakitAction.status", "cancelled")
	client.AssertDatabaseCount("posts", 12)

	create := token(t, client, "/admin/posts/create")
	visit(t, client.From("/admin/posts/create").WithoutRedirects(), actionsEndpoint, map[string]any{
		"token": create, "action": "create", "data": map[string]any{"title": "Post 3", "status": "draft"},
	}).AssertRedirect("/admin/posts/create")
	client.Get("/admin/posts/create").AssertFlash("alfakitNotifications.0.title", refused).AssertFlash("alfakitAction.status", "halted")
	client.AssertDatabaseCount("posts", 12)

	edit := token(t, client, "/admin/posts/1/edit")
	visit(t, client.From("/admin/posts/1/edit").WithoutRedirects(), actionsEndpoint, map[string]any{
		"token": edit, "action": "save", "data": map[string]any{"title": "Post 3", "status": "draft"},
	}).AssertRedirect("/admin/posts/1/edit")
	client.Get("/admin/posts/1/edit").AssertFlash("alfakitNotifications.0.title", refused)
	client.AssertDatabaseHas("posts", db.Values{"id": 1, "title": "Post 1"})
}

// TestTheEditPageOffersDelete: a resource without its own header actions gets Delete on its
// edit page (View too when it has a view page), as PHP's generated edit page; deleting from
// there goes back to the list.
func TestTheEditPageOffersDelete(t *testing.T) {
	client := articles(t)
	res := client.Get("/admin/articles/1/edit").AssertOK().
		AssertProp("page.headerActions.0.name", "delete").
		AssertPropMissing("page.headerActions.1")
	edit := res.Prop[string]("page.token")
	visit(t, client.From("/admin/articles/1/edit").WithoutRedirects(), actionsEndpoint, map[string]any{"token": edit, "action": "delete"}).
		AssertRedirect("/admin/articles")
	// Articles soft-delete: the record is in the trash.
	client.AssertDatabaseMissing("articles", db.Values{"id": 1, "deleted_at": nil})
}
