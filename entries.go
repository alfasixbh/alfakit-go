package alfakit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"
)

// ---------------------------------------------------------------- IconEntry

// IconEntry shows the state as an icon: a boolean's check or cross, an enum case's icon, or
// the icon the state names. PHP: Infolists\Components\IconEntry.
type IconEntry struct {
	entryBase[*IconEntry]

	boolean               bool
	trueIcon, falseIcon   string
	trueColor, falseColor string
	icon                  string
	iconUsing             func(item EntryItem) string
	color                 string
	colorUsing            func(item EntryItem) string
	size                  string
	enumCases             []EnumCase
}

// NewIconEntry returns an icon entry for an attribute.
func NewIconEntry(name string) *IconEntry {
	e := &IconEntry{}
	e.entryBase = newEntryBase(e, name)
	return e
}

// ComponentType is "IconEntry".
func (e *IconEntry) ComponentType() string { return "IconEntry" }

// Boolean shows a check (true) or a cross (false).
func (e *IconEntry) Boolean() *IconEntry { e.boolean = true; return e }

// TrueIcon is the icon for true (default "circle-check").
func (e *IconEntry) TrueIcon(icon string) *IconEntry { e.trueIcon = icon; return e }

// FalseIcon is the icon for false (default "circle-x").
func (e *IconEntry) FalseIcon(icon string) *IconEntry { e.falseIcon = icon; return e }

// TrueColor is the colour for true (default "success").
func (e *IconEntry) TrueColor(color string) *IconEntry { e.trueColor = color; return e }

// FalseColor is the colour for false (default "danger").
func (e *IconEntry) FalseColor(color string) *IconEntry { e.falseColor = color; return e }

// Icon is the icon shown (default: the enum case's, or the one the state names).
func (e *IconEntry) Icon(icon string) *IconEntry { e.icon, e.iconUsing = icon, nil; return e }

// IconUsing computes the icon from the state.
func (e *IconEntry) IconUsing(icon func(item EntryItem) string) *IconEntry {
	e.iconUsing = icon
	return e
}

// Color is the icon's colour.
func (e *IconEntry) Color(color string) *IconEntry { e.color, e.colorUsing = color, nil; return e }

// ColorUsing computes the colour from the state.
func (e *IconEntry) ColorUsing(color func(item EntryItem) string) *IconEntry {
	e.colorUsing = color
	return e
}

// Size is the icon size ("sm", "lg", "xl"…).
func (e *IconEntry) Size(size string) *IconEntry { e.size = size; return e }

// EnumCases shows the state's case icon and colour.
func (e *IconEntry) EnumCases(cases ...EnumCase) *IconEntry { e.enumCases = cases; return e }

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// ToSchema is the entry in the schema contract.
func (e *IconEntry) ToSchema(ctx *SchemaContext) Map {
	s := ctx.Scope
	state := e.rawState(ctx)
	item := e.item(state, s)
	var icon, color string
	if e.boolean {
		if truthyPHP(state) {
			icon, color = orDefault(e.trueIcon, "circle-check"), orDefault(e.trueColor, "success")
		} else {
			icon, color = orDefault(e.falseIcon, "circle-x"), orDefault(e.falseColor, "danger")
		}
	} else {
		c := enumCaseOf(e.enumCases, state)
		icon, color = e.icon, e.color
		if e.iconUsing != nil {
			icon = e.iconUsing(item)
		}
		if e.colorUsing != nil {
			color = e.colorUsing(item)
		}
		if icon == "" {
			if c != nil {
				icon = c.Icon
			} else if text, ok := state.(string); ok {
				icon = text
			}
		}
		if color == "" && c != nil {
			color = c.Color
		}
	}
	props := Map{}
	putString(props, "icon", resolveIconText(icon))
	putString(props, "color", color)
	putString(props, "size", e.size)
	formatted := state
	if e.boolean {
		formatted = truthyPHP(state)
	}
	return e.render("IconEntry", ctx, props, formatted, e.urlFor(item))
}

// ---------------------------------------------------------------- ImageEntry

