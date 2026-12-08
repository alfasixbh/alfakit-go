package alfakit

import (
	"strings"
)

// TextColumn shows a record's value as text: formatted (dates, "3 days ago", money,
// numbers, limits, Markdown, HTML, lists), in a badge, with colors, icons and a
// description. PHP: Tables\Columns\TextColumn.
type TextColumn struct {
	columnBase[*TextColumn]

	formatState         func(c *Cell) any
	dateFormat          string
	isoFormat           bool
	since               bool
	timezone            string
	tooltipFormat       string
	tooltipKind         string // "php", "iso", "since"
	money               *moneyFormat
	numeric             *numericFormat
	characterLimit      int
	wordLimit           int
	limitEnd            string
	prefix              func(c *Cell) string
	suffix              func(c *Cell) string
	markdown            bool
	html                bool
	unsanitized         bool
	listWithLineBreaks  bool
	bulleted            bool
	separator           *string
	listLimit           int
	expandableList      bool
	placeholder         string
	boolean             bool
	badge               bool
	color               func(c *Cell) string
	icon                func(c *Cell) string
	iconAfter           bool
	iconColor           string
	description         func(c *Cell) string
	descriptionAbove    bool
	size                string
	weight              string
	fontFamily          string
	lineClamp           int
	copyable            bool
	copyMessage         string
	copyMessageDuration int
	wrap                bool
	locale              string
}

type moneyFormat struct {
	currency      string
	divideBy      float64
	locale        string
	inMinorUnits  bool
	decimalPlaces int
}

type numericFormat struct {
	decimalPlaces     int
	maxDecimalPlaces  int
	decimalSeparator  *string
	thousandSeparator *string
	locale            string
}

// NewTextColumn returns a column for an attribute (`author.name` for a relationship,
// `meta.color` inside a JSON column).
func NewTextColumn(name string) *TextColumn {
	c := &TextColumn{limitEnd: "…", locale: "en"}
	c.columnBase = newColumnBase(c, name)
	return c
}

// ColumnType is "TextColumn".
func (c *TextColumn) ColumnType() string { return "TextColumn" }

// FormatStateUsing changes what a cell shows (c.State is the value, or one item of a list).
func (c *TextColumn) FormatStateUsing(format func(c *Cell) any) *TextColumn {
	c.formatState = format
	return c
}

// Date shows a date (`M j, Y`).
func (c *TextColumn) Date() *TextColumn { return c.DateFormat("M j, Y") }

// DateFormat shows a date with a PHP date() pattern.
func (c *TextColumn) DateFormat(format string) *TextColumn {
	c.dateFormat, c.isoFormat = format, false
	return c
}

// DateTime shows a date and time (`M j, Y H:i`).
func (c *TextColumn) DateTime() *TextColumn { return c.DateFormat("M j, Y H:i") }

// Time shows a time (`H:i`).
func (c *TextColumn) Time() *TextColumn { return c.DateFormat("H:i") }

// IsoDate shows a date with a Carbon isoFormat() pattern ("" for `L`).
func (c *TextColumn) IsoDate(format string) *TextColumn { return c.iso(format, "L") }

// IsoDateTime shows a date and time with an isoFormat() pattern ("" for `LLL`).
func (c *TextColumn) IsoDateTime(format string) *TextColumn { return c.iso(format, "LLL") }

// IsoTime shows a time with an isoFormat() pattern ("" for `LT`).
func (c *TextColumn) IsoTime(format string) *TextColumn { return c.iso(format, "LT") }

func (c *TextColumn) iso(format, fallback string) *TextColumn {
	if format == "" {
		format = fallback
	}
	c.dateFormat, c.isoFormat = format, true
	return c
}

// Since shows "3 days ago".
func (c *TextColumn) Since() *TextColumn { c.since = true; return c }

// Timezone is the timezone dates are shown in (default UTC).
func (c *TextColumn) Timezone(timezone string) *TextColumn { c.timezone = timezone; return c }

