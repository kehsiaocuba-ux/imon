package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/pdf"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

// Scheduled reports: a report, the checks of one category, the incidents or
// the recent checks made automatically (every hour, day, week or month) and
// emailed to chosen people with a chosen subject, and / or saved as PDF /
// CSV files in a chosen folder with a chosen name. They are kept in
// settings.json (monitor.Schedule) and run by ScheduleLoop; a run missed
// while imon was not running is made the next time it runs.

// Schedule limits: the PDF of a list holds the newest rows (a PDF of
// millions of rows is unusable); a CSV saved in a folder has every row, one
// sent by email the newest MailCSVRows.
const schedulePDFRows = 5000

// Repeat choices of a schedule: RepeatEvery (every N minutes, hours,
// days, weeks or months from a start time); the others are the schedules
// of version 3.1.0, still run as they were.
const (
	RepeatEvery   = "every"
	RepeatHourly  = "hourly"
	RepeatDaily   = "daily"
	RepeatWeekly  = "weekly"
	RepeatMonthly = "monthly"
)

// Units of RepeatEvery.
const (
	EveryMinutes = "minutes"
	EveryHours   = "hours"
	EveryDays    = "days"
	EveryWeeks   = "weeks"
	EveryMonths  = "months"
)

// EveryUnits are the units of RepeatEvery, in order.
var EveryUnits = []string{EveryMinutes, EveryHours, EveryDays, EveryWeeks, EveryMonths}

// MinEveryMinutes is the shortest repeat of a schedule (each run makes
// files, and maybe sends an email).
const MinEveryMinutes = 5

// maxEvery is the largest number of a repeat, per unit (ten years).
var maxEvery = map[string]int{EveryMinutes: 10 * 366 * 24 * 60, EveryHours: 10 * 366 * 24, EveryDays: 10 * 366, EveryWeeks: 10 * 53, EveryMonths: 120}

// StartOf is the start of a RepeatEvery schedule in local time.
func StartOf(sc monitor.Schedule) (time.Time, bool) {
	t, ok := mustTime(sc.Start)
	return t.In(time.Local), ok
}

// nthRun is run k (0: the start) of a RepeatEvery schedule: whole days,
// weeks and months keep the time of day (summer time included); a month
// without the day of the start uses its last day (31 -> 30 April).
func nthRun(sc monitor.Schedule, start time.Time, k int) time.Time {
	n := max(sc.Every, 1)
	switch sc.EveryUnit {
	case EveryMinutes:
		return start.Add(time.Duration(k*n) * time.Minute)
	case EveryHours:
		return start.Add(time.Duration(k*n) * time.Hour)
	case EveryWeeks:
		return start.AddDate(0, 0, 7*k*n)
	case EveryMonths:
		months := int(start.Month()) - 1 + k*n
		year, month := start.Year()+months/12, time.Month(months%12+1)
		if months < 0 {
			year, month = start.Year()+(months-11)/12, time.Month((months%12+12)%12+1)
		}
		last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.Local).Day()
		return time.Date(year, month, min(start.Day(), last), start.Hour(), start.Minute(), start.Second(), 0, time.Local)
	}
	return start.AddDate(0, 0, k*n) // days
}

// everyRun is the number of the latest run of a RepeatEvery schedule at or
// before now (-1: before its start).
func everyRun(sc monitor.Schedule, start, now time.Time) int {
	if now.Before(start) {
		return -1
	}
	n := max(sc.Every, 1)
	var k int
	switch sc.EveryUnit {
	case EveryMinutes:
		k = int(now.Sub(start) / (time.Duration(n) * time.Minute))
	case EveryHours:
		k = int(now.Sub(start) / (time.Duration(n) * time.Hour))
	case EveryWeeks:
		k = int(now.Sub(start).Hours()/24) / (7 * n)
	case EveryMonths:
		k = ((now.Year()-start.Year())*12 + int(now.Month()) - int(start.Month())) / n
	default:
		k = int(now.Sub(start).Hours()/24) / n
	}
	for k > 0 && nthRun(sc, start, k).After(now) { // summer time, shorter months
		k--
	}
	for !nthRun(sc, start, k+1).After(now) {
		k++
	}
	return k
}

