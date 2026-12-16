# Changelog

All notable changes to `github.com/alfasixbh/alfakit-go` are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
adheres to [Semantic Versioning](https://semver.org/). While the version is v0.x, a minor
release (v0.2, v0.3) may change the API.

## [Unreleased]

## [0.2.5] - 2026-12-16

### Added

- `Panel.SlotUsing(name, func(*Scope) string)`: a layout slot whose HTML is built for each
  request (PHP's `slot()` with a closure), so it can be translated into the visit's language
  or show the time; an empty string leaves the spot out on that request.
- Playground: a public-demo mode (`ALFAKIT_DEMO=true`) with rich sample data, an hourly
  `demo:reset` and the safeguards a shared login needs; see `playground/DEMO.md`.

## [0.2.4] - 2026-12-15

### Added

- `Unique(table, column...)` on every field: refuses a value the table's column already
  holds ("The email has already been taken."), ignoring the form's own record on edit, as
  PHP's `unique(ignoreRecord: true)`. The record is matched by the key of the resource's (or
  relation manager's) `TableSource` when it reads the same table, else by `id`; create forms
  ignore nothing. `column` defaults to the field's name. `rule.Unique` alone (through
  `Rule(...)`) refused the record's own value when editing.
- `WizardFormed` (`HasWizardForm(s *Scope) bool` on a resource), PHP's `HasWizard`: the
  create (or edit) page's form is sent with `wizard: true`, so its Create/Cancel (or Save)
  buttons show on the wizard's last step only. Without it a `NewWizard` in a form keeps the
  page's buttons on every step, as a plain `Wizard` in PHP.
- `make:alfakit-resource --generate` adds `.Unique(table, column)` to the fields of
  integer, email and text columns with a single-column unique index, as PHP's generator
  adds `unique(ignoreRecord: true)`.

### Fixed

- After `alfakit:install`, the application's own 404s (outside the panels) fell back to the
  plain error page and logged `vite: resources/js/pages/Error.tsx isn't in the manifest`: the
  React panel entry imported `../pages/Error` statically, so Vite folded the page into the
  panel entry's chunk. The entry now loads it lazily (`lazy(() => import('../pages/Error'))`
  inside a `Suspense`), which keeps it a page of its own in the manifest. Existing apps:
  `laravel alfakit:install --force` (or make the same change), then `npm run build`.
  `alfakit:doctor` warns when the built manifest lacks the page.
- With `--renderer=vue`, the starter's `npm run check` / `npm run types:check`
  failed with `Cannot find module '../pages/Error.vue'`. The installer now writes
  `resources/js/alfakit/env.d.ts`, declaring `*.vue` modules, and
  `alfakit:doctor` checks for it. (Svelte needs none: the `svelte` package declares `*.svelte`.)
- `NewKeyValueEntry` and `NewRepeatableEntry` showed "—" for the JSON text a `KeyValue` or
  `Repeater` field saved, unless the source had `Cast(…, CastJSON)`. The entries now decode
  JSON text (an object or a list) as the fields do; other text is shown as before.
- `Default(…)` on a field of a row action's modal form was ignored: the modal opened with
  the record's values only. As PHP's `Schema::fill()`, a field with a `Default` whose
  attribute the record does not have now starts at its default (the record's own
  attributes, null ones included, still win). Edit pages fill the same way.
- `make:alfakit-resource --generate` wrote `NewFileUpload("avatar").Image()` for image
  columns, which stores on Laravel Go's default (private) disk while `NewImageColumn` and
  `NewImageEntry` load `/storage/<file>`, so every image 404ed. The field is now generated
  with `.Disk("public")` (PHP's generator writes no disk because PHP's default upload disk
  is `public`).
- A Heroicon name from a resource's or page's `NavigationIcon()` (`heroicon-o-sparkles`)
  reached the sidebar unmapped, so the item had no icon. Navigation items (and their active
  icons), navigation groups and user menu items now resolve icons as every other icon does
  (Heroicon names and aliases to Lucide), as PHP's `Icons::resolve()`. Custom pages still get
  no default icon: PHP gives neither pages nor resources one (Go's resources keep `file-text`).
- `Select.Currencies()`, `Select.Languages()` and `Timezones()` (on Select, Radio,
  CheckboxList and ToggleButtons) with no arguments sent `"options":[]`. Without codes they
  now offer the full lists, as PHP's `currencies()`, `languages()` and `timezones()`: the 154 tender currencies
  and 239 languages ICU names (ordered by name; names in English, from
  `lang/options/lists.json`, written by `php lang/options/generate.php`) and every IANA time
  zone the system's zone database has (ordered by UTC offset, then name; loaded once per
  process). With codes they behave as before; codes the old
  19-language and 16-currency tables did not know are now named too.
- A save the database refused for a constraint was a raw 500: `NewReplicateAction("number")`
  leaving out a `NOT NULL` column, or a duplicate on a unique index from a create or edit
  page, a create/edit modal or any action. The user now gets a danger toast ("The record
  could not be processed.") instead: a form's modal stays open and a page keeps the input
  (the action is halted), a confirmation closes (cancelled). The refused write is not
  saved, uploads stay temporary, after hooks and redirects don't run, and the error goes to
  the application's error handler. A handler that wrote other rows before the refused one
  (a bulk action) keeps them: there is no transaction. Covers NOT NULL, unique,
  foreign key and check constraints on PostgreSQL, MySQL/MariaDB (including 1364, a NOT
  NULL column left out of an insert) and SQLite; other database
  errors are still 500s. PHP throws here (a 500). Pair unique columns with `Unique(…)` so
  the field shows the message before the save.
- A reorderable table showed its Reorder button to users whose resource `Can` denies
  `Update`, and Done answered 403. The table is now sent as reorderable (and enters
  reordering mode) only for users who may update; records keep the reorder column's order.
  Editable cells stay disabled as before.
- An empty `KeyValue` was stored as `[]` in its JSON column (with or without `CastJSON`).
  A `TableSource` now stores `{}`, so the column always holds an object; it reads back as an
  empty key-value. The field's state and the browser still carry PHP's `[]` (PHP's `array`
  cast stores `[]`). In an action's `call.Data` and a custom `DataSource`'s Create/Update an
  empty key-value is now the new `alfakit.EmptyKeyValue` (it encodes as `[]`; it was `[]any{}`);
  a non-empty one is a `map[string]any` as before.
- Generators wrote "a invoice" ("Open a invoice's payments at …", "nests the records under
  a invoice", "manages a order's …"): the article now follows the label.
- Running `make:alfakit-widget StatsOverview` again printed "The panel sets its own dashboard:
  add statsOverviewWidget() to its Widgets(…)" although the first run had added it. It now
  says the widget is already on the panel and changes nothing.
- The edit page of a resource without its own `HeaderActions` had no Delete action (only
  View, with a view page). It now offers View (with a view page) and Delete, as PHP's
  generated edit page; deleting there goes back to the list.
- `TextEntry.Markdown()`'s doc comment said Markdown was not rendered; it is (GitHub-flavoured,
  sanitised).

## [0.2.3] - 2026-12-10

### Security

- Changing the email address on the profile page kept the user verified and sent no email,
  so a panel with `EmailVerification()` accepted an address nobody had confirmed. As PHP's
  `EditProfile` does, a new address must now be verified again: after the `Profile` update
  function stores it, the panel clears the user's `email_verified_at`, queues the
  verification link to the new address and asks for it on the next page. No API change: the
  module clears the column itself, as it sets it when a link is followed.

### Fixed

- `NewAssociateAction` offered no records for a relationship declared as the docs show,
  `HasMany(name, related, foreignKey)` without a title column. The select now names records
  by the relation manager's `RecordTitleAttribute`, as PHP's `AssociateAction` does, or by
  their key when the manager has none (PHP falls back to `name`, which a table may not have).
  The same fallback applies to `NewAttachAction` on a `BelongsToMany` with an empty title
  column.
- `NewAssociateAction` offered, and accepted, records that belong to another parent, so a
  user could take them away from it. As PHP's `AssociateAction`, it now offers only records
  whose foreign key is `NULL` (and not in the trash); another parent's record is refused
  with a 422.
- `NewDissociateAction` and `NewDissociateBulkAction` on a relationship whose foreign key is
  `NOT NULL` failed with a raw 500. The record now stays linked, the modal closes and the
  user gets a danger toast ("The record could not be processed.", or the bulk "could not be processed" count);
  the database error is reported to the application's error handler. PHP's `save()` throws
  here (a 500).

## [0.2.2] - 2026-12-10

### Added

- Recent records in the command palette: `RecentRecords(n)` (default 5) was accepted but
  the palette never listed any. The records a user opens on view and edit pages are now
  kept in the application's cache, as PHP's `RecentRecords`, and listed newest first on the
  page they were opened on, if the user may still open them.

### Changed

- `TextColumn.Money(currency ...string)` takes its currency as an optional argument, as
  `TextEntry.Money` does: `Money()` shows the amount in the panel's currency. Calls with a
  currency compile as before.

### Fixed

- Registration on a panel with `EmailVerification()` sent no verification email: the new
  user is now sent the link (queued), as PHP's `Registered` event does.
- Editable columns (`ToggleColumn`, `CheckboxColumn`, `TextInputColumn`, `SelectColumn`)
  stayed clickable on records the user may not update, and the change snapped back on the
  endpoint's 403. Their cells are now disabled for those records, as PHP's are.
- `alfakit:doctor` names the check "The `team` panel has a resource, page or dashboard",
  which is what it checks.
- `make:alfakit-resource --nested=Post` wrote the top-level path in the resource's comment;
  it now writes the nested one (`/admin/posts/{record}/comments`).
- Record actions without a record: a `DeleteAction` (or another action whose ability is
  about one record: view, update, delete, restore, forceDelete, replicate) returned from
  `HeaderActions` for the create page showed there, and confirming it failed with a 404
  while the modal stayed open. It is now hidden where there is no record, as PHP denies a
  record ability without its record.
- `alfakit:install --renderer=svelte --force` (or `vue`) after a React install left the
  panels on `ErrorPage("Error")`, written for the starter's `Error.tsx`, with no Error page
  in the new renderer: every 404 was a blank page ("page component \"Error\" is not
  registered"). When it writes a Vue or Svelte entry and the application has no
  `resources/js/pages/Error.vue` (or `.svelte`), the installer now writes one, which the
  entry registers. This also covers a fresh Vue or Svelte install, whose panels had no error
  page while the application's own Inertia middleware still answered their visits with
  "Error"; rerun `alfakit:install --force` on such an install to get it.
- `alfakit:install` says once what it did to `vite.config.ts` (the Vite input and the Vue or
  Svelte plugin were two edits, printed as two "Updated" lines), and warns once about an old
  entry Vue and Svelte share.

## [0.2.1] - 2026-12-10

### Added

- Validation messages follow the request's language, as PHP's do with the app's
  `lang/<locale>/validation.php`: Laravel's messages in every language AlfaKit ships, from
  Laravel Lang (laravel-lang/lang 15.37.4, MIT; `lang/validation/<locale>.json`, regenerated
  by `lang/generate.php` with `LARAVEL_LANG_PATH`). Forms, the schema validate endpoint,
  editable columns, tags items, the authentication pages and the locale endpoint use them; a line a language
  lacks, and English, stay Laravel Go's. Fields are named by their labels.
- `ValidateIn(ctx, translator, data, rules)` (`Validate` in a language),
  `Translator.ValidationMessage(rule, kind)` and `TranslateRules(translator, rules...)` for
  validating with Laravel Go directly.
- `TranslateLabel()` on fields, entries, layout components and builder blocks, as PHP's
  `translateLabel()`: the label, set (a key such as `posts.fields.title`) or generated from
  the name ("Published at"), is looked up in the app's own strings in the request's
  language, and validation messages name the field by it ("حقل العنوان مطلوب.").
- The app's own strings: `Panel.Translations(alfakit.MustLoadTranslations(fsys, "lang"))`
  reads Laravel-style `lang/<locale>.json` JSON strings and `lang/<locale>/<group>.json`
  groups (`LoadTranslations`, `NewTranslations`, `AddStrings`, `AddGroup`);
  `Translator.Translate(key)` is PHP's `__()` on them, looked up as Laravel does (JSON
  string, then the group line in the language and in English, else the key).
  `Translator.WithTranslations` attaches them to a translator of your own.

### Changed

- The authentication pages name their fields by their translated labels in validation
  messages, as PHP's pages do ("The email address field is required." where it was "The
  email field …").
- Labels inside German and Luxembourgish validation messages keep their capital letter, as
  PHP's `Labels::forSentence` does for languages that capitalise nouns.
- The playground's post title is labelled with the key `posts.fields.title`
  (`resources/lang/<locale>/posts.json`): "العنوان" in Arabic.

### Fixed

- `MoneyInput` and `DatePicker` (with a time) default to the panel's `Currency()` and
  `Timezone()`, as PHP's do, instead of USD and UTC. Money and date columns and entries
  already followed the panel; a test now proves it for a panel in BHD and Asia/Bahrain.

## [0.2.0] - 2026-12-09

### Added

- The tests run on MySQL, MariaDB and PostgreSQL as well as SQLite:
  `ALFAKIT_TEST_DATABASE_URL=mariadb://root@127.0.0.1:3306/ go test ./...` (module and
  playground) gives each test a scratch database of its own. CI runs the module's and the
  playground's tests on PostgreSQL 17, MySQL 8 and MariaDB 11, and the browser scripts on
  SQLite, PostgreSQL 17 and MySQL 8.
- The playground registers the SQLite, MySQL/MariaDB and PostgreSQL drivers: `DATABASE_URL`
  picks one. `scripts/fresh-app.sh` takes `ALFAKIT_DATABASE_URL` to prove the generators on
  MySQL, MariaDB or PostgreSQL.
- `StripTags` and `StripTagsState` (PHP `trim(strip_tags(…))`), which generated tables use to
  list rich text as plain text.
- Vue and Svelte renderers: `alfakit:install --renderer=react|vue|svelte` sets up
  `@alfakit/vue` or `@alfakit/svelte` beside the React starter (the framework, its Inertia
  adapter and Vite plugin, the entry `resources/js/alfakit/app.ts`, the root view and
  stylesheet, and for Svelte `svelte.config.js`). Without the flag the installer keeps the
  installed renderer, else reads it from package.json (`@inertiajs/vue3`, `@inertiajs/svelte`),
  else uses React; switching renderers needs `--force`. `make:alfakit-panel` and the panel stub
  use the renderer's own `Error` page. `alfakit:doctor` checks the chosen renderer's setup.
- The playground builds a React, a Vue and a Svelte entry, picked with `ALFAKIT_RENDERER`;
  `scripts/browser.sh <renderer> [port]` runs every browser walkthrough against one renderer,
  CI runs them for all three, and `scripts/fresh-app.sh` takes the renderer as a third
  argument.

### Changed

- `make:alfakit-resource --generate` writes what the PHP generator writes: a `KeyValue`
  (with `Cast(…, CastJSON)` on the source) for JSON columns, a `FileUpload` with `Image()`
  for image columns, `Preload()` on relationship selects, `MaxLength(255)` on strings
  without a length, `Required()` on every non-nullable column with the column's literal
  default as `Default(…)`, a `SelectFilter` per relationship and a `TernaryFilter` per
  boolean, searchable relationship columns, and sortable text columns only for `name`,
  `title`, `email` and `slug`. Boolean columns get `Cast(…, CastBoolean)`, tables without
  `created_at`/`updated_at` get `WithoutTimestamps()`, and the related source of a relation
  manager or nested resource gets the same casts. Column names are read as PHP reads them
  (`email_address` is an email, `profile_photo` an image), and records are titled by
  `name`, `title`, `label`, `full_name`, `email`, `subject`, `slug` or `code`.

### Fixed

- PostgreSQL: a boolean or ternary filter on an integer column (`rating`) no longer fails
  with "unable to encode true into binary format for int4"; on PostgreSQL a boolean is
  compared with the column's text ('1'/'true', '0'/'false'), which fits both column types.
- PostgreSQL: marking a notification whose id is not a UUID read gives 404, as on SQLite and
  MySQL, instead of a 500 from the uuid column.
- The table fixtures expect rows with an empty sort or group column, and the "No value"
  group, at the other end on PostgreSQL, which sorts NULL last going up (as the PHP package
  does there); SQLite keeps the strict PHP order.
- Searching the options of a relationship select, a relationship filter and an
  associate/attach modal ignores case on PostgreSQL (`ilike`) and on MySQL and MariaDB with
  a case-sensitive collation (`lower()`), as table search already did.
- `--generate` reads MariaDB's JSON columns as JSON: MariaDB reports them as `longtext`
  with a `json_valid` check.
- The options endpoint (`_alfakit/schema/options`) serves the modal form of an action
  (`action:{owner}.{name}`, as PHP's `ResolvesSchemas`), so a searchable select in an action's
  modal, such as Attach's record select, searches and labels its options instead of answering
  404. The renderers search as soon as the select opens; Vue and Svelte did so within the
  playground's walkthroughs.
- Live fields in action modals: `_alfakit/schema/refresh` serves the modal form of an action
  (`action:{owner}.{name}`) as well as the create and edit page forms, so `Live()` fields and
  `AfterStateUpdated` work inside a modal.
- Field actions (prefix, suffix and hint actions) run: the action endpoints find them from
  `field:{schema}::{key}` with the owning form's state (`state`) and answer with JSON (status,
  result, the owning form, the notifications sent) as PHP's `HandlesFieldActions` does; their
  modal opens; and the schema endpoints, given the owning form's state as `ownerState`,
  serve their modal forms (`action:field:{schema}::{key}.{name}`), as PHP's `ResolvesSchemas`
  does: a hidden field is not found (404); a disabled field, or a hidden, unauthorised or
  disabled action, is refused (403).
- `schema/refresh` keeps what `AfterStateUpdated` sets on a read-only or disabled field, as PHP
  does; the rebuilt form used to put the server's value back.
- The options endpoint serves a table's filters form (`table.filters`,
  `relationManager:{name}.filters`): a `Searchable()` select filter searches and labels its
  options instead of answering 404 (like PHP, a searchable relationship filter without
  `Preload()` sends no options with the table and searches the server); the dashboard's filters form (`form`, or `action:filter`
  in a slide-over) is served too. Table widgets' filters and nested resources' forms and
  lists are not served yet.

