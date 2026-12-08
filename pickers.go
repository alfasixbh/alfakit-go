package alfakit

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// pickerKind is what a DatePicker picks.
type pickerKind int

const (
	pickDate pickerKind = iota
	pickDateTime
	pickTime
)

// DatePicker picks a date, a date and time (NewDateTimePicker) or a time of day
// (NewTimePicker). Values are stored as text (`Y-m-d`, `Y-m-d H:i[:s]`, `H:i[:s]`); a date
// and time is shown in the picker's Timezone and stored in UTC. PHP:
// Forms\Components\DatePicker, DateTimePicker and TimePicker.
type DatePicker struct {
	fieldBase[*DatePicker]
	affixes[*DatePicker]

	kind                 pickerKind
	format               string
	displayFormat        string
	minDate              any
	maxDate              any
	disabledDates        []string
	native               bool
	timezone             string
	firstDayOfWeek       *int
	hoursStep            int
	minutesStep          int
	secondsStep          int
	seconds              bool
	defaultFocusedDate   string
	closeOnDateSelection bool
	locale               string
	datalist             []string
}

func newPicker(name string, kind pickerKind) *DatePicker {
	f := &DatePicker{kind: kind, native: true, closeOnDateSelection: true}
	f.fieldBase = newChoiceBase(f, name)
	f.affixSelf = f
	return f
}

// NewDatePicker returns a date picker for a state path.
func NewDatePicker(name string) *DatePicker { return newPicker(name, pickDate) }

// NewDateTimePicker returns a date and time picker for a state path.
func NewDateTimePicker(name string) *DatePicker { return newPicker(name, pickDateTime) }

// NewTimePicker returns a time of day picker for a state path.
func NewTimePicker(name string) *DatePicker { return newPicker(name, pickTime) }

// ComponentType is "DatePicker", "DateTimePicker" or "TimePicker".
func (f *DatePicker) ComponentType() string {
	switch f.kind {
	case pickDateTime:
		return "DateTimePicker"
	case pickTime:
		return "TimePicker"
	}
	return "DatePicker"
}

// Format is how the value is stored and sent, in PHP's date format (`Y-m-d`).
func (f *DatePicker) Format(format string) *DatePicker { f.format = format; return f }

// DisplayFormat is how the picker shows the value, in PHP's date format (`d/m/Y`).
func (f *DatePicker) DisplayFormat(format string) *DatePicker { f.displayFormat = format; return f }

// MinDate is the earliest value accepted: text as given, or a time.Time in the format.
func (f *DatePicker) MinDate(date any) *DatePicker { f.minDate = date; return f }

// MaxDate is the latest value accepted: text as given, or a time.Time in the format.
func (f *DatePicker) MaxDate(date any) *DatePicker { f.maxDate = date; return f }

// DisabledDates are days that cannot be picked.
func (f *DatePicker) DisabledDates(dates ...string) *DatePicker { f.disabledDates = dates; return f }

// Native(false) uses AlfaKit's picker rather than the browser's.
func (f *DatePicker) Native(native bool) *DatePicker { f.native = native; return f }

// Timezone is the zone the picker shows a date and time in (default UTC).
func (f *DatePicker) Timezone(zone string) *DatePicker { f.timezone = zone; return f }

// FirstDayOfWeek is the calendar's first day (0 Sunday … 6 Saturday).
func (f *DatePicker) FirstDayOfWeek(day int) *DatePicker {
	day %= 7
	f.firstDayOfWeek = &day
	return f
}

// WeekStartsOnMonday starts the calendar on Monday.
func (f *DatePicker) WeekStartsOnMonday() *DatePicker { return f.FirstDayOfWeek(1) }

// WeekStartsOnSunday starts the calendar on Sunday.
func (f *DatePicker) WeekStartsOnSunday() *DatePicker { return f.FirstDayOfWeek(0) }

// HoursStep is the hour input's step.
func (f *DatePicker) HoursStep(step int) *DatePicker { f.hoursStep = step; return f }

// MinutesStep is the minute input's step.
func (f *DatePicker) MinutesStep(step int) *DatePicker { f.minutesStep = step; return f }

// SecondsStep is the second input's step.
func (f *DatePicker) SecondsStep(step int) *DatePicker { f.secondsStep = step; return f }

// Seconds picks seconds too.
func (f *DatePicker) Seconds(seconds bool) *DatePicker { f.seconds = seconds; return f }

