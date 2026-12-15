package generators

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
)

// Install is `alfakit:install`: the frontend entry, stylesheet and root view, the npm
// packages, a panel, and the wiring in routes/web.go and models.
type Install struct {
	panel, path, brand, renderer string
	force, noNPM                 bool
}

func (*Install) Name() string { return "alfakit:install" }
func (*Install) Description() string {
	return "Set up AlfaKit: the frontend, a panel and its sign-in page"
}

func (i *Install) Flags(flags *flag.FlagSet) {
	flags.StringVar(&i.panel, "panel", "admin", "The panel's `id`, also its Go package (admin/)")
	flags.StringVar(&i.path, "path", "", "The panel's URL `path` (default: the id)")
	flags.StringVar(&i.brand, "brand", "", "The `name` in the panel's sidebar (default: APP_NAME)")
	flags.StringVar(&i.renderer, "renderer", "", "The `renderer` that draws the panels: react, vue or svelte (default: the one installed, else read from package.json's @inertiajs adapter, else react)")
	flags.BoolVar(&i.force, "force", false, "Overwrite files that already exist")
	flags.BoolVar(&i.noNPM, "no-npm", false, "Don't run npm install")
}

func (i *Install) Run(ctx context.Context, c *console.Console) error {
	return finish(c, i.run(ctx, c))
}

func (i *Install) run(ctx context.Context, c *console.Console) error {
	a, err := appOf(ctx, c)
	if err != nil {
		return err
	}
	if !a.exists("package.json") {
		return failf("no package.json in %s: run alfakit:install from a Laravel Go application", a.base)
	}
	r := a.detect()
	if i.renderer != "" {
		if r, err = rendererOf(i.renderer); err != nil {
			return err
		}
	}
	if installed := a.installed(); installed != "" && installed != r.name && !i.force {
		return failf("the panels use %s (resources/views/alfakit.html loads %s): run `laravel alfakit:install --renderer=%s --force` to switch them to %s", installed, renderers[installed].entry, r.name, r.name)
	}
	c.Infof("Installing AlfaKit for %s…", r.name)

	c.Step("Frontend")
	packagesChanged, err := a.frontend(r, i.force)
	if err != nil {
		return err
	}
	switch {
	case i.noNPM:
		c.Line("  Skipped npm install (--no-npm).")
	case packagesChanged || !a.exists("node_modules/"+r.pkg()):
		a.npmInstall(ctx)
	}

	c.Step("Panel")
	if err := a.makePanel(ctx, r, i.panel, i.path, brandOf(ctx, i.brand), i.force); err != nil {
		return err
	}

	path := strings.Trim(i.path, "/")
	if path == "" {
		path = i.panel
	}
	c.NewLine()
	c.Note("Next steps", fmt.Sprintf(`1. laravel migrate                                   (the users and sessions tables)
2. laravel make:alfakit-user                         (a user who can sign in)
3. laravel make:alfakit-resource Post --generate     (a resource from the posts table)
4. npm run build                                     (or npm run dev while you work)
5. laravel serve, then open /%s and sign in
6. laravel alfakit:doctor                            (checks the setup)`, path))
	return nil
}

// brandOf is the brand flag, or APP_NAME.
func brandOf(ctx context.Context, brand string) string {
	if brand != "" {
		return brand
	}
	if cfg := config.From(ctx); cfg != nil && cfg.App.Name != "" {
		return cfg.App.Name
	}
	return "Admin"
}

// MakePanel is `make:alfakit-panel ID`: another panel.
type MakePanel struct {
	path, brand string
	force       bool
}

func (*MakePanel) Name() string        { return "make:alfakit-panel" }
func (*MakePanel) Description() string { return "Create an AlfaKit panel" }

func (m *MakePanel) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.path, "path", "", "The panel's URL `path` (default: the id)")
	flags.StringVar(&m.brand, "brand", "", "The `name` in the panel's sidebar (default: APP_NAME)")
	flags.BoolVar(&m.force, "force", false, "Overwrite the panel file if it exists")
}

func (*MakePanel) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "ID", Description: "The panel's id, also its Go package, such as admin", Required: true}}
}

func (m *MakePanel) Run(ctx context.Context, c *console.Console) error {
	return finish(c, m.run(ctx, c))
}

func (m *MakePanel) run(ctx context.Context, c *console.Console) error {
	a, err := appOf(ctx, c)
	if err != nil {
		return err
	}
	return a.makePanel(ctx, a.detect(), c.Args[0], m.path, brandOf(ctx, m.brand), m.force)
}

