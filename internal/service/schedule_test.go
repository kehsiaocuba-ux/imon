package service

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/oauth/oauthtest"
)

func TestScheduleTimes(t *testing.T) {
	loc := time.Local
	now := time.Date(2026, 11, 26, 9, 30, 0, 0, loc) // a Thursday
	cases := []struct {
		sc         monitor.Schedule
		last, next string
	}{
		{monitor.Schedule{Repeat: RepeatDaily, Hour: 8}, "2026-11-26 08:00", "2026-11-27 08:00"},
		{monitor.Schedule{Repeat: RepeatDaily, Hour: 10}, "2026-11-25 10:00", "2026-11-26 10:00"},
		{monitor.Schedule{Repeat: RepeatHourly, Minute: 15}, "2026-11-26 09:15", "2026-11-26 10:15"},
		{monitor.Schedule{Repeat: RepeatHourly, Minute: 45}, "2026-11-26 08:45", "2026-11-26 09:45"},
		{monitor.Schedule{Repeat: RepeatWeekly, Weekday: 1, Hour: 8}, "2026-11-23 08:00", "2026-11-30 08:00"},
		{monitor.Schedule{Repeat: RepeatWeekly, Weekday: 4, Hour: 9, Minute: 30}, "2026-11-26 09:30", "2026-12-03 09:30"},
		{monitor.Schedule{Repeat: RepeatMonthly, Day: 1, Hour: 7}, "2026-11-01 07:00", "2026-12-01 07:00"},
		{monitor.Schedule{Repeat: RepeatMonthly, Day: 28, Hour: 7}, "2026-10-28 07:00", "2026-11-28 07:00"},
	}
	for _, c := range cases {
		if got := LastDue(c.sc, now).Format("2006-01-02 15:04"); got != c.last {
			t.Fatalf("%+v: last %s, want %s", c.sc, got, c.last)
		}
		if got := NextDue(c.sc, now).Format("2006-01-02 15:04"); got != c.next {
			t.Fatalf("%+v: next %s, want %s", c.sc, got, c.next)
		}
	}
}

func TestEveryScheduleTimes(t *testing.T) {
	loc := time.Local
	now := time.Date(2026, 11, 26, 9, 30, 0, 0, loc) // a Thursday
	start := func(y int, m time.Month, d, h, min int) string {
		return monitor.ISO(time.Date(y, m, d, h, min, 0, 0, loc))
	}
	f := func(t time.Time) string { return t.Format("2006-01-02 15:04") }
	cases := []struct {
		every      int
		unit       string
		start      string
		last, next string
	}{
		{4, EveryHours, start(2026, 11, 20, 8, 0), "2026-11-26 08:00", "2026-11-26 12:00"},
		{4, EveryHours, start(2026, 11, 26, 9, 30), "2026-11-26 09:30", "2026-11-26 13:30"},
		{15, EveryMinutes, start(2026, 11, 1, 0, 5), "2026-11-26 09:20", "2026-11-26 09:35"},
		{1, EveryDays, start(2026, 11, 1, 8, 0), "2026-11-26 08:00", "2026-11-27 08:00"},
		{3, EveryDays, start(2026, 11, 1, 8, 0), "2026-11-25 08:00", "2026-11-28 08:00"},
		{2, EveryWeeks, start(2026, 11, 2, 7, 0), "2026-11-16 07:00", "2026-11-30 07:00"},  // Mondays
		{1, EveryMonths, start(2026, 1, 31, 7, 0), "2026-10-31 07:00", "2026-11-30 07:00"}, // the last day of shorter months
		{3, EveryMonths, start(2025, 12, 15, 7, 0), "2026-09-15 07:00", "2026-12-15 07:00"},
		{1, EveryDays, start(2026, 12, 1, 8, 0), "0001-01-01 00:00", "2026-12-01 08:00"}, // not started yet
	}
	for _, c := range cases {
		sc := monitor.Schedule{Repeat: RepeatEvery, Every: c.every, EveryUnit: c.unit, Start: c.start}
		last := LastDue(sc, now)
		if got := f(last); last.IsZero() && c.last != "0001-01-01 00:00" || !last.IsZero() && got != c.last {
			t.Fatalf("%+v: last %s, want %s", c, got, c.last)
		}
		if got := f(NextDue(sc, now)); got != c.next {
			t.Fatalf("%+v: next %s, want %s", c, got, c.next)
		}
	}
	sc := monitor.Schedule{Repeat: RepeatEvery, Every: 4, EveryUnit: EveryHours, Start: start(2026, 11, 26, 0, 0)}
	var got []string
	for _, r := range NextRuns(sc, now, 4) {
		got = append(got, r.Format("15:04"))
	}
	if strings.Join(got, " ") != "12:00 16:00 20:00 00:00" {
		t.Fatal(got)
	}
	// a schedule of version 3.1.0 edited as "every": the same runs
	old := monitor.Schedule{Repeat: RepeatWeekly, Weekday: 1, Hour: 8}
	if e := AsEvery(old, now); e.Repeat != RepeatEvery || e.EveryUnit != EveryWeeks || f(NextDue(e, now)) != "2026-11-30 08:00" ||
		f(NextDue(e, time.Date(2026, 11, 30, 8, 1, 0, 0, loc))) != "2026-12-07 08:00" {
		t.Fatalf("%+v", e)
	}
}

