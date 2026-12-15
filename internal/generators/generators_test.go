package generators

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/alfasixbh/alfakit-go/internal/testdb"
)

// newSkeleton copies testdata/app (a Laravel Go application before AlfaKit: go.mod, the User
// model, the web routes, package.json, vite.config.ts and the Error page) to a temp
// directory.
func newSkeleton(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	err := filepath.WalkDir("testdata/app", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, _ := filepath.Rel("testdata/app", path)
		relative = strings.TrimSuffix(relative, ".txt")
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		target := filepath.Join(dir, relative)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// newClient runs AlfaKit's commands in the application at dir, with an in-memory SQLite
// database (or a scratch database on ALFAKIT_TEST_DATABASE_URL's server, see testdb).
func newClient(t *testing.T, dir string) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers:  testdb.Drivers,
		Packages: []laravel.Package{Package{}},
	}, laraveltest.Env(map[string]string{
		"APP_BASE_PATH": dir,
		"APP_NAME":      "Acme",
		"DATABASE_URL":  testdb.URL(t, "sqlite::memory:"),
	}))
}

func readFile(t *testing.T, dir, relative string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, relative))
	if err != nil {
		t.Fatalf("%s: %v", relative, err)
	}
	return string(data)
}

func assertContains(t *testing.T, file, source string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(source, part) {
			t.Errorf("%s does not contain %q:\n%s", file, part, source)
		}
	}
}

// createBlogTables makes categories, posts (one column of each kind --generate maps),
// comments and tags (no date or time column).
func createBlogTables(ctx context.Context) error {
	if err := schema.Create(ctx, "categories", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "posts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("category_id").Nullable().Constrained()
		table.String("title")
		table.Text("body").Nullable()
		table.Text("summary").Nullable()
		table.JSON("metadata").Nullable()
		table.Date("published_on").Nullable()
		table.DateTime("published_at").Nullable()
		table.Time("reminder").Nullable()
		table.Integer("views").Default(0)
		table.Decimal("price", 8, 2).Nullable()
		table.Boolean("is_featured").Default(false)
		table.String("contact_email").Nullable().Unique()
		table.String("website_url").Nullable()
		table.String("cover_image").Nullable()
		table.String("accent_color").Nullable()
		table.Timestamps()
		table.SoftDeletes()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "comments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("post_id").Constrained()
		table.Text("body")
		table.String("author_name")
		table.Timestamps()
	}); err != nil {
		return err
	}
	// No date or time column: the generated resource must still compile (no unused import).
	return schema.Create(ctx, "tags", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Integer("weight").Default(0)
	})
}

func TestInstallWiresAPanelAndIsIdempotent(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)

	client.Command("alfakit:install --no-npm").AssertSuccessful().
		AssertErrorOutputContains("Installing AlfaKit for react").
		AssertErrorOutputContains("Created admin/admin.go").
		AssertErrorOutputContains("Updated routes/web.go")

	entry := renderers["react"].entry
	assertContains(t, "package.json", readFile(t, dir, "package.json"), `"@alfakit/react": "`+AlfakitVersion+`",`, `"tw-animate-css": "`+TwAnimateVersion+`",`)
	assertContains(t, "vite.config.ts", readFile(t, dir, "vite.config.ts"), "input: ['resources/css/app.css', 'resources/js/app.tsx', '"+entry+"']")
	assertContains(t, entry, readFile(t, dir, entry), "from '@alfakit/react';", "createAlfakit(", "import '../../css/alfakit.css';", "**/*.tsx')",
		// Imported lazily: a static import folds the application's Error page into the panel
		// entry's chunk, and the application's own 404s no longer find it in the manifest.
		"lazy(() => import('../pages/Error'))", "Error: ErrorPage,")
	if strings.Contains(readFile(t, dir, entry), "import Error from") {
		t.Error("the React entry imports the application's Error page statically")
	}
	if _, err := os.Stat(filepath.Join(dir, renderers["vue"].typesShim())); err == nil {
		t.Error("wrote a module declaration for react")
	}
	assertContains(t, "alfakit.css", readFile(t, dir, "resources/css/alfakit.css"), "@import '@alfakit/react/styles.css';", "@source '../../node_modules/@alfakit/react/dist';")
	assertContains(t, "alfakit.html", readFile(t, dir, "resources/views/alfakit.html"), "{{viteReactRefresh}}", `{{vite "`+entry+`"}}`, `dir="{{or .Data.dir "ltr"}}"`, "{{csrfToken}}")
	assertContains(t, "admin/admin.go", readFile(t, dir, "admin/admin.go"),
		`alfakit.NewPanel[models.User]("admin")`, `Brand("Acme")`, `RootView("alfakit")`, `ErrorPage("Error")`, "Login()", `"app/models"`)
	assertContains(t, "models/panel_user.go", readFile(t, dir, "models/panel_user.go"), "func (u *User) PanelUser() alfakit.PanelUser", "func (u User) HasVerifiedEmail() bool")
	assertContains(t, "routes/web.go", readFile(t, dir, "routes/web.go"), `"app/admin"`, "admin.Panel.Routes(route)\n\n\troute.Fallback(")

	before := snapshot(t, dir)
	client.Command("alfakit:install --no-npm").AssertSuccessful().
		AssertErrorOutputMissing("Created").AssertErrorOutputMissing("Updated")
	if after := snapshot(t, dir); after != before {
		t.Error("a second alfakit:install changed files")
	}
}

