# AlfaKit on Laravel Go: proof of concept

A Laravel Go (0.2, beta) app that serves an AlfaKit panel. The server side is new Go code in
`alfakit/`; the browser side is the published `@alfakit/react` 0.2.12, unchanged. The same panel
was built on Laravel Rust in `~/Herd/alfakit-rust`, so the two can be compared directly.

## Run it

```bash
export PATH="$HOME/sdk/go1.27.4/bin:$PATH"
go run . migrate:fresh --seed     # SQLite in storage/database.sqlite
npm run build
go run . serve --host 127.0.0.1 --port 8100
```

Open http://127.0.0.1:8100/admin and sign in with the seeded local account, `admin@example.com` /
`password`.

## What works (checked in a browser)

The same as the Rust version: sign-in and sign-out, the panel shell, the Posts list with search,
sort, pagination and empty state, create and edit forms with field errors and toasts, delete with
its confirmation, and the encrypted context token (forged or missing: 400, another user's: 403,
old: 419).

## Where the code is

| File | What it does |
| --- | --- |
| `alfakit/alfakit.go` | The `Resource` interface and the `Panel` |
| `alfakit/schema.go` | Fields and columns: their schema JSON, defaults and validation |
| `alfakit/handlers.go` | Pages, the `_alfakit/actions` and `_alfakit/actions/modal` endpoints, rows |
| `alfakit/token.go` | The encrypted context token |
| `admin/admin.go` | The panel and the Posts resource |

## Go compared with Rust

- **Closer to Laravel PHP.** The query builder takes column names as strings (`OrderBy`, `WhereLike`,
  `WhereGroup`), validation errors go back with `web.InvalidErrors`, flash with `inertia.Flash`, and
  routes, middleware and auth read like Laravel. The Go version compiled and passed `go vet` on the
  first try.
- **Rows without a struct need plain `database/sql`.** `Get[map[string]any]` is not supported, so
  `rowsOf` compiles the query (`ToSQL`) and scans `*sql.Rows` column by column.
- **Same limits as Rust.** Laravel Go's typed validation (`r.Validate[T]`) does not fit forms
  described at runtime, and AlfaKit's PHP "any value may be a closure" style needs another shape.
- **Faster to work with.** Builds take seconds (Rust: minutes), and the code is shorter.

## Not done

Relationships, filters, bulk actions, file uploads, other field types, authorization policies,
translations, tenancy, plugins, a module of its own registered as a `laravel.Package`, tests.
