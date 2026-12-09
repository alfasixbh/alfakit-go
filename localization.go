package alfakit

import (
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// LocaleSessionKey is the session key that keeps the language the user picked (as in PHP).
const LocaleSessionKey = "alfakit.locale"

// LocaleCookie remembers the picked language between sessions (as in PHP).
const LocaleCookie = "alfakit_locale"

// SwitcherPosition is where the language switcher shows.
type SwitcherPosition string

// The language switcher's positions.
const (
	SwitcherUserMenu SwitcherPosition = "user-menu"
	SwitcherTopbar   SwitcherPosition = "topbar"
	SwitcherBoth     SwitcherPosition = "both"
	SwitcherHidden   SwitcherPosition = "hidden"
)

// knownLocale is what lang/locales.json says of a language AlfaKit ships (from ICU).
type knownLocale struct {
	Label          string `json:"label"`
	Direction      string `json:"direction"`
	FirstDayOfWeek int    `json:"firstDayOfWeek"`
}

var knownLocales = sync.OnceValue(func() map[string]knownLocale {
	out := map[string]knownLocale{}
	if raw, err := langFiles.ReadFile("lang/locales.json"); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
})

var rtlLanguages = []string{"ar", "fa", "he", "ur", "ps", "sd", "ug", "yi", "dv", "ckb"}

// Locale is a language of a panel: `alfakit.NewLocale("ar")`. Its label, direction and first
// day of the week come from ICU data for the languages AlfaKit ships (lang/locales.json),
// unless set. PHP: Localization\Locale.
type Locale struct {
	code           string
	label          string
	direction      string
	firstDayOfWeek *int
}

// NewLocale returns a language by code (`ar`, `pt_BR`, `en-US`).
func NewLocale(code string) Locale { return Locale{code: NormalizeLocale(code)} }

// Label sets the name shown in the switcher (default: the language's own name, `العربية`).
func (l Locale) Label(label string) Locale { l.label = label; return l }

// RTL forces the text direction.
func (l Locale) RTL(rtl bool) Locale {
	l.direction = "ltr"
	if rtl {
		l.direction = "rtl"
	}
	return l
}

// FirstDayOfWeek sets the first day of the week: 0 = Sunday … 6 = Saturday.
func (l Locale) FirstDayOfWeek(day int) Locale {
	day = min(max(day, 0), 6)
	l.firstDayOfWeek = &day
	return l
}

// Code is the normalised code (`pt_BR`).
func (l Locale) Code() string { return l.code }

// Language is the language part of the code (`pt`).
func (l Locale) Language() string {
	language, _, _ := strings.Cut(l.code, "_")
	return language
}

// Tag is the BCP 47 tag (`pt-BR`).
func (l Locale) Tag() string { return strings.ReplaceAll(l.code, "_", "-") }

func (l Locale) known() (knownLocale, bool) {
	if known, ok := knownLocales()[l.code]; ok {
		return known, true
	}
	known, ok := knownLocales()[l.Language()]
	return known, ok
}

// LabelText is the name shown in the switcher.
func (l Locale) LabelText() string {
	if l.label != "" {
		return l.label
	}
	if known, ok := l.known(); ok {
		return known.Label
	}
	return l.code
}

// Direction is `ltr` or `rtl`.
func (l Locale) Direction() string {
	if l.direction != "" {
		return l.direction
	}
	if known, ok := l.known(); ok {
		if known.Direction == "rtl" {
			return "rtl"
		}
		return "ltr"
	}
	if slices.Contains(rtlLanguages, l.Language()) {
		return "rtl"
	}
	return "ltr"
}

// FirstDay is the first day of the week (0 = Sunday).
func (l Locale) FirstDay() int {
	if l.firstDayOfWeek != nil {
		return *l.firstDayOfWeek
	}
	if known, ok := l.known(); ok {
		return known.FirstDayOfWeek
	}
	return 1
}

// ToSchema is the contract's `LocaleSchema`.
func (l Locale) ToSchema() Map {
	return Map{"code": l.code, "tag": l.Tag(), "label": l.LabelText(), "direction": l.Direction()}
}

// NormalizeLocale is PHP's Locale::normalize: `en-us` → `en_US`, `zh-hans-cn` → `zh_Hans_CN`.
func NormalizeLocale(code string) string {
	parts := strings.FieldsFunc(strings.TrimSpace(code), func(r rune) bool { return r == '_' || r == '-' })
	if len(parts) == 0 {
		return ""
	}
	out := []string{strings.ToLower(parts[0])}
	for _, part := range parts[1:] {
		switch {
		case len(part) == 4 && strings.IndexFunc(part, func(r rune) bool { return !unicode.IsLetter(r) }) < 0:
			out = append(out, upperFirst(strings.ToLower(part)))
		case len(part) <= 3:
			out = append(out, strings.ToUpper(part))
		default:
			out = append(out, part)
		}
	}
	return strings.Join(out, "_")
}

// localization is a panel's languages, currency and time zone.
type localization struct {
	locales             []Locale
	defaultLocale       string
	switcher            *bool
	switcherPosition    SwitcherPosition
	detectBrowserLocale bool
	currency            string
	timezone            string
}

func newLocalization() localization {
	return localization{switcherPosition: SwitcherUserMenu, detectBrowserLocale: true, currency: "USD", timezone: "UTC"}
}

// all is the panel's languages; the default language alone when none are set.
func (l localization) all() []Locale {
	if len(l.locales) == 0 {
		return []Locale{NewLocale(cmpOr(l.defaultLocale, FallbackLocale))}
	}
	return l.locales
}

// fallback is the language used when nothing else picks one.
func (l localization) fallback() Locale {
	locales := l.all()
	preferred := NormalizeLocale(cmpOr(l.defaultLocale, FallbackLocale))
	for _, locale := range locales {
		if locale.code == preferred {
			return locale
		}
	}
	return locales[0]
}

func (l localization) hasSwitcher() bool {
	if l.switcher != nil {
		return *l.switcher
	}
	return len(l.all()) > 1
}

// match is the panel language that matches a code: exact, else the same language
// (`ar_BH` → `ar`, `pt` → `pt_BR`).
func (l localization) match(candidate string) (Locale, bool) {
	code := NormalizeLocale(candidate)
	if code == "" {
		return Locale{}, false
	}
	locales := l.all()
	language, _, _ := strings.Cut(code, "_")
	for _, want := range []func(Locale) bool{
		func(x Locale) bool { return x.code == code },
		func(x Locale) bool { return x.code == language },
		func(x Locale) bool { return x.Language() == language },
	} {
		for _, locale := range locales {
			if want(locale) {
				return locale, true
			}
		}
	}
	return Locale{}, false
}

// localeCandidates are what a request offers, first match wins (PHP LocaleResolver): the
// switcher's pick (cookie, then session), the user's preference, the cookie, then the
// browser's languages.
type localeCandidates struct {
	Cookie         string
	Picked         string
	UserPreference string
	AcceptLanguage string
}

// resolve picks the request's language.
func (l localization) resolve(c localeCandidates) Locale {
	var candidates []string
	if c.Picked != "" {
		candidates = append(candidates, cmpOr(c.Cookie, c.Picked), c.Picked)
	}
	candidates = append(candidates, c.UserPreference, c.Cookie)
	if l.detectBrowserLocale {
		candidates = append(candidates, browserLanguages(c.AcceptLanguage)...)
	}
	for _, candidate := range candidates {
		if locale, ok := l.match(candidate); ok {
			return locale
		}
	}
	return l.fallback()
}

// schema is `LocalizationSchema` for the request's language.
func (l localization) schema(current Locale, hasTopbar bool) Map {
	switcher := l.hasSwitcher()
	position := l.switcherPosition
	// Sidebar layouts without a top bar keep the button on phones' slim bar only, so desktop
	// users also get the user menu entry (as in PHP).
	if position == SwitcherTopbar && !hasTopbar {
		position = SwitcherBoth
	}
	locales := []Map{}
	if switcher {
		for _, locale := range l.all() {
			locales = append(locales, locale.ToSchema())
		}
	}
	m := current.ToSchema()
	m["fallbackLocale"] = FallbackLocale
	m["firstDayOfWeek"] = current.FirstDay()
	m["currency"] = l.currency
	m["timezone"] = l.timezone
	m["switcher"] = switcher
	m["switcherPosition"] = string(position)
	m["locales"] = locales
	return m
}

// browserLanguages reads Accept-Language by quality: `ar-BH,ar;q=0.9,en;q=0.8` →
// [ar_BH ar en].
func browserLanguages(header string) []string {
	type language struct {
		quality float64
		index   int
		code    string
	}
	var found []language
	for index, part := range strings.Split(header, ",") {
		pieces := strings.Split(strings.TrimSpace(part), ";")
		code := strings.TrimSpace(pieces[0])
		if code == "" || code == "*" {
			continue
		}
		quality := 1.0
		for _, piece := range pieces[1:] {
			if q, ok := strings.CutPrefix(strings.TrimSpace(piece), "q="); ok {
				if parsed, err := strconv.ParseFloat(q, 64); err == nil {
					quality = parsed
				}
			}
		}
		found = append(found, language{quality, index, NormalizeLocale(code)})
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].quality > found[j].quality })
	codes := make([]string, 0, len(found))
	for _, l := range found {
		codes = append(codes, l.code)
	}
	return codes
}

func cmpOr(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