// AsEvery shows a schedule of version 3.1.0 (hourly, daily, weekly,
// monthly) as RepeatEvery with the same runs (the dialogs edit only those).
func AsEvery(sc monitor.Schedule, now time.Time) monitor.Schedule {
	if sc.Repeat == RepeatEvery {
		return sc
	}
	unit, ok := map[string]string{RepeatHourly: EveryHours, RepeatDaily: EveryDays, RepeatWeekly: EveryWeeks, RepeatMonthly: EveryMonths}[sc.Repeat]
	if !ok {
		unit = EveryDays
	}
	start := NextDue(sc, now)
	sc.Repeat, sc.Every, sc.EveryUnit, sc.Start = RepeatEvery, 1, unit, monitor.ISO(start)
	return sc
}

// NextRuns are the next count runs of sc after now.
func NextRuns(sc monitor.Schedule, now time.Time, count int) []time.Time {
	var out []time.Time
	for t := now; len(out) < count; {
		next := NextDue(sc, t)
		if next.IsZero() || !next.After(t) {
			break
		}
		out = append(out, next)
		t = next
	}
	return out
}

// NewScheduleID makes the identifier of a new schedule.
func NewScheduleID() string {
	var b [6]byte
	rand.Read(b[:]) //nolint:errcheck // never fails
	return hex.EncodeToString(b[:])
}

// LastDue is the latest time at or before now when sc was due (local
// time); zero when it was never due (its start is later).
func LastDue(sc monitor.Schedule, now time.Time) time.Time {
	now = now.In(time.Local)
	if sc.Repeat == RepeatEvery {
		start, ok := StartOf(sc)
		if !ok {
			return time.Time{}
		}
		k := everyRun(sc, start, now)
		if k < 0 {
			return time.Time{}
		}
		return nthRun(sc, start, k)
	}
	at := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), sc.Hour, sc.Minute, 0, 0, time.Local)
	}
	switch sc.Repeat {
	case RepeatHourly:
		due := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), sc.Minute, 0, 0, time.Local)
		if due.After(now) {
			due = due.Add(-time.Hour)
		}
		return due
	case RepeatWeekly:
		due := at(now).AddDate(0, 0, -((int(now.Weekday()) - sc.Weekday + 7) % 7))
		if due.After(now) {
			due = due.AddDate(0, 0, -7)
		}
		return due
	case RepeatMonthly:
		day := min(max(sc.Day, 1), 28)
		due := time.Date(now.Year(), now.Month(), day, sc.Hour, sc.Minute, 0, 0, time.Local)
		if due.After(now) {
			due = due.AddDate(0, -1, 0)
		}
		return due
	}
	due := at(now)
	if due.After(now) {
		due = due.AddDate(0, 0, -1)
	}
	return due
}

// NextDue is the next time after now when sc is due.
func NextDue(sc monitor.Schedule, now time.Time) time.Time {
	if sc.Repeat == RepeatEvery {
		start, ok := StartOf(sc)
		if !ok {
			return time.Time{}
		}
		return nthRun(sc, start, everyRun(sc, start, now.In(time.Local))+1)
	}
	last := LastDue(sc, now)
	switch sc.Repeat {
	case RepeatHourly:
		return last.Add(time.Hour)
	case RepeatWeekly:
		return last.AddDate(0, 0, 7)
	case RepeatMonthly:
		return last.AddDate(0, 1, 0)
	}
	return last.AddDate(0, 0, 1)
}

