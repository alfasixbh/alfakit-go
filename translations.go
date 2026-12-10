package alfakit

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// Translations are the application's own strings, as PHP reads them from the app's `lang`
// directory with `__()`: JSON strings per language (`lang/fr.json`, `{"Published at":
// "Publié le"}`) and groups of keyed lines (`lang/fr/posts.php`, read here from
// `fr/posts.json`: `{"fields": {"title": "Titre"}}` for the key `posts.fields.title`).
// AlfaKit's own strings are separate; the app's never replace them.
//
//	//go:embed lang
//	var lang embed.FS
//
//	panel.Translations(alfakit.MustLoadTranslations(lang, "lang"))
type Translations struct {
	// strings are the JSON strings by language, then by text.
	strings map[string]map[string]string
	// groups are the keyed lines by language, then by group (the file name).
	groups map[string]map[string]map[string]any
}

// NewTranslations returns an empty set of strings; add lines with AddStrings and AddGroup.
func NewTranslations() *Translations {
	return &Translations{strings: map[string]map[string]string{}, groups: map[string]map[string]map[string]any{}}
}

// LoadTranslations reads an app's strings from dir in fsys: `<locale>.json` files of JSON
// strings and `<locale>/<group>.json` files of keyed lines (nested objects, as PHP's
// language files return arrays). Other files are ignored.
func LoadTranslations(fsys fs.FS, dir string) (*Translations, error) {
	t := NewTranslations()
	if dir == "" {
		dir = "."
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			files, err := fs.ReadDir(fsys, path.Join(dir, name))
			if err != nil {
				return nil, err
			}
			for _, file := range files {
				group, ok := strings.CutSuffix(file.Name(), ".json")
				if file.IsDir() || !ok {
					continue
				}
				var lines map[string]any
				if err := readJSON(fsys, path.Join(dir, name, file.Name()), &lines); err != nil {
					return nil, err
				}
				t.AddGroup(name, group, lines)
			}
			continue
		}
		locale, ok := strings.CutSuffix(name, ".json")
		if !ok {
			continue
		}
		var lines map[string]string
		if err := readJSON(fsys, path.Join(dir, name), &lines); err != nil {
			return nil, err
		}
		t.AddStrings(locale, lines)
	}
	return t, nil
}

// MustLoadTranslations is LoadTranslations for a panel's definition: it panics when the
// files cannot be read, which happens at start-up, never on a request.
func MustLoadTranslations(fsys fs.FS, dir string) *Translations {
	t, err := LoadTranslations(fsys, dir)
	if err != nil {
		panic(err)
	}
	return t
}

func readJSON(fsys fs.FS, name string, into any) error {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("alfakit: %s: %w", name, err)
	}
	return nil
}

// AddStrings adds JSON strings of a language (`lang/<locale>.json`): text → translation.
func (t *Translations) AddStrings(locale string, lines map[string]string) *Translations {
	if t.strings[locale] == nil {
		t.strings[locale] = map[string]string{}
	}
	for text, line := range lines {
		t.strings[locale][text] = line
	}
	return t
}

// AddGroup adds a group of keyed lines of a language (`lang/<locale>/<group>.php`); nested
// maps make dotted keys (`posts.fields.title`).
func (t *Translations) AddGroup(locale, group string, lines map[string]any) *Translations {
	if t.groups[locale] == nil {
		t.groups[locale] = map[string]map[string]any{}
	}
	if t.groups[locale][group] == nil {
		t.groups[locale][group] = map[string]any{}
	}
	for key, line := range lines {
		t.groups[locale][group][key] = line
	}
	return t
}

// line is a key in a language, as Laravel's Translator::get finds it: the language's JSON
// string first (the key as written, dots and all), then the keyed line `group.item` in the
// language and then in the fallback language. Only text lines count.
func (t *Translations) line(locale, key string) (string, bool) {
	if t == nil {
		return "", false
	}
	if line, ok := t.strings[locale][key]; ok {
		return line, true
	}
	group, item, found := strings.Cut(key, ".")
	if !found {
		return "", false
	}
	for _, code := range []string{locale, FallbackLocale} {
		if line, ok := lookup(t.groups[code][group], item); ok {
			if text, isText := line.(string); isText {
				return text, true
			}
		}
	}
	return "", false
}
