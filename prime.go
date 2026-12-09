package alfakit

import (
	"slices"
	"strconv"
)

// Prime components show content (text, markup, icons, images, callouts, empty states,
// lists, actions); PHP: Schemas\Components. Options that take text or markup accept a
// string (text: escaped or sanitised where PHP does) or an [HTMLString] (trusted markup).

func primeSpec(kind, kebab string) layoutSpec {
	return layoutSpec{kind: kind, kebab: kebab, defaultColumns: Columns{"default": 1}}
}

// pixelLength is a CSS length: a number is pixels, anything else passes through.
func pixelLength(value any) any {
	switch v := value.(type) {
	case int:
		return strconv.Itoa(v) + "px"
	case int64:
		return strconv.FormatInt(v, 10) + "px"
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64) + "px"
	}
	return value
}

// escapedContent is text escaped or markup kept (PHP Html::from()), or nil for none.
func escapedContent(value any) any {
	if value == nil {
		return nil
	}
	text, isHTML := contentOf(value)
	if !isHTML {
		text = EscapeHTML(text)
	}
	return text
}

// ---------------------------------------------------------------- Text

// Text is a line of text, optionally a badge, colored, with an icon, copyable. PHP:
// Schemas\Components\Text.
type Text struct {
	layoutBase[*Text]
	content             string
	color               string
	icon                string
	size                string
	weight              string
	badge               bool
	fontFamily          string
	tooltip             string
	copyable            bool
	copyMessage         string
	copyMessageDuration *int
}

// NewText returns a text.
func NewText(content string) *Text {
	c := &Text{content: content}
	c.layoutBase = newLayoutBase(c)
	c.labelHidden = true
	return c
}

// ComponentType is "Text".
func (c *Text) ComponentType() string { return "Text" }

// Color is the text's color (`danger`, `success`, …).
func (c *Text) Color(color string) *Text { c.color = color; return c }

// Icon is shown before the text.
func (c *Text) Icon(icon string) *Text { c.icon = icon; return c }

// Size is `xs`, `sm`, `md` or `lg`.
func (c *Text) Size(size string) *Text { c.size = size; return c }

// Weight is the font weight (`bold`, `medium`, …).
func (c *Text) Weight(weight string) *Text { c.weight = weight; return c }

// Badge shows the text as a badge.
func (c *Text) Badge() *Text { c.badge = true; return c }

// FontFamily is `sans`, `serif` or `mono`.
func (c *Text) FontFamily(family string) *Text { c.fontFamily = lowerASCII(family); return c }

// Tooltip is shown over the text.
func (c *Text) Tooltip(tooltip string) *Text { c.tooltip = tooltip; return c }

// Copyable lets the user copy the text.
func (c *Text) Copyable() *Text { c.copyable = true; return c }

// CopyMessage is shown once the text is copied (and makes it copyable).
func (c *Text) CopyMessage(message string) *Text {
	c.copyable, c.copyMessage = true, message
	return c
}

// CopyMessageDuration is how long the copy message shows, in milliseconds.
func (c *Text) CopyMessageDuration(milliseconds int) *Text {
	c.copyable, c.copyMessageDuration = true, &milliseconds
	return c
}

// ToSchema is the text in the schema contract.
func (c *Text) ToSchema(ctx *SchemaContext) Map {
	props := Map{
		"fontFamily": nilIfEmpty(c.fontFamily),
		"tooltip":    nilIfEmpty(c.tooltip),
		"copyable":   flag(c.copyable),
		"content":    c.content,
		"color":      nilIfEmpty(c.color),
		"icon":       resolveIconOrNil(c.icon),
		"size":       nilIfEmpty(c.size),
		"weight":     nilIfEmpty(c.weight),
		"badge":      flag(c.badge),
	}
	if c.copyable {
		props["copyMessage"] = nilIfEmpty(c.copyMessage)
		if c.copyMessageDuration != nil {
			props["copyMessageDuration"] = *c.copyMessageDuration
		}
	}
	return c.render(primeSpec("Text", "text"), c.keyFor("text", ctx), ctx, props)
}

func lowerASCII(text string) string {
	out := []byte(text)
	for i, b := range out {
		if b >= 'A' && b <= 'Z' {
			out[i] = b + 'a' - 'A'
		}
	}
	return string(out)
}

