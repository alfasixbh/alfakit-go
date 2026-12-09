package alfakit

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// The panel's look: the built-in themes (`neutral`, `alfakit`, `minimal`, `soft`,
// `corporate`, `filament`), design dimensions, fonts and colours, serialised as
// `PanelThemeSchema` and the `colors` / `colorCss` props. The CSS ships with the renderers
// (themes.css); the server only names what to apply. PHP: Theming\Theme, HasTheme.

// builtInTheme is a built-in theme's settings.
type builtInTheme struct {
	name, sidebar, density, radius, font, headingFont string
	// design is layout, nav, header, surfaces, inputs, buttons, tables.
	design [7]string
}

var builtInThemes = []builtInTheme{
	{"neutral", "inset", "comfortable", "0.625rem", "Instrument Sans", "", [7]string{"sidebar", "soft", "plain", "bordered", "outline", "rounded", "lined"}},
	{"alfakit", "floating", "comfortable", "0.875rem", "Inter", "Montserrat", [7]string{"sidebar", "pill", "banner", "elevated", "filled", "pill", "minimal"}},
	{"minimal", "flush", "compact", "0.25rem", "system-ui", "", [7]string{"topbar", "underline", "compact", "flat", "underline", "square", "minimal"}},
	{"soft", "inset", "comfortable", "1rem", "Nunito", "Fraunces", [7]string{"rail", "pill", "plain", "flat", "filled", "pill", "striped"}},
	{"corporate", "flush", "compact", "0.375rem", "IBM Plex Sans", "", [7]string{"sidebar", "bar", "band", "bordered", "outline", "square", "striped"}},
	{"filament", "flush", "comfortable", "0.75rem", "Inter", "", [7]string{"sidebar", "soft", "plain", "ring", "outline", "rounded", "lined"}},
}

var designDimensions = [7]string{"layout", "nav", "header", "surfaces", "inputs", "buttons", "tables"}

var genericFonts = []string{"system-ui", "ui-sans-serif", "ui-serif", "ui-monospace", "ui-rounded", "sans-serif", "serif", "monospace"}

// builtInColors are the colour names every theme defines; other names get a
// `.alfakit-color-{name}` rule.
var builtInColors = []string{"primary", "secondary", "success", "warning", "danger", "info", "gray"}

// Themes are the names of the built-in themes.
func Themes() []string {
	names := make([]string, 0, len(builtInThemes))
	for _, theme := range builtInThemes {
		names = append(names, theme.name)
	}
	return names
}

func builtIn(name string) builtInTheme {
	for _, theme := range builtInThemes {
		if theme.name == name {
			return theme
		}
	}
	return builtInThemes[0]
}

// FontProvider is where a font's stylesheet comes from.
type FontProvider string

// The font providers.
const (
	FontBunny  FontProvider = "bunny"
	FontGoogle FontProvider = "google"
	// FontLocal uses the stylesheet URL given with the font.
	FontLocal FontProvider = "local"
	// FontNone loads no stylesheet (a font the system has).
	FontNone FontProvider = "none"
)

// font is a font family, its provider and, for FontLocal, its stylesheet.
type font struct {
	family   string
	provider FontProvider
	url      string
}

// Theme is a theme of your own, extending a built-in one:
//
//	alfakit.NewTheme("acme").Extends("alfakit").Font("Sora").Radius("0.25rem")
//
// PHP: Theming\Theme.
type Theme struct {
	name        string
	extends     string
	sidebar     string
	density     string
	radius      string
	font        *font
	headingFont *font
	design      map[string]string
}

// NewTheme returns a theme named name (its CSS hook is `data-theme="<base> <name>"`).
func NewTheme(name string) *Theme {
	return &Theme{name: name, extends: "neutral", design: map[string]string{}}
}

// Extends sets the built-in theme this one starts from (default `neutral`).
func (t *Theme) Extends(base string) *Theme { t.extends = base; return t }

// Sidebar is `inset`, `floating` or `flush`.
func (t *Theme) Sidebar(variant string) *Theme { t.sidebar = variant; return t }

// Density is `comfortable` or `compact`.
func (t *Theme) Density(density string) *Theme { t.density = density; return t }

// Radius is the base corner radius (`0.625rem`).
func (t *Theme) Radius(radius string) *Theme { t.radius = radius; return t }

