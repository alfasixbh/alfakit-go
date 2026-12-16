// Package demo_test covers the public demo (ALFAKIT_DEMO=true). It is a package of its own:
// demo mode changes the panels for the whole process, which the other tests must not see.
package demo_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/demo"
)

// newDemo is the demo on a SQLite file of its own (demo:reset drops and migrates the tables,
// which the usual rolled-back test transaction would not allow), with fake disks.
func newDemo(t *testing.T, enabled bool) *laraveltest.Client {
	t.Helper()
	flag := "false"
	if enabled {
		flag = "true"
	}
	client := laraveltest.New(t, bootstrap.Options(),
		laraveltest.Env(map[string]string{
			"APP_ENV": "testing", "APP_DEBUG": "true", "ALFAKIT_DEMO": flag, "BCRYPT_ROUNDS": "4",
			"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "demo.sqlite"),
			"CACHE_STORE":  "memory", "SESSION_DRIVER": "database", "QUEUE_CONNECTION": "sync",
			"MAIL_MAILER": "log", "BROADCAST_CONNECTION": "discard", "OTEL_SDK_DISABLED": "true",
		}),
		laraveltest.FakeDisk("local", "public"),
	)
	return client
}

func reset(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	client.Command("demo:reset").AssertSuccessful().AssertErrorOutputContains("Demo reset.")
}

func TestDemoResetRebuildsTheDataAndEmptiesTheUploads(t *testing.T) {
	client := newDemo(t, true)
	reset(t, client)

	client.AssertDatabaseHas("users", db.Values{"email": demo.Email})
	client.AssertDatabaseCount("posts", 140)
	client.AssertDatabaseCount("articles", 64)
	client.AssertDatabaseCount("showcase_items", 12)
	ctx := client.Context()
	for table, least := range map[string]int{"comments": 100, "post_tag": 140, "notes": 30, "notifications": 3, "users": 8} {
		count, err := db.Table(table).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if count < least {
			t.Errorf("%s: %d rows, want at least %d", table, count, least)
		}
	}
	// Posts span the last year, so the dashboard and the tables have history to show.
	oldest, err := db.Table("posts").Min[time.Time](ctx, "created_at")
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(oldest) < 60*24*time.Hour {
		t.Errorf("the oldest post is from %s: the posts should span months", oldest)
	}

	// What visitors change, and the files they upload, is gone after the next reset.
	if _, err := db.Table("posts").Where("id", ">", 0).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"covers/a.png", "attachments/b.pdf", "EDITOR.png"} {
		if err := client.Disk("public").Put(ctx, path, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := client.Disk("local").Put(ctx, "alfakit-tmp/c.png", []byte("x")); err != nil {
		t.Fatal(err)
	}
	reset(t, client)
	client.AssertDatabaseCount("posts", 140)
	client.AssertDatabaseCount("users", 8)
	client.Disk("public").AssertMissing("covers/a.png").AssertMissing("attachments/b.pdf").AssertMissing("EDITOR.png")
	client.Disk("local").AssertMissing("alfakit-tmp/c.png")
	if _, err := os.Stat(demo.FlagPath(config.From(client.Context()))); !os.IsNotExist(err) {
		t.Errorf("the maintenance flag is left behind: %v", err)
	}
}

func TestTheDemoSignInAndSafeguards(t *testing.T) {
	client := newDemo(t, true)
	reset(t, client)

	login := client.Get("/admin/login").AssertOK()
	notice, _ := json.Marshal(login.Prop[any]("alfakit.slots"))
	if !strings.Contains(string(notice), demo.Email) || !strings.Contains(string(notice), "Try the demo") {
		t.Errorf("the sign-in page does not show the demo account: %s", notice)
	}
	page, _ := json.Marshal(login.Prop[any]("page"))
	if strings.Contains(string(page), "register") || strings.Contains(string(page), "hintUrl") {
		t.Errorf("the sign-in page links to registration or password reset: %s", page)
	}
	guest := client.WithoutRedirects()
	guest.Get("/admin/register").AssertNotFound()
	guest.Get("/admin/password-reset/request").AssertNotFound()
	guest.Get("/").AssertRedirect("/admin")

	token := login.Prop[string]("page.token")
	client.WithHeader("X-Inertia", "true").WithHeader("Accept", "text/html, application/xhtml+xml").WithoutRedirects().
		PostJSON("/admin/_alfakit/actions", map[string]any{"token": token, "action": "authenticate",
			"data": map[string]any{"email": demo.Email, "password": demo.Password, "remember": false}}).
		AssertRedirect("/admin")

	dashboard := client.Get("/admin").AssertOK()
	slots := dashboard.Prop[map[string]any]("alfakit.slots")
	if footer, _ := json.Marshal(slots["sidebar.footer"]); !strings.Contains(string(footer), "resets every hour") {
		t.Errorf("the sidebar does not show the next reset: %s", footer)
	}
	// Everyone shares the account: no profile page to change its email or password.
	if menu, _ := json.Marshal(dashboard.Prop[any]("alfakit.userMenu")); strings.Contains(string(menu), "profile") {
		t.Errorf("the user menu links to the profile page: %s", menu)
	}
	client.Get("/admin/posts").AssertOK()
	client.WithoutRedirects().Get("/admin/profile").AssertNotFound()

	// While a reset runs, every page but the health check is the maintenance page.
	flag := demo.FlagPath(config.From(client.Context()))
	if err := os.MkdirAll(filepath.Dir(flag), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(flag, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(flag) })
	client.Get("/admin/posts").AssertStatus(503).AssertSee("Back shortly")
	client.Get("/up").AssertOK()
}

func TestDemoResetRefusesOutsideTheDemo(t *testing.T) {
	client := newDemo(t, false)
	client.Command("demo:reset").AssertFailed().AssertErrorOutputContains("ALFAKIT_DEMO=true")
}

func TestMinutesUntilReset(t *testing.T) {
	for minute, want := range map[int]int{0: 60, 1: 59, 30: 30, 59: 1} {
		if got := demo.MinutesUntilReset(time.Date(2026, 12, 16, 10, minute, 0, 0, time.UTC)); got != want {
			t.Errorf("at :%02d: %d minutes, want %d", minute, got, want)
		}
	}
}
