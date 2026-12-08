package alfakit

import (
	"strconv"
	"strings"
	"time"
)

// EnumCase is a case of an enum the state is one of (PHP `->enum(Status::class)` with
// HasLabel, HasColor, HasIcon): the stored value and how it is shown.
type EnumCase struct {
	Value any
	Label string
	Color string
	Icon  string
}

func (c EnumCase) matches(value any) bool {
	want, ok := scalarText(c.Value)
	got, ok2 := scalarText(value)
	return ok && ok2 && want == got
}

// enumCaseOf is the case a value is, or nil.
func enumCaseOf(cases []EnumCase, value any) *EnumCase {
	for i := range cases {
		if cases[i].matches(value) {
			return &cases[i]
		}
	}
	return nil
}

// entryStrings are the infolist texts the server sends, per locale (English by default).
type entryStrings struct {
	more, key, value string
}

var entryTranslations = map[string]entryStrings{
	"en": {more: "and :count more", key: "Key", value: "Value"},
	"de": {more: "und :count weitere", key: "Schlüssel", value: "Wert"},
}

func entryStringsFor(locale string) entryStrings {
	if strings, ok := entryTranslations[locale]; ok {
		return strings
	}
	return entryTranslations["en"]
}

type dateTooltip struct {
	kind, format string
}

type moneyFormat struct {
	currency      string
	divideBy      float64
	inMinorUnits  bool
	decimalPlaces int
}

type numericFormat struct {
	decimalPlaces    int
	decimalSeparator string
	thousands        string
	maxDecimalPlaces int
}

// TextEntry shows a value as text: formatted (dates, money, numbers, limits, lists, HTML),
// styled (badge, colour, icon, size, weight) and copyable. PHP: Infolists\Components\TextEntry.
type TextEntry struct {
	entryBase[*TextEntry]

	formatUsing    func(item EntryItem) any
	dateKind       string
	dateFormat     string
	since          bool
	timezone       string
	money          *moneyFormat
	numeric        *numericFormat
	locale         string
	characterLimit int
	limitEnd       string
	wordLimit      int
	prefix, suffix string
	prefixUsing    func(item EntryItem) string
	suffixUsing    func(item EntryItem) string
	markdown       bool
	html           bool
	sanitize       bool
	lineBreaks     bool
	bulleted       bool
	separator      *string
	listLimit      int
	expandable     bool
	boolean        bool
	color          string
	colorUsing     func(item EntryItem) string
	icon           string
	iconUsing      func(item EntryItem) string
	iconAfter      bool
	iconColor      string
	size, weight   string
	fontFamily     string
	lineClamp      int
	badge          bool
	copyable       bool
	copyMessage    string
	copyDuration   int
	wrap           bool
	prose          bool
	tooltipOfDate  *dateTooltip
	enumCases      []EnumCase
	hasEnumCases   bool
}

// NewTextEntry returns a text entry for an attribute (or dotted relationship path).
func NewTextEntry(name string) *TextEntry {
	e := &TextEntry{limitEnd: "…", sanitize: true}
	e.entryBase = newEntryBase(e, name)
	return e
}

// ComponentType is "TextEntry".
func (e *TextEntry) ComponentType() string { return "TextEntry" }

// FormatStateUsing formats each value (each item of a list): return a value, or an
// [HTMLString] to send markup as is.
func (e *TextEntry) FormatStateUsing(format func(item EntryItem) any) *TextEntry {
	e.formatUsing = format
	return e
}

func firstOr(values []string, fallback string) string {
	if len(values) > 0 && values[0] != "" {
		return values[0]
	}
	return fallback
}

// Date shows a date with PHP's format characters (default "M j, Y").
func (e *TextEntry) Date(format ...string) *TextEntry {
	e.dateKind, e.dateFormat = "php", firstOr(format, "M j, Y")
	return e
}

// DateTime shows a date and time (default "M j, Y H:i").
func (e *TextEntry) DateTime(format ...string) *TextEntry {
	e.dateKind, e.dateFormat = "php", firstOr(format, "M j, Y H:i")
	return e
}

// Time shows a time (default "H:i").
func (e *TextEntry) Time(format ...string) *TextEntry {
	e.dateKind, e.dateFormat = "php", firstOr(format, "H:i")
	return e
}