// TestInstallForVueAndSvelte installs each renderer on the React starter (Laravel Go has no
// Vue or Svelte starter kit): its packages, entry, stylesheet, root view and Vite plugin, and
// for Svelte svelte.config.js. A second run, without --renderer, detects the renderer and
// changes nothing.
func TestInstallForVueAndSvelte(t *testing.T) {
	for _, name := range []string{"vue", "svelte"} {
		t.Run(name, func(t *testing.T) {
			r := renderers[name]
			dir := newSkeleton(t)
			// The application's own Error page in this renderer: the panels use it.
			if err := os.WriteFile(filepath.Join(dir, r.errorPage()), []byte("<!-- Error -->\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			client := newClient(t, dir)

			client.Command("alfakit:install --no-npm --renderer=" + name).AssertSuccessful().
				AssertErrorOutputContains("Installing AlfaKit for " + name).
				AssertErrorOutputContains("Created " + r.entry)

			pkg := readFile(t, dir, "package.json")
			for dependency, version := range r.packages {
				assertContains(t, "package.json", pkg, `"`+dependency+`": "`+version+`"`)
			}
			if strings.Contains(pkg, "@alfakit/react") {
				t.Error("package.json requires @alfakit/react")
			}
			vite := readFile(t, dir, "vite.config.ts")
			assertContains(t, "vite.config.ts", vite, "'resources/js/app.tsx', '"+r.entry+"']", r.plugin.imports+";", "        react(),\n        "+r.plugin.call+",\n")
			assertContains(t, r.entry, readFile(t, dir, r.entry),
				"from '@alfakit/"+name+"';", "import '../../css/alfakit.css';", "import Error from '../pages/Error."+r.extension+"';", "**/*."+r.extension+"')")
			// The entry's .vue imports type-check (`npm run check`); svelte declares *.svelte.
			if name == "vue" {
				assertContains(t, r.typesShim(), readFile(t, dir, r.typesShim()), "declare module '*.vue'", "export default component;")
			} else if _, err := os.Stat(filepath.Join(dir, "resources/js/alfakit/env.d.ts")); err == nil {
				t.Error("wrote a module declaration for svelte")
			}
			assertContains(t, "alfakit.css", readFile(t, dir, "resources/css/alfakit.css"), "@import '@alfakit/"+name+"/styles.css';", "@source '../../node_modules/@alfakit/"+name+"/dist';")
			view := readFile(t, dir, "resources/views/alfakit.html")
			assertContains(t, "alfakit.html", view, `{{vite "`+r.entry+`"}}`, "{{.Body}}")
			if strings.Contains(view, "viteReactRefresh") {
				t.Errorf("the %s root view turns on React Fast Refresh:\n%s", name, view)
			}
			if name == "svelte" {
				assertContains(t, "svelte.config.js", readFile(t, dir, "svelte.config.js"), "vitePreprocess({ script: true })")
			} else if _, err := os.Stat(filepath.Join(dir, "svelte.config.js")); err == nil {
				t.Error("wrote svelte.config.js for vue")
			}
			assertContains(t, "admin/admin.go", readFile(t, dir, "admin/admin.go"), `ErrorPage("Error")`)

			before := snapshot(t, dir)
			client.Command("alfakit:install --no-npm").AssertSuccessful().
				AssertErrorOutputContains("Installing AlfaKit for " + name).
				AssertErrorOutputMissing("Created").AssertErrorOutputMissing("Updated")
			if after := snapshot(t, dir); after != before {
				t.Error("a second alfakit:install changed files")
			}
			client.Command("make:alfakit-panel team").AssertSuccessful()
			assertContains(t, "team/team.go", readFile(t, dir, "team/team.go"), `ErrorPage("Error")`)
		})
	}
}

func TestInstallDetectsTheRendererFromInertia(t *testing.T) {
	dir := newSkeleton(t)
	pkg := strings.Replace(readFile(t, dir, "package.json"), `"@inertiajs/react": "^3.8.0",`, `"@inertiajs/svelte": "^3.8.0",`, 1)
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}
	client := newClient(t, dir)

	client.Command("alfakit:install --no-npm").AssertSuccessful().AssertErrorOutputContains("Installing AlfaKit for svelte")
	assertContains(t, "package.json", readFile(t, dir, "package.json"), `"@alfakit/svelte": "`+AlfakitVersion+`"`)
	// No Error.svelte (Error.tsx is React's): the installer writes one, which the entry
	// registers and the panel renders errors with.
	assertContains(t, "Error.svelte", readFile(t, dir, renderers["svelte"].errorPage()), "{error.status}", "{error.message}", "border-e")
	assertContains(t, "admin/admin.go", readFile(t, dir, "admin/admin.go"), `ErrorPage("Error")`)
	assertContains(t, renderers["svelte"].entry, readFile(t, dir, renderers["svelte"].entry), "import Error from '../pages/Error.svelte';")
}

func TestInstallSwitchesTheRendererOnlyWithForce(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)
	client.Command("alfakit:install --no-npm").AssertSuccessful()

	client.Command("alfakit:install --no-npm --renderer=vue").AssertFailed().
		AssertErrorOutputContains("the panels use react").AssertErrorOutputContains("--renderer=vue --force")
	client.Command("alfakit:install --no-npm --renderer=angular").AssertFailed().AssertErrorOutputContains("`angular` is not a renderer")

	client.Command("alfakit:install --no-npm --renderer=vue --force").AssertSuccessful().
		AssertErrorOutputContains("resources/js/alfakit/app.tsx is the entry of another renderer")
	assertContains(t, "alfakit.html", readFile(t, dir, "resources/views/alfakit.html"), `{{vite "resources/js/alfakit/app.ts"}}`)
	assertContains(t, "alfakit.css", readFile(t, dir, "resources/css/alfakit.css"), "@alfakit/vue/styles.css")
	// Detected from the root view from now on, though package.json still has @alfakit/react.
	client.Command("alfakit:install --no-npm").AssertSuccessful().AssertErrorOutputContains("Installing AlfaKit for vue")
}