func TestCheckScheduleAndNames(t *testing.T) {
	ok := monitor.Schedule{What: "report", Period: "yesterday", Repeat: RepeatDaily, Formats: []string{"pdf"}, Save: true, Folder: "x", FileName: "y"}
	if err := CheckSchedule(ok); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*monitor.Schedule){
		func(s *monitor.Schedule) { s.What = "bogus" },
		func(s *monitor.Schedule) { s.Period = "bogus" },
		func(s *monitor.Schedule) { s.Formats = nil },
		func(s *monitor.Schedule) { s.Save = false },
		func(s *monitor.Schedule) { s.Email, s.To = true, []string{"nobody"} },
		func(s *monitor.Schedule) { s.Folder = "" },
		func(s *monitor.Schedule) { s.Hour = 24 },
		func(s *monitor.Schedule) { s.What, s.Category = "details", "" },
		func(s *monitor.Schedule) {
			s.Repeat, s.Every, s.EveryUnit, s.Start = RepeatEvery, 2, EveryMinutes, "2026-11-26T08:00:00Z"
		},
		func(s *monitor.Schedule) {
			s.Repeat, s.Every, s.EveryUnit, s.Start = RepeatEvery, 0, EveryHours, "2026-11-26T08:00:00Z"
		},
		func(s *monitor.Schedule) {
			s.Repeat, s.Every, s.EveryUnit, s.Start = RepeatEvery, 4, "fortnights", "2026-11-26T08:00:00Z"
		},
		func(s *monitor.Schedule) { s.Repeat, s.Every, s.EveryUnit, s.Start = RepeatEvery, 4, EveryHours, "" },
		func(s *monitor.Schedule) { s.Period, s.Since = "custom", "" },
		func(s *monitor.Schedule) {
			s.Period, s.Since, s.Until = "custom", "2026-11-26T08:00:00Z", "2026-11-25T08:00:00Z"
		},
	} {
		sc := ok
		change(&sc)
		if CheckSchedule(sc) == nil {
			t.Fatalf("accepted %+v", sc)
		}
	}
	for _, fine := range []func(*monitor.Schedule){
		func(s *monitor.Schedule) {
			s.Repeat, s.Every, s.EveryUnit, s.Start = RepeatEvery, 5, EveryMinutes, "2026-11-26T08:00:00Z"
		},
		func(s *monitor.Schedule) {
			s.Repeat, s.Every, s.EveryUnit, s.Start = RepeatEvery, 4, EveryHours, "2026-11-26T08:00:00Z"
		},
		func(s *monitor.Schedule) { s.Period = "last-3d" },
		func(s *monitor.Schedule) { s.Period = "last-90min" },
		func(s *monitor.Schedule) { s.Period, s.Since = "custom", "2026-11-01T00:00:00Z" },
		func(s *monitor.Schedule) {
			s.Period, s.Since, s.Until = "custom", "2026-11-01T00:00:00Z", "2026-11-08T00:00:00Z"
		},
	} {
		sc := ok
		fine(&sc)
		if err := CheckSchedule(sc); err != nil {
			t.Fatalf("%+v: %v", sc, err)
		}
	}
	start := "2026-11-26T23:00:00+00:00"
	out := &scheduleOutput{window: monitor.Window{Label: "Yesterday", Start: &start, End: "2026-11-27T23:00:00+00:00"}, what: "checks of https://a.example/x",
		slug: "checks-a.example_x"}
	now := time.Date(2026, 11, 28, 8, 5, 0, 0, time.Local)
	sc := monitor.Schedule{Name: "Daily"}
	subject := Expand(DefaultSubject, sc, out, now, false)
	if !strings.HasPrefix(subject, "imon checks of https://a.example/x: Yesterday (") {
		t.Fatal(subject)
	}
	name := Expand("{name} {what} {from} {to} {date} {time} a:b*c?", sc, out, now, true)
	if strings.ContainsAny(name, `:*?/\"<>|`) || !strings.Contains(name, "checks-a.example_x") || !strings.Contains(name, "2026-11-28 08.05") {
		t.Fatal(name)
	}
}

