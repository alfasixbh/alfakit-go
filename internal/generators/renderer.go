package generators

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// AlfakitVersion is the version of the renderer package (@alfakit/react, @alfakit/vue or
// @alfakit/svelte) alfakit:install adds to package.json.
const AlfakitVersion = "^0.2.14"

// TwAnimateVersion is the tw-animate-css version alfakit:install adds (AlfaKit's styles
// import it).
const TwAnimateVersion = "^1.4.0"

// renderer is a frontend that draws the panels: @alfakit/react, @alfakit/vue or
// @alfakit/svelte, with what alfakit:install writes for it.
type renderer struct {
	// name is react, vue or svelte.
	name string
	// entry is the panels' frontend entry, which the root view and Vite load.
	entry string
	// extension is the extension of the application's components (Error.tsx, Error.vue).
	extension string
	// inertia is the Inertia adapter, which tells the renderer from an application's
	// package.json.
	inertia string
	// packages are the npm packages the panels need, with their versions: the renderer,
	// tw-animate-css, and for Vue and Svelte the framework, its Inertia adapter and its Vite
	// plugin (a Laravel Go application starts with React's).
	packages map[string]string
	// plugin is the framework's Vite plugin: its package, import and call. React's comes with
	// the Laravel Go starter.
	plugin vitePlugin
}

type vitePlugin struct{ pkg, imports, call string }

// Renderers are the renderers alfakit:install sets up, by name.
var renderers = map[string]renderer{
	"react": {
		name: "react", entry: "resources/js/alfakit/app.tsx", extension: "tsx", inertia: "@inertiajs/react",
		packages: map[string]string{"@alfakit/react": AlfakitVersion, "tw-animate-css": TwAnimateVersion},
		plugin:   vitePlugin{"@vitejs/plugin-react", "import react from '@vitejs/plugin-react'", "react()"},
	},
	"vue": {
		name: "vue", entry: "resources/js/alfakit/app.ts", extension: "vue", inertia: "@inertiajs/vue3",
		packages: map[string]string{
			"@alfakit/vue": AlfakitVersion, "tw-animate-css": TwAnimateVersion,
			"vue": "^3.5.13", "@inertiajs/vue3": "^3.8.0", "@vitejs/plugin-vue": "^6.1.1",
		},
		plugin: vitePlugin{"@vitejs/plugin-vue", "import vue from '@vitejs/plugin-vue'", "vue()"},
	},
	"svelte": {
		name: "svelte", entry: "resources/js/alfakit/app.ts", extension: "svelte", inertia: "@inertiajs/svelte",
		packages: map[string]string{
			"@alfakit/svelte": AlfakitVersion, "tw-animate-css": TwAnimateVersion,
			"svelte": "^5.46.4", "@inertiajs/svelte": "^3.8.0", "@sveltejs/vite-plugin-svelte": "^7.3.3",
		},
		plugin: vitePlugin{"@sveltejs/vite-plugin-svelte", "import { svelte } from '@sveltejs/vite-plugin-svelte'", "svelte()"},
	},
}

// rendererNames are the renderers in the order detection prefers them: Vue and Svelte first,
// because a Laravel Go application starts with React and keeps @inertiajs/react when its
// panels use another renderer.
var rendererNames = []string{"vue", "svelte", "react"}

// pkg is the renderer's npm package.
func (r renderer) pkg() string { return "@alfakit/" + r.name }

// errorPage is the application's Error page for this renderer, which the panels render 403
// and 404 responses with when it exists.
func (r renderer) errorPage() string { return "resources/js/pages/Error." + r.extension }

// typesShim is the module declaration of the renderer's component files beside the entry,
// which TypeScript needs to follow the entry's imports, or "" when none is needed: Vue's
// (`*.vue`) only. React's components are TypeScript, and the svelte package declares
// `*.svelte` modules itself.
func (r renderer) typesShim() string {
	if r.name == "vue" {
		return "resources/js/alfakit/env.d.ts"
	}
	return ""
}

// rendererOf is the renderer a flag names.
func rendererOf(name string) (renderer, error) {
	r, ok := renderers[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return renderer{}, failf("`%s` is not a renderer: use react, vue or svelte", name)
	}
	return r, nil
}

var rendererImport = regexp.MustCompile(`from\s+['"]@alfakit/(react|vue|svelte)['"]`)