// CheckSchedule tells what is wrong with sc (nil: it can be saved).
func CheckSchedule(sc monitor.Schedule) error {
	switch sc.What {
	case "report", "incidents", "checks":
	case "details":
		if sc.Category == "" {
			return errors.New("choose a row of the report first")
		}
	default:
		return errors.New("unknown report")
	}
	if sc.Period == "custom" {
		since, ok, err := monitor.ParseTimestamp(sc.Since)
		if err != nil || !ok {
			return errors.New("choose the start of the period")
		}
		if sc.Until != "" {
			until, ok, err := monitor.ParseTimestamp(sc.Until)
			if err != nil || !ok {
				return errors.New("choose the end of the period")
			}
			if !since.Before(until) {
				return errors.New("the start of the period must be before its end")
			}
		}
	} else if _, err := monitor.ResolvePeriod(sc.Period, "", "", time.Time{}); err != nil {
		return err
	}
	switch sc.Repeat {
	case RepeatEvery:
		if _, ok := StartOf(sc); !ok {
			return errors.New("choose when it runs first")
		}
		most, ok := maxEvery[sc.EveryUnit]
		if !ok {
			return errors.New("choose how often it runs: every ... minutes, hours, days, weeks or months")
		}
		if sc.Every < 1 || sc.Every > most {
			return fmt.Errorf("repeat: type a number of %s from 1 to %d", sc.EveryUnit, most)
		}
		if sc.EveryUnit == EveryMinutes && sc.Every < MinEveryMinutes {
			return fmt.Errorf("a schedule runs at most every %d minutes", MinEveryMinutes)
		}
	case RepeatHourly, RepeatDaily, RepeatWeekly, RepeatMonthly:
	default:
		return errors.New("choose how often it runs")
	}
	if sc.Hour < 0 || sc.Hour > 23 || sc.Minute < 0 || sc.Minute > 59 || sc.Weekday < 0 || sc.Weekday > 6 || sc.Day < 0 || sc.Day > 28 {
		return errors.New("choose a valid time (hours 0-23, minutes 0-59)")
	}
	if len(sc.Formats) == 0 {
		return errors.New("choose PDF, CSV or both")
	}
	for _, f := range sc.Formats {
		if f != "pdf" && f != "csv" {
			return errors.New("the files are PDF or CSV")
		}
	}
	if !sc.Email && !sc.Save {
		return errors.New("choose to email the files, to save them in a folder, or both")
	}
	if sc.Email {
		if len(sc.To) == 0 {
			return errors.New("type who receives the email")
		}
		for _, a := range sc.To {
			if !strings.Contains(a, "@") {
				return fmt.Errorf("%q is not an email address", a)
			}
		}
	}
	if sc.Save {
		if strings.TrimSpace(sc.Folder) == "" {
			return errors.New("choose the folder where the files are saved")
		}
		if strings.TrimSpace(sc.FileName) == "" {
			return errors.New("type the name of the files")
		}
	}
	return nil
}

// Schedules lists the schedules.
func (c *Core) Schedules() []monitor.Schedule { return c.Settings().Schedules }

// SaveSchedule adds sc (empty ID) or replaces the schedule with its ID. A
// new schedule first runs at its next due time.
func (c *Core) SaveSchedule(sc monitor.Schedule) (monitor.Schedule, error) {
	if err := CheckSchedule(sc); err != nil {
		return sc, err
	}
	if sc.ID == "" {
		sc.ID = NewScheduleID()
	}
	sc.LastDue = "" // not now: at its next time
	if due := LastDue(sc, time.Now()); !due.IsZero() {
		sc.LastDue = monitor.ISO(due)
	}
	err := c.UpdateSettings(func(s *monitor.Settings) {
		for i := range s.Schedules {
			if s.Schedules[i].ID == sc.ID {
				sc.LastRun, sc.LastResult = s.Schedules[i].LastRun, s.Schedules[i].LastResult
				s.Schedules[i] = sc
				return
			}
		}
		s.Schedules = append(s.Schedules, sc)
	})
	return sc, err
}

// DeleteSchedule deletes the schedule id.
func (c *Core) DeleteSchedule(id string) error {
	return c.UpdateSettings(func(s *monitor.Settings) {
		kept := s.Schedules[:0]
		for _, sc := range s.Schedules {
			if sc.ID != id {
				kept = append(kept, sc)
			}
		}
		s.Schedules = kept
	})
}

// PauseSchedule pauses or resumes the schedule id.
func (c *Core) PauseSchedule(id string, paused bool) error {
	return c.UpdateSettings(func(s *monitor.Settings) {
		for i := range s.Schedules {
			if s.Schedules[i].ID == id {
				s.Schedules[i].Paused = paused
				if due := LastDue(s.Schedules[i], time.Now()); !paused && !due.IsZero() { // resumed: from its next time on
					s.Schedules[i].LastDue = monitor.ISO(due)
				}
			}
		}
	})
}

// RunDueSchedules runs the schedules due at now (ScheduleLoop calls it
// every minute); a run missed while imon was not running is made now.
func (c *Core) RunDueSchedules(now time.Time) {
	for _, sc := range c.Schedules() {
		if sc.Paused {
			continue
		}
		due := LastDue(sc, now)
		if due.IsZero() {
			continue // its first run is later
		}
		if last, ok := mustTime(sc.LastDue); ok && !last.Before(due) {
			continue
		}
		c.runSchedule(sc, due, now)
	}
}

