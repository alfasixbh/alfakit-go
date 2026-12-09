# Porting AlfaKit to Laravel Go: working notes for contributors and agents

AlfaKit's server side (PHP, `~/Herd/alfakit/packages/alfakit`, read its `CLAUDE.md`) is being
ported to this module, `github.com/alfasixbh/alfakit-go`. The browser side is shared:
`@alfakit/react` (and Vue, Svelte) from npm render whatever JSON the server sends. **The PHP
package is the reference**: same JSON keys, same endpoints, same behaviour. The schema
contract's TypeScript types are in `~/Herd/alfakit/packages/core/src/schema`. A Rust port with
the same design lives in `~/Herd/alfakit-rust` (read its `PORTING.md`); this one mirrors it in
idiomatic Go.

## Layout

- The repository root is the module, one package `alfakit` (files by area):
  - core: `scope.go` (per-request context), `record.go`, `component.go` (`Component`, `Field`,
    generated keys), `field.go` (the shared field base), `validation.go` (Laravel Go's rules over
    a runtime struct), `labels.go`, `json.go` (omit-default helpers, column normalisation).
  - forms: `form.go`, `text_input.go`, `textarea.go`, `select.go`, `toggle.go`;
    layout: `section.go`, `grid.go`.
  - tables: `table.go`, `table_state.go`, `text_column.go` (also the `Column` interface);
    data: `source.go` (`DataSource`, `ListQuery`, `Constraint`), `table_source.go`.
  - actions: `action.go` (`Action`, `Modal`, every builder), `action_group.go` (`ActionItem`,
    `ActionGroup`, `ActionSchemas`, `FindAction` for `parent>child` paths), `action_context.go`
    (`ActionContext`, `ActionOwner`, `Relationship`), `action_run.go` (`ExecuteAction`:
    authorisation, password confirmation, rate limiting, validation, hooks, redirects,
    downloads, `ReplaceMountedAction`), `action_modal.go` (`ActionModal`), `action_text.go`
    (headlines, `SanitizeURL`, icon aliases, English strings), `actions_prebuilt.go`
    (Create/Edit/View/Delete/ForceDelete/Restore/Replicate, the bulk ones,
    Associate/Dissociate/Attach/Detach).
  - notifications: `notification.go` (`Notification`, the flash), `notification_action.go`,
    `notification_database.go` (the `notifications` table, the bell's endpoints).
  - panel and HTTP: `resource.go`, `panel.go`, `routes.go` (routes, the panel's Inertia and
    auth middleware), `pages.go` (list/create/edit), `endpoints.go` (`_alfakit/actions`,
    `_alfakit/actions/modal`, `_alfakit/actions/download/{id}`, logout), `query.go` (PHP's
    bracket query syntax), `token.go`.
- `*_test.go` at the root compare with the PHP fixtures in `testdata/fixtures/<area>/`
  (see `testdata/README.md`).
- `playground/`: a Laravel Go app using the module through a `replace` directive (SQLite,
  seeded `admin@example.com` / `password`). Panels `/admin` (Posts) and `/team` (read-only
  Posts). `playground/tests/feature/` test the pages and endpoints through HTTP and SQL;
  `playground/tests/browser/smoke.mjs` walks the panel in Chrome.

One package, not one per area: forms, tables and actions refer to each other (a section has
header actions, a table has row actions, an action has a form), which Go's packages cannot
do in a cycle.

## Toolchain (this Mac)

```bash
export PATH="$HOME/sdk/go1.27.4/bin:$PATH"     # never change shell profiles
go vet ./... && go test ./...                 # the module, at the repo root
cd playground && go vet ./... && go test ./...
go build -o app . && ./app migrate:fresh --seed && npm run build
./app serve --host 127.0.0.1 --port <yours>
node tests/browser/smoke.mjs http://127.0.0.1:<yours>
```

`gofmt -l .` must print nothing. Laravel Go's source and docs are in
`~/go/pkg/mod/go.laravel.com@v0.2.0` (`docs/*.md`): read them rather than guessing APIs.
Playwright comes from `~/Herd/alfakit/e2e` (read-only use).

## Design rules

- **Build per request.** `Resource.Form(s *Scope)` / `Table(s *Scope)` build the schema for
  the request's scope (operation, record, user, state, request). PHP closures that depend
  on these become plain code: `if s.Record != nil { rows = 10 }`. Store callbacks only for
  what runs per row or later (`FormatStateUsing`, `VisibleWhen`, `RecordURL`, action
  handlers), or for flags PHP evaluates per scope (`RequiredWhen(Condition)`).
- **No request state in shared definitions; no globals.** A panel is a value; its routes
  close over it. Several panels and any user model must keep working: `NewPanel[models.User]`
  reads the user with `r.User[U]()` and `*U` implements `HasPanelUser`.
- **Match the PHP JSON exactly** (key names, omitted defaults vs `null`, `[]` vs missing).
  Compare with the fixtures as parsed JSON (`assertJSON`). When a fixture and the TS types
  disagree, the fixture wins. Use the `put*` helpers in `json.go` for PHP's
  `Serializable::compact()` / `?: null`; return `[]T{}` (or `list(x)`) where PHP sends `[]`.
- **Only allowlisted names reach SQL.** Column names come from declared columns, fields and
  relationships; request text is only ever a bound value (`Table.Query` matches the sort
  column against sortable columns; search escapes LIKE wildcards with `!`).
- **Every UI string the server sends is English by default and translatable later**: keep
  them in one place per file; a `t("key", "English")` helper will come with i18n.
- **Validation is Laravel Go's.** Field rules are `alfakit.Rule{Name, Check}`: `Check` is a
  `go.laravel.com/validation` rule (`rule.Max(120)`), `Name` is how PHP's rules list writes it
  (`max:120`, compared with the fixtures' `validationRules`). `Validate` builds a struct type
  at runtime (one `any` field per state path, nested for dots) so `validation.Validator` runs
  and messages are Laravel's own.
- **Errors and flash.** Invalid forms answer `web.InvalidErrors(errors)`: Inertia visits are
  redirected back with the errors in the session, JSON requests get a 422. Toasts and the
  action result go through `inertia.Flash` (`notify` in `endpoints.go`).
- **Time** comes from `date.Now(ctx)` (tests travel with `client.Travel`).
- Every exported item gets a doc comment; no panics on request data.

### API shape and naming

- PHP `TextInput::make('title')->maxLength(120)` is `alfakit.NewTextInput("title").MaxLength(120)`:
  the type keeps the PHP class name, the constructor is `New<Class>`, builder methods keep
  the PHP names in Go case and return the receiver.
- When two PHP classes share a short name (schema `Grid` and the table layout `Grid`,
  `Split`, …), the schema/form one keeps the name and the other gets its area as a prefix
  (`TableGrid`, `TableSplit`). Interface methods that would clash with a builder method get
  `Is`/`To` (`IsSortable()` vs `Sortable()`, `ToSchema()` vs a layout's `Schema(...)`).
- A PHP closure option becomes a `…When(Condition)` or `…Using(func(*Scope) T)` variant next
  to the plain one (`Required()` / `RequiredWhen(...)`, `Options(...)` / `OptionsUsing(...)`).
- Optional resource features are small interfaces checked with a type assertion
  (`PluralLabeled`, `NavigationIconed`, `RecordTitled`, `Authorizer`…), so a resource only
  writes what it needs.

### Adding a field type

```go
type ColorPicker struct {
	fieldBase[*ColorPicker] // label, required, hidden, live, rules… return *ColorPicker
	format string
}

func NewColorPicker(name string) *ColorPicker {
	f := &ColorPicker{format: "hex"}
	f.fieldBase = newFieldBase(f, name)
	return f
}

func (f *ColorPicker) ComponentType() string { return "ColorPicker" }
func (f *ColorPicker) ToSchema(c *SchemaContext) Map { m := f.baseSchema("ColorPicker", c.Scope); …; return m }
func (f *ColorPicker) DefaultState(*Scope) any { return f.baseDefault(nil) }
func (f *ColorPicker) Hydrate(r *Record, _ *Scope) any { return r.Get(f.name) }
func (f *ColorPicker) Dehydrate(v any, s *Scope) (any, bool) { return v, f.keep(s) }
func (f *ColorPicker) Rules(s *Scope) FieldRules { return f.baseRules(s, NewRule("hex_color", rule.HexColor)) }
```

Layout components implement `Component` directly and serialise their children with
`Schemas(children, c.Scope, c.Key)` so generated keys (`section-0.grid-1`) match PHP's.
A field whose submitted value must change type before its rules run (a number typed as
text) implements `normalize(value any) any`.

Then add the fixture's cases to the table in the area's `*_fixtures_test.go`, and list the
cases you skip with the reason.

## Known divergences from the PHP JSON (to close as areas are ported)

- Form pages: the submit action has no `hasModal`, and there is no "Create & create
  another" action.
- URLs are relative (`/admin/posts`, PHP sends absolute ones); `page.class` is
  `<slug>/<page>` and the token payload is `{panel, resource, page, record, user,
  issued_at}` rather than PHP's page class and parameters (the token is opaque to clients).
- Tables: the page option `"all"`, filters, tabs, selection scope, cursor
  pagination and JSON-path columns (`meta.color`) are not ported.
- Relationship selects load every option, on the page and again when validating a submit.
- The panel prop (`alfakit`) has only what the renderers need for these pages (no global
  search, command palette, error notifications, slots, real translations).
- Actions: an unknown action's 404 message has no page class (`Action [x] could not be
  resolved for component [page].`; PHP adds `on [App\…\Page]`). Row and bulk actions need
  `component: "table"`, as in PHP.
- Rate limiting uses Laravel Go's token bucket, not PHP's fixed window: with more than one
  attempt a window the "wait N seconds" can differ.
- Downloads are kept in the cache under a random 40-hex id and served once from
  `_alfakit/actions/download/{id}?name=…`, not from PHP's signed URL.
- "Back" after an action follows the Referer only on the app's host (else the panel root);
  `SuccessRedirectURL` keeps external http(s) URLs as PHP does.
- Not ported: wizards in action modals, undo tokens, `databaseTransaction`, schema-component
  modal content, modal lifecycle hooks, gate ability strings, broadcast notifications,
  Export/Import/History/Impersonate/LocaleSwitcher actions; the Select-modal relation cases.
- Validation messages name nested items by their parent (`The selected tags is invalid.`),
  where PHP names the item path.

## Laravel Go notes (where it differs from Laravel Rust)

- Rows without a struct: `Query.Get[map[string]any]` is not supported, so `rowsOf` compiles
  the query (`ToSQL`) and scans `*sql.Rows` (`table_source.go`). The builder is immutable.
- `WhereLike` has no `ESCAPE` clause; search uses `WhereGroupOn` + `WhereRaw` with
  `conn.Dialect().Quote(column)` and `escape '!'`.
- Validation is struct-based; see "Validation is Laravel Go's" above.
- Two Inertia layers do not lose errors in Laravel Go (unlike Rust): with a second
  `inertia.Middleware` inside the application's, the next page still shows the errors and
  the inner layer's shared props win (`playground/tests/feature/inertia_layers_test.go`).
  The panel drops the application's layer anyway with `route.Without(inertia.Middleware{})`;
  its own middleware is a separate type (`panelInertia`) so `Without`, which matches by type,
  keeps it.
- `auth.Authenticate` redirects to the route named `login`; panels use their own
  `panelAuth` so each panel sends guests to its own sign-in URL.
- Inertia GET visits need `X-Inertia-Version`; feature tests read pages with full visits
  (the page is in the HTML) and post with `Accept: text/html` as Inertia's client does
  (`PostJSON` sets `Accept: application/json`, which gives 422s instead of redirects).

## Working in parallel

Each agent works in its own git worktree and branch of this repo:

```bash
cd ~/Herd/alfakit-go && git worktree add ../alfakit-go-<area> -b port/<area>
```

Stay inside your area's files. If you must touch a shared file (`component.go`, `field.go`,
`json.go`, `scope.go`, `panel.go`, `routes.go`, `pages.go`, `endpoints.go`), keep the change
small and say so in your report. Commit on your branch with author
`faizanakbar10 <faizanakbar10@users.noreply.github.com>` and no attribution lines. Never
push, never publish, never create GitHub repos. Use your own port for the playground server
(the main checkout uses 8100) and stop it when done. The PHP repo `~/Herd/alfakit` and the
Rust repo are read-only for you.