// TestSwitchingTheRendererKeepsAWorkingErrorPage switches a React install (whose panels
// render errors with resources/js/pages/Error.tsx) to Vue and to Svelte with --force. The
// panels keep ErrorPage("Error"), so the new renderer gets its own Error page, which its
// entry registers: without it every 404 was a blank page ("page component Error is not
// registered"). The installer says once what it did to vite.config.ts and warns once about
// the old entry.
func TestSwitchingTheRendererKeepsAWorkingErrorPage(t *testing.T) {
	for _, name := range []string{"vue", "svelte"} {
		t.Run(name, func(t *testing.T) {
			r := renderers[name]
			dir := newSkeleton(t)
			client := newClient(t, dir)
			client.Command("alfakit:install --no-npm").AssertSuccessful()
			client.Command("make:alfakit-panel team").AssertSuccessful()

			result := client.Command("alfakit:install --no-npm --force --renderer=" + name).AssertSuccessful().
				AssertErrorOutputContains("Created " + r.errorPage())
			assertContains(t, r.errorPage(), readFile(t, dir, r.errorPage()), "error.status", "error.message")
			assertContains(t, r.entry, readFile(t, dir, r.entry), "import Error from '../pages/Error."+r.extension+"';", "        Error,\n")
			for _, panel := range []string{"admin/admin.go", "team/team.go"} {
				assertContains(t, panel, readFile(t, dir, panel), `ErrorPage("Error")`)
			}
			output := result.Stdout + result.Stderr
			if n := strings.Count(output, "vite.config.ts"); n != 1 {
				t.Errorf("%d lines about vite.config.ts, want 1:\n%s", n, output)
			}
			assertContains(t, "output", result.Stderr, "Updated vite.config.ts")
			if n := strings.Count(output, "is the entry of another renderer"); n != 1 {
				t.Errorf("%d warnings about the old entry, want 1:\n%s", n, output)
			}
			assertContains(t, "vite.config.ts", readFile(t, dir, "vite.config.ts"), "'"+r.entry+"'", r.plugin.call)

			// A second run changes nothing, and a new panel uses the Error page too.
			before := snapshot(t, dir)
			client.Command("alfakit:install --no-npm").AssertSuccessful().AssertErrorOutputMissing("Updated").AssertErrorOutputMissing("Created")
			if after := snapshot(t, dir); after != before {
				t.Error("a second alfakit:install changed files")
			}
			client.Command("make:alfakit-panel shop").AssertSuccessful()
			assertContains(t, "shop/shop.go", readFile(t, dir, "shop/shop.go"), `ErrorPage("Error")`)
		})
	}
}

