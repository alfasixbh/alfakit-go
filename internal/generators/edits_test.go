package generators

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAddPackagesKeepsTheFileValidAndSorted(t *testing.T) {
	source := "{\n    \"private\": true,\n    \"dependencies\": {\n        \"react\": \"^19.3.0\",\n        \"vite\": \"^8\"\n    },\n    \"devDependencies\": {\n        \"typescript\": \"^5\"\n    }\n}\n"
	react := renderers["react"].packages
	updated, err := addPackages(source, react)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(updated), &parsed); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, updated)
	}
	if !strings.Contains(updated, "        \"@alfakit/react\": \""+AlfakitVersion+"\",\n        \"react\": \"^19.3.0\",\n        \"tw-animate-css\": \""+TwAnimateVersion+"\",\n        \"vite\": \"^8\"\n    },\n    \"devDependencies\"") {
		t.Errorf("unexpected package.json:\n%s", updated)
	}
	again, _ := addPackages(updated, react)
	if again != updated {
		t.Error("added the packages twice")
	}
	if _, err := addPackages("{}", react); err == nil {
		t.Error("a package.json without dependencies should ask for a manual edit")
	}
	if dev, _ := addPackages("{\n  \"devDependencies\": {\"@alfakit/react\": \"1\", \"tw-animate-css\": \"1\"}\n}", react); !strings.Contains(dev, "devDependencies") {
		t.Error("packages in devDependencies count")
	}
}

func TestAddViteInput(t *testing.T) {
	entry := renderers["react"].entry
	cases := map[string]string{
		"input: 'resources/js/app.tsx',":                            "input: ['resources/js/app.tsx', '" + entry + "'],",
		"input: ['resources/css/app.css', 'resources/js/app.tsx'],": "input: ['resources/css/app.css', 'resources/js/app.tsx', '" + entry + "'],",
		"input: [\n    \"resources/js/app.tsx\",\n],":               "input: [\n    \"resources/js/app.tsx\",\n    \"" + entry + "\",\n],",
	}
	for source, want := range cases {
		got, err := addViteInput(source, entry)
		if err != nil || got != want {
			t.Errorf("addViteInput(%q) = %q, %v; want %q", source, got, err, want)
		}
		if again, _ := addViteInput(got, entry); again != got {
			t.Errorf("added the entry twice: %q", again)
		}
	}
	if _, err := addViteInput("export default {}", entry); err == nil {
		t.Error("a config without inputs should ask for a manual edit")
	}
}

func TestAddViteInputTellsTheVueEntryFromReacts(t *testing.T) {
	source := "input: ['resources/js/app.tsx', 'resources/js/alfakit/app.tsx'],"
	got, err := addViteInput(source, renderers["vue"].entry)
	if want := "input: ['resources/js/app.tsx', 'resources/js/alfakit/app.tsx', 'resources/js/alfakit/app.ts'],"; err != nil || got != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

// starterVite is the plugins part of Laravel Go's vite.config.ts.
const starterVite = `import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import laravel from 'laravel-vite-plugin';
import { defineConfig, lazyPlugins } from 'vite-plus';

export default defineConfig({
    plugins: lazyPlugins(() => [
        laravel({
            input: ['resources/css/app.css', 'resources/js/app.tsx'],
        }),
        inertia(),
        react(),
        tailwindcss(),
    ]),
});
`

func TestAddVitePlugin(t *testing.T) {
	vue, err := addVitePlugin(starterVite, renderers["vue"].plugin)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"import react from '@vitejs/plugin-react';\nimport vue from '@vitejs/plugin-vue';\nimport laravel",
		"        react(),\n        vue(),\n        tailwindcss(),",
	} {
		if !strings.Contains(vue, part) {
			t.Errorf("missing %q:\n%s", part, vue)
		}
	}
	if again, _ := addVitePlugin(vue, renderers["vue"].plugin); again != vue {
		t.Error("added the plugin twice")
	}

	svelte, err := addVitePlugin(starterVite, renderers["svelte"].plugin)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"import inertia from '@inertiajs/vite';\nimport { svelte } from '@sveltejs/vite-plugin-svelte';\nimport tailwindcss",
		"        react(),\n        svelte(),\n",
	} {
		if !strings.Contains(svelte, part) {
			t.Errorf("missing %q:\n%s", part, svelte)
		}
	}

	// A plain `plugins: [` without semicolons or a framework plugin.
	plain := "import laravel from 'laravel-vite-plugin'\n\nexport default {\n  plugins: [\n    laravel({ input: [] }),\n  ],\n}\n"
	got, err := addVitePlugin(plain, renderers["vue"].plugin)
	if want := "import vue from '@vitejs/plugin-vue'\nimport laravel from 'laravel-vite-plugin'\n\nexport default {\n  plugins: [\n    vue(),\n    laravel({ input: [] }),\n  ],\n}\n"; err != nil || got != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
	if _, err := addVitePlugin("export default { plugins: [laravel()] }\n", renderers["vue"].plugin); err == nil {
		t.Error("plugins on one line should ask for a manual edit")
	}
	if _, err := addVitePlugin("export default {}", renderers["vue"].plugin); err == nil {
		t.Error("a config without plugins should ask for a manual edit")
	}
}

