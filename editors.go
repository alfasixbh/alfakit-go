package alfakit

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/validation/rule"
)

// RichEditor (HTML, edited with TipTap) and MarkdownEditor (Markdown, previewed as HTML
// rendered on the server). Saved HTML is sanitised (SanitizeHTML); inserted images are
// stored when the form is saved (editor_attachments.go). Not ported: custom blocks, mentions,
// editor plugins, private attachment URLs and attachment providers.

var (
	richToolbar     = []string{"bold", "italic", "underline", "strike", "link", "|", "h2", "h3", "blockquote", "codeBlock", "|", "bulletList", "orderedList", "|", "attachFiles", "undo", "redo"}
	markdownToolbar = []string{"bold", "italic", "strike", "link", "|", "heading", "blockquote", "codeBlock", "|", "bulletList", "orderedList", "table", "|", "attachFiles", "undo", "redo"}
	gridFloating    = []string{"gridAddColumnBefore", "gridAddColumnAfter", "gridDeleteColumn", "gridDelete"}
	attachmentTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}
)

// TextColor is a colour of the `textColor` palette: its CSS value and label.
type TextColor struct {
	Value string
	Label string
}

// textColor is a default colour's name: a translation key.
func textColor(name string) string { return phraseMark + "forms.rich_editor.text_colors." + name }

// defaultTextColors is the default `textColor` palette.
var defaultTextColors = []TextColor{
	{"#dc2626", textColor("red")}, {"#ea580c", textColor("orange")}, {"#d97706", textColor("amber")},
	{"#16a34a", textColor("green")}, {"#0d9488", textColor("teal")}, {"#2563eb", textColor("blue")},
	{"#4f46e5", textColor("indigo")}, {"#9333ea", textColor("purple")}, {"#db2777", textColor("pink")},
	{"#4b5563", textColor("gray")},
}

// ToolbarButtonGroup is a dropdown of toolbar buttons. PHP: RichEditor\ToolbarButtonGroup.
type ToolbarButtonGroup struct {
	label   string
	icon    string
	buttons []string
	textual bool
}

// NewToolbarButtonGroup returns a dropdown with a label and buttons.
func NewToolbarButtonGroup(label string, buttons ...string) *ToolbarButtonGroup {
	return &ToolbarButtonGroup{label: label, buttons: buttons}
}

// Icon is the dropdown's icon.
func (g *ToolbarButtonGroup) Icon(icon string) *ToolbarButtonGroup { g.icon = icon; return g }

// TextualButtons shows the buttons' names instead of icons.
func (g *ToolbarButtonGroup) TextualButtons() *ToolbarButtonGroup { g.textual = true; return g }

// toolbarGroup is a serialised dropdown.
type toolbarGroup struct {
	key    string
	schema Map
}

// serializeToolbar flattens toolbar items: strings are buttons ("|" separates), []string
// and []any are sections with separators around them, *ToolbarButtonGroup is a dropdown.
func serializeToolbar(items []any, disabled []string, groups *[]toolbarGroup) []string {
	out := []string{}
	for _, item := range items {
		switch v := item.(type) {
		case string:
			if v == "|" || !slices.Contains(disabled, v) {
				out = append(out, v)
			}
		case []string:
			nested := make([]any, len(v))
			for i, button := range v {
				nested[i] = button
			}
			out = appendSection(out, serializeToolbar(nested, disabled, groups))
		case []any:
			out = appendSection(out, serializeToolbar(v, disabled, groups))
		case *ToolbarButtonGroup:
			var names []string
			for _, name := range v.buttons {
				if !slices.Contains(disabled, name) {
					names = append(names, name)
				}
			}
			if len(names) == 0 {
				continue
			}
			key := "group:" + strconv.Itoa(len(*groups))
			schema := Map{"label": v.label, "buttons": names}
			if v.icon != "" {
				schema["icon"] = ResolveIcon(v.icon)
			}
			if v.textual {
				schema["textual"] = true
			}
			*groups = append(*groups, toolbarGroup{key, schema})
			out = append(out, key)
		}
	}
	return out
}

