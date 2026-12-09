package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/database/seeders"
	"app/models"
	"app/tests"
)

// articles signs in a user and seeds the articles as the seeder does (odd ones by the
// user, even ones by Bob Writer, 5 and 10 without an author).
func articles(t *testing.T) *laraveltest.Client {
	client := tests.New(t)
	user := client.Create(factories.User, func(u *models.User) { u.Name = "Ada Admin" })
	if err := seeders.SeedArticles(client.Context()); err != nil {
		t.Fatal(err)
	}
	return client.ActingAs(&user)
}

// article reads one column of an article.
func article(t *testing.T, client *laraveltest.Client, id int, column string) any {
	t.Helper()
	// The query builder writes each database's placeholders ($1 on PostgreSQL).
	values, err := db.Table("articles").WhereEq("id", id).Pluck[any](client.Context(), column)
	if err != nil {
		t.Fatal(err)
	}
	if len(values) == 0 {
		return nil
	}
	switch value := values[0].(type) {
	case []byte:
		return string(value) // MySQL returns text as bytes
	case bool: // PostgreSQL's boolean; SQLite and MySQL store 0 and 1
		if value {
			return int64(1)
		}
		return int64(0)
	default:
		return value
	}
}

func TestArticleFiltersRunInSQL(t *testing.T) {
	client := articles(t)
	got := titles(t, client, "/admin/articles?perPage=25&sort=title&direction=asc&filters[author][value]=__empty")
	if fmt.Sprint(got) != "[Article 10 Article 5]" {
		t.Fatalf("articles without an author: %v", got)
	}
	got = titles(t, client, "/admin/articles?perPage=25&sort=title&direction=asc&filters[is_featured][value]=1&filters[status][values][]=draft")
	if fmt.Sprint(got) != "[Article 12]" {
		t.Fatalf("featured drafts: %v", got)
	}
	got = titles(t, client, "/admin/articles?perPage=25&sort=author.name&direction=desc&search=bob")
	if len(got) != 5 {
		t.Fatalf("search through the author: %v", got)
	}
	page := client.Get("/admin/articles?perPage=all").AssertOK()
	if n := len(page.Prop[[]any]("page.content.0.records")); n != 12 {
		t.Fatalf("perPage=all lists %d", n)
	}
}

func TestTheCellEndpoint(t *testing.T) {
	client := articles(t)
	list := token(t, client, "/admin/articles")
	cell := func(column string, record, state any) map[string]any {
		return map[string]any{"token": list, "component": "table", "record": record, "column": column, "state": state}
	}

	res := client.PostJSON("/admin/_alfakit/table/cell", cell("is_featured", "1", true)).AssertOK()
	if res.JSON[map[string]any]()["state"] != true || fmt.Sprint(article(t, client, 1, "is_featured")) != "1" {
		t.Fatalf("toggle: %v, stored %v", res.JSON[map[string]any](), article(t, client, 1, "is_featured"))
	}
	client.PostJSON("/admin/_alfakit/table/cell", cell("status", "1", "published")).AssertOK()
	if article(t, client, 1, "status") != "published" {
		t.Fatal("status not saved")
	}
	client.PostJSON("/admin/_alfakit/table/cell", cell("rating", "1", "7")).AssertOK()
	if fmt.Sprint(article(t, client, 1, "rating")) != "7" {
		t.Fatal("rating not saved")
	}

	invalid := client.PostJSON("/admin/_alfakit/table/cell", cell("status", "1", "deleted")).AssertUnprocessable()
	if got := invalid.JSON[map[string]any]()["message"]; got != "The selected status is invalid." {
		t.Fatalf("not an option: %v", got)
	}
	invalid = client.PostJSON("/admin/_alfakit/table/cell", cell("rating", "1", "99")).AssertUnprocessable()
	if got := invalid.JSON[map[string]any]()["message"]; got != "The rating field must not be greater than 10." {
		t.Fatalf("rules: %v", got)
	}
	client.PostJSON("/admin/_alfakit/table/cell", cell("status", "1", []any{"x"})).AssertUnprocessable()
	client.PostJSON("/admin/_alfakit/table/cell", cell("title", "1", "Renamed")).AssertNotFound()
	client.PostJSON("/admin/_alfakit/table/cell", cell("nope", "1", "x")).AssertNotFound()
	client.PostJSON("/admin/_alfakit/table/cell", cell("status", "999", "draft")).AssertNotFound()
	client.PostJSON("/admin/_alfakit/table/cell", cell("status", "1", "draft")).AssertOK()
}