// TestInstallKeepsTheAppsErrorPage: an application's own Error.svelte is neither
// overwritten by a forced install nor written when an earlier install's entry is kept.
func TestInstallKeepsTheAppsErrorPage(t *testing.T) {
	dir := newSkeleton(t)
	r := renderers["svelte"]
	if err := os.WriteFile(filepath.Join(dir, r.errorPage()), []byte("<!-- Error -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	client := newClient(t, dir)
	client.Command("alfakit:install --no-npm").AssertSuccessful()
	client.Command("alfakit:install --no-npm --force --renderer=svelte").AssertSuccessful()
	if got := readFile(t, dir, r.errorPage()); got != "<!-- Error -->\n" {
		t.Errorf("Error.svelte was overwritten:\n%s", got)
	}
	assertContains(t, "admin/admin.go", readFile(t, dir, "admin/admin.go"), `ErrorPage("Error")`)

	// An install from before the Error page was written (an entry without it): a run
	// without --force leaves it all as it is.
	if err := os.Remove(filepath.Join(dir, r.errorPage())); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	client.Command("alfakit:install --no-npm").AssertSuccessful().AssertErrorOutputMissing("Created")
	if after := snapshot(t, dir); after != before {
		t.Error("alfakit:install without --force changed an earlier install")
	}
}

// snapshot is every file of dir with its contents, to compare runs.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var out strings.Builder
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			data, _ := os.ReadFile(path)
			out.WriteString(path + "\n" + string(data) + "\n")
		}
		return nil
	})
	return out.String()
}

func TestInstallRefusesBadPanelIDs(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)

	client.Command("alfakit:install --no-npm --panel=models").AssertFailed().AssertErrorOutputContains("can't be a panel id")
	client.Command("make:alfakit-panel Team").AssertFailed().AssertErrorOutputContains("can't be a panel id")
}

func TestMakePanelAddsASecondPanel(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)
	client.Command("alfakit:install --no-npm").AssertSuccessful()

	client.Command("make:alfakit-panel team --path=staff --brand=Staff").AssertSuccessful()
	assertContains(t, "team/team.go", readFile(t, dir, "team/team.go"), `NewPanel[models.User]("team")`, `Path("staff")`, `Brand("Staff")`)
	assertContains(t, "routes/web.go", readFile(t, dir, "routes/web.go"), "admin.Panel.Routes(route)", "team.Panel.Routes(route)", `"app/team"`)
}

func TestMakeCommandsNeedAPanel(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)

	client.Command("make:alfakit-resource Post").AssertFailed().AssertErrorOutputContains("No panel `admin` in admin/")
	client.Command("make:alfakit-page Reports").AssertFailed()
	client.Command("make:alfakit-widget Stats").AssertFailed()
	client.Command("make:alfakit-resource 1Post").AssertFailed().AssertErrorOutputContains("can't be a resource name")
}

