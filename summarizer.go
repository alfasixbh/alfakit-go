package alfakit

// summaryKind is what a summarizer computes.
type summaryKind int

const (
	summarySum summaryKind = iota
	summaryAverage
	summaryCount
	summaryRange
)

// Summarizer is a summary below a column, over the page and the whole (filtered) table, and
// per group: NewSum, NewAverage, NewCount or NewRange. The data source computes it
// ([AggregateSource]). PHP: Tables\Columns\Summarizers\Summarizer.
type Summarizer struct {
	kind      summaryKind
	label     string
	attribute string
}

// NewSum is the column's total.
func NewSum() *Summarizer { return &Summarizer{kind: summarySum} }

// NewAverage is the column's average.
func NewAverage() *Summarizer { return &Summarizer{kind: summaryAverage} }

// NewCount is the number of records.
func NewCount() *Summarizer { return &Summarizer{kind: summaryCount} }

// NewRange is the smallest and largest value (`1 – 5`).
func NewRange() *Summarizer { return &Summarizer{kind: summaryRange} }

// Label replaces the default label ("Sum", "Average", "Count", "Range").
func (s *Summarizer) Label(label string) *Summarizer { s.label = label; return s }

// Attribute summarises another column than the column's own.
func (s *Summarizer) Attribute(attribute string) *Summarizer { s.attribute = attribute; return s }

// LabelText is the label.
func (s *Summarizer) LabelText() string { return s.labelIn(nil) }

// labelIn is the label in the scope's language.
func (s *Summarizer) labelIn(scope *Scope) string {
	if s.label != "" {
		return s.label
	}
	return translatorOf(scope).T("tables.summaries." + [...]string{"sum", "average", "count", "range"}[s.kind])
}

func (s *Summarizer) aggregates() []Aggregate {
	switch s.kind {
	case summarySum:
		return []Aggregate{AggregateSum}
	case summaryAverage:
		return []Aggregate{AggregateAverage}
	case summaryCount:
		return []Aggregate{AggregateCount}
	}
	return []Aggregate{AggregateMin, AggregateMax}
}

// entry is the summary (`{label, value}`) from the computed aggregates.
func (s *Summarizer) entry(values []any, scope *Scope) Map {
	at := func(i int) (string, bool) {
		if i >= len(values) {
			return "", false
		}
		return formatSummary(values[i])
	}
	var value any
	switch s.kind {
	case summaryRange:
		from, hasFrom := at(0)
		to, hasTo := at(1)
		switch {
		case hasFrom && hasTo && from != to:
			value = from + " – " + to
		case hasFrom:
			value = from
		case hasTo:
			value = to
		}
	case summarySum:
		// An empty table sums to 0, as PHP reads SQL's sum over no rows.
		value = "0"
		if text, ok := at(0); ok {
			value = text
		}
	default:
		if text, ok := at(0); ok {
			value = text
		}
	}
	return Map{"label": s.labelIn(scope), "value": value}
}

// formatSummary is a summary value: numbers with at most 2 decimals.
func formatSummary(value any) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", false
	case string:
		if v == "" {
			return "", false
		}
		if number, ok := toFloat(v); ok {
			return FormatNumber(number, -1, 2, "en"), true
		}
		return v, true
	}
	if number, ok := toFloat(value); ok {
		return FormatNumber(number, -1, 2, "en"), true
	}
	return phpString(value), true
}
