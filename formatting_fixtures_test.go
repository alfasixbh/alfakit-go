package alfakit

import (
	"strconv"
	"testing"
	"time"
)

// The formatting helpers against the PHP package's (testdata/fixtures/state/formatting.json):
// ICU numbers and money (en, de, fr, hi_IN), minor units, URL and HTML sanitising, CSS
// colours, labels and Carbon formats.
//
// Skipped cases, and why:
//   - the ar, ja and pt_BR locales: their number and money conventions are not in
//     LocaleDataOf (they fall back to English);
//   - currency_symbol_name_*, currency_options_subset, currency_codes_count_and_sample:
//     currency names and the ISO 4217 list are not ported;
//   - file_size_*: file sizes are not ported;
//   - currency_format_default_currency_and_locale, currency_format_app_locale_de: they read
//     the application config (the Go port passes the locale and currency explicitly);
//   - currency_to_minor_units: Currency::toMinorUnits() is not ported (entries only read
//     minor units);
//   - html_to_text, html_markdown: Html::toText() and Markdown are not ported;
//   - record_state_get, enum_state: they belong to the infolist entries;
//   - carbon_formats_locale_de, carbon_formats_locale_ar: dates are English in every locale.

var formattingNumbers = []float64{0, 1234.5, -1234.5, 0.005, 1234567.891}

func mapNumbers(format func(float64) string) []string {
	out := make([]string, len(formattingNumbers))
	for i, n := range formattingNumbers {
		out[i] = format(n)
	}
	return out
}

