package resources

import (
	"io/fs"
	"strings"
	"testing"
)

// Each renderer has a root view that loads its entry, and an unknown one is refused.
func TestRootViewOfEachRenderer(t *testing.T) {
	entries := map[string]string{
		"":       "resources/js/app.tsx",
		"react":  "resources/js/app.tsx",
		"vue":    "resources/js/vue/app.ts",
		"svelte": "resources/js/svelte/app.ts",
	}
	for renderer, entry := range entries {
		view, err := fs.ReadFile(Views, rootView(renderer)+".html")
		if err != nil {
			t.Fatalf("%q: %v", renderer, err)
		}
		if !strings.Contains(string(view), `{{vite "`+entry+`"}}`) {
			t.Errorf("the %q root view does not load %s:\n%s", renderer, entry, view)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("an unknown renderer was accepted")
		}
	}()
	rootView("angular")
}
