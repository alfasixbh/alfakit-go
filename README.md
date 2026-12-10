# AlfaKit for Laravel Go

Admin panels for [Laravel Go](https://laravel.com), drawn by AlfaKit's React, Vue or Svelte renderer.

[![CI](https://github.com/alfasixbh/alfakit-go/actions/workflows/ci.yml/badge.svg)](https://github.com/alfasixbh/alfakit-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/alfasixbh/alfakit-go.svg)](https://pkg.go.dev/github.com/alfasixbh/alfakit-go)
[![MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE.md)
![Status: beta](https://img.shields.io/badge/status-beta-F47A22.svg)

> **Beta.** This is v0.2.3: React, Vue and Svelte, and SQLite, PostgreSQL, MySQL and MariaDB. The API can change between v0.x releases, and part
> of the PHP package is not ported yet (see [Feature status](#feature-status)). Laravel Go itself
> is pre-1.0. Try it, and please report what breaks.

## What it is

[AlfaKit](https://alfakit.dev) is an admin panel builder for Laravel by
[Alfa Six](https://alfasixbh.com). Its PHP package describes panels, resources, forms, tables,
actions and widgets and sends them to the browser as JSON (the **schema contract**); a thin
renderer package (`@alfakit/react`, `@alfakit/vue`, `@alfakit/svelte`) draws that JSON with
shadcn components through Inertia.

This module is the same server side for Laravel Go. You describe the panel in Go; the module
sends the same JSON as the PHP package, checked against golden fixtures exported from it, so the
unchanged `@alfakit/react`, `@alfakit/vue` or `@alfakit/svelte` draws it. Validation,
authorisation and queries stay in Go on the server. The PHP package is the reference: types keep its class names, constructors are
`New<Class>` and builder methods keep its names in Go case (`MaxLength`, `Searchable`,
`RecordActions`), so the PHP docs map one to one.

## Requirements

- Go 1.27 or newer
- Laravel Go 0.3 (`go.laravel.com v0.3.0`) and the Laravel installer with Laravel Go support
- Node and npm, for the frontend build
- SQLite, PostgreSQL, MySQL or MariaDB, as your application already uses (the tests run on
  SQLite, PostgreSQL 17, MySQL 8 and MariaDB 11). Register the driver your `DATABASE_URL`
  names in `bootstrap/app.go` (`sqlite.Driver`, `postgres.Driver` or `mysql.Driver`, which
  also opens `mariadb://` URLs). Table search ignores case on every database. SQLite stores
  JSON as text, so `--generate` sees a JSON column only on the other databases (a
  `KeyValue` there, a `Textarea` on SQLite).

## Install

```bash
laravel new my-app --go
cd my-app
go get github.com/alfasixbh/alfakit-go@v0.2.3
```

Register AlfaKit's commands in `bootstrap/app.go`:

```go
import alfakit "github.com/alfasixbh/alfakit-go"

return laravel.Options{
	Packages: []laravel.Package{alfakit.Package()},
	// Web, Migrations, … as before
}
```

Then run the installer:

```bash
laravel alfakit:install      # --renderer=react|vue|svelte --panel=<id> --path=<path> --brand=<name> --force --no-npm
```

It adds the renderer (`@alfakit/react` by default) and the stylesheet to the Vite build, writes
the panel's entry (`resources/js/alfakit/app.tsx`), stylesheet (`resources/css/alfakit.css`) and root view
(`resources/views/alfakit.html`), and writes the panel package `admin/admin.go`, routed from
`routes/web.go`:

```go
var Panel = alfakit.NewPanel[models.User]("admin").
	Brand("My App").
	RootView("alfakit").
	ErrorPage("Error").
	Login()
```

Your user type implements `alfakit.HasPanelUser`; the installer writes `models/panel_user.go`
for the starter's `User`. Running the installer again changes nothing.

### Vue or Svelte

Laravel Go's starter kit is React's (`laravel new --go` has no Vue or Svelte kit), but the
panels can be drawn by `@alfakit/vue` or `@alfakit/svelte`, beside the application's own React
pages:

```bash
laravel alfakit:install --renderer=vue       # or --renderer=svelte
```

For Vue it adds `@alfakit/vue`, `vue`, `@inertiajs/vue3` and `@vitejs/plugin-vue` (with `vue()`
in `vite.config.ts`); for Svelte `@alfakit/svelte`, `svelte`, `@inertiajs/svelte` and
`@sveltejs/vite-plugin-svelte` (with `svelte()`, and a `svelte.config.js` that preprocesses
TypeScript). The panel's entry is `resources/js/alfakit/app.ts`; the panels use
`resources/js/pages/Error.vue` (or `.svelte`) as their error page, which the installer writes
when the application has none. Without
`--renderer` the installer keeps the renderer already installed, else picks it from
`package.json` (`@inertiajs/vue3`, `@inertiajs/svelte`, else React). Switching an installed
panel to another renderer needs `--force`; the installer leaves the old renderer's entry for
you to delete with its Vite input. `alfakit:doctor` checks the chosen renderer's setup.

## Quick start

```bash
laravel migrate
laravel make:alfakit-user                              # prompts for name, email and password
laravel make:alfakit-resource Post --generate          # form and table read from the posts table
npm run build
laravel serve
```

Open `/admin/login` and sign in with the user you created. `laravel alfakit:doctor` checks the
setup and says how to fix what is missing.

### Generators

| Command | What it writes |
| --- | --- |
| `alfakit:install [--renderer=react\|vue\|svelte] [--panel=admin] [--path=] [--brand=] [--force] [--no-npm]` | The frontend setup for a renderer and a panel with its sign-in page |
| `make:alfakit-panel <id> [--path=] [--brand=] [--force]` | Another panel, with its own sign-in page |
| `make:alfakit-resource <Name> [--panel=admin] [--table=] [--generate] [--view] [--soft-deletes] [--nested=<Parent>] [--force]` | A resource, registered on the panel; `--generate` reads the table's columns |
| `make:alfakit-relation-manager <Resource> <relationship> [--table=] [--foreign-key=] [--panel=admin] [--force]` | A relation manager, added to the resource's `Relations()` |
| `make:alfakit-page <Name> [--panel=admin] [--force]` | A custom page, registered on the panel |
| `make:alfakit-widget <Name> [--panel=admin] [--force]` | A stats widget, on the panel's dashboard |
| `make:alfakit-user [--name=] [--email=] [--password=]` | A user who can sign in (the password can also come from `ALFAKIT_USER_PASSWORD`) |
| `alfakit:doctor [--strict]` | Checks the setup and says how to fix each failure |

`--generate` maps each column as the PHP generator does:

| Column | Form field | Table column | Filter |
| --- | --- | --- | --- |
| `…_id` with a table (foreign key or guessed) | `Select` `.Relationship(…).Searchable().Preload()` | `TextColumn("rel.title")` searchable, sortable | `SelectFilter` `.Relationship(…)` |
| boolean, `tinyint(1)`, `is_…`/`has_…` | `Toggle` | `IconColumn.Boolean()` | `TernaryFilter` |
| `json`, `jsonb` | `KeyValue` (source `CastJSON`) | not listed | |
| text named `body`, `content`, `…_html` | `RichEditor` | `TextColumn` tags stripped, `Limit(50)` | |
| other text | `Textarea` | `TextColumn.Limit(50)` | |
| `date` / `datetime`, `timestamp` / `time` | `DatePicker` / `DateTimePicker` / `TimePicker` | `Date()` / `DateTime()` / `Time()`, sortable | |
| integer / decimal | `TextInput.Integer()` / `.Numeric()` | `Numeric().Sortable()` | |
| `…email…` / `…_url`, `website` | `TextInput.Email()` / `.URL()` | searchable | |
| `…image…`, `avatar`, `photo`, `logo` | `FileUpload.Image()` | `ImageColumn` | |
| `…color…`, `…colour…` | `ColorPicker` | `ColorColumn` | |
| other strings | `TextInput.MaxLength(n)` | searchable (sortable for `name`, `title`, `email`, `slug`) | |

A resource in full:

```go
package admin

import alfakit "github.com/alfasixbh/alfakit-go"

var posts = alfakit.NewTableSource("posts")

type PostResource struct{}

func (PostResource) Slug() string               { return "posts" }
func (PostResource) ModelLabel() string         { return "Post" }
func (PostResource) PluralModelLabel() string   { return "Posts" }
func (PostResource) Source() alfakit.DataSource { return posts }

func (PostResource) Form(s *alfakit.Scope) *alfakit.Form {
	return alfakit.NewForm(
		alfakit.NewTextInput("title").Required().MaxLength(255),
		alfakit.NewSelect("status").Options(
			alfakit.Option{Value: "draft", Label: "Draft"},
			alfakit.Option{Value: "published", Label: "Published"},
		).Required(),
		alfakit.NewTextarea("body"),
	)
}

func (PostResource) Table(s *alfakit.Scope) *alfakit.Table {
	return alfakit.NewTable(
		alfakit.NewTextColumn("title").Searchable().Sortable(),
		alfakit.NewTextColumn("status").Badge(),
	).Paginated(10, 25, 50)
}
```

Register it with `Resource(PostResource{})` on the panel (the generator does this for you).

## Feature status

| Area | Status |
| --- | --- |
| Resources (list, create, edit, view, delete), authorisation, soft deletes, nested resources | Ported |
| Tables: columns, filters, search, sort, pagination, grouping, summaries, bulk actions, editable columns, reordering | Ported |
| Actions and modals, prebuilt record and bulk actions, notifications (toasts and the database bell) | Ported |
| Form fields (26 of 27 types, including repeaters, builders, uploads and rich editors), layout components, infolists | Ported; no MorphToSelect |
| Relation managers (has-many, belongs-to-many), widgets and the dashboard, custom pages | Ported |
| Panel configuration: themes, colours, fonts, navigation, user menu, several panels, global search, command palette | Ported |
| Authentication: sign-in, registration, email verification, password reset, profile | Ported |
| Languages and RTL: 13 language packs, switcher, currency and timezone | Ported; dates are English |
| Generators | Install, panel, resource, relation manager, page, widget, user, doctor |
| Renderers | React, Vue and Svelte (`--renderer`), each tested with the playground's browser walkthroughs and a fresh application |
| MFA, tenancy, import and export, plugins, clusters, real-time broadcasting, table tabs and saved views | Not yet |

The full list is on the [feature parity page](https://alfakit.dev/docs/go/parity).

### Differences from the PHP package

- Resources read and write through a `DataSource` (usually a `TableSource` over one table), not
  Eloquent models; relationships are declared on the source.
- Closures receive what they need as arguments (`*Scope`, `*Record`, `*StateUpdate`) instead of
  PHP's injected `$record`, `$get` and `$set`; schemas are built per request.
- Authorisation is a resource's `Can` per ability, not policies. Validation uses Laravel Go's
  rules; their messages are translated from Laravel Lang.
- The panel advertises only the internal endpoints it serves; deferred schemas, table totals,
  saved views, spreadsheet cells, page calls, undo, saved dashboard layouts, edit conflicts,
  chunked uploads and customisable shortcuts are not served yet, and the renderer hides them.
- Uploaded files and editor images move into place only after the record is written.
- Dates are formatted in English in every locale.

[`PORTING.md`](PORTING.md) lists every known divergence and what is not ported yet.

## Documentation

- [AlfaKit for Laravel Go](https://alfakit.dev/docs/go/introduction)
- [Installation](https://alfakit.dev/docs/go/installation), [resources](https://alfakit.dev/docs/go/resources), [forms](https://alfakit.dev/docs/go/forms), [tables](https://alfakit.dev/docs/go/tables), [generators](https://alfakit.dev/docs/go/generators), [feature parity](https://alfakit.dev/docs/go/parity)
- API reference on [pkg.go.dev](https://pkg.go.dev/github.com/alfasixbh/alfakit-go)
- The [PHP documentation](https://alfakit.dev/docs) for concepts the port shares

## Contributing

The repository is the module at the root and a Laravel Go application in `playground` that
uses it through a `replace` directive. [`PORTING.md`](PORTING.md) has the design rules and the
layout of the code. Before a pull request:

```bash
gofmt -l .                                   # prints nothing
go vet ./... && go test ./...
cd playground && go vet ./... && go test ./...
```

A change to the JSON the module sends must match the PHP package's: the golden fixtures in
`testdata/fixtures` are exported from it. The playground's browser walkthroughs
(`playground/tests/browser/*.mjs`, run for one renderer with `scripts/browser.sh
react|vue|svelte [port]`) and `scripts/fresh-app.sh [dir] [port] [renderer]`, which installs the
module into a fresh `laravel new --go` application and walks the panel in Chrome, need
Playwright.

## Security

Please report vulnerabilities privately; see [SECURITY.md](SECURITY.md).

## Licence

MIT. See [LICENSE.md](LICENSE.md).