// DateTooltip shows the date in a tooltip ("" for `M j, Y`).
func (c *TextColumn) DateTooltip(format string) *TextColumn { return c.tip("php", format, "M j, Y") }

// DateTimeTooltip shows the date and time in a tooltip ("" for `M j, Y H:i`).
func (c *TextColumn) DateTimeTooltip(format string) *TextColumn {
	return c.tip("php", format, "M j, Y H:i")
}

// TimeTooltip shows the time in a tooltip ("" for `H:i`).
func (c *TextColumn) TimeTooltip(format string) *TextColumn { return c.tip("php", format, "H:i") }

// IsoDateTooltip shows the date in a tooltip with an isoFormat() pattern ("" for `L`).
func (c *TextColumn) IsoDateTooltip(format string) *TextColumn { return c.tip("iso", format, "L") }

// IsoDateTimeTooltip is IsoDateTooltip with `LLL` by default.
func (c *TextColumn) IsoDateTimeTooltip(format string) *TextColumn {
	return c.tip("iso", format, "LLL")
}

// IsoTimeTooltip is IsoDateTooltip with `LT` by default.
func (c *TextColumn) IsoTimeTooltip(format string) *TextColumn { return c.tip("iso", format, "LT") }

// SinceTooltip shows "3 days ago" in a tooltip.
func (c *TextColumn) SinceTooltip() *TextColumn { return c.tip("since", "", "") }

func (c *TextColumn) tip(kind, format, fallback string) *TextColumn {
	if format == "" {
		format = fallback
	}
	c.tooltipKind, c.tooltipFormat = kind, format
	return c
}

// Money shows an amount in a currency (`USD`).
func (c *TextColumn) Money(currency string) *TextColumn {
	c.money = &moneyFormat{currency: currency, decimalPlaces: -1}
	return c
}

// DivideBy divides amounts first (`Money("EUR").DivideBy(100)`).
func (c *TextColumn) DivideBy(divisor float64) *TextColumn {
	if c.money != nil {
		c.money.divideBy = divisor
	}
	return c
}

// InMinorUnits reads amounts as integers of the smallest unit (cents, yen, fils).
func (c *TextColumn) InMinorUnits() *TextColumn {
	if c.money != nil {
		c.money.inMinorUnits = true
	}
	return c
}

// Locale is the locale numbers and money are written in (`de`: `1.234,50 €`).
func (c *TextColumn) Locale(locale string) *TextColumn {
	c.locale = locale
	if c.money != nil {
		c.money.locale = locale
	}
	if c.numeric != nil {
		c.numeric.locale = locale
	}
	return c
}

// DecimalPlaces fixes the decimals of Money or Numeric.
func (c *TextColumn) DecimalPlaces(places int) *TextColumn {
	if c.money != nil {
		c.money.decimalPlaces = places
	}
	if c.numeric != nil {
		c.numeric.decimalPlaces = places
	}
	return c
}

// Numeric shows a number in the locale (at most 3 decimals unless set).
func (c *TextColumn) Numeric() *TextColumn {
	c.numeric = &numericFormat{decimalPlaces: -1, maxDecimalPlaces: -1}
	return c
}

// MaxDecimalPlaces shows at most this many decimals, trailing zeros dropped.
func (c *TextColumn) MaxDecimalPlaces(places int) *TextColumn {
	if c.numeric != nil {
		c.numeric.maxDecimalPlaces = places
	}
	return c
}

// Separators fixes the separators instead of the locale's: `Separators(",", ".")`.
func (c *TextColumn) Separators(decimal, thousands string) *TextColumn {
	if c.numeric != nil {
		c.numeric.decimalSeparator, c.numeric.thousandSeparator = &decimal, &thousands
	}
	return c
}

// Limit shows at most length characters, then `…`.
func (c *TextColumn) Limit(length int) *TextColumn { c.characterLimit = length; return c }

// Words shows at most this many words, then `…`.
func (c *TextColumn) Words(words int) *TextColumn { c.wordLimit = words; return c }