func TestMakeResourceGeneratesFromTheTable(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)
	if err := createBlogTables(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.Command("alfakit:install --no-npm").AssertSuccessful()

	client.Command("make:alfakit-resource Post --generate --view").AssertSuccessful().
		AssertOutputContains("relation category (categories.name)")
	resource := readFile(t, dir, "admin/post_resource.go")
	assertContains(t, "admin/post_resource.go", resource,
		`var postSource = alfakit.NewTableSource("posts").`,
		`BelongsTo("category", "categories", "category_id", "name").`,
		`Cast("is_featured", alfakit.CastBoolean).`,
		"SoftDeletes()",
		`func (PostResource) RecordTitleAttribute() string { return "title" }`,
		`alfakit.NewSelect("category_id").Relationship("category", "name").Searchable().Preload(),`,
		`alfakit.NewTextInput("title").MaxLength(255).Required(),`,
		`alfakit.NewRichEditor("body").ColumnSpanFull(),`,
		`alfakit.NewTextarea("summary").ColumnSpanFull(),`,
		`alfakit.NewDatePicker("published_on"),`,
		`alfakit.NewDateTimePicker("published_at"),`,
		`alfakit.NewTimePicker("reminder"),`,
		`alfakit.NewTextInput("views").Integer().Required().Default(0),`,
		`alfakit.NewTextInput("price").Numeric(),`,
		`alfakit.NewToggle("is_featured"),`,
		`alfakit.NewTextInput("contact_email").Email().MaxLength(255).Unique("posts", "contact_email"),`,
		`alfakit.NewTextInput("website_url").URL().MaxLength(255),`,
		`alfakit.NewFileUpload("cover_image").Image().Disk("public"),`,
		`alfakit.NewColorPicker("accent_color"),`,
		`alfakit.NewTextColumn("category.name").Label("Category").Searchable().Sortable(),`,
		`alfakit.NewTextColumn("title").Searchable().Sortable(),`,
		`alfakit.NewTextColumn("contact_email").Searchable(),`,
		`alfakit.NewIconColumn("is_featured").Boolean(),`,
		`alfakit.NewImageColumn("cover_image"),`,
		`alfakit.NewSelectFilter("category_id").Relationship("category").Searchable().Preload(),`,
		`alfakit.NewTernaryFilter("is_featured"),`,
		`alfakit.NewTrashedFilter(),`,
		`func (PostResource) Infolist(s *alfakit.Scope) *alfakit.Infolist {`,
		`alfakit.NewTextEntry("body").HTML().ColumnSpanFull(),`,
	)
	// SQLite stores JSON as text, so only the other databases' `json` reads as a key-value.
	if testdb.Server() == "" {
		assertContains(t, "admin/post_resource.go", resource, `alfakit.NewTextarea("metadata").ColumnSpanFull(),`)
	} else {
		assertContains(t, "admin/post_resource.go", resource, `alfakit.NewKeyValue("metadata").ColumnSpanFull(),`,
			`Cast("metadata", alfakit.CastJSON).`, `alfakit.NewKeyValueEntry("metadata").ColumnSpanFull(),`)
	}
	if strings.Contains(resource, `"deleted_at"`) || strings.Contains(resource, `NewTextInput("id")`) {
		t.Errorf("the resource has deleted_at or id fields:\n%s", resource)
	}
	assertContains(t, "admin/admin.go", readFile(t, dir, "admin/admin.go"), "Resource(PostResource{})")

	// Again: nothing changes; with another name: registered once each.
	client.Command("make:alfakit-resource Post --generate --view").AssertSuccessful().AssertOutputContains("admin/post_resource.go: up to date")
	client.Command("make:alfakit-resource Category --generate").AssertSuccessful()
	panel := readFile(t, dir, "admin/admin.go")
	if strings.Count(panel, "PostResource{}") != 1 || strings.Count(panel, "CategoryResource{}") != 1 {
		t.Errorf("resources registered more than once:\n%s", panel)
	}

	client.Command("make:alfakit-resource Missing --generate").AssertFailed().AssertErrorOutputContains("the table `missings` doesn't exist")
}

