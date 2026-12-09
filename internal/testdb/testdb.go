// Package testdb gives each test its own database: a SQLite file by default, or a fresh
// scratch database on the server that ALFAKIT_TEST_DATABASE_URL names, so the same tests run
// against MySQL, MariaDB and PostgreSQL:
//
//	ALFAKIT_TEST_DATABASE_URL=mariadb://root@127.0.0.1:3306/ go test ./...
//	ALFAKIT_TEST_DATABASE_URL=postgres://postgres:secret@127.0.0.1:5432/postgres go test ./...
//
// The scratch databases are named alfakit_go_scratch_<pid>_<n> and dropped when the test ends.
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
)

// EnvURL is the variable that points the tests at a database server.
const EnvURL = "ALFAKIT_TEST_DATABASE_URL"

// Drivers are every driver the tests can open.
var Drivers = []db.Driver{sqlite.Driver, mysql.Driver, postgres.Driver}

var next atomic.Int64

// Server is the server URL from the environment, or "" for SQLite.
func Server() string { return strings.TrimSpace(os.Getenv(EnvURL)) }

// URL is a database URL for one test: sqliteURL (or a file in t.TempDir() when it is "")
// without a server, else a new scratch database on the server, dropped when the test ends.
func URL(t testing.TB, sqliteURL string) string {
	t.Helper()
	server := Server()
	if server == "" {
		if sqliteURL == "" {
			sqliteURL = "sqlite://" + filepath.Join(t.TempDir(), "test.sqlite")
		}
		return sqliteURL
	}
	u, err := url.Parse(server)
	if err != nil {
		t.Fatalf("%s: %v", EnvURL, err)
	}
	name := fmt.Sprintf("alfakit_go_scratch_%d_%d", os.Getpid(), next.Add(1))
	admin, err := db.Open(db.Config{URL: server}, Drivers...)
	if err != nil {
		t.Fatalf("%s: %v", EnvURL, err)
	}
	ctx := context.Background()
	quoted := admin.Dialect().Quote(name)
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

// Open opens a database for one test (see [URL]) and closes it when the test ends.
func Open(t testing.TB) *db.DB {
	t.Helper()
	conn, err := db.Open(db.Config{URL: URL(t, "")}, Drivers...)
	if err != nil {
		t.Fatal(err)
	}
	// Registered after URL's drop, so it runs first.
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}