## [0.1.1] - 2026-12-09

The fixes of AlfaKit 0.2.15 that apply to the Go port.

### Security

- An action's `SuccessRedirectURL` / `SuccessRedirectURLUsing` no longer sends the browser to
  another site: only a path on this site or a URL on the request's host is followed, and a
  URL the rule refuses is ignored (the browser goes back). Pass `true` as the new optional
  `external` argument to allow another host, such as a payment page. The rule is
  `SafeRedirect` (PHP `Url::safeRedirect`); `IsExternalRedirect` says whether an allowed URL
  leaves the origin, which an Inertia visit then follows with a full page load (409 and
  `X-Inertia-Location`).

### Fixed

- A `DatePicker` with a day-first `Format("d/m/Y")` read and validated its own values as
  invalid dates; it now reads values in its format first (and ISO dates as before), so they
  round-trip without swapping day and month. Text `MinDate` / `MaxDate` bounds are sent in the
  picker's format (`2026-12-01` is `01/12/2026`; a time picker with seconds gets `09:00:00`;
  the datalist is sent as given), the error names the bound in that format, and values
  compare with the bounds by day (date), time (time of day) or moment (date-time). The bounds
  are no longer listed as `after_or_equal:…` / `before_or_equal:…` rules.
- A RepeatableEntry shown as a table rendered its entries once for the page's record to name
  the columns, running their callbacks (`StateUsing`, `FormatStateUsing`, …) with the wrong
  record; the names are now read without rendering.
