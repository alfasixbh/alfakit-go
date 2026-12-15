package generators

import (
	"context"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/schema"
)

// Doctor is `alfakit:doctor`: checks an application's AlfaKit setup and says how to fix what
// is missing.
type Doctor struct {
	strict bool
}

func (*Doctor) Name() string { return "alfakit:doctor" }
func (*Doctor) Description() string {
	return "Check the AlfaKit setup: frontend, panels, user model and database"
}

func (d *Doctor) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&d.strict, "strict", false, "Fail on warnings too")
}

type status int

const (
	passed status = iota
	warning
	failure
)

type check struct {
	status    status
	name, fix string
}

type report struct{ checks []check }

func (r *report) check(ok bool, failed status, name, fix string) {
	if ok {
		r.checks = append(r.checks, check{status: passed, name: name})
		return
	}
	r.checks = append(r.checks, check{status: failed, name: name, fix: fix})
}

func (d *Doctor) Run(ctx context.Context, c *console.Console) error {
	a, err := appOf(ctx, c)
	if err != nil {
		return err
	}
	r := &report{}
	a.checkFrontend(r)
	tables := a.checkPanels(r)
	checkDatabase(ctx, r, tables)

	failed, errors, warnings := false, 0, 0
	for _, check := range r.checks {
		switch check.status {
		case passed:
			c.Success(check.name)
		case warning:
			warnings++
			c.Warnf("%s: %s", check.name, check.fix)
		case failure:
			errors++
			c.Errorf("%s: %s", check.name, check.fix)
		}
		failed = failed || check.status == failure || (d.strict && check.status == warning)
	}
	c.NewLine()
	c.Linef("%d checks, %d errors, %d warnings.", len(r.checks), errors, warnings)
	if failed {
		return console.Exit(1)
	}
	return nil
}

func (a *app) checkFrontend(r *report) {
	renderer := a.detect()
	r.check(true, passed, fmt.Sprintf("The panels use %s", renderer.pkg()), "")
	pkg, _ := a.read("package.json")
	var names []string
	for name := range renderer.packages {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		r.check(strings.Contains(pkg, `"`+name+`"`), failure, "package.json requires "+name, "run `laravel alfakit:install`")
	}
	r.check(a.exists("node_modules/"+renderer.pkg()+"/package.json"), failure, renderer.pkg()+" is installed", "run `npm install`")

	css, _ := a.read("resources/css/alfakit.css")
	styles, dist := renderer.pkg()+"/styles.css", "node_modules/"+renderer.pkg()+"/dist"
	r.check(strings.Contains(css, styles) && strings.Contains(css, "tw-animate-css") && strings.Contains(css, dist),
		failure, "resources/css/alfakit.css imports AlfaKit's styles",
		fmt.Sprintf("it needs `@import 'tw-animate-css';`, `@import '%s';` and `@source '../../%s';` (`laravel alfakit:install` writes it)", styles, dist))

	entry, _ := a.read(renderer.entry)
	r.check(strings.Contains(entry, "createAlfakit(") && strings.Contains(entry, renderer.pkg()), failure, renderer.entry+" calls createAlfakit() from "+renderer.pkg(), "run `laravel alfakit:install`")
	r.check(strings.Contains(entry, "alfakit.css"), failure, renderer.entry+" imports resources/css/alfakit.css", "add `import '../../css/alfakit.css';`")

	view, _ := a.read("resources/views/alfakit.html")
	r.check(strings.Contains(view, `"`+renderer.entry+`"`) && strings.Contains(view, "{{.Body}}"), failure, "resources/views/alfakit.html loads the panel entry",
		fmt.Sprintf("the root view must call `{{vite %q}}` and render `{{.Body}}` (`laravel alfakit:install` writes it)", renderer.entry))

	viteFile := a.viteConfig()
	vite, _ := a.read(viteFile)
	r.check(strings.Contains(vite, "'"+renderer.entry+"'") || strings.Contains(vite, `"`+renderer.entry+`"`), failure, "Vite builds the panel entry", fmt.Sprintf("add '%s' to the laravel() plugin's `input` in %s", renderer.entry, viteFile))
	r.check(strings.Contains(vite, renderer.plugin.pkg), failure, fmt.Sprintf("Vite uses %s", renderer.plugin.pkg),
		fmt.Sprintf("add `%s;` and `%s` to the `plugins` in %s", renderer.plugin.imports, renderer.plugin.call, viteFile))
	if renderer.name == "svelte" {
		config, ok := a.read("svelte.config.js")
		if !ok {
			config, _ = a.read("svelte.config.mjs")
		}
		r.check(strings.Contains(config, "vitePreprocess"), failure, "svelte.config.js preprocesses TypeScript",
			"@alfakit/svelte's components need `preprocess: vitePreprocess({ script: true })` (`laravel alfakit:install` writes svelte.config.js)")
	}

	manifest, _ := a.read("public/build/manifest.json")
	if !strings.Contains(manifest, renderer.entry) {
		manifest, _ = a.read("public/build/.vite/manifest.json")
	}
	built := strings.Contains(manifest, `"`+renderer.entry+`"`)
	r.check(built || a.exists("public/hot"), warning, "The frontend is built", "run `npm run build` (or `npm run dev` while you work)")
	// The application's own pages are looked up in the manifest by their file (the starter's
	// app.html); a panel entry that imports the Error page statically folds it into its own
	// chunk, and the application's 404s fail.
	const appError = "resources/js/pages/Error.tsx"
	if built && a.exists(appError) {
		r.check(strings.Contains(manifest, `"`+appError+`"`), warning, "The application's Error page is in the Vite manifest",
			fmt.Sprintf("%s must import it lazily (`lazy(() => import('../pages/Error'))`, as `laravel alfakit:install --force` writes it), then run `npm run build`", renderer.entry))
	}
	if renderer.typesShim() != "" {
		r.check(a.exists(renderer.typesShim()), warning, fmt.Sprintf("%s declares *.%s modules", renderer.typesShim(), renderer.extension),
			fmt.Sprintf("TypeScript cannot follow the entry's .%s imports without it (`npm run check` fails): run `laravel alfakit:install`", renderer.extension))
	}
}