func TestTheReorderEndpoint(t *testing.T) {
	client := articles(t)
	list := token(t, client, "/admin/articles")
	client.PostJSON("/admin/_alfakit/table/reorder", map[string]any{"token": list, "component": "table", "order": []any{"2", "1"}}).AssertOK()
	if fmt.Sprint(article(t, client, 1, "sort"), article(t, client, 2, "sort")) != "2 1" {
		t.Fatalf("positions: %v %v", article(t, client, 1, "sort"), article(t, client, 2, "sort"))
	}
	client.PostJSON("/admin/_alfakit/table/reorder", map[string]any{"token": list, "component": "table", "order": []any{"1", "999"}}).AssertNotFound()
	// Posts are not reorderable.
	posts := token(t, client, "/admin/posts")
	client.PostJSON("/admin/_alfakit/table/reorder", map[string]any{"token": posts, "component": "table", "order": []any{"1"}}).AssertNotFound()
}

func TestTheColumnsEndpointKeepsTheOrderInTheSession(t *testing.T) {
	client := articles(t)
	list := token(t, client, "/admin/articles")
	res := client.PostJSON("/admin/_alfakit/table/columns", map[string]any{"token": list, "component": "table", "columns": []any{"rating", "nope", "title", "rating"}}).AssertOK()
	if got := fmt.Sprint(res.JSON[map[string]any]()["columns"]); got != "[rating title]" {
		t.Fatalf("stored: %s", got)
	}
	columns := client.Get("/admin/articles").AssertOK().Prop[[]map[string]any]("page.content.0.columns")
	if columns[0]["name"] != "rating" || columns[1]["name"] != "title" {
		t.Fatalf("columns: %v", columns)
	}
}

func TestArticleBulkActions(t *testing.T) {
	client := articles(t)
	list := token(t, client, "/admin/articles")
	bulk := func(action string, extra map[string]any) map[string]any {
		body := map[string]any{"token": list, "component": "table", "action": action, "bulk": 1}
		for key, value := range extra {
			body[key] = value
		}
		return body
	}
	visit(t, client.From("/admin/articles").WithoutRedirects(), "/admin/_alfakit/actions", bulk("delete", map[string]any{"records": []any{"1", "2"}})).AssertFound()
	if article(t, client, 1, "deleted_at") == nil || article(t, client, 2, "deleted_at") == nil || article(t, client, 3, "deleted_at") != nil {
		t.Fatal("delete: wrong records")
	}
	got := titles(t, client, "/admin/articles?sort=title&direction=asc&filters[trashed][value]=0")
	if fmt.Sprint(got) != "[Article 1 Article 2]" {
		t.Fatalf("only trashed: %v", got)
	}
	visit(t, client.From("/admin/articles").WithoutRedirects(), "/admin/_alfakit/actions", bulk("restore", map[string]any{"records": []any{"1"}})).AssertFound()
	if article(t, client, 1, "deleted_at") != nil {
		t.Fatal("restore")
	}
	// Every record matching the filters of the table's query string.
	visit(t, client.From("/admin/articles").WithoutRedirects(), "/admin/_alfakit/actions",
		bulk("delete", map[string]any{"allRecords": 1, "tableQuery": "filters[status][values][0]=draft"})).AssertFound()
	if got := titles(t, client, "/admin/articles?perPage=25&filters[status][values][0]=draft"); len(got) != 0 {
		t.Fatalf("drafts left: %v", got)
	}
	client.PostJSON("/admin/_alfakit/actions", bulk("nope", map[string]any{"records": []any{"3"}})).AssertNotFound()
}