// RunScheduleNow runs the schedule id now, in the background; done gets
// what happened.
func (c *Core) RunScheduleNow(id string, done func(result string, err error)) error {
	for _, sc := range c.Schedules() {
		if sc.ID == id {
			go func() {
				res, err := c.runSchedule(sc, time.Time{}, time.Now())
				if done != nil {
					done(res, err)
				}
			}()
			return nil
		}
	}
	return errors.New("this schedule does not exist any more")
}

func mustTime(iso string) (time.Time, bool) {
	t, ok, err := monitor.ParseTimestamp(iso)
	return t, ok && err == nil
}

// runSchedule makes, emails and / or saves the files of sc and records what
// happened (due: the time it was due; zero for "Run now").
func (c *Core) runSchedule(sc monitor.Schedule, due, now time.Time) (string, error) {
	result, err := c.produce(sc, now)
	text := result
	if err != nil {
		text = "Failed: " + err.Error()
		if result != "" {
			text = result + "; failed: " + err.Error()
		}
		log.Printf("imon: scheduled %q: %v", sc.Name, err)
	}
	if uerr := c.UpdateSettings(func(s *monitor.Settings) {
		for i := range s.Schedules {
			if s.Schedules[i].ID == sc.ID {
				if !due.IsZero() {
					s.Schedules[i].LastDue = monitor.ISO(due)
				}
				s.Schedules[i].LastRun = monitor.ISO(now)
				s.Schedules[i].LastResult = text
			}
		}
	}); uerr != nil {
		log.Printf("imon: saving settings: %v", uerr)
	}
	if err != nil {
		c.status(fmt.Sprintf("The scheduled %q could not be made: %v", sc.Name, err))
	} else {
		c.status(fmt.Sprintf("Scheduled %q: %s", sc.Name, result))
	}
	return result, err
}

// scheduleFile is one file of a schedule.
type scheduleFile struct {
	ext, contentType string
	data             []byte
	// write streams the file when it is saved (long lists of checks); data
	// is then what is emailed
	write func(w io.Writer) error
}

// scheduleOutput is what a schedule makes.
type scheduleOutput struct {
	window monitor.Window
	what   string // "report", "checks of https://...", "incidents", "recent checks"
	slug   string // what, for file names
	body   string // the text of the email
	files  []scheduleFile
}

