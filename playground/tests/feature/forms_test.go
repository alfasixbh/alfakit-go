package feature_test

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// pixel is a 1×1 PNG (68 bytes), the upload fixtures' file.
var pixel, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=")

// showcase signs in a user with fake disks and the showcase's categories.
func showcase(t *testing.T) *laraveltest.Client {
	client := tests.New(t, laraveltest.FakeDisk("local", "public"))
	user := client.Create(factories.User, func(u *models.User) { u.Name = "Ada Admin" })
	for _, name := range []string{"News", "Newsletter", "Other"} {
		now := time.Now().UTC()
		if err := db.Table("categories").Insert(client.Context(), db.Values{"name": name, "created_at": now, "updated_at": now}); err != nil {
			t.Fatal(err)
		}
	}
	return client.ActingAs(&user)
}

func jsonClient(client *laraveltest.Client) *laraveltest.Client {
	return client.WithHeader("Accept", "application/json").WithHeader("X-Requested-With", "XMLHttpRequest")
}

func upload(t *testing.T, client *laraveltest.Client, fields url.Values, name string, content []byte) *webtest.Response {
	t.Helper()
	return jsonClient(client).Upload("/admin/_alfakit/uploads", fields, webtest.File{Field: "file", Name: name, Content: content})
}

func TestShowcaseCreatePageHasEveryField(t *testing.T) {
	client := showcase(t)
	res := client.Get("/admin/showcase-items/create").AssertOK()
	seen := map[string]bool{}
	var walk func(components []any)
	walk = func(components []any) {
		for _, c := range components {
			m := c.(map[string]any)
			seen[m["type"].(string)] = true
			if children, ok := m["schema"].([]any); ok {
				walk(children)
			}
		}
	}
	walk(res.Prop[[]any]("page.content.0.components"))
	for _, kind := range []string{"TextInput", "Textarea", "Hidden", "Select", "CheckboxList", "Radio", "ToggleButtons", "Toggle", "Checkbox",
		"DatePicker", "TimePicker", "ColorPicker", "OneTimeCodeInput", "MoneyInput", "Slider", "IconPicker", "TagsInput", "KeyValue",
		"CodeEditor", "RichEditor", "MarkdownEditor", "FileUpload", "Repeater", "Builder"} {
		if !seen[kind] {
			t.Errorf("no %s on the create page", kind)
		}
	}
	// The cover's upload policy is sealed for this user.
	if !strings.Contains(string(mustJSON(t, res.Prop[any]("page.content.0.components"))), `"uploadPolicy":"ey`) {
		t.Error("no sealed upload policy")
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestShowcaseSavesJSONColumnsAndUploads creates an item through the action endpoint and
// reads the row back with SQL: lists and maps are JSON text, uploads moved to their disk;
// the edit page decodes them again.
func TestShowcaseSavesJSONColumnsAndUploads(t *testing.T) {
	client := showcase(t)
	create := token(t, client, "/admin/showcase-items/create")
	key := upload(t, client, nil, "pixel.png", pixel).AssertOK().JSON[map[string]any]()["key"].(string)
	if !strings.HasPrefix(key, "tmp:") || !strings.HasSuffix(key, ".png") {
		t.Fatalf("key %q", key)
	}

	data := map[string]any{
		"title": "Hello World", "slug": "hello-world", "status": "draft", "token": "showcase",
		"tags": []any{"php", "go"}, "keywords": []any{"alpha"}, "meta": map[string]any{"seo": "yes"},
		"translations": map[string]any{"en": "Hello", "ar": ""},
		"items":        []any{map[string]any{"name": "Pen", "qty": "2"}},
		"blocks":       []any{map[string]any{"type": "heading", "data": map[string]any{"text": "Intro"}}},
		"body_html":    `<p onclick="x()">Hi<script>alert(1)</script></p>`,
		"cover":        []any{key}, "category_id": "2", "amount_cents": "12.34",
	}
	jsonClient(client).PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": data}).AssertSuccessful()

	row := map[string]any{}
	for _, column := range []string{"id", "tags", "keywords", "meta", "translations", "items", "blocks", "body_html", "token", "cover"} {
		value, err := db.Table("showcase_items").Value[*string](client.Context(), column)
		if err != nil {
			t.Fatal(column, err)
		}
		if value != nil {
			row[column] = *value
		}
	}
	for column, want := range map[string]string{
		"tags": `["php","go"]`, "keywords": `["alpha"]`, "meta": `{"seo":"yes"}`, "translations": `{"en":"Hello"}`,
		"items": `[{"name":"Pen","qty":2}]`, "body_html": `<p>Hi</p>`, "token": "showcase",
	} {
		if got := text(row[column]); got != want {
			t.Errorf("%s: got %s, want %s", column, got, want)
		}
	}
	if !strings.Contains(text(row["blocks"]), `"text":"Intro"`) {
		t.Errorf("blocks: %s", text(row["blocks"]))
	}
	cover := text(row["cover"])
	if !strings.HasPrefix(cover, "covers/") {
		t.Fatalf("cover: %q", cover)
	}
	client.Disk("public").AssertExists(cover)

	edit := client.Get("/admin/showcase-items/" + text(row["id"]) + "/edit").AssertOK()
	state := edit.Prop[map[string]any]("page.content.0.state")
	if got := string(mustJSON(t, state["tags"])); got != `["php","go"]` {
		t.Errorf("tags state: %s", got)
	}
	if got := string(mustJSON(t, state["meta"])); got != `{"seo":"yes"}` {
		t.Errorf("meta state: %s", got)
	}
	if got := string(mustJSON(t, state["cover"])); got != `["`+cover+`"]` {
		t.Errorf("cover state: %s", got)
	}
}

func text(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	case nil:
		return ""
	}
	raw, _ := json.Marshal(value)
	return string(raw)
}

func TestShowcaseRequiresAPublishDateOncePublished(t *testing.T) {
	client := showcase(t)
	create := token(t, client, "/admin/showcase-items/create")
	jsonClient(client).PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{"title": "X", "status": "published"}}).
		AssertUnprocessable()
}

