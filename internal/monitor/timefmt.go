package monitor

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// isoLayout is the canonical timestamp format stored in the database:
// UTC, second precision, explicit "+00:00" offset (e.g. 2024-03-10T12:00:00+00:00).
const isoLayout = "2006-01-02T15:04:05+00:00"

// ISO formats t as the canonical UTC timestamp (sub-seconds are truncated).
func ISO(t time.Time) string {
	return t.UTC().Format(isoLayout)
}

// NowISO is the current time as a canonical timestamp.
func NowISO() string { return ISO(time.Now()) }

// now is replaceable in tests.
var now = func() time.Time { return time.Now().UTC() }

var (
	spaceOffsetRe = regexp.MustCompile(` (\d\d:?\d\d)$`)
	isoRe         = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})` +
		`(?:[T ](\d{2})(?::?(\d{2})(?::?(\d{2})(?:[.,](\d{1,9}))?)?)?)?` +
		`(Z|[+-]\d{2}(?::?\d{2}(?::?\d{2})?)?)?$`)
)

// ParseTimestamp parses an ISO-8601 timestamp. Values without an offset are
// taken as UTC; the result is always in UTC. An empty value returns a zero
// time and ok=false.
func ParseTimestamp(value string) (t time.Time, ok bool, err error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false, nil
	}
	if len(value) == 25 && strings.HasSuffix(value, "+00:00") { // canonical format: fast path
		if t, err := time.Parse(isoLayout, value); err == nil {
			return t.UTC(), true, nil
		}
	}
	orig := value
	if strings.HasSuffix(value, "Z") {
		value = value[:len(value)-1] + "+00:00"
	}
	// "+00:00" arrives as " 00:00" when a query string is not URL-encoded.
	// Only treat it as an offset when a time of day precedes it.
	if m := spaceOffsetRe.FindStringSubmatchIndex(value); m != nil && strings.Contains(value[:m[0]], ":") {
		value = value[:m[0]] + "+" + value[m[2]:m[3]]
	}
	p := isoRe.FindStringSubmatch(value)
	if p == nil {
		return time.Time{}, false, invalidTimestamp(orig, value)
	}
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	year, month, day := num(p[1]), num(p[2]), num(p[3])
	hour, minute, sec := num(p[4]), num(p[5]), num(p[6])
	nsec := 0
	if p[7] != "" {
		frac := (p[7] + "000000000")[:9]
		nsec = num(frac)
	}
	if month < 1 || month > 12 || day < 1 || day > daysIn(year, month) || hour > 23 || minute > 59 || sec > 59 {
		return time.Time{}, false, invalidTimestamp(orig, value)
	}
	offset := 0
	if tz := p[8]; tz != "" && tz != "Z" {
		digits := strings.ReplaceAll(tz[1:], ":", "")
		h, m, s := num(digits[0:2]), 0, 0
		if len(digits) >= 4 {
			m = num(digits[2:4])
		}
		if len(digits) >= 6 {
			s = num(digits[4:6])
		}
		if h > 23 || m > 59 || s > 59 {
			return time.Time{}, false, invalidTimestamp(orig, value)
		}
		offset = h*3600 + m*60 + s
		if tz[0] == '-' {
			offset = -offset
		}
	}
	t = time.Date(year, time.Month(month), day, hour, minute, sec, nsec, time.FixedZone("", offset))
	return t.UTC(), true, nil
}

func daysIn(year, month int) int {
	return time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func invalidTimestamp(_ string, value string) error {
	return inputError("invalid timestamp: %s (use e.g. 2024-01-31T14:00)", pyRepr(value))
}

// pyRepr quotes a string the way Python's repr() does for simple strings.
func pyRepr(s string) string {
	if strings.Contains(s, "'") && !strings.Contains(s, "\"") {
		return "\"" + strings.ReplaceAll(s, "\\", "\\\\") + "\""
	}
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "'", "\\'") + "'"
}

// Period is one preset time window.
type Period struct {
	Key   string
	Label string
}

// PeriodPresets are the selectable report windows, in display order.
var PeriodPresets = []Period{
	{"last-hour", "Last hour"},
	{"today", "Today"},
	{"yesterday", "Yesterday"},
	{"last-24h", "Last 24 hours"},
	{"last-7d", "Last 7 days"},
	{"last-30d", "Last 30 days"},
	{"this-week", "This week"},
	{"last-week", "Last week"},
	{"this-month", "This month"},
	{"last-month", "Last month"},
	{"all", "All time"},
}

// FixedEnd tells whether a period ends before now (yesterday, last week,
// last month, a custom period): its report does not change any more.
func FixedEnd(period string) bool {
	switch period {
	case "yesterday", "last-week", "last-month", "custom":
		return true
	}
	return false
}

// PeriodLocation is the time zone whose midnight starts "Today" and
// "Yesterday" (UTC by default; the desktop app uses the computer's zone).
var PeriodLocation = time.UTC

// DefaultPeriod is used when no period or custom interval is given.
const DefaultPeriod = "last-24h"

// PeriodKeys lists the preset keys.
func PeriodKeys() []string {
	keys := make([]string, len(PeriodPresets))
	for i, p := range PeriodPresets {
		keys[i] = p.Key
	}
	return keys
}

func periodLabel(key string) (string, bool) {
	for _, p := range PeriodPresets {
		if p.Key == key {
			return p.Label, true
		}
	}
	return "", false
}

// MaxLastHours is the largest N of a "last-<N>h" period (a bit more than a year).
const MaxLastHours = 24 * 400

var lastHoursRe = regexp.MustCompile(`^last-(\d{1,5})h$`)

// LastHours recognises "last-<N>h" periods (N from 1 to MaxLastHours).
func LastHours(period string) (int, bool) {
	m := lastHoursRe.FindStringSubmatch(period)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	if n < 1 || n > MaxLastHours {
		return 0, false
	}
	return n, true
}

// LastHoursPeriod is the period key of the last n hours.
func LastHoursPeriod(n int) string { return fmt.Sprintf("last-%dh", n) }

// Units of the "last-<N><unit>" periods: min (minutes), h (hours), d
// (days), w (weeks), mo (months), y (years), with the largest N of each.
var LastUnits = []struct {
	Suffix   string
	Singular string
	Plural   string
	Max      int
}{
	{"min", "minute", "minutes", 60 * MaxLastHours},
	{"h", "hour", "hours", MaxLastHours},
	{"d", "day", "days", 3650},
	{"w", "week", "weeks", 520},
	{"mo", "month", "months", 120},
	{"y", "year", "years", 20},
}

var lastPeriodRe = regexp.MustCompile(`^last-(\d{1,6})(min|h|d|w|mo|y)$`)

// LastPeriod recognises "last-<N><unit>" periods (last-30min, last-6h,
// last-3d, last-2w, last-6mo, last-2y); unit is the suffix.
func LastPeriod(period string) (n int, unit string, ok bool) {
	m := lastPeriodRe.FindStringSubmatch(period)
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n < 1 {
		return 0, "", false
	}
	for _, u := range LastUnits {
		if u.Suffix == m[2] && n <= u.Max {
			return n, m[2], true
		}
	}
	return 0, "", false
}

// LastPeriodKey is the period key of the last n units ("h", "d", "mo", "y").
func LastPeriodKey(n int, unit string) string { return fmt.Sprintf("last-%d%s", n, unit) }

// lastLabel is "Last 3 days", "Last month"...
func lastLabel(n int, unit string) string {
	for _, u := range LastUnits {
		if u.Suffix == unit {
			if n == 1 {
				return "Last " + u.Singular
			}
			return fmt.Sprintf("Last %d %s", n, u.Plural)
		}
	}
	return fmt.Sprintf("Last %d %s", n, unit)
}

// Window is a concrete time window. Start is nil for "all time".
type Window struct {
	Period string  `json:"period"`
	Label  string  `json:"label"`
	Start  *string `json:"start"`
	End    string  `json:"end"`
}

// StartOr returns the window start or def when the window is unbounded.
func (w Window) StartOr(def string) string {
	if w.Start == nil {
		return def
	}
	return *w.Start
}

// ResolvePeriod turns a preset name or a custom since/until into a concrete
// window. A custom window is used when since or until is given; otherwise
// period (default last 24 hours). A zero nowT means the current time.
func ResolvePeriod(period, since, until string, nowT time.Time) (Window, error) {
	if nowT.IsZero() {
		nowT = now()
	}
	nowT = nowT.UTC()
	if strings.TrimSpace(since) != "" || strings.TrimSpace(until) != "" {
		start, hasStart, err := ParseTimestamp(since)
		if err != nil {
			return Window{}, err
		}
		end, hasEnd, err := ParseTimestamp(until)
		if err != nil {
			return Window{}, err
		}
		if !hasEnd {
			end = nowT
		}
		if hasStart && start.After(end) {
			return Window{}, inputError("'since' must be before 'until'")
		}
		w := Window{Period: "custom", End: ISO(end)}
		startLabel := "beginning"
		if hasStart {
			s := ISO(start)
			w.Start = &s
			startLabel = s
		}
		w.Label = fmt.Sprintf("%s to %s", startLabel, ISO(end))
		return w, nil
	}
	if period == "" {
		period = DefaultPeriod
	}
	label, ok := periodLabel(period)
	hours, isHours := LastHours(period)
	n, unit, isLast := LastPeriod(period)
	switch {
	case ok:
	case isHours:
		label = lastLabel(hours, "h")
	case isLast:
		label = lastLabel(n, unit)
	default:
		return Window{}, inputError("unknown period %s; choose one of %s or last-<N>min / last-<N>h / last-<N>d / last-<N>w / last-<N>mo / last-<N>y (e.g. last-30min, last-6h, last-3d, last-3mo)",
			pyRepr(period), strings.Join(PeriodKeys(), ", "))
	}
	local := nowT.In(PeriodLocation)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, PeriodLocation).UTC()
	var start time.Time
	end := nowT
	switch period {
	case "last-hour":
		start = nowT.Add(-time.Hour)
	case "today":
		start = midnight
	case "yesterday":
		start, end = midnight.In(PeriodLocation).AddDate(0, 0, -1).UTC(), midnight
	case "last-24h":
		start = nowT.Add(-24 * time.Hour)
	case "last-7d":
		start = nowT.Add(-7 * 24 * time.Hour)
	case "last-30d":
		start = nowT.Add(-30 * 24 * time.Hour)
	case "this-week", "last-week": // weeks start on Monday
		back := (int(local.Weekday()) + 6) % 7
		start = midnight.In(PeriodLocation).AddDate(0, 0, -back).UTC()
		if period == "last-week" {
			start, end = start.In(PeriodLocation).AddDate(0, 0, -7).UTC(), start
		}
	case "this-month", "last-month":
		start = time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, PeriodLocation).UTC()
		if period == "last-month" {
			start, end = start.In(PeriodLocation).AddDate(0, -1, 0).UTC(), start
		}
	case "all":
	default: // last-<N><unit>
		switch unit {
		case "min":
			start = nowT.Add(-time.Duration(n) * time.Minute)
		case "h":
			start = nowT.Add(-time.Duration(n) * time.Hour)
		case "d":
			start = nowT.Add(-time.Duration(n) * 24 * time.Hour)
		case "w":
			start = nowT.Add(-time.Duration(n) * 7 * 24 * time.Hour)
		case "mo":
			start = nowT.AddDate(0, -n, 0)
		case "y":
			start = nowT.AddDate(-n, 0, 0)
		default:
			start = nowT.Add(-time.Duration(hours) * time.Hour)
		}
	}
	w := Window{Period: period, Label: label, End: ISO(end)}
	if !start.IsZero() {
		s := ISO(start)
		w.Start = &s
	}
	return w, nil
}

// FormatDuration renders seconds compactly: 5s, 2m 5s, 1h 1m, 1d 1h.
func FormatDuration(seconds float64) string {
	s := int64(math.RoundToEven(seconds))
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	minutes, s := s/60, s%60
	if minutes < 60 {
		return fmt.Sprintf("%dm %ds", minutes, s)
	}
	hours, minutes := minutes/60, minutes%60
	if hours < 24 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	days, hours := hours/24, hours%24
	return fmt.Sprintf("%dd %dh", days, hours)
}

// Round rounds like Python's round(x, n): correctly rounded decimal, ties to even.
func Round(x float64, n int) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', n, 64), 64)
	return v
}

// PyFloat formats a float the way Python's str() does (e.g. 200.0, 66.67).
func PyFloat(x float64) string {
	a := math.Abs(x)
	if a != 0 && (a >= 1e16 || a < 1e-4) {
		s := strconv.FormatFloat(x, 'e', -1, 64)
		// Python writes 1e+16 / 1e-05 (at least two exponent digits)
		if i := strings.IndexAny(s, "e"); i >= 0 {
			mant, exp := s[:i], s[i+1:]
			sign := exp[0]
			digits := strings.TrimLeft(exp[1:], "0")
			if len(digits) < 2 {
				digits = strings.Repeat("0", 2-len(digits)) + digits
			}
			return mant + "e" + string(sign) + digits
		}
		return s
	}
	s := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.ContainsAny(s, ".") {
		s += ".0"
	}
	return s
}

// F is a nullable float used for values that may be unknown (JSON null).
func F(v float64) *float64 { return &v }

// S is a nullable string helper.
func S(v string) *string { return &v }
