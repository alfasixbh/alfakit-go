package feature_test

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"app/database/factories"
)

// endpointCase is a case of the PHP package's endpoint fixtures
// (../testdata/fixtures/endpoints at the module root).
type endpointCase struct {
	Response struct {
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
		Body    any               `json:"body"`
		Flash   map[string]any    `json:"flash"`
	} `json:"response"`
}

func endpointCases(t *testing.T, file string) map[string]endpointCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "fixtures", "endpoints", file))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name string `json:"name"`
			endpointCase
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	cases := map[string]endpointCase{}
	for _, c := range fixture.Cases {
		cases[c.Name] = c.endpointCase
	}
	return cases
}

func endpointCaseOf(t *testing.T, file, name string) endpointCase {
	t.Helper()
	c, ok := endpointCases(t, file)[name]
	if !ok {
		t.Fatalf("%s has no case %q", file, name)
	}
	return c
}

// TestTokenRefusalsMatchPHP answers bad tokens with the PHP package's statuses and messages.
func TestTokenRefusalsMatchPHP(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")
	team := token(t, client, "/team/posts")
	asJSON := client.WithHeader("Accept", "application/json")
	status := func(name string) int { return endpointCaseOf(t, "context.json", name).Response.Status }

	asJSON.PostJSON("/admin/_alfakit/actions", map[string]any{"action": "ping"}).AssertStatus(status("missing token: 400"))
	asJSON.PostJSON("/admin/_alfakit/actions", map[string]any{"token": "garbage", "action": "ping"}).AssertStatus(status("garbage token: 400"))
	visit(t, client, "/admin/_alfakit/actions", map[string]any{"token": "x", "action": "ping"}).AssertStatus(status("garbage token, Inertia request: 400"))
	asJSON.PostJSON("/admin/_alfakit/actions", map[string]any{"token": team, "action": "delete", "record": "1"}).AssertStatus(status("token of another panel: 403"))

	other := client.Create(factories.User)
	client.ActingAs(&other).WithHeader("Accept", "application/json").
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "action": "delete", "record": "1"}).
		AssertStatus(status("token issued to another user: 403"))

	expired := endpointCaseOf(t, "context.json", "expired (issued_at + token_lifetime minutes < now): 419")
	client.Travel(25*time.Hour).WithHeader("Accept", "application/json").
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "action": "delete", "record": "1"}).
		AssertStatus(expired.Response.Status).
		AssertJSONPath("message", expired.Response.Body.(map[string]any)["message"])
}

// TestDeleteModalMatchesPHP compares the delete confirmation with the PHP package's, for
// the record the playground shows (PHP's fixture record is titled "Post 1", key 1).
func TestDeleteModalMatchesPHP(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")
	want := endpointCaseOf(t, "internal.actions.modal.json", "record action modal (delete) on the resource table").Response.Body.(map[string]any)

	client.WithHeader("Accept", "application/json").
		Get("/admin/_alfakit/actions/modal?" + url.Values{"token": {list}, "component": {"table"}, "action": {"delete"}, "record": {"1"}}.Encode()).
		AssertOK().
		AssertJSON(want)
}

// TestCreateValidationMatchesPHP: an invalid create goes back to the form with the errors.
func TestCreateValidationMatchesPHP(t *testing.T) {
	client, _ := panel(t)
	want := endpointCaseOf(t, "internal.actions.execute.json", "create page form submit: validation error (Inertia)")
	create := token(t, client, "/admin/posts/create")

	location, _ := url.Parse(want.Response.Headers["Location"])
	visit(t, client.From("/admin/posts/create").WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": create, "action": "create", "data": map[string]any{"title": "", "status": "draft"},
	}).AssertStatus(want.Response.Status).AssertRedirect(location.Path)

	message := want.Response.Flash["errors"].(map[string]any)["default"].(map[string]any)["title"].([]any)[0]
	client.Get(location.Path).AssertProp("errors.title", message)
}
