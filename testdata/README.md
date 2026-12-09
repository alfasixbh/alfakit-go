# PHP reference fixtures

Golden JSON generated from the PHP package (`~/Herd/alfakit/packages/alfakit`, tree
`13fa800c`, AlfaKit 0.2.13) by the Rust port's generators
(`~/Herd/alfakit-rust/crates/alfakit/tests/fixtures/<area>/generate.php`; each area's
README there explains the format and how to regenerate). Only files the Go tests load are
copied here (the area READMEs come along); copy more as areas are ported, and say in the test
which cases are skipped and why.

| Folder | Source | Used by |
| --- | --- | --- |
| `forms/` | Rust repo commit `af6bbb1` (all 54 class files and `state/`; the field files are the forms port's) | `forms_fixtures_test.go`; `fields_fixtures_test.go` and `editors_test.go` (every field class: `_Field` … `MorphToSelect`, built or skipped with a reason); `layout_fixtures_test.go` (layout classes, `_Component`) |
| `infolists/` | Rust repo branch `port/layout` commit `44b13ba` (generated from a clean PHP tree) | `infolists_fixtures_test.go` |
| `state/formatting.json` | Rust repo commit `49de081` | `formatting_fixtures_test.go` |
| `pages/ViewRecord.json` | Rust repo branch `port/layout` commit `44b13ba` | `pages_fixtures_test.go` (view page) |
| `tables/` (every file but `Summarizer.json`, whose cases need summarizer options not ported) | Rust repo commit `280eac2` | `tables_fixtures_test.go` |
| `actions/` (28 files) | Rust repo commit `f5cc19e` | `actions_cases_test.go`, `actions_prebuilt_test.go`, `notifications_test.go` (through `actions_fixtures_test.go`) |
| `pages/` | Rust repo commit `af6bbb1` | `pages_fixtures_test.go` |
| `panel/` | Rust repo commit `894e840` | `panel_fixtures_test.go` (`Panel.json` shared props, navigation, menu items, themes, `translations.json`) |
| `pages/Login.json`, `Register.json`, `RequestPasswordReset.json`, `ResetPassword.json`, `EditProfile.json`, `EmailVerificationPrompt.json`, `Dashboard.json`, `Page.json` | Rust repo commit `894e840` | `panel_fixtures_test.go`; `Login`, `Register`, `RequestPasswordReset`, `ResetPassword`, `EmailVerificationPrompt` and `Dashboard` also `playground/tests/feature/panel_config_test.go` |
| `endpoints/internal.global-search.json`, `internal.command-palette.json`, `internal.locale.json` | Rust repo commit `894e840` | `playground/tests/feature/panel_config_test.go` |
| `endpoints/` (the rest, except below) | Rust repo **working tree** on 2026-12-08 (not yet committed there) | `playground/tests/feature/fixtures_test.go` (token statuses, delete modal, create errors); the rest of `internal.actions.execute.json` and `auth.logout.json` are the reference for `panel_test.go`; `internal.schema.refresh.json`, `internal.schema.options.json`, `internal.uploads.store.json` and `internal.uploads.destroy.json` are the reference for `playground/tests/feature/forms_test.go` |
| `endpoints/internal.actions.{execute,modal,download}.json`, `endpoints/internal.notifications.*.json` | Rust repo commit `894e840` (identical to the files above where both exist) | `playground/tests/feature/actions_test.go` |
| `widgets/` | Rust repo commit `af6bbb1` | `widgets_fixtures_test.go` (cases skipped are listed there) |
| `pages/RelationManager.json`, `pages/NestedResource.json` | Rust repo commit `f5cc19e` | `relations_fixtures_test.go` (the comments manager, lazy and loaded) and `playground/tests/feature/widgets_test.go` `TestNestedPagesMatchPHP` (titles, breadcrumbs, header actions, the 404) |

### Cases fixed after these fixtures (AlfaKit 0.2.15, Go 0.1.1)

These fixtures were generated from AlfaKit 0.2.13, before its 0.2.15 fixes; they get
regenerated from PHP once its fixes are released. Until then the Go tests expect the fixed
behaviour where a fixture encodes the old one:

- `infolists/entry.json` `extra_entry_wrapper_attributes`: `extraEntryWrapperAttributes(…,
  merge: true)` now joins `class` (`"a b"`, the fixture has `"b"`);
  `infolists_fixtures_test.go` `entryFixedSince015` patches the expectation.
- `actions/Action.json` `run: successRedirectUrl external is sanitised?`: the fixture's 302 to
  `https://evil.example/x` is the old open redirect. The fixture tests compare only the page the
  browser ends on (unchanged); `fixes_0_1_1_test.go` `TestSuccessRedirectURLFollowsTheRule`
  expects no redirect (back) for that URL.
- `forms/DatePicker.json` `all_options`, `with_record`, `forms/DateTimePicker.json`
  `bounds_and_locale`, `forms/TimePicker.json` `bounds_and_steps`: the bounds are closure
  rules since 0.2.15, so the expected `after_or_equal:…` / `before_or_equal:…` names are
  dropped, and TimePicker's string bounds are sent in its `H:i:s` format (`09:00:00`,
  `17:30:00`, the fixture has `09:00`, `17:30`); `fields_fixtures_test.go`
  `fieldFixedSince015` patches the expectations.
- `tables/Table.json` `search: like wildcards are escaped` already expected escaped wildcards.

Tests compare parsed JSON (key order and number types do not matter). When a fixture and
the TypeScript types disagree, the fixture wins.