// IsoDate shows a date with moment-style tokens (default "L").
func (e *TextEntry) IsoDate(format ...string) *TextEntry {
	e.dateKind, e.dateFormat = "iso", firstOr(format, "L")
	return e
}

// IsoDateTime shows a date and time with moment-style tokens (default "LLL").
func (e *TextEntry) IsoDateTime(format ...string) *TextEntry {
	e.dateKind, e.dateFormat = "iso", firstOr(format, "LLL")
	return e
}

// IsoTime shows a time with moment-style tokens (default "LT").
func (e *TextEntry) IsoTime(format ...string) *TextEntry {
	e.dateKind, e.dateFormat = "iso", firstOr(format, "LT")
	return e
}

// Since shows a date relative to now: "9 months ago".
func (e *TextEntry) Since() *TextEntry { e.since = true; return e }

// Timezone is the timezone dates are shown in (default: the panel's).
func (e *TextEntry) Timezone(timezone string) *TextEntry { e.timezone = timezone; return e }

func (e *TextEntry) setTooltip(kind, format string) *TextEntry {
	e.tooltipOfDate = &dateTooltip{kind: kind, format: format}
	return e
}

// DateTooltip shows the date in a tooltip (default "M j, Y").
func (e *TextEntry) DateTooltip(format ...string) *TextEntry {
	return e.setTooltip("date", firstOr(format, "M j, Y"))
}

// DateTimeTooltip shows the date and time in a tooltip (default "M j, Y H:i").
func (e *TextEntry) DateTimeTooltip(format ...string) *TextEntry {
	return e.setTooltip("date", firstOr(format, "M j, Y H:i"))
}

// TimeTooltip shows the time in a tooltip (default "H:i").
func (e *TextEntry) TimeTooltip(format ...string) *TextEntry {
	return e.setTooltip("date", firstOr(format, "H:i"))
}

// IsoDateTooltip shows the date in a tooltip with moment-style tokens (default "L").
func (e *TextEntry) IsoDateTooltip(format ...string) *TextEntry {
	return e.setTooltip("iso", firstOr(format, "L"))
}

// IsoDateTimeTooltip shows the date and time in a tooltip (default "LLL").
func (e *TextEntry) IsoDateTimeTooltip(format ...string) *TextEntry {
	return e.setTooltip("iso", firstOr(format, "LLL"))
}

// IsoTimeTooltip shows the time in a tooltip (default "LT").
func (e *TextEntry) IsoTimeTooltip(format ...string) *TextEntry {
	return e.setTooltip("iso", firstOr(format, "LT"))
}

// SinceTooltip shows the relative date in a tooltip.
func (e *TextEntry) SinceTooltip() *TextEntry { return e.setTooltip("since", "") }

func (e *TextEntry) moneyFormat() *moneyFormat {
	if e.money == nil {
		e.money = &moneyFormat{decimalPlaces: -1}
	}
	return e.money
}

// Money shows the state as money in a currency (default: the panel's).
func (e *TextEntry) Money(currency ...string) *TextEntry {
	e.money = &moneyFormat{currency: firstOr(currency, ""), decimalPlaces: -1}
	return e
}

// DivideBy divides the amount first (100 for cents).
func (e *TextEntry) DivideBy(divisor float64) *TextEntry {
	e.moneyFormat().divideBy = divisor
	return e
}

// InMinorUnits reads the state in the currency's minor units (cents).
func (e *TextEntry) InMinorUnits() *TextEntry {
	e.moneyFormat().inMinorUnits = true
	return e
}

// MoneyDecimalPlaces shows money with other fraction digits than the currency's.
func (e *TextEntry) MoneyDecimalPlaces(places int) *TextEntry {
	e.moneyFormat().decimalPlaces = places
	return e
}

func (e *TextEntry) numericFormat() *numericFormat {
	if e.numeric == nil {
		e.numeric = &numericFormat{decimalPlaces: -1, maxDecimalPlaces: -1}
	}
	return e.numeric
}

// Numeric shows the state as a number in the locale's format; a decimal-places argument
// fixes the fraction digits.
func (e *TextEntry) Numeric(decimalPlaces ...int) *TextEntry {
	n := e.numericFormat()
	n.decimalPlaces = -1
	if len(decimalPlaces) > 0 {
		n.decimalPlaces = decimalPlaces[0]
	}
	return e
}

