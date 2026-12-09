# PHP reference fixtures

Golden JSON generated from the PHP package (`~/Herd/alfakit/packages/alfakit`, tree
`13fa800c`, AlfaKit 0.2.13) by the Rust port's generators
(`~/Herd/alfakit-rust/crates/alfakit/tests/fixtures/<area>/generate.php`; each area's
README there explains the format and how to regenerate). Only files the Go tests load are
copied here (the area READMEs come along); copy more as areas are ported, and say in the test
which cases are skipped and why.

| Folder | Source | Used by |
| --- | --- | --- |
| `forms/` | Rust repo commit `af6bbb1` | `forms_fixtures_test.go` |
| `tables/Table.json` | Rust repo commit `af6bbb1` | `tables_fixtures_test.go` |
| `tables/TextColumn.json`, `tables/TableState.json` | Rust repo commit `280eac2` | `tables_fixtures_test.go` |
| `actions/` (28 files) | Rust repo commit `f5cc19e` | `actions_cases_test.go`, `actions_prebuilt_test.go`, `notifications_test.go` (through `actions_fixtures_test.go`) |
| `pages/` | Rust repo commit `af6bbb1` | `pages_fixtures_test.go` |
| `endpoints/` (except below) | Rust repo **working tree** on 2026-12-08 (not yet committed there) | `playground/tests/feature/fixtures_test.go` (token statuses, delete modal, create errors); the rest of `internal.actions.execute.json` and `auth.logout.json` are the reference for `panel_test.go` |
| `endpoints/internal.actions.{execute,modal,download}.json`, `endpoints/internal.notifications.*.json` | Rust repo commit `894e840` (identical to the files above where both exist) | `playground/tests/feature/actions_test.go` |

Tests compare parsed JSON (key order and number types do not matter). When a fixture and
the TypeScript types disagree, the fixture wins.
