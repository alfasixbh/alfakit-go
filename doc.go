// Package alfakit is AlfaKit for Laravel Go: admin panels described in Go and rendered by
// AlfaKit's React, Vue and Svelte frontends (@alfakit/react, @alfakit/vue, @alfakit/svelte).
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
// A resource describes its form and table per request, from a [Scope]:
//
//	func (PostResource) Form(s *alfakit.Scope) *alfakit.Form {
//		return alfakit.NewForm(
//			alfakit.NewTextInput("title").Required().MaxLength(120),
//			alfakit.NewSelect("status").Options(alfakit.Option{Value: "draft", Label: "Draft"}),
//		)
//	}
package alfakit