func appendSection(out, nested []string) []string {
	if len(nested) > 0 && len(out) > 0 && out[len(out)-1] != "|" {
		out = append(out, "|")
	}
	return append(out, nested...)
}

func flattenToolbar(items []any) []string {
	var out []string
	for _, item := range items {
		switch v := item.(type) {
		case string:
			out = append(out, v)
		case []string:
			out = append(out, v...)
		case []any:
			out = append(out, flattenToolbar(v)...)
		case *ToolbarButtonGroup:
			out = append(out, v.buttons...)
		}
	}
	return out
}

type floatingToolbar struct {
	node  string
	items []any
}

// editorOptions are the options both editors share.
type editorOptions[T any] struct {
	self               T
	toolbar            []any
	disabled           []string
	floating           []floatingToolbar
	disk               string
	directory          string
	acceptedTypes      []string
	maxSize            int
	textColors         []TextColor
	textColorsSet      bool
	customTextColors   bool
	linkProtocols      []string
	minHeight          *int
	maxHeight          *int
	stickyToolbar      bool
	stickyPanels       bool
	stickyOffset       string
	resizableImages    bool
	minimalBlocks      bool
	customBlocksGrid   bool
	searchableBlocks   bool
	activePanel        string
	mergeTags          []string
	mergeTagLabels     map[string]string
	attachmentsEnabled bool
}

func newEditorOptions[T any](self T, toolbar []string) editorOptions[T] {
	items := make([]any, len(toolbar))
	for i, button := range toolbar {
		items[i] = button
	}
	return editorOptions[T]{self: self, toolbar: items, disk: "public", acceptedTypes: attachmentTypes, maxSize: defaultUploadMaxKB, mergeTagLabels: map[string]string{}}
}

// ToolbarButtons sets the toolbar: button names, "|" separators, sections ([]string or
// []any) and *ToolbarButtonGroup dropdowns.
func (e *editorOptions[T]) ToolbarButtons(items ...any) T { e.toolbar = items; return e.self }

// DisableToolbarButtons removes buttons from the toolbars.
func (e *editorOptions[T]) DisableToolbarButtons(buttons ...string) T {
	e.disabled = append(e.disabled, buttons...)
	return e.self
}

// DisableAllToolbarButtons empties the toolbar.
func (e *editorOptions[T]) DisableAllToolbarButtons() T { e.toolbar = nil; return e.self }

// FloatingToolbar is a toolbar shown over a kind of node ("paragraph", "table", "grid").
func (e *editorOptions[T]) FloatingToolbar(node string, items ...any) T {
	e.floating = append(e.floating, floatingToolbar{node, items})
	return e.self
}

// FloatingToolbars sets several floating toolbars (in node name order).
func (e *editorOptions[T]) FloatingToolbars(toolbars map[string][]any) T {
	nodes := make([]string, 0, len(toolbars))
	for node := range toolbars {
		nodes = append(nodes, node)
	}
	sort.Strings(nodes)
	for _, node := range nodes {
		e.floating = append(e.floating, floatingToolbar{node, toolbars[node]})
	}
	return e.self
}

// FileAttachmentsDisk is the disk attachments are saved on (default "public").
func (e *editorOptions[T]) FileAttachmentsDisk(disk string) T { e.disk = disk; return e.self }

// FileAttachmentsDirectory is where on the disk attachments are saved.
func (e *editorOptions[T]) FileAttachmentsDirectory(directory string) T {
	e.directory = directory
	return e.self
}

// FileAttachmentsAcceptedFileTypes are the MIME types of attachments.
func (e *editorOptions[T]) FileAttachmentsAcceptedFileTypes(types ...string) T {
	e.acceptedTypes = types
	return e.self
}