func TestSchedulesRun(t *testing.T) {
	oauthtest.Start(t, "google", "me@gmail.com")
	api := &gmailAPI{}
	ts := httptest.NewServer(api)
	defer ts.Close()
	defer func(old string) { mailer.GmailSendURL = old }(mailer.GmailSendURL)
	mailer.GmailSendURL = ts.URL
	dir := t.TempDir()
	c := New(dir)
	if err := c.Open(false); err != nil {
		t.Fatal(err)
	}
	defer c.Shutdown(monitor.StopClosed)
	c.Store.AddSite("http://site.example", monitor.KindUser)
	refs, _ := c.Store.SiteURLs(monitor.KindReference)
	now := time.Now()
	for i, ok := range []bool{true, false, true} {
		at := monitor.ISO(now.Add(time.Duration(i-10) * time.Minute))
		r := monitor.Result{URL: "http://site.example", Status: 200, Available: ok, CheckedAt: at}
		if !ok {
			r.Status, r.Error = 503, "HTTP 503"
		}
		c.Store.Record([]monitor.Result{{URL: refs[0], Status: 200, Available: true, CheckedAt: at}, r}, fmt.Sprintf("c%d", i))
	}
	p, _ := oauth.Lookup("google")
	tok, _ := oauth.SignIn(t.Context(), p, oauthtest.Browser)
	e, _ := BuildEmail(c.Settings().Email, EmailForm{Mode: ModeSignIn, Preset: "gmail", Account: tok.Email, Refresh: tok.RefreshToken})
	c.UpdateSettings(func(s *monitor.Settings) { s.Email = e })

	folder := filepath.Join(t.TempDir(), "reports")
	saved, err := c.SaveSchedule(monitor.Schedule{Name: "Hourly checks", What: "checks", Period: "last-24h", Result: "fail",
		Formats: []string{"pdf", "csv"}, Repeat: RepeatHourly, Save: true, Folder: folder, FileName: "fails {date}",
		Email: true, To: []string{"boss@example.com"}, Subject: "Failures: {period}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveSchedule(monitor.Schedule{Name: "Report", What: "report", Period: "today", Formats: []string{"csv"},
		Repeat: RepeatDaily, Save: true, Folder: folder, FileName: "report", Overwrite: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveSchedule(monitor.Schedule{Name: "Row", What: "details", Category: "internet", Kind: "internet", Period: "today",
		Formats: []string{"pdf"}, Repeat: RepeatWeekly, Save: true, Folder: folder, FileName: "internet"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveSchedule(monitor.Schedule{Name: "Incidents", What: "incidents", Period: "all", Formats: []string{"pdf", "csv"},
		Repeat: RepeatMonthly, Day: 1, Save: true, Folder: folder, FileName: "incidents"}); err != nil {
		t.Fatal(err)
	}
	every, err := c.SaveSchedule(monitor.Schedule{Name: "Every 4 hours", What: "report", Period: "last-3d", Formats: []string{"csv"},
		Repeat: RepeatEvery, Every: 4, EveryUnit: EveryHours, Start: monitor.ISO(time.Now().Add(-210 * time.Minute)), Save: true, Folder: folder,
		FileName: "every4h {period}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveSchedule(monitor.Schedule{Name: "Custom", What: "checks", Period: "custom", Since: monitor.ISO(now.Add(-time.Hour)),
		Result: "fail,not-monitored", Formats: []string{"csv"}, Repeat: RepeatEvery, Every: 1, EveryUnit: EveryDays,
		Start: monitor.ISO(time.Now().Add(time.Hour)), Save: true, Folder: folder, FileName: "custom {period}"}); err != nil {
		t.Fatal(err)
	}
	// nothing is due just after saving
	c.RunDueSchedules(time.Now())
	if files, _ := filepath.Glob(filepath.Join(folder, "*")); len(files) != 0 {
		t.Fatal("ran at once", files)
	}
	// an hour later the hourly one runs (twice: the second file gets another name)
	for _, later := range []time.Duration{time.Hour, 2 * time.Hour} {
		c.RunDueSchedules(time.Now().Add(later))
	}
	if m, _ := filepath.Glob(filepath.Join(folder, "every4h Last 3 days*.csv")); len(m) != 1 { // runs at -3h30, +30m (made at +1h), +4h30
		t.Fatal("every 4 hours", m)
	}
	if m, _ := filepath.Glob(filepath.Join(folder, "custom *")); len(m) != 1 || !strings.Contains(m[0], " to ") { // at +1h and +2h: once a day
		t.Fatal("custom", m)
	}
	c.DeleteSchedule(every.ID)
	for _, sc := range c.Schedules() {
		if sc.Name == "Custom" {
			c.DeleteSchedule(sc.ID)
		}
	}
	files, _ := filepath.Glob(filepath.Join(folder, "fails*"))
	sort.Strings(files)
	first := filepath.Join(folder, "fails "+time.Now().Add(time.Hour).Format("2006-01-02")+".csv")
	if len(files) != 4 || !contains(files, first) {
		t.Fatal(files, first)
	}
	if len(api.mails) != 2 || !strings.Contains(api.mails[0], "Subject: Failures: Last 24 hours") ||
		!strings.Contains(api.mails[0], "To: <boss@example.com>") || !strings.Contains(api.mails[0], "application/pdf") {
		t.Fatalf("%d %.400s", len(api.mails), api.mails)
	}
	// run now: every kind of report
	for _, sc := range c.Schedules() {
		done := make(chan string, 1)
		if err := c.RunScheduleNow(sc.ID, func(res string, err error) {
			if err != nil {
				res = "ERROR " + err.Error()
			}
			done <- res
		}); err != nil {
			t.Fatal(err)
		}
		if res := <-done; strings.HasPrefix(res, "ERROR") || !strings.Contains(res, "saved") {
			t.Fatal(sc.Name, res)
		}
	}
	for _, name := range []string{"report.csv", "internet.pdf", "incidents.pdf", "incidents.csv"} {
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			t.Fatal(name, err)
		}
	}
	// overwrite: the report keeps its name
	c.RunScheduleNow(c.Schedules()[1].ID, nil)
	time.Sleep(300 * time.Millisecond)
	if m, _ := filepath.Glob(filepath.Join(folder, "report*")); len(m) != 1 {
		t.Fatal("overwrite", m)
	}
	// the last result is kept; pause, delete
	for _, sc := range c.Schedules() {
		if sc.ID == saved.ID && (sc.LastRun == "" || !strings.Contains(sc.LastResult, "emailed to boss@example.com")) {
			t.Fatalf("%+v", sc)
		}
	}
	c.PauseSchedule(saved.ID, true)
	n := len(api.mails)
	c.RunDueSchedules(time.Now().Add(5 * time.Hour))
	if len(api.mails) != n {
		t.Fatal("a paused schedule ran")
	}
	c.DeleteSchedule(saved.ID)
	if len(c.Schedules()) != 3 {
		t.Fatal(len(c.Schedules()))
	}
	// reloaded from settings.json
	if s, _ := monitor.LoadSettings(dir); len(s.Schedules) != 3 || s.Schedules[0].Name != "Report" {
		t.Fatalf("%+v", s.Schedules)
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