// MaxDecimalPlaces shows at most this many fraction digits.
func (e *TextEntry) MaxDecimalPlaces(places int) *TextEntry {
	e.numericFormat().maxDecimalPlaces = places
	return e
}

// Separators uses explicit decimal and thousands separators instead of the locale's ("" for
// the default "." and ",").
func (e *TextEntry) Separators(decimal, thousands string) *TextEntry {
	n := e.numericFormat()
	n.decimalSeparator, n.thousands = decimal, thousands
	return e
}

// Locale formats numbers and money in a locale (default: the application's).
func (e *TextEntry) Locale(locale string) *TextEntry { e.locale = locale; return e }

// Limit shows at most this many characters, then "…".
func (e *TextEntry) Limit(length int) *TextEntry { e.characterLimit = length; return e }

// Words shows at most this many words, then "…".
func (e *TextEntry) Words(words int) *TextEntry { e.wordLimit = words; return e }

// LimitEnd is what follows a cut text (default "…").
func (e *TextEntry) LimitEnd(end string) *TextEntry { e.limitEnd = end; return e }

// Prefix is shown before the value.
func (e *TextEntry) Prefix(prefix string) *TextEntry { e.prefix = prefix; return e }

// PrefixUsing computes the prefix per item.
func (e *TextEntry) PrefixUsing(prefix func(item EntryItem) string) *TextEntry {
	e.prefixUsing = prefix
	return e
}

// Suffix is shown after the value.
func (e *TextEntry) Suffix(suffix string) *TextEntry { e.suffix = suffix; return e }

// SuffixUsing computes the suffix per item.
func (e *TextEntry) SuffixUsing(suffix func(item EntryItem) string) *TextEntry {
	e.suffixUsing = suffix
	return e
}

// Markdown marks the state as Markdown. CommonMark rendering is not ported: the text is
// sent escaped in a paragraph, as HTML.
func (e *TextEntry) Markdown() *TextEntry { e.markdown = true; return e }

// HTML marks the state as HTML, sanitised (see SanitizeHTML).
func (e *TextEntry) HTML() *TextEntry { e.html = true; return e }

// SanitizeHTML(false) sends the HTML state unsanitised (only for trusted values).
func (e *TextEntry) SanitizeHTML(sanitize bool) *TextEntry { e.sanitize = sanitize; return e }

// ListWithLineBreaks shows each item of a list on its own line.
func (e *TextEntry) ListWithLineBreaks() *TextEntry { e.lineBreaks = true; return e }

// Bulleted shows each item of a list as a bullet.
func (e *TextEntry) Bulleted() *TextEntry { e.bulleted, e.lineBreaks = true, true; return e }

// Separator splits a text state into a list.
func (e *TextEntry) Separator(separator string) *TextEntry { e.separator = &separator; return e }

// LimitList shows at most this many items, then "and N more".
func (e *TextEntry) LimitList(limit int) *TextEntry { e.listLimit = limit; return e }

// ExpandableLimitedList lets the renderer show the rest of a limited list.
func (e *TextEntry) ExpandableLimitedList() *TextEntry { e.expandable = true; return e }

// Boolean shows the state as true or false (an icon).
func (e *TextEntry) Boolean() *TextEntry { e.boolean = true; return e }

// Color is the text's (or badge's) colour.
func (e *TextEntry) Color(color string) *TextEntry { e.color, e.colorUsing = color, nil; return e }

// ColorUsing computes the colour per item (per related record for a relationship list).
func (e *TextEntry) ColorUsing(color func(item EntryItem) string) *TextEntry {
	e.colorUsing = color
	return e
}

// Icon is shown beside the value.
func (e *TextEntry) Icon(icon string) *TextEntry { e.icon, e.iconUsing = icon, nil; return e }

// IconUsing computes the icon per item.
func (e *TextEntry) IconUsing(icon func(item EntryItem) string) *TextEntry {
	e.iconUsing = icon
	return e
}

// IconAfter puts the icon after the value.
func (e *TextEntry) IconAfter() *TextEntry { e.iconAfter = true; return e }

// IconColor is the icon's colour.
func (e *TextEntry) IconColor(color string) *TextEntry { e.iconColor = color; return e }

// Size is the text size ("sm", "lg"…).
func (e *TextEntry) Size(size string) *TextEntry { e.size = size; return e }

// Weight is the font weight ("bold"…).
func (e *TextEntry) Weight(weight string) *TextEntry { e.weight = weight; return e }

