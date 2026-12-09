package alfakit

// Stat is one KPI card: a label and a value, with an optional description, icon, colour and
// sparkline. PHP: Widgets\StatsOverviewWidget\Stat.
type Stat struct {
	label                string
	value                any
	placeholder          string
	description          string
	descriptionIcon      string
	descriptionIconAfter bool
	descriptionColor     string
	color                string
	icon                 string
	chart                []any
	hasChart             bool
	chartColor           string
	url                  string
	newTab               bool
	extraAttributes      Map
}

// NewStat is a card: `alfakit.NewStat("Orders", 120)`; the value may be a number, text, a
// boolean or nil.
func NewStat(label string, value any) *Stat {
	return &Stat{label: label, value: value}
}

// Placeholder is shown instead of the value when it is nil or empty text.
func (s *Stat) Placeholder(text string) *Stat { s.placeholder = text; return s }

// Description is text under the value.
func (s *Stat) Description(text string) *Stat { s.description = text; return s }

// DescriptionIcon is a Lucide icon before the description.
func (s *Stat) DescriptionIcon(icon string) *Stat { s.descriptionIcon = icon; return s }

// DescriptionIconPosition "after" puts the icon after the description.
func (s *Stat) DescriptionIconPosition(position string) *Stat {
	s.descriptionIconAfter = position == "after"
	return s
}

// DescriptionColor is the description's colour.
func (s *Stat) DescriptionColor(color string) *Stat { s.descriptionColor = color; return s }

// Color is the card's colour (`primary`, `success`, `danger`…); also the sparkline's by
// default.
func (s *Stat) Color(color string) *Stat { s.color = color; return s }

// Icon is a Lucide icon in the card's corner.
func (s *Stat) Icon(icon string) *Stat { s.icon = icon; return s }

// Chart is the sparkline's points.
func (s *Stat) Chart(points ...any) *Stat {
	s.chart = append([]any{}, points...)
	s.hasChart = true
	return s
}

// ChartColor is the sparkline's colour (default: the card's).
func (s *Stat) ChartColor(color string) *Stat { s.chartColor = color; return s }

// URL makes the card a link; unsafe URLs (`javascript:`) are dropped.
func (s *Stat) URL(url string, newTab bool) *Stat { s.url, s.newTab = url, newTab; return s }

// ExtraAttributes are HTML attributes of the card (`class` is merged with the card's own).
func (s *Stat) ExtraAttributes(attributes Map) *Stat { s.extraAttributes = attributes; return s }

// ToSchema is the stat in the schema contract (`StatSchema`).
func (s *Stat) ToSchema() Map {
	// The value is always sent, also when nil: the renderers show the placeholder for nil
	// and "".
	m := Map{"label": s.label, "value": s.value}
	if s.value == nil || s.value == "" {
		putString(m, "placeholder", s.placeholder)
	}
	putString(m, "description", s.description)
	putString(m, "descriptionIcon", s.descriptionIcon)
	if s.descriptionIconAfter {
		m["descriptionIconPosition"] = "after"
	}
	putString(m, "descriptionColor", s.descriptionColor)
	putString(m, "color", s.color)
	putString(m, "icon", s.icon)
	if s.hasChart {
		m["chart"] = list(s.chart)
	}
	chartColor := s.chartColor
	if chartColor == "" {
		chartColor = s.color
	}
	putString(m, "chartColor", chartColor)
	putString(m, "url", safeURL(s.url))
	putBool(m, "openUrlInNewTab", s.newTab)
	if len(s.extraAttributes) > 0 {
		m["extraAttributes"] = s.extraAttributes
	}
	return m
}

// StatsOverviewWidget is a row of [Stat] cards, computed per request:
//
//	alfakit.NewStatsOverviewWidget("post-stats").Heading("Posts").Stats(func(ctx *alfakit.WidgetContext) ([]*alfakit.Stat, error) {
//		total, err := db.Table("posts").Count(ctx.Context())
//		return []*alfakit.Stat{alfakit.NewStat("Posts", total).Color("primary")}, err
//	})
type StatsOverviewWidget struct {
	widgetBase[*StatsOverviewWidget]
	heading         string
	description     string
	pollingInterval string
	columns         any
	stats           func(ctx *WidgetContext) ([]*Stat, error)
}

// NewStatsOverviewWidget is a row of cards with an id (its key and poll target); it spans
// the full width.
func NewStatsOverviewWidget(id string) *StatsOverviewWidget {
	w := &StatsOverviewWidget{}
	w.widgetBase = newWidgetBase(w, id, "full")
	return w
}

// Heading is the row's heading.
func (w *StatsOverviewWidget) Heading(heading string) *StatsOverviewWidget {
	w.heading = heading
	return w
}

// Description is text under the heading.
func (w *StatsOverviewWidget) Description(text string) *StatsOverviewWidget {
	w.description = text
	return w
}

// PollingInterval re-renders the widget every interval ("10s").
func (w *StatsOverviewWidget) PollingInterval(interval string) *StatsOverviewWidget {
	w.pollingInterval = interval
	return w
}

// Columns is how many cards share a row: a number (from `md` up), or per breakpoint.
func (w *StatsOverviewWidget) Columns(columns any) *StatsOverviewWidget {
	w.columns = columns
	return w
}

// Stats computes the cards per request.
func (w *StatsOverviewWidget) Stats(stats func(ctx *WidgetContext) ([]*Stat, error)) *StatsOverviewWidget {
	w.stats = stats
	return w
}

// WidgetType is "StatsOverviewWidget".
func (w *StatsOverviewWidget) WidgetType() string { return "StatsOverviewWidget" }

// Props are the heading, columns and cards.
func (w *StatsOverviewWidget) Props(ctx *WidgetContext) (Map, error) {
	var stats []*Stat
	if w.stats != nil {
		var err error
		if stats, err = w.stats(ctx); err != nil {
			return nil, err
		}
	}
	schemas := make([]Map, 0, len(stats))
	for _, stat := range stats {
		if stat != nil {
			schemas = append(schemas, stat.ToSchema())
		}
	}
	m := Map{"stats": schemas}
	putString(m, "heading", w.heading)
	putString(m, "description", w.description)
	putString(m, "pollingInterval", w.pollingInterval)
	putValue(m, "columns", columnsAt(w.columns, "md"))
	return m, nil
}