// ImageEntry shows the state's image paths (or URLs) as images. PHP:
// Infolists\Components\ImageEntry. Paths are joined to a base URL (default "/storage", the
// public disk); for other disks or signed URLs use ImageURLUsing.
type ImageEntry struct {
	entryBase[*ImageEntry]

	baseURL                  string
	imageURL                 func(path string) string
	circular, square         bool
	size, height, width      any
	defaultImageURL          string
	stacked                  bool
	limit                    int
	alt                      string
	altUsing                 func(path string) string
	limitedRemainingText     *bool
	limitedRemainingTextSize string
	ring, overlap            *int
	imgAttributes            Map
}

// NewImageEntry returns an image entry for an attribute.
func NewImageEntry(name string) *ImageEntry {
	e := &ImageEntry{baseURL: "/storage"}
	e.entryBase = newEntryBase(e, name)
	return e
}

// ComponentType is "ImageEntry".
func (e *ImageEntry) ComponentType() string { return "ImageEntry" }

// BaseURL is what relative paths are joined to (default "/storage").
func (e *ImageEntry) BaseURL(url string) *ImageEntry {
	e.baseURL = strings.TrimRight(url, "/")
	return e
}

// ImageURLUsing turns a stored path into the image's URL ("" to leave it out).
func (e *ImageEntry) ImageURLUsing(url func(path string) string) *ImageEntry {
	e.imageURL = url
	return e
}

// Circular shows round images.
func (e *ImageEntry) Circular() *ImageEntry { e.circular = true; return e }

// Square shows square images.
func (e *ImageEntry) Square() *ImageEntry { e.square = true; return e }

// ImageSize is the width and height (a number of pixels or a CSS length).
func (e *ImageEntry) ImageSize(size any) *ImageEntry { e.size = size; return e }

// ImageHeight is the height (a number of pixels or a CSS length).
func (e *ImageEntry) ImageHeight(height any) *ImageEntry { e.height = height; return e }

// ImageWidth is the width (a number of pixels or a CSS length).
func (e *ImageEntry) ImageWidth(width any) *ImageEntry { e.width = width; return e }

// DefaultImageURL is shown when there is no image.
func (e *ImageEntry) DefaultImageURL(url string) *ImageEntry { e.defaultImageURL = url; return e }

// Stacked overlaps the images.
func (e *ImageEntry) Stacked() *ImageEntry { e.stacked = true; return e }

// Limit shows at most this many images.
func (e *ImageEntry) Limit(limit int) *ImageEntry { e.limit = limit; return e }

// LimitedRemainingText shows (or hides) "+N" for the images over the limit, at a size ("" for
// the default).
func (e *ImageEntry) LimitedRemainingText(shown bool, size string) *ImageEntry {
	e.limitedRemainingText, e.limitedRemainingTextSize = &shown, size
	return e
}

// Ring is the ring width around stacked images (0–8).
func (e *ImageEntry) Ring(ring int) *ImageEntry { e.ring = &ring; return e }

// Overlap is how much stacked images overlap (0–8).
func (e *ImageEntry) Overlap(overlap int) *ImageEntry { e.overlap = &overlap; return e }

// Alt is the images' alternative text.
func (e *ImageEntry) Alt(alt string) *ImageEntry { e.alt = alt; return e }

// AltUsing computes the alternative text per image from its stored path ("" for the default
// image).
func (e *ImageEntry) AltUsing(alt func(path string) string) *ImageEntry { e.altUsing = alt; return e }

// ExtraImgAttributes are HTML attributes of each img; merge adds them to the ones set before.
func (e *ImageEntry) ExtraImgAttributes(attributes Map, merge bool) *ImageEntry {
	if !merge || e.imgAttributes == nil {
		e.imgAttributes = Map{}
	}
	for key, value := range attributes {
		e.imgAttributes[key] = value
	}
	return e
}