// Font sets the text font, from Bunny Fonts.
func (t *Theme) Font(family string) *Theme { t.font = &font{family, FontBunny, ""}; return t }

// HeadingFont sets the headings' font, from Bunny Fonts.
func (t *Theme) HeadingFont(family string) *Theme {
	t.headingFont = &font{family, FontBunny, ""}
	return t
}

// Design sets one design dimension: `layout`, `nav`, `header`, `surfaces`, `inputs`,
// `buttons`, `tables` or `mobile`.
func (t *Theme) Design(dimension, value string) *Theme { t.design[dimension] = value; return t }

// themeOptions are the panel's theme settings (`Panel.Theme`, `Design`, `Font`…).
type themeOptions struct {
	custom      *Theme
	theme       string
	sidebar     string
	density     string
	radius      string
	font        *font
	headingFont *font
	design      map[string]string
	colors      [][2]string
}

func (o *themeOptions) base() builtInTheme {
	if o.custom != nil {
		return builtIn(o.custom.extends)
	}
	return builtIn(cmpOr(o.theme, "neutral"))
}

// designOf is the resolved design dimensions; topNavigation forces the top bar layout.
func (o *themeOptions) designOf(topNavigation bool) Map {
	base := o.base()
	design := Map{"mobile": "drawer"}
	for i, dimension := range designDimensions {
		design[dimension] = base.design[i]
	}
	if o.custom != nil {
		for dimension, value := range o.custom.design {
			design[dimension] = value
		}
	}
	for dimension, value := range o.design {
		design[dimension] = value
	}
	if topNavigation {
		design["layout"] = "topbar"
	}
	return design
}

func (o *themeOptions) textFont() font {
	switch {
	case o.font != nil:
		return *o.font
	case o.custom != nil && o.custom.font != nil:
		return *o.custom.font
	}
	return font{o.base().font, FontBunny, ""}
}

func (o *themeOptions) headingFontOf() font {
	switch {
	case o.headingFont != nil:
		return *o.headingFont
	case o.custom != nil && o.custom.headingFont != nil:
		return *o.custom.headingFont
	}
	return font{o.base().headingFont, FontBunny, ""}
}

// schema is `PanelThemeSchema`.
func (o *themeOptions) schema(topNavigation bool) Map {
	base := o.base()
	name, attribute := base.name, base.name
	sidebar, density, radius := base.sidebar, base.density, base.radius
	if c := o.custom; c != nil {
		name, attribute = c.name, base.name+" "+c.name
		sidebar, density, radius = cmpOr(c.sidebar, sidebar), cmpOr(c.density, density), cmpOr(c.radius, radius)
	}
	text, heading := o.textFont(), o.headingFontOf()
	textURL := fontURL(text)
	urls := []string{}
	for _, url := range []string{textURL, fontURL(heading)} {
		if url != "" && !slices.Contains(urls, url) {
			urls = append(urls, url)
		}
	}
	var fontFamily, fontLink any
	if text.family != "" {
		fontFamily = text.family
	}
	if textURL != "" {
		fontLink = textURL
	}
	return Map{
		"name":           name,
		"attribute":      attribute,
		"sidebar":        cmpOr(o.sidebar, sidebar),
		"density":        cmpOr(o.density, density),
		"radius":         cmpOr(o.radius, radius),
		"font":           fontFamily,
		"fontCss":        fontCSS(text.family),
		"headingFontCss": fontCSS(heading.family),
		"fontUrl":        fontLink,
		"fontUrls":       urls,
		"design":         o.designOf(topNavigation),
		"icons":          nil,
	}
}

func fontCSS(family string) any {
	switch {
	case family == "":
		return nil
	case slices.Contains(genericFonts, family):
		return family
	}
	return "'" + strings.ReplaceAll(family, "'", "") + "'"
}

func fontURL(f font) string {
	if f.family == "" || slices.Contains(genericFonts, f.family) {
		return ""
	}
	switch f.provider {
	case FontGoogle:
		return "https://fonts.googleapis.com/css2?family=" + strings.ReplaceAll(f.family, " ", "+") + ":wght@400;500;600;700&display=swap"
	case FontLocal:
		if strings.HasPrefix(f.url, "http://") || strings.HasPrefix(f.url, "https://") || strings.HasPrefix(f.url, "/") {
			return f.url
		}
		return ""
	case FontNone:
		return ""
	}
	return "https://fonts.bunny.net/css?family=" + slug(f.family) + ":400,500,600,700&display=swap"
}

