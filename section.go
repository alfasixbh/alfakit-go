package alfakit

// Section is a titled card around components, optionally collapsible or aside, with an
// icon, header and footer actions, and content after the header or in the footer. PHP:
// Schemas\Components\Section.
type Section struct {
	layoutBase[*Section]
	headingUsing           func(s *Scope) string
	description            string
	descriptionUsing       func(s *Scope) string
	icon                   string
	headingLevel           int
	collapsible            bool
	collapsed              Condition
	persistCollapsed       bool
	compact                bool
	aside                  bool
	secondary              bool
	headerActions          []*Action
	footerActions          []*Action
	footerActionsAlignment string
	afterHeader            Slot
	footer                 Slot
}

// NewSection returns a section with a heading ("" for none; markup is sent as given) and
// its components.
func NewSection(heading string, components ...Component) *Section {
	c := &Section{}
	c.layoutBase = newLayoutBase(c)
	c.columns, c.columnSpan, c.components = Columns{"default": 1, "lg": 2}, "full", components
	if heading != "" {
		c.label = &heading
	}
	return c
}

// ComponentType is "Section".
func (c *Section) ComponentType() string { return "Section" }

// Schema sets the components (as `->schema([...])`).
func (c *Section) Schema(components ...Component) *Section { c.components = components; return c }

// Heading sets the heading.
func (c *Section) Heading(heading string) *Section {
	c.label, c.labelHidden = &heading, false
	return c
}

// HeadingUsing computes the heading per scope.
func (c *Section) HeadingUsing(heading func(s *Scope) string) *Section {
	c.headingUsing = heading
	return c
}

// Description is shown under the heading.
func (c *Section) Description(text string) *Section { c.description = text; return c }

// DescriptionUsing computes the description per scope.
func (c *Section) DescriptionUsing(text func(s *Scope) string) *Section {
	c.descriptionUsing = text
	return c
}

// Icon is shown beside the heading (a Lucide icon name; Heroicon names are resolved).
func (c *Section) Icon(icon string) *Section { c.icon = icon; return c }

// HeadingLevel is the heading's level, 1 to 6 (default 2, one deeper per enclosing section).
func (c *Section) HeadingLevel(level int) *Section { c.headingLevel = min(max(level, 1), 6); return c }

// Collapsible lets the user collapse the section.
func (c *Section) Collapsible() *Section { c.collapsible = true; return c }

// Collapsed starts the section collapsed (and makes it collapsible).
func (c *Section) Collapsed() *Section { return c.CollapsedWhen(fixed(true)) }

// CollapsedWhen starts the section collapsed when the condition holds.
func (c *Section) CollapsedWhen(condition Condition) *Section {
	c.collapsed, c.collapsible = condition, true
	return c
}

// PersistCollapsed remembers in the browser whether the section is collapsed.
func (c *Section) PersistCollapsed() *Section {
	c.persistCollapsed, c.collapsible = true, true
	return c
}

// Compact uses less padding.
func (c *Section) Compact() *Section { c.compact = true; return c }

// Aside puts the heading and description beside the content.
func (c *Section) Aside() *Section { c.aside = true; return c }

// Secondary is a less prominent section.
func (c *Section) Secondary() *Section { c.secondary = true; return c }

// HeaderActions are actions in the header.
func (c *Section) HeaderActions(actions ...*Action) *Section { c.headerActions = actions; return c }

// FooterActions are actions in the footer.
func (c *Section) FooterActions(actions ...*Action) *Section { c.footerActions = actions; return c }

// FooterActionsAlignment is `start`, `center`, `end` or `between`.
func (c *Section) FooterActionsAlignment(alignment string) *Section {
	c.footerActionsAlignment = alignment
	return c
}

// AfterHeader is content right of the heading: text, markup, components, actions.
func (c *Section) AfterHeader(items ...any) *Section { c.afterHeader = items; return c }

// Footer is content in the footer: text, markup, components, actions.
func (c *Section) Footer(items ...any) *Section { c.footer = items; return c }

// StatePath nests the children's state under a path: `StatePath("meta")` → `meta.seo`.
func (c *Section) StatePath(path string) *Section { return c.setStatePath(path) }

// Relationship nests the children under a singular relationship of the record
// (`author.name`): they are loaded from it and not saved with the record.
func (c *Section) Relationship(name string) *Section { return c.setRelationship(name) }

// Actions are every action of the section (header, footer, slots), to run them.
func (c *Section) Actions() []*Action {
	actions := append([]*Action{}, c.headerActions...)
	actions = append(actions, c.footerActions...)
	actions = append(actions, c.afterHeader.actions()...)
	return append(actions, c.footer.actions()...)
}

// headingFor is the heading for the scope.
func (c *Section) headingFor(s *Scope) string {
	if c.headingUsing != nil {
		return translateLabel(s, c.translateLabel, c.headingUsing(s))
	}
	if c.labelHidden {
		return ""
	}
	return c.labelIn(s)
}

// ToSchema is the section in the schema contract.
func (c *Section) ToSchema(ctx *SchemaContext) Map {
	key := c.keyFor("section", ctx)
	heading := c.headingFor(ctx.Scope)
	level := c.headingLevel
	if level == 0 {
		level = ctx.SectionLevel
	}
	if level == 0 {
		level = 2
	}
	level = min(level, 6)
	description := c.description
	if c.descriptionUsing != nil {
		description = c.descriptionUsing(ctx.Scope)
	}
	slots := c.childContext(key, ctx)

	var persist any
	if c.collapsible && c.persistCollapsed {
		suffix := key
		switch {
		case c.id != "":
			suffix = c.id
		case heading != "":
			suffix = slug(heading)
		}
		persist = "alfakit.section." + suffix
	}
	var headingValue, levelValue any
	if heading != "" {
		headingValue, levelValue = heading, level
	}
	var icon any
	if c.icon != "" {
		icon = ResolveIcon(c.icon)
	}
	var footerAlignment any
	if c.footerActionsAlignment != "" {
		footerAlignment = alignment(c.footerActionsAlignment)
	}

	inner := *ctx
	inner.SectionLevel = min(level+1, 6)
	m := c.render(layoutSpec{kind: "Section", kebab: "section", defaultColumns: Columns{"default": 1}}, key, &inner, Map{
		"label":                  headingValue,
		"heading":                headingValue,
		"headingLevel":           levelValue,
		"description":            nilIfEmpty(description),
		"icon":                   icon,
		"collapsible":            flag(c.collapsible),
		"collapsed":              flag(c.collapsed.eval(ctx.Scope)),
		"persistCollapsed":       persist,
		"afterHeader":            c.afterHeader.value("afterHeader", key, slots),
		"compact":                flag(c.compact),
		"aside":                  flag(c.aside),
		"secondary":              flag(c.secondary),
		"headerActions":          actionsSchema(c.headerActions, ctx.Scope),
		"footerActions":          actionsSchema(c.footerActions, ctx.Scope),
		"footerActionsAlignment": footerAlignment,
		"footer":                 c.footer.value("footer", key, slots),
	})
	return m
}