// output makes the files of sc at now.
func (c *Core) output(sc monitor.Schedule, now time.Time) (*scheduleOutput, error) {
	has := func(f string) bool {
		for _, x := range sc.Formats {
			if x == f {
				return true
			}
		}
		return false
	}
	store := c.Store
	out := &scheduleOutput{}
	period, since, until := sc.PeriodArgs()
	switch sc.What {
	case "report":
		avail, err := monitor.BuildAvailability(store, period, since, until, nil, now)
		if err != nil {
			return nil, err
		}
		out.window, out.what, out.slug, out.body = avail.Window, "report", "report", view.ReportEmailText(avail)
		if has("pdf") {
			out.files = append(out.files, scheduleFile{ext: ".pdf", contentType: "application/pdf", data: pdf.RenderAvailability(avail)})
		}
		if has("csv") {
			out.files = append(out.files, scheduleFile{ext: ".csv", contentType: csvType, data: []byte(monitor.AvailabilityCSV(avail))})
		}
	case "details":
		result := view.MapResultFilter(sc.Result, sc.Kind)
		forPDF, err := monitor.BuildDetails(store, sc.Category, period, since, until, schedulePDFRows, 0, result, now)
		if err != nil {
			return nil, err
		}
		out.window, out.what, out.slug = forPDF.Window, "checks of "+forPDF.Label, "checks-"+fileSlug(sc.Category)
		out.body = view.DetailsEmailText(forPDF, forPDF.RowCount())
		if has("pdf") {
			out.files = append(out.files, scheduleFile{ext: ".pdf", contentType: "application/pdf", data: pdf.RenderDetails(forPDF)})
		}
		if has("csv") {
			forMail, err := monitor.BuildDetails(store, sc.Category, period, since, until, MailCSVRows, 0, result, now)
			if err != nil {
				return nil, err
			}
			f := scheduleFile{ext: ".csv", contentType: csvType, data: []byte(monitor.DetailsCSV(forMail))}
			if forMail.Truncated { // the file saved has every check
				f.write = func(w io.Writer) error {
					all, err := monitor.BuildDetails(store, sc.Category, period, since, until, 0, 0, result, now)
					if err != nil {
						return err
					}
					_, err = io.WriteString(w, monitor.DetailsCSV(all))
					return err
				}
			}
			out.files = append(out.files, f)
		}
	case "incidents":
		w, err := monitor.ResolvePeriod(period, since, until, now)
		if err != nil {
			return nil, err
		}
		rep, err := monitor.BuildReport(store, w.StartOr(""), w.End, nil)
		if err != nil {
			return nil, err
		}
		incidents := monitor.AllIncidents(rep)
		out.window, out.what, out.slug, out.body = w, "incidents", "incidents", view.IncidentsEmailText(incidents)
		if has("pdf") {
			out.files = append(out.files, scheduleFile{ext: ".pdf", contentType: "application/pdf", data: pdf.RenderIncidents(incidents, view.LocalTime)})
		}
		if has("csv") {
			out.files = append(out.files, scheduleFile{ext: ".csv", contentType: csvType, data: []byte(monitor.IncidentsCSV(incidents))})
		}
	case "checks":
		f := view.RecentFilter{URL: sc.URL, Result: sc.Result, Error: sc.Error}
		q, w, err := f.QueryWindow(period, since, until, now)
		if err != nil {
			return nil, err
		}
		entries, total, err := store.Recent(q, MailCSVRows, 0)
		if err != nil {
			return nil, err
		}
		newest := entries[:min(len(entries), schedulePDFRows)]
		note := fmt.Sprintf("%s - %s row(s), newest first.", f.Describe(w), view.Thousands(total))
		if total > len(newest) {
			note = fmt.Sprintf("%s - the newest %s of %s rows.", f.Describe(w), view.Thousands(len(newest)), view.Thousands(total))
		}
		out.window, out.what, out.slug, out.body = w, "recent checks", "recent-checks", view.ChecksEmailText(newest, total, note)
		if has("pdf") {
			out.files = append(out.files, scheduleFile{ext: ".pdf", contentType: "application/pdf", data: pdf.RenderChecks(newest, note, view.LocalTime)})
		}
		if has("csv") {
			oldestFirst := make([]monitor.Entry, len(entries))
			for i, x := range entries {
				oldestFirst[len(entries)-1-i] = x
			}
			file := scheduleFile{ext: ".csv", contentType: csvType, data: monitor.ChecksCSV(oldestFirst)}
			if total > len(entries) { // the file saved has every row
				file.write = func(w io.Writer) error {
					_, err := monitor.WriteChecksCSV(w, store, q)
					return err
				}
			}
			out.files = append(out.files, file)
		}
	default:
		return nil, errors.New("unknown report")
	}
	return out, nil
}

const csvType = "text/csv; charset=utf-8"

// produce makes the files of sc and emails and / or saves them; it
// returns what was done.
func (c *Core) produce(sc monitor.Schedule, now time.Time) (string, error) {
	if c.Store == nil {
		return "", errors.New("imon is still loading its history")
	}
	out, err := c.output(sc, now)
	if err != nil {
		return "", err
	}
	var done []string
	var errs []string
	if sc.Save {
		names, err := saveScheduleFiles(sc, out, now)
		if len(names) > 0 {
			done = append(done, "saved "+strings.Join(names, ", "))
		}
		if err != nil {
			errs = append(errs, "saving: "+err.Error())
		}
	}
	if sc.Email {
		e := c.Settings().Email
		e.To = sc.To
		if !e.Configured() {
			errs = append(errs, "email is not set up yet: open the email settings first")
		} else {
			m := mailer.Message{Subject: Expand(sc.Subject, sc, out, now, false), Text: out.body +
				"\n\nThis email was sent by the schedule \"" + sc.Name + "\" of imon." + "\n-- \nimon"}
			if strings.TrimSpace(m.Subject) == "" {
				m.Subject = Expand(DefaultSubject, sc, out, now, false)
			}
			base := Expand(sc.FileName, sc, out, now, true)
			if base == "" {
				base = Expand(DefaultFileName, sc, out, now, true)
			}
			for _, f := range out.files {
				m.Attachments = append(m.Attachments, mailer.Attachment{Name: base + f.ext, ContentType: f.contentType, Data: f.data})
			}
			if err := c.Deliver(e, m); err != nil {
				errs = append(errs, "email: "+err.Error())
			} else {
				done = append(done, "emailed to "+strings.Join(sc.To, ", "))
			}
		}
	}
	result := strings.Join(done, "; ")
	if len(errs) > 0 {
		return result, errors.New(strings.Join(errs, "; "))
	}
	return result, nil
}