// frontend writes the renderer's entry, stylesheet and root view, adds the npm packages, the
// Vite input and (for Vue and Svelte) the framework's Vite plugin and an Error page when the
// application has none, and for Svelte svelte.config.js. It reports whether package.json
// changed.
func (a *app) frontend(r renderer, force bool) (bool, error) {
	result, err := a.edit("package.json", func(source string) (string, error) { return addPackages(source, r.packages) })
	if err != nil {
		return false, err
	}
	// Vue and Svelte get an Error page beside the starter's React one (Error.tsx) when the
	// entry is written: the panels render 403 and 404s with it, and the application's own
	// Inertia middleware answers a panel's visits with "Error" too, which the panel's entry
	// must register or the page is blank. An application's own Error page is kept.
	if r.name != "react" && !a.exists(r.errorPage()) && (force || !a.exists(r.entry)) {
		if _, err := a.write(r.errorPage(), render("Error."+r.name+".stub", nil), false); err != nil {
			return false, err
		}
	}
	data := struct {
		ErrorPage       bool
		Renderer, Entry string
	}{a.exists(r.errorPage()), r.name, r.entry}
	if _, err := a.write(r.entry, render("app."+r.name+".stub", data), force); err != nil {
		return false, err
	}
	// Vue and Svelte entries are TypeScript importing .vue/.svelte files: without a module
	// declaration the starter's `npm run check` (tsc) cannot resolve them.
	if r.name != "react" {
		if _, err := a.write(r.typesShim(), render("env."+r.name+".d.ts.stub", nil), force); err != nil {
			return false, err
		}
	}
	if _, err := a.write("resources/css/alfakit.css", render("alfakit.css.stub", data), force); err != nil {
		return false, err
	}
	if _, err := a.write("resources/views/alfakit.html", render("alfakit.html.stub", data), force); err != nil {
		return false, err
	}
	// One edit for the input and the plugin, so one line says what happened to the file.
	vite := a.viteConfig()
	if _, err := a.edit(vite, func(source string) (string, error) { return a.addViteEntry(vite, source, r) }); err != nil {
		return false, err
	}
	if r.name == "svelte" {
		if err := a.svelteConfig(); err != nil {
			return false, err
		}
	}
	// Vue and Svelte share an entry: one warning per file.
	warned := map[string]bool{}
	for _, other := range rendererNames {
		if entry := renderers[other].entry; entry != r.entry && !warned[entry] && a.exists(entry) {
			warned[entry] = true
			a.c.Warnf("%s is the entry of another renderer: delete it and its Vite input (the panels now load %s).", entry, r.entry)
		}
	}
	return result == updated, nil
}

// addViteEntry adds the renderer's entry to the Vite inputs and, for Vue and Svelte, the
// framework's plugin. When only one of them finds its anchor, the other is written and the
// missing one's hint is printed.
func (a *app) addViteEntry(file, source string, r renderer) (string, error) {
	var hints []string
	out := source
	steps := []func(string) (string, error){func(s string) (string, error) { return addViteInput(s, r.entry) }}
	if r.name != "react" {
		steps = append(steps, func(s string) (string, error) { return addVitePlugin(s, r.plugin) })
	}
	for _, step := range steps {
		changed, err := step(out)
		var hint errNoAnchor
		switch {
		case errors.As(err, &hint):
			hints = append(hints, hint.hint)
		case err != nil:
			return "", err
		default:
			out = changed
		}
	}
	if len(hints) == 0 {
		return out, nil
	}
	if source == "" || out == source {
		return "", errNoAnchor{hint: strings.Join(hints, " ")}
	}
	a.c.Warnf("Could not update %s completely. %s", file, strings.Join(hints, " "))
	return out, nil
}

// viteConfig is the application's Vite config file.
func (a *app) viteConfig() string {
	for _, name := range []string{"vite.config.ts", "vite.config.js", "vite.config.mts", "vite.config.mjs"} {
		if a.exists(name) {
			return name
		}
	}
	return "vite.config.ts"
}

// svelteConfig writes svelte.config.js, which compiles @alfakit/svelte's TypeScript
// components, or warns when the application's own does not preprocess TypeScript.
func (a *app) svelteConfig() error {
	for _, name := range []string{"svelte.config.js", "svelte.config.mjs", "svelte.config.ts"} {
		if source, ok := a.read(name); ok {
			if strings.Contains(source, "vitePreprocess") {
				a.c.Linef("  %s: up to date", name)
			} else {
				a.c.Warnf("%s does not use vitePreprocess: @alfakit/svelte's components need `preprocess: vitePreprocess({ script: true })`.", name)
			}
			return nil
		}
	}
	_, err := a.write("svelte.config.js", render("svelte.config.js.stub", nil), false)
	return err
}

