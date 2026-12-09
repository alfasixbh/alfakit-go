package alfakit

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// HTML in schemas: trusted markup ([HTMLString]), escaped text, the HTML sanitiser and URL
// checks. Mirrors the PHP package's Support\Html and Support\Url: plain strings are escaped
// (`Html::from()`), strings meant as HTML are sanitised with the same allowlist
// (`Html::defaultSanitizerConfig()`, Symfony's HTML sanitiser), and HTMLStrings are trusted
// unless asked otherwise. The sanitiser is a small allowlist tokenizer, not a spec-compliant
// HTML5 parser: anything it does not recognise as an allowed element, attribute or URL is
// dropped.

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
func EscapeHTML(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;").Replace(text)
}

// encodeHTML is Symfony's StringSanitizer::encodeHtmlEntities(): how the sanitiser writes
// text and attribute values back.
var encodeHTML = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#039;", "+", "&#43;", "=", "&#61;", "@", "&#64;", "`", "&#96;",
	"＜", "&#xFF1C;", "＞", "&#xFF1E;", "＋", "&#xFF0B;", "＝", "&#xFF1D;", "＠", "&#xFF20;", "｀", "&#xFF40;",
).Replace

// htmlEntities are the named entities the decoder knows (the ones markup and attacks use);
// others stay as written.
var htmlEntities = map[string]string{
	"amp": "&", "lt": "<", "gt": ">", "quot": `"`, "apos": "'", "nbsp": " ", "colon": ":", "Tab": "\t", "NewLine": "\n",
	"sol": "/", "bsol": `\`, "lpar": "(", "rpar": ")", "period": ".", "comma": ",", "semi": ";", "equals": "=", "num": "#",
	"excl": "!", "quest": "?", "percnt": "%", "plus": "+", "commat": "@", "copy": "©", "reg": "®", "hellip": "…", "mdash": "—",
	"ndash": "–", "lsquo": "‘", "rsquo": "’", "ldquo": "“", "rdquo": "”", "zwj": "‍", "zwnj": "‌",
}

// DecodeEntities decodes character references (`&amp;`, `&#x09;`, `&colon;`) like
// `html_entity_decode(…, ENT_QUOTES | ENT_HTML5)`.
func DecodeEntities(text string) string {
	var out strings.Builder
	rest := text
	for {
		start := strings.IndexByte(rest, '&')
		if start < 0 {
			break
		}
		out.WriteString(rest[:start])
		rest = rest[start:]
		replacement, end := "", -1
		if semi := strings.IndexByte(rest[1:], ';'); semi >= 0 && semi+1 <= 33 {
			end = semi + 1
			name := rest[1:end]
			ok := false
			if number, numeric := strings.CutPrefix(name, "#"); numeric {
				var code uint64
				var err error
				if hex, isHex := strings.CutPrefix(number, "x"); isHex {
					code, err = strconv.ParseUint(hex, 16, 32)
				} else if hex, isHex := strings.CutPrefix(number, "X"); isHex {
					code, err = strconv.ParseUint(hex, 16, 32)
				} else {
					code, err = strconv.ParseUint(number, 10, 32)
				}
				if err == nil && code <= unicode.MaxRune && (code < 0xD800 || code > 0xDFFF) {
					replacement, ok = string(rune(code)), true
				}
			} else {
				replacement, ok = htmlEntities[name]
			}
			if !ok {
				end = -1
			}
		}
		if end < 0 {
			out.WriteByte('&')
			rest = rest[1:]
			continue
		}
		out.WriteString(replacement)
		rest = rest[end+1:]
	}
	out.WriteString(rest)
	return out.String()
}

// safeURL is the URL when SanitizeURL allows it with the default schemes, else "".
func safeURL(url string) string {
	safe, _ := SanitizeURL(url)
	return safe
}

// allowedURLSchemes are the schemes `Url::sanitize()` allows by default.
var allowedURLSchemes = []string{"http", "https", "mailto", "tel"}

// SanitizeURL is `Url::sanitize()`: the trimmed URL when it is safe to put in an `href`
// (http, https, mailto, tel, relative; or the given schemes), and false otherwise
// (`javascript:`, `data:`, entity- or whitespace-obfuscated schemes, blank).
func SanitizeURL(url string, schemes ...string) (string, bool) {
	if len(schemes) == 0 {
		schemes = allowedURLSchemes
	}
	url = strings.TrimSpace(url)
	if url == "" || !isSafeURL(url, schemes) {
		return "", false
	}
	return url, true
}

// decodeNumeric decodes numeric character references with or without their semicolon.
func decodeNumeric(text string) string {
	var out strings.Builder
	for {
		start := strings.Index(text, "&#")
		if start < 0 {
			out.WriteString(text)
			return out.String()
		}
		out.WriteString(text[:start])
		rest := text[start+2:]
		hex := strings.HasPrefix(rest, "x") || strings.HasPrefix(rest, "X")
		digitsStart := 0
		if hex {
			digitsStart = 1
		}
		end := digitsStart
		for end < len(rest) && (rest[end] >= '0' && rest[end] <= '9' || hex && strings.ContainsRune("abcdefABCDEF", rune(rest[end]))) {
			end++
		}
		base := 10
		if hex {
			base = 16
		}
		code, err := strconv.ParseUint(rest[digitsStart:end], base, 32)
		if end == digitsStart || err != nil {
			out.WriteString("&#")
			text = rest
			continue
		}
		out.WriteRune(rune(code))
		text = strings.TrimPrefix(rest[end:], ";")
	}
}

func isIgnoredInScheme(r rune) bool {
	return r <= 0x20 || r == 0x7f || r >= 0x80 && r <= 0xa0 || r >= 0x2000 && r <= 0x200f || r >= 0x2028 && r <= 0x202f ||
		r >= 0x205f && r <= 0x206f || r == 0xfeff
}

func isSafeURL(url string, schemes []string) bool {
	probe := url
	for range 3 {
		// Browsers also decode numeric references without the semicolon
		// (`javascript&#0000058…`), which PHP's html_entity_decode() leaves: stricter than PHP.
		decoded := decodeNumeric(DecodeEntities(probe))
		if decoded == probe {
			break
		}
		probe = decoded
	}
	probe = strings.Map(func(r rune) rune {
		if isIgnoredInScheme(r) {
			return -1
		}
		return r
	}, probe)
	if len(probe) >= 2 && (probe[0] == '/' || probe[0] == '\\') && (probe[1] == '/' || probe[1] == '\\') {
		return slices.Contains(schemes, "https") || slices.Contains(schemes, "http")
	}
	before := probe
	if i := strings.IndexAny(probe, "/?#"); i >= 0 {
		before = probe[:i]
	}
	scheme, _, ok := strings.Cut(before, ":")
	if !ok {
		return true
	}
	scheme = strings.ToLower(scheme)
	if scheme == "" || scheme[0] < 'a' || scheme[0] > 'z' {
		return false
	}
	for _, r := range scheme {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '.' || r == '-') {
			return false
		}
	}
	return slices.Contains(schemes, scheme)
}

