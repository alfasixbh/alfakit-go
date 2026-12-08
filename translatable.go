package alfakit

import (
	"encoding/json"
	"slices"
	"strings"
)

// knownLocales are the languages a translatable field names in its own language, and
// whether they are written right to left.
var knownLocales = map[string]struct {
	label string
	rtl   bool
}{
	"ar": {"العربية", true}, "de": {"Deutsch", false}, "en": {"English", false}, "es": {"Español", false},
	"fa": {"فارسی", true}, "fr": {"Français", false}, "he": {"עברית", true}, "hi": {"हिन्दी", false},
	"id": {"Bahasa Indonesia", false}, "it": {"Italiano", false}, "ja": {"日本語", false}, "ko": {"한국어", false},
	"nl": {"Nederlands", false}, "pl": {"Polski", false}, "pt": {"Português", false}, "ru": {"Русский", false},
	"sv": {"Svenska", false}, "tr": {"Türkçe", false}, "uk": {"Українська", false}, "ur": {"اردو", true},
	"zh": {"中文", false},
}

// translatable is a text field edited once per language: its state is a map of locale code
// to text (`{"en": "Hello", "fr": "Bonjour"}`), stored as JSON (PHP CanBeTranslatable).
type translatable struct {
	locales         []string
	requiredLocales []string
}

func (t *translatable) setLocales(locales []string) {
	if len(locales) == 0 {
		locales = []string{"en"}
	}
	t.locales = locales
}

func (t *translatable) isTranslatable() bool { return len(t.locales) > 0 }

func (t *translatable) required(required bool) []string {
	if !required {
		return nil
	}
	if t.requiredLocales == nil {
		return t.locales[:1]
	}
	var kept []string
	for _, code := range t.requiredLocales {
		if slices.Contains(t.locales, code) {
			kept = append(kept, code)
		}
	}
	return kept
}

// translatableSchema replaces `required` by the locales' own flags.
func (t *translatable) translatableSchema(m Map, required bool) {
	if !t.isTranslatable() {
		return
	}
	needed := t.required(required)
	locales := []Map{}
	for _, code := range t.locales {
		label, direction := code, "ltr"
		if known, ok := knownLocales[code]; ok {
			label = known.label
			if known.rtl {
				direction = "rtl"
			}
		}
		var flag any
		if slices.Contains(needed, code) {
			flag = true
		}
		locales = append(locales, Map{"code": code, "tag": strings.ReplaceAll(code, "_", "-"), "label": label, "direction": direction, "required": flag})
	}
	m["translatable"] = Map{"locales": locales, "defaultLocale": t.locales[0]}
	delete(m, "required")
}

// translatableRules are `array` for the map and the field's rules for each locale.
func (t *translatable) translatableRules(field FieldRules) FieldRules {
	if !t.isTranslatable() {
		return field
	}
	needed := t.required(field.Required)
	rules := FieldRules{Label: field.Label}
	rules.Add(NewRule("array", isArray))
	for _, code := range t.locales {
		rules.Nest(code, FieldRules{Label: field.Label, Required: slices.Contains(needed, code), Rules: field.Rules})
	}
	return rules
}

// hydrateLocales reads a stored map (or its JSON); plain text is the first locale's.
func (t *translatable) hydrateLocales(value any) any {
	stored := map[string]any{}
	switch v := value.(type) {
	case map[string]any:
		stored = v
	case string:
		if err := json.Unmarshal([]byte(v), &stored); err != nil {
			stored = map[string]any{t.locales[0]: v}
		}
	case []byte:
		return t.hydrateLocales(string(v))
	}
	out := map[string]any{}
	for _, code := range t.locales {
		out[code] = stored[code]
	}
	return out
}

// dehydrateLocales keeps the filled locales, each cleaned; none is null.
func (t *translatable) dehydrateLocales(value any, clean func(any) any) any {
	stored, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	kept := map[string]any{}
	for _, code := range t.locales {
		if v := clean(stored[code]); v != nil && v != "" {
			kept[code] = v
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}
