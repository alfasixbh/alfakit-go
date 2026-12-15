// Package generators holds AlfaKit's console commands for Laravel Go applications, which an
// application gets by listing alfakit.Package() in bootstrap/app.go:
//
//	Packages: []laravel.Package{alfakit.Package()},
//
// | Command | What it does |
// | --- | --- |
// | alfakit:install [--renderer=react|vue|svelte] | The frontend (npm packages, entry, stylesheet, root view) for a renderer, and a panel |
// | make:alfakit-panel ID | Another panel |
// | make:alfakit-resource NAME [--generate] | A resource; its form, table and infolist read from the database with --generate |
// | make:alfakit-page NAME | A custom page |
// | make:alfakit-widget NAME | A stats widget on the panel's dashboard |
// | make:alfakit-relation-manager RESOURCE RELATIONSHIP | A relation manager under a resource's edit page |
// | make:alfakit-user | A user who can sign in |
// | alfakit:doctor | Checks the setup |
//
// The renderers (React, Vue, Svelte) and what each needs are in renderer.go. The files they
// write come from the stubs folder; the column mapping of --generate is in
// columns.go. Every Go file they write or change is formatted and must keep the application
// compiling: Go compiles every file of a package, so nothing is written "for later".
package generators

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"text/template"
	"unicode"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/str"
)

//go:embed stubs/*.stub
var stubFiles embed.FS

var stubTemplates = template.Must(template.New("").Delims("[[", "]]").Funcs(template.FuncMap{"a": withArticle}).ParseFS(stubFiles, "stubs/*.stub"))

// withArticle is a label after "a" or "an": "an invoice", "a post", "an hour"-style
// exceptions aside (the first letter decides).
func withArticle(label string) string {
	if label == "" {
		return label
	}
	switch unicode.ToLower([]rune(label)[0]) {
	case 'a', 'e', 'i', 'o', 'u':
		return "an " + label
	}
	return "a " + label
}

// Package registers AlfaKit's commands in a Laravel Go application.
type Package struct{}

// Register adds the commands.
func (Package) Register(app *laravel.Registrar) error {
	app.Commands(Commands()...)
	return nil
}

// Commands are AlfaKit's console commands.
func Commands() []laravel.Command {
	return []laravel.Command{
		&Install{},
		&MakePanel{},
		&MakeResource{},
		&MakePage{},
		&MakeWidget{},
		&MakeRelationManager{},
		&MakeUser{},
		&Doctor{},
	}
}

// userError is a mistake the command explains (a bad name, a missing table): printed, with
// exit status 1, rather than reported as an application error.
type userError struct{ message string }

func (e userError) Error() string { return e.message }

// failf is a [userError].
func failf(format string, args ...any) error { return userError{fmt.Sprintf(format, args...)} }

// finish prints a [userError] and exits with status 1; other errors go to Laravel.
func finish(c *console.Console, err error) error {
	var mistake userError
	if errors.As(err, &mistake) {
		c.Error(mistake.message)
		return console.Exit(1)
	}
	return err
}

// appOf is the application a command runs in: APP_BASE_PATH, or the working directory.
func appOf(ctx context.Context, c *console.Console) (*app, error) {
	base := ""
	if cfg := config.From(ctx); cfg != nil {
		base = cfg.App.BasePath
	}
	if base == "" {
		var err error
		if base, err = os.Getwd(); err != nil {
			return nil, err
		}
	}
	return newApp(base, c)
}

// names are the names derived from a class-like name: `BlogPost` gives BlogPost, blog_post,
// blogPost, "blog post" and "blog posts".
type names struct {
	studly, snake, camel, label, plural string
}

var identifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)

// rawName is what a name may be typed as: `BlogPost`, `blog_post` or `blog-post`.
var rawName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// newNames derives names from a name, without suffix (`PostResource` → Post); ok is false
// for a name that is not letters and digits.
func newNames(name, suffix string) (names, bool) {
	name = strings.TrimSpace(name)
	if stem, found := strings.CutSuffix(name, suffix); found && stem != "" && suffix != "" {
		name = stem
	}
	if !rawName.MatchString(name) {
		return names{}, false
	}
	studly := str.Studly(name)
	if !identifier.MatchString(studly) {
		return names{}, false
	}
	snake := str.Snake(studly)
	label := strings.ReplaceAll(snake, "_", " ")
	return names{studly: studly, snake: snake, camel: str.Camel(studly), label: label, plural: str.Plural(label)}, true
}

// kebabPlural is the plural as a URL slug: `blog-posts`.
func (n names) kebabPlural() string { return strings.ReplaceAll(n.plural, " ", "-") }

// snakePlural is the plural as a table name: `blog_posts`.
func (n names) snakePlural() string { return strings.ReplaceAll(n.plural, " ", "_") }

func headline(text string) string { return str.Headline(text) }

func plural(word string) string { return str.Plural(word) }

func singular(word string) string { return str.Singular(word) }

// panelIDPattern is a panel id: its Go package and directory.
var panelIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*$`)

// reserved are the application's own packages, which a panel can't be.
var reserved = []string{"app", "bootstrap", "commands", "database", "events", "handlers", "jobs", "listeners", "models", "public", "resources", "routes", "services", "storage", "tests", "node_modules", "main", "alfakit"}

// panelOf finds the panel id in its package (the directory named like it): the variable
// whose NewPanel id is id, or the package's only panel.
func (a *app) panelOf(id string) (panelVar, []goFile, bool) {
	files := a.goFiles(id)
	panels := panelVars(files)
	for _, p := range panels {
		if p.id == id {
			return p, files, true
		}
	}
	if len(panels) == 1 {
		return panels[0], files, true
	}
	a.c.Errorf("No panel `%s` in %s/: run `laravel alfakit:install` (or `laravel make:alfakit-panel %s`) first.", id, id, id)
	return panelVar{}, nil, false
}

var pathCall = regexp.MustCompile(`\.Path\(\s*"([^"]*)"\s*\)`)

// path is the panel's URL path: its Path(…), or its id.
func (p panelVar) path() string {
	if match := pathCall.FindStringSubmatch(p.file.text(p.value)); match != nil {
		return strings.Trim(match[1], "/")
	}
	return p.id
}

// register adds a builder call to the panel's chain (unless marker is already in it).
func (a *app) register(p panelVar, call, marker string) error {
	_, err := a.edit(p.file.relative, func(source string) (string, error) {
		files := a.goFiles(strings.TrimSuffix(p.file.relative, "/"+lastSegment(p.file.relative)))
		for _, fresh := range panelVars(files) {
			if fresh.name != p.name || fresh.file.relative != p.file.relative {
				continue
			}
			if strings.Contains(squash(fresh.file.text(fresh.value)), squash(marker)) {
				return source, nil
			}
			updated, _ := appendToChain(fresh.file, fresh.value, call)
			return updated, nil
		}
		return "", errNoAnchor{hint: "Add `." + call + "` to the panel."}
	})
	return err
}

func lastSegment(path string) string {
	return path[strings.LastIndexByte(path, '/')+1:]
}