// LimitEnd is what follows cut text (`…` by default).
func (c *TextColumn) LimitEnd(end string) *TextColumn { c.limitEnd = end; return c }

// Prefix is shown before the text.
func (c *TextColumn) Prefix(prefix string) *TextColumn {
	c.prefix = func(*Cell) string { return prefix }
	return c
}

// PrefixUsing is a prefix per record.
func (c *TextColumn) PrefixUsing(prefix func(c *Cell) string) *TextColumn {
	c.prefix = prefix
	return c
}

// Suffix is shown after the text.
func (c *TextColumn) Suffix(suffix string) *TextColumn {
	c.suffix = func(*Cell) string { return suffix }
	return c
}

// SuffixUsing is a suffix per record.
func (c *TextColumn) SuffixUsing(suffix func(c *Cell) string) *TextColumn {
	c.suffix = suffix
	return c
}

// Markdown renders the text as Markdown, escaped and sanitised.
func (c *TextColumn) Markdown() *TextColumn { c.markdown = true; return c }

// HTML renders the text as HTML, sanitised (scripts, event handlers and unsafe URLs
// removed).
func (c *TextColumn) HTML() *TextColumn { c.html = true; return c }

// HTMLUnsanitized renders the text as HTML as it is: only for trusted content.
func (c *TextColumn) HTMLUnsanitized() *TextColumn {
	c.html, c.unsanitized = true, true
	return c
}

// ListWithLineBreaks shows a list state one item per line.
func (c *TextColumn) ListWithLineBreaks() *TextColumn { c.listWithLineBreaks = true; return c }

// Bulleted shows a list state as bullets.
func (c *TextColumn) Bulleted() *TextColumn {
	c.bulleted, c.listWithLineBreaks = true, true
	return c
}

// Separator splits a text state into a list (`"a,b,c"`).
func (c *TextColumn) Separator(separator string) *TextColumn { c.separator = &separator; return c }

// LimitList shows at most limit items of a list, then "and N more".
func (c *TextColumn) LimitList(limit int) *TextColumn { c.listLimit = limit; return c }

// ExpandableLimitedList puts the items past LimitList behind a "+N more" button.
func (c *TextColumn) ExpandableLimitedList() *TextColumn { c.expandableList = true; return c }

// Placeholder is shown when the state is blank.
func (c *TextColumn) Placeholder(text string) *TextColumn { c.placeholder = text; return c }

// Boolean shows the state as true or false.
func (c *TextColumn) Boolean() *TextColumn { c.boolean = true; return c }

// Badge shows the text in a badge.
func (c *TextColumn) Badge() *TextColumn { c.badge = true; return c }

// Color is the text's or badge's color (`primary`, `success`, `danger`, …).
func (c *TextColumn) Color(color string) *TextColumn {
	c.color = func(*Cell) string { return color }
	return c
}

// ColorUsing is a color per record ("" for none).
func (c *TextColumn) ColorUsing(color func(c *Cell) string) *TextColumn { c.color = color; return c }

// Icon is shown before the text.
func (c *TextColumn) Icon(icon string) *TextColumn {
	c.icon = func(*Cell) string { return icon }
	return c
}

// IconUsing is an icon per record ("" for none).
func (c *TextColumn) IconUsing(icon func(c *Cell) string) *TextColumn { c.icon = icon; return c }

// IconAfter shows the icon after the text.
func (c *TextColumn) IconAfter() *TextColumn { c.iconAfter = true; return c }

// IconColor is the icon's color.
func (c *TextColumn) IconColor(color string) *TextColumn { c.iconColor = color; return c }

// Description is a line of text below the state.
func (c *TextColumn) Description(description string) *TextColumn {
	c.description = func(*Cell) string { return description }
	return c
}

// DescriptionUsing is a description per record.
func (c *TextColumn) DescriptionUsing(description func(c *Cell) string) *TextColumn {
	c.description = description
	return c
}

