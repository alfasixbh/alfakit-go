package alfakit

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Display formatting of cell values: dates (PHP date() and Carbon isoFormat() patterns,
// "3 days ago"), numbers and money in a locale, character and word limits, Markdown and
// HTML. Number and money formatting know `en` (the default), `de`, `fr`, `es`, `it`, `nl`
// and `pt`; other locales format like `en`.

// parseDate reads a stored date (`2026-01-05 10:00:00`, `2026-01-05`, RFC 3339) as UTC.
func parseDate(value any) (time.Time, bool) {
	if t, ok := value.(time.Time); ok {
		return t, true
	}
	text := strings.TrimSpace(phpString(value))
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, text, time.UTC); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// inTimezone is the moment in a timezone (`UTC`, `Asia/Karachi`); an unknown name is UTC.
func inTimezone(t time.Time, name string) time.Time {
	location, err := time.LoadLocation(name)
	if err != nil {
		location = time.UTC
	}
	return t.In(location)
}

func hour12(t time.Time) int {
	if h := t.Hour() % 12; h != 0 {
		return h
	}
	return 12
}

func offsetText(t time.Time, colon bool) string {
	_, seconds := t.Zone()
	sign := '+'
	if seconds < 0 {
		sign, seconds = '-', -seconds
	}
	if colon {
		return fmt.Sprintf("%c%02d:%02d", sign, seconds/3600, seconds%3600/60)
	}
	return fmt.Sprintf("%c%02d%02d", sign, seconds/3600, seconds%3600/60)
}

// phpDate formats with a PHP date() pattern (`M j, Y H:i`).
func phpDate(t time.Time, format string) string {
	var out strings.Builder
	runes := []rune(format)
	for i := 0; i < len(runes); i++ {
		switch c := runes[i]; c {
		case 'd':
			fmt.Fprintf(&out, "%02d", t.Day())
		case 'D':
			out.WriteString(t.Weekday().String()[:3])
		case 'j':
			out.WriteString(strconv.Itoa(t.Day()))
		case 'l':
			out.WriteString(t.Weekday().String())
		case 'N':
			out.WriteString(strconv.Itoa((int(t.Weekday())+6)%7 + 1))
		case 'w':
			out.WriteString(strconv.Itoa(int(t.Weekday())))
		case 'S':
			out.WriteString(ordinalSuffix(t.Day()))
		case 'z':
			out.WriteString(strconv.Itoa(t.YearDay() - 1))
		case 'F':
			out.WriteString(t.Month().String())
		case 'M':
			out.WriteString(t.Month().String()[:3])
		case 'm':
			fmt.Fprintf(&out, "%02d", int(t.Month()))
		case 'n':
			out.WriteString(strconv.Itoa(int(t.Month())))
		case 't':
			out.WriteString(strconv.Itoa(time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()))
		case 'L':
			if y := t.Year(); y%4 == 0 && (y%100 != 0 || y%400 == 0) {
				out.WriteByte('1')
			} else {
				out.WriteByte('0')
			}
		case 'Y', 'o':
			out.WriteString(strconv.Itoa(t.Year()))
		case 'y':
			fmt.Fprintf(&out, "%02d", t.Year()%100)
		case 'a':
			out.WriteString(map[bool]string{true: "am", false: "pm"}[t.Hour() < 12])
		case 'A':
			out.WriteString(map[bool]string{true: "AM", false: "PM"}[t.Hour() < 12])
		case 'g':
			out.WriteString(strconv.Itoa(hour12(t)))
		case 'G':
			out.WriteString(strconv.Itoa(t.Hour()))
		case 'h':
			fmt.Fprintf(&out, "%02d", hour12(t))
		case 'H':
			fmt.Fprintf(&out, "%02d", t.Hour())
		case 'i':
			fmt.Fprintf(&out, "%02d", t.Minute())
		case 's':
			fmt.Fprintf(&out, "%02d", t.Second())
		case 'u':
			fmt.Fprintf(&out, "%06d", t.Nanosecond()/1000)
		case 'v':
			fmt.Fprintf(&out, "%03d", t.Nanosecond()/1e6)
		case 'e':
			out.WriteString(t.Location().String())
		case 'T', 'P':
			out.WriteString(offsetText(t, true))
		case 'O':
			out.WriteString(offsetText(t, false))
		case 'U':
			out.WriteString(strconv.FormatInt(t.Unix(), 10))
		case 'c':
			out.WriteString(phpDate(t, `Y-m-d\TH:i:sP`))
		case '\\':
			if i+1 < len(runes) {
				i++
				out.WriteRune(runes[i])
			}
		default:
			out.WriteRune(c)
		}
	}
	return out.String()
}

func ordinalSuffix(n int) string {
	switch {
	case n%100 >= 11 && n%100 <= 13:
		return "th"
	case n%10 == 1:
		return "st"
	case n%10 == 2:
		return "nd"
	case n%10 == 3:
		return "rd"
	}
	return "th"
}

var isoTokens = []string{"YYYY", "YY", "MMMM", "MMM", "MM", "Mo", "M", "DDDD", "DD", "Do", "D", "dddd", "ddd", "dd", "d",
	"HH", "H", "hh", "h", "mm", "m", "ss", "s", "A", "a", "ZZ", "Z"}

// isoDate formats with a Carbon isoFormat() pattern in English: the localized tokens (`LT`,
// `L`, `LL`, `LLL`, `LLLL` and the short forms) and the common ones (`YYYY`, `MMMM`, `DD`,
// `dddd`, `HH`, `h`, `mm`, `A`, …). Text in [brackets] is literal.
func isoDate(t time.Time, format string) string {
	expanded := map[string]string{
		"LT": "h:mm A", "LTS": "h:mm:ss A", "L": "MM/DD/YYYY", "l": "M/D/YYYY", "LL": "MMMM D, YYYY",
		"ll": "MMM D, YYYY", "LLL": "MMMM D, YYYY h:mm A", "lll": "MMM D, YYYY h:mm A",
		"LLLL": "dddd, MMMM D, YYYY h:mm A", "llll": "ddd, MMM D, YYYY h:mm A",
	}[format]
	if expanded == "" {
		expanded = format
	}
	var out strings.Builder
	rest := expanded
	for rest != "" {
		if strings.HasPrefix(rest, "[") {
			end := strings.IndexByte(rest, ']')
			if end < 0 {
				end = len(rest)
			}
			out.WriteString(rest[1:end])
			rest = rest[min(end+1, len(rest)):]
			continue
		}
		matched := false
		for _, token := range isoTokens {
			if !strings.HasPrefix(rest, token) {
				continue
			}
			matched = true
			ampm := t.Hour() < 12
			switch token {
			case "YYYY":
				out.WriteString(strconv.Itoa(t.Year()))
			case "YY":
				fmt.Fprintf(&out, "%02d", t.Year()%100)
			case "MMMM":
				out.WriteString(t.Month().String())
			case "MMM":
				out.WriteString(t.Month().String()[:3])
			case "MM":
				fmt.Fprintf(&out, "%02d", int(t.Month()))
			case "Mo":
				fmt.Fprintf(&out, "%d%s", int(t.Month()), ordinalSuffix(int(t.Month())))
			case "M":
				out.WriteString(strconv.Itoa(int(t.Month())))
			case "DDDD":
				fmt.Fprintf(&out, "%03d", t.YearDay())
			case "DD":
				fmt.Fprintf(&out, "%02d", t.Day())
			case "Do":
				fmt.Fprintf(&out, "%d%s", t.Day(), ordinalSuffix(t.Day()))
			case "D":
				out.WriteString(strconv.Itoa(t.Day()))
			case "dddd":
				out.WriteString(t.Weekday().String())
			case "ddd":
				out.WriteString(t.Weekday().String()[:3])
			case "dd":
				out.WriteString(t.Weekday().String()[:2])
			case "d":
				out.WriteString(strconv.Itoa(int(t.Weekday())))
			case "HH":
				fmt.Fprintf(&out, "%02d", t.Hour())
			case "H":
				out.WriteString(strconv.Itoa(t.Hour()))
			case "hh":
				fmt.Fprintf(&out, "%02d", hour12(t))
			case "h":
				out.WriteString(strconv.Itoa(hour12(t)))
			case "mm":
				fmt.Fprintf(&out, "%02d", t.Minute())
			case "m":
				out.WriteString(strconv.Itoa(t.Minute()))
			case "ss":
				fmt.Fprintf(&out, "%02d", t.Second())
			case "s":
				out.WriteString(strconv.Itoa(t.Second()))
			case "A":
				out.WriteString(map[bool]string{true: "AM", false: "PM"}[ampm])
			case "a":
				out.WriteString(map[bool]string{true: "am", false: "pm"}[ampm])
			case "ZZ":
				out.WriteString(offsetText(t, false))
			default:
				out.WriteString(offsetText(t, true))
			}
			rest = rest[len(token):]
			break
		}
		if !matched {
			r, size := utf8.DecodeRuneInString(rest)
			out.WriteRune(r)
			rest = rest[size:]
		}
	}
	return out.String()
}

// since is "3 days ago" or "2 weeks from now", as Carbon's diffForHumans().
func since(moment, now time.Time) string {
	seconds := now.Unix() - moment.Unix()
	future := seconds < 0
	if future {
		seconds = -seconds
	}
	days := seconds / 86400
	var count int64
	var unit string
	switch {
	case days >= 365:
		count, unit = days/365, "year"
	case days >= 30:
		count, unit = days/30, "month"
	case days >= 7:
		count, unit = days/7, "week"
	case days >= 1:
		count, unit = days, "day"
	case seconds >= 3600:
		count, unit = seconds/3600, "hour"
	case seconds >= 60:
		count, unit = seconds/60, "minute"
	default:
		count, unit = max(seconds, 1), "second"
	}
	if count != 1 {
		unit += "s"
	}
	if future {
		return fmt.Sprintf("%d %s from now", count, unit)
	}
	return fmt.Sprintf("%d %s ago", count, unit)
}

// numberStyle is how a locale writes numbers.
type numberStyle struct {
	decimal, group string
	symbolAfter    bool
}

func styleOf(locale string) numberStyle {
	language := strings.ToLower(strings.FieldsFunc(locale+"-", func(r rune) bool { return r == '-' || r == '_' })[0])
	switch language {
	case "de", "es", "it", "nl", "pt", "id", "tr", "da":
		return numberStyle{decimal: ",", group: ".", symbolAfter: true}
	case "fr", "nb", "no", "sv", "fi", "pl", "cs", "ru", "uk":
		return numberStyle{decimal: ",", group: " ", symbolAfter: true}
	}
	return numberStyle{decimal: ".", group: ","}
}

func roundHalfUp(number float64, places int) float64 {
	factor := math.Pow(10, float64(places))
	scaled := number * factor
	return math.Copysign(math.Round(math.Abs(scaled)+1e-9), scaled) / factor
}

// numberFormat is PHP's number_format(): exactly `places` decimals, grouped.
func numberFormat(number float64, places int, decimal, group string) string {
	rounded := roundHalfUp(number, places)
	text := strconv.FormatFloat(math.Abs(rounded), 'f', places, 64)
	integer, fraction, _ := strings.Cut(text, ".")
	var grouped strings.Builder
	for i, digit := range integer {
		if i > 0 && (len(integer)-i)%3 == 0 {
			grouped.WriteString(group)
		}
		grouped.WriteRune(digit)
	}
	out := grouped.String()
	if fraction != "" {
		out += decimal + fraction
	}
	if rounded < 0 {
		out = "-" + out
	}
	return out
}

// formatLocaleNumber is a number in a locale: fixed places, or at most maxPlaces (3 by default,
// like ICU) without trailing zeros. A negative argument means "not set".
func formatLocaleNumber(number float64, places, maxPlaces int, locale string) string {
	style := styleOf(locale)
	if places >= 0 && maxPlaces < 0 {
		return numberFormat(number, places, style.decimal, style.group)
	}
	limit := maxPlaces
	if limit < 0 {
		limit = 3
	}
	least := min(max(places, 0), limit)
	text := numberFormat(number, limit, style.decimal, style.group)
	if limit > least && strings.Contains(text, style.decimal) {
		keep := len(text) - (limit - least)
		for len(text) > keep && strings.HasSuffix(text, "0") {
			text = text[:len(text)-1]
		}
		text = strings.TrimSuffix(text, style.decimal)
	}
	return text
}

func currencyOf(code string) (string, int) {
	switch code {
	case "USD":
		return "$", 2
	case "EUR":
		return "€", 2
	case "GBP":
		return "£", 2
	case "JPY":
		return "¥", 0
	case "CNY":
		return "CN¥", 2
	case "INR":
		return "₹", 2
	case "PKR":
		return "Rs", 2
	case "KWD", "BHD", "OMR", "JOD", "TND":
		return code, 3
	case "CAD":
		return "CA$", 2
	case "AUD":
		return "A$", 2
	case "KRW":
		return "₩", 0
	case "BRL":
		return "R$", 2
	case "MXN":
		return "MX$", 2
	}
	return code, 2
}

// minorUnitDivisor is 100 for cents, 1 for yen, 1000 for fils.
func minorUnitDivisor(code string) float64 {
	_, decimals := currencyOf(code)
	return math.Pow(10, float64(decimals))
}

// formatMoney is money in a locale: `$1,234.50`, `1.234,50 €`; places < 0 keeps the
// currency's decimals.
func formatMoney(amount float64, code, locale string, places int) string {
	style := styleOf(locale)
	symbol, decimals := currencyOf(code)
	if places >= 0 {
		decimals = places
	}
	number := numberFormat(math.Abs(amount), decimals, style.decimal, style.group)
	sign := ""
	if amount < 0 && strings.ContainsFunc(number, func(r rune) bool { return r >= '1' && r <= '9' }) {
		sign = "-"
	}
	if style.symbolAfter {
		return sign + number + " " + symbol
	}
	return sign + symbol + number
}

// limitText is Laravel's Str::limit: at most limit characters, trailing space trimmed,
// then end.
func limitText(text string, limit int, end string) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return strings.TrimRightFunc(string([]rune(text)[:limit]), unicode.IsSpace) + end
}