// FontFamily is the font family ("mono"…).
func (e *TextEntry) FontFamily(family string) *TextEntry { e.fontFamily = family; return e }

// LineClamp cuts the text after this many lines.
func (e *TextEntry) LineClamp(lines int) *TextEntry { e.lineClamp = lines; return e }

// Badge shows the value as a badge.
func (e *TextEntry) Badge() *TextEntry { e.badge = true; return e }

// Copyable adds a button that copies the value.
func (e *TextEntry) Copyable() *TextEntry { e.copyable = true; return e }

// CopyMessage is shown after copying.
func (e *TextEntry) CopyMessage(message string) *TextEntry { e.copyMessage = message; return e }

// CopyMessageDuration is how long the copy message shows, in milliseconds.
func (e *TextEntry) CopyMessageDuration(milliseconds int) *TextEntry {
	e.copyDuration = milliseconds
	return e
}

// Wrap lets the text wrap.
func (e *TextEntry) Wrap() *TextEntry { e.wrap = true; return e }

// Prose uses typography styles for HTML and Markdown.
func (e *TextEntry) Prose() *TextEntry { e.prose = true; return e }

// EnumCases shows the state by its case's label, with the case's colour and icon.
func (e *TextEntry) EnumCases(cases ...EnumCase) *TextEntry {
	e.enumCases, e.hasEnumCases = cases, true
	return e
}

func (e *TextEntry) numberLocale(s *Scope) string {
	if e.locale != "" {
		return e.locale
	}
	return s.Formatting.Locale
}

// formatState is PHP's formatState(): one value (or one item of a list) as it is shown.
func (e *TextEntry) formatState(value any, related map[string]any, s *Scope) any {
	item := EntryItem{State: value, Record: s.Record, Related: related, Scope: s}
	var state any
	switch {
	case e.formatUsing != nil:
		state = plain(e.formatUsing(item))
	case enumCaseOf(e.enumCases, value) != nil:
		state = enumCaseOf(e.enumCases, value).Label
	default:
		state = value
	}
	if markup, ok := state.(HTMLString); ok {
		return string(markup)
	}
	if state == nil || state == "" {
		return nil
	}
	if e.boolean {
		return truthyPHP(state)
	}
	if e.since || e.dateKind != "" {
		state = e.formatDate(state, s)
	}
	if e.money != nil {
		if amount, ok := numericValue(state); ok {
			if formatted, ok := e.formatMoney(amount, state, s); ok {
				state = formatted
			} else {
				state, _ = scalarText(state)
			}
		}
	} else if e.numeric != nil {
		if number, ok := numericValue(state); ok {
			state = e.formatNumber(number, s)
		}
	}

	text, ok := scalarText(state)
	if !ok {
		return state
	}
	if e.characterLimit > 0 {
		text = LimitText(text, e.characterLimit, e.limitEnd)
	}
	if e.wordLimit > 0 {
		text = LimitWords(text, e.wordLimit, e.limitEnd)
	}
	if e.markdown {
		text = "<p>" + EscapeHTML(text) + "</p>\n"
	}
	textItem := EntryItem{State: text, Record: s.Record, Related: related, Scope: s}
	prefix, suffix := e.prefix, e.suffix
	if e.prefixUsing != nil {
		prefix = e.prefixUsing(textItem)
	}
	if e.suffixUsing != nil {
		suffix = e.suffixUsing(textItem)
	}
	if e.markdown {
		prefix, suffix = EscapeHTML(prefix), EscapeHTML(suffix)
	}
	text = prefix + text + suffix
	if e.html && !e.markdown && e.sanitize {
		text = SanitizeHTML(text)
	}
	return text
}

// dateText formats a date state for display, and false when it is not a date.
func dateText(state any, kind, format, timezone string, s *Scope) (string, bool) {
	if _, isText := state.(string); !isText {
		if _, isTime := state.(time.Time); !isTime {
			return "", false
		}
	}
	f := s.Formatting
	now := f.NowIn(s.Context())
	parsed, ok := ParseDate(state, f.StorageLocation(), now)
	if !ok {
		return "", false
	}
	shown := parsed.In(f.Location())
	if timezone != "" {
		shown = parsed.In(location(timezone))
	}
	switch kind {
	case "since":
		return DiffForHumans(shown, now), true
	case "iso":
		return ISOFormat(shown, format, f.Locale), true
	}
	return PHPDate(shown, format), true
}

