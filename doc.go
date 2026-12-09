// Package alfakit is AlfaKit for Laravel Go: admin panels described in Go and rendered by
// AlfaKit's React, Vue or Svelte frontend (@alfakit/react, @alfakit/vue, @alfakit/svelte),
// unchanged from the PHP package; all three are tested with the module. The module is in beta
// (v0.x) and targets Laravel Go 0.3.
//
// It is the server half of AlfaKit: panels, resources, forms, tables and actions, sent to
// the browser in AlfaKit's schema contract, the same JSON the PHP package sends. The PHP
// package (AlfaSix\Alfakit) is the reference; see PORTING.md at the root of the module.
//
//	panel := alfakit.NewPanel[models.User]("admin").
//		Brand("Acme").
//		Resource(PostResource{})
//
//	panel.Routes(route) // in routes.Web
//
// The panel's user type implements Laravel Go's auth.Authenticatable, and [HasPanelUser] on
// its pointer.
//
// A resource describes its form and table per request, from a [Scope]:
//
//	func (PostResource) Form(s *alfakit.Scope) *alfakit.Form {
//		return alfakit.NewForm(
//			alfakit.NewTextInput("title").Required().MaxLength(120),
//			alfakit.NewSelect("status").Options(alfakit.Option{Value: "draft", Label: "Draft"}),
//		)
//	}
//
// # Commands
//
// [Package] gives an application AlfaKit's commands; list it in laravel.Options.Packages in
// bootstrap/app.go:
//
//	laravel alfakit:install                       # the frontend setup and an admin panel
//	laravel alfakit:install --renderer=vue        # the same, drawn by @alfakit/vue (or svelte)
//	laravel make:alfakit-resource Post --generate # a resource read from the posts table
//	laravel make:alfakit-user                     # a user who can sign in
//	laravel alfakit:doctor                        # checks the setup
//
// make:alfakit-panel, make:alfakit-page, make:alfakit-widget and
// make:alfakit-relation-manager write the rest; see [Package] for their flags.
//
// # Saving
//
// Resource pages, action modals and relation managers validate a form with
// [Form.ValidateForSave], write the record, then move uploaded files into place with
// [FileChanges.Commit]. Forms that write no record use [Form.Validate].
package alfakit