// limitWords is Laravel's Str::words: the first words words, then end when some were cut.
func limitWords(text string, words int, end string) string {
	count, inWord, cut := 0, false, -1
	for i, r := range text {
		if unicode.IsSpace(r) {
			inWord = false
			continue
		}
		if !inWord {
			if count == words {
				cut = i
				break
			}
			inWord = true
			count++
		}
	}
	switch {
	case cut < 0:
		return text
	case words == 0:
		return end
	}
	return strings.TrimRightFunc(text[:cut], unicode.IsSpace) + end
}

// escapeHTML escapes text for HTML as PHP's e() does.
func escapeHTML(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;").Replace(text)
}

// decodeEntities decodes the HTML entities a browser would before reading a URL.
func decodeEntities(text string) string {
	for range 3 {
		decoded := decodeEntitiesOnce(text)
		if decoded == text {
			break
		}
		text = decoded
	}
	return text
}

func decodeEntitiesOnce(text string) string {
	var out strings.Builder
	rest := text
	for {
		start := strings.IndexByte(rest, '&')
		if start < 0 {
			break
		}
		out.WriteString(rest[:start])
		tail := rest[start+1:]
		end := strings.IndexByte(tail, ';')
		decoded := false
		if end >= 0 && end <= 10 {
			entity := tail[:end]
			var r rune = -1
			switch entity {
			case "colon":
				r = ':'
			case "amp":
				r = '&'
			case "lt":
				r = '<'
			case "gt":
				r = '>'
			case "quot":
				r = '"'
			case "apos":
				r = '\''
			case "Tab":
				r = '\t'
			case "NewLine":
				r = '\n'
			default:
				if hexDigits, ok := strings.CutPrefix(strings.Replace(entity, "#X", "#x", 1), "#x"); ok {
					if n, err := strconv.ParseUint(hexDigits, 16, 32); err == nil {
						r = rune(n)
					}
				} else if digits, ok := strings.CutPrefix(entity, "#"); ok {
					if n, err := strconv.ParseUint(digits, 10, 32); err == nil {
						r = rune(n)
					}
				}
			}
			if r >= 0 && utf8.ValidRune(r) {
				out.WriteRune(r)
				rest = tail[end+1:]
				decoded = true
			}
		}
		if !decoded {
			out.WriteByte('&')
			rest = tail
		}
	}
	out.WriteString(rest)
	return out.String()
}

