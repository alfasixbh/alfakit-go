package alfakit

// IconColumn shows an icon per record: the state as a boolean (check or cross), the state
// as an icon name, or an icon chosen per state. A list state shows one icon per item. PHP:
// Tables\Columns\IconColumn.
type IconColumn struct {
	columnBase[*IconColumn]

	boolean    bool
	trueIcon   string
	falseIcon  string
	trueColor  string
	falseColor string
	icon       func(c *Cell) string
	color      func(c *Cell) string
	size       string
	wrap       bool
}

// NewIconColumn returns an icon column for an attribute.
func NewIconColumn(name string) *IconColumn {
	c := &IconColumn{}
	c.columnBase = newColumnBase(c, name)
	return c
}

// ColumnType is "IconColumn".
func (c *IconColumn) ColumnType() string { return "IconColumn" }

// Boolean shows a check (`circle-check`, success) for true and a cross (`circle-x`,
// danger) for false.
func (c *IconColumn) Boolean() *IconColumn { c.boolean = true; return c }

// TrueIcon is the icon of true.
func (c *IconColumn) TrueIcon(icon string) *IconColumn { c.trueIcon = icon; return c }

// FalseIcon is the icon of false.
func (c *IconColumn) FalseIcon(icon string) *IconColumn { c.falseIcon = icon; return c }

// TrueColor is the color of true.
func (c *IconColumn) TrueColor(color string) *IconColumn { c.trueColor = color; return c }

// FalseColor is the color of false.
func (c *IconColumn) FalseColor(color string) *IconColumn { c.falseColor = color; return c }

// Icon is the same icon for every record.
func (c *IconColumn) Icon(icon string) *IconColumn {
	c.icon = func(*Cell) string { return icon }
	return c
}

// IconUsing is an icon per state (c.State is the value, or one item of a list).
func (c *IconColumn) IconUsing(icon func(c *Cell) string) *IconColumn { c.icon = icon; return c }

// Color is the icons' color.
func (c *IconColumn) Color(color string) *IconColumn {
	c.color = func(*Cell) string { return color }
	return c
}

// ColorUsing is a color per state.
func (c *IconColumn) ColorUsing(color func(c *Cell) string) *IconColumn { c.color = color; return c }

// Size is `xs`, `sm`, `md`, `lg`, `xl` or `2xl`.
func (c *IconColumn) Size(size string) *IconColumn { c.size = size; return c }

// Wrap wraps a list of icons.
func (c *IconColumn) Wrap() *IconColumn { c.wrap = true; return c }

func orDefault(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func (c *IconColumn) iconFor(cell *Cell) (string, any) {
	if c.boolean {
		if phpTruthy(cell.State) {
			return resolveIcon(orDefault(c.trueIcon, "circle-check")), orDefault(c.trueColor, "success")
		}
		return resolveIcon(orDefault(c.falseIcon, "circle-x")), orDefault(c.falseColor, "danger")
	}
	icon := ""
	if c.icon != nil {
		icon = c.icon(cell)
	}
	if icon == "" {
		icon, _ = cell.State.(string)
	}
	var color any
	if c.color != nil {
		color = optionalString(c.color(cell))
	}
	return resolveIcon(icon), color
}

func (c *IconColumn) schemaProps(*columnContext) Map {
	m := Map{}
	putBool(m, "wrap", c.wrap)
	return m
}

func (c *IconColumn) format(cell *Cell) any {
	if items, ok := cell.State.([]any); ok {
		out := []any{}
		for _, item := range items {
			if isBlank(item) {
				continue
			}
			if c.boolean {
				out = append(out, phpTruthy(item))
			} else {
				out = append(out, item)
			}
		}
		return out
	}
	if c.boolean {
		return phpTruthy(cell.State)
	}
	return cell.State
}

func (c *IconColumn) cellProps(cell *Cell, _ *columnContext) Map {
	m := Map{}
	if items, ok := cell.State.([]any); ok {
		icons := []Map{}
		for _, item := range items {
			if isBlank(item) {
				continue
			}
			icon, color := c.iconFor(&Cell{Record: cell.Record, State: item, Scope: cell.Scope, Row: cell.Row})
			if icon != "" {
				icons = append(icons, Map{"icon": icon, "color": color})
			}
		}
		m["icons"] = icons
	} else {
		icon, color := c.iconFor(cell)
		putString(m, "icon", icon)
		putValue(m, "color", color)
	}
	putString(m, "size", c.size)
	return m
}
