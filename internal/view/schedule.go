package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

// The choices of the schedule dialog (shared by the Windows window and the
// Chromebook / macOS window).

// ScheduleLastN is the Period choice "Last ..." of the schedule dialog:
// the number and the unit (minutes to years) are chosen next to it.
const ScheduleLastN = "last-n"

// SchedulePeriods are the periods a schedule can make its files of (the
// period is worked out each time it runs), then "Last ..." (any number of
// minutes, hours, days, weeks, months or years) and "From ... to ..." (two
// dates; the end can be the time it runs).
var SchedulePeriods = []Choice{
	{"Yesterday", "yesterday"},
	{"Today (so far)", "today"},
	{"Last hour", "last-hour"},
	{"Last 24 hours", "last-24h"},
	{"Last week (Monday to Sunday)", "last-week"},
	{"This week (so far)", "this-week"},
	{"Last 7 days", "last-7d"},
	{"Last month", "last-month"},
	{"This month (so far)", "this-month"},
	{"Last 30 days", "last-30d"},
	{"All time", "all"},
	{"Last ... (choose the number and the unit)", ScheduleLastN},
	{"From ... to ... (choose the dates)", PeriodCustom},
}

// SchedulePeriodHint tells what each run of a preset period covers ("" for
// "Last ..." and "From ... to ...", which show their own controls).
func SchedulePeriodHint(key string) string {
	return map[string]string{
		"yesterday":  "Each run covers the day before the day it runs (midnight to midnight).",
		"today":      "Each run covers the day it runs, from midnight to the time it runs.",
		"last-hour":  "Each run covers the hour before it runs.",
		"last-24h":   "Each run covers the 24 hours before it runs.",
		"last-week":  "Each run covers the week before the week it runs (Monday to Sunday).",
		"this-week":  "Each run covers the week it runs, from Monday to the time it runs.",
		"last-7d":    "Each run covers the 7 days before it runs.",
		"last-month": "Each run covers the month before the month it runs.",
		"this-month": "Each run covers the month it runs, from the 1st to the time it runs.",
		"last-30d":   "Each run covers the 30 days before it runs.",
		"all":        "Each run covers everything recorded, up to the time it runs.",
	}[key]
}

// LastNUnits are the units of "Last ...": min, h, d, w, mo, y (see monitor.LastUnits).
func LastNUnits() []Choice {
	var out []Choice
	for _, u := range monitor.LastUnits {
		out = append(out, Choice{u.Plural, u.Suffix})
	}
	return out
}

// SchedulePeriodChoice shows the period of sc in the dialog: the index of
// its choice in SchedulePeriods and, for "Last ...", the number and the
// index of the unit in LastNUnits (3 days when it is another choice).
func SchedulePeriodChoice(sc monitor.Schedule) (choice, n, unit int) {
	n, unit = 3, 2
	for i, p := range SchedulePeriods {
		if p.Value == sc.Period {
			return i, n, unit
		}
	}
	if num, suffix, ok := monitor.LastPeriod(sc.Period); ok {
		for i, u := range monitor.LastUnits {
			if u.Suffix == suffix {
				return len(SchedulePeriods) - 2, num, i
			}
		}
	}
	return 0, n, unit
}

// SchedulePeriodValue is the period key of the choices of the dialog:
// choice (index in SchedulePeriods), the number and the unit of "Last ...".
func SchedulePeriodValue(choice int, number string, unit int) (string, error) {
	if choice < 0 || choice >= len(SchedulePeriods) {
		choice = 0
	}
	key := SchedulePeriods[choice].Value
	if key != ScheduleLastN {
		return key, nil
	}
	if unit < 0 || unit >= len(monitor.LastUnits) {
		unit = 2
	}
	u := monitor.LastUnits[unit]
	n, err := parsePositive(number)
	if err != nil || n > u.Max {
		return "", fmt.Errorf("Period: type a number of %s from 1 to %s", u.Plural, Thousands(u.Max))
	}
	return monitor.LastPeriodKey(n, u.Suffix), nil
}