// FileAttachmentsMaxSize is the largest attachment, in kilobytes.
func (e *editorOptions[T]) FileAttachmentsMaxSize(kilobytes int) T {
	e.maxSize = kilobytes
	return e.self
}

// TextColors is the `textColor` palette (unsafe colours are left out).
func (e *editorOptions[T]) TextColors(colors ...TextColor) T {
	e.textColors, e.textColorsSet = colors, true
	return e.self
}

// CustomTextColors lets users pick any colour, not only the palette.
func (e *editorOptions[T]) CustomTextColors() T { e.customTextColors = true; return e.self }

// LinkProtocols are the link protocols allowed (default http, https, mailto, tel).
func (e *editorOptions[T]) LinkProtocols(protocols ...string) T {
	e.linkProtocols = nil
	for _, protocol := range protocols {
		e.linkProtocols = append(e.linkProtocols, strings.ToLower(strings.TrimRight(protocol, ":")))
	}
	return e.self
}

// MinHeight is the editor's minimum height in pixels.
func (e *editorOptions[T]) MinHeight(pixels int) T { e.minHeight = &pixels; return e.self }

// MaxHeight is the editor's maximum height in pixels.
func (e *editorOptions[T]) MaxHeight(pixels int) T { e.maxHeight = &pixels; return e.self }

// StickyToolbar keeps the toolbar in view while scrolling.
func (e *editorOptions[T]) StickyToolbar() T { e.stickyToolbar = true; return e.self }

// StickyPanels keeps the side panels in view while scrolling.
func (e *editorOptions[T]) StickyPanels() T { e.stickyPanels = true; return e.self }

// StickyOffset is a CSS length ("4rem") the sticky parts keep from the top.
func (e *editorOptions[T]) StickyOffset(offset string) T { e.stickyOffset = offset; return e.self }

// ResizableImages lets users resize images.
func (e *editorOptions[T]) ResizableImages() T { e.resizableImages = true; return e.self }

// MinimalCustomBlockControls shows fewer controls on custom blocks.
func (e *editorOptions[T]) MinimalCustomBlockControls() T { e.minimalBlocks = true; return e.self }

// CustomBlocksGrid shows custom blocks in a grid.
func (e *editorOptions[T]) CustomBlocksGrid() T { e.customBlocksGrid = true; return e.self }

// SearchableCustomBlocks adds a search to the custom blocks panel.
func (e *editorOptions[T]) SearchableCustomBlocks() T { e.searchableBlocks = true; return e.self }

// ActivePanel is the side panel open at first ("mergeTags").
func (e *editorOptions[T]) ActivePanel(panel string) T { e.activePanel = panel; return e.self }

// MergeTags are placeholders users insert (`{{ name }}`), labelled from their names.
func (e *editorOptions[T]) MergeTags(tags ...string) T { e.mergeTags = tags; return e.self }

// MergeTagLabels are labels of merge tags by name.
func (e *editorOptions[T]) MergeTagLabels(labels map[string]string) T {
	for tag, label := range labels {
		e.mergeTagLabels[tag] = label
	}
	return e.self
}

