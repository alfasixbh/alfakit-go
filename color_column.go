package alfakit

// ColorColumn shows a color swatch per record (CSS colors only: names, hex, rgb(), hsl(),
// oklch(), …). PHP: Tables\Columns\ColorColumn.
type ColorColumn struct {
	columnBase[*ColorColumn]

	size                string
	weight              string
	fontFamily          string
	lineClamp           int
	badge               bool
	copyable            bool
	copyMessage         string
	copyMessageDuration int
	wrap                bool
}

// NewColorColumn returns a color column for an attribute.
func NewColorColumn(name string) *ColorColumn {
	c := &ColorColumn{}
	c.columnBase = newColumnBase(c, name)
	return c
}

// ColumnType is "ColorColumn".
func (c *ColorColumn) ColumnType() string { return "ColorColumn" }

// Size is the text size.
func (c *ColorColumn) Size(size string) *ColorColumn { c.size = size; return c }

// Weight is the font weight.
func (c *ColorColumn) Weight(weight string) *ColorColumn { c.weight = weight; return c }

// FontFamily is `sans`, `serif` or `mono`.
func (c *ColorColumn) FontFamily(family string) *ColorColumn { c.fontFamily = family; return c }

// LineClamp shows at most this many lines.
func (c *ColorColumn) LineClamp(lines int) *ColorColumn { c.lineClamp = lines; return c }

// Badge shows the color in a badge.
func (c *ColorColumn) Badge() *ColorColumn { c.badge = true; return c }

// Copyable lets the user copy the color.
func (c *ColorColumn) Copyable() *ColorColumn { c.copyable = true; return c }

// CopyMessage is shown when the color was copied.
func (c *ColorColumn) CopyMessage(message string) *ColorColumn { c.copyMessage = message; return c }

// CopyMessageDuration is how long the copy message shows, in milliseconds.
func (c *ColorColumn) CopyMessageDuration(milliseconds int) *ColorColumn {
	c.copyMessageDuration = milliseconds
	return c
}

// Wrap wraps a list of colors.
func (c *ColorColumn) Wrap() *ColorColumn { c.wrap = true; return c }

func (c *ColorColumn) schemaProps(*columnContext) Map {
	m := Map{}
	putString(m, "size", c.size)
	putString(m, "weight", c.weight)
	putString(m, "fontFamily", c.fontFamily)
	if c.lineClamp > 0 {
		m["lineClamp"] = c.lineClamp
	}
	putBool(m, "badge", c.badge)
	putBool(m, "copyable", c.copyable)
	putString(m, "copyMessage", c.copyMessage)
	if c.copyMessageDuration > 0 {
		m["copyMessageDuration"] = c.copyMessageDuration
	}
	putBool(m, "wrap", c.wrap)
	return m
}

func (c *ColorColumn) format(cell *Cell) any {
	switch state := cell.State.(type) {
	case nil:
		return nil
	case []any:
		colors := []any{}
		for _, item := range state {
			if color, ok := SanitizeCSSColor(item); ok {
				colors = append(colors, color)
			}
		}
		return colors
	}
	color, _ := SanitizeCSSColor(cell.State)
	return optionalString(color)
}