func parsePositive(s string) (int, error) {
	var n int
	if _, err := fmt.Sscan(strings.TrimSpace(s), &n); err != nil || n < 1 {
		return 0, fmt.Errorf("not a positive number")
	}
	return n, nil
}

// EveryUnitChoices are the units of "Repeat every".
var EveryUnitChoices = []Choice{{"minutes", "minutes"}, {"hours", "hours"}, {"days", "days"}, {"weeks", "weeks"}, {"months", "months"}}

// EveryUnitIndex is the index of unit in EveryUnitChoices (days when unknown).
func EveryUnitIndex(unit string) int {
	for i, u := range EveryUnitChoices {
		if u.Value == unit {
			return i
		}
	}
	return 2
}

// ScheduleFormats are the choices of the files made.
var ScheduleFormats = []struct {
	Label   string
	Formats []string
}{
	{"PDF and CSV", []string{"pdf", "csv"}},
	{"PDF (to read)", []string{"pdf"}},
	{"CSV (for spreadsheets and programs)", []string{"csv"}},
}

// FormatIndex is the choice of ScheduleFormats of formats.
func FormatIndex(formats []string) int {
	for i, f := range ScheduleFormats {
		if strings.Join(f.Formats, ",") == strings.Join(formats, ",") {
			return i
		}
	}
	return 0
}

// ScheduleWhat names what a schedule makes: "the report", "the checks of
// https://example.com (only FAIL)", "the incidents", "the recent checks
// (https://..., only FAIL or INCONCLUSIVE)".
func ScheduleWhat(sc monitor.Schedule) string {
	switch sc.What {
	case "report":
		return "the report (every category)"
	case "details":
		name := sc.Category
		if name == "internet" {
			name = "the internet"
		}
		text := "the checks of " + name
		if r := ResultsText(sc.Result); r != "" {
			text += " (only " + r + ")"
		}
		return text
	case "incidents":
		return "the incidents of your websites"
	case "checks":
		var filters []string
		if sc.URL != "" {
			filters = append(filters, sc.URL)
		}
		if r := ResultsText(sc.Result); r != "" {
			filters = append(filters, "only "+r)
		}
		if sc.Error != "" {
			filters = append(filters, "error "+sc.Error)
		}
		if len(filters) == 0 {
			return "the recent checks"
		}
		return "the recent checks (" + strings.Join(filters, ", ") + ")"
	}
	return sc.What
}

// localStamp shows an ISO time as "2026-11-29 08:00" (local time).
func localStamp(iso string) string {
	t, ok, err := monitor.ParseTimestamp(iso)
	if err != nil || !ok {
		return iso
	}
	return t.In(time.Local).Format("2006-01-02 15:04")
}

// SchedulePeriodLabel names the period of a schedule: "Last 3 days",
// "From 2026-11-01 00:00 to the time it runs".
func SchedulePeriodLabel(sc monitor.Schedule) string {
	if sc.Period == PeriodCustom {
		to := "the time it runs"
		if sc.Until != "" {
			to = localStamp(sc.Until)
		}
		return "From " + localStamp(sc.Since) + " to " + to
	}
	if w, err := monitor.ResolvePeriod(sc.Period, "", "", time.Time{}); err == nil {
		return w.Label
	}
	return sc.Period
}

// ScheduleWhen is "Every 4 hours from 2026-11-29 08:00", "Every day at
// 08:00", "Every 2 weeks on Monday at 08:00", "Every month on day 1 at
// 07:00" (and the repeats of version 3.1.0: "Every hour at :15"...).
func ScheduleWhen(sc monitor.Schedule) string {
	at := fmt.Sprintf("%02d:%02d", sc.Hour, sc.Minute)
	switch sc.Repeat {
	case "every":
		t, ok, err := monitor.ParseTimestamp(sc.Start)
		if err != nil || !ok {
			return "Not scheduled"
		}
		start := t.In(time.Local)
		every := RepeatText(sc.Every, sc.EveryUnit)
		clock := start.Format("15:04")
		switch sc.EveryUnit {
		case "days":
			return fmt.Sprintf("%s at %s (from %s)", every, clock, start.Format("2006-01-02"))
		case "weeks":
			return fmt.Sprintf("%s on %s at %s (from %s)", every, start.Weekday(), clock, start.Format("2006-01-02"))
		case "months":
			return fmt.Sprintf("%s on day %d at %s (from %s)", every, start.Day(), clock, start.Format("2006-01-02"))
		}
		return fmt.Sprintf("%s from %s", every, start.Format("2006-01-02 15:04"))
	case "hourly":
		return fmt.Sprintf("Every hour at :%02d", sc.Minute)
	case "weekly":
		return fmt.Sprintf("Every %s at %s", time.Weekday(sc.Weekday), at)
	case "monthly":
		return fmt.Sprintf("Every month on day %d at %s", max(sc.Day, 1), at)
	}
	return "Every day at " + at
}