func TestSchemaRefreshRunsAfterStateUpdated(t *testing.T) {
	client := showcase(t)
	create := token(t, client, "/admin/showcase-items/create")
	res := jsonClient(client).PostJSON("/admin/_alfakit/schema/refresh", map[string]any{
		"token": create, "component": "form", "path": "title", "old": nil,
		"state": map[string]any{"title": "Hello World", "slug": nil, "status": "published"},
	}).AssertOK().JSON[map[string]any]()
	state := res["state"].(map[string]any)
	if state["slug"] != "hello-world" {
		t.Errorf("slug: %v", state["slug"])
	}
	// The status made the publish date visible.
	if !strings.Contains(string(mustJSON(t, res["components"])), `"statePath":"published_at"`) {
		t.Error("published_at is not shown")
	}
	assertMessage(t, jsonClient(client).PostJSON("/admin/_alfakit/schema/refresh", map[string]any{"token": create, "component": "nope", "state": map[string]any{}}).
		AssertNotFound(), "Schema [nope] not found.")
	jsonClient(client).PostJSON("/admin/_alfakit/schema/refresh", map[string]any{"token": "garbage", "component": "form"}).AssertBadRequest()
}

func TestSchemaOptions(t *testing.T) {
	client := showcase(t)
	create := token(t, client, "/admin/showcase-items/create")
	base := "/admin/_alfakit/schema/options?token=" + url.QueryEscape(create) + "&component=form"

	options := jsonClient(client).Get(base + "&path=category_id&search=News").AssertOK().JSON[map[string]any]()
	if got := string(mustJSON(t, options)); got != `{"options":[{"label":"News","value":"1"},{"label":"Newsletter","value":"2"}]}` {
		t.Errorf("options: %s", got)
	}
	// LIKE wildcards and the escape character in the search are text.
	for _, search := range []string{"%25", "_", "%5C", "!", "News%25"} {
		if got := string(mustJSON(t, jsonClient(client).Get(base + "&path=category_id&search=" + search).AssertOK().JSON[map[string]any]())); got != `{"options":[]}` {
			t.Errorf("options for %s: %s", search, got)
		}
	}
	labels := jsonClient(client).Get(base + "&path=category_id&values%5B0%5D=2").AssertOK().JSON[map[string]any]()
	if got := string(mustJSON(t, labels)); got != `{"labels":{"2":"Newsletter"}}` {
		t.Errorf("labels: %s", got)
	}
	icons := jsonClient(client).Get(base + "&path=icon&search=arrow&page=1").AssertOK().JSON[map[string]any]()
	if _, ok := icons["icons"]; !ok {
		t.Errorf("icon picker: %v", icons)
	}
	assertMessage(t, jsonClient(client).Get(base+"&path=title&search=x").AssertNotFound(), "Select field not found.")
}