// saveScheduleFiles writes the files of a schedule in its folder and
// returns their names.
func saveScheduleFiles(sc monitor.Schedule, out *scheduleOutput, now time.Time) ([]string, error) {
	folder := os.ExpandEnv(strings.TrimSpace(sc.Folder))
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	base := Expand(sc.FileName, sc, out, now, true)
	if base == "" {
		base = Expand(DefaultFileName, sc, out, now, true)
	}
	var names []string
	for _, f := range out.files {
		path := filepath.Join(folder, base+f.ext)
		if !sc.Overwrite {
			path = uniquePath(path)
		}
		if err := writeFileAtomic(path, f); err != nil {
			return names, err
		}
		names = append(names, path)
	}
	return names, nil
}

// uniquePath adds " (2)", " (3)"... to path until no file has the name.
func uniquePath(path string) string {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return path
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	for i := 2; ; i++ {
		p := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
	}
}

// writeFileAtomic writes a file next to path first, so a failure never
// leaves half a file under the name.
func writeFileAtomic(path string, f scheduleFile) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".imon-*"+f.ext)
	if err != nil {
		return err
	}
	if f.write != nil {
		err = f.write(tmp)
	} else {
		_, err = tmp.Write(f.data)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		os.Remove(path) // Windows cannot rename over an existing file
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// Default subject and file name of a schedule.
const (
	DefaultSubject  = "imon {what}: {period} ({from} to {to})"
	DefaultFileName = "imon-{what}-{from}-to-{to}"
)

// ScheduleTokens are the words replaced in the subject and the file name.
var ScheduleTokens = []struct{ Token, Meaning string }{
	{"{name}", "the name of the schedule"},
	{"{what}", "report, checks of ..., incidents or recent checks"},
	{"{period}", "the period (Yesterday, Last week...)"},
	{"{from}", "the start of the period (2026-11-27, or 2026-11-27 08.00)"},
	{"{to}", "the end of the period"},
	{"{date}", "the day it runs (2026-11-28)"},
	{"{time}", "the time it runs (08.00)"},
}

// Expand replaces the tokens of template for a run of sc at now; forFile
// makes the result a valid file name.
func Expand(template string, sc monitor.Schedule, out *scheduleOutput, now time.Time, forFile bool) string {
	stamp := func(iso string) string {
		t, ok := mustTime(iso)
		if !ok {
			return "start"
		}
		t = t.In(time.Local)
		if t.Hour() == 0 && t.Minute() == 0 {
			return t.Format("2006-01-02")
		}
		if forFile {
			return t.Format("2006-01-02 15.04")
		}
		return t.Format("2006-01-02 15:04")
	}
	local := now.In(time.Local)
	clock := local.Format("15:04")
	what := out.what
	if forFile {
		clock, what = local.Format("15.04"), out.slug
	}
	from := "the first check"
	if out.window.Start != nil {
		from = stamp(*out.window.Start)
	} else if forFile {
		from = "start"
	}
	period := out.window.Label
	if out.window.Period == "custom" { // from a date to another: in local time
		period = from + " to " + stamp(out.window.End)
	}
	r := strings.NewReplacer("{name}", sc.Name, "{what}", what, "{period}", period, "{from}", from,
		"{to}", stamp(out.window.End), "{date}", local.Format("2006-01-02"), "{time}", clock)
	text := strings.TrimSpace(r.Replace(template))
	if forFile {
		text = cleanFileName(text)
	}
	return text
}

// cleanFileName replaces the characters a file name cannot hold.
func cleanFileName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '-'
		}
		if r < 32 {
			return -1
		}
		return r
	}, s)
	return strings.Trim(s, " .")
}

// fileSlug turns an address into a part of a file name.
func fileSlug(s string) string {
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	return cleanFileName(strings.Trim(strings.ReplaceAll(s, "/", "_"), "_"))
}