func (e *editorOptions[T]) editorProps(m Map, s *Scope) {
	var groups []toolbarGroup
	toolbar := e.toolbar
	if len(e.mergeTags) > 0 && len(toolbar) > 0 && !slices.Contains(flattenToolbar(toolbar), "mergeTags") {
		toolbar = append(slices.Clone(toolbar), "|", "mergeTags")
	}
	buttons := serializeToolbar(toolbar, e.disabled, &groups)
	floating := Map{}
	for _, f := range e.floating {
		if serialized := serializeToolbar(f.items, e.disabled, &groups); len(serialized) > 0 {
			floating[f.node] = serialized
		}
	}
	all := slices.Clone(buttons)
	for _, g := range groups {
		all = append(all, g.schema["buttons"].([]string)...)
	}
	if _, has := floating["grid"]; slices.Contains(all, "grid") && !has {
		var grid []string
		for _, button := range gridFloating {
			if !slices.Contains(e.disabled, button) {
				grid = append(grid, button)
			}
		}
		if len(grid) > 0 {
			floating["grid"] = grid
		}
	}
	for _, list := range floating {
		all = append(all, list.([]string)...)
	}

	m["toolbarButtons"] = buttons
	if len(groups) > 0 {
		schema := Map{}
		for _, g := range groups {
			schema[g.key] = g.schema
		}
		m["toolbarButtonGroups"] = schema
	}
	putMap(m, "floatingToolbars", floating)
	attachments := Map{"disk": e.disk, "directory": nil, "acceptedFileTypes": e.acceptedTypes, "maxSize": e.maxSize}
	if e.directory != "" {
		attachments["directory"] = e.directory
	}
	if s.Request != nil {
		max := e.maxSize
		policy := uploadPolicy{Max: &max, Types: e.acceptedTypes, Owner: uploadOwner(s.User), Exp: s.Now().Add(uploadPolicyTTL).Unix()}
		if token, err := crypt.Encrypt(s.Request, policy); err == nil {
			attachments["uploadPolicy"] = token
		}
	}
	m["fileAttachments"] = attachments
	if slices.Contains(all, "textColor") {
		colors := []Map{}
		palette := defaultTextColors
		if e.textColorsSet {
			palette = e.textColors
		}
		for _, color := range palette {
			if IsSafeColor(color.Value) {
				colors = append(colors, Map{"value": color.Value, "label": translatePhrase(s, color.Label)})
			}
		}
		m["textColors"] = colors
		putBool(m, "customTextColors", e.customTextColors)
	}
	if e.linkProtocols != nil {
		m["linkProtocols"] = e.linkProtocols
	}
	putInt(m, "minHeight", e.minHeight)
	putInt(m, "maxHeight", e.maxHeight)
	putBool(m, "stickyToolbar", e.stickyToolbar)
	putBool(m, "stickyPanels", e.stickyPanels)
	if e.stickyToolbar || e.stickyPanels {
		putString(m, "stickyOffset", e.stickyOffset)
	}
	putBool(m, "resizableImages", e.resizableImages)
	putBool(m, "minimalCustomBlockControls", e.minimalBlocks)
	putBool(m, "customBlocksGrid", e.customBlocksGrid)
	putBool(m, "searchableCustomBlocks", e.searchableBlocks)
	putString(m, "activePanel", e.activePanel)
	if len(e.mergeTags) > 0 {
		tags := []Map{}
		for _, tag := range e.mergeTags {
			label, ok := e.mergeTagLabels[tag]
			if !ok {
				label = LabelFromName(tag, false)
			}
			tags = append(tags, Map{"id": tag, "label": label})
		}
		m["mergeTags"] = tags
	}
}

// RichEditor is a WYSIWYG editor; the state is HTML. PHP: Forms\Components\RichEditor.
type RichEditor struct {
	fieldBase[*RichEditor]
	editorOptions[*RichEditor]
	translatable
}

// NewRichEditor returns a rich editor for a state path.
func NewRichEditor(name string) *RichEditor {
	f := &RichEditor{}
	f.fieldBase = newFieldBase(f, name)
	f.editorOptions = newEditorOptions(f, richToolbar)
	return f
}

// ComponentType is "RichEditor".
func (f *RichEditor) ComponentType() string { return "RichEditor" }

// Translatable edits the HTML once per locale; the state is a map of locale to HTML.
func (f *RichEditor) Translatable(locales ...string) *RichEditor { f.setLocales(locales); return f }

// ToSchema is the editor in the schema contract.
func (f *RichEditor) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("RichEditor", c.Scope)
	f.editorProps(m, c.Scope)
	f.translatableSchema(m, f.IsRequired(c.Scope))
	return m
}

// DefaultState is the default, or null (a map of locales when translatable).
func (f *RichEditor) DefaultState(*Scope) any {
	return editorDefault(&f.translatable, f.baseDefault(nil))
}

