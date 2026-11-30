package webui

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

// --- how often each website is checked ----------------------------------------------------------

// siteInterval changes how often a website is checked (seconds 0: with the
// internet); all applies it to every website.
func (s *Server) siteInterval(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var req struct {
		URL     string `json:"url"`
		Seconds int    `json:"seconds"`
		All     bool   `json:"all"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	targets := []string{req.URL}
	if req.All {
		targets, _ = s.core.Store.SiteURLs(monitor.KindUser)
	}
	for _, u := range targets {
		if err := s.core.SetSiteInterval(u, req.Seconds); err != nil {
			return nil, userErr(err.Error())
		}
	}
	label := view.WithInternet
	if req.Seconds > 0 {
		label = "every " + view.IntervalLabel(req.Seconds)
	}
	s.Changed()
	if req.All {
		return map[string]string{"message": "Every website is now checked " + label + "."}, nil
	}
	return map[string]string{"message": req.URL + " is now checked " + label + "."}, nil
}

// --- how much history is kept ------------------------------------------------------------------

func (s *Server) historyInfo(*http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	choice, n := view.KeepChoice(s.core.Settings().Keep())
	var labels []string
	for _, c := range view.KeepChoices {
		labels = append(labels, c.Label)
	}
	return map[string]any{"choice": choice, "n": n, "choices": labels, "size": view.HistorySizeText(s.core.Store.HistorySize())}, nil
}

func (s *Server) keepHistory(r *http.Request) (any, error) {
	var req struct {
		Choice int    `json:"choice"`
		N      string `json:"n"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	v, err := view.KeepValue(req.Choice, req.N)
	if err != nil {
		return nil, userErr(err.Error())
	}
	if err := s.core.SetKeepHistory(v, func(int, error) { s.Changed() }); err != nil {
		return nil, userErr(err.Error())
	}
	return map[string]string{"message": "imon keeps " + monitor.KeepLabel(v) + " of history; older days are deleted once a day."}, nil
}

// --- scheduled reports --------------------------------------------------------------------------

// scheduleChoices are the choices of the schedule dialog.
func scheduleChoices() map[string]any {
	var formats []map[string]any
	for _, f := range view.ScheduleFormats {
		formats = append(formats, map[string]any{"label": f.Label, "formats": f.Formats})
	}
	var lastUnits []map[string]any
	for _, u := range monitor.LastUnits {
		lastUnits = append(lastUnits, map[string]any{"label": u.Plural, "value": u.Suffix, "max": u.Max})
	}
	hints := map[string]string{}
	for _, p := range view.SchedulePeriods {
		if h := view.SchedulePeriodHint(p.Value); h != "" {
			hints[p.Value] = h
		}
	}
	return map[string]any{"periods": choicesJSON(view.SchedulePeriods), "hints": hints, "lastN": view.ScheduleLastN, "lastUnits": lastUnits,
		"everyUnits": choicesJSON(view.EveryUnitChoices), "minMinutes": service.MinEveryMinutes, "formats": formats,
		"tokens": view.ScheduleTokensText}
}

func choicesJSON(list []view.Choice) []map[string]string {
	out := []map[string]string{}
	for _, c := range list {
		out = append(out, map[string]string{"label": c.Label, "value": c.Value})
	}
	return out
}

// localInput shows an ISO time as the value of a datetime-local input
// ("2026-11-29T08:00", local time); "" when there is none.
func localInput(iso string) string {
	t, ok, err := monitor.ParseTimestamp(iso)
	if err != nil || !ok {
		return ""
	}
	return t.In(time.Local).Format("2006-01-02T15:04")
}

// scheduleForm is what the dialog shows of sc: the period choice, the
// number and unit of "Last ...", the dates of "From ... to ...", and how
// often it runs (schedules of version 3.1.0 are shown as "every").
func scheduleForm(sc monitor.Schedule, now time.Time) map[string]any {
	choice, n, unit := view.SchedulePeriodChoice(sc)
	sc = service.AsEvery(sc, now)
	since, until := sc.Since, sc.Until
	if since == "" {
		since = monitor.ISO(now.Add(-24 * time.Hour).Truncate(time.Hour))
	}
	return map[string]any{"period": view.SchedulePeriods[choice].Value, "n": n, "unit": monitor.LastUnits[unit].Suffix,
		"since": localInput(since), "until": localInput(until), "untilRun": sc.Period == view.PeriodCustom && sc.Until == "",
		"every": max(sc.Every, 1), "everyUnit": sc.EveryUnit, "start": localInput(sc.Start)}
}

// nextRuns tells the next runs of sc.
func nextRuns(sc monitor.Schedule, now time.Time) string {
	return view.NextScheduledText(service.NextRuns(sc, now, 3))
}

// defaultFolder is where scheduled files are saved unless the user chooses
// (on a Chromebook: "Linux files" in the Files app).
func defaultFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "imon reports"
	}
	return filepath.Join(home, "imon reports")
}