func (a *app) npmInstall(ctx context.Context) {
	a.c.Line("  Running npm install…")
	command := exec.CommandContext(ctx, "npm", "install")
	command.Dir = a.base
	output, err := command.CombinedOutput()
	if err != nil {
		a.c.Warnf("npm install failed (%v): run it yourself.", err)
		a.c.Verbose(string(output))
		return
	}
	a.c.Success("Installed the npm packages")
}

// addPackages adds the wanted npm packages (name and version) that package.json lacks to its
// dependencies, keeping the file's order and indentation.
func addPackages(source string, wanted map[string]string) (string, error) {
	var names []string
	for name, version := range wanted {
		names = append(names, fmt.Sprintf("%q: %q", name, version))
	}
	sort.Strings(names)
	hint := errNoAnchor{hint: fmt.Sprintf("Add %s to its dependencies.", strings.Join(names, ", "))}
	var parsed struct {
		Dependencies    map[string]any `json:"dependencies"`
		DevDependencies map[string]any `json:"devDependencies"`
	}
	if source == "" || json.Unmarshal([]byte(source), &parsed) != nil {
		return "", hint
	}
	var missing []string
	for name := range wanted {
		_, dep := parsed.Dependencies[name]
		_, dev := parsed.DevDependencies[name]
		if !dep && !dev {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return source, nil
	}
	sort.Strings(missing)

	lines := strings.Split(source, "\n")
	start := -1
	for n, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), `"dependencies"`) && strings.HasSuffix(strings.TrimSpace(line), "{") {
			start = n
			break
		}
	}
	if start < 0 {
		return "", hint
	}
	end := start + 1
	for end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "}") {
		end++
	}
	if end >= len(lines) {
		return "", hint
	}
	indent := strings.Repeat(" ", 8)
	if end > start+1 {
		first := lines[start+1]
		indent = first[:len(first)-len(strings.TrimLeft(first, " \t"))]
	} else {
		outer := lines[start][:len(lines[start])-len(strings.TrimLeft(lines[start], " \t"))]
		indent = outer + outer
		if indent == "" {
			indent = "    "
		}
	}
	entries := slices.Clone(lines[start+1 : end])
	for n := range entries {
		entries[n] = strings.TrimSuffix(strings.TrimRight(entries[n], " "), ",")
	}
	for _, name := range missing {
		entries = append(entries, fmt.Sprintf("%s%q: %q", indent, name, wanted[name]))
	}
	sort.SliceStable(entries, func(x, y int) bool { return strings.TrimSpace(entries[x]) < strings.TrimSpace(entries[y]) })
	for n := range entries[:len(entries)-1] {
		entries[n] += ","
	}
	out := append([]string{}, lines[:start+1]...)
	out = append(out, entries...)
	out = append(out, lines[end:]...)
	return strings.Join(out, "\n"), nil
}

// addViteInput adds the panels' entry to the inputs of laravel-vite-plugin.
func addViteInput(source, entry string) (string, error) {
	hint := errNoAnchor{hint: fmt.Sprintf("Add '%s' to the `input` of the laravel() plugin.", entry)}
	if strings.Contains(source, "'"+entry+"'") || strings.Contains(source, `"`+entry+`"`) {
		return source, nil
	}
	if at := strings.Index(source, "input: ["); at >= 0 {
		at += len("input: [")
		close := strings.IndexByte(source[at:], ']')
		if close < 0 {
			return "", hint
		}
		inputs := strings.TrimRight(source[at:at+close], " \n\t,")
		rest := source[at+len(inputs):]
		quote := "'"
		if strings.Contains(inputs, `"`) && !strings.Contains(inputs, "'") {
			quote = `"`
		}
		separator := ", "
		if newline := strings.LastIndexByte(inputs, '\n'); newline >= 0 {
			last := inputs[newline+1:]
			separator = ",\n" + last[:len(last)-len(strings.TrimLeft(last, " \t"))]
		}
		if strings.TrimSpace(inputs) == "" {
			separator = ""
		}
		return source[:at] + inputs + separator + quote + entry + quote + rest, nil
	}
	for _, quote := range []string{"'", `"`} {
		for _, app := range []string{"resources/js/app.tsx", "resources/js/app.ts", "resources/js/app.js"} {
			single := "input: " + quote + app + quote
			if strings.Contains(source, single) {
				return strings.Replace(source, single, "input: ["+quote+app+quote+", "+quote+entry+quote+"]", 1), nil
			}
		}
	}
	return "", hint
}

