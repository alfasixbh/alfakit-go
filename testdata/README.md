# PHP reference fixtures

Golden JSON generated from the PHP package (`~/Herd/alfakit/packages/alfakit`, tree
`13fa800c`, AlfaKit 0.2.13) by the Rust port's generators
(`~/Herd/alfakit-rust/crates/alfakit/tests/fixtures/<area>/generate.php`; each area's
README there explains the format and how to regenerate). Only files the Go tests load are
copied here (the area READMEs come along); copy more as areas are ported, and say in the test
which cases are skipped and why.

| Folder | Source | Used by |
| --- | --- | --- |
| `forms/` | Rust repo commit `af6bbb1` (all 54 class files and `state/`; the field files are the forms port's) | `forms_fixtures_test.go`; `fields_fixtures_test.go` (every field class: `_Field` … `MorphToSelect`, built or skipped with a reason) |
| `tables/Table.json` | Rust repo commit `af6bbb1` | `tables_fixtures_test.go` |
| `tables/TextColumn.json`, `tables/TableState.json` | Rust repo commit `280eac2` | `tables_fixtures_test.go` |
| `actions/` | Rust repo commit `af6bbb1` | `actions_fixtures_test.go` |
| `pages/` | Rust repo commit `af6bbb1` | `pages_fixtures_test.go` |
| `endpoints/` | Rust repo **working tree** on 2026-12-08 (not yet committed there) | `playground/tests/feature/fixtures_test.go` (token statuses, delete modal, create errors); the rest of `internal.actions.execute.json` and `auth.logout.json` are the reference for `panel_test.go`; `internal.schema.refresh.json`, `internal.schema.options.json`, `internal.uploads.store.json` and `internal.uploads.destroy.json` are the reference for `playground/tests/feature/forms_test.go` |

Tests compare parsed JSON (key order and number types do not matter). When a fixture and
the TypeScript types disagree, the fixture wins.
