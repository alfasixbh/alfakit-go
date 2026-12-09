package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

// failWrites makes SQLite refuse to write a showcase item titled "boom", so a test can see
// what a failed database write leaves on the disks.
func failWrites(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	ctx := client.Context()
	var statements []string
	switch db.From(ctx).Dialect() {
	case db.MySQL, db.MariaDB:
		for _, event := range []string{"INSERT", "UPDATE"} {
			statements = append(statements, "CREATE TRIGGER showcase_boom_"+strings.ToLower(event)+" BEFORE "+event+" ON showcase_items FOR EACH ROW BEGIN IF NEW.title = 'boom' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'boom'; END IF; END")
		}
	case db.Postgres:
		statements = append(statements, "CREATE FUNCTION showcase_boom() RETURNS trigger AS $$ BEGIN IF NEW.title = 'boom' THEN RAISE EXCEPTION 'boom'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql",
			"CREATE TRIGGER showcase_boom BEFORE INSERT OR UPDATE ON showcase_items FOR EACH ROW EXECUTE FUNCTION showcase_boom()")
	default:
		for _, event := range []string{"INSERT", "UPDATE"} {
			statements = append(statements, "CREATE TRIGGER showcase_boom_"+strings.ToLower(event)+" BEFORE "+event+" ON showcase_items WHEN NEW.title = 'boom' BEGIN SELECT RAISE(ABORT, 'boom'); END")
		}
	}
	for _, sql := range statements {
		if _, err := db.Unprepared(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
}

func uploadKey(t *testing.T, client *laraveltest.Client, name string, content []byte) string {
	t.Helper()
	return upload(t, client, nil, name, content).AssertOK().JSON[map[string]any]()["key"].(string)
}

// temporaryPath is where an upload waits on the default disk.
func temporaryPath(key string) string { return "alfakit-tmp/" + strings.TrimPrefix(key, "tmp:") }

// TestUploadsMoveOnlyAfterTheRecordIsWritten: when the insert fails, the upload stays
// temporary (the form can be sent again) and nothing lands in the field's directory.
func TestUploadsMoveOnlyAfterTheRecordIsWritten(t *testing.T) {
	client := showcase(t)
	failWrites(t, client)
	create := token(t, client, "/admin/showcase-items/create")
	key := uploadKey(t, client, "pixel.png", pixel)
	name := strings.TrimPrefix(key, "tmp:")

	jsonClient(client).PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{
		"title": "boom", "status": "draft", "cover": []any{key},
	}}).AssertServerError()
	client.Disk("local").AssertExists(temporaryPath(key)).AssertExists(temporaryPath(key) + ".json")
	client.Disk("public").AssertMissing("covers/" + name)

	// Sent again with a title the database takes: the upload moves.
	jsonClient(client).PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{
		"title": "Fine", "status": "draft", "cover": []any{key},
	}}).AssertSuccessful()
	client.Disk("public").AssertExists("covers/" + name)
	client.Disk("local").AssertMissing(temporaryPath(key)).AssertMissing(temporaryPath(key) + ".json")
}

// TestReplacedFilesStayUntilTheUpdateSucceeds: an edit that replaces the cover keeps the old
// file when the update fails, and deletes it once an update succeeds.
func TestReplacedFilesStayUntilTheUpdateSucceeds(t *testing.T) {
	client := showcase(t)
	create := token(t, client, "/admin/showcase-items/create")
	first := uploadKey(t, client, "first.png", pixel)
	jsonClient(client).PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{
		"title": "Item", "status": "draft", "cover": []any{first},
	}}).AssertSuccessful()
	id, err := db.Table("showcase_items").Value[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	old := "covers/" + strings.TrimPrefix(first, "tmp:")
	client.Disk("public").AssertExists(old)

	failWrites(t, client)
	edit := token(t, client, "/admin/showcase-items/"+text(id)+"/edit")
	second := uploadKey(t, client, "second.png", pixel)
	replaced := "covers/" + strings.TrimPrefix(second, "tmp:")
	save := func(title string) *laraveltest.Client {
		jsonClient(client).PostJSON("/admin/_alfakit/actions", map[string]any{"token": edit, "action": "save", "data": map[string]any{
			"title": title, "status": "draft", "cover": []any{second},
		}})
		return client
	}

	save("boom")
	client.Disk("public").AssertExists(old).AssertMissing(replaced)
	client.Disk("local").AssertExists(temporaryPath(second))

	save("Renamed")
	client.Disk("public").AssertMissing(old).AssertExists(replaced)
	client.AssertDatabaseHas("showcase_items", db.Values{"title": "Renamed", "cover": replaced})
}

// TestEditorAttachmentsAreStoredOnSave: images inserted in the rich and Markdown editors move
// from the temporary directory to the public disk, and the saved content points at them;
// unknown keys lose their image.
func TestEditorAttachmentsAreStoredOnSave(t *testing.T) {
	client := showcase(t)
	create := token(t, client, "/admin/showcase-items/create")
	html := uploadKey(t, client, "inline.png", pixel)
	markdown := uploadKey(t, client, "markdown.png", pixel)

	jsonClient(client).PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{
		"title": "Images", "status": "draft",
		"body_html":     `<p>Look</p><img src="` + html + `" alt="pixel"><img src="tmp:NOPE.png">`,
		"body_markdown": "Look ![pixel](" + markdown + ") and ![gone](tmp:MISSING.png)",
	}}).AssertSuccessful()

	var row struct {
		HTML     string `db:"body_html"`
		Markdown string `db:"body_markdown"`
	}
	if err := db.Table("showcase_items").Select("body_html", "body_markdown").FirstInto(client.Context(), &row); err != nil {
		t.Fatal(err)
	}
	htmlName, markdownName := strings.TrimPrefix(html, "tmp:"), strings.TrimPrefix(markdown, "tmp:")
	// The disk's URL (absolute with APP_URL, as Laravel's public disk).
	if !strings.Contains(row.HTML, `/storage/`+htmlName+`" alt="pixel" />`) || strings.Contains(row.HTML, "tmp:") || strings.Count(row.HTML, "<img") != 1 {
		t.Errorf("body_html: %s", row.HTML)
	}
	if !strings.HasPrefix(row.Markdown, "Look ![pixel](") || !strings.HasSuffix(row.Markdown, "/storage/"+markdownName+") and ") {
		t.Errorf("body_markdown: %q", row.Markdown)
	}
	client.Disk("public").AssertExists(htmlName).AssertExists(markdownName)
	client.Disk("local").AssertMissing(temporaryPath(html)).AssertMissing(temporaryPath(markdown))
}

// TestEditorAttachmentsAreChecked: an editor accepts only raster images of its types and
// size, and only the user's own uploads (others' images are dropped on save).
func TestEditorAttachmentsAreChecked(t *testing.T) {
	client := showcase(t)
	create := token(t, client, "/admin/showcase-items/create")
	notes := uploadKey(t, client, "notes.txt", []byte("plain text"))

	res := jsonClient(client).PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{
		"title": "Notes", "status": "draft", "body_html": `<p><img src="` + notes + `"></p>`,
	}}).AssertUnprocessable()
	if got := text(res.JSON[map[string]any]()["errors"]); !strings.Contains(got, "body_html") {
		t.Errorf("errors: %s", got)
	}
	client.Disk("local").AssertExists(temporaryPath(notes))
}