// safeURL is the URL when it is safe to link (relative, http(s), mailto, tel), or "".
func safeURL(url string) string {
	trimmed := strings.TrimSpace(url)
	if trimmed == "" {
		return ""
	}
	probe := strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return -1
		}
		return r
	}, decodeEntities(trimmed)))
	scheme, _, found := strings.Cut(probe, ":")
	if found && !strings.ContainsAny(scheme, "/?#") {
		switch scheme {
		case "http", "https", "mailto", "tel":
			return trimmed
		}
		return ""
	}
	return trimmed
}

// markdown is Markdown as sanitised HTML: paragraphs, headings, lists, **strong**, *em*,
// `code`, [links](url) and line breaks. Raw HTML in the text is escaped.
func markdown(text string) string {
	var html strings.Builder
	var paragraph []string
	listTag := ""
	var items []string
	flushParagraph := func() {
		if len(paragraph) > 0 {
			lines := make([]string, len(paragraph))
			for i, line := range paragraph {
				lines[i] = markdownInline(line)
			}
			html.WriteString("<p>" + strings.Join(lines, "\n") + "</p>\n")
			paragraph = nil
		}
	}
	flushList := func() {
		if listTag != "" {
			html.WriteString("<" + listTag + ">\n")
			for _, item := range items {
				html.WriteString("<li>" + markdownInline(item) + "</li>\n")
			}
			html.WriteString("</" + listTag + ">\n")
			listTag, items = "", nil
		}
	}
	for line := range strings.Lines(text) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flushParagraph()
			flushList()
			continue
		}
		hashes := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
		if hashes >= 1 && hashes <= 6 && strings.HasPrefix(trimmed[hashes:], " ") {
			flushParagraph()
			flushList()
			fmt.Fprintf(&html, "<h%d>%s</h%d>\n", hashes, markdownInline(strings.TrimSpace(trimmed[hashes:])), hashes)
			continue
		}
		tag, item := "", ""
		for _, marker := range []string{"- ", "* ", "+ "} {
			if rest, ok := strings.CutPrefix(trimmed, marker); ok {
				tag, item = "ul", rest
				break
			}
		}
		if tag == "" {
			if number, rest, ok := strings.Cut(trimmed, ". "); ok && allDigits(number) {
				tag, item = "ol", rest
			}
		}
		if tag != "" {
			flushParagraph()
			if listTag != tag {
				flushList()
				listTag = tag
			}
			items = append(items, item)
			continue
		}
		flushList()
		paragraph = append(paragraph, trimmed)
	}
	flushParagraph()
	flushList()
	return html.String()
}

