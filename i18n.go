package alfakit

import (
	"embed"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// AlfaKit's strings in every language it ships, converted from the PHP package's language
// files by lang/generate.php (English from packages/alfakit/resources/lang/en, the others
// from packages/translations/lang). Keys are `group.key…` as in PHP's
// `__('alfakit::group.key')`: `T("auth.login.title")`.
//
//go:embed lang/*.json
var langFiles embed.FS

// FallbackLocale is the language every other one falls back to, line by line.
const FallbackLocale = "en"

// bundles holds the parsed language files: static data embedded in the binary, parsed once
// on first use and never changed.
var bundles = sync.OnceValue(func() map[string]map[string]any {
	out := map[string]map[string]any{}
	entries, err := langFiles.ReadDir("lang")
	if err != nil {
		return out
	}
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".json")
		if name == "locales" {
			continue
		}
		raw, err := langFiles.ReadFile("lang/" + entry.Name())
		if err != nil {
			continue
		}
		var bundle map[string]any
		if json.Unmarshal(raw, &bundle) == nil {
			out[name] = bundle
		}
	}
	return out
})

// ShippedLocales are the language codes AlfaKit has strings for (`ar`, `pt_BR`…), sorted.
func ShippedLocales() []string {
	var codes []string
	for code := range bundles() {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

// bundleOf is a language's bundle: an exact match (`pt_BR`), else its language (`pt`).
func bundleOf(locale string) map[string]any {
	all := bundles()
	if bundle, ok := all[locale]; ok {
		return bundle
	}
	language, _, _ := strings.Cut(locale, "_")
	return all[language]
}

func lookupLine(bundle map[string]any, key string) (any, bool) {
	if bundle == nil {
		return nil, false
	}
	return lookup(bundle, key)
}

// Translator translates AlfaKit's strings into one language (the request's). The zero value
// translates into English.
type Translator struct {
	locale string
	app    *Translations
}

// NewTranslator returns a translator for a language code (`ar`, `pt_BR`).
func NewTranslator(locale string) Translator { return Translator{locale: locale} }

// WithTranslations returns a copy of the translator that also reads the app's own strings,
// for Translate.
func (t Translator) WithTranslations(app *Translations) Translator {
	t.app = app
	return t
}

// Translations are the app's own strings the translator reads, or nil.
func (t Translator) Translations() *Translations { return t.app }

// Translate is PHP's `__($key)` for the app's strings: the language's JSON string for the
// key, else the keyed line (`posts.fields.title`) in the language or English, with
// `:placeholders` replaced from name/value pairs. A key starting with `alfakit::` is one of
// AlfaKit's strings (T). A key no line has is returned as it is.
func (t Translator) Translate(key string, replace ...string) string {
	if own, ok := strings.CutPrefix(key, "alfakit::"); ok {
		return t.T(own, replace...)
	}
	if line, ok := t.app.line(t.Locale(), key); ok {
		return replacePlaceholders(line, replace)
	}
	return replacePlaceholders(key, replace)
}

// Locale is the translator's language code.
func (t Translator) Locale() string {
	if t.locale == "" {
		return FallbackLocale
	}
	return t.locale
}

// Get is the raw value of a key (a line or a whole group), in this language or English.
func (t Translator) Get(key string) (any, bool) {
	if value, ok := lookupLine(bundleOf(t.Locale()), key); ok {
		return value, true
	}
	return lookupLine(bundleOf(FallbackLocale), key)
}

// T is a line with its `:placeholders` replaced, from name/value pairs:
// `T("panel.resources.create.title", "label", "post")` → "Create post". A key no language
// has is returned as it is.
func (t Translator) T(key string, replace ...string) string {
	line, ok := t.Get(key)
	text, isText := line.(string)
	if !ok || !isText {
		return key
	}
	return replacePlaceholders(text, replace)
}

// Choice is a plural line (`{1} :count column|[2,*] :count columns`) for count, with
// `:count` and the other placeholders replaced.
func (t Translator) Choice(key string, count int, replace ...string) string {
	line, ok := t.Get(key)
	text, isText := line.(string)
	if !ok || !isText {
		return key
	}
	return replacePlaceholders(selectPlural(text, count), append(replace, "count", strconv.Itoa(count)))
}

// Group is a whole group (`ui`) in this language, as `alfakit.translations` carries it.
// PHP's `trans('alfakit::ui')` returns the language's own file; a language without the group
// gets English's.
func (t Translator) Group(group string) Map {
	if value, ok := lookupLine(bundleOf(t.Locale()), group); ok {
		if m, isMap := value.(map[string]any); isMap {
			return m
		}
	}
	if value, ok := lookupLine(bundleOf(FallbackLocale), group); ok {
		if m, isMap := value.(map[string]any); isMap {
			return m
		}
	}
	return Map{}
}

// T translates a key into English: for strings built where no request language is known.
func T(key string, replace ...string) string { return Translator{}.T(key, replace...) }

// selectPlural is Laravel's plural selection: explicit `{n}` and `[a,b]` / `[a,*]` ranges,
// else the first form for one and the second for any other count.
func selectPlural(line string, count int) string {
	forms := strings.Split(line, "|")
	for _, form := range forms {
		form = strings.TrimSpace(form)
		if rest, ok := strings.CutPrefix(form, "{"); ok {
			if number, text, found := strings.Cut(rest, "}"); found {
				if n, err := strconv.Atoi(strings.TrimSpace(number)); err == nil && n == count {
					return strings.TrimSpace(text)
				}
			}
		}
		if rest, ok := strings.CutPrefix(form, "["); ok {
			if bounds, text, found := strings.Cut(rest, "]"); found {
				if from, to, isRange := strings.Cut(bounds, ","); isRange && within(count, from, to) {
					return strings.TrimSpace(text)
				}
			}
		}
	}
	strip := func(form string) string {
		form = strings.TrimSpace(form)
		if strings.HasPrefix(form, "{") || strings.HasPrefix(form, "[") {
			if i := strings.IndexAny(form, "}]"); i >= 0 {
				return strings.TrimSpace(form[i+1:])
			}
		}
		return form
	}
	switch {
	case len(forms) == 1:
		return strip(forms[0])
	case count == 1:
		return strip(forms[0])
	default:
		return strip(forms[1])
	}
}

func within(count int, from, to string) bool {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from != "*" {
		n, err := strconv.Atoi(from)
		if err != nil || count < n {
			return false
		}
	}
	if to != "*" {
		n, err := strconv.Atoi(to)
		if err != nil || count > n {
			return false
		}
	}
	return true
}

// replacePlaceholders replaces `:name` with the value, `:Name` with it capitalised and
// `:NAME` upper-cased; longer names first, as Laravel does.
func replacePlaceholders(line string, pairs []string) string {
	type pair struct{ name, value string }
	var all []pair
	for i := 0; i+1 < len(pairs); i += 2 {
		all = append(all, pair{pairs[i], pairs[i+1]})
	}
	sort.SliceStable(all, func(i, j int) bool { return len(all[i].name) > len(all[j].name) })
	for _, p := range all {
		line = strings.NewReplacer(
			":"+strings.ToUpper(p.name), strings.ToUpper(p.value),
			":"+upperFirst(p.name), upperFirst(p.value),
			":"+p.name, p.value,
		).Replace(line)
	}
	return line
}