// makePanel writes the panel's package and wires it: routes/web.go and models/panel_user.go.
func (a *app) makePanel(ctx context.Context, r renderer, id, path, brand string, force bool) error {
	if !panelIDPattern.MatchString(id) || isReserved(id) {
		return failf("`%s` can't be a panel id: use lower-case letters and digits, starting with a letter, and not one of the application's own packages", id)
	}
	path = strings.Trim(path, "/")
	if path == "" {
		path = id
	}
	if !a.userModel() {
		return failf("models/ has no `User` type: the panel signs in models.User (change it in %s/%s.go if your user model is elsewhere)", id, id)
	}

	file := id + "/" + id + ".go"
	files := a.goFiles(id)
	if panels := panelVars(files); len(panels) > 0 {
		a.c.Linef("  %s/: already has a panel (kept as it is)", id)
	} else {
		data := struct {
			ID, Path, Brand, Module string
			ErrorPage               bool
		}{id, path, brand, a.module, a.exists(r.errorPage())}
		if _, err := a.write(file, render("panel.go.stub", data), force); err != nil {
			return err
		}
	}

	if err := a.panelUser(); err != nil {
		return err
	}
	_, err := a.edit("routes/web.go", func(source string) (string, error) {
		return addRoutes(source, a.module+"/"+id, id+".Panel.Routes")
	})
	return err
}

func isReserved(id string) bool {
	for _, name := range reserved {
		if name == id {
			return true
		}
	}
	return false
}

// userModel reports whether models/ declares the User type.
func (a *app) userModel() bool {
	return typeDeclared(a.goFiles("models"), "User")
}

// panelUser writes models/panel_user.go, the PanelUser method the panels need, unless the
// User type has one.
func (a *app) panelUser() error {
	files := a.goFiles("models")
	if _, _, ok := methodOf(files, "User", "PanelUser"); ok {
		a.c.Line("  models: User already implements PanelUser")
		return nil
	}
	if _, _, ok := methodOf(files, "User", "AuthIdentifier"); !ok {
		a.c.Warn("models.User has no AuthIdentifier method: Laravel Go 0.3 needs AuthIdentifier, AuthPassword and AuthRememberToken on the user type (see Laravel Go's upgrade guide).")
	}
	_, _, verifies := methodOf(files, "User", "HasVerifiedEmail")
	data := struct{ Verification bool }{!verifies && structField(files, "User", "EmailVerifiedAt") == "*time.Time"}
	_, err := a.write("models/panel_user.go", render("panel_user.go.stub", data), false)
	return err
}

// structField is the type of a struct's field, as written ("" when there is none).
func structField(files []goFile, typeName, fieldName string) string {
	for _, f := range files {
		for _, decl := range f.file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				typeSpec := spec.(*ast.TypeSpec)
				structType, ok := typeSpec.Type.(*ast.StructType)
				if typeSpec.Name.Name != typeName || !ok {
					continue
				}
				for _, field := range structType.Fields.List {
					for _, name := range field.Names {
						if name.Name == fieldName {
							return f.text(field.Type)
						}
					}
				}
			}
		}
	}
	return ""
}

// addRoutes calls `call(route)` in routes/web.go's Web function (before the fallback route)
// and imports the panel's package.
func addRoutes(source, importPath, call string) (string, error) {
	hint := errNoAnchor{hint: fmt.Sprintf("Import %q and call `%s(route)` in the web routes.", importPath, call)}
	if source == "" {
		return "", hint
	}
	if strings.Contains(squash(source), squash(call+"(")) {
		return addImport(source, importPath)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "web.go", source, parser.ParseComments)
	if err != nil {
		return "", hint
	}
	var web *ast.FuncDecl
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "Web" && fn.Body != nil {
			web = fn
		}
	}
	if web == nil || len(web.Type.Params.List) == 0 || len(web.Type.Params.List[0].Names) == 0 {
		return "", hint
	}
	router := web.Type.Params.List[0].Names[0].Name
	line := call + "(" + router + ")"
	offset := fset.Position(web.Body.Rbrace).Offset
	for _, stmt := range web.Body.List {
		text := source[fset.Position(stmt.Pos()).Offset:fset.Position(stmt.End()).Offset]
		if strings.Contains(text, ".Fallback(") {
			offset = fset.Position(stmt.Pos()).Offset
			break
		}
	}
	var updated string
	if offset == fset.Position(web.Body.Rbrace).Offset {
		updated = source[:offset] + "\n\t" + line + "\n" + source[offset:]
	} else {
		updated = insertBeforeLine(source, offset, line)
	}
	return addImport(updated, importPath)
}

// quoted is a Go string literal's value.
func quoted(expr ast.Expr) (string, bool) {
	literal, ok := expr.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(literal.Value)
	return value, err == nil
}