// DefaultFocusedDate is the day the calendar opens on when empty.
func (f *DatePicker) DefaultFocusedDate(date string) *DatePicker {
	f.defaultFocusedDate = date
	return f
}

// CloseOnDateSelection closes the calendar once a day is picked (default).
func (f *DatePicker) CloseOnDateSelection(close bool) *DatePicker {
	f.closeOnDateSelection = close
	return f
}

// Locale is the calendar's language (`ar`, `fr`); it also sets the first day of the week.
func (f *DatePicker) Locale(locale string) *DatePicker {
	f.locale = strings.ReplaceAll(locale, "_", "-")
	return f
}

// Datalist suggests values.
func (f *DatePicker) Datalist(values ...string) *DatePicker { f.datalist = values; return f }

func (f *DatePicker) hasDate() bool { return f.kind != pickTime }
func (f *DatePicker) hasTime() bool { return f.kind != pickDate }

// StoredFormat is the format values are stored and sent in.
func (f *DatePicker) StoredFormat() string {
	switch {
	case f.format != "":
		return f.format
	case !f.hasDate() && f.seconds:
		return "H:i:s"
	case !f.hasDate():
		return "H:i"
	case !f.hasTime():
		return "Y-m-d"
	case f.seconds:
		return "Y-m-d H:i:s"
	}
	return "Y-m-d H:i"
}

func (f *DatePicker) zone() string {
	if f.timezone == "" {
		return "UTC"
	}
	return f.timezone
}

// shifts reports whether values move between the stored zone (UTC) and the picker's.
func (f *DatePicker) shifts() bool { return f.hasDate() && f.hasTime() && f.zone() != "UTC" }

// normalize reads date text and writes it in the stored format; "" when unreadable.
func (f *DatePicker) normalize(text string) string {
	moment, ok := parseMoment(text)
	if !ok {
		return ""
	}
	return phpDate(moment, f.StoredFormat())
}

func (f *DatePicker) bound(value any) string {
	switch v := value.(type) {
	case time.Time:
		return phpDate(v, f.StoredFormat())
	case string:
		return v
	}
	return ""
}

func firstDayFor(locale string) int {
	language, _, _ := strings.Cut(strings.ReplaceAll(locale, "_", "-"), "-")
	switch language {
	case "ar", "fa":
		return 6
	case "en", "he", "ja", "ko", "zh", "hi":
		return 0
	case "pt":
		if strings.HasSuffix(locale, "BR") {
			return 0
		}
	}
	return 1
}

func positiveStep(step int, shown bool) any {
	if shown && step > 1 {
		return step
	}
	return nil
}

// ToSchema is the picker in the schema contract.
func (f *DatePicker) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema(f.ComponentType(), c.Scope)
	m["format"] = f.StoredFormat()
	putString(m, "displayFormat", f.displayFormat)
	m["hasDate"] = f.hasDate()
	m["hasTime"] = f.hasTime()
	putBool(m, "hasSeconds", f.seconds)
	putString(m, "minDate", f.bound(f.minDate))
	putString(m, "maxDate", f.bound(f.maxDate))
	var disabled []string
	for _, day := range f.disabledDates {
		if normalized := f.normalize(day); normalized != "" {
			disabled = append(disabled, normalized)
		}
	}
	if len(disabled) > 0 {
		m["disabledDates"] = disabled
	}
	m["native"] = f.native
	m["timezone"] = f.zone()
	firstDay := 0
	switch {
	case f.firstDayOfWeek != nil:
		firstDay = *f.firstDayOfWeek
	case f.locale != "":
		firstDay = firstDayFor(f.locale)
	}
	m["firstDayOfWeek"] = firstDay
	putValue(m, "hoursStep", positiveStep(f.hoursStep, f.hasTime()))
	putValue(m, "minutesStep", positiveStep(f.minutesStep, f.hasTime()))
	putValue(m, "secondsStep", positiveStep(f.secondsStep, f.hasTime() && f.seconds))
	if f.hasDate() && f.defaultFocusedDate != "" {
		putString(m, "defaultFocusedDate", f.normalize(f.defaultFocusedDate))
	}
	m["closeOnDateSelection"] = f.closeOnDateSelection
	putString(m, "locale", f.locale)
	if len(f.datalist) > 0 {
		m["datalist"] = f.datalist
	}
	f.affixSchema(m)
	return m
}