func markdownInline(text string) string {
	var out strings.Builder
	rest := escapeHTML(text)
scan:
	for rest != "" {
		if after, ok := strings.CutPrefix(rest, "`"); ok {
			if end := strings.IndexByte(after, '`'); end >= 0 {
				out.WriteString("<code>" + after[:end] + "</code>")
				rest = after[end+1:]
				continue
			}
		}
		for _, m := range [][2]string{{"**", "strong"}, {"__", "strong"}, {"*", "em"}, {"_", "em"}} {
			if after, ok := strings.CutPrefix(rest, m[0]); ok {
				if end := strings.Index(after, m[0]); end > 0 {
					out.WriteString("<" + m[1] + ">" + markdownPlain(after[:end]) + "</" + m[1] + ">")
					rest = after[end+len(m[0]):]
					continue scan
				}
			}
		}
		if after, ok := strings.CutPrefix(rest, "["); ok {
			if closeAt := strings.Index(after, "]("); closeAt >= 0 {
				if end := strings.IndexByte(after[closeAt+2:], ')'); end >= 0 {
					label, url := after[:closeAt], after[closeAt+2:closeAt+2+end]
					if safeURL(url) != "" {
						out.WriteString(`<a href="` + url + `">` + markdownPlain(label) + "</a>")
					} else {
						out.WriteString(label)
					}
					rest = after[closeAt+2+end+1:]
					continue
				}
			}
		}
		r, size := utf8.DecodeRuneInString(rest)
		out.WriteRune(r)
		rest = rest[size:]
	}
	return out.String()
}

