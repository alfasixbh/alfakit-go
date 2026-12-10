package resources

import (
	"embed"
	"io/fs"
	"os"
)

//go:embed views
var files embed.FS

var Views, _ = fs.Sub(files, "views")

// Lang holds the application's own strings, as Laravel's lang directory does: JSON strings
// in `<locale>.json` and groups of keyed lines in `<locale>/<group>.json` (`posts.fields.title`).
//
//go:embed lang
var Lang embed.FS

// RootView is the view the panels and the application's pages render in, which loads the
// renderer's entry: app (@alfakit/react, resources/js/app.tsx), or app-vue / app-svelte
// (resources/js/vue/app.ts, resources/js/svelte/app.ts) when the ALFAKIT_RENDERER
// environment variable is vue or svelte. One `npm run build` builds all three entries; the
// browser walkthroughs run against each (`ALFAKIT_RENDERER=vue ./app serve`).
var RootView = rootView(os.Getenv("ALFAKIT_RENDERER"))

func rootView(renderer string) string {
	switch renderer {
	case "", "react":
		return "app"
	case "vue", "svelte":
		return "app-" + renderer
	}
	panic("ALFAKIT_RENDERER must be react, vue or svelte, not " + renderer)
}
