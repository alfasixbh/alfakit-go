package feature_test

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// The panel's configuration, authentication pages and languages through HTTP: the /admin
// panel signs in with AlfaKit's own pages, speaks English and Arabic and has a custom page.

// pagesFixture is a case of the PHP package's pages fixtures (testdata/fixtures/pages).
func pagesFixture(t *testing.T, file, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "fixtures", "pages", file))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []map[string]any `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.Cases {
		if c["name"] == name {
			body := c["response"].(map[string]any)["body"].(map[string]any)
			return stripOrigin(body["props"]).(map[string]any)
		}
	}
	t.Fatalf("%s has no case %q", file, name)
	return nil
}

// stripOrigin turns PHP's absolute URLs into the paths the Go panel sends.
func stripOrigin(value any) any {
	switch v := value.(type) {
	case string:
		return strings.ReplaceAll(v, "http://localhost", "")
	case []any:
		for i := range v {
			v[i] = stripOrigin(v[i])
		}
	case map[string]any:
		for key := range v {
			v[key] = stripOrigin(v[key])
		}
	}
	return value
}

// samePage compares a page prop with PHP's, without the token.
func samePage(t *testing.T, got, want map[string]any) {
	t.Helper()
	delete(got, "token")
	delete(want, "token")
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	var gn, wn any
	_ = json.Unmarshal(g, &gn)
	_ = json.Unmarshal(w, &wn)
	if !reflect.DeepEqual(gn, wn) {
		t.Errorf("page differs from PHP\n got: %s\nwant: %s", g, w)
	}
}

func signInWith(t *testing.T, client *laraveltest.Client, email, password string) string {
	t.Helper()
	login := token(t, client, "/admin/login")
	res := visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": login, "action": "authenticate", "data": map[string]any{"email": email, "password": password, "remember": false},
	})
	return res.Header.Get("Location")
}

func TestTheSignInPage(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User, func(u *models.User) { u.Name = "Ada Admin"; u.Password = mustHash(t, client, "password") })

	// A guest is sent to the panel's own sign-in page; the page is PHP's.
	client.WithoutRedirects().Get("/admin/posts").AssertRedirect("/admin/login")
	res := client.Get("/admin/login").AssertOK().
		AssertHeader("Content-Language", "en").
		AssertPropMissing("alfakit.user").
		AssertProp("alfakit.navigation", []any{}).
		AssertProp("alfakit.auth.register", "/admin/register").
		AssertProp("alfakit.auth.passwordReset", "/admin/password-reset/request")
	samePage(t, res.Prop[map[string]any]("page"), pagesFixture(t, "Login.json", "guest login page")["page"].(map[string]any))

	// Wrong password: the error is on the form.
	location := signInWith(t, client, user.Email, "wrong")
	if location != "" && !strings.HasSuffix(location, "/admin/login") {
		t.Errorf("wrong password went to %q", location)
	}
	client.Get("/admin/login").AssertProp("errors.email", "These credentials do not match our records.")

	// Signing in returns to the page the guest wanted.
	if location := signInWith(t, client, user.Email, "password"); !strings.HasSuffix(location, "/admin/posts") {
		t.Errorf("signed in to %q, want the intended /admin/posts", location)
	}
	client.Get("/admin").AssertOK().AssertProp("alfakit.user.name", "Ada Admin")

	// A signed-in user on the sign-in page goes to the panel.
	client.WithoutRedirects().Get("/admin/login").AssertRedirect("/admin")
}

func TestSignInIsThrottled(t *testing.T) {
	client := tests.New(t)
	for range 5 {
		signInWith(t, client, "nobody@example.com", "wrong")
	}
	signInWith(t, client, "nobody@example.com", "wrong")
	errors := client.Get("/admin/login").Prop[string]("errors.email")
	if !strings.HasPrefix(errors, "Too many login attempts. Please try again in ") {
		t.Errorf("sixth attempt: %q", errors)
	}
}

func mustHash(t *testing.T, client *laraveltest.Client, password string) string {
	t.Helper()
	hashed, err := hash.Make(client.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	return hashed
}

func TestRegistrationAndEmailVerification(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	client.Get("/admin/register").AssertOK()
	samePage(t, client.Get("/admin/register").Prop[map[string]any]("page"), pagesFixture(t, "Register.json", "guest registration page")["page"].(map[string]any))
	register := token(t, client, "/admin/register")

	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": register, "action": "register", "data": map[string]any{"name": "New", "email": "new@example.com", "password": "short", "password_confirmation": "short"},
	})
	client.Get("/admin/register").AssertProp("errors.password", "The password field must be at least 8 characters.")

	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": register, "action": "register", "data": map[string]any{"name": "New", "email": "new@example.com", "password": "long-password", "password_confirmation": "long-password"},
	}).AssertRedirect("/admin")
	client.AssertDatabaseHas("users", db.Values{"email": "new@example.com"})
	// Registering sends the verification link (PHP: the Registered event).
	if sent := emails.Queued[auth.VerificationEmail](); len(sent) != 1 || sent[0].Mailable.URL == "" {
		t.Fatalf("%d verification emails queued on registration", len(sent))
	}

	// The new user has not verified their email: the panel asks them to.
	client.WithoutRedirects().Get("/admin").AssertRedirect("/admin/email-verification/prompt")
	prompt := client.Get("/admin/email-verification/prompt").AssertOK()
	want := pagesFixture(t, "EmailVerificationPrompt.json", "unverified user: prompt")["page"].(map[string]any)
	want["subheading"] = "We sent a verification link to new@example.com. Click it to continue."
	samePage(t, prompt.Prop[map[string]any]("page"), want)

	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{"token": prompt.Prop[string]("page.token"), "action": "resend", "data": []any{}}).AssertFound()
	sent := emails.Queued[auth.VerificationEmail]()
	if len(sent) != 2 {
		t.Fatalf("%d verification emails queued after the resend, want 2", len(sent))
	}
	link, _ := url.Parse(sent[1].Mailable.URL)
	if !strings.HasPrefix(link.Path, "/admin/email-verification/verify/") {
		t.Fatalf("verification link %s", link)
	}
	client.WithoutRedirects().Get(link.RequestURI()).AssertRedirect("/admin")
	client.Get("/admin").AssertOK().AssertFlash("alfakitNotifications.0.title", "Your email address has been verified.")
}

func TestPasswordReset(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	user := client.Create(factories.User, func(u *models.User) { u.Email = "ada@example.com" })

	samePage(t, client.Get("/admin/password-reset/request").Prop[map[string]any]("page"),
		pagesFixture(t, "RequestPasswordReset.json", "guest request password reset page")["page"].(map[string]any))
	request := token(t, client, "/admin/password-reset/request")
	visit(t, client.From("/admin/password-reset/request").WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": request, "action": "request", "data": map[string]any{"email": user.Email},
	}).AssertRedirect("/admin/password-reset/request")
	client.Get("/admin/password-reset/request").AssertFlash("alfakitNotifications.0.title", "A password reset link has been sent, if an account exists for that email.")

	sent := emails.Queued[auth.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("%d reset emails queued", len(sent))
	}
	link, _ := url.Parse(sent[0].Mailable.URL)
	resetToken := strings.TrimPrefix(link.Path, "/admin/password-reset/reset/")
	if link.Query().Get("email") != user.Email || resetToken == link.Path {
		t.Fatalf("reset link %s", link)
	}

	page := client.Get(link.RequestURI()).AssertOK().
		AssertProp("page.content.0.state.token", resetToken).
		AssertProp("page.content.0.state.email", user.Email)
	samePage(t, client.Get("/admin/password-reset/reset?token=abc123&email=ada%40example.com").Prop[map[string]any]("page"),
		pagesFixture(t, "ResetPassword.json", "guest reset password page with token and email")["page"].(map[string]any))

	// A wrong token is an error on the form.
	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": page.Prop[string]("page.token"), "action": "reset",
		"data": map[string]any{"token": "wrong", "email": user.Email, "password": "new-password", "password_confirmation": "new-password"},
	})
	client.Get(link.RequestURI()).AssertProp("errors.email", "This password reset token is invalid.")

	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": page.Prop[string]("page.token"), "action": "reset",
		"data": map[string]any{"token": resetToken, "email": user.Email, "password": "new-password", "password_confirmation": "new-password"},
	}).AssertRedirect("/admin/login")
	if location := signInWith(t, client, user.Email, "new-password"); !strings.HasSuffix(location, "/admin") {
		t.Errorf("signing in with the new password went to %q", location)
	}
}

func TestTheProfilePage(t *testing.T) {
	client, user := panel(t)
	_, err := db.Table("users").Where("id", "=", user.ID).Update(client.Context(), db.Values{"password": mustHash(t, client, "password")})
	if err != nil {
		t.Fatal(err)
	}
	res := client.Get("/admin/profile").AssertOK().
		AssertProp("alfakit.userMenu.profileUrl", "/admin/profile").
		AssertProp("page.content.0.state.name", "Ada Admin")
	profile := res.Prop[string]("page.token")

	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": profile, "action": "save", "data": map[string]any{"name": "Ada Lovelace", "email": user.Email},
	}).AssertRedirect("/admin/profile")
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "name": "Ada Lovelace"})

	// A new password needs the current one.
	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": profile, "action": "save", "data": map[string]any{"name": "Ada Lovelace", "email": user.Email, "password": "new-password", "password_confirmation": "new-password", "current_password": "wrong"},
	})
	client.Get("/admin/profile").AssertProp("errors.current_password", "The password is incorrect.")
	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": profile, "action": "save", "data": map[string]any{"name": "Ada Lovelace", "email": user.Email, "password": "new-password", "password_confirmation": "new-password", "current_password": "password"},
	}).AssertRedirect("/admin/profile")
}

// TestChangingTheEmailAsksForVerification: a new email address must be verified again (PHP's
// EditProfile, for a MustVerifyEmail user): the user is unverified, the link is queued to the
// new address and the panel asks for it. Saving the same address keeps the user verified.
func TestChangingTheEmailAsksForVerification(t *testing.T) {
	// Signed in through the login page (ActingAs pins the user as it was, without reading it
	// again on later requests).
	client := tests.New(t)
	emails := mailtest.New(client)
	user := client.Create(factories.User, func(u *models.User) { u.Name = "Ada Admin"; u.Password = mustHash(t, client, "password") })
	if location := signInWith(t, client, user.Email, "password"); !strings.HasSuffix(location, "/admin") {
		t.Fatalf("signing in went to %q", location)
	}
	profile := token(t, client, "/admin/profile")

	// The same address: still verified, nothing sent.
	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": profile, "action": "save", "data": map[string]any{"name": "Ada Lovelace", "email": user.Email},
	}).AssertRedirect("/admin/profile")
	if sent := emails.Queued[auth.VerificationEmail](); len(sent) != 0 {
		t.Fatalf("%d verification emails queued without an email change", len(sent))
	}
	client.WithoutRedirects().Get("/admin").AssertOK()

	// A new address (with the current password).
	visit(t, client.WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{
		"token": profile, "action": "save", "data": map[string]any{"name": "Ada Lovelace", "email": "ada@new.example.com", "current_password": "password"},
	}).AssertRedirect("/admin/profile")
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "email": "ada@new.example.com", "email_verified_at": nil})
	sent := emails.Queued[auth.VerificationEmail]()
	if len(sent) != 1 {
		t.Fatalf("%d verification emails queued after the email change, want 1", len(sent))
	}
	if to := sent[0].To; len(to) != 1 || to[0].Email != "ada@new.example.com" {
		t.Errorf("verification email sent to %+v", to)
	}
	client.WithoutRedirects().Get("/admin").AssertRedirect("/admin/email-verification/prompt")
	client.WithoutRedirects().Get("/admin/profile").AssertRedirect("/admin/email-verification/prompt")

	// The link is the new address's: it verifies the user (and goes back to the profile page
	// the prompt interrupted).
	link, _ := url.Parse(sent[0].Mailable.URL)
	client.WithoutRedirects().Get(link.RequestURI()).AssertRedirect("/admin/profile")
	client.AssertDatabaseMissing("users", db.Values{"id": user.ID, "email_verified_at": nil})
	client.WithoutRedirects().Get("/admin").AssertOK()
}

// TestGuestTokens checks who may use which token: a guest runs only the authentication
// pages' actions, and a signed-in user's token is refused to a guest.
func TestGuestTokens(t *testing.T) {
	client, _ := panel(t)
	list := token(t, client, "/admin/posts")

	guest := tests.New(t)
	login := token(t, guest, "/admin/login")
	guest.WithHeader("Accept", "application/json").
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": list, "action": "delete", "record": "1"}).AssertForbidden()
	guest.WithHeader("Accept", "application/json").
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": login, "action": "delete", "record": "1"}).AssertNotFound()
	guest.WithHeader("Accept", "application/json").Get("/admin/_alfakit/global-search?search=Post").AssertUnauthorized()
	// The login token belongs to the /admin panel only.
	guest.WithHeader("Accept", "application/json").
		PostJSON("/team/_alfakit/actions", map[string]any{"token": login, "action": "authenticate"}).AssertForbidden()
}

func TestSwitchingTheLanguage(t *testing.T) {
	client, _ := panel(t)
	client.Get("/admin").AssertOK().AssertProp("alfakit.localization.code", "en").
		AssertProp("alfakit.localization.switcher", true)

	// Unknown languages are refused as PHP refuses them.
	want := endpointCaseOf(t, "internal.locale.json", "unknown locale (JSON): 422")
	client.WithHeader("Accept", "application/json").PostJSON("/admin/_alfakit/locale", map[string]any{"locale": "xx"}).
		AssertUnprocessable().AssertJSONPath("errors.locale.0", want.Response.Body.(map[string]any)["errors"].(map[string]any)["locale"].([]any)[0])

	visit(t, client.From("/admin").WithoutRedirects(), "/admin/_alfakit/locale", map[string]any{"locale": "ar"}).AssertRedirect("/admin")
	res := client.Get("/admin").AssertOK().
		AssertHeader("Content-Language", "ar").
		AssertProp("alfakit.localization.code", "ar").
		AssertProp("alfakit.localization.direction", "rtl").
		AssertProp("page.title", "لوحة التحكم")
	if res.Prop[string]("alfakit.translations.search") == "Search" {
		t.Error("the renderer strings are not Arabic")
	}
	if !strings.Contains(res.Body, `<html lang="ar" dir="rtl">`) {
		t.Error("the root view is not right to left")
	}
	client.Get("/admin/posts/create").AssertProp("page.title", "إنشاء post")
}

func TestABrowserInArabicGetsArabic(t *testing.T) {
	client := tests.New(t)
	client.WithHeader("Accept-Language", "ar-BH,ar;q=0.9").Get("/admin/login").AssertOK().
		AssertProp("alfakit.localization.code", "ar").AssertHeader("Content-Language", "ar")
	client.WithHeader("Accept-Language", "fr-FR,fr;q=0.9").Get("/admin/login").AssertOK().
		AssertProp("alfakit.localization.code", "en")
}

func TestGlobalSearchAndTheCommandPalette(t *testing.T) {
	client, _ := panel(t)
	client.Get("/admin").AssertProp("alfakit.globalSearch.keyBindings", []any{"mod+k"})

	res := client.WithHeader("Accept", "application/json").Get("/admin/_alfakit/global-search?search=Post+1")
	res.AssertOK().AssertJSONPath("groups.0.label", "Posts").AssertJSONPath("groups.0.results.0.url", "/admin/posts/12/edit")
	titles := res.JSON[struct {
		Groups []struct {
			Results []struct {
				Title string `json:"title"`
			} `json:"results"`
		} `json:"groups"`
	}]()
	for _, result := range titles.Groups[0].Results {
		if !strings.HasPrefix(result.Title, "Post 1") {
			t.Errorf("search found %q", result.Title)
		}
	}
	// PHP: a blank search finds nothing.
	blank := endpointCaseOf(t, "internal.global-search.json", "blank search: {groups: []}")
	client.WithHeader("Accept", "application/json").Get("/admin/_alfakit/global-search?search=++").AssertOK().AssertExactJSON(blank.Response.Body)

	palette := endpointCaseOf(t, "internal.command-palette.json", "create links and recent records")
	want := stripOrigin(palette.Response.Body).(map[string]any)
	// The playground also has Drafts (the layout components), Articles (the tables) and the
	// Showcase (one of each form field), which the fixture's panel lacks.
	want["create"] = append(want["create"].([]any),
		map[string]any{"label": "New draft", "url": "/admin/drafts/create", "icon": "notebook-pen", "keywords": []any{"drafts"}},
		map[string]any{"label": "New article", "url": "/admin/articles/create", "icon": "newspaper", "keywords": []any{"articles"}},
		map[string]any{"label": "New showcase item", "url": "/admin/showcase-items/create", "icon": "layout-grid", "keywords": []any{"showcase-items"}})
	client.WithHeader("Accept", "application/json").Get("/admin/_alfakit/command-palette").AssertOK().AssertExactJSON(want)
	// The read-only panel offers no create links.
	client.WithHeader("Accept", "application/json").Get("/team/_alfakit/command-palette").AssertOK().
		AssertExactJSON(map[string]any{"create": []any{}, "recent": []any{}})
}

func TestTheDashboardAndACustomPage(t *testing.T) {
	client, _ := panel(t)
	// /admin's dashboard has widgets (widgets_test.go); /team keeps the default one.
	samePage(t, client.Get("/team").AssertOK().Prop[map[string]any]("page"),
		pagesFixture(t, "Dashboard.json", "default dashboard without widgets")["page"].(map[string]any))

	res := client.Get("/admin/reports").AssertOK().
		AssertProp("page.title", "Reports").
		AssertProp("page.subheading", "Monthly figures").
		AssertProp("page.headerActions.0.name", "refresh").
		AssertProp("page.content.0.components.0.schema.0.content", "Revenue is up 12%.").
		AssertProp("alfakit.navigationState.active", []any{"1.1"})
	if badges := res.Prop[map[string]any]("alfakit.navigationState.badges"); !reflect.DeepEqual(badges, map[string]any{"1.1": map[string]any{"badge": float64(3)}}) {
		t.Errorf("navigation badges %v", badges)
	}
	visit(t, client.From("/admin/reports").WithoutRedirects(), "/admin/_alfakit/actions", map[string]any{"token": res.Prop[string]("page.token"), "action": "refresh"}).
		AssertRedirect("/admin/reports")
	client.Get("/admin/reports").AssertFlash("alfakitNotifications.0.title", "Refreshed")
}

func TestOncePropsAndAppearance(t *testing.T) {
	client, _ := panel(t)
	res := client.WithCookie("alfakit_appearance", "dark").WithCookie("alfakit_sidebar_state", "false").Get("/admin").AssertOK().
		AssertProp("alfakitAppearance", "dark").AssertProp("alfakitSidebarOpen", false)
	if !strings.Contains(res.Body, `"alfakit.theme:`) || !strings.Contains(res.Body, `"onceProps"`) {
		t.Error("the theme is not a once prop")
	}
}