// ---------------------------------------------------------------- Html

// Html is a block of markup. A string is sanitised (PHP's allowlist); an [HTMLString] is
// trusted and sent as is. PHP: Schemas\Components\Html.
type Html struct {
	layoutBase[*Html]
	content  any
	sanitize *bool
}

// NewHtml returns markup: a string (sanitised) or an HTMLString (trusted).
func NewHtml(content any) *Html {
	c := &Html{content: content}
	c.layoutBase = newLayoutBase(c)
	c.columnSpan, c.labelHidden = "full", true
	return c
}

// ComponentType is "Html".
func (c *Html) ComponentType() string { return "Html" }

// Sanitize forces sanitising on (even for an HTMLString) or off.
func (c *Html) Sanitize(sanitize bool) *Html { c.sanitize = &sanitize; return c }

// ToSchema is the markup in the schema contract.
func (c *Html) ToSchema(ctx *SchemaContext) Map {
	markup, isHTML := contentOf(c.content)
	sanitize := !isHTML
	if c.sanitize != nil {
		sanitize = *c.sanitize
	}
	if sanitize {
		markup = SanitizeHTML(markup)
	}
	return c.render(primeSpec("Html", "html"), c.keyFor("html", ctx), ctx, Map{"content": markup})
}

// ---------------------------------------------------------------- Icon

// Icon is an icon. PHP: Schemas\Components\Icon.
type Icon struct {
	layoutBase[*Icon]
	icon    string
	color   string
	size    string
	tooltip string
}

// NewIcon returns an icon (a Lucide name; Heroicon names are resolved).
func NewIcon(icon string) *Icon {
	c := &Icon{icon: icon}
	c.layoutBase = newLayoutBase(c)
	c.labelHidden = true
	return c
}

// ComponentType is "Icon".
func (c *Icon) ComponentType() string { return "Icon" }

// Color is the icon's color.
func (c *Icon) Color(color string) *Icon { c.color = color; return c }

// Size is the icon's size (`sm`, `md`, `lg`).
func (c *Icon) Size(size string) *Icon { c.size = size; return c }

// Tooltip is shown over the icon.
func (c *Icon) Tooltip(tooltip string) *Icon { c.tooltip = tooltip; return c }

// ToSchema is the icon in the schema contract.
func (c *Icon) ToSchema(ctx *SchemaContext) Map {
	return c.render(primeSpec("Icon", "icon"), c.keyFor("icon", ctx), ctx, Map{
		"icon":    ResolveIcon(c.icon),
		"color":   nilIfEmpty(c.color),
		"size":    nilIfEmpty(c.size),
		"tooltip": nilIfEmpty(c.tooltip),
	})
}

// ---------------------------------------------------------------- Image

// Image is an image. PHP: Schemas\Components\Image.
type Image struct {
	layoutBase[*Image]
	url       string
	alt       string
	width     any
	height    any
	alignment string
	circular  bool
	tooltip   string
}

// NewImage returns an image by URL with its alternative text.
func NewImage(url, alt string) *Image {
	c := &Image{url: url, alt: alt}
	c.layoutBase = newLayoutBase(c)
	c.labelHidden = true
	return c
}

// ComponentType is "Image".
func (c *Image) ComponentType() string { return "Image" }

// ImageWidth is the width (a number is pixels, or a CSS length).
func (c *Image) ImageWidth(width any) *Image { c.width = width; return c }

// ImageHeight is the height (a number is pixels, or a CSS length).
func (c *Image) ImageHeight(height any) *Image { c.height = height; return c }

// ImageSize sets both the width and the height.
func (c *Image) ImageSize(size any) *Image { c.width, c.height = size, size; return c }

// Alignment is `start`, `center` or `end`.
func (c *Image) Alignment(value string) *Image { c.alignment = value; return c }

// AlignStart aligns the image to the start.
func (c *Image) AlignStart() *Image { return c.Alignment("start") }

// AlignCenter centres the image.
func (c *Image) AlignCenter() *Image { return c.Alignment("center") }

// AlignEnd aligns the image to the end.
func (c *Image) AlignEnd() *Image { return c.Alignment("end") }

