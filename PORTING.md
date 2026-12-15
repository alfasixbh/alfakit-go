# Porting AlfaKit to Laravel Go: working notes for contributors and agents

AlfaKit's server side (PHP, `~/Herd/alfakit/packages/alfakit`, read its `CLAUDE.md`) is being
ported to this module, `github.com/alfasixbh/alfakit-go`. The browser side is shared:
`@alfakit/react`, `@alfakit/vue` and `@alfakit/svelte` from npm render whatever JSON the server
sends, and all three are tested with the module (the playground and a fresh app run for each). **The PHP
package is the reference**: same JSON keys, same endpoints, same behaviour. The schema
contract's TypeScript types are in `~/Herd/alfakit/packages/core/src/schema`. A Rust port with
the same design lives in `~/Herd/alfakit-rust` (read its `PORTING.md`); this one mirrors it in
idiomatic Go.

## Layout

- The repository root is the module, one package `alfakit` (files by area):
  - core: `scope.go` (per-request context), `record.go`, `component.go` (`Component`, `Field`,
    generated keys), `field.go` (the shared field base), `unique.go` (`Unique`), `validation.go` (Laravel Go's rules over
    a runtime struct), `labels.go`, `json.go` (omit-default helpers, column normalisation).
  - forms: `form.go`, `form_state.go` (`StateUpdate` for AfterStateUpdated), `text_input.go`,
    `textarea.go`, `select.go`, `options.go`, `option_lists.go` (the full currency/language/time-zone lists, `lang/options/lists.json`
    from `lang/options/generate.php`), `toggle.go`, `choices.go`, `pickers.go`,
    `scalar_fields.go`, `slider.go`, `collections.go`, `icon_picker.go`, `repeater.go`
    (Repeater, Builder, `TableColumn`, which RepeatableEntry shares), `hidden.go`,
    `file_upload.go`, `editors.go` (RichEditor, MarkdownEditor; `markdown.go` is goldmark),
    `modal_table_select.go`, `translatable.go`; endpoints `schema_endpoints.go`
    (`_alfakit/schema/refresh`, `/options`) and `uploads.go` (`_alfakit/uploads`);
    layout: `layout_base.go` (the shared `layoutBase[T]`), `section.go`, `grid.go`, `group.go`
    (Group, Fieldset, FusedGroup), `tabs.go`, `wizard.go`, `prime.go` (Flex, Split, Callout,
    Text, Html, EmptyState, Image, Icon, UnorderedList, Placeholder, SchemaActions, View,
    Embedded*), `slots.go` (content slots), `schema_endpoint.go` (`_alfakit/schema/validate`).
  - infolists: `entry.go` (the shared `entryBase[T]`), `text_entry.go`, `entries.go` (Icon,
    Image, Color, KeyValue, Code, View entries), `infolist.go` (`Infolist`, `Infolisted`,
    `RepeatableEntry`); the view page is in `pages.go`.
  - formatting: `format.go` (`Formatting`, on the Scope), `format_number.go`,
    `format_date.go`, `format_locale.go`, `format_text.go`, `html.go` (the one HTML sanitiser,
    `SanitizeHTML`, used by notifications, columns, entries, RichEditor and Markdown; URLs; CSS
    colours), `icons.go` (`ResolveIcon`: Heroicon and alias resolution), `lucide_icons.go`
    (IconPicker's Lucide list).
  - tables: `table.go` (options, `Load`, groups, summaries, reordering, selection),
    `table_state.go` and `query_string.go` (PHP `parse_str` over an ordered `QueryMap`;
    `query.go`'s `parseQuery` is its plain-map view), `table_persistence.go` (session state),
    `table_endpoints.go` (`_alfakit/table/cell`, `reorder`, `columns`), `column.go` (the
    `Column` interface and shared options), `text_column.go`, `icon_column.go`,
    `image_column.go`, `color_column.go`, `editable_columns.go` (toggle, checkbox, text
    input, select; `UpdateCell`), `summarizer.go`, `filters.go` (select, ternary, trashed,
    custom filters, indicators). Bulk actions are actions (`NewBulkAction`,
    `NewBulkActionGroup`, the prebuilt bulk actions); the table selects their records.
    data: `source.go` (`DataSource`, `ListQuery`, `Constraint`), `table_source.go`.
  - actions: `action.go` (`Action`, `Modal`, every builder), `action_group.go` (`ActionItem`,
    `ActionGroup`, `ActionSchemas`, `FindAction` for `parent>child` paths), `action_context.go`
    (`ActionContext`, `ActionOwner`, `Relationship`), `action_run.go` (`ExecuteAction`:
    authorisation, password confirmation, rate limiting, validation, hooks, redirects,
    downloads, `ReplaceMountedAction`), `redirect.go` (`SafeRedirect`: which success URLs
    are followed, and how), `action_modal.go` (`ActionModal`), `action_text.go`
    (headlines, the translation keys of action texts), `actions_prebuilt.go`
    (Create/Edit/View/Delete/ForceDelete/Restore/Replicate, the bulk ones,
    Associate/Dissociate/Attach/Detach).
  - notifications: `notification.go` (`Notification`, the flash), `notification_action.go`,
    `notification_database.go` (the `notifications` table, the bell's endpoints).
  - widgets: `widget.go` (`Widget`, grids, lazy loads and polls), `stats_overview_widget.go`,
    `chart_widget.go`, `table_widget.go`, `custom_widget.go`; `dashboard.go` (the dashboard
    page, its filters, list header/footer widgets).
  - relations: `related_source.go` (`TableSource.HasMany`/`BelongsToMany`, `RelatedSource`),
    `relation_manager.go` (managers on edit pages; their actions are the prebuilt ones with the
    manager as `ActionOwner`), `nested.go`
    (resources under a parent record).
  - panel and HTTP: `resource.go`, `panel.go` (every panel option and the shared `alfakit`
    prop), `routes.go` (routes, the panel's Inertia and auth middleware), `pages.go`
    (list/create/edit/view), `endpoints.go` (`_alfakit/actions`, `_alfakit/actions/modal`,
    `_alfakit/actions/download/{id}`, logout), `query.go` (PHP's bracket query syntax),
    `token.go`.
  - panel configuration: `theme.go` (themes, fonts, colours), `navigation.go` (items, groups,
    user menu items), `custom_page.go` (the `Page` interface and the Dashboard),
    `panel_pages.go` (their routes and header actions), `panel_endpoints.go` (language
    switch, global search, command palette).
  - authentication: `auth.go` (options and the login, registration, password reset, email
    verification and profile pages), `auth_endpoints.go` (their routes and form actions).
  - languages: `localization.go` (locales, direction, the switcher, resolving the request's
    locale), `i18n.go` (`Translator`, `T`, `Choice`, `Translate`), `translations.go` (the
    app's own strings, `Panel.Translations`; see "Translated labels"); `lang/*.json` are AlfaKit's PHP strings,
    regenerated with `ALFAKIT_PATH=~/Herd/alfakit php lang/generate.php`;
    `validation_messages.go` and `lang/validation/*.json` are Laravel's validation messages
    from Laravel Lang (see "Validation messages").
- `*_test.go` at the root compare with the PHP fixtures in `testdata/fixtures/<area>/`
  (see `testdata/README.md`).
- `playground/`: a Laravel Go app using the module through a `replace` directive (SQLite
  by default; `DATABASE_URL` may name PostgreSQL, MySQL or MariaDB, see "Databases"),
  seeded `admin@example.com` / `password`). Panels `/admin` (Posts, Drafts, Comments,
  Articles for the tables area, and Showcase, one of each form field, at `/admin/showcase-items`)
  and `/team` (read-only Posts). `playground/tests/feature/`
  test the pages and endpoints through HTTP and SQL; `playground/tests/browser/smoke.mjs`
  walks the panel in Chrome, `tables.mjs` the Articles table, `forms.mjs` the Showcase
  form, `layout.mjs`, `widgets.mjs` and `actions.mjs` their areas, and
  `playground/tests/browser/panel.mjs` the sign-in, registration, email verification,
  password reset, profile, languages, custom page and second panel (run it from
  `playground/`: it runs `./app queue:work --stop-when-empty` to send the emails). Run each
  browser script on a freshly seeded database.
- Renderers in the playground: one `npm run build` builds three entries,
  `resources/js/app.tsx` (React), `resources/js/vue/app.ts` and `resources/js/svelte/app.ts`
  (each with its own `Error` and `Welcome` pages and stylesheet), and the `ALFAKIT_RENDERER`
  environment variable (react, vue or svelte; a real environment variable, read before `.env`)
  picks the root view that loads one: `app.html`, `app-vue.html` or `app-svelte.html`
  (`resources.RootView`, used by the Inertia middleware and every panel).
  `scripts/browser.sh <renderer> [port] [script…]` builds, seeds, serves and runs the scripts
  for one renderer, and CI runs it for each. The scripts stay renderer-neutral: roles, labels
  and the `data-sonner-toast` hook, never one renderer's DOM.

- `package.go` and `internal/generators/`: the Artisan-style commands an application gets
  from `alfakit.Package()` (`alfakit:install`, `make:alfakit-panel`, `make:alfakit-resource`,
  `-page`, `-widget`, `-relation-manager`, `-user`, `alfakit:doctor`). Stubs are embedded
  `*.stub` templates (`[[ ]]` delimiters); Go sources are edited through `go/ast` and
  `go/format`, never by text, and every edit is idempotent. `generators_test.go` builds each
  command against `testdata/app` and compiles the result, for each renderer;
  `scripts/fresh-app.sh [dir] [port] [react|vue|svelte]` proves the whole flow on a fresh
  `laravel new --go` app (with `scripts/generated-app.mjs`).
- Renderers (`internal/generators/renderer.go`): `alfakit:install --renderer=react|vue|svelte`.
  Laravel Go has only a React starter kit (`laravel new --go --vue` is refused), so Vue and
  Svelte panels sit beside the application's React pages: the installer adds the framework,
  its Inertia adapter and Vite plugin (inserted into the starter's `lazyPlugins(() => [`), the
  entry `resources/js/alfakit/app.ts`, and for Svelte `svelte.config.js` with `vitePreprocess`
  (`@alfakit/svelte` ships TypeScript `.svelte` files). Without the flag the renderer is the
  installed one (the root view's entry), else `@alfakit/*` or the Inertia adapter in
  package.json, Vue and Svelte before React (the starter always has `@inertiajs/react`), else
  React; switching an installed renderer needs `--force`. `alfakit:doctor` checks the
  detected renderer's packages, entry, root view, Vite input and plugin.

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
cd .. && scripts/browser.sh vue <yours>        # every script against one renderer
```

`gofmt -l .` must print nothing. Laravel Go's source and docs are in
`~/go/pkg/mod/go.laravel.com@v0.3.0` (`docs/*.md`): read them rather than guessing APIs.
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
- **Every UI string the server sends is translated**: `s.T("group.key", "name", value)`
  (or `Translator.T`) with a key of PHP's `lang/en/*.php`, which `lang/generate.php` copies
  into `lang/<locale>.json`. Renderer strings go to the client as `alfakit.translations`.
- **Validation is Laravel Go's.** Field rules are `alfakit.Rule{Name, Check}`: `Check` is a
  `go.laravel.com/validation` rule (`rule.Max(120)`), `Name` is how PHP's rules list writes it
  (`max:120`, compared with the fixtures' `validationRules`). `Validate` builds a struct type
  at runtime (one `any` field per state path, nested for dots) so `validation.Validator` runs
  and messages are Laravel's own.
- **Validation messages** follow the request's language (`ValidateIn(ctx, scope.Translator(),
  …)`; `Validate` is English). PHP reads them from the app's `lang/<locale>/validation.php`,
  which AlfaKit's docs have users publish from Laravel Lang (`php artisan lang:add ar`);
  AlfaKit's own packs have none. The Go module embeds the same lines:
  `lang/validation/<locale>.json` for every shipped language but English, the keys of
  Laravel's `validation.php` (`required`, `max.string`) from laravel-lang/lang's
  `locales/<locale>/php.json` (MIT, `lang/validation/LICENSE`), written by `lang/generate.php`
  when `LARAVEL_LANG_PATH` names an installed laravel-lang/lang. Laravel Go's validator has no
  message hook, so each rule is wrapped (`validation_messages.go`): a `*Failure` without a
  message of its own gets the language's template for its rule (`rule.<kind>` first, as
  Laravel looks it up), and Laravel Go fills in `:attribute` (the field's label, as PHP's
  `validationAttribute` defaults to it) and the rule's values. The wrapper keeps `Implicit`,
  `Bail`, `ResolveField`, `EachSpec` and `UnwrapRules`, and adds `:Other`/`:OTHER` values for
  lines that capitalise a placeholder (Laravel Go does that for `:attribute` only). Laravel
  Go's own rules that Laravel Lang has no line for (`after_today`, `before_today`,
  `today_or_after`, `today_or_before`, `allowed_keys`, `required_keys`), English, and
  failures with their own message stay as Laravel Go or AlfaKit wrote them. The `attributes`
  and `custom` lines are not used. The authentication pages and the locale endpoint wrap
  their rules the same way; the authentication pages label their fields with the same keys
  as PHP's pages. Items of `rule.Each` are named by their path (`tags.1`) in every language.
- **Translated labels.** PHP's `translateLabel()` (the `HasLabel` trait of schema
  components, and Builder `Block`) passes the label, set or generated from the name, to
  `__()`. Go has no app-wide translator, so an app hands its own strings to the panel:
  `Panel.Translations(alfakit.MustLoadTranslations(fsys, "lang"))` reads `<locale>.json`
  (Laravel's JSON strings) and `<locale>/<group>.json` (a PHP group file as JSON: the key
  `posts.fields.title` is `fields.title` in `posts.json`). `Translator.Translate(key)` is
  `__()` as Laravel's `Translator::get` looks keys up: the language's JSON string first (the
  key as written, dots and all), then the group line in the language and then in English;
  a missing key, or one naming a whole group, is returned as written; `alfakit::` keys read
  AlfaKit's strings. Panel.Scope gives the request's translator the panel's strings.
  `TranslateLabel()` exists where PHP has it: fields, entries, layout components (a
  section's heading, `HeadingUsing` included) and blocks (their item labels too); PHP's
  columns, filters and actions have no `translateLabel()`, so neither do Go's. The label
  is translated per request (`labelIn(s)`); `LabelText()` stays the label as set or
  generated. Validation messages, repeater/builder add buttons and nested rules (tags items,
  translatable languages, slider values, repeater fields) use the translated label;
  `forSentence` keeps the case in German and Luxembourgish, as PHP's `Labels::forSentence`.
  A tab's slug is still made from the untranslated label (PHP slugs the translated one).
  Go has no `configureUsing()`, so there is no switch for every field at once, and
  `TranslateLabel()` takes no `false` (PHP's `translateLabel(false)`).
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

- Laravel Go 0.3.0. Panel users implement `auth.Authenticatable` (and `auth.MustVerifyEmail`
  for email verification); the panel builds and checks verification links itself.
- Endpoints: the panel prop advertises only routes the module serves. Not ported, so not
  advertised: `schemaDeferred`, `tableTotals`, `tableViews`, `tableCells`, `pageCall`,
  `undo`, `dashboardLayout`, `conflicts`, `uploadChunks` and `shortcuts`
  (`TestEveryAdvertisedEndpointIsServed` in the playground checks the rest).
- Files: a form's uploads (FileUpload) and inserted editor images (RichEditor,
  MarkdownEditor) are moved into place only after the record is written
  (`Form.ValidateForSave` + `FileChanges.Commit`); when the write fails they stay temporary
  and the record's old files are kept. Editor images are checked as PHP does (raster images
  of the accepted types and size, the user's own uploads). Attachment providers and private
  attachment URLs are not ported.

- Widgets: ids are given (`NewStatsOverviewWidget("post-stats")`), PHP derives them from the
  class (`fx-widgets-kpi-stats`); no `live()` (realtime), customizable dashboards, page
  table widgets (`InteractsWithPageTable`), `canView()` from policies or actions inside
  widgets (table widget rows, a chart's empty-state buttons are links only; the endpoints
  refuse `widget:…` components). One dashboard per panel, at its root.
- Relation managers: components are `relationManager:<relationship>` (PHP: the class);
  no relation groups, sub-navigation, view pages or `ManageRelatedRecords` pages. Nested
  resources' parent breadcrumb opens the parent's edit page (PHP: its view page).

- Schema endpoints (`schema/refresh`, `schema/options`) serve the create and edit page forms
  of top-level resources, action modal forms (`action:{owner}.{name}`), field actions' modal
  forms (`action:field:{schema}::{key}.{name}`), the filters form of a resource's or a
  relation manager's table (`{owner}.filters`) and the dashboard's filters form; not nested
  resources' forms or lists, nor table widgets' filters.
- Form pages: the submit action has no `hasModal`, and there is no "Create & create
  another" action.
- URLs are relative (`/admin/posts`, PHP sends absolute ones); `page.class` is
  `<slug>/<page>` and the token payload is `{panel, resource, page, record, user,
  issued_at}` rather than PHP's page class and parameters (the token is opaque to clients).
- Icons: Heroicon names and AlfaKit aliases resolve to Lucide (`icons.go`, one `ResolveIcon`
  for every area); SVG markup and URLs are passed through as given (PHP sanitises SVG);
  custom icon sets are not ported.
- Formatting: locales en, de, fr, nl, hi_IN (others fall back to English); dates are English
  in every locale; currency names, file sizes, `toMinorUnits` and `Html::toText` are not
  ported. Markdown (`MarkdownToHTML`, `markdown.go`: goldmark with GFM, raw HTML escaped,
  then `SanitizeHTML`) serves text columns, text entries and MarkdownEditor alike. The
  scope's `Formatting` follows the request's locale and the panel's `Currency(...)` /
  `Timezone(...)` (default USD, UTC); stored dates without an offset are read as UTC (`AppTimezone`).
- Layout: `deferLoading()` is accepted and ignored (children are always sent); fields under a
  `relationship()` are shown and validated but not saved (the related record is not written);
  wizard step hooks and the `halted` answer are not ported.
- View page: no relation managers, sub-navigation or presence; infolist relationship
  aggregates (counts, sums) are not ported.
- Tables: tabs, views, simple/cursor/load-more pagination, deferred totals, the
  spreadsheet, content layouts (split/stack/grid), `records()` tables, aggregate columns
  (`counts`, `exists`, `sum`), enum states, closure options that need the PHP container
  (query closures, `hiddenOn`, label closures) and remote select-column options are not
  ported; `tables_fixtures_test.go` lists the skipped fixture cases. Summarizers have no
  custom aggregates, query narrowing or formatting. Saving a cell or a new order runs no
  database transaction.
- Tables format dates, numbers and money with the layout area's helpers and the scope's
  `Formatting` (a column's own locale or timezone wins); one clock, `Scope.Now()`. The
  scope's `Formatting` comes from `Panel.Scope` with the panel's `Currency` and `Timezone`,
  PHP's `alfakit()->getCurrency()` / `getTimezone()`: money and date columns, entries,
  `MoneyInput` and `DatePicker` that set none use them (`TestPanelCurrencyAndTimezoneAreTheDefaults`).
- Table, filter and summary default texts are translation keys resolved with the scope's
  translator; the select column's "The selected … is invalid." is Laravel's `in` message in
  the scope's language.
- Relationship selects load every option, on the page and again when validating a submit.
- The panel prop (`alfakit`): tenancy, MFA, plugins, render hooks
  other than the credit footer, SPA prefetch, the dashboard's widgets and its saved layout,
  and the command palette's custom commands are not ported (the skipped
  cases are listed in `panel_fixtures_test.go`). Once-prop keys hash with SHA-256 where PHP
  uses xxh3 (the key is opaque to clients).
- `page.class` is the PHP class name for the auth pages and the Dashboard, and the page's
  slug for custom pages.
- The PHP fixtures were generated without AlfaKit's translation packs, so their French and
  Arabic strings are English; the fixture tests render with the English translator and
  compare the Arabic bundle by keys.
- The password reset and email verification links use one route name each
  (`password.reset`, `verification.verify`, as Laravel Go's `auth` expects) for every
  panel: set `PasswordResetRouteName` / `EmailVerificationRouteName` on the second panel
  that enables them. The reset link is `/{panel}/password-reset/reset/{token}?email=`.
- MFA (TOTP, email codes, recovery codes) is not ported: Laravel Go has no one-time codes.
- An action posted with `data: []` (PHP's empty form state) reads as an empty form.
- Actions: an unknown action's 404 message has no page class (`Action [x] could not be
  resolved for component [page].`; PHP adds `on [App\…\Page]`). Row and bulk actions need
  `component: "table"`, as in PHP.
- Rate limiting uses Laravel Go's token bucket, not PHP's fixed window: with more than one
  attempt a window the "wait N seconds" can differ.
- Downloads are kept in the cache under a random 40-hex id and served once from
  `_alfakit/actions/download/{id}?name=…`, not from PHP's signed URL.
- "Back" after an action follows the Referer only on the app's host (else the panel root).
  `SuccessRedirectURL(url, external...)` follows PHP 0.2.15's rule (`SafeRedirect`, PHP
  `Url::safeRedirect`): a path on this site or the request's host, any host only with
  `external` true (PHP `external: true`, a trailing optional argument in Go); a refused URL is
  ignored. Prebuilt actions' own resource URLs are not checked, nor a handler's
  `call.Redirect(...)` / `ActionResult.Redirect` (the developer's own code, like a PHP
  `redirect()->away()`; they only go through `SanitizeURL`). Any redirect that leaves the
  origin answers an Inertia visit with `inertia.Location` (409); PHP does that for success
  URLs only. `failureRedirectUrl`, `ImpersonateAction` and `Page::redirect()` are not ported.
- Prebuilt action texts are translation keys resolved with the scope's translator when an
  action is serialised or run (`action_text.go`); texts set through the API are shown as given.
- Relation managers use the prebuilt actions; attaching a record that is already attached is
  refused (422) because the select only offers records not attached yet.
- `SanitizeURL` also decodes numeric references without a semicolon (`&#0000058`), which
  browsers do and PHP's `html_entity_decode()` does not: stricter than PHP.
- Not ported: wizards in action modals (`Action::steps()`), undo tokens, `databaseTransaction`, schema-component
  modal content, modal lifecycle hooks, gate ability strings, broadcast notifications,
  Export/Import/History/Impersonate/LocaleSwitcher actions; the Select-modal relation cases.
- Routes: `Panel.Routes` panics with `Panel.Validate`'s error when resources share a slug, a
  nested resource's parent is missing, or two routes answer one URL (Laravel Go's router
  reports route conflicts only when it builds its handler). There are no related-records
  (`ManageRelatedRecords`) pages, so PHP 0.2.15's check between those and nested resources
  has no counterpart.
- Extra attributes: a `class` given as a map (`{"b": true}`, Blade's `@class`) is joined in
  name order (Go maps have no order; PHP keeps the array's). Fields always merge their extra
  attributes (PHP replaces unless `merge: true`), as do an action's and a column's header.
- Date pickers read text in their own format, then ISO dates only (PHP falls back to
  `Carbon::parse`, which reads many more formats).
- Validation messages name nested items by their parent (`The selected tags is invalid.`),
  where PHP names the item path.
- Forms: AlfaKit's own field texts (key-value labels, boolean Yes/No, repeater and builder
  add labels, modal table select, upload types and errors, rich editor colours, slider and
  builder limits, the icon picker) are translation keys resolved with the scope's translator.
  Laravel's own rule messages (`in`, `max.array`, `required`, …) follow the request's
  language: see "Validation messages" below. The options endpoint's "Select field not
  found." is a literal in PHP too. Still English: Select's language and currency option
  names (PHP asks Intl for display names in the locale). Dates and floats in forms use the shared `PHPDate` and
  `phpFloat`.
- One HTML sanitiser (`html.go` `SanitizeHTML`, Symfony's rules: unknown elements are dropped
  with their content). RichEditor's `LinkProtocols` then removes the `href` of links with
  other schemes (PHP `dropDisallowedLinks`).
- Record actions: an action whose ability is about one record (`view`, `update`, `delete`,
  `restore`, `forceDelete`, `replicate`) is unauthorised, so hidden, where there is no record
  (a `DeleteAction` among a create page's header actions). PHP denies only when the
  resource's policy method takes the record (without a policy it allows, and the action 404s
  when it runs); Go has no policy methods to inspect, so it denies whenever the record is
  missing, with or without an `Authorizer` (`TestRecordActionsNeedARecord`). PHP's
  `ViewAction` asks `viewAny` without a record for actions offered before their record
  (calendar events), which are not ported.
- Recent records (`RecentRecords(n)`, PHP `CommandPalette\RecentRecords`): kept in the
  application's default cache per panel and user (no tenant), 30 days; no per-resource
  opt-out (`$hasRecentRecords`) (`TestRecentRecordsInTheCommandPalette`).
- Profile page: with `EmailVerification()`, a changed email clears `email_verified_at` and
  queues the link, as PHP's `EditProfile` for a `MustVerifyEmail` user. The application's
  `Profile` function writes the name and email; the module then reloads the user and clears
  the column itself (`TestChangingTheEmailAsksForVerification`). A user type without
  `auth.MustVerifyEmail` is left verified, as in PHP.
- Associate and Attach selects name records by the relationship's title column, else the
  relation manager's `RecordTitleAttribute` (PHP's AssociateAction), else the related key
  (PHP falls back to `name`, which would fail on a table without it). Associate offers, and
  accepts, only records with a `NULL` foreign key, as PHP's `getOptionsQuery`
  (`TestAssociateAndDissociate`; the playground's `notes` has a nullable `post_id`).
- Dissociating with a `NOT NULL` foreign key (PostgreSQL 23502, MySQL 1048, SQLite
  `NOT NULL constraint failed`) is a danger toast with `actions.bulk.all_failed`, and a bulk
  dissociate reports each such record as a processing failure; PHP throws (a 500). There is
  no dedicated PHP string, so the toast reuses the bulk wording.
- `KeyValueEntry` and `RepeatableEntry` decode JSON text (an object or a list) themselves, so a
  column saved by `KeyValue`/`Repeater` shows without `Cast(…, CastJSON)`; PHP relies on the
  model's `array` cast (`TestEntriesDecodeJSONText`).
- A save refused for a database constraint (NOT NULL, unique, foreign key, check) in an
  action's handler or on a create/edit page is a danger toast with `actions.bulk.all_failed`;
  a form halts (modal open, input kept), a confirmation closes (`isConstraintViolation`,
  `TestConstraintFailuresAreToasts`, `TestReplicateWithoutANotNullColumnIsAToast`); PHP
  throws (a 500).
- `Default(…)` fills a field whose attribute the record lacks, on row-action modals and edit
  pages, as PHP's `Schema::fill()` (`missingWithDefault`, `TestRowActionFormDefaults`).
- `Currencies()`, `Languages()` and `Timezones()` without codes list everything, as PHP: the
  names come from `lang/options/lists.json` (PHP intl, English); time zones from the system's
  zone database, ordered by offset (`TestSelectListsEverythingWithoutCodes`).
- A table is sent as reorderable only when the resource's `Can` allows `Update`
  (`reorderDenied`, `TestReorderNeedsUpdate`); PHP's `reorderable()` is not gated on
  `canUpdate`, but its reorder endpoint is, so Go hides a button that could only 403.
- `Unique(table, column...)` is PHP's `unique(ignoreRecord: true)`: the record is ignored by
  the resource's `TableSource` key when it reads the same table, else `id`
  (`TestUniqueIgnoresTheRecordOnEdit`). `make:alfakit-resource --generate` adds it for
  single-column unique indexes (integer, email, text columns).
- `WizardFormed` (`HasWizardForm(s)`) is PHP's `HasWizard` page concern: the form block sends
  `wizard: true`, so the page's buttons wait for the last step. The steps stay in `Form()`
  (a `NewWizard`), unlike PHP's `getSteps()` (`TestWizardForm`, `TestTheWizardAndTabs`).
- The default edit page offers View (with a view page) and Delete, as PHP's generated
  `EditRecord` stub (`TestTheEditPageOffersDelete`).
- An empty `KeyValue` is stored as `{}` by `TableSource` (PHP's array cast stores `[]`); its
  dehydrated state still encodes as `[]` for the fixtures (`EmptyKeyValue`,
  `TestEmptyKeyValueIsStoredAsAnObject`).
- Editable columns are disabled per cell when the table's owner denies `update` for the
  record, as PHP's `isDisabledForRecord()` (`TestEditableCellsAreDisabledWithoutUpdate`).
- `alfakit:install` (no PHP counterpart for the error page: PHP's panels render errors with
  Laravel's handler): a Vue or Svelte install writes `resources/js/pages/Error.vue` (or
  `.svelte`) when the application has none, beside the starter's `Error.tsx`, so
  `ErrorPage("Error")` always names a registered page. React imports the starter's page
  lazily (it must stay its own entry in the Vite manifest); a Vue install also writes
  `resources/js/alfakit/env.d.ts` (`*.vue` modules) for the starter's type check. As PHP's installer, it does not delete
  another renderer's entry; it warns about it once.
- An action form's fields that the browser did not send take the action's own record's values
  (none for a create action), not the page record a relation manager's scope carries.
- Forms fixtures skipped (`fields_fixtures_test.go` `fieldSkips`): MorphToSelect (polymorphic sources), BelongsToMany and HasMany fields
  (CheckboxList/Select/Repeater `relationship()`), Select create/edit option modals, customised
  repeater/builder/key-value item actions, `deferLoading()`, RichEditor custom blocks, mentions
  and plugins, stored FileUpload files (covered by the playground), ModalTableSelect labels
  through `tableConfiguration`.

## Laravel Go notes (where it differs from Laravel Rust)

- Rows without a struct: `Query.Get[map[string]any]` is not supported, so `rowsOf` compiles
  the query (`ToSQL`) and scans `*sql.Rows` (`table_source.go`). The builder is immutable.
- `WhereLike` has no `ESCAPE` clause; search uses `WhereGroupOn` + `WhereRaw` with
  `likeSQL` (`table_source.go`): `cast(col as text) ilike` on PostgreSQL, `lower(col) like
  lower(?)` on MySQL/MariaDB, `like` on SQLite, always with `escape '!'`, as PHP's
  `SearchQuery::contains`. Every search (tables, relationship options, attach/associate)
  goes through it.

## Databases

- SQLite, PostgreSQL, MySQL and MariaDB. Tests take `ALFAKIT_TEST_DATABASE_URL` (a server
  URL such as `mariadb://root@127.0.0.1:3306/` or
  `postgres://postgres:postgres@127.0.0.1:5432/postgres?sslmode=disable`): the module's
  tests open their database through `internal/testdb`, the playground's through
  `playground/tests.New`, and each test creates `alfakit_go_scratch_<pid>_<n>` and drops it
  at the end. Without the variable they use SQLite (the playground in a rolled-back
  transaction; on a server each test migrates its own database instead, so keys start at 1
  as the tests expect: MySQL's auto-increment and PostgreSQL's sequences don't roll back).
- The table fixtures' tables are made with the schema builder, so each database gets its
  own types (`boolean` on PostgreSQL, `tinyint(1)` elsewhere).
- What the drivers return differs and the code takes each: MySQL decimals and text as bytes
  (`scanRows` makes them strings), dates as `time.Time` (`parseTime`), booleans as 0/1
  (`CastBoolean`), PostgreSQL booleans as `bool`.
- `--generate`: SQLite reports JSON as `text`, MariaDB as `longtext` with a
  `json_valid(column)` check (read from `information_schema.check_constraints`), MySQL and
  PostgreSQL as `json`/`jsonb`.
- Checked locally on SQLite and MariaDB 11.4 (all tests, every browser script and
  `scripts/fresh-app.sh`); PostgreSQL and MySQL 8 run in CI only.
- Test-only SQL is per dialect (the failing-write triggers of `files_test.go`).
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
