package alfakit

import (
	laravel "go.laravel.com"

	"github.com/alfasixbh/alfakit-go/internal/generators"
)

// Package is AlfaKit as a Laravel Go package: it adds AlfaKit's console commands to the
// application. List it in bootstrap/app.go:
//
//	Packages: []laravel.Package{alfakit.Package()},
//
// The commands (`laravel list alfakit` and `laravel list make` show them):
//
//   - alfakit:install [--renderer=react|vue|svelte] [--panel=admin] [--path=] [--brand=]
//     [--force] [--no-npm]: the frontend entry, stylesheet and root view, the npm packages
//     (and for Vue and Svelte the framework, its Vite plugin and svelte.config.js), a panel
//     (admin/admin.go) with its sign-in page, models/panel_user.go and the panel's routes in
//     routes/web.go. Without --renderer it keeps the installed renderer, else reads package.json
//     (@inertiajs/vue3, @inertiajs/svelte), else uses React.
//   - make:alfakit-panel ID [--path=] [--brand=] [--force]: another panel.
//   - make:alfakit-resource NAME [--panel=admin] [--table=] [--generate] [--view]
//     [--soft-deletes] [--nested=PARENT] [--force]: a resource, registered on the panel; with
//     --generate its form, table and infolist come from the table's columns.
//   - make:alfakit-page NAME [--panel=admin] [--force]: a custom page, registered on the panel.
//   - make:alfakit-widget NAME [--panel=admin] [--force]: a stats widget, shown on the panel's
//     dashboard.
//   - make:alfakit-relation-manager RESOURCE RELATIONSHIP [--panel=admin] [--table=]
//     [--foreign-key=] [--force]: a relation manager under the resource's edit page, with the
//     has-many relationship declared on the resource's source.
//   - make:alfakit-user [--name=] [--email=] [--password=]: a user who can sign in (the
//     password may come from ALFAKIT_USER_PASSWORD; missing values are asked).
//   - alfakit:doctor [--strict]: checks the setup and says how to fix what is missing.
//
// Every Go file the commands write or change is gofmt-formatted and keeps the application
// compiling; a file that exists is kept unless --force is given, and running a command again
// changes nothing.
func Package() laravel.Package { return generators.Package{} }