// Circular crops the image to a circle.
func (c *Image) Circular() *Image { c.circular = true; return c }

// Tooltip is shown over the image.
func (c *Image) Tooltip(tooltip string) *Image { c.tooltip = tooltip; return c }

// ToSchema is the image in the schema contract.
func (c *Image) ToSchema(ctx *SchemaContext) Map {
	return c.render(primeSpec("Image", "image"), c.keyFor("image", ctx), ctx, Map{
		"url":         c.url,
		"alt":         c.alt,
		"imageWidth":  pixelLength(c.width),
		"imageHeight": pixelLength(c.height),
		"alignment":   nilIfEmpty(c.alignment),
		"circular":    flag(c.circular),
		"tooltip":     nilIfEmpty(c.tooltip),
	})
}

// ---------------------------------------------------------------- Callout

// Callout is a highlighted message with an icon, actions and controls. PHP:
// Schemas\Components\Callout.
type Callout struct {
	layoutBase[*Callout]
	heading                string
	description            any
	icon                   string
	color                  string
	status                 string
	iconColor              string
	iconSize               string
	actions                []*Action
	footerActionsAlignment string
	controls               Slot
	controlActions         []*Action
	footer                 Slot
}

// NewCallout returns a callout with a heading.
func NewCallout(heading string) *Callout {
	c := &Callout{heading: heading}
	c.layoutBase = newLayoutBase(c)
	c.columnSpan, c.labelHidden = "full", true
	return c
}

// ComponentType is "Callout".
func (c *Callout) ComponentType() string { return "Callout" }

// Description is text (escaped) or an HTMLString under the heading.
func (c *Callout) Description(description any) *Callout { c.description = description; return c }

// Icon is the callout's icon.
func (c *Callout) Icon(icon string) *Callout { c.icon = icon; return c }

// Color is the callout's color.
func (c *Callout) Color(color string) *Callout { c.color = color; return c }

// Status is `info`, `success`, `warning` or `danger`: the color and, unless one is set, the
// status's icon.
func (c *Callout) Status(status string) *Callout {
	c.color, c.status = status, status
	if c.icon == "" {
		c.icon = "alfakit::schemas.callout." + status
	}
	return c
}

// Info is Status("info").
func (c *Callout) Info() *Callout { return c.Status("info") }

// Success is Status("success").
func (c *Callout) Success() *Callout { return c.Status("success") }

// Warning is Status("warning").
func (c *Callout) Warning() *Callout { return c.Status("warning") }

// Danger is Status("danger").
func (c *Callout) Danger() *Callout { return c.Status("danger") }

// IconColor is the icon's color.
func (c *Callout) IconColor(color string) *Callout { c.iconColor = color; return c }

// IconSize is the icon's size.
func (c *Callout) IconSize(size string) *Callout { c.iconSize = size; return c }

// Actions are actions under the description.
func (c *Callout) Actions(actions ...*Action) *Callout { c.actions = actions; return c }

// FooterActionsAlignment is `start`, `center`, `end` or `between`.
func (c *Callout) FooterActionsAlignment(value string) *Callout {
	c.footerActionsAlignment = value
	return c
}

// Controls are content in the top corner: text, markup, components, actions.
func (c *Callout) Controls(items ...any) *Callout { c.controls = items; return c }

// ControlActions are actions in the top corner, after the controls.
func (c *Callout) ControlActions(actions ...*Action) *Callout { c.controlActions = actions; return c }

// Footer is content in the footer: text, markup, components, actions.
func (c *Callout) Footer(items ...any) *Callout { c.footer = items; return c }

// AllActions are every action of the callout, to run them.
func (c *Callout) AllActions() []*Action {
	actions := append([]*Action{}, c.actions...)
	actions = append(actions, c.controls.actions()...)
	actions = append(actions, c.controlActions...)
	return append(actions, c.footer.actions()...)
}