// newSchedule prepares a schedule of what is shown: ?what=report|details|
// incidents|checks, with the period and the filters of the window.
func (s *Server) newSchedule(r *http.Request) (any, error) {
	q := r.URL.Query()
	what := q.Get("what")
	key := ""
	switch what {
	case "checks":
		if sel, err := periodSelection(r, view.PeriodAll); err == nil {
			if p, since, _, err := sel.Resolve(); err == nil && since == "" {
				key = p
			}
		}
	case "incidents":
		key = "last-week"
	default:
		if p, since, _, err := period(r); err == nil && since == "" {
			key = p
		}
	}
	sc := view.NewSchedule(what, key, time.Now())
	if what != "incidents" { // a period from a date to another: the schedule makes the same one
		def := monitor.DefaultPeriod
		if what == "checks" {
			def = view.PeriodAll
		}
		if sel, err := periodSelection(r, def); err == nil && sel.Key == view.PeriodCustom {
			if _, since, until, err := sel.Resolve(); err == nil {
				sc.Period, sc.Since, sc.Until = view.PeriodCustom, since, until
			}
		}
	}
	switch what {
	case "details":
		sc.Category, sc.Kind, sc.Result = q.Get("cat"), q.Get("kind"), view.MapResultFilter(q.Get("result"), q.Get("kind"))
		sc.Name = view.DefaultScheduleName(sc)
	case "checks":
		sc.URL, sc.Result, sc.Error = q.Get("url"), view.JoinResults(view.RecentResults, view.SplitResults(q.Get("result"))), q.Get("error")
		sc.Name = view.DefaultScheduleName(sc)
	}
	e := s.core.Settings().Email
	sc.To, sc.Email = e.To, e.Configured()
	sc.Save, sc.Folder = !sc.Email, defaultFolder()
	return map[string]any{"schedule": sc, "what": view.ScheduleWhat(sc), "choices": scheduleChoices(),
		"form": scheduleForm(sc, time.Now()), "emailReady": e.Configured()}, nil
}

func (s *Server) schedules(*http.Request) (any, error) {
	var list []map[string]any
	now := time.Now()
	for _, sc := range s.core.Schedules() {
		item := map[string]any{"schedule": sc, "text": view.DescribeSchedule(sc), "what": view.ScheduleWhat(sc),
			"next": nextRuns(sc, now), "choices": scheduleChoices(), "form": scheduleForm(sc, now)}
		if sc.Paused {
			item["next"] = "paused"
		}
		if sc.LastRun != "" {
			item["last"] = view.LocalTime(sc.LastRun) + " - " + sc.LastResult
		}
		list = append(list, item)
	}
	if list == nil {
		list = []map[string]any{}
	}
	return map[string]any{"schedules": list, "emailReady": s.core.Settings().Email.Configured()}, nil
}

func (s *Server) saveSchedule(r *http.Request) (any, error) {
	var req struct {
		Schedule monitor.Schedule `json:"schedule"`
		To       string           `json:"to"`
		RunNow   bool             `json:"runNow"`
		Preview  bool             `json:"preview"` // only tell the next runs
		// local times of the form ("2026-11-29T08:00"): the first run, the
		// start and the end of a period "From ... to ..." ("" end: the time it runs)
		Start string `json:"start"`
		Since string `json:"since"`
		Until string `json:"until"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	sc := req.Schedule
	local := func(v, what string) (string, error) {
		if v == "" {
			return "", nil
		}
		t, err := time.ParseInLocation("2006-01-02T15:04", v, time.Local)
		if err != nil {
			return "", userErr("choose a valid date and time for " + what)
		}
		return monitor.ISO(t), nil
	}
	var err error
	if sc.Start, err = local(req.Start, "the first run"); err != nil {
		return nil, err
	}
	sc.Repeat = service.RepeatEvery
	sc.Since, sc.Until = "", ""
	if sc.Period == view.PeriodCustom {
		if sc.Since, err = local(req.Since, "the start of the period"); err != nil {
			return nil, err
		}
		if sc.Until, err = local(req.Until, "the end of the period"); err != nil {
			return nil, err
		}
	}
	if req.Preview {
		if sc.Start == "" {
			return map[string]string{"next": ""}, nil
		}
		return map[string]string{"next": nextRuns(sc, time.Now())}, nil
	}
	sc.To = mailer.ParseRecipients(req.To)
	sc.Folder = expandHome(strings.TrimSpace(sc.Folder))
	if sc.Email && !s.core.Settings().Email.Configured() {
		return nil, userErr("Email is not set up yet: open Menu > Email settings... first, or only save the files.")
	}
	if err := service.CheckSchedule(sc); err != nil {
		return nil, userErr(err.Error())
	}
	saved, err := s.core.SaveSchedule(sc)
	if err != nil {
		return nil, err
	}
	next := nextRuns(saved, time.Now())
	msg := fmt.Sprintf("Scheduled %q: next %s.", saved.Name, next)
	if req.RunNow {
		s.core.RunScheduleNow(saved.ID, func(string, error) { s.Changed() }) //nolint:errcheck // just saved
		msg = fmt.Sprintf("Making %q now (then next %s)...", saved.Name, next)
	}
	return map[string]string{"message": msg, "id": saved.ID}, nil
}

// expandHome turns "~/x" into the home folder.
func expandHome(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return p
}

func (s *Server) scheduleAction(r *http.Request) (any, error) {
	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"` // run, pause, resume, delete
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	var err error
	msg := ""
	switch req.Action {
	case "run":
		err = s.core.RunScheduleNow(req.ID, func(string, error) { s.Changed() })
		msg = "Making it now: the result appears in the list (and in the status line)."
	case "pause", "resume":
		err = s.core.PauseSchedule(req.ID, req.Action == "pause")
		msg = "Paused."
		if req.Action == "resume" {
			msg = "Resumed."
		}
	case "delete":
		err, msg = s.core.DeleteSchedule(req.ID), "Deleted."
	default:
		return nil, userErr("unknown action")
	}
	if err != nil {
		return nil, userErr(err.Error())
	}
	return map[string]string{"message": msg}, nil
}