func (e *TextEntry) formatDate(state any, s *Scope) any {
	kind := e.dateKind
	if e.since {
		kind = "since"
	}
	if text, ok := dateText(state, kind, e.dateFormat, e.timezone, s); ok {
		return text
	}
	return state
}

func (e *TextEntry) formatMoney(amount float64, state any, s *Scope) (string, bool) {
	m := e.money
	code := m.currency
	if code == "" {
		code = s.Formatting.Currency
	}
	currency, ok := NormalizeCurrency(code)
	if !ok {
		return "", false
	}
	locale := e.numberLocale(s)
	if m.inMinorUnits {
		amount, _ = strconv.ParseFloat(FromMinorUnits(integerOf(state), currency), 64)
	} else if m.divideBy != 0 {
		amount /= m.divideBy
	}
	return FormatCurrency(amount, currency, m.decimalPlaces, locale), true
}

func (e *TextEntry) formatNumber(number float64, s *Scope) string {
	n := e.numeric
	if n.decimalSeparator != "" || n.thousands != "" {
		places := n.decimalPlaces
		if places < 0 {
			places = max(n.maxDecimalPlaces, 0)
		}
		decimal := n.decimalSeparator
		if decimal == "" {
			decimal = "."
		}
		thousands := n.thousands
		if thousands == "" {
			thousands = ","
		}
		formatted := NumberFormat(number, places, decimal, thousands)
		if n.decimalPlaces < 0 && n.maxDecimalPlaces >= 0 && places > 0 {
			formatted = strings.TrimSuffix(strings.TrimRight(formatted, "0"), decimal)
		}
		return formatted
	}
	return FormatNumber(number, n.decimalPlaces, n.maxDecimalPlaces, e.numberLocale(s))
}

// formatForDisplay is PHP's formatStateForDisplay(): lists item by item (with their related
// records), limited.
func (e *TextEntry) formatForDisplay(state any, related []relatedItem, s *Scope) any {
	if text, ok := state.(string); ok && e.separator != nil {
		parts := strings.Split(text, *e.separator)
		list := make([]any, len(parts))
		for i, part := range parts {
			list[i] = strings.TrimSpace(part)
		}
		state = list
	} else if _, values, ok := objectEntries(state); ok {
		state = values
	}
	list, ok := state.([]any)
	if !ok {
		return e.formatState(state, nil, s)
	}
	var items []any
	for _, item := range list {
		if item != nil && item != "" {
			items = append(items, plain(item))
		}
	}
	if len(related) != len(items) {
		related = nil
	}
	formatted := make([]any, len(items))
	for i, item := range items {
		var owner map[string]any
		if related != nil {
			owner = related[i].related
		}
		formatted[i] = e.formatState(item, owner, s)
	}
	if e.listLimit > 0 && !e.expandable && len(formatted) > e.listLimit {
		remaining := len(formatted) - e.listLimit
		formatted = append(formatted[:e.listLimit], strings.ReplaceAll(entryStringsFor(s.Formatting.Locale).more, ":count", strconv.Itoa(remaining)))
	}
	return formatted
}

// perItem evaluates a colour or icon option: one value, or one per related record
// (`itemColors`) when they differ.
func perItem(fixed string, using func(EntryItem) string, state any, related []relatedItem, hasRelated bool, s *Scope) (string, []any) {
	if using == nil {
		return fixed, nil
	}
	if !hasRelated {
		return using(EntryItem{State: state, Record: s.Record, Scope: s}), nil
	}
	values := make([]string, len(related))
	for i, item := range related {
		values[i] = using(EntryItem{State: item.value, Record: s.Record, Related: item.related, Scope: s})
	}
	return distinct(values)
}

// distinct is the value when every item gives the same, else the list (nil for "").
func distinct(values []string) (string, []any) {
	if len(values) == 0 {
		return "", nil
	}
	same := true
	for _, value := range values {
		if value != values[0] {
			same = false
		}
	}
	if same {
		return values[0], nil
	}
	list := make([]any, len(values))
	for i, value := range values {
		if value != "" {
			list[i] = value
		}
	}
	return "", list
}