// ToSchema is the callout in the schema contract.
func (c *Callout) ToSchema(ctx *SchemaContext) Map {
	key := c.keyFor("callout", ctx)
	inner := c.childContext(key, ctx)
	controls := append(Slot{}, c.controls...)
	for _, action := range c.controlActions {
		controls = append(controls, action)
	}
	var controlsValue any
	if items := controls.serialize("controls", key, inner, false); len(items) > 0 {
		controlsValue = items
	}
	var footerAlignment any
	if c.footerActionsAlignment != "" {
		footerAlignment = alignment(c.footerActionsAlignment)
	}
	return c.render(primeSpec("Callout", "callout"), key, ctx, Map{
		"heading":                c.heading,
		"description":            escapedContent(c.description),
		"icon":                   resolveIconOrNil(c.icon),
		"color":                  nilIfEmpty(c.color),
		"status":                 nilIfEmpty(c.status),
		"iconColor":              nilIfEmpty(c.iconColor),
		"iconSize":               nilIfEmpty(c.iconSize),
		"actions":                actionsSchema(c.actions, ctx.Scope),
		"footerActionsAlignment": footerAlignment,
		"controls":               controlsValue,
		"footer":                 c.footer.value("footer", key, inner),
	})
}

// ---------------------------------------------------------------- EmptyState

// EmptyState says there is nothing to show yet, with actions to start. PHP:
// Schemas\Components\EmptyState.
type EmptyState struct {
	layoutBase[*EmptyState]
	heading      string
	description  any
	icon         string
	color        string
	notContained bool
	actions      []*Action
	footer       Slot
}

// NewEmptyState returns an empty state with a heading.
func NewEmptyState(heading string) *EmptyState {
	c := &EmptyState{heading: heading, icon: "alfakit::schemas.empty-state"}
	c.layoutBase = newLayoutBase(c)
	c.columnSpan, c.labelHidden = "full", true
	return c
}

// ComponentType is "EmptyState".
func (c *EmptyState) ComponentType() string { return "EmptyState" }

// Description is text (escaped) or an HTMLString under the heading.
func (c *EmptyState) Description(description any) *EmptyState {
	c.description = description
	return c
}

// Icon replaces the default icon.
func (c *EmptyState) Icon(icon string) *EmptyState { c.icon = icon; return c }

// Color is the icon's color.
func (c *EmptyState) Color(color string) *EmptyState { c.color = color; return c }

// Contained(false) draws no card around the empty state.
func (c *EmptyState) Contained(contained bool) *EmptyState { c.notContained = !contained; return c }

// Actions are buttons under the description.
func (c *EmptyState) Actions(actions ...*Action) *EmptyState { c.actions = actions; return c }

// Footer is content in the footer: text, markup, components, actions.
func (c *EmptyState) Footer(items ...any) *EmptyState { c.footer = items; return c }

// ToSchema is the empty state in the schema contract.
func (c *EmptyState) ToSchema(ctx *SchemaContext) Map {
	key := c.keyFor("empty-state", ctx)
	return c.render(primeSpec("EmptyState", "empty-state"), key, ctx, Map{
		"heading":     c.heading,
		"description": escapedContent(c.description),
		"icon":        ResolveIcon(c.icon),
		"color":       nilIfEmpty(c.color),
		"contained":   !c.notContained,
		"actions":     actionsSchema(c.actions, ctx.Scope),
		"footer":      c.footer.value("footer", key, c.childContext(key, ctx)),
	})
}

// ---------------------------------------------------------------- UnorderedList

// UnorderedList is a bulleted list of components. PHP: Schemas\Components\UnorderedList.
type UnorderedList struct {
	layoutBase[*UnorderedList]
	size string
}

// NewUnorderedList returns a list of items: strings become [Text] components.
func NewUnorderedList(items ...any) *UnorderedList {
	c := &UnorderedList{}
	c.layoutBase = newLayoutBase(c)
	c.labelHidden = true
	for _, item := range items {
		if component, _ := slotItem(item); component != nil {
			c.components = append(c.components, component)
		}
	}
	return c
}

// ComponentType is "UnorderedList".
func (c *UnorderedList) ComponentType() string { return "UnorderedList" }

// Size is the text size (`xs`, `sm`, …).
func (c *UnorderedList) Size(size string) *UnorderedList { c.size = size; return c }

// ToSchema is the list in the schema contract.
func (c *UnorderedList) ToSchema(ctx *SchemaContext) Map {
	m := c.render(primeSpec("UnorderedList", "unordered-list"), c.keyFor("unordered-list", ctx), ctx, Map{"size": nilIfEmpty(c.size)})
	delete(m, "columns")
	return m
}