// colorsSchema is the `colors` prop: each colour and its readable `-foreground` (not for
// gray and secondary, nor when the colour cannot be read); nil when the panel sets none.
func (o *themeOptions) colorsSchema() Map {
	variables := Map{}
	for _, pair := range o.colors {
		name, value := pair[0], sanitizeColor(pair[1])
		if !validColorName(name) {
			continue
		}
		variables[name] = value
		if name != "gray" && name != "secondary" {
			if foreground, ok := colorForeground(value); ok {
				variables[name+"-foreground"] = foreground
			}
		}
	}
	if len(variables) == 0 {
		return nil
	}
	return variables
}

// colorCSS is the `colorCss` prop: rules for colour names of your own.
func (o *themeOptions) colorCSS() string {
	var rules []string
	for _, pair := range o.colors {
		name := pair[0]
		if slices.Contains(builtInColors, name) || !validColorName(name) {
			continue
		}
		foreground, ok := colorForeground(sanitizeColor(pair[1]))
		if !ok {
			foreground = lightForeground
		}
		rules = append(rules, ".alfakit-color-"+name+"{--alfakit-c:var(--alfakit-"+name+");--alfakit-c-foreground:var(--alfakit-"+name+"-foreground,"+foreground+")}")
	}
	return strings.Join(rules, "\n")
}

func validColorName(name string) bool {
	for i, r := range name {
		ascii := r < unicode.MaxASCII
		switch {
		case i == 0 && !(ascii && unicode.IsLetter(r)):
			return false
		case !(ascii && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-')):
			return false
		}
	}
	return name != ""
}

func sanitizeColor(value string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`;"<>{}`, r) {
			return -1
		}
		return r
	}, value)
}

const (
	lightForeground = "oklch(0.985 0 0)"
	darkForeground  = "oklch(0.205 0 0)"
)

// colorForeground is the readable text colour on a colour (PHP ColorContrast::foreground).
func colorForeground(color string) (string, bool) {
	luminance, ok := colorLuminance(color)
	if !ok {
		return "", false
	}
	againstLight := (0.9619 + 0.05) / (luminance + 0.05)
	againstDark := (luminance + 0.05) / (0.0187 + 0.05)
	if againstDark > againstLight {
		return darkForeground, true
	}
	return lightForeground, true
}

func colorLuminance(color string) (float64, bool) {
	color = strings.ToLower(strings.TrimSpace(color))
	if rest, ok := strings.CutPrefix(color, "oklch("); ok {
		rest = strings.TrimSpace(rest)
		end := strings.IndexFunc(rest, func(r rune) bool { return !unicode.IsDigit(r) && r != '.' })
		if end < 0 {
			end = len(rest)
		}
		lightness, err := strconv.ParseFloat(rest[:end], 64)
		if err != nil {
			return 0, false
		}
		if strings.HasPrefix(rest[end:], "%") {
			lightness /= 100
		}
		return min(max(math.Pow(lightness, 3), 0), 1), true
	}
	rgb, ok := parseRGB(color)
	if !ok {
		return 0, false
	}
	channel := func(value float64) float64 {
		c := value / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(rgb[0]) + 0.7152*channel(rgb[1]) + 0.0722*channel(rgb[2]), true
}

func parseRGB(color string) ([3]float64, bool) {
	if hex, ok := strings.CutPrefix(color, "#"); ok {
		switch len(hex) {
		case 3, 4:
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		case 6, 8:
			hex = hex[:6]
		default:
			return [3]float64{}, false
		}
		var out [3]float64
		for i := range 3 {
			n, err := strconv.ParseUint(hex[i*2:i*2+2], 16, 8)
			if err != nil {
				return out, false
			}
			out[i] = float64(n)
		}
		return out, true
	}
	rest, ok := strings.CutPrefix(color, "rgba(")
	if !ok {
		if rest, ok = strings.CutPrefix(color, "rgb("); !ok {
			return [3]float64{}, false
		}
	}
	var out [3]float64
	n := 0
	for _, part := range strings.FieldsFunc(rest, func(r rune) bool { return strings.ContainsRune(", )/", r) }) {
		if n == 3 {
			break
		}
		value, percent := strings.CutSuffix(part, "%")
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return out, false
		}
		if percent {
			parsed *= 2.55
		}
		out[n] = parsed
		n++
	}
	return out, n == 3
}