func markdownPlain(text string) string {
	var out strings.Builder
	rest := text
	for rest != "" {
		matched := false
		for _, m := range [][2]string{{"**", "strong"}, {"*", "em"}} {
			if after, ok := strings.CutPrefix(rest, m[0]); ok {
				if end := strings.Index(after, m[0]); end > 0 {
					out.WriteString("<" + m[1] + ">" + after[:end] + "</" + m[1] + ">")
					rest = after[end+len(m[0]):]
					matched = true
					break
				}
			}
		}
		if !matched {
			r, size := utf8.DecodeRuneInString(rest)
			out.WriteRune(r)
			rest = rest[size:]
		}
	}
	return out.String()
}

// sanitizeHTML removes what makes HTML unsafe: script, style, iframe, object, embed and
// template elements (with their content), event-handler attributes and unsafe URLs.
func sanitizeHTML(html string) string {
	out := html
	for _, tag := range []string{"script", "style", "iframe", "object", "embed", "template"} {
		for {
			lower := strings.ToLower(out)
			start := strings.Index(lower, "<"+tag)
			if start < 0 {
				break
			}
			end := len(out)
			if closeAt := strings.Index(lower[start:], "</"+tag+">"); closeAt >= 0 {
				end = start + closeAt + len("</"+tag+">")
			} else if gt := strings.IndexByte(lower[start:], '>'); gt >= 0 {
				end = start + gt + 1
			}
			out = out[:start] + out[end:]
		}
	}
	var cleaned strings.Builder
	rest := out
	for {
		open := strings.IndexByte(rest, '<')
		if open < 0 {
			break
		}
		cleaned.WriteString(rest[:open])
		closeAt := strings.IndexByte(rest[open:], '>')
		if closeAt < 0 {
			cleaned.WriteString(escapeHTML(rest[open:]))
			rest = ""
			break
		}
		cleaned.WriteString(cleanTag(rest[open : open+closeAt+1]))
		rest = rest[open+closeAt+1:]
	}
	cleaned.WriteString(rest)
	return cleaned.String()
}

