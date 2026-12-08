package alfakit

// Text and markup in an entry's slots become the layout port's Text and Html components.
// Until that port is merged, these minimal stand-ins send the same JSON for plain content
// (PHP: Text::make($text), Html::make($htmlable)); replace them with NewText / NewHtml then.

func slotTextComponent(text string) Component { return slotContent{kind: "Text", content: text} }

func slotHTMLComponent(markup HTMLString) Component {
	return slotContent{kind: "Html", content: string(markup), html: true}
}

type slotContent struct {
	kind    string
	content string
	html    bool
}

func (c slotContent) ComponentType() string { return c.kind }
func (c slotContent) Children() []Component { return nil }
func (c slotContent) Visible(*Scope) bool   { return true }
func (c slotContent) ToSchema(ctx *SchemaContext) Map {
	m := Map{"type": c.kind, "key": ctx.Key, "content": c.content}
	if c.html {
		m["columnSpan"] = Map{"default": "full"}
	}
	return m
}