// ---------------------------------------------------------------- Placeholder

// Placeholder shows a labelled value that is not a field (no state). PHP:
// Schemas\Components\Placeholder.
type Placeholder struct {
	layoutBase[*Placeholder]
	content    any
	helperText string
}

// NewPlaceholder returns a placeholder by name (its key; the label is made from it).
func NewPlaceholder(name string) *Placeholder {
	c := &Placeholder{}
	c.layoutBase = newLayoutBase(c)
	label := LabelFromName(name, false)
	c.key, c.label = name, &label
	return c
}

// ComponentType is "Placeholder".
func (c *Placeholder) ComponentType() string { return "Placeholder" }

// Content is text (escaped) or an HTMLString.
func (c *Placeholder) Content(content any) *Placeholder { c.content = content; return c }

// HelperText is shown under the content.
func (c *Placeholder) HelperText(text string) *Placeholder { c.helperText = text; return c }

// ToSchema is the placeholder in the schema contract.
func (c *Placeholder) ToSchema(ctx *SchemaContext) Map {
	return c.render(primeSpec("Placeholder", "placeholder"), c.keyFor("placeholder", ctx), ctx, Map{
		"content":    escapedContent(c.content),
		"helperText": nilIfEmpty(c.helperText),
	})
}

// ---------------------------------------------------------------- View

// View renders a custom renderer component (registered in the frontend's registry) with
// props, and optionally child components. PHP: Schemas\Components\View.
type View struct {
	layoutBase[*View]
	component string
	props     any
}

// NewView returns a view of a registered renderer component.
func NewView(component string) *View {
	c := &View{component: component}
	c.layoutBase = newLayoutBase(c)
	c.labelHidden, c.meta = true, Map{"component": component}
	return c
}

// ComponentType is "View".
func (c *View) ComponentType() string { return "View" }

// Props are sent to the renderer component.
func (c *View) Props(props Map) *View { c.props = props; return c }

// Schema sets child components.
func (c *View) Schema(components ...Component) *View { c.components = components; return c }

// ToSchema is the view in the schema contract.
func (c *View) ToSchema(ctx *SchemaContext) Map {
	var props any
	if !phpEmpty(c.props) {
		props = c.props
	}
	return c.render(primeSpec("View", "view"), c.keyFor("view", ctx), ctx, Map{"component": c.component, "props": props})
}

// ---------------------------------------------------------------- Actions

// SchemaActions is a row of actions inside a schema. PHP: Schemas\Components\Actions (the Go
// name leaves Actions to the actions themselves).
type SchemaActions struct {
	layoutBase[*SchemaActions]
	actions           []*Action
	alignment         string
	verticalAlignment string
	fullWidth         bool
}

// NewSchemaActions returns a row of actions.
func NewSchemaActions(actions ...*Action) *SchemaActions {
	c := &SchemaActions{actions: actions}
	c.layoutBase = newLayoutBase(c)
	c.labelHidden = true
	return c
}

// ComponentType is "Actions".
func (c *SchemaActions) ComponentType() string { return "Actions" }

// Alignment is `start`, `center`, `end`, `between` or `justify`.
func (c *SchemaActions) Alignment(value string) *SchemaActions { c.alignment = value; return c }

// AlignStart aligns the actions to the start.
func (c *SchemaActions) AlignStart() *SchemaActions { return c.Alignment("start") }

// AlignCenter centres the actions.
func (c *SchemaActions) AlignCenter() *SchemaActions { return c.Alignment("center") }

// AlignEnd aligns the actions to the end.
func (c *SchemaActions) AlignEnd() *SchemaActions { return c.Alignment("end") }

// AlignBetween spreads the actions out.
func (c *SchemaActions) AlignBetween() *SchemaActions { return c.Alignment("between") }

// AlignJustify stretches the actions.
func (c *SchemaActions) AlignJustify() *SchemaActions { return c.Alignment("justify") }

// VerticalAlignment is `start`, `center` or `end`.
func (c *SchemaActions) VerticalAlignment(value string) *SchemaActions {
	c.verticalAlignment = value
	return c
}

