# Changelog

All notable changes to `github.com/alfasixbh/alfakit-go` are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
adheres to [Semantic Versioning](https://semver.org/). While the version is v0.x, a minor
release (v0.2, v0.3) may change the API.

## [Unreleased]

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

[Unreleased]: https://github.com/alfasixbh/alfakit-go/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/alfasixbh/alfakit-go/releases/tag/v0.1.0