// enumProperty is the enum case's colour or icon of the state (or of each item).
func (e *TextEntry) enumProperty(state any, read func(c *EnumCase) string) (string, []any) {
	if !e.hasEnumCases {
		return "", nil
	}
	list, ok := state.([]any)
	if !ok {
		if c := enumCaseOf(e.enumCases, state); c != nil {
			return read(c), nil
		}
		return "", nil
	}
	var values []string
	found := false
	for _, item := range list {
		if isBlank(item) {
			continue
		}
		value := ""
		if c := enumCaseOf(e.enumCases, item); c != nil {
			value = read(c)
		}
		found = found || value != ""
		values = append(values, value)
	}
	if !found {
		return "", nil
	}
	return distinct(values)
}

func (e *TextEntry) dateTooltipText(state any, s *Scope) (string, bool) {
	if e.tooltipOfDate == nil {
		return "", false
	}
	if _, ok := state.(string); !ok {
		return "", false
	}
	return dateText(state, e.tooltipOfDate.kind, e.tooltipOfDate.format, "", s)
}

// ToSchema is the entry in the schema contract.
func (e *TextEntry) ToSchema(ctx *SchemaContext) Map {
	s := ctx.Scope
	state := e.rawState(ctx)
	var related []relatedItem
	hasRelated := false
	if !e.usesState() {
		related, hasRelated = relatedItems(s.Record, e.name)
	}
	formatted := e.formatForDisplay(state, related, s)

	color, itemColors := perItem(e.color, e.colorUsing, state, related, hasRelated, s)
	icon, itemIcons := perItem(e.icon, e.iconUsing, state, related, hasRelated, s)

	var url, itemURLs any
	if e.urlUsing != nil && hasRelated {
		urls := make([]any, len(related))
		for i, item := range related {
			urls[i] = e.urlFor(EntryItem{State: item.value, Record: s.Record, Related: item.related, Scope: s})
		}
		itemURLs = urls
	} else {
		url = e.urlFor(e.item(state, s))
	}

	if color == "" && itemColors == nil {
		color, itemColors = e.enumProperty(state, func(c *EnumCase) string { return c.Color })
	}
	if icon == "" && itemIcons == nil {
		icon, itemIcons = e.enumProperty(state, func(c *EnumCase) string { return c.Icon })
	}
	icon = resolveIconText(icon)
	for i, item := range itemIcons {
		if text, ok := item.(string); ok {
			itemIcons[i] = ResolveIcon(text)
		}
	}

	hasIcon := icon != "" || itemIcons != nil
	limited := e.expandable && e.listLimit > 0
	props := Map{}
	putBool(props, "html", e.html || e.markdown)
	putBool(props, "listWithLineBreaks", e.lineBreaks)
	putBool(props, "bulleted", e.bulleted)
	putString(props, "placeholder", e.placeholder)
	putBool(props, "boolean", e.boolean)
	putString(props, "size", e.size)
	putString(props, "weight", e.weight)
	putString(props, "fontFamily", e.fontFamily)
	if e.lineClamp > 0 {
		props["lineClamp"] = e.lineClamp
	}
	putBool(props, "badge", e.badge)
	putBool(props, "copyable", e.copyable)
	putString(props, "copyMessage", e.copyMessage)
	if e.copyDuration > 0 {
		props["copyMessageDuration"] = e.copyDuration
	}
	putBool(props, "wrap", e.wrap)
	putBool(props, "expandableLimitedList", limited)
	if limited {
		props["listLimit"] = e.listLimit
	}
	putString(props, "color", color)
	putString(props, "icon", icon)
	if hasIcon {
		props["iconPosition"] = "before"
		if e.iconAfter {
			props["iconPosition"] = "after"
		}
	}
	putString(props, "iconColor", e.iconColor)
	putBool(props, "prose", e.prose)
	if itemColors != nil {
		props["itemColors"] = itemColors
	}
	if itemIcons != nil {
		props["itemIcons"] = itemIcons
	}
	if itemURLs != nil {
		props["itemUrls"] = itemURLs
	}

	m := e.render("TextEntry", ctx, props, formatted, url)
	if _, ok := m["tooltip"]; !ok {
		if tooltip, ok := e.dateTooltipText(state, s); ok {
			m["tooltip"] = tooltip
		}
	}
	return m
}

// resolveIconText resolves an icon name, keeping "" empty.
func resolveIconText(icon string) string {
	if icon == "" {
		return ""
	}
	return ResolveIcon(icon)
}