// FullWidth stretches the actions to the full width.
func (c *SchemaActions) FullWidth() *SchemaActions { c.fullWidth = true; return c }

// Actions are the row's actions, to run them.
func (c *SchemaActions) Actions() []*Action { return c.actions }

// ToSchema is the row in the schema contract.
func (c *SchemaActions) ToSchema(ctx *SchemaContext) Map {
	s := ctx.Scope
	disabled := c.isDisabled(ctx)
	actions := []Map{}
	for _, action := range c.actions {
		if action.IsVisible(NewActionContext(s).WithRecord(s.Record)) {
			m := action.ToSchema(NewActionContext(s).WithRecord(s.Record))
			if disabled {
				m["disabled"] = true
			}
			actions = append(actions, m)
		}
	}
	return c.render(primeSpec("Actions", "actions"), c.keyFor("actions", ctx), ctx, Map{
		"actions":           actions,
		"alignment":         nilIfEmpty(c.alignment),
		"verticalAlignment": nilIfEmpty(c.verticalAlignment),
		"fullWidth":         flag(c.fullWidth),
	})
}

// ---------------------------------------------------------------- Flex, Split

// breakpoints are the sizes a Flex can start from.
var breakpoints = []string{"default", "sm", "md", "lg", "xl", "2xl"}

// flexBase is what Flex and Split share: the breakpoint the row starts at and alignments.
type flexBase[T any] struct {
	layoutBase[T]
	from              string
	verticalAlignment string
	alignment         string
}

func newFlexBase[T any](self T, components []Component) flexBase[T] {
	b := flexBase[T]{layoutBase: newLayoutBase(self), from: "default"}
	b.components, b.columnSpan, b.labelHidden = components, "full", true
	return b
}

// From is the breakpoint the children sit in a row from (below it they stack).
func (b *flexBase[T]) From(breakpoint string) T {
	if !slices.Contains(breakpoints, breakpoint) {
		breakpoint = "default"
	}
	b.from = breakpoint
	return b.self
}

// Schema sets the components (as `->schema([...])`).
func (b *flexBase[T]) Schema(components ...Component) T { b.components = components; return b.self }

// VerticalAlignment is `start`, `center` or `end`.
func (b *flexBase[T]) VerticalAlignment(value string) T { b.verticalAlignment = value; return b.self }

// VerticallyAlignStart aligns the children to the top.
func (b *flexBase[T]) VerticallyAlignStart() T { return b.VerticalAlignment("start") }

// VerticallyAlignCenter centres the children vertically.
func (b *flexBase[T]) VerticallyAlignCenter() T { return b.VerticalAlignment("center") }

// VerticallyAlignEnd aligns the children to the bottom.
func (b *flexBase[T]) VerticallyAlignEnd() T { return b.VerticalAlignment("end") }

// Alignment is `start`, `center`, `end`, `between` or `justify` (`left`/`right` are
// `start`/`end`).
func (b *flexBase[T]) Alignment(value string) T { b.alignment = alignment(value); return b.self }

// AlignStart aligns the children to the start.
func (b *flexBase[T]) AlignStart() T { return b.Alignment("start") }

// AlignCenter centres the children.
func (b *flexBase[T]) AlignCenter() T { return b.Alignment("center") }

// AlignEnd aligns the children to the end.
func (b *flexBase[T]) AlignEnd() T { return b.Alignment("end") }

// AlignBetween spreads the children out.
func (b *flexBase[T]) AlignBetween() T { return b.Alignment("between") }

// AlignJustify stretches the children.
func (b *flexBase[T]) AlignJustify() T { return b.Alignment("justify") }

// AlignLeft is AlignStart.
func (b *flexBase[T]) AlignLeft() T { return b.Alignment("start") }

// AlignRight is AlignEnd.
func (b *flexBase[T]) AlignRight() T { return b.Alignment("end") }

func (b *flexBase[T]) renderFlex(kebab string, ctx *SchemaContext) Map {
	m := b.render(primeSpec("Flex", kebab), b.keyFor(kebab, ctx), ctx, Map{
		"from":              b.from,
		"verticalAlignment": nilIfEmpty(b.verticalAlignment),
		"alignment":         nilIfEmpty(b.alignment),
	})
	delete(m, "columns")
	return m
}

