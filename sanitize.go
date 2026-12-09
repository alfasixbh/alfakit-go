package alfakit

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// SanitizeHTML removes scripts, event handlers, unsafe URLs and unknown elements from HTML,
// as the PHP package's Html::sanitize does with its default configuration (Symfony's
// HtmlSanitizer): text formatting, headings, lists, quotes, code, tables, links (http,
// https, mailto, tel, relative), images (http, https, relative, `data:image/*`), details,
// the rich editor's markers, and inline `style` limited to colours and alignment. Unknown
// elements are unwrapped; script, style and similar elements are dropped with their content.
func SanitizeHTML(source string) string { return sanitizeHTML(source, nil) }

// sanitizeHTML is SanitizeHTML with the link protocols an editor allows (nil: the default).
func sanitizeHTML(source string, protocols []string) string {
	if strings.TrimSpace(source) == "" {
		return ""
	}
	if !strings.ContainsAny(source, "<&") {
		return source
	}
	if protocols == nil {
		protocols = []string{"http", "https", "mailto", "tel"}
	}
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(source), body)
	if err != nil {
		return ""
	}
	var out strings.Builder
	for _, node := range nodes {
		renderSanitized(&out, node, protocols)
	}
	return out.String()
}

var sanitizerGlobal = []string{"title", "lang", "dir", "class"}

var sanitizerElements = func() map[string][]string {
	aligned := []string{"style"}
	coloured := []string{"style", "data-color"}
	elements := map[string][]string{
		"p": aligned, "br": nil, "hr": nil, "div": {"data-type", "data-id", "data-config"},
		"span": append([]string{"data-type", "data-id", "data-label"}, coloured...), "blockquote": {"cite"}, "pre": nil, "code": nil,
		"kbd": nil, "samp": nil, "var": nil, "strong": nil, "b": nil, "em": nil, "i": nil, "u": nil,
		"s": nil, "strike": nil, "del": {"cite", "datetime"}, "ins": {"cite", "datetime"}, "sub": nil,
		"sup": nil, "small": nil, "mark": coloured, "abbr": nil, "cite": nil, "q": {"cite"}, "dfn": nil,
		"time": {"datetime"}, "bdi": nil, "bdo": nil, "wbr": nil,
		"h1": aligned, "h2": aligned, "h3": aligned, "h4": aligned, "h5": aligned, "h6": aligned,
		"ul": nil, "ol": {"start", "reversed", "type"}, "li": {"value"}, "dl": nil, "dt": nil, "dd": nil,
		"a":   {"href", "target", "hreflang"},
		"img": {"src", "alt", "width", "height", "loading"}, "figure": nil, "figcaption": nil,
		"table": nil, "caption": nil, "colgroup": {"span"}, "col": {"span"}, "thead": nil, "tbody": nil,
		"tfoot": nil, "tr": nil, "th": append([]string{"colspan", "rowspan", "scope", "headers", "abbr"}, aligned...),
		"td":      append([]string{"colspan", "rowspan", "headers"}, aligned...),
		"details": {"open", "data-type"}, "summary": nil,
	}
	for name, attributes := range elements {
		elements[name] = append(slices.Clone(sanitizerGlobal), attributes...)
	}
	return elements
}()

// sanitizerDropped are elements removed with their content.
var sanitizerDropped = []string{"script", "style", "template", "noscript", "iframe", "object", "embed", "svg", "math", "title", "head", "textarea", "select"}

var voidElements = []string{"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"}

var (
	classTokens   = []*regexp.Regexp{regexp.MustCompile(`^alfakit-[a-z0-9-]+$`), regexp.MustCompile(`^language-[\w+-]+$`)}
	safeHex       = regexp.MustCompile(`(?i)^#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$`)
	safeFunction  = regexp.MustCompile(`(?i)^(?:rgba?|hsla?)\(\s*[0-9.%\s,/deg+-]{1,60}\)$`)
	safeName      = regexp.MustCompile(`(?i)^[a-z]{3,20}$`)
	pixelSize     = regexp.MustCompile(`^(\d{1,5})(?:\.\d+)?(px)?$`)
	percentSize   = regexp.MustCompile(`^(\d{1,3})%$`)
	dataImage     = regexp.MustCompile(`(?i)^\s*data:image/(png|jpe?g|gif|webp|avif|bmp|svg\+xml)[;,]`)
	dataURL       = regexp.MustCompile(`(?i)^\s*data:`)
	urlScheme     = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]*):`)
	alignments    = []string{"start", "end", "center", "justify", "left", "right"}
	entityEscaper = strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#039;",
		"+", "&#43;", "=", "&#61;", "@", "&#64;", "`", "&#96;",
		"＜", "&#xFF1C;", "＞", "&#xFF1E;", "＋", "&#xFF0B;", "＝", "&#xFF1D;", "＠", "&#xFF20;", "｀", "&#xFF40;",
	)
)