func TestFormattingMatchesPHP(t *testing.T) {
	cases := loadCases(t, "state/formatting.json")
	checked := 0
	check := func(name string, got any) {
		t.Helper()
		checked++
		assertJSON(t, name, got, caseOf(t, cases, name)["json"])
	}

	for _, locale := range []string{"en", "de", "fr", "hi_IN"} {
		check("number_format_default_"+locale, mapNumbers(func(n float64) string { return FormatNumber(n, -1, -1, locale) }))
		check("number_format_precision_2_"+locale, mapNumbers(func(n float64) string { return FormatNumber(n, 2, -1, locale) }))
		check("number_format_max_precision_1_"+locale, mapNumbers(func(n float64) string { return FormatNumber(n, -1, 1, locale) }))
		for _, currency := range []string{"USD", "EUR", "JPY", "BHD", "INR"} {
			check("currency_format_"+currency+"_"+locale, mapNumbers(func(n float64) string { return FormatCurrency(n, currency, -1, locale) }))
		}
	}

	minor := func(amount int64, currency string) string {
		value := FromMinorUnits(amount, currency)
		number, err := strconv.ParseFloat(value, 64)
		if err != nil {
			t.Fatal(err)
		}
		return FormatCurrency(number, currency, -1, "en")
	}
	check("currency_format_minor_units", []string{minor(123456, "USD"), minor(123456, "JPY"), minor(123456, "BHD"), minor(-5, "USD"), minor(0, "USD")})

	decimals := map[string]int{}
	for _, code := range []string{"USD", "JPY", "BHD", "KWD", "CLP", "ISK", "XXX", "ZZZ"} {
		decimals[code] = CurrencyDecimals(code)
	}
	usd, _ := NormalizeCurrency("usd")
	decimals["usd"] = CurrencyDecimals(usd)
	check("currency_decimals", decimals)

	normalized := []any{}
	for _, code := range []string{" usd ", "eur", "US", "USDT", "12A"} {
		if value, ok := NormalizeCurrency(code); ok {
			normalized = append(normalized, value)
		} else {
			normalized = append(normalized, "InvalidArgumentException: ["+code+"] is not an ISO 4217 currency code.")
		}
	}
	check("currency_normalize", normalized)

	check("currency_from_minor_units", []string{
		FromMinorUnits(123456, "USD"), FromMinorUnits(5, "USD"), FromMinorUnits(-5, "USD"), FromMinorUnits(-123456, "BHD"),
		FromMinorUnits(7, "BHD"), FromMinorUnits(1234, "JPY"), FromMinorUnits(0, "USD"),
	})

	check("html_from", []any{EscapeHTML(`a < b & "c"`), "<b>x</b>", nil, EscapeHTML("12"), EscapeHTML("it's")})

	optional := func(value string, ok bool) any {
		if !ok {
			return nil
		}
		return value
	}
	urls := []string{
		"https://e.com", "http://e.com", "/rel", "rel/path", "#frag", "?q=1", "mailto:a@b.c", "tel:+1", "ftp://e.com", "javascript:alert(1)", "JaVaScRiPt:x", " java\tscript:x",
		"​javascript:x", "javascript&colon;x", "javascript&amp;colon;x", "//e.com", `/\e.com`, "data:text/html,x", "vbscript:x", "", "   ", "a:b/c", "https:", "x?y:z",
	}
	sanitized := []any{}
	for _, url := range urls {
		sanitized = append(sanitized, optional(SanitizeURL(url)))
	}
	check("url_sanitize", sanitized)
	check("url_sanitize_custom_schemes", []any{
		optional(SanitizeURL("ftp://e.com", "ftp")), optional(SanitizeURL("//e.com", "mailto")), optional(SanitizeURL("https://e.com", "mailto")),
	})

	check("html_sanitize", []string{
		SanitizeHTML(`<p onclick="x()">Hi <script>alert(1)</script><a href="javascript:alert(1)">j</a> <a href="https://e.com" target="_blank">e</a></p>`),
		SanitizeHTML(`<img src="https://e.com/a.png" onerror="x()"><img src="data:image/png;base64,AAAA"><iframe src="https://e.com"></iframe>`),
		SanitizeHTML(`<span style="color:red;background:url(x)">s</span><mark>m</mark><table><tr><td colspan="2">t</td></tr></table>`),
		SanitizeHTML(`<h1 class="x" id="y">h</h1><ul><li>a</li></ul><pre><code class="language-php">x</code></pre>`),
		SanitizeHTML(""),
	})

	colors := []any{
		"#abc", "#abcd", "#aabbcc", "#aabbccdd", "#abcde", "rgb(1,2,3)", "rgba(1, 2, 3, 0.5)", "rgb(1 2 3 / 50%)", "hsl(120deg 50% 50%)", "hwb(1 2% 3%)", "lab(50% 40 59.5)",
		"oklch(0.7 0.1 none)", "color(srgb 1 0 0)", "red", "transparent", "currentColor", "a", "verylongcolornamethatexceeds", "rgb(calc(1),2,3)", "rgb(1,2,3);x", "var(--a)", 12,
		nil, " blue ",
	}
	sanitizedColors := []any{}
	for _, color := range colors {
		sanitizedColors = append(sanitizedColors, optional(SanitizeCSSColor(color)))
	}
	check("css_color_sanitize", sanitizedColors)

	labels := []string{}
	for _, name := range []string{
		"name", "first_name", "firstName", "author.name", "author.title", "category_id", "author_uuid", "userId", "api_key", "html_url", "meta.seo_title", "iban", "is_vat_registered",
		"created_at", "kebab-case-name", "a__b", "_id", "address.street.line_1", "x.label",
	} {
		labels = append(labels, LabelFromName(name, true))
	}
	check("labels_from_name", labels)
	check("labels_from_name_form_field", []string{LabelFromName("author.name", false), LabelFromName("meta.seo_title", false), LabelFromName("items.0.price", false)})

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	parsed, ok := ParseDate("2026-03-02 22:30:00", time.UTC, now)
	if !ok {
		t.Fatal("ParseDate failed")
	}
	dubai, err := time.LoadLocation("Asia/Dubai")
	if err != nil {
		t.Fatal(err)
	}
	shown := parsed.In(dubai)
	carbon := map[string]any{}
	for key, value := range caseOf(t, cases, "carbon_formats_used_by_entries")["json"].(map[string]any) {
		carbon[key] = value
	}
	carbon["M j, Y"] = PHPDate(shown, "M j, Y")
	carbon["M j, Y H:i"] = PHPDate(shown, "M j, Y H:i")
	carbon["H:i"] = PHPDate(shown, "H:i")
	carbon["L"] = ISOFormat(shown, "L", "en")
	carbon["LLL"] = ISOFormat(shown, "LLL", "en")
	carbon["LT"] = ISOFormat(shown, "LT", "en")
	carbon["diff"] = DiffForHumans(shown, now)
	carbon["json"] = `"` + PHPDate(parsed.UTC(), `Y-m-d\TH:i:s.u\Z`) + `"`
	carbon["string"] = PHPDate(shown, "Y-m-d H:i:s")
	check("carbon_formats_used_by_entries", carbon)

	if checked < 30 {
		t.Errorf("only %d cases checked", checked)
	}
}