// sanitizeAttributeURL is Symfony's UrlSanitizer::sanitize() for `href`/`src` inside
// sanitised HTML.
func sanitizeAttributeURL(value string, schemes []string) (string, bool) {
	if value == "" || strings.Contains(value, `\`) {
		return "", false
	}
	lower := strings.ToLower(value)
	for _, prefix := range []string{"http:", "https:", "ftp:", "ws:", "wss:"} {
		if rest, ok := strings.CutPrefix(lower, prefix); ok {
			if !(len(rest) >= 3 && rest[0] == '/' && rest[1] == '/' && rest[2] != '/') {
				return "", false
			}
		}
	}
	if strings.HasPrefix(lower, "///") || strings.HasPrefix(value, " ") {
		return "", false
	}
	for _, r := range value {
		switch {
		case r == '\t', r == '\n', r == 0xb, r == 0xc, r == '\r', r == 0x85, r == 0xa0, r == 0x1680, r >= 0x2000 && r <= 0x200a,
			r >= 0x2028 && r <= 0x202f, r == 0x205f, r >= 0x2066 && r <= 0x2069, r == 0x3000, r == 0xfeff:
			return "", false
		}
	}
	value = strings.ReplaceAll(value, " ", "%20")
	index := strings.IndexByte(value, ':')
	if index < 0 || strings.ContainsAny(value[:index], "/?#") {
		return value, true
	}
	scheme := strings.ToLower(value[:index])
	if scheme == "" || !(scheme[0] >= 'a' && scheme[0] <= 'z') || !slices.Contains(schemes, scheme) {
		return "", false
	}
	switch scheme {
	case "blob", "chrome", "data", "file", "geo", "mailto", "maps", "tel", "sms":
	default:
		authority, ok := strings.CutPrefix(value[index+1:], "//")
		if !ok {
			return "", false
		}
		if i := strings.IndexAny(authority, "/?#"); i >= 0 {
			authority = authority[:i]
		}
		if authority == "" {
			return "", false
		}
	}
	return scheme + value[index:], true
}

var globalHTMLAttributes = []string{"title", "lang", "dir", "class"}

// allowedHTMLAttributes are the allowed elements and their own attributes
// (`Html::defaultSanitizerConfig()`).
func allowedHTMLAttributes(element string) ([]string, bool) {
	switch element {
	case "p", "h1", "h2", "h3", "h4", "h5", "h6":
		return []string{"style"}, true
	case "br", "hr", "pre", "code", "kbd", "samp", "var", "strong", "b", "em", "i", "u", "s", "strike", "sub", "sup", "small", "abbr", "cite",
		"dfn", "bdi", "bdo", "wbr", "ul", "dl", "dt", "dd", "figure", "figcaption", "table", "caption", "thead", "tbody", "tfoot", "tr", "summary":
		return nil, true
	case "div":
		return []string{"data-type", "data-id", "data-config"}, true
	case "span":
		return []string{"data-type", "data-id", "data-label", "style", "data-color"}, true
	case "blockquote", "q":
		return []string{"cite"}, true
	case "del", "ins":
		return []string{"cite", "datetime"}, true
	case "mark":
		return []string{"style", "data-color"}, true
	case "time":
		return []string{"datetime"}, true
	case "ol":
		return []string{"start", "reversed", "type"}, true
	case "li":
		return []string{"value"}, true
	case "a":
		return []string{"href", "target", "hreflang"}, true
	case "img":
		return []string{"src", "alt", "width", "height", "loading"}, true
	case "colgroup", "col":
		return []string{"span"}, true
	case "th":
		return []string{"colspan", "rowspan", "scope", "headers", "abbr", "style"}, true
	case "td":
		return []string{"colspan", "rowspan", "headers", "style"}, true
	case "details":
		return []string{"open", "data-type"}, true
	}
	return nil, false
}

var (
	voidElements    = []string{"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr"}
	rawTextElements = []string{"script", "style", "textarea", "title", "xmp", "iframe", "noembed", "noframes", "noscript", "plaintext"}
)

type htmlAttribute struct{ name, value string }

type htmlNode struct {
	text       string
	element    string // "" for a text node
	attributes []htmlAttribute
	children   []*htmlNode
}

// SanitizeHTML is `Html::sanitize()`: keeps the allowed elements and attributes, drops
// everything else (with its content), checks URLs, and adds
// `rel="noopener noreferrer nofollow"` to links.
func SanitizeHTML(markup string) string {
	if strings.TrimSpace(markup) == "" {
		return ""
	}
	if !strings.ContainsAny(markup, "<&") {
		return markup
	}
	var out strings.Builder
	for _, node := range parseHTML(markup) {
		renderHTML(node, &out)
	}
	return out.String()
}

func isASCIIAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// parseHTML tokenises markup into a tree: tags, attributes, text and raw-text elements.
// Comments, doctypes and processing instructions are dropped; unclosed elements close at
// the end.
func parseHTML(markup string) []*htmlNode {
	root := &htmlNode{}
	stack := []*htmlNode{root}
	top := func() *htmlNode { return stack[len(stack)-1] }
	push := func(n *htmlNode) { top().children = append(top().children, n) }

	position, textStart := 0, 0
	for position < len(markup) {
		if markup[position] != '<' {
			position++
			continue
		}
		rest := markup[position:]
		var next byte
		if len(rest) > 1 {
			next = rest[1]
		}
		if !(isASCIIAlpha(next) || next == '/' || next == '!' || next == '?') {
			position++
			continue
		}
		if position > textStart {
			push(&htmlNode{text: DecodeEntities(markup[textStart:position])})
		}
		if strings.HasPrefix(rest, "<!--") {
			if end := strings.Index(rest[4:], "-->"); end >= 0 {
				position += end + 7
			} else {
				position += len(rest)
			}
			textStart = position
			continue
		}
		if next == '!' || next == '?' {
			if end := strings.IndexByte(rest, '>'); end >= 0 {
				position += end + 1
			} else {
				position += len(rest)
			}
			textStart = position
			continue
		}
		name, attributes, selfClosing, closing, consumed, ok := parseHTMLTag(rest)
		if !ok {
			position++
			continue
		}
		position += consumed
		textStart = position
		if closing {
			for i := len(stack) - 1; i >= 1; i-- {
				if stack[i].element == name {
					stack = stack[:i]
					break
				}
			}
			continue
		}
		// HTML5 puts a `tr` written straight in a `table` into an implied `tbody`.
		if name == "tr" && top().element == "table" {
			body := &htmlNode{element: "tbody"}
			push(body)
			stack = append(stack, body)
		}
		node := &htmlNode{element: name, attributes: attributes}
		switch {
		case slices.Contains(rawTextElements, name):
			lower := strings.ToLower(markup[position:])
			end := strings.Index(lower, "</"+name)
			if end < 0 {
				end = len(lower)
			}
			node.children = []*htmlNode{{text: markup[position : position+end]}}
			position += end
			if gt := strings.IndexByte(markup[position:], '>'); gt >= 0 {
				position += gt + 1
			} else {
				position = len(markup)
			}
			textStart = position
			push(node)
		case selfClosing || slices.Contains(voidElements, name):
			push(node)
		default:
			push(node)
			stack = append(stack, node)
		}
	}
	if textStart < len(markup) {
		push(&htmlNode{text: DecodeEntities(markup[textStart:])})
	}
	return root.children
}

// parseHTMLTag parses `<name attr="v" …>` or `</name>` at the start of input.
func parseHTMLTag(input string) (name string, attributes []htmlAttribute, selfClosing, closing bool, consumed int, ok bool) {
	closing = len(input) > 1 && input[1] == '/'
	index := 1
	if closing {
		index = 2
	}
	start := index
	for index < len(input) && !isASCIISpace(input[index]) && input[index] != '>' && input[index] != '/' {
		index++
	}
	name = strings.ToLower(input[start:index])
	if name == "" {
		return "", nil, false, false, 0, false
	}
	if closing {
		if end := strings.IndexByte(input[index:], '>'); end >= 0 {
			return name, nil, false, true, index + end + 1, true
		}
		return name, nil, false, true, len(input), true
	}
	for {
		for index < len(input) && (isASCIISpace(input[index]) || input[index] == '/') {
			if input[index] == '/' && index+1 < len(input) && input[index+1] == '>' {
				selfClosing = true
			}
			index++
		}
		if index >= len(input) {
			return name, attributes, selfClosing, false, len(input), true
		}
		if input[index] == '>' {
			return name, attributes, selfClosing, false, index + 1, true
		}
		attributeStart := index
		for index < len(input) && !isASCIISpace(input[index]) && input[index] != '=' && input[index] != '>' && input[index] != '/' {
			index++
		}
		attribute := strings.ToLower(input[attributeStart:index])
		for index < len(input) && isASCIISpace(input[index]) {
			index++
		}
		value := ""
		if index < len(input) && input[index] == '=' {
			index++
			for index < len(input) && isASCIISpace(input[index]) {
				index++
			}
			if index < len(input) && (input[index] == '"' || input[index] == '\'') {
				quote := input[index]
				end := strings.IndexByte(input[index+1:], quote)
				if end < 0 {
					value, index = input[index+1:], len(input)
				} else {
					value, index = input[index+1:index+1+end], index+end+2
				}
			} else {
				start := index
				for index < len(input) && !isASCIISpace(input[index]) && input[index] != '>' {
					index++
				}
				value = input[start:index]
			}
		}
		if attribute != "" && !slices.ContainsFunc(attributes, func(a htmlAttribute) bool { return a.name == attribute }) {
			attributes = append(attributes, htmlAttribute{attribute, DecodeEntities(value)})
		}
	}
}

func renderHTML(node *htmlNode, out *strings.Builder) {
	if node.element == "" {
		out.WriteString(encodeHTML(node.text))
		return
	}
	own, allowed := allowedHTMLAttributes(node.element)
	if !allowed {
		// Not allowed (`script`, unknown elements): dropped with its content.
		return
	}
	var kept []htmlAttribute
	for _, attribute := range node.attributes {
		if !slices.Contains(globalHTMLAttributes, attribute.name) && !slices.Contains(own, attribute.name) {
			continue
		}
		if value, ok := sanitizeHTMLAttribute(node.element, attribute.name, attribute.value); ok {
			kept = append(kept, htmlAttribute{attribute.name, value})
		}
	}
	if node.element == "a" {
		kept = slices.DeleteFunc(kept, func(a htmlAttribute) bool { return a.name == "rel" })
		kept = append(kept, htmlAttribute{"rel", "noopener noreferrer nofollow"})
	}
	out.WriteString("<" + node.element)
	for _, attribute := range kept {
		out.WriteString(" " + encodeHTML(attribute.name) + `="` + encodeHTML(attribute.value) + `"`)
	}
	if slices.Contains(voidElements, node.element) {
		out.WriteString(" />")
		return
	}
	out.WriteByte('>')
	for _, child := range node.children {
		renderHTML(child, out)
	}
	out.WriteString("</" + node.element + ">")
}

func allDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, c := range []byte(text) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func sanitizeHTMLAttribute(element, attribute, value string) (string, bool) {
	switch {
	case attribute == "href" && element == "a", attribute == "cite":
		return sanitizeAttributeURL(value, allowedURLSchemes)
	case attribute == "src":
		value, ok := sanitizeAttributeURL(value, []string{"http", "https", "data"})
		if !ok {
			return "", false
		}
		lower := strings.ToLower(strings.TrimLeftFunc(value, unicode.IsSpace))
		if strings.HasPrefix(lower, "data:") {
			rest, isImage := strings.CutPrefix(lower, "data:image/")
			if !isImage {
				return "", false
			}
			for _, kind := range []string{"png", "jpg", "jpeg", "gif", "webp", "avif", "bmp", "svg+xml"} {
				if after, ok := strings.CutPrefix(rest, kind); ok && (strings.HasPrefix(after, ";") || strings.HasPrefix(after, ",")) {
					return value, true
				}
			}
			return "", false
		}
		return value, true
	case attribute == "class":
		var tokens []string
		for _, token := range strings.Fields(value) {
			if rest, ok := strings.CutPrefix(token, "alfakit-"); ok && rest != "" && strings.IndexFunc(rest, func(r rune) bool {
				return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-')
			}) < 0 {
				tokens = append(tokens, token)
			} else if rest, ok := strings.CutPrefix(token, "language-"); ok && rest != "" && strings.IndexFunc(rest, func(r rune) bool {
				return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '+' || r == '-')
			}) < 0 {
				tokens = append(tokens, token)
			}
		}
		return strings.Join(tokens, " "), len(tokens) > 0
	case attribute == "style":
		var kept []htmlAttribute
		for declaration := range strings.SplitSeq(value, ";") {
			property, propertyValue, ok := strings.Cut(declaration, ":")
			if !ok {
				continue
			}
			property = strings.ToLower(strings.TrimSpace(property))
			propertyValue = strings.TrimSpace(propertyValue)
			allowed := false
			switch property {
			case "color", "background-color":
				allowed = IsSafeColor(propertyValue)
			case "text-align":
				propertyValue = strings.ToLower(propertyValue)
				allowed = slices.Contains([]string{"start", "end", "center", "justify", "left", "right"}, propertyValue)
			}
			if allowed {
				kept = slices.DeleteFunc(kept, func(a htmlAttribute) bool { return a.name == property })
				kept = append(kept, htmlAttribute{property, propertyValue})
			}
		}
		parts := make([]string, len(kept))
		for i, d := range kept {
			parts[i] = d.name + ": " + d.value
		}
		return strings.Join(parts, "; "), len(kept) > 0
	case attribute == "data-color":
		return strings.TrimSpace(value), IsSafeColor(value)
	case (attribute == "width" || attribute == "height") && element == "img":
		value = strings.ToLower(strings.TrimSpace(value))
		number := strings.TrimSuffix(value, "px")
		integer, fraction, hasFraction := strings.Cut(number, ".")
		if allDigits(integer) && len(integer) <= 5 && (!hasFraction || allDigits(fraction)) {
			pixels, _ := strconv.Atoi(integer)
			return strconv.Itoa(pixels), pixels > 0 && pixels <= 10_000
		}
		percent, ok := strings.CutSuffix(value, "%")
		if !ok || len(percent) > 3 || !allDigits(percent) {
			return "", false
		}
		n, _ := strconv.Atoi(percent)
		return strconv.Itoa(n) + "%", n > 0 && n <= 100
	case attribute == "target":
		if slices.Contains([]string{"", "_blank", "_self", "_parent", "_top"}, strings.ToLower(value)) {
			return value, true
		}
		return "_blank", true
	}
	return value, true
}

func isASCIIAlphaText(text string) bool {
	for _, c := range []byte(text) {
		if !isASCIIAlpha(c) {
			return false
		}
	}
	return true
}

func isHex(text string) bool {
	for _, c := range []byte(text) {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// IsSafeColor is `Html::IsSafeColor()`: hex, `rgb()`/`hsl()` with plain numbers, or a
// colour keyword.
func IsSafeColor(color string) bool {
	color = strings.TrimSpace(color)
	if hex, ok := strings.CutPrefix(color, "#"); ok {
		return (len(hex) == 3 || len(hex) == 4 || len(hex) == 6 || len(hex) == 8) && isHex(hex)
	}
	lower := strings.ToLower(color)
	for _, function := range []string{"rgba(", "rgb(", "hsla(", "hsl("} {
		if rest, ok := strings.CutPrefix(lower, function); ok {
			if arguments, ok := strings.CutSuffix(rest, ")"); ok {
				return arguments != "" && len(arguments) <= 60 && strings.IndexFunc(arguments, func(r rune) bool {
					return !(r >= '0' && r <= '9' || strings.ContainsRune(" .%,/deg+-", r))
				}) < 0
			}
		}
	}
	return len(color) >= 3 && len(color) <= 20 && isASCIIAlphaText(color)
}

// SanitizeCSSColor is `CssColor::sanitize()`: a CSS colour safe to put in a style (hex, CSS
// colour functions with plain arguments, or a keyword), trimmed, and false otherwise.
func SanitizeCSSColor(value any) (string, bool) {
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	color := strings.TrimSpace(text)
	lower := strings.ToLower(color)
	if hex, ok := strings.CutPrefix(lower, "#"); ok {
		return color, (len(hex) == 3 || len(hex) == 4 || len(hex) == 6 || len(hex) == 8) && isHex(hex)
	}
	for _, function := range []string{"rgba", "rgb", "hsla", "hsl", "hwb", "lab", "lch", "oklab", "oklch"} {
		rest, ok := strings.CutPrefix(lower, function+"(")
		if !ok {
			continue
		}
		arguments, ok := strings.CutSuffix(rest, ")")
		if !ok {
			continue
		}
		if len(arguments) < 1 || len(arguments) > 80 {
			return "", false
		}
		parts := strings.FieldsFunc(arguments, func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == '/' })
		for _, part := range parts {
			if part == "none" {
				continue
			}
			valid := false
			for _, unit := range []string{"%", "deg", "rad", "turn", "grad", ""} {
				number, ok := strings.CutSuffix(part, unit)
				if ok && number != "" && strings.IndexFunc(number, func(r rune) bool {
					return !(r >= '0' && r <= '9' || r == '.' || r == '+' || r == '-')
				}) < 0 {
					valid = true
					break
				}
			}
			if !valid {
				return "", false
			}
		}
		return color, true
	}
	return color, len(color) >= 3 && len(color) <= 20 && isASCIIAlphaText(color)
}

// anchorTag and anchorHref find links and their `href` in sanitised HTML.
var (
	anchorTag  = regexp.MustCompile(`(?i)<a\b[^>]*>`)
	anchorHref = regexp.MustCompile(`(?is)\shref\s*=\s*(["'])(.*?)["']`)
)

// sanitizeHTMLLinks is SanitizeHTML, then drops the `href` of links whose scheme is not one
// of protocols (RichEditor `linkProtocols()`, PHP RichEditor::dropDisallowedLinks()); nil
// keeps the default schemes.
func sanitizeHTMLLinks(markup string, protocols []string) string {
	clean := SanitizeHTML(markup)
	if protocols == nil {
		return clean
	}
	return anchorTag.ReplaceAllStringFunc(clean, func(tag string) string {
		href := anchorHref.FindStringSubmatch(tag)
		if href == nil || isSafeURL(DecodeEntities(href[2]), protocols) {
			return tag
		}
		return strings.Replace(tag, href[0], "", 1)
	})
}

// StripTags removes HTML tags and comments from text and trims it, as PHP's
// `trim(strip_tags($text))` does; entities stay as they are.
func StripTags(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); {
		if text[i] != '<' {
			out.WriteByte(text[i])
			i++
			continue
		}
		if strings.HasPrefix(text[i:], "<!--") {
			end := strings.Index(text[i+4:], "-->")
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}
		// Skip to the tag's closing `>`, outside quoted attribute values.
		var quote byte
		j := i + 1
	tag:
		for ; j < len(text); j++ {
			switch c := text[j]; {
			case quote != 0:
				if c == quote {
					quote = 0
				}
			case c == '"' || c == '\'':
				quote = c
			case c == '>':
				break tag
			}
		}
		i = j + 1
	}
	return strings.TrimSpace(out.String())
}

// StripTagsState shows a rich text column's state as plain text, for
// TextColumn.FormatStateUsing: `NewTextColumn("body").FormatStateUsing(alfakit.StripTagsState)`.
func StripTagsState(c *Cell) any { return StripTags(c.Text()) }