- Merged extra attributes follow PHP's `Attributes::merge()`: `class` lists are joined
  without duplicates (a list or map class is read like Blade's `@class`), `style` is joined
  with `; `, other attributes are replaced. This applies to field attributes and to
  `ExtraEntryWrapperAttributes(…, true)`, `ImageEntry.ExtraImgAttributes(…, true)`, an
  action's `ExtraAttributes`, `ExtraModalWindowAttributes` and
  `ExtraModalOverlayAttributes`, a column's `ExtraHeaderAttributes` and
  `ExtraCellAttributes`, and `ImageColumn.ExtraImgAttributes`.
- A panel whose resources share a slug (a nested resource and a top-level one, say), whose
  nested resource has no parent resource, or whose routes collide (a custom page on a
  resource's URL, a nested resource named `edit`) is refused when its routes are registered,
  with a clear error, instead of one silently shadowing the other: `Panel.Validate`.

### Checked

- Relationship layouts send only their fields' state (not every column of the related
  record), RepeatableEntry items render with the item's record, and LIKE wildcards are
  escaped in the table, column and options searches: these were already right in the Go
  port, and are now covered by tests.

## [0.1.0] - 2026-12-09

The first release, a beta: AlfaKit's server side for Laravel Go 0.3, drawn by the unchanged
`@alfakit/react` renderer (^0.2.14).

### Added

- Panels: several per application, any user type (`auth.Authenticatable` with
  `HasPanelUser`), themes, colours, fonts, navigation groups and items, user menu, global
  search, command palette, 13 language packs with a switcher and right-to-left layouts,
  currency and timezone.
- Authentication pages: sign-in with throttling, registration, email verification, password
  reset, profile.
- Resources over a `DataSource` (`TableSource` for one table): list, create, edit and view
  pages, authorisation per ability, soft deletes, nested resources.
- Forms: 26 field types, including selects with relationships and search, repeaters,
  builders, file uploads, rich and Markdown editors with image attachments; live fields
  (`schema/refresh`) and searchable options (`schema/options`).
- Uploaded files and editor images are moved into place only after the record is written,
  and stay temporary when the write fails.
- Layout components and infolists.
- Tables: text, icon, image, colour, select, toggle, checkbox and text input columns;
  filters, search, sort, pagination, grouping, summaries, bulk actions, editable cells,
  reordering, column toggling.
- Actions and modals: prebuilt record, bulk and relationship actions, forms, confirmation,
  rate limits, downloads; toasts and database notifications.
- Relation managers (has-many, belongs-to-many), widgets (stats, chart, table, custom), the
  dashboard, custom pages.
- Commands, through `alfakit.Package()`: `alfakit:install`, `alfakit:doctor`,
  `make:alfakit-panel`, `make:alfakit-resource` (with `--generate`),
  `make:alfakit-relation-manager`, `make:alfakit-page`, `make:alfakit-widget`,
  `make:alfakit-user`.

### Not yet ported

MFA, tenancy, import and export, plugins, clusters, real-time broadcasting, MorphToSelect,
table tabs and saved views, and the internal endpoints the panel does not advertise (see
`PORTING.md`).

[Unreleased]: https://github.com/alfasixbh/alfakit-go/compare/v0.2.5...HEAD
[0.2.5]: https://github.com/alfasixbh/alfakit-go/compare/v0.2.4...v0.2.5
[0.2.4]: https://github.com/alfasixbh/alfakit-go/compare/v0.2.3...v0.2.4
[0.2.3]: https://github.com/alfasixbh/alfakit-go/compare/v0.2.2...v0.2.3
[0.2.2]: https://github.com/alfasixbh/alfakit-go/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/alfasixbh/alfakit-go/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/alfasixbh/alfakit-go/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/alfasixbh/alfakit-go/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/alfasixbh/alfakit-go/releases/tag/v0.1.0