func cleanTag(tag string) string {
	inner := tag[1 : len(tag)-1]
	if strings.HasPrefix(inner, "/") || strings.HasPrefix(inner, "!") {
		return tag
	}
	name, attributes, _ := strings.Cut(inner, " ")
	if i := strings.IndexFunc(inner, unicode.IsSpace); i >= 0 {
		name, attributes = inner[:i], inner[i+1:]
	}
	var kept []string
	rest := strings.TrimSpace(attributes)
	for rest != "" {
		nameEnd := strings.IndexFunc(rest, func(r rune) bool { return r == '=' || r == '/' || unicode.IsSpace(r) })
		if nameEnd < 0 {
			nameEnd = len(rest)
		}
		attribute := rest[:nameEnd]
		rest = strings.TrimLeftFunc(rest[nameEnd:], unicode.IsSpace)
		value, hasValue := "", false
		if after, ok := strings.CutPrefix(rest, "="); ok {
			after = strings.TrimLeftFunc(after, unicode.IsSpace)
			hasValue = true
			if after != "" && (after[0] == '"' || after[0] == '\'') {
				end := strings.IndexByte(after[1:], after[0])
				if end < 0 {
					value, rest = after[1:], ""
				} else {
					value, rest = after[1:end+1], strings.TrimLeftFunc(after[end+2:], unicode.IsSpace)
				}
			} else {
				end := strings.IndexFunc(after, unicode.IsSpace)
				if end < 0 {
					end = len(after)
				}
				value, rest = after[:end], strings.TrimLeftFunc(after[end:], unicode.IsSpace)
			}
		} else if after, ok := strings.CutPrefix(rest, "/"); ok {
			rest = strings.TrimLeftFunc(after, unicode.IsSpace)
		}
		lower := strings.ToLower(attribute)
		if lower == "" || strings.HasPrefix(lower, "on") {
			continue
		}
		switch lower {
		case "href", "src", "action", "formaction", "xlink:href":
			if !hasValue || safeURL(value) == "" {
				continue
			}
		}
		if hasValue {
			kept = append(kept, attribute+`="`+strings.ReplaceAll(value, `"`, "&quot;")+`"`)
		} else {
			kept = append(kept, attribute)
		}
	}
	selfClosing := ""
	if strings.HasSuffix(strings.TrimRightFunc(inner, unicode.IsSpace), "/") {
		selfClosing = " /"
	}
	if len(kept) == 0 {
		return "<" + name + selfClosing + ">"
	}
	return "<" + name + " " + strings.Join(kept, " ") + selfClosing + ">"
}