func (e *ImageEntry) urlOf(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	if e.imageURL != nil {
		return e.imageURL(path)
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return e.baseURL + "/" + strings.TrimLeft(path, "/")
}

// images are the image URLs and the stored path each comes from ("" for the default).
func (e *ImageEntry) images(state any) ([]any, []string) {
	paths, ok := state.([]any)
	if !ok {
		if _, values, isObject := objectEntries(state); isObject {
			paths = values
		} else {
			paths = []any{state}
		}
	}
	urls, sources := []any{}, []string{}
	for _, path := range paths {
		text, ok := plain(path).(string)
		if !ok || text == "" {
			continue
		}
		if url := e.urlOf(text); url != "" {
			urls = append(urls, url)
			sources = append(sources, text)
		}
	}
	if len(urls) == 0 && e.defaultImageURL != "" {
		urls = append(urls, e.defaultImageURL)
		sources = append(sources, "")
	}
	return urls, sources
}

func clampRef(value *int) any {
	if value == nil {
		return nil
	}
	return min(max(*value, 0), 8)
}

// ToSchema is the entry in the schema contract.
func (e *ImageEntry) ToSchema(ctx *SchemaContext) Map {
	s := ctx.Scope
	state := e.rawState(ctx)
	urls, sources := e.images(state)
	props := Map{}
	switch {
	case e.alt != "":
		props["alt"] = e.alt
	case e.altUsing != nil && len(sources) > 0:
		alts := make([]string, len(sources))
		for i, source := range sources {
			alts[i] = e.altUsing(source)
		}
		if first, list := distinct(alts); list == nil {
			putString(props, "alt", first)
		} else {
			props["alts"] = list
		}
	}
	putBool(props, "circular", e.circular)
	putBool(props, "square", e.square)
	putValue(props, "size", e.size)
	putValue(props, "height", e.height)
	putValue(props, "width", e.width)
	putBool(props, "stacked", e.stacked)
	if e.limit > 0 {
		props["limit"] = e.limit
	}
	if e.limitedRemainingText != nil {
		props["limitedRemainingText"] = *e.limitedRemainingText
	}
	putString(props, "limitedRemainingTextSize", e.limitedRemainingTextSize)
	putValue(props, "ring", clampRef(e.ring))
	putValue(props, "overlap", clampRef(e.overlap))
	if len(e.imgAttributes) > 0 {
		props["extraImgAttributes"] = e.imgAttributes
	}
	return e.render("ImageEntry", ctx, props, urls, e.urlFor(e.item(state, s)))
}

// ---------------------------------------------------------------- ColorEntry

// ColorEntry shows the state as colour swatches; only safe CSS colours are sent. PHP:
// Infolists\Components\ColorEntry.
type ColorEntry struct {
	entryBase[*ColorEntry]

	size         string
	copyable     bool
	copyMessage  string
	copyDuration int
}

// NewColorEntry returns a colour entry for an attribute.
func NewColorEntry(name string) *ColorEntry {
	e := &ColorEntry{}
	e.entryBase = newEntryBase(e, name)
	return e
}

// ComponentType is "ColorEntry".
func (e *ColorEntry) ComponentType() string { return "ColorEntry" }

// Size is the swatch size.
func (e *ColorEntry) Size(size string) *ColorEntry { e.size = size; return e }

// Copyable adds a button that copies the colour.
func (e *ColorEntry) Copyable() *ColorEntry { e.copyable = true; return e }

// CopyMessage is shown after copying.
func (e *ColorEntry) CopyMessage(message string) *ColorEntry { e.copyMessage = message; return e }

// CopyMessageDuration is how long the copy message shows, in milliseconds.
func (e *ColorEntry) CopyMessageDuration(milliseconds int) *ColorEntry {
	e.copyDuration = milliseconds
	return e
}

// ToSchema is the entry in the schema contract.
func (e *ColorEntry) ToSchema(ctx *SchemaContext) Map {
	state := e.rawState(ctx)
	var formatted any
	switch v := state.(type) {
	case nil:
	case []any:
		colors := []any{}
		for _, item := range v {
			if color, ok := SanitizeCSSColor(plain(item)); ok {
				colors = append(colors, color)
			}
		}
		formatted = colors
	default:
		if color, ok := SanitizeCSSColor(v); ok {
			formatted = color
		}
	}
	props := Map{}
	putString(props, "size", e.size)
	putBool(props, "copyable", e.copyable)
	putString(props, "copyMessage", e.copyMessage)
	if e.copyDuration > 0 {
		props["copyMessageDuration"] = e.copyDuration
	}
	return e.render("ColorEntry", ctx, props, formatted, e.urlFor(e.item(state, ctx.Scope)))
}

// ---------------------------------------------------------------- KeyValueEntry

// KeyValueEntry shows a map (a JSON column) as a table of keys and values. PHP:
// Infolists\Components\KeyValueEntry.
type KeyValueEntry struct {
	entryBase[*KeyValueEntry]

	keyLabel, valueLabel string
}

// NewKeyValueEntry returns a key-value entry for an attribute.
func NewKeyValueEntry(name string) *KeyValueEntry {
	e := &KeyValueEntry{}
	e.entryBase = newEntryBase(e, name)
	return e
}

// ComponentType is "KeyValueEntry".
func (e *KeyValueEntry) ComponentType() string { return "KeyValueEntry" }

// KeyLabel is the keys' column heading (default "Key").
func (e *KeyValueEntry) KeyLabel(label string) *KeyValueEntry { e.keyLabel = label; return e }

// ValueLabel is the values' column heading (default "Value").
func (e *KeyValueEntry) ValueLabel(label string) *KeyValueEntry { e.valueLabel = label; return e }

// ToSchema is the entry in the schema contract.
func (e *KeyValueEntry) ToSchema(ctx *SchemaContext) Map {
	state := e.rawState(ctx)
	var formatted any = []any{}
	if _, ok := state.([]any); ok || isObject(state) {
		formatted = state
	}
	strings := entryStringsFor(ctx.Scope.Formatting.Locale)
	props := Map{"keyLabel": orDefault(e.keyLabel, strings.key), "valueLabel": orDefault(e.valueLabel, strings.value)}
	return e.render("KeyValueEntry", ctx, props, formatted, e.urlFor(e.item(state, ctx.Scope)))
}

// ---------------------------------------------------------------- CodeEntry

// CodeEntry shows the state as highlighted code; lists and maps as JSON. PHP:
// Infolists\Components\CodeEntry.
type CodeEntry struct {
	entryBase[*CodeEntry]

	grammar               string
	lightTheme, darkTheme string
	copyable              bool
	copyMessage           string
	copyDuration          int
	compactJSON           bool
}

// NewCodeEntry returns a code entry for an attribute.
func NewCodeEntry(name string) *CodeEntry {
	e := &CodeEntry{}
	e.entryBase = newEntryBase(e, name)
	return e
}

// ComponentType is "CodeEntry".
func (e *CodeEntry) ComponentType() string { return "CodeEntry" }

// Grammar is the language highlighted ("php", "json"…; default "json" for lists and maps).
func (e *CodeEntry) Grammar(grammar string) *CodeEntry {
	e.grammar = strings.ToLower(grammar)
	return e
}

// LightTheme is the highlighting theme in light mode.
func (e *CodeEntry) LightTheme(theme string) *CodeEntry { e.lightTheme = theme; return e }

// DarkTheme is the highlighting theme in dark mode.
func (e *CodeEntry) DarkTheme(theme string) *CodeEntry { e.darkTheme = theme; return e }

// Copyable adds a button that copies the code.
func (e *CodeEntry) Copyable() *CodeEntry { e.copyable = true; return e }

// CopyMessage is shown after copying.
func (e *CodeEntry) CopyMessage(message string) *CodeEntry { e.copyMessage = message; return e }

// CopyMessageDuration is how long the copy message shows, in milliseconds.
func (e *CodeEntry) CopyMessageDuration(milliseconds int) *CodeEntry {
	e.copyDuration = milliseconds
	return e
}

// CompactJSON writes lists and maps as one-line JSON (escaped like PHP's json_encode).
func (e *CodeEntry) CompactJSON() *CodeEntry { e.compactJSON = true; return e }

// ToSchema is the entry in the schema contract.
func (e *CodeEntry) ToSchema(ctx *SchemaContext) Map {
	state := e.rawState(ctx)
	_, isList := state.([]any)
	structured := isList || isObject(state)
	var formatted any
	switch {
	case structured && e.compactJSON:
		formatted = phpCompactJSON(state)
	case structured:
		formatted = phpPrettyJSON(state, 0)
	case !isBlank(state):
		if text, ok := scalarText(state); ok {
			formatted = text
		}
	}
	props := Map{}
	grammar := e.grammar
	if grammar == "" && structured {
		grammar = "json"
	}
	putString(props, "grammar", grammar)
	putString(props, "lightTheme", e.lightTheme)
	putString(props, "darkTheme", e.darkTheme)
	putBool(props, "copyable", e.copyable)
	putString(props, "copyMessage", e.copyMessage)
	if e.copyDuration > 0 {
		props["copyMessageDuration"] = e.copyDuration
	}
	return e.render("CodeEntry", ctx, props, formatted, e.urlFor(e.item(state, ctx.Scope)))
}

// jsonScalar is json_encode() of a scalar with JSON_UNESCAPED_SLASHES|JSON_UNESCAPED_UNICODE.
func jsonScalar(value any) string {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "null"
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// phpPrettyJSON is json_encode($value, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES |
// JSON_UNESCAPED_UNICODE).
func phpPrettyJSON(value any, depth int) string {
	indent := strings.Repeat("    ", depth+1)
	closing := strings.Repeat("    ", depth)
	value = plain(value)
	if items, ok := value.([]any); ok {
		if len(items) == 0 {
			return "[]"
		}
		parts := make([]string, len(items))
		for i, item := range items {
			parts[i] = indent + phpPrettyJSON(item, depth+1)
		}
		return "[\n" + strings.Join(parts, ",\n") + "\n" + closing + "]"
	}
	if keys, values, ok := objectEntries(value); ok {
		if len(keys) == 0 {
			return "{}"
		}
		parts := make([]string, len(keys))
		for i, key := range keys {
			parts[i] = indent + jsonScalar(key) + ": " + phpPrettyJSON(values[i], depth+1)
		}
		return "{\n" + strings.Join(parts, ",\n") + "\n" + closing + "}"
	}
	return jsonScalar(value)
}

// phpCompactJSON is json_encode($value): slashes and non-ASCII characters escaped.
func phpCompactJSON(value any) string {
	text := compactJSON(plain(value))
	var out strings.Builder
	for _, r := range text {
		switch {
		case r == '/':
			out.WriteString(`\/`)
		case r > 127:
			for _, unit := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&out, `\u%04x`, unit)
			}
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

func compactJSON(value any) string {
	if items, ok := value.([]any); ok {
		parts := make([]string, len(items))
		for i, item := range items {
			parts[i] = compactJSON(plain(item))
		}
		return "[" + strings.Join(parts, ",") + "]"
	}
	if keys, values, ok := objectEntries(value); ok {
		parts := make([]string, len(keys))
		for i, key := range keys {
			parts[i] = jsonScalar(key) + ":" + compactJSON(plain(values[i]))
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	return jsonScalar(value)
}

// ---------------------------------------------------------------- ViewEntry

// ViewEntry renders the state with a component of the frontend's registry. PHP:
// Infolists\Components\ViewEntry (`view()` names the component).
type ViewEntry struct {
	entryBase[*ViewEntry]

	component string
	props     Map
}

// NewViewEntry returns a view entry for an attribute.
func NewViewEntry(name string) *ViewEntry {
	e := &ViewEntry{}
	e.entryBase = newEntryBase(e, name)
	return e
}

// ComponentType is "ViewEntry".
func (e *ViewEntry) ComponentType() string { return "ViewEntry" }

// Component is the registry key of the renderer component.
func (e *ViewEntry) Component(component string) *ViewEntry { e.component = component; return e }

// Props are passed to the renderer component.
func (e *ViewEntry) Props(props Map) *ViewEntry { e.props = props; return e }

// ToSchema is the entry in the schema contract.
func (e *ViewEntry) ToSchema(ctx *SchemaContext) Map {
	state := e.rawState(ctx)
	props := Map{}
	putString(props, "component", e.component)
	if len(e.props) > 0 {
		props["props"] = e.props
	}
	return e.render("ViewEntry", ctx, props, state, e.urlFor(e.item(state, ctx.Scope)))
}