// Hydrate reads the record's HTML.
func (f *RichEditor) Hydrate(r *Record, _ *Scope) any {
	return editorHydrate(&f.translatable, r.Get(f.StatePath()))
}

// Dehydrate saves sanitised HTML; blank HTML is null.
func (f *RichEditor) Dehydrate(value any, s *Scope) (any, bool) {
	clean := func(value any) any {
		text, ok := value.(string)
		if !ok {
			return value
		}
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return sanitizeHTMLLinks(text, f.linkProtocols)
	}
	if f.isTranslatable() {
		return f.dehydrateLocales(value, clean), f.keep(s)
	}
	return clean(value), f.keep(s)
}

// Rules are `string`, then the extra rules.
func (f *RichEditor) Rules(s *Scope) FieldRules {
	return f.translatableRules(f.baseRules(s, NewRule("string", rule.String), f.attachmentRule(s)))
}

// MarkdownEditor is a Markdown editor; the state is Markdown, previewed as HTML rendered on
// the server. PHP: Forms\Components\MarkdownEditor.
type MarkdownEditor struct {
	fieldBase[*MarkdownEditor]
	editorOptions[*MarkdownEditor]
	translatable
}

// NewMarkdownEditor returns a Markdown editor for a state path.
func NewMarkdownEditor(name string) *MarkdownEditor {
	f := &MarkdownEditor{}
	f.fieldBase = newFieldBase(f, name)
	f.editorOptions = newEditorOptions(f, markdownToolbar)
	return f
}

// ComponentType is "MarkdownEditor".
func (f *MarkdownEditor) ComponentType() string { return "MarkdownEditor" }

// Translatable edits the Markdown once per locale; the state is a map of locale to text.
func (f *MarkdownEditor) Translatable(locales ...string) *MarkdownEditor {
	f.setLocales(locales)
	return f
}

// ToSchema is the editor in the schema contract, with the state rendered as `html`.
func (f *MarkdownEditor) ToSchema(c *SchemaContext) Map {
	s := c.Scope
	m := f.baseSchema("MarkdownEditor", s)
	f.editorProps(m, s)
	render := func(value any) any {
		if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
			return MarkdownToHTML(text)
		}
		return nil
	}
	state := s.Get(f.StatePath())
	if f.isTranslatable() {
		if locales, ok := state.(map[string]any); ok && len(locales) > 0 {
			html := Map{}
			for code, value := range locales {
				html[code] = render(value)
			}
			m["html"] = html
		}
	} else {
		putValue(m, "html", render(state))
	}
	f.translatableSchema(m, f.IsRequired(s))
	return m
}

// DefaultState is the default, or null (a map of locales when translatable).
func (f *MarkdownEditor) DefaultState(*Scope) any {
	return editorDefault(&f.translatable, f.baseDefault(nil))
}

// Hydrate reads the record's Markdown.
func (f *MarkdownEditor) Hydrate(r *Record, _ *Scope) any {
	return editorHydrate(&f.translatable, r.Get(f.StatePath()))
}

// Dehydrate saves empty Markdown as null.
func (f *MarkdownEditor) Dehydrate(value any, s *Scope) (any, bool) {
	clean := func(value any) any {
		if text, ok := value.(string); ok && text == "" {
			return nil
		}
		return value
	}
	if f.isTranslatable() {
		return f.dehydrateLocales(value, clean), f.keep(s)
	}
	return clean(value), f.keep(s)
}

// Rules are `string`, then the extra rules.
func (f *MarkdownEditor) Rules(s *Scope) FieldRules {
	return f.translatableRules(f.baseRules(s, NewRule("string", rule.String), f.attachmentRule(s)))
}

func editorDefault(t *translatable, value any) any {
	if t.isTranslatable() {
		return t.hydrateLocales(value)
	}
	return value
}

func editorHydrate(t *translatable, value any) any {
	if t.isTranslatable() {
		return t.hydrateLocales(value)
	}
	return value
}
