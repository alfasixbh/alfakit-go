package alfakit

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Dates the way the PHP package shows them with Carbon: `format()` with PHP's format
// characters, `isoFormat()` with moment-style tokens, and `diffForHumans()`. English names;
// other locales fall back to them.

var (
	monthNames = [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	dayNames   = [7]string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
)

// ParseDate is `Carbon::parse()` for what records hold: a time.Time, a Unix timestamp, or
// text (`2026-03-02`, `2026-03-02 22:30:00`, `2026-03-02T22:30:00.000000Z`,
// `2026-03-02T22:30:00+04:00`, or a time `17:45:00`, today). Text without an offset is in
// the storage timezone (the database's, usually UTC). False when it is not a date.
func ParseDate(value any, storage *time.Location, now time.Time) (time.Time, bool) {
	if storage == nil {
		storage = time.UTC
	}
	switch v := value.(type) {
	case time.Time:
		return v, !v.IsZero()
	case *time.Time:
		if v == nil {
			return time.Time{}, false
		}
		return *v, !v.IsZero()
	case int:
		return time.Unix(int64(v), 0).In(storage), true
	case int64:
		return time.Unix(v, 0).In(storage), true
	case float64:
		return time.Unix(int64(v), 0).In(storage), true
	case []byte:
		return parseDateText(string(v), storage, now)
	case string:
		return parseDateText(v, storage, now)
	}
	return time.Time{}, false
}

func digitsAt(text string, from, to int) (int, bool) {
	if to > len(text) || from >= to {
		return 0, false
	}
	n := 0
	for _, c := range []byte(text[from:to]) {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// validDate builds a time, refusing values time.Date would normalise (month 13, 25:00).
func validDate(year, month, day, hour, minute, second, nanosecond int, loc *time.Location) (time.Time, bool) {
	if month < 1 || month > 12 || day < 1 || hour > 23 || minute > 59 || second > 59 {
		return time.Time{}, false
	}
	t := time.Date(year, time.Month(month), day, hour, minute, second, nanosecond, loc)
	if t.Day() != day {
		return time.Time{}, false
	}
	return t, true
}

func parseDateText(text string, storage *time.Location, now time.Time) (time.Time, bool) {
	text = strings.TrimSpace(text)

	// A time alone: today in the storage timezone.
	if len(text) >= 5 && text[2] == ':' && !strings.Contains(text, "-") {
		if len(text) != 5 && len(text) != 8 {
			return time.Time{}, false
		}
		hour, ok1 := digitsAt(text, 0, 2)
		minute, ok2 := digitsAt(text, 3, 5)
		second, ok3 := 0, true
		if len(text) == 8 {
			if text[5] != ':' {
				return time.Time{}, false
			}
			second, ok3 = digitsAt(text, 6, 8)
		}
		if !ok1 || !ok2 || !ok3 {
			return time.Time{}, false
		}
		today := now.In(storage)
		return validDate(today.Year(), int(today.Month()), today.Day(), hour, minute, second, 0, storage)
	}

	if len(text) < 10 || text[4] != '-' || text[7] != '-' {
		return time.Time{}, false
	}
	year, ok1 := digitsAt(text, 0, 4)
	month, ok2 := digitsAt(text, 5, 7)
	day, ok3 := digitsAt(text, 8, 10)
	if !ok1 || !ok2 || !ok3 {
		return time.Time{}, false
	}
	rest := text[10:]
	if rest == "" {
		return validDate(year, month, day, 0, 0, 0, 0, storage)
	}
	if rest[0] != 'T' && rest[0] != ' ' {
		return time.Time{}, false
	}
	rest = rest[1:]
	if len(rest) < 5 || rest[2] != ':' {
		return time.Time{}, false
	}
	hour, ok1 := digitsAt(rest, 0, 2)
	minute, ok2 := digitsAt(rest, 3, 5)
	if !ok1 || !ok2 {
		return time.Time{}, false
	}
	index, second, nanosecond := 5, 0, 0
	if len(rest) > 5 && rest[5] == ':' {
		var ok bool
		if second, ok = digitsAt(rest, 6, 8); !ok {
			return time.Time{}, false
		}
		index = 8
		if len(rest) > 8 && rest[8] == '.' {
			end := 9
			for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
				end++
			}
			fraction := (rest[9:end] + "000000000")[:9]
			nanosecond, _ = strconv.Atoi(fraction)
			index = end
		}
	}
	loc := storage
	switch zone := rest[index:]; zone {
	case "":
	case "Z", "z":
		loc = time.UTC
	default:
		sign := 0
		switch zone[0] {
		case '+':
			sign = 1
		case '-':
			sign = -1
		default:
			return time.Time{}, false
		}
		var digits strings.Builder
		for _, c := range zone[1:] {
			if c >= '0' && c <= '9' {
				digits.WriteRune(c)
			}
		}
		d := digits.String()
		hours, ok := digitsAt(d, 0, 2)
		if !ok {
			return time.Time{}, false
		}
		minutes := 0
		if len(d) >= 4 {
			minutes, _ = digitsAt(d, 2, 4)
		}
		loc = time.FixedZone("", sign*(hours*3600+minutes*60))
	}
	return validDate(year, month, day, hour, minute, second, nanosecond, loc)
}

func ordinalSuffix(n int) string {
	switch {
	case n%100 >= 11 && n%100 <= 13:
		return "th"
	case n%10 == 1:
		return "st"
	case n%10 == 2:
		return "nd"
	case n%10 == 3:
		return "rd"
	}
	return "th"
}

func hour12(hour int) int {
	if hour%12 == 0 {
		return 12
	}
	return hour % 12
}

func offsetText(t time.Time, colon bool) string {
	_, seconds := t.Zone()
	sign := '+'
	if seconds < 0 {
		sign, seconds = '-', -seconds
	}
	if colon {
		return fmt.Sprintf("%c%02d:%02d", sign, seconds/3600, seconds%3600/60)
	}
	return fmt.Sprintf("%c%02d%02d", sign, seconds/3600, seconds%3600/60)
}

// mondayIndex is the weekday counted from Monday (0) to Sunday (6).
func mondayIndex(t time.Time) int {
	return (int(t.Weekday()) + 6) % 7
}

// PHPDate is PHP's `DateTime::format()` (and Carbon's `translatedFormat()` in English).
func PHPDate(t time.Time, format string) string {
	var out strings.Builder
	weekday := mondayIndex(t)
	runes := []rune(format)
	for i := 0; i < len(runes); i++ {
		switch c := runes[i]; c {
		case 'd':
			fmt.Fprintf(&out, "%02d", t.Day())
		case 'D':
			out.WriteString(dayNames[weekday][:3])
		case 'j':
			out.WriteString(strconv.Itoa(t.Day()))
		case 'l':
			out.WriteString(dayNames[weekday])
		case 'N':
			out.WriteString(strconv.Itoa(weekday + 1))
		case 'S':
			out.WriteString(ordinalSuffix(t.Day()))
		case 'w':
			out.WriteString(strconv.Itoa(int(t.Weekday())))
		case 'z':
			out.WriteString(strconv.Itoa(t.YearDay() - 1))
		case 'W':
			_, week := t.ISOWeek()
			fmt.Fprintf(&out, "%02d", week)
		case 'F':
			out.WriteString(monthNames[t.Month()-1])
		case 'm':
			fmt.Fprintf(&out, "%02d", int(t.Month()))
		case 'M':
			out.WriteString(monthNames[t.Month()-1][:3])
		case 'n':
			out.WriteString(strconv.Itoa(int(t.Month())))
		case 't':
			out.WriteString(strconv.Itoa(time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()))
		case 'L':
			if y := t.Year(); y%4 == 0 && (y%100 != 0 || y%400 == 0) {
				out.WriteByte('1')
			} else {
				out.WriteByte('0')
			}
		case 'o':
			year, _ := t.ISOWeek()
			out.WriteString(strconv.Itoa(year))
		case 'Y':
			out.WriteString(strconv.Itoa(t.Year()))
		case 'y':
			fmt.Fprintf(&out, "%02d", t.Year()%100)
		case 'a':
			out.WriteString(meridiem(t, false))
		case 'A':
			out.WriteString(meridiem(t, true))
		case 'g':
			out.WriteString(strconv.Itoa(hour12(t.Hour())))
		case 'G':
			out.WriteString(strconv.Itoa(t.Hour()))
		case 'h':
			fmt.Fprintf(&out, "%02d", hour12(t.Hour()))
		case 'H':
			fmt.Fprintf(&out, "%02d", t.Hour())
		case 'i':
			fmt.Fprintf(&out, "%02d", t.Minute())
		case 's':
			fmt.Fprintf(&out, "%02d", t.Second())
		case 'u':
			fmt.Fprintf(&out, "%06d", t.Nanosecond()/1000)
		case 'v':
			fmt.Fprintf(&out, "%03d", t.Nanosecond()/1_000_000)
		case 'e':
			name := t.Location().String()
			if name == "" || name == "Local" {
				name = "UTC"
			}
			out.WriteString(name)
		case 'T':
			name, _ := t.Zone()
			if name == "" || name[0] == '+' || name[0] == '-' {
				name = offsetText(t, true)
			}
			out.WriteString(name)
		case 'P':
			out.WriteString(offsetText(t, true))
		case 'O':
			out.WriteString(offsetText(t, false))
		case 'p':
			if _, offset := t.Zone(); offset == 0 {
				out.WriteByte('Z')
			} else {
				out.WriteString(offsetText(t, true))
			}
		case 'Z':
			_, offset := t.Zone()
			out.WriteString(strconv.Itoa(offset))
		case 'c':
			out.WriteString(PHPDate(t, `Y-m-d\TH:i:sP`))
		case 'r':
			out.WriteString(PHPDate(t, "D, d M Y H:i:s O"))
		case 'U':
			out.WriteString(strconv.FormatInt(t.Unix(), 10))
		case '\\':
			if i+1 < len(runes) {
				i++
				out.WriteRune(runes[i])
			}
		default:
			out.WriteRune(c)
		}
	}
	return out.String()
}

func meridiem(t time.Time, upper bool) string {
	switch {
	case t.Hour() < 12 && upper:
		return "AM"
	case t.Hour() < 12:
		return "am"
	case upper:
		return "PM"
	}
	return "pm"
}

// isoLongFormats are the English long-date formats of `isoFormat()`.
var isoLongFormats = map[string]string{
	"LT": "h:mm A", "LTS": "h:mm:ss A", "L": "MM/DD/YYYY", "LL": "MMMM D, YYYY", "LLL": "MMMM D, YYYY h:mm A",
	"LLLL": "dddd, MMMM D, YYYY h:mm A", "l": "M/D/YYYY", "ll": "MMM D, YYYY", "lll": "MMM D, YYYY h:mm A", "llll": "ddd, MMM D, YYYY h:mm A",
}

var isoTokens = []string{
	"LLLL", "llll", "LLL", "lll", "LTS", "LL", "ll", "LT", "L", "l", "YYYY", "YY", "MMMM", "MMM", "MM", "Mo", "M", "DDDD", "DDD", "DD", "Do", "D", "dddd", "ddd", "dd", "d", "HH", "H", "hh",
	"h", "mm", "m", "ss", "s", "A", "a", "ZZ", "Z", "X", "x",
}

// ISOFormat is Carbon's `isoFormat()` (moment-style tokens, `[escaped]` text). Names are
// English for every locale for now.
func ISOFormat(t time.Time, format, locale string) string {
	var out strings.Builder
	rest := format
	weekday := mondayIndex(t)
	for rest != "" {
		if escaped, ok := strings.CutPrefix(rest, "["); ok {
			end := strings.IndexByte(escaped, ']')
			if end < 0 {
				out.WriteString(escaped)
				break
			}
			out.WriteString(escaped[:end])
			rest = escaped[end+1:]
			continue
		}
		token := ""
		for _, candidate := range isoTokens {
			if strings.HasPrefix(rest, candidate) {
				token = candidate
				break
			}
		}
		if token == "" {
			r := []rune(rest)[0]
			out.WriteRune(r)
			rest = rest[len(string(r)):]
			continue
		}
		rest = rest[len(token):]
		if long, ok := isoLongFormats[token]; ok {
			out.WriteString(ISOFormat(t, long, locale))
			continue
		}
		switch token {
		case "YYYY":
			out.WriteString(strconv.Itoa(t.Year()))
		case "YY":
			fmt.Fprintf(&out, "%02d", t.Year()%100)
		case "MMMM":
			out.WriteString(monthNames[t.Month()-1])
		case "MMM":
			out.WriteString(monthNames[t.Month()-1][:3])
		case "MM":
			fmt.Fprintf(&out, "%02d", int(t.Month()))
		case "Mo":
			out.WriteString(strconv.Itoa(int(t.Month())) + ordinalSuffix(int(t.Month())))
		case "M":
			out.WriteString(strconv.Itoa(int(t.Month())))
		case "DDDD":
			fmt.Fprintf(&out, "%03d", t.YearDay())
		case "DDD":
			out.WriteString(strconv.Itoa(t.YearDay()))
		case "DD":
			fmt.Fprintf(&out, "%02d", t.Day())
		case "Do":
			out.WriteString(strconv.Itoa(t.Day()) + ordinalSuffix(t.Day()))
		case "D":
			out.WriteString(strconv.Itoa(t.Day()))
		case "dddd":
			out.WriteString(dayNames[weekday])
		case "ddd":
			out.WriteString(dayNames[weekday][:3])
		case "dd":
			out.WriteString(dayNames[weekday][:2])
		case "d":
			out.WriteString(strconv.Itoa(int(t.Weekday())))
		case "HH":
			fmt.Fprintf(&out, "%02d", t.Hour())
		case "H":
			out.WriteString(strconv.Itoa(t.Hour()))
		case "hh":
			fmt.Fprintf(&out, "%02d", hour12(t.Hour()))
		case "h":
			out.WriteString(strconv.Itoa(hour12(t.Hour())))
		case "mm":
			fmt.Fprintf(&out, "%02d", t.Minute())
		case "m":
			out.WriteString(strconv.Itoa(t.Minute()))
		case "ss":
			fmt.Fprintf(&out, "%02d", t.Second())
		case "s":
			out.WriteString(strconv.Itoa(t.Second()))
		case "A":
			out.WriteString(meridiem(t, true))
		case "a":
			out.WriteString(meridiem(t, false))
		case "ZZ":
			out.WriteString(offsetText(t, false))
		case "Z":
			out.WriteString(offsetText(t, true))
		case "X":
			out.WriteString(strconv.FormatInt(t.Unix(), 10))
		case "x":
			out.WriteString(strconv.FormatInt(t.UnixMilli(), 10))
		}
	}
	return out.String()
}

// calendarDiff is the whole years, months, days, hours, minutes and seconds from a to b
// (a <= b), counted on the calendar in a's location.
func calendarDiff(a, b time.Time) (years, months, days, hours, minutes, seconds int) {
	b = b.In(a.Location())
	total := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	// Step back while adding the months overshoots b (clamped to the month's last day).
	addMonths := func(n int) time.Time {
		y, m := a.Year(), int(a.Month())+n
		first := time.Date(y, time.Month(m), 1, a.Hour(), a.Minute(), a.Second(), a.Nanosecond(), a.Location())
		last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, a.Location()).Day()
		return time.Date(first.Year(), first.Month(), min(a.Day(), last), a.Hour(), a.Minute(), a.Second(), a.Nanosecond(), a.Location())
	}
	for total > 0 && addMonths(total).After(b) {
		total--
	}
	anchor := addMonths(total)
	years, months = total/12, total%12
	// Days are calendar days, so a DST change does not shorten one.
	for {
		next := anchor.AddDate(0, 0, 1)
		if next.After(b) {
			break
		}
		anchor = next
		days++
	}
	rest := b.Sub(anchor)
	hours = int(rest / time.Hour)
	minutes = int(rest % time.Hour / time.Minute)
	seconds = int(rest % time.Minute / time.Second)
	return
}

// DiffForHumans is Carbon's `diffForHumans()` against now: the largest whole unit, "… ago"
// or "… from now".
func DiffForHumans(t, now time.Time) string {
	now = now.In(t.Location())
	past := !t.After(now)
	var y, mo, d, h, mi, s int
	if past {
		y, mo, d, h, mi, s = calendarDiff(t, now)
	} else {
		y, mo, d, h, mi, s = calendarDiff(now, t)
	}
	units := []struct {
		count int
		unit  string
	}{{y, "year"}, {mo, "month"}, {d / 7, "week"}, {d % 7, "day"}, {h, "hour"}, {mi, "minute"}, {s, "second"}}
	count, unit := 0, "second"
	for _, u := range units {
		if u.count != 0 {
			count, unit = u.count, u.unit
			break
		}
	}
	plural := "s"
	if count == 1 {
		plural = ""
	}
	if past {
		return fmt.Sprintf("%d %s%s ago", count, unit, plural)
	}
	return fmt.Sprintf("%d %s%s from now", count, unit, plural)
}
