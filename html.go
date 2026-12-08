package alfakit

import "html"

// HTMLString is markup the application trusts (`Illuminate\Support\HtmlString`): options
// that take text or markup send it as markup, where plain strings are escaped or sanitised.
type HTMLString string

// contentOf reads an option that takes text or markup: the text, and whether it is markup.
func contentOf(value any) (string, bool) {
	switch v := value.(type) {
	case HTMLString:
		return string(v), true
	case string:
		return v, false
	case nil:
		return "", false
	}
	text, _ := textOf(value)
	return text, false
}

// EscapeHTML is `e()`: `htmlspecialchars($text, ENT_QUOTES)`.
func EscapeHTML(text string) string { return html.EscapeString(text) }

// The functions below are placeholders port/layout-format replaces with ports of the PHP
// package's Support\Html and Support\Url (see the Rust port's html.rs).

// SanitizeHTML is `Html::sanitize()`: markup reduced to the package's allowlist.
func SanitizeHTML(markup string) string { return EscapeHTML(markup) }

// SanitizeURL is `Url::sanitize()`: the URL when it is safe to link to (http, https,
// mailto, tel, relative; or the given schemes), and false otherwise.
func SanitizeURL(url string, schemes ...string) (string, bool) { return url, true }

// DecodeEntities decodes HTML entities (`html_entity_decode`).
func DecodeEntities(text string) string { return html.UnescapeString(text) }

// SanitizeCSSColor is a CSS colour safe to put in a style (hex, rgb(), hsl(), named…), and
// false otherwise.
func SanitizeCSSColor(value any) (string, bool) {
	text, ok := value.(string)
	return text, ok
}