// IsSafeColor reports whether a CSS colour is a plain value safe to store inline: `#rgb(a)`,
// `#rrggbb(aa)`, `rgb()`/`rgba()`/`hsl()`/`hsla()` with numeric arguments, or a keyword.
func IsSafeColor(color string) bool {
	color = strings.TrimSpace(color)
	return safeHex.MatchString(color) || safeFunction.MatchString(color) || safeName.MatchString(color)
}

func renderSanitized(out *strings.Builder, node *html.Node, protocols []string) {
	switch node.Type {
	case html.TextNode:
		out.WriteString(entityEscaper.Replace(node.Data))
		return
	case html.ElementNode:
	default:
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			renderSanitized(out, child, protocols)
		}
		return
	}
	name := node.Data
	if slices.Contains(sanitizerDropped, name) {
		return
	}
	allowed, known := sanitizerElements[name]
	if !known {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			renderSanitized(out, child, protocols)
		}
		return
	}
	out.WriteString("<" + name)
	for _, attribute := range node.Attr {
		key := strings.ToLower(attribute.Key)
		if attribute.Namespace != "" || !slices.Contains(allowed, key) || (name == "a" && key == "rel") {
			continue
		}
		value, keep := sanitizeAttribute(name, key, attribute.Val, protocols)
		if !keep {
			continue
		}
		writeAttribute(out, key, value)
	}
	if name == "a" {
		writeAttribute(out, "rel", "noopener noreferrer nofollow")
	}
	if slices.Contains(voidElements, name) {
		out.WriteString(" />")
		return
	}
	out.WriteString(">")
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		renderSanitized(out, child, protocols)
	}
	out.WriteString("</" + name + ">")
}

func writeAttribute(out *strings.Builder, key, value string) {
	out.WriteString(" " + entityEscaper.Replace(key))
	if value != "" {
		if strings.Contains(value, "`") {
			value += " "
		}
		out.WriteString(`="` + entityEscaper.Replace(value) + `"`)
	}
}

func sanitizeAttribute(element, key, value string, protocols []string) (string, bool) {
	switch key {
	case "class":
		var kept []string
		for _, token := range strings.Fields(value) {
			if slices.ContainsFunc(classTokens, func(pattern *regexp.Regexp) bool { return pattern.MatchString(token) }) {
				kept = append(kept, token)
			}
		}
		return strings.Join(kept, " "), len(kept) > 0
	case "style":
		return sanitizeStyle(value)
	case "data-color":
		return strings.TrimSpace(value), IsSafeColor(value)
	case "href":
		return value, safeURL(value, protocols)
	case "src":
		if dataURL.MatchString(value) {
			return value, dataImage.MatchString(value)
		}
		return value, safeURL(value, []string{"http", "https"})
	case "cite":
		return value, safeURL(value, protocols)
	case "width", "height":
		if element != "img" {
			return value, true
		}
		value = strings.ToLower(strings.TrimSpace(value))
		if match := pixelSize.FindStringSubmatch(value); match != nil {
			pixels, _ := strconv.Atoi(match[1])
			return strconv.Itoa(pixels), pixels > 0 && pixels <= 10000
		}
		if match := percentSize.FindStringSubmatch(value); match != nil {
			percent, _ := strconv.Atoi(match[1])
			return match[1] + "%", percent > 0 && percent <= 100
		}
		return "", false
	}
	return value, true
}

// safeURL is a relative URL or one with an allowed scheme.
func safeURL(value string, schemes []string) bool {
	// Browsers drop control characters and spaces around and inside a scheme
	// (`\x01javascript:`, `java\tscript:`): refuse any control character at all.
	if strings.IndexFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return false
	}
	trimmed := strings.TrimSpace(value)
	match := urlScheme.FindStringSubmatch(trimmed)
	if match == nil {
		return true
	}
	return slices.Contains(schemes, strings.ToLower(match[1]))
}

func sanitizeStyle(value string) (string, bool) {
	var kept []string
	seen := map[string]int{}
	for _, declaration := range strings.Split(value, ";") {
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
			allowed = slices.Contains(alignments, propertyValue)
		}
		if !allowed {
			continue
		}
		entry := property + ": " + propertyValue
		if i, ok := seen[property]; ok {
			kept[i] = entry
			continue
		}
		seen[property] = len(kept)
		kept = append(kept, entry)
	}
	return strings.Join(kept, "; "), len(kept) > 0
}