func TestMakeResourceWithoutATable(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)
	client.Command("alfakit:install --no-npm").AssertSuccessful()

	client.Command("make:alfakit-resource BlogPostResource --soft-deletes").AssertSuccessful()
	assertContains(t, "admin/blog_post_resource.go", readFile(t, dir, "admin/blog_post_resource.go"),
		"type BlogPostResource struct{}", `alfakit.NewTableSource("blog_posts").`, `return "blog-posts"`, `return "blog post"`, "SoftDeletes()", "// alfakit.NewTextInput(\"name\").Required(),")
}

func TestMakeResourceRefusesAClash(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)
	client.Command("alfakit:install --no-npm").AssertSuccessful()
	if err := os.WriteFile(filepath.Join(dir, "admin/mine.go"), []byte("package admin\n\nvar postSource = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("make:alfakit-resource Post").AssertFailed().AssertErrorOutputContains("admin/mine.go already declares `postSource`")
}

func TestNestedResourceAndRelationManager(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)
	if err := createBlogTables(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.Command("alfakit:install --no-npm").AssertSuccessful()
	client.Command("make:alfakit-resource Post --generate").AssertSuccessful()

	client.Command("make:alfakit-relation-manager Post comments").AssertSuccessful()
	manager := readFile(t, dir, "admin/post_comments_relation_manager.go")
	assertContains(t, "the manager", manager,
		"func postCommentsRelationManager() *alfakit.RelationManager {",
		`alfakit.NewRelationManager("comments").ModelLabels("comment", "comments")`,
		`alfakit.NewTextInput("author_name").MaxLength(255).Required(),`,
		"func (PostResource) Relations() []*alfakit.RelationManager {")
	if strings.Contains(manager, `"post_id"`) {
		t.Errorf("the manager has the foreign key as a field:\n%s", manager)
	}
	assertContains(t, "post_resource.go", readFile(t, dir, "admin/post_resource.go"), `HasMany("comments", alfakit.NewTableSource("comments"), "post_id")`)
	client.Command("make:alfakit-relation-manager Post comments").AssertSuccessful()
	if strings.Count(readFile(t, dir, "admin/post_resource.go"), "HasMany(") != 1 {
		t.Error("the relationship was declared twice")
	}

	client.Command("make:alfakit-resource Comment --generate --nested=Post").AssertSuccessful()
	nested := readFile(t, dir, "admin/comment_resource.go")
	assertContains(t, "comment_resource.go", nested, `alfakit.ParentResource{Resource: "posts", Relationship: "comments"}`,
		"// CommentResource manages the comments table at /admin/posts/{record}/comments.")
	if strings.Contains(nested, `NewSelect("post_id")`) {
		t.Errorf("the nested resource has its parent's key as a field:\n%s", nested)
	}

	client.Command("make:alfakit-relation-manager Missing comments").AssertFailed().AssertErrorOutputContains("no MissingResource in admin/")
}

func TestMakePageAndWidget(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)
	client.Command("alfakit:install --no-npm").AssertSuccessful()

	client.Command("make:alfakit-page MonthlyReports").AssertSuccessful()
	assertContains(t, "page", readFile(t, dir, "admin/monthly_reports_page.go"), "type MonthlyReportsPage struct{}", `return "monthly-reports"`, `return "Monthly Reports"`)
	client.Command("make:alfakit-widget StatsOverviewWidget").AssertSuccessful()
	assertContains(t, "widget", readFile(t, dir, "admin/stats_overview_widget.go"), "func statsOverviewWidget() *alfakit.StatsOverviewWidget {", `NewStatsOverviewWidget("stats-overview")`)
	assertContains(t, "admin/admin.go", readFile(t, dir, "admin/admin.go"), "Page(MonthlyReportsPage{})", "Dashboard(alfakit.NewDashboard().Widgets(statsOverviewWidget()))")

	// Again: the widget is on the dashboard already, so nothing changes and nothing is asked.
	before := snapshot(t, dir)
	client.Command("make:alfakit-widget StatsOverviewWidget").AssertSuccessful().
		AssertOutputMissing("add statsOverviewWidget() to its Widgets").AssertOutputContains("statsOverviewWidget() is already on the panel")
	if after := snapshot(t, dir); after != before {
		t.Error("a second make:alfakit-widget changed files")
	}

	// A second widget: the panel has a dashboard now, so the command says where to add it.
	client.Command("make:alfakit-widget Sales").AssertSuccessful().AssertOutputContains("add salesWidget() to its Widgets")
}

