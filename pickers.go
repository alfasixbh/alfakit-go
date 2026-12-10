package alfakit

import (
	"context"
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

// Timezone is the zone the picker shows a date and time in (default: the panel's, Panel.Timezone).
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

// zone is the picker's time zone, else the scope's (the panel's), as PHP's getTimezone
// falls back to `alfakit()->getTimezone()`.
func (f *DatePicker) zone(s *Scope) string {
	if f.timezone != "" {
		return f.timezone
	}
	if s != nil && s.Formatting.Timezone != "" {
		return s.Formatting.Timezone
	}
	return "UTC"
}

// shifts reports whether values move between the stored zone (UTC) and the picker's.
func (f *DatePicker) shifts(s *Scope) bool {
	return f.hasDate() && f.hasTime() && f.zone(s) != "UTC"
}

// normalize reads date text and writes it in the stored format; "" when unreadable.
func (f *DatePicker) normalize(text string) string {
	moment, ok := f.parse(text)
	if !ok {
		return ""
	}
	return PHPDate(moment, f.StoredFormat())
}

// parse reads text in the picker's stored format first (`d/m/Y` is day first), then as
// pickers send and databases store dates (ISO). Reading `01/10/2026` any other way would
// swap day and month, as Carbon::parse() does.
func (f *DatePicker) parse(text string) (time.Time, bool) {
	if moment, ok := parseInFormat(text, f.StoredFormat()); ok {
		return moment, true
	}
	return parseMoment(text)
}

// bound is a minDate/maxDate as the browser gets it (PHP formatBoundForDisplay): a time in
// the picker's format and time zone, text re-read and written in the picker's format (text
// that is no date is sent as given). Text is a date as the user sees it: not shifted.
func (f *DatePicker) bound(value any, s *Scope) string {
	switch v := value.(type) {
	case time.Time:
		if f.shifts(s) {
			if location, err := time.LoadLocation(f.zone(s)); err == nil {
				v = v.In(location)
			}
		}
		return PHPDate(v, f.StoredFormat())
	case string:
		if moment, ok := f.parse(v); ok {
			return PHPDate(moment, f.StoredFormat())
		}
		return v
	}
	return ""
}

// comparable is the key a value compares with the bounds by (PHP comparableDate): the day
// of a date, the time of a time of day, the moment of a date-time (both sides are in the
// picker's time zone, so they need no shift).
func (f *DatePicker) comparable(text string) (string, bool) {
	moment, ok := f.parse(text)
	if !ok {
		return "", false
	}
	switch {
	case !f.hasTime():
		return PHPDate(moment, "Y-m-d"), true
	case !f.hasDate():
		return PHPDate(moment, "H:i:s"), true
	}
	return PHPDate(moment, "Y-m-d H:i:s"), true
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
	putString(m, "minDate", f.bound(f.minDate, c.Scope))
	putString(m, "maxDate", f.bound(f.maxDate, c.Scope))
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
	m["timezone"] = f.zone(c.Scope)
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
func (f *DatePicker) Hydrate(r *Record, s *Scope) any {
	value := r.Get(f.StatePath())
	var moment time.Time
	switch v := value.(type) {
	case time.Time:
		moment = v.UTC()
	case string:
		if v == "" {
			return v
		}
		parsed, ok := f.parse(v)
		if !ok {
			return v
		}
		moment = parsed
	default:
		return value
	}
	if f.shifts(s) {
		if location, err := time.LoadLocation(f.zone(s)); err == nil {
			moment = time.Date(moment.Year(), moment.Month(), moment.Day(), moment.Hour(), moment.Minute(), moment.Second(), 0, time.UTC).In(location)
		}
	}
	return PHPDate(moment, f.StoredFormat())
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
	moment, parsed := f.parse(text)
	if !parsed {
		return text, f.keep(s)
	}
	if f.shifts(s) {
		if location, err := time.LoadLocation(f.zone(s)); err == nil {
			moment = time.Date(moment.Year(), moment.Month(), moment.Day(), moment.Hour(), moment.Minute(), moment.Second(), 0, location).UTC()
		}
	}
	return PHPDate(moment, f.StoredFormat()), f.keep(s)
}

// Rules are the bounds, the disabled days, and `date` (not for a time of day).
func (f *DatePicker) Rules(s *Scope) FieldRules {
	var own []Rule
	// Compared by the picker's own reading of both sides (a closure rule in PHP too: Laravel's
	// after_or_equal would read `d/m/Y` values month first).
	if bound := f.bound(f.minDate, s); bound != "" {
		own = append(own, Rule{Check: dateBound("after_or_equal", bound, f.comparable, func(order int) bool { return order >= 0 })})
	}
	if bound := f.bound(f.maxDate, s); bound != "" {
		own = append(own, Rule{Check: dateBound("before_or_equal", bound, f.comparable, func(order int) bool { return order <= 0 })})
	}
	var days []string
	for _, day := range f.disabledDates {
		if moment, ok := f.parse(day); ok {
			days = append(days, PHPDate(moment, "Y-m-d"))
		}
	}
	if len(days) > 0 {
		own = append(own, Rule{Check: notOnDays(days, f.parse)})
	}
	if f.hasDate() {
		own = append(own, NewRule("date", isDate(f.parse)))
	}
	return f.baseRules(s, own...)
}

// isDate is PHP's `date` rule over the formats pickers send (the picker's own format
// first).
func isDate(parse func(string) (time.Time, bool)) validation.Rule {
	return rule.Func(func(_ context.Context, field validation.Field) error {
		text, ok := field.Value.(string)
		if !ok {
			return &validation.Failure{Rule: "date"}
		}
		if moment, ok := parse(text); !ok || moment.Year() == 0 {
			return &validation.Failure{Rule: "date"}
		}
		return nil
	})
}

// dateBound compares a value's key with the bound's (keys sort as text), and names the
// bound as the browser shows it.
func dateBound(name, bound string, key func(string) (string, bool), accept func(order int) bool) validation.Rule {
	limit, ok := key(bound)
	return rule.Func(func(_ context.Context, field validation.Field) error {
		text, isText := field.Value.(string)
		if !isText || !ok {
			return nil
		}
		value, parsed := key(text)
		if !parsed {
			return nil // the `date` rule reports it
		}
		if !accept(strings.Compare(value, limit)) {
			return &validation.Failure{Rule: name, Replace: map[string]string{"date": bound}}
		}
		return nil
	})
}

// notOnDays refuses the disabled days, with the validator's `in` message (PHP's
// `validation.in`).
func notOnDays(days []string, parse func(string) (time.Time, bool)) validation.Rule {
	return rule.Func(func(_ context.Context, field validation.Field) error {
		text, _ := field.Value.(string)
		if moment, ok := parse(text); ok && contains(days, PHPDate(moment, "Y-m-d")) {
			return &validation.Failure{Rule: "in"}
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

// parseInFormat is `DateTime::createFromFormat('!'.$format)` for the formats pickers use:
// day (`d`, `j`), month (`m`, `n`), year (`Y`, `y`), hours (`H`, `G`, `h`, `g` with `A`/`a`),
// minutes (`i`) and seconds (`s`); other letters are not read (false), anything else must
// match literally and `\` escapes. False when the text does not match the format exactly.
func parseInFormat(text, format string) (time.Time, bool) {
	text = strings.TrimSpace(text)
	year, month, day, hour, minute, second := 1970, 1, 1, 0, 0, 0
	pm, twelve := -1, false
	pos := 0
	number := func(min, max int) (int, bool) {
		end := pos
		for end < len(text) && end-pos < max && text[end] >= '0' && text[end] <= '9' {
			end++
		}
		if end-pos < min {
			return 0, false
		}
		value, err := strconv.Atoi(text[pos:end])
		pos = end
		return value, err == nil
	}
	for i := 0; i < len(format); i++ {
		var ok bool
		switch c := format[i]; c {
		case 'd':
			day, ok = number(2, 2)
		case 'j':
			day, ok = number(1, 2)
		case 'm':
			month, ok = number(2, 2)
		case 'n':
			month, ok = number(1, 2)
		case 'Y':
			year, ok = number(4, 4)
		case 'y':
			year, ok = number(2, 2)
			year += 2000
			if year > 2069 {
				year -= 100
			}
		case 'H':
			hour, ok = number(2, 2)
		case 'G':
			hour, ok = number(1, 2)
		case 'h':
			hour, ok = number(2, 2)
			twelve = true
		case 'g':
			hour, ok = number(1, 2)
			twelve = true
		case 'i':
			minute, ok = number(2, 2)
		case 's':
			second, ok = number(2, 2)
		case 'A', 'a':
			if pos+2 <= len(text) {
				switch strings.ToLower(text[pos : pos+2]) {
				case "am":
					pm, ok = 0, true
				case "pm":
					pm, ok = 1, true
				}
				pos += 2
			}
		case '\\':
			i++
			if i < len(format) && pos < len(text) && text[pos] == format[i] {
				pos, ok = pos+1, true
			}
		default:
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
				return time.Time{}, false
			}
			if pos < len(text) && text[pos] == c {
				pos, ok = pos+1, true
			}
		}
		if !ok {
			return time.Time{}, false
		}
	}
	if pos != len(text) {
		return time.Time{}, false
	}
	if twelve {
		if hour < 1 || hour > 12 || pm < 0 {
			return time.Time{}, false
		}
		hour = hour%12 + 12*pm
	}
	return validDate(year, month, day, hour, minute, second, 0, time.UTC)
}
