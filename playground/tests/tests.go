package tests

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

// New is a client of the application for one test. Its database is a fresh in-memory SQLite
// database inside a transaction (RefreshDatabase), or, when ALFAKIT_TEST_DATABASE_URL names a
// MySQL, MariaDB or PostgreSQL server, a scratch database of its own, migrated for the test
// and dropped after it: keys then start at 1 in every test, which a rolled-back transaction
// would not give on those databases.
//
//	ALFAKIT_TEST_DATABASE_URL=mariadb://root@127.0.0.1:3306/ go test ./...
func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	env := map[string]string{
		"ALFAKIT_DEMO":         "false",
		"APP_ENV":              "testing",
		"APP_DEBUG":            "true",
		"BCRYPT_ROUNDS":        "4",
		"BROADCAST_CONNECTION": "discard",
		"CACHE_STORE":          "memory",
		"FEATURE_STORE":        "memory",
		"INERTIA_SSR":          "false",
		"MAIL_MAILER":          "log",
		"OTEL_SDK_DISABLED":    "true",
		"QUEUE_CONNECTION":     "sync",
		"SEARCH_ENGINE":        "database",
		"SESSION_DRIVER":       "memory",
		"SMS_SENDER":           "log",
		"WORKFLOW_STORE":       "memory",
	}

	if server := strings.TrimSpace(os.Getenv("ALFAKIT_TEST_DATABASE_URL")); server != "" {
		env["DATABASE_URL"] = scratchDatabase(t, server)
		client := laraveltest.New(t, bootstrap.Options(), append([]laraveltest.Option{laraveltest.Env(env)}, with...)...)
		client.Command("migrate").AssertSuccessful()
		return client
	}

	with = append([]laraveltest.Option{laraveltest.Env(env), laraveltest.RefreshDatabase}, with...)
	return laraveltest.New(t, bootstrap.Options(), with...)
}

var scratchNumber atomic.Int64

// scratchDatabase creates alfakit_go_scratch_<pid>_<n> on the server and drops it when the
// test ends.
func scratchDatabase(t testing.TB, server string) string {
	t.Helper()
	u, err := url.Parse(server)
	if err != nil {
		t.Fatalf("ALFAKIT_TEST_DATABASE_URL: %v", err)
	}
	admin, err := db.Open(db.Config{URL: server}, mysql.Driver, postgres.Driver)
	if err != nil {
		t.Fatalf("ALFAKIT_TEST_DATABASE_URL: %v", err)
	}
	name := fmt.Sprintf("alfakit_go_scratch_%d_%d", os.Getpid(), scratchNumber.Add(1))
	quoted := admin.Dialect().Quote(name)
	ctx := context.Background()
	if _, err := admin.Exec(ctx, "drop database if exists "+quoted); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "create database "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		statement := "drop database if exists " + quoted
		if admin.Dialect() == db.Postgres {
			statement += " with (force)"
		}
		if _, err := admin.Exec(ctx, statement); err != nil {
			t.Errorf("dropping %s: %v", name, err)
		}
		_ = admin.Close()
	})
	u.Path = "/" + name
	return u.String()
}