// Flex puts its children in a row; children grow unless `Grow(false)`. PHP:
// Schemas\Components\Flex.
type Flex struct {
	flexBase[*Flex]
}

// NewFlex returns a row of components.
func NewFlex(components ...Component) *Flex {
	c := &Flex{}
	c.flexBase = newFlexBase(c, components)
	return c
}

// ComponentType is "Flex".
func (c *Flex) ComponentType() string { return "Flex" }

// ToSchema is the row in the schema contract.
func (c *Flex) ToSchema(ctx *SchemaContext) Map { return c.renderFlex("flex", ctx) }

// Split is Flex under its older name (keys `split-0`). PHP: Schemas\Components\Split.
type Split struct {
	flexBase[*Split]
}

// NewSplit returns a row of components.
func NewSplit(components ...Component) *Split {
	c := &Split{}
	c.flexBase = newFlexBase(c, components)
	return c
}

// ComponentType is "Flex" (the renderers draw a Split as a Flex).
func (c *Split) ComponentType() string { return "Flex" }

// ToSchema is the row in the schema contract.
func (c *Split) ToSchema(ctx *SchemaContext) Map { return c.renderFlex("split", ctx) }

// ---------------------------------------------------------------- markers

// EmbeddedSchema marks where a page's other schema (`form`, `infolist`) is rendered. PHP:
// Schemas\Components\EmbeddedSchema.
type EmbeddedSchema struct {
	layoutBase[*EmbeddedSchema]
	name string
}

// NewEmbeddedSchema returns a marker for the page's schema of this name.
func NewEmbeddedSchema(name string) *EmbeddedSchema {
	c := &EmbeddedSchema{name: name}
	c.layoutBase = newLayoutBase(c)
	label := LabelFromName(name, false)
	c.label = &label
	return c
}

// ComponentType is "EmbeddedSchema".
func (c *EmbeddedSchema) ComponentType() string { return "EmbeddedSchema" }

// Name is the embedded schema's name.
func (c *EmbeddedSchema) Name() string { return c.name }

// ToSchema is the marker in the schema contract.
func (c *EmbeddedSchema) ToSchema(ctx *SchemaContext) Map {
	return c.render(primeSpec("EmbeddedSchema", "embedded-schema"), c.keyFor("embedded-schema", ctx), ctx, nil)
}

// EmbeddedTable marks where a page's table is rendered. PHP:
// Schemas\Components\EmbeddedTable.
type EmbeddedTable struct {
	layoutBase[*EmbeddedTable]
}

// NewEmbeddedTable returns the marker.
func NewEmbeddedTable() *EmbeddedTable {
	c := &EmbeddedTable{}
	c.layoutBase = newLayoutBase(c)
	return c
}

// ComponentType is "EmbeddedTable".
func (c *EmbeddedTable) ComponentType() string { return "EmbeddedTable" }

// ToSchema is the marker in the schema contract.
func (c *EmbeddedTable) ToSchema(ctx *SchemaContext) Map {
	return c.render(primeSpec("EmbeddedTable", "embedded-table"), c.keyFor("embedded-table", ctx), ctx, nil)
}

// EmbeddedRelationManagers marks where a record page's relation managers are rendered.
// PHP: Schemas\Components\EmbeddedRelationManagers.
type EmbeddedRelationManagers struct {
	layoutBase[*EmbeddedRelationManagers]
}

// NewEmbeddedRelationManagers returns the marker.
func NewEmbeddedRelationManagers() *EmbeddedRelationManagers {
	c := &EmbeddedRelationManagers{}
	c.layoutBase = newLayoutBase(c)
	return c
}

// ComponentType is "EmbeddedRelationManagers".
func (c *EmbeddedRelationManagers) ComponentType() string { return "EmbeddedRelationManagers" }

// ToSchema is the marker in the schema contract.
func (c *EmbeddedRelationManagers) ToSchema(ctx *SchemaContext) Map {
	return c.render(primeSpec("EmbeddedRelationManagers", "embedded-relation-managers"), c.keyFor("embedded-relation-managers", ctx), ctx, nil)
}