// TestRecentRecordsInTheCommandPalette: the records opened last (edit and view pages),
// newest first, each on the page it was opened on, as PHP's RecentRecords; a record that
// was deleted since drops out, and another user's list is their own.
func TestRecentRecordsInTheCommandPalette(t *testing.T) {
	client, _ := panel(t)
	client.Get("/admin/posts/3/edit").AssertOK()
	client.Get("/admin/posts/5").AssertOK()
	client.Get("/admin/posts/3/edit").AssertOK()
	client.Get("/admin/posts/7").AssertOK()
	if _, err := db.Table("posts").Where("id", "=", 7).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	type recent struct {
		Title string `json:"title"`
		URL   string `json:"url"`
		Group string `json:"group"`
	}
	got := client.WithHeader("Accept", "application/json").Get("/admin/_alfakit/command-palette").AssertOK().JSON[struct {
		Recent []recent `json:"recent"`
	}]().Recent
	want := []recent{{"Post 3", "/admin/posts/3/edit", "Post"}, {"Post 5", "/admin/posts/5", "Post"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("recent records %+v, want %+v", got, want)
	}
	other := client.Create(factories.User, func(u *models.User) { u.Name = "Cy" })
	client.ActingAs(&other).WithHeader("Accept", "application/json").Get("/admin/_alfakit/command-palette").AssertOK().AssertJSONPath("recent", []any{})
}
