package feature_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	alfakit "github.com/alfasixbh/alfakit-go"

	"app/tests"
)

// arabicValidation is Laravel Lang's Arabic validation lines as AlfaKit embeds them, for the
// expected messages.
func arabicValidation(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../../lang/validation/ar.json")
	if err != nil {
		t.Fatal(err)
	}
	var lines map[string]string
	if err := json.Unmarshal(raw, &lines); err != nil {
		t.Fatal(err)
	}
	return lines
}

func arabicMessage(line string, pairs ...string) string {
	r := make([]string, 0, len(pairs)*2)
	for i := 0; i+1 < len(pairs); i += 2 {
		r = append(r, ":"+pairs[i], pairs[i+1])
	}
	return strings.NewReplacer(r...).Replace(line)
}

// TestValidationMessagesFollowTheLanguage submits invalid forms in Arabic: the messages
// are Laravel's Arabic ones (required, max, email, min) naming the fields by their
// translated labels, on the registration page and on a resource's create page.
func TestValidationMessagesFollowTheLanguage(t *testing.T) {
	ar := arabicValidation(t)
	tr := alfakit.NewTranslator("ar")
	client := tests.New(t).WithHeader("Accept-Language", "ar")
	register := token(t, client, "/admin/register")

	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": register, "action": "register",
		"data": map[string]any{"name": "", "email": "not-an-email", "password": "short", "password_confirmation": "short"},
	})
	client.Get("/admin/register").AssertOK().
		AssertProp("alfakit.localization.code", "ar").
		AssertProp("errors.name", arabicMessage(ar["required"], "attribute", tr.T("auth.register.name"))).
		AssertProp("errors.email", arabicMessage(ar["email"], "attribute", tr.T("auth.register.email"))).
		AssertProp("errors.password", arabicMessage(ar["min.string"], "attribute", tr.T("auth.register.password"), "min", "8"))

	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": register, "action": "register",
		"data": map[string]any{"name": strings.Repeat("a", 256), "email": "new@example.com", "password": "long-password", "password_confirmation": "long-password"},
	})
	client.Get("/admin/register").AssertOK().
		AssertProp("errors.name", arabicMessage(ar["max.string"], "attribute", tr.T("auth.register.name"), "max", "255"))

	// A resource form: the label is the developer's ("Title"), the sentence Arabic.
	admin, _ := panel(t)
	admin = admin.WithHeader("Accept-Language", "ar")
	create := token(t, admin, "/admin/posts/create")
	admin.WithHeader("Accept", "application/json").
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{"title": strings.Repeat("a", 121), "status": "nope"}}).
		AssertUnprocessable().
		AssertJSONPath("errors.title.0", arabicMessage(ar["max.string"], "attribute", "title", "max", "120")).
		AssertJSONPath("errors.status.0", arabicMessage(ar["in"], "attribute", "status"))
	admin.WithHeader("Accept", "application/json").
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": create, "action": "create", "data": map[string]any{}}).
		AssertUnprocessable().
		AssertJSONPath("errors.title.0", arabicMessage(ar["required"], "attribute", "title"))
}