// installed is the renderer the application's panels use: the one its root view's entry
// imports, or "" before alfakit:install.
func (a *app) installed() string {
	view, _ := a.read("resources/views/alfakit.html")
	for _, name := range rendererNames {
		r := renderers[name]
		if !strings.Contains(view, `"`+r.entry+`"`) {
			continue
		}
		entry, _ := a.read(r.entry)
		if match := rendererImport.FindStringSubmatch(entry); match != nil {
			return match[1]
		}
		if name == "react" {
			return name
		}
	}
	return ""
}

// detect is the renderer of an application without --renderer: the one installed, else the
// one package.json requires (@alfakit/*, then the Inertia adapter), else React.
func (a *app) detect() renderer {
	if name := a.installed(); name != "" {
		return renderers[name]
	}
	source, _ := a.read("package.json")
	return renderers[detectFromPackageJSON(source)]
}

// detectFromPackageJSON is the renderer package.json asks for: an @alfakit/* renderer, then
// an Inertia adapter (@inertiajs/vue3, @inertiajs/svelte, @inertiajs/react), else react.
func detectFromPackageJSON(source string) string {
	var parsed struct {
		Dependencies    map[string]any `json:"dependencies"`
		DevDependencies map[string]any `json:"devDependencies"`
	}
	_ = json.Unmarshal([]byte(source), &parsed)
	has := func(name string) bool {
		_, dep := parsed.Dependencies[name]
		_, dev := parsed.DevDependencies[name]
		return dep || dev
	}
	for _, name := range rendererNames {
		if has(renderers[name].pkg()) {
			return name
		}
	}
	for _, name := range rendererNames {
		if has(renderers[name].inertia) {
			return name
		}
	}
	return "react"
}

// addVitePlugin adds the framework's Vite plugin to vite.config: its import after the last
// import and its call in `plugins` (`plugins: [` or Laravel Go's `plugins: lazyPlugins(() => [`),
// after the framework plugin already there.
func addVitePlugin(source string, p vitePlugin) (string, error) {
	hint := errNoAnchor{hint: fmt.Sprintf("Add `%s;` and `%s` to its `plugins`.", p.imports, p.call)}
	if source == "" {
		return "", hint
	}
	if strings.Contains(source, p.pkg) {
		return source, nil
	}
	at := strings.Index(source, "plugins:")
	if at < 0 {
		return "", hint
	}
	open := strings.IndexByte(source[at:], '[')
	newline := strings.IndexByte(source[at:], '\n')
	if open < 0 || newline < 0 || open > newline {
		return "", hint
	}
	lineEnd := at + newline
	if strings.Contains(source[at+open:lineEnd], "]") {
		return "", hint // the plugins on one line
	}
	// After the line of a framework's plugin (react(), as the starter has), or as the first
	// plugin, indented like the line after `[`.
	insertAt := lineEnd
	body := source[lineEnd:]
	firstLine, _, _ := strings.Cut(body[1:], "\n")
	indent := firstLine[:len(firstLine)-len(strings.TrimLeft(firstLine, " \t"))]
	if indent == "" {
		indent = "        "
	}
	for _, framework := range []string{"svelte(", "vue(", "react("} {
		if call := strings.Index(body, "\n"+indent+framework); call >= 0 {
			if end := strings.IndexByte(body[call+1:], '\n'); end >= 0 {
				insertAt = lineEnd + call + 1 + end
				break
			}
		}
	}
	updated := source[:insertAt] + "\n" + indent + p.call + "," + source[insertAt:]

	imports := importLine.FindAllStringIndex(updated, -1)
	semicolon := ";"
	if len(imports) > 0 && !strings.HasSuffix(strings.TrimSpace(updated[imports[len(imports)-1][0]:imports[len(imports)-1][1]]), ";") {
		semicolon = ""
	}
	line := p.imports + semicolon
	if len(imports) == 0 {
		return line + "\n" + updated, nil
	}
	// In alphabetical order of the package, as the starter sorts its imports.
	position := imports[len(imports)-1][1]
	for _, span := range imports {
		if importSource(updated[span[0]:span[1]]) > p.pkg {
			return updated[:span[0]] + line + "\n" + updated[span[0]:], nil
		}
	}
	return updated[:position] + "\n" + line + updated[position:], nil
}

var importLine = regexp.MustCompile(`(?m)^import [^\n]+$`)

var importFrom = regexp.MustCompile(`from\s+['"]([^'"]+)['"]`)

func importSource(line string) string {
	if match := importFrom.FindStringSubmatch(line); match != nil {
		return match[1]
	}
	return ""
}