// DescriptionAbove puts the description above the state.
func (c *TextColumn) DescriptionAbove() *TextColumn { c.descriptionAbove = true; return c }

// Size is `xs`, `sm`, `md` or `lg`.
func (c *TextColumn) Size(size string) *TextColumn { c.size = size; return c }

// Weight is `thin` … `black`.
func (c *TextColumn) Weight(weight string) *TextColumn { c.weight = weight; return c }

// FontFamily is `sans`, `serif` or `mono`.
func (c *TextColumn) FontFamily(family string) *TextColumn { c.fontFamily = family; return c }

// LineClamp shows at most this many lines.
func (c *TextColumn) LineClamp(lines int) *TextColumn { c.lineClamp = lines; return c }

// Copyable lets the user copy the text.
func (c *TextColumn) Copyable() *TextColumn { c.copyable = true; return c }

// CopyMessage is shown when the text was copied.
func (c *TextColumn) CopyMessage(message string) *TextColumn { c.copyMessage = message; return c }

// CopyMessageDuration is how long the copy message shows, in milliseconds.
func (c *TextColumn) CopyMessageDuration(milliseconds int) *TextColumn {
	c.copyMessageDuration = milliseconds
	return c
}

// Wrap wraps long text.
func (c *TextColumn) Wrap() *TextColumn { c.wrap = true; return c }

func (c *TextColumn) timezoneName() string {
	if c.timezone != "" {
		return c.timezone
	}
	return "UTC"
}

// format is the display of the state: a list of formatted items or one formatted value.
func (c *TextColumn) format(cell *Cell) any {
	state := cell.State
	if text, ok := state.(string); ok && c.separator != nil {
		var parts []any
		for part := range strings.SplitSeq(text, *c.separator) {
			parts = append(parts, strings.TrimSpace(part))
		}
		state = parts
	}
	if items, ok := state.([]any); ok {
		formatted := []any{}
		for _, item := range items {
			if isBlank(item) {
				continue
			}
			formatted = append(formatted, c.formatOne(&Cell{Record: cell.Record, State: item, Scope: cell.Scope, Row: cell.Row}))
		}
		if !c.expandableList && c.listLimit > 0 && len(formatted) > c.listLimit {
			remaining := len(formatted) - c.listLimit
			formatted = append(formatted[:c.listLimit], "and "+itoa(remaining)+" more")
		}
		return formatted
	}
	return c.formatOne(&Cell{Record: cell.Record, State: state, Scope: cell.Scope, Row: cell.Row})
}

// formatOne is one value through FormatStateUsing, booleans, dates, money, numbers, limits,
// Markdown, prefix and suffix.
func (c *TextColumn) formatOne(cell *Cell) any {
	state := cell.State
	if c.formatState != nil {
		state = c.formatState(cell)
	}
	if state == nil || state == "" {
		return nil
	}
	if c.boolean {
		return phpTruthy(state)
	}
	if c.since || c.dateFormat != "" {
		if moment, ok := parseDate(state); ok {
			date := inTimezone(moment, c.timezoneName())
			switch {
			case c.since:
				state = since(moment, cell.Scope.Now())
			case c.isoFormat:
				state = isoDate(date, c.dateFormat)
			default:
				state = phpDate(date, c.dateFormat)
			}
		}
	}
	if c.money != nil {
		if amount, ok := numericValue(state); ok {
			currency := strings.ToUpper(c.money.currency)
			if currency == "" {
				currency = "USD"
			}
			locale := c.money.locale
			if locale == "" {
				locale = c.locale
			}
			switch {
			case c.money.inMinorUnits:
				amount /= minorUnitDivisor(currency)
			case c.money.divideBy != 0:
				amount /= c.money.divideBy
			}
			state = formatMoney(amount, currency, locale, c.money.decimalPlaces)
		}
	} else if c.numeric != nil {
		if number, ok := numericValue(state); ok {
			state = c.formatNumber(number)
		}
	}
	switch state.(type) {
	case []any, map[string]any:
		return state
	}
	text := phpString(state)
	if c.characterLimit > 0 {
		text = limitText(text, c.characterLimit, c.limitEnd)
	}
	if c.wordLimit > 0 {
		text = limitWords(text, c.wordLimit, c.limitEnd)
	}
	if c.markdown {
		text = markdown(text)
	}
	prefix, suffix := "", ""
	if c.prefix != nil {
		prefix = c.prefix(cell)
	}
	if c.suffix != nil {
		suffix = c.suffix(cell)
	}
	if c.markdown {
		prefix, suffix = escapeHTML(prefix), escapeHTML(suffix)
	}
	text = prefix + text + suffix
	if c.html && !c.markdown && !c.unsanitized {
		text = sanitizeHTML(text)
	}
	return text
}