func TestDetectFromPackageJSON(t *testing.T) {
	cases := map[string]string{
		`{}`: "react",
		`{"dependencies": {"@inertiajs/react": "^3"}}`:                            "react",
		`{"dependencies": {"@inertiajs/vue3": "^3"}}`:                             "vue",
		`{"devDependencies": {"@inertiajs/svelte": "^3"}}`:                        "svelte",
		`{"dependencies": {"@inertiajs/react": "^3", "@inertiajs/vue3": "^3"}}`:   "vue",
		`{"dependencies": {"@inertiajs/react": "^3", "@alfakit/svelte": "^0.2"}}`: "svelte",
		`{"dependencies": {"@inertiajs/vue3": "^3", "@alfakit/react": "^0.2"}}`:   "react",
		`not json`: "react",
	}
	for source, want := range cases {
		if got := detectFromPackageJSON(source); got != want {
			t.Errorf("detectFromPackageJSON(%s) = %s; want %s", source, got, want)
		}
	}
}

func TestAddRoutes(t *testing.T) {
	source := "package routes\n\nimport \"go.laravel.com/routing\"\n\nfunc Web(r *routing.Router) {\n\tr.Get(\"/\", nil)\n}\n"
	updated, err := addRoutes(source, "app/admin", "admin.Panel.Routes")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"\t\"app/admin\"\n)", "admin.Panel.Routes(r)\n}"} {
		if !strings.Contains(updated, part) {
			t.Errorf("missing %q:\n%s", part, updated)
		}
	}
	if _, err := addRoutes("package routes\n", "app/admin", "admin.Panel.Routes"); err == nil {
		t.Error("routes without Web should ask for a manual edit")
	}
}

func TestNames(t *testing.T) {
	n, ok := newNames("BlogPostResource", "Resource")
	if !ok || n.studly != "BlogPost" || n.snake != "blog_post" || n.camel != "blogPost" || n.plural != "blog posts" || n.kebabPlural() != "blog-posts" {
		t.Errorf("%+v", n)
	}
	if _, ok := newNames("Po st!", "Resource"); ok {
		t.Error("accepted a bad name")
	}
	if kindOf("is_active", "integer") != kindBoolean || kindOf("body", "TEXT") != kindRichText || kindOf("notes", "longtext") != kindText || kindOf("avatar", "varchar(255)") != kindImage {
		t.Error("kindOf")
	}
}

func TestDefaultLiterals(t *testing.T) {
	cases := []struct {
		raw  string
		kind kind
		want string
	}{
		{"'draft'", kindString, `"draft"`},
		{"'it''s'::character varying", kindString, `"it's"`},
		{"draft", kindString, `"draft"`},
		{"0", kindBoolean, ""},
		{"'1'", kindBoolean, "true"},
		{"true", kindBoolean, "true"},
		{"(0)", kindInteger, "0"},
		{"1.50", kindDecimal, "1.5"},
		{"CURRENT_TIMESTAMP", kindString, ""},
		{"now()", kindString, ""},
		{"NULL", kindString, ""},
		{"''", kindString, ""},
		{"'2020-01-01'", kindDate, ""},
		{"'{}'", kindJSON, ""},
	}
	for _, c := range cases {
		if got := defaultLiteral(c.raw, c.kind); got != c.want {
			t.Errorf("defaultLiteral(%q, %s) = %q, want %q", c.raw, c.kind, got, c.want)
		}
	}
}

func TestPHPNameRules(t *testing.T) {
	cases := map[string]kind{"email_address": kindEmail, "profile_photo_path": kindImage, "brand_colour": kindColor, "website": kindURL, "password": kindPassword, "title": kindString}
	for name, want := range cases {
		if got := kindOf(name, "varchar(255)"); got != want {
			t.Errorf("kindOf(%q) = %s, want %s", name, got, want)
		}
	}
	if kindOf("metadata", "json") != kindJSON || kindOf("settings", "jsonb") != kindJSON {
		t.Error("json columns are not JSON")
	}
}

func TestWithArticle(t *testing.T) {
	for label, want := range map[string]string{"invoice": "an invoice", "post": "a post", "order item": "an order item", "Upload": "an Upload", "": ""} {
		if got := withArticle(label); got != want {
			t.Errorf("withArticle(%q) = %q, want %q", label, got, want)
		}
	}
}