// DescribeSchedule is one line about sc: when, what, the files and where
// they go.
func DescribeSchedule(sc monitor.Schedule) string {
	var to []string
	if sc.Email {
		to = append(to, "emailed to "+strings.Join(sc.To, ", "))
	}
	if sc.Save {
		to = append(to, "saved in "+sc.Folder)
	}
	var formats []string
	for _, f := range sc.Formats {
		formats = append(formats, strings.ToUpper(f))
	}
	period := SchedulePeriodLabel(sc)
	if sc.Period != PeriodCustom {
		period = strings.ToLower(period)
	}
	text := fmt.Sprintf("%s: %s, %s, %s - %s", ScheduleWhen(sc), ScheduleWhat(sc), period,
		strings.Join(formats, " and "), strings.Join(to, "; "))
	if sc.Paused {
		text = "PAUSED - " + text
	}
	return text
}

// NextScheduledText lists the next runs: "Sun 2026-11-29 12:00, 16:00, 20:00".
func NextScheduledText(runs []time.Time) string {
	if len(runs) == 0 {
		return "never"
	}
	var parts []string
	day := ""
	for _, t := range runs {
		d := t.Format("Mon 2006-01-02")
		if d == day {
			parts = append(parts, t.Format("15:04"))
		} else {
			parts = append(parts, d+" "+t.Format("15:04"))
			day = d
		}
	}
	return strings.Join(parts, ", ")
}

// NewSchedule prepares a schedule of what ("report", "details", "incidents",
// "checks") with the period selected in the window (period key; "" or
// custom: yesterday) and the filters; it runs every day at 08:00 from the
// next 08:00. The user completes it in the schedule dialog.
func NewSchedule(what, period string, now time.Time) monitor.Schedule {
	if period == "" || period == PeriodCustom {
		period = "yesterday"
	}
	local := now.In(time.Local)
	start := time.Date(local.Year(), local.Month(), local.Day(), 8, 0, 0, 0, time.Local) // the runs follow from it
	sc := monitor.Schedule{What: what, Period: period, Formats: []string{"pdf", "csv"}, Repeat: "every", Every: 1, EveryUnit: "days",
		Start: monitor.ISO(start), FileName: "imon-{what}-{from}-to-{to}", Subject: "imon {what}: {period} ({from} to {to})"}
	sc.Name = DefaultScheduleName(sc)
	return sc
}

// RepeatText is "Every day", "Every 4 hours", "Every 2 weeks".
func RepeatText(every int, unit string) string {
	if every <= 1 {
		return "Every " + strings.TrimSuffix(unit, "s")
	}
	return fmt.Sprintf("Every %d %s", every, unit)
}

// DefaultScheduleName is the name a schedule gets unless the user types
// one: "Every 4 hours: the report (every category)".
func DefaultScheduleName(sc monitor.Schedule) string {
	if sc.Repeat != "every" {
		return strings.SplitN(ScheduleWhen(sc), " at ", 2)[0] + ": " + ScheduleWhat(sc)
	}
	return RepeatText(sc.Every, sc.EveryUnit) + ": " + ScheduleWhat(sc)
}

// ScheduleTokensText explains the words replaced in the subject and the file name.
const ScheduleTokensText = "In the subject and the file name: {name} the schedule, {what} what it makes, {period} the period, " +
	"{from} and {to} its start and end, {date} and {time} when it runs - so files of different periods do not replace each other."