func TestUploadPolicies(t *testing.T) {
	client := showcase(t)
	// The create page seals the attachments field's policy: PDF and text only.
	page := client.Get("/admin/showcase-items/create").AssertOK()
	var policy string
	for _, section := range page.Prop[[]map[string]any]("page.content.0.components") {
		for _, field := range section["schema"].([]any) {
			if m := field.(map[string]any); m["statePath"] == "attachments" {
				policy, _ = m["uploadPolicy"].(string)
			}
		}
	}
	if policy == "" {
		t.Fatal("no policy for attachments")
	}
	assertMessage(t, upload(t, client, url.Values{"policy": {policy}}, "pixel.png", pixel).AssertUnprocessable(), "This file type is not allowed.")
	upload(t, client, url.Values{"policy": {policy}}, "notes.txt", []byte("hello")).AssertOK()
	// HTML is never stored, even without a policy.
	assertMessage(t, upload(t, client, nil, "x.html", []byte("<html><script>alert(1)</script></html>")).AssertUnprocessable(), "This file type is not allowed.")
	// No file; a malformed key; a guest.
	assertMessage(t, jsonClient(client).Upload("/admin/_alfakit/uploads", nil).AssertUnprocessable(), "The file field is required.")
	jsonClient(client).DeleteJSON("/admin/_alfakit/uploads", map[string]any{"key": "../etc/passwd"}).AssertBadRequest()
	jsonClient(tests.New(t)).Upload("/admin/_alfakit/uploads", nil, webtest.File{Field: "file", Name: "pixel.png", Content: pixel}).AssertUnauthorized()

	// Deleting a temporary upload removes it and its metadata.
	key := upload(t, client, nil, "pixel.png", pixel).AssertOK().JSON[map[string]any]()["key"].(string)
	name := strings.TrimPrefix(key, "tmp:")
	client.Disk("local").AssertExists("alfakit-tmp/" + name).AssertExists("alfakit-tmp/" + name + ".json")
	jsonClient(client).DeleteJSON("/admin/_alfakit/uploads", map[string]any{"key": key}).AssertOK()
	client.Disk("local").AssertMissing("alfakit-tmp/" + name).AssertMissing("alfakit-tmp/" + name + ".json")
}

// TestPagesBuildTheFormForTheirState checks that conditions see the page's own state: a
// published item's edit page shows the publish date.
func TestPagesBuildTheFormForTheirState(t *testing.T) {
	client := showcase(t)
	now := time.Now().UTC()
	if err := db.Table("showcase_items").Insert(client.Context(), db.Values{"title": "Out", "status": "published", "published_at": "2026-02-03 10:30:00", "created_at": now, "updated_at": now}); err != nil {
		t.Fatal(err)
	}
	page := client.Get("/admin/showcase-items/1/edit").AssertOK()
	if !strings.Contains(string(mustJSON(t, page.Prop[any]("page.content.0.components"))), `"statePath":"published_at"`) {
		t.Error("published_at is hidden on a published item's edit page")
	}
	create := client.Get("/admin/showcase-items/create").AssertOK()
	if strings.Contains(string(mustJSON(t, create.Prop[any]("page.content.0.components"))), `"statePath":"published_at"`) {
		t.Error("published_at is shown on the create page")
	}
}

func assertMessage(t *testing.T, res *webtest.Response, want string) {
	t.Helper()
	if got := res.JSON[map[string]any]()["message"]; got != want {
		t.Errorf("message: got %v, want %q", got, want)
	}
}

// TestUploadsWithoutAPolicyMeetTheFieldsLimits uploads a text file without the cover's
// policy and submits its key as the cover (an image field): the form refuses it and nothing
// reaches the public disk.
func TestUploadsWithoutAPolicyMeetTheFieldsLimits(t *testing.T) {
	client := showcase(t)
	create := token(t, client, "/admin/showcase-items/create")
	key := upload(t, client, nil, "notes.txt", []byte("hello")).AssertOK().JSON[map[string]any]()["key"].(string)
	res := jsonClient(client).PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{"title": "X", "cover": []any{key}}}).
		AssertUnprocessable().JSON[map[string]any]()
	if got := string(mustJSON(t, res["errors"])); got != `{"cover":["This file type is not allowed."]}` {
		t.Errorf("errors: %s", got)
	}
	for file, err := range client.Disk("public").AllFiles(client.Context(), "") {
		if err != nil {
			t.Fatal(err)
		}
		t.Errorf("public disk has %s", file)
	}
}