func TestDatesParseAndFormat(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for text, want := range map[string]string{
		"2026-03-02":                  "2026-03-02T00:00:00+00:00",
		"2026-03-02T22:30:00.000000Z": "2026-03-02T22:30:00+00:00",
		"2026-03-02T22:30:00+04:00":   "2026-03-02T22:30:00+04:00",
		"17:45:00":                    "2026-12-08T17:45:00+00:00",
	} {
		got, ok := ParseDate(text, time.UTC, now)
		if !ok || PHPDate(got, "c") != want {
			t.Errorf("ParseDate(%q) = %s, %v; want %s", text, PHPDate(got, "c"), ok, want)
		}
	}
	if _, ok := ParseDate("not a date", time.UTC, now); ok {
		t.Error("ParseDate accepted text")
	}
	if got := ISOFormat(time.Date(2026, 3, 3, 2, 30, 0, 0, time.UTC), "dddd D MMMM YYYY [at] LT", "en"); got != "Tuesday 3 March 2026 at 2:30 AM" {
		t.Errorf("ISOFormat = %q", got)
	}
	if got := DiffForHumans(now.Add(3*time.Hour), now); got != "3 hours from now" {
		t.Errorf("DiffForHumans = %q", got)
	}
	if got := DiffForHumans(now.AddDate(0, 0, -15), now); got != "2 weeks ago" {
		t.Errorf("DiffForHumans = %q", got)
	}
}

func TestLimitsText(t *testing.T) {
	for _, c := range [][2]string{
		{LimitText("The quick brown fox", 10, "…"), "The quick…"},
		{LimitText("Zoë – naïve café ☕ déjà vu", 8, "…"), "Zoë – na…"},
		{LimitText("short", 10, "…"), "short"},
		{LimitWords("The quick brown fox jumps", 3, "…"), "The quick brown…"},
		{LimitWords("one two", 3, "…"), "one two"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
}

func TestResolvesIcons(t *testing.T) {
	for icon, want := range map[string]string{
		"heroicon-o-user":       "user",
		"heroicon-s-x-mark":     "x",
		"heroicon-o-not-a-real": "circle-help",
		"lucide-star":           "star",
		"alfakit::actions.edit": "pencil",
		"actions::edit":         "pencil",
		"pencil":                "pencil",
		"  ":                    "",
	} {
		if got := ResolveIcon(icon); got != want {
			t.Errorf("ResolveIcon(%q) = %q, want %q", icon, got, want)
		}
	}
}

func TestSanitizesHTML(t *testing.T) {
	for _, c := range [][2]string{
		{SanitizeHTML(`<p onclick="x()">Hi</p><script>alert(1)</script>`), "<p>Hi</p>"},
		{SanitizeHTML("a & b"), "a &amp; b"},
		{SanitizeHTML("<br>"), "<br />"},
		{EscapeHTML(`<a href="x">it's</a>`), "&lt;a href=&quot;x&quot;&gt;it&#039;s&lt;/a&gt;"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
	if _, ok := SanitizeURL("java&#x09;script&colon;alert(1)"); ok {
		t.Error("an obfuscated javascript: URL passed")
	}
	if got, ok := SanitizeURL("日本/ページ"); !ok || got != "日本/ページ" {
		t.Error("a relative URL was refused")
	}
}