// DefaultState is the default in the stored format, or null.
func (f *DatePicker) DefaultState(*Scope) any {
	value := f.baseDefault(nil)
	if text, ok := value.(string); ok {
		if normalized := f.normalize(text); normalized != "" {
			return normalized
		}
	}
	return value
}

// Hydrate reads the stored value into the picker's format (and time zone).
func (f *DatePicker) Hydrate(r *Record, _ *Scope) any {
	value := r.Get(f.StatePath())
	var moment time.Time
	switch v := value.(type) {
	case time.Time:
		moment = v.UTC()
	case string:
		if v == "" {
			return v
		}
		parsed, ok := parseMoment(v)
		if !ok {
			return v
		}
		moment = parsed
	default:
		return value
	}
	if f.shifts() {
		if location, err := time.LoadLocation(f.zone()); err == nil {
			moment = time.Date(moment.Year(), moment.Month(), moment.Day(), moment.Hour(), moment.Minute(), moment.Second(), 0, time.UTC).In(location)
		}
	}
	return phpDate(moment, f.StoredFormat())
}

// Dehydrate writes the value in the stored format (and UTC); unreadable text is kept for
// the rules to refuse.
func (f *DatePicker) Dehydrate(value any, s *Scope) (any, bool) {
	text, ok := value.(string)
	if !ok {
		return value, f.keep(s)
	}
	if strings.TrimSpace(text) == "" {
		return nil, f.keep(s)
	}
	moment, parsed := parseMoment(text)
	if !parsed {
		return text, f.keep(s)
	}
	if f.shifts() {
		if location, err := time.LoadLocation(f.zone()); err == nil {
			moment = time.Date(moment.Year(), moment.Month(), moment.Day(), moment.Hour(), moment.Minute(), moment.Second(), 0, location).UTC()
		}
	}
	return phpDate(moment, f.StoredFormat()), f.keep(s)
}

// Rules are the bounds, the disabled days, and `date` (not for a time of day).
func (f *DatePicker) Rules(s *Scope) FieldRules {
	var own []Rule
	if bound := f.bound(f.minDate); bound != "" {
		own = append(own, NewRule("after_or_equal:"+bound, dateBound("after_or_equal", bound, func(order int) bool { return order >= 0 })))
	}
	if bound := f.bound(f.maxDate); bound != "" {
		own = append(own, NewRule("before_or_equal:"+bound, dateBound("before_or_equal", bound, func(order int) bool { return order <= 0 })))
	}
	var days []string
	for _, day := range f.disabledDates {
		if moment, ok := parseMoment(day); ok {
			days = append(days, phpDate(moment, "Y-m-d"))
		}
	}
	if len(days) > 0 {
		own = append(own, Rule{Check: notOnDays(days)})
	}
	if f.hasDate() {
		own = append(own, NewRule("date", isDate))
	}
	return f.baseRules(s, own...)
}

// isDate is PHP's `date` rule over the formats pickers send.
var isDate = rule.Func(func(_ context.Context, field validation.Field) error {
	text, ok := field.Value.(string)
	if !ok {
		return &validation.Failure{Rule: "date"}
	}
	if moment, ok := parseMoment(text); !ok || moment.Year() == 0 {
		return &validation.Failure{Rule: "date"}
	}
	return nil
})

// dateBound compares a value with a bound (both read as dates, times or date-times).
func dateBound(name, bound string, accept func(order int) bool) validation.Rule {
	limit, ok := parseMoment(bound)
	return rule.Func(func(_ context.Context, field validation.Field) error {
		text, isText := field.Value.(string)
		if !isText || !ok {
			return nil
		}
		moment, parsed := parseMoment(text)
		if !parsed {
			return nil // the `date` rule reports it
		}
		if !accept(moment.Compare(limit)) {
			return &validation.Failure{Rule: name, Replace: map[string]string{"date": bound}}
		}
		return nil
	})
}

// notOnDays refuses the disabled days.
func notOnDays(days []string) validation.Rule {
	return rule.Func(func(_ context.Context, field validation.Field) error {
		text, _ := field.Value.(string)
		if moment, ok := parseMoment(text); ok && contains(days, phpDate(moment, "Y-m-d")) {
			return &validation.Failure{Rule: "in", Message: "The selected :attribute is invalid."}
		}
		return nil
	})
}