var tableSourcePattern = regexp.MustCompile(`NewTableSource\("([^"]+)"\)`)

// checkPanels checks the panels, their wiring and the user model; it returns the tables the
// panels read.
func (a *app) checkPanels(r *report) []string {
	sources := a.allGoFiles()
	bootstrap := ""
	routes := ""
	for file, source := range sources {
		if strings.HasPrefix(file, "bootstrap/") {
			bootstrap += source
		}
		if strings.HasPrefix(file, "routes/") {
			routes += source
		}
	}
	r.check(strings.Contains(bootstrap, "alfakit.Package()"), warning, "bootstrap/app.go lists alfakit.Package()",
		"add `alfakit.Package()` to `Packages` in bootstrap/app.go, so `laravel` lists AlfaKit's commands")

	var tables []string
	found := false
	for _, dir := range a.dirsWith(sources, "NewPanel[") {
		files := a.goFiles(dir)
		for _, p := range panelVars(files) {
			found = true
			pkg := p.file.file.Name.Name
			chain := squash(p.file.text(p.value))
			r.check(strings.Contains(squash(routes), squash(pkg+"."+p.name+".Routes(")), failure, fmt.Sprintf("The `%s` panel's routes are registered", p.id),
				fmt.Sprintf("call `%s.%s.Routes(route)` in routes/web.go", pkg, p.name))
			r.check(strings.Contains(chain, ".Resource(") || strings.Contains(chain, ".Page(") || strings.Contains(chain, ".Dashboard("), warning,
				fmt.Sprintf("The `%s` panel has a resource, page or dashboard", p.id), "add a resource with `laravel make:alfakit-resource <Name> --generate`")
			if strings.Contains(chain, `.RootView("alfakit")`) {
				r.check(a.exists("resources/views/alfakit.html"), failure, fmt.Sprintf("The `%s` panel's root view exists", p.id), "run `laravel alfakit:install`")
			}
			if strings.Contains(chain, ".DatabaseNotifications()") {
				tables = append(tables, "notifications")
			}
		}
		for _, f := range files {
			for _, match := range tableSourcePattern.FindAllStringSubmatch(f.source, -1) {
				tables = append(tables, match[1])
			}
		}
	}
	r.check(found, failure, "A panel exists", "run `laravel alfakit:install`")

	models := a.goFiles("models")
	_, _, panelUser := methodOf(models, "User", "PanelUser")
	r.check(panelUser, failure, "models.User implements PanelUser", "run `laravel alfakit:install` (it writes models/panel_user.go)")
	_, _, authenticatable := methodOf(models, "User", "AuthIdentifier")
	r.check(authenticatable, failure, "models.User implements auth.Authenticatable", "add AuthIdentifier, AuthPassword and AuthRememberToken (Laravel Go 0.3's upgrade guide)")

	slices.Sort(tables)
	return slices.Compact(tables)
}

// dirsWith are the top-level directories with a Go file that contains text.
func (a *app) dirsWith(sources map[string]string, text string) []string {
	var dirs []string
	for file, source := range sources {
		slash := strings.IndexByte(file, '/')
		if slash < 0 || !strings.Contains(source, text) {
			continue
		}
		dir := file[:strings.LastIndexByte(file, '/')]
		if !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
	return dirs
}

func checkDatabase(ctx context.Context, r *report, tables []string) {
	needed := []string{"users"}
	if cfg := config.From(ctx); cfg != nil && cfg.Session.Driver == "database" || os.Getenv("SESSION_DRIVER") == "database" {
		needed = append(needed, "sessions")
	}
	for _, table := range append(needed, tables...) {
		exists, err := schema.HasTable(ctx, table)
		if err != nil {
			r.check(false, failure, "The database is reachable", err.Error())
			return
		}
		r.check(exists, failure, fmt.Sprintf("The `%s` table exists", table), "run `laravel migrate`")
	}
}