func TestMakeUser(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)
	ctx := client.Context()
	client.Command("alfakit:install --no-npm").AssertSuccessful()
	if err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.Timestamps()
	}); err != nil {
		t.Fatal(err)
	}

	client.Command("make:alfakit-user --name=Ada --email=ada@example.com --password=secret").AssertSuccessful().
		AssertErrorOutputContains("User ada@example.com created.").AssertOutputContains("Sign in at /admin/login.")
	client.AssertDatabaseHas("users", db.Values{"name": "Ada", "email": "ada@example.com"})
	var row struct {
		Password        string  `db:"password"`
		EmailVerifiedAt *string `db:"email_verified_at"`
	}
	if err := db.Table("users").Select("password", "email_verified_at").WhereEq("email", "ada@example.com").FirstInto(ctx, &row); err != nil {
		t.Fatal(err)
	}
	if row.Password == "secret" || row.Password == "" || row.EmailVerifiedAt == nil {
		t.Errorf("the password is not hashed or the email is not verified: %+v", row)
	}

	client.Command("make:alfakit-user --name=Ada --email=ada@example.com --password=x").AssertFailed().AssertErrorOutputContains("already exists")
	client.Command("make:alfakit-user --name=Bob --email=nope --password=x").AssertFailed()
	client.Command("make:alfakit-user",
		laraveltest.Answer("Name", "Grace"),
		laraveltest.Answer("Email address", "grace@example.com"),
		laraveltest.Answer("Password", "secret"),
	).AssertSuccessful()
	client.AssertDatabaseHas("users", db.Values{"email": "grace@example.com"})
}