func (c *TextColumn) formatNumber(number float64) string {
	n := c.numeric
	if n.decimalSeparator != nil || n.thousandSeparator != nil {
		places := n.decimalPlaces
		if places < 0 {
			places = max(n.maxDecimalPlaces, 0)
		}
		decimal, thousands := ".", ","
		if n.decimalSeparator != nil {
			decimal = *n.decimalSeparator
		}
		if n.thousandSeparator != nil {
			thousands = *n.thousandSeparator
		}
		formatted := numberFormat(number, places, decimal, thousands)
		if n.decimalPlaces < 0 && n.maxDecimalPlaces >= 0 && places > 0 {
			formatted = strings.TrimSuffix(strings.TrimRight(formatted, "0"), decimal)
		}
		return formatted
	}
	locale := n.locale
	if locale == "" {
		locale = c.locale
	}
	return formatLocaleNumber(number, n.decimalPlaces, n.maxDecimalPlaces, locale)
}

// numericValue reads a number from a state ("3.5" included).
func numericValue(state any) (float64, bool) {
	if flag, ok := state.(bool); ok {
		if flag {
			return 1, true
		}
		return 0, true
	}
	return toFloat(state)
}

func (c *TextColumn) tooltipFor(cell *Cell) string {
	if c.tooltipKind == "" {
		return ""
	}
	moment, ok := parseDate(cell.State)
	if !ok {
		return ""
	}
	date := inTimezone(moment, c.timezoneName())
	switch c.tooltipKind {
	case "iso":
		return isoDate(date, c.tooltipFormat)
	case "since":
		return since(moment, cell.Scope.Now())
	}
	return phpDate(date, c.tooltipFormat)
}

func (c *TextColumn) schemaProps(*columnContext) Map {
	m := Map{}
	putBool(m, "html", c.html || c.markdown)
	putBool(m, "listWithLineBreaks", c.listWithLineBreaks)
	putBool(m, "bulleted", c.bulleted)
	putString(m, "placeholder", c.placeholder)
	putBool(m, "boolean", c.boolean)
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
	if c.expandableList && c.listLimit > 0 {
		m["expandableLimitedList"], m["listLimit"] = true, c.listLimit
	}
	if c.description != nil {
		m["descriptionPosition"] = "below"
		if c.descriptionAbove {
			m["descriptionPosition"] = "above"
		}
	}
	return m
}

func (c *TextColumn) cellProps(cell *Cell, _ *columnContext) Map {
	m := Map{}
	if c.tooltip == nil {
		putString(m, "tooltip", c.tooltipFor(cell))
	}
	if c.color != nil {
		putString(m, "color", c.color(cell))
	}
	if c.icon != nil {
		if icon := c.icon(cell); icon != "" {
			m["icon"] = resolveIcon(icon)
			m["iconPosition"] = "before"
			if c.iconAfter {
				m["iconPosition"] = "after"
			}
		}
	}
	putString(m, "iconColor", c.iconColor)
	if c.description != nil {
		putString(m, "description", c.description(cell))
	}
	return m
}

func itoa(n int) string { return phpString(int64(n)) }