// parseMoment reads date and time text as pickers send and databases store it:
// `2026-01-10`, `2026-01-10 09:30:00`, `2026-01-10T09:30`, `09:30[:00]` (a time alone is
// on day zero), with an optional fraction and zone suffix.
func parseMoment(text string) (time.Time, bool) {
	text = strings.TrimSpace(text)
	if day, clock, ok := strings.Cut(strings.Replace(text, "T", " ", 1), " "); ok {
		y, mo, d, okDate := parseDay(day)
		h, mi, sec, okTime := parseClock(clock)
		if !okDate || !okTime {
			return time.Time{}, false
		}
		return time.Date(y, time.Month(mo), d, h, mi, sec, 0, time.UTC), true
	}
	if y, mo, d, ok := parseDay(text); ok {
		return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC), true
	}
	if h, mi, sec, ok := parseClock(text); ok {
		return time.Date(0, 1, 1, h, mi, sec, 0, time.UTC), true
	}
	return time.Time{}, false
}

func digits(text string, n int) (int, bool) {
	if len(text) != n {
		return 0, false
	}
	value, err := strconv.Atoi(text)
	return value, err == nil && value >= 0
}

func parseDay(text string) (int, int, int, bool) {
	parts := strings.Split(text, "-")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	y, ok1 := digits(parts[0], 4)
	m, ok2 := digits(parts[1], 2)
	d, ok3 := digits(parts[2], 2)
	if !ok1 || !ok2 || !ok3 || m < 1 || m > 12 || d < 1 || d > time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day() {
		return 0, 0, 0, false
	}
	return y, m, d, true
}

func parseClock(text string) (int, int, int, bool) {
	if i := strings.IndexAny(text, ".Z+"); i >= 0 {
		text = text[:i]
	}
	parts := strings.Split(text, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, 0, false
	}
	h, ok1 := digits(parts[0], 2)
	m, ok2 := digits(parts[1], 2)
	s, ok3 := 0, true
	if len(parts) == 3 {
		s, ok3 = digits(parts[2], 2)
	}
	if !ok1 || !ok2 || !ok3 || h > 23 || m > 59 || s > 59 {
		return 0, 0, 0, false
	}
	return h, m, s, true
}

// phpDate formats a time with PHP's date() letters (Y y m n d j H G h g i s A a M F D l
// N U); a backslash escapes the next letter.
func phpDate(t time.Time, format string) string {
	var out strings.Builder
	escaped := false
	for _, c := range format {
		if escaped {
			out.WriteRune(c)
			escaped = false
			continue
		}
		switch c {
		case '\\':
			escaped = true
		case 'Y':
			fmt.Fprintf(&out, "%04d", t.Year())
		case 'y':
			fmt.Fprintf(&out, "%02d", t.Year()%100)
		case 'm':
			fmt.Fprintf(&out, "%02d", int(t.Month()))
		case 'n':
			out.WriteString(strconv.Itoa(int(t.Month())))
		case 'd':
			fmt.Fprintf(&out, "%02d", t.Day())
		case 'j':
			out.WriteString(strconv.Itoa(t.Day()))
		case 'H':
			fmt.Fprintf(&out, "%02d", t.Hour())
		case 'G':
			out.WriteString(strconv.Itoa(t.Hour()))
		case 'h':
			fmt.Fprintf(&out, "%02d", (t.Hour()+11)%12+1)
		case 'g':
			out.WriteString(strconv.Itoa((t.Hour()+11)%12 + 1))
		case 'i':
			fmt.Fprintf(&out, "%02d", t.Minute())
		case 's':
			fmt.Fprintf(&out, "%02d", t.Second())
		case 'A':
			out.WriteString(t.Format("PM"))
		case 'a':
			out.WriteString(t.Format("pm"))
		case 'M':
			out.WriteString(t.Format("Jan"))
		case 'F':
			out.WriteString(t.Format("January"))
		case 'D':
			out.WriteString(t.Format("Mon"))
		case 'l':
			out.WriteString(t.Format("Monday"))
		case 'N':
			out.WriteString(strconv.Itoa((int(t.Weekday())+6)%7 + 1))
		case 'U':
			out.WriteString(strconv.FormatInt(t.Unix(), 10))
		default:
			out.WriteRune(c)
		}
	}
	return out.String()
}