func TestDoctor(t *testing.T) {
	dir := newSkeleton(t)
	client := newClient(t, dir)

	client.Command("alfakit:doctor").AssertFailed().AssertErrorOutputContains("A panel exists: run `laravel alfakit:install`")

	client.Command("alfakit:install --no-npm").AssertSuccessful()
	if err := createBlogTables(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.Command("make:alfakit-resource Post --generate").AssertSuccessful()
	// Still missing: node_modules, the build, the users table.
	client.Command("alfakit:doctor").AssertFailed().
		AssertErrorOutputContains("The panels use @alfakit/react").
		AssertErrorOutputContains("@alfakit/react is installed: run `npm install`").
		AssertErrorOutputContains("The `users` table exists: run `laravel migrate`").
		AssertErrorOutputContains("The `admin` panel's routes are registered").
		AssertErrorOutputContains("The `admin` panel has a resource, page or dashboard").
		AssertErrorOutputContains("The `posts` table exists")

	// A build whose manifest lost the application's Error page (an entry from before 0.2.4
	// imported it statically) is a warning; the page in the manifest passes.
	manifest := filepath.Join(dir, "public/build/manifest.json")
	if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(contents string) {
		if err := os.WriteFile(manifest, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"resources/js/alfakit/app.tsx": {"file": "assets/app.js", "src": "resources/js/alfakit/app.tsx", "isEntry": true}}`)
	client.Command("alfakit:doctor").AssertFailed().
		AssertErrorOutputContains("The application's Error page is in the Vite manifest: resources/js/alfakit/app.tsx must import it lazily")
	write(`{"resources/js/alfakit/app.tsx": {"file": "assets/app.js", "src": "resources/js/alfakit/app.tsx", "isEntry": true},
		"resources/js/pages/Error.tsx": {"file": "assets/Error.js", "src": "resources/js/pages/Error.tsx", "isDynamicEntry": true}}`)
	client.Command("alfakit:doctor").AssertFailed().
		AssertErrorOutputContains("The frontend is built").
		AssertErrorOutputMissing("must import it lazily")
}

func TestDoctorChecksTheRenderer(t *testing.T) {
	for _, name := range []string{"vue", "svelte"} {
		t.Run(name, func(t *testing.T) {
			r := renderers[name]
			dir := newSkeleton(t)
			client := newClient(t, dir)
			client.Command("alfakit:install --no-npm --renderer=" + name).AssertSuccessful()

			result := client.Command("alfakit:doctor").AssertFailed().
				AssertErrorOutputContains("The panels use @alfakit/" + name).
				AssertErrorOutputContains("package.json requires " + r.plugin.pkg).
				AssertErrorOutputContains("Vite uses " + r.plugin.pkg).
				AssertErrorOutputContains("resources/views/alfakit.html loads the panel entry").
				AssertErrorOutputContains(r.entry + " calls createAlfakit() from @alfakit/" + name).
				AssertErrorOutputContains("@alfakit/" + name + " is installed: run `npm install`")
			if name == "vue" {
				result.AssertErrorOutputContains(r.typesShim() + " declares *.vue modules")
			}
			if name == "svelte" {
				result.AssertErrorOutputContains("svelte.config.js preprocesses TypeScript")
			}

			// Without the framework's plugin and its packages, doctor says how to fix them.
			vite := strings.Replace(readFile(t, dir, "vite.config.ts"), r.plugin.call+",", "", 1)
			vite = strings.Replace(vite, r.plugin.imports+";", "", 1)
			if err := os.WriteFile(filepath.Join(dir, "vite.config.ts"), []byte(vite), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(dir, r.entry)); err != nil {
				t.Fatal(err)
			}
			if name == "vue" {
				if err := os.Remove(filepath.Join(dir, r.typesShim())); err != nil {
					t.Fatal(err)
				}
				client.Command("alfakit:doctor").AssertFailed().
					AssertErrorOutputContains(r.typesShim() + " declares *.vue modules: TypeScript cannot follow")
			}
			client.Command("alfakit:doctor").AssertFailed().
				AssertErrorOutputContains("Vite uses " + r.plugin.pkg + ": add `" + r.plugin.imports + ";`").
				AssertErrorOutputContains(r.entry + " calls createAlfakit() from @alfakit/" + name + ": run `laravel alfakit:install`")
		})
	}
}

// TestGeneratedCodeCompiles runs every generator on a skeleton application, for each
// renderer, and builds and vets it against this module (a replace directive), as a fresh
// Laravel Go application would.
func TestGeneratedCodeCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("builds an application")
	}
	for _, name := range []string{"react", "vue", "svelte"} {
		t.Run(name, func(t *testing.T) { generateAndCompile(t, name, "") })
	}
	// Switched from React with --force, with no Error.svelte of the application's own.
	t.Run("svelte after react", func(t *testing.T) { generateAndCompile(t, "svelte", "react") })
}

// generateAndCompile installs the renderer (after the from renderer, with --force, when
// from is set; else with the application's own Error page in this renderer), generates every
// kind of file and vets the application.
func generateAndCompile(t *testing.T, renderer, from string) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go tool")
	}
	dir := newSkeleton(t)
	if renderer != "react" && from == "" {
		if err := os.WriteFile(filepath.Join(dir, renderers[renderer].errorPage()), []byte("<!-- Error -->\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	client := newClient(t, dir)
	if err := createBlogTables(client.Context()); err != nil {
		t.Fatal(err)
	}
	if from != "" {
		client.Command("alfakit:install --no-npm --renderer=" + from).AssertSuccessful()
		client.Command("make:alfakit-panel team").AssertSuccessful()
		client.Command("alfakit:install --no-npm --force --renderer=" + renderer).AssertSuccessful()
	} else {
		client.Command("alfakit:install --no-npm --renderer=" + renderer).AssertSuccessful()
		client.Command("make:alfakit-panel team").AssertSuccessful()
	}
	client.Command("make:alfakit-resource Tag --generate --view").AssertSuccessful()
	client.Command("make:alfakit-resource Post --generate --view").AssertSuccessful()
	client.Command("make:alfakit-resource Category --generate").AssertSuccessful()
	client.Command("make:alfakit-resource Comment --generate --nested=Post --panel=team").AssertSuccessful()
	client.Command("make:alfakit-resource Draft").AssertSuccessful()
	client.Command("make:alfakit-relation-manager Post comments").AssertSuccessful()
	client.Command("make:alfakit-page Reports").AssertSuccessful()
	client.Command("make:alfakit-widget StatsOverview").AssertSuccessful()

	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		command := exec.Command(goTool, args...)
		command.Dir = dir
		command.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, output)
		}
	}
	run("mod", "edit", "-require=github.com/alfasixbh/alfakit-go@v0.0.0", "-replace=github.com/alfasixbh/alfakit-go="+root)
	run("mod", "tidy")
	run("vet", "./...")
}
