package view

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

func at(minutes int) string {
	return monitor.ISO(time.Date(2024, 3, 10, 12, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute))
}

func res(u string, ok bool, checkedAt string) monitor.Result {
	r := monitor.Result{URL: u, Status: 200, LatencyMS: 10, Available: ok, CheckedAt: checkedAt}
	if !ok {
		r.Status, r.LatencyMS, r.Error = 0, 0, "ConnectionError"
	}
	return r
}

func seeded(t *testing.T) *monitor.Store {
	s, err := monitor.OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	s.AddSite("http://ref", monitor.KindReference)
	s.AddSite("http://site", monitor.KindUser)
	s.AddSite("http://new", monitor.KindUser) // never checked
	for i, ok := range []bool{true, false, true, false} {
		if err := s.Record([]monitor.Result{res("http://ref", true, at(i)), res("http://site", ok, at(i))}, fmt.Sprintf("c%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestSiteRowsAndBanner(t *testing.T) {
	s := seeded(t)
	rep, _ := monitor.BuildReport(s, "", "", nil)
	sites, _ := s.Sites("")
	rows, urls := SiteRows(rep, sites, monitor.KindUser)
	// same second: ordered by address (http://new before http://site)
	if len(rows) != 2 || urls[0] != "http://new" || urls[1] != "http://site" {
		t.Fatal(urls)
	}
	rows[0], rows[1] = rows[1], rows[0]
	if len(rows[0]) != len(WebsiteColumns) || len(rows[1]) != len(WebsiteColumns) {
		t.Fatal("row width must match the columns", len(rows[0]), len(rows[1]))
	}
	if rows[0][0].Text != "DOWN" || rows[0][0].Tone != ToneBad || rows[0][2].Text != "50.00%" || rows[0][7].Text != "ConnectionError" {
		t.Fatalf("%+v", rows[0])
	}
	if rows[1][0].Text != "WAITING" || !strings.Contains(rows[1][len(rows[1])-3].Text, "waiting") || rows[1][len(rows[1])-1].Text != WithInternet {
		t.Fatalf("%+v", rows[1])
	}
	refRows, refURLs := SiteRows(rep, sites, monitor.KindReference)
	if len(refRows) != 1 || refURLs[0] != "http://ref" || len(refRows[0]) != len(ReferenceColumns) || refRows[0][0].Text != "UP" {
		t.Fatalf("%+v", refRows)
	}
	b := InternetBanner(rep, sites)
	if b.Title != "Internet is UP" || b.Tone != ToneGood || !strings.Contains(b.Detail, "1 of 1 reference sites reachable") ||
		!strings.Contains(b.Detail, "100.00% of 4 checks") {
		t.Fatalf("%+v", b)
	}
	empty, _ := monitor.OpenStore(":memory:")
	empty.EnsureReferenceSites(nil)
	rep, _ = monitor.BuildReport(empty, "", "", nil)
	sites, _ = empty.Sites("")
	if b := InternetBanner(rep, sites); !strings.HasPrefix(b.Title, "Checking") || b.Tone != ToneMuted {
		t.Fatalf("%+v", b)
	}
}

func TestIncidentAndRecentRows(t *testing.T) {
	s := seeded(t)
	rep, _ := monitor.BuildReport(s, "", "", nil)
	inc := IncidentRows(rep)
	if len(inc) != 2 || inc[0][5].Text != "ongoing" || inc[1][5].Text != "resolved" || inc[0][2].Text != "-" {
		t.Fatalf("%+v", inc) // newest first
	}
	entries, total, _ := s.Recent(monitor.Query{}, 3, 0)
	recent := RecentRows(entries)
	if len(recent) != 3 || total < 3 || recent[0][1].Text == "" || recent[0][0].Text < recent[2][0].Text {
		t.Fatalf("%+v", recent)
	}
	fails, _, _ := s.Recent(monitor.Query{Result: "fail"}, 1, 0)
	if r := RecentRows(fails); len(r) != 1 || r[0][1].Text != "http://site" || r[0][2].Text != "FAIL" || r[0][3].Text != "-" {
		t.Fatalf("%+v", r)
	}
}

func TestReportAndDetailRows(t *testing.T) {
	s := seeded(t)
	a, err := monitor.BuildAvailability(s, "all", "", "", nil, time.Date(2024, 3, 10, 12, 4, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	rows, cats := ReportRows(a)
	if len(rows) != 4 || cats[0] != (ReportCategory{"internet", "internet"}) || cats[1] != (ReportCategory{"http://ref", monitor.KindReference}) ||
		cats[2].Key != "http://new" || cats[3] != (ReportCategory{"http://site", monitor.KindUser}) {
		t.Fatal(cats)
	}
	if rows[2][1].Text != "no measures yet" || rows[3][1].Tone != ToneBad || rows[0][1].Text != "100.00%" {
		t.Fatalf("%+v", rows)
	}
	sum := ReportSummary(a)
	if !strings.Contains(sum, "without incidents") || strings.Count(sum, "\r\n") != 4 ||
		!strings.HasPrefix(sum, "Internet checks: UP 100.00% · DOWN 0.00% · INCONCLUSIVE 0.00% of 4 checks due\r\n") ||
		!strings.Contains(sum, "Website checks: OK 50.00% · FAIL 50.00% · INCONCLUSIVE 0.00% of 4 checks due\r\n") {
		t.Fatal(sum)
	}
	d, _ := monitor.BuildDetails(s, "internet", "all", "", "", 0, 0, "", time.Time{})
	if cols := DetailColumns(d); len(cols) != 5 || cols[3].Title != "ref" || cols[4].Title != "Note" {
		t.Fatal(cols)
	}
	if dr := DetailRows(d); len(dr) != 4 || dr[0][3].Text != "OK 10 ms" || len(dr[0]) != 5 {
		t.Fatalf("%+v", dr)
	}
	labels, values := ResultFilters(d)
	if len(labels) != 3 || values[1] != "down" || values[2] != monitor.ResultNotMonitored || labels[2] != "NOT MONITORED" {
		t.Fatal(labels, values)
	}
	d, _ = monitor.BuildDetails(s, "http://site", "all", "", "", 0, 0, "fail", time.Time{})
	if dr := DetailRows(d); len(dr) != 2 || dr[0][1].Text != "FAIL" || dr[0][5].Text != "UP" || len(dr[0]) != len(DetailColumns(d)) {
		t.Fatalf("%+v", dr)
	}
	d, _ = monitor.BuildDetails(s, "http://ref", "all", "", "", 0, 0, "", time.Time{})
	if labels, _ := ResultFilters(d); len(labels) != 4 || labels[3] != "NOT MONITORED" {
		t.Fatal("reference sites have inconclusive and not monitored filters too", labels)
	}
}

func TestHelpers(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -4500: "-4,500"} {
		if got := Thousands(n); got != want {
			t.Fatal(n, got)
		}
	}
	kinds := map[string]string{"http://ref": monitor.KindReference, "http://site": monitor.KindUser}
	msg := CheckMessage([]monitor.Result{res("http://ref", false, at(0)), res("http://site", false, at(0))}, kinds)
	if !strings.Contains(msg, "0 up, 2 down") || !strings.Contains(msg, "inconclusive") {
		t.Fatal(msg)
	}
	msg = CheckMessage([]monitor.Result{res("http://ref", true, at(0)), res("http://site", false, at(0))}, kinds)
	if !strings.Contains(msg, "(http://site)") {
		t.Fatal(msg)
	}
	if CheckMessage(nil, kinds) == "" || IntervalLabel(300) != "5 minutes" || IntervalLabel(45) != "45 seconds" {
		t.Fatal("labels")
	}
	if LocalTime("garbage") != "garbage" || SpeedText(nil) == "" {
		t.Fatal("fallbacks")
	}
}

func TestMapResultFilter(t *testing.T) {
	cases := []struct{ from, to, want string }{
		{"fail", "internet", "down"}, {"ok", "internet", "up"}, {"inconclusive", "internet", ""},
		{"down", monitor.KindUser, "fail"}, {"up", monitor.KindReference, "ok"}, {"inconclusive", monitor.KindReference, "inconclusive"},
		{"inconclusive", monitor.KindUser, "inconclusive"}, {"fail", monitor.KindUser, "fail"}, {"", "internet", ""},
		{"fail,inconclusive", "internet", "down"}, {"inconclusive,fail", monitor.KindUser, "fail,inconclusive"},
		{"not-monitored,ok", "internet", "up,not-monitored"}, {"up,down,not-monitored", monitor.KindUser, "ok,fail,not-monitored"},
		{"ok,fail,inconclusive,not-monitored", monitor.KindUser, ""}, {"up,down,not-monitored", "internet", ""}, {"bogus", monitor.KindUser, ""},
	}
	for _, c := range cases {
		if got := MapResultFilter(c.from, c.to); got != c.want {
			t.Fatalf("%s -> %s: %q, want %q", c.from, c.to, got, c.want)
		}
	}
}

func TestPeriodSelection(t *testing.T) {
	if p, _, _, err := (PeriodSelection{Key: PeriodLastHours, N: 6}).Resolve(); err != nil || p != "last-6h" {
		t.Fatal(p, err)
	}
	if _, _, _, err := (PeriodSelection{Key: PeriodLastHours, N: 0}).Resolve(); err == nil {
		t.Fatal("0 hours accepted")
	}
	from := time.Date(2024, 3, 1, 8, 0, 0, 0, time.UTC)
	p, since, until, err := (PeriodSelection{Key: PeriodCustom, From: from, To: from.Add(26 * time.Hour)}).Resolve()
	if err != nil || p != "" || since != "2024-03-01T08:00:00+00:00" || until != "2024-03-02T10:00:00+00:00" {
		t.Fatal(p, since, until, err)
	}
	if _, _, _, err := (PeriodSelection{Key: PeriodCustom, From: from, To: from}).Resolve(); err == nil {
		t.Fatal("empty period accepted")
	}
	for _, rp := range ReportPeriods {
		sel := PeriodSelection{Key: rp.Key, N: 3, From: from, To: from.Add(time.Hour)}
		period, since, until, err := sel.Resolve()
		if err != nil {
			t.Fatal(rp.Key, err)
		}
		if _, err := monitor.ResolvePeriod(period, since, until, time.Time{}); err != nil {
			t.Fatal(rp.Key, err)
		}
	}
}

func TestPaging(t *testing.T) {
	if p, pages, from, to := Page(213, 1, 25); p != 1 || pages != 9 || from != 25 || to != 50 {
		t.Fatal(p, pages, from, to)
	}
	if p, _, from, to := Page(213, 99, 25); p != 8 || from != 200 || to != 213 {
		t.Fatal("past the end must show the last page", p, from, to)
	}
	if p, pages, from, to := Page(0, 3, 50); p != 0 || pages != 1 || from != 0 || to != 0 {
		t.Fatal(p, pages, from, to)
	}
	if got := PageText(213, 1, 25); got != "Page 2 of 9  ·  rows 26-50 of 213" {
		t.Fatal(got)
	}
	if PageText(0, 0, 25) != "No rows" {
		t.Fatal(PageText(0, 0, 25))
	}
}

func TestBlockedNotes(t *testing.T) {
	s, _ := monitor.OpenStore(":memory:")
	s.AddSite("http://ref", monitor.KindReference)
	s.AddSite("http://guarded", monitor.KindUser)
	s.Record([]monitor.Result{res("http://ref", true, at(0)),
		{URL: "http://guarded", Status: 403, LatencyMS: 20, Available: true, CheckedAt: at(0)}}, "c0")
	rep, _ := monitor.BuildReport(s, "", "", nil)
	sites, _ := s.Sites("")
	rows, _ := SiteRows(rep, sites, monitor.KindUser)
	if rows[0][0].Text != "UP" || !strings.Contains(rows[0][7].Text, "blocks bots") || rows[0][7].Tone != ToneWarn {
		t.Fatalf("%+v", rows[0])
	}
	recent, _, _ := s.Recent(monitor.Query{}, 0, 0)
	if r := RecentRows(recent); r[0][2].Text != "OK" || r[0][5].Text != BlockedNote {
		t.Fatalf("%+v", r[0])
	}
	d, _ := monitor.BuildDetails(s, "http://guarded", "all", "", "", 0, 0, "", time.Time{})
	if r := DetailRows(d); r[0][1].Text != "OK" || r[0][4].Text != BlockedNote {
		t.Fatalf("%+v", r[0])
	}
}

func TestReportEmailText(t *testing.T) {
	s := seeded(t)
	a, _ := monitor.BuildAvailability(s, "all", "", "", nil, time.Date(2024, 3, 10, 12, 4, 0, 0, time.UTC))
	text := ReportEmailText(a)
	for _, want := range []string{"imon report - All time", "Period: the first check to 2024-03-10 ", "Your websites:", "- Internet: 100.00% without incidents",
		"- reference site http://ref:", "- http://site: ", "- http://new: no checks recorded"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
	empty, _ := monitor.BuildAvailability(s, "", "2020-01-01T00:00:00Z", "2020-01-02T00:00:00Z", nil, time.Time{})
	if text := ReportEmailText(empty); !strings.Contains(text, "No checks were recorded in this period") {
		t.Fatal(text)
	}
}

func TestRecentFilterAndGaps(t *testing.T) {
	s := seeded(t)
	// imon was closed for 30 minutes after the checks
	if err := s.AddGap(time.Date(2024, 3, 10, 12, 10, 0, 0, time.UTC), time.Date(2024, 3, 10, 12, 40, 0, 0, time.UTC), monitor.ReasonClosed); err != nil {
		t.Fatal(err)
	}
	nowT := time.Date(2024, 3, 10, 13, 0, 0, 0, time.UTC)
	f := RecentFilter{Period: PeriodSelection{Key: PeriodLastDays, N: 3}}
	q, w, err := f.Query(nowT)
	if err != nil || q.Since != "2024-03-07T13:00:00+00:00" || q.Until != "" || w.Label != "Last 3 days" {
		t.Fatal(q, w, err)
	}
	entries, total, _ := s.Recent(q, 0, 0)
	rows := RecentRows(entries)
	if total != 9 || rows[0][2].Text != "NOT MONITORED" || rows[0][1].Text != AllSites || !strings.Contains(rows[0][5].Text, "imon was closed - until ") {
		t.Fatalf("%d %+v", total, rows[0])
	}
	f = RecentFilter{Period: PeriodSelection{Key: PeriodAll}, URL: "http://site", Result: "fail", Error: "ConnectionError"}
	q, w, _ = f.Query(nowT)
	if entries, total, _ = s.Recent(q, 0, 0); total != 2 || entries[0].Check.URL != "http://site" {
		t.Fatal(total, entries)
	}
	if d := f.Describe(w); d != `All time, http://site, only FAIL, error "ConnectionError"` {
		t.Fatal(d)
	}
	f = RecentFilter{Period: PeriodSelection{Key: PeriodAll}, Result: monitor.ResultNotMonitored}
	q, _, _ = f.Query(nowT)
	if entries, total, _ = s.Recent(q, 0, 0); total != 1 || entries[0].Gap == nil {
		t.Fatal(total, entries)
	}
	// inconclusive: only checks made (no periods not monitored); several results at once
	f = RecentFilter{Period: PeriodSelection{Key: PeriodAll}, Result: "inconclusive"}
	q, _, _ = f.Query(nowT)
	if got, n, _ := s.Recent(q, 0, 0); len(got) != n || func() bool {
		for _, e := range got {
			if e.Gap != nil {
				return true
			}
		}
		return false
	}() {
		t.Fatal("inconclusive lists the periods not monitored", n)
	}
	all, _, _ := s.Recent(monitor.Query{}, 0, 0)
	f = RecentFilter{Period: PeriodSelection{Key: PeriodAll}, Result: "ok,fail,inconclusive,not-monitored"}
	q, w, _ = f.Query(nowT)
	if _, n, _ := s.Recent(q, 0, 0); n != len(all) {
		t.Fatal("every result ticked", n, len(all))
	}
	if d := f.Describe(w); d != "All time, all addresses, only OK, FAIL, INCONCLUSIVE or NOT MONITORED" {
		t.Fatal(d)
	}
	f.Result = "fail,not-monitored"
	q, _, _ = f.Query(nowT)
	if got, n, _ := s.Recent(q, 0, 0); n != 3 || got[0].Gap == nil || got[1].Check == nil || got[1].Check.Available {
		t.Fatal(n, got)
	}
	if JoinResults(RecentResults, []string{"not-monitored", "fail"}) != "fail,not-monitored" || JoinResults(RecentResults, []string{"ok", "fail", "inconclusive", "not-monitored"}) != "" ||
		ResultsLabel(RecentResults, "fail,not-monitored") != "FAIL, NOT MONITORED" || ResultsLabel(RecentResults, "") != AllResults ||
		!ValidRecentResult("fail,inconclusive") || ValidRecentResult("fail,up") {
		t.Fatal("result helpers")
	}
	f = RecentFilter{Period: PeriodSelection{Key: PeriodAll}, Result: monitor.ResultNotMonitored}
	q, _, _ = f.Query(nowT)
	entries, total, _ = s.Recent(q, 0, 0)
	text := ChecksEmailText(entries, total, "note")
	if !strings.Contains(text, "1 period(s) NOT MONITORED") || !strings.Contains(text, "NOT MONITORED until") {
		t.Fatal(text)
	}
	if _, _, err := (RecentFilter{Period: PeriodSelection{Key: PeriodLastMonths, N: 0}}).Query(nowT); err == nil {
		t.Fatal("0 months accepted")
	}
	// reports tell the time not monitored and why
	a, _ := monitor.BuildAvailability(s, "all", "", "", nil, nowT)
	if nm := NotMonitoredText(a); !strings.Contains(nm, "30m") || !strings.Contains(nm, "imon was closed") ||
		!strings.Contains(ReportSummary(a), nm) {
		t.Fatal(nm, ReportSummary(a))
	}
}

func TestParseInterval(t *testing.T) {
	cases := []struct {
		text      string
		unit, min int
		want      int
		ok        bool
	}{
		{"5", 1, 10, 300, true}, {" 30 ", 0, 10, 30, true}, {"2", 2, 10, 7200, true}, {"9", 0, 10, 0, false},
		{"15", 0, 20, 0, false}, {"abc", 0, 10, 0, false}, {"0", 1, 10, 0, false}, {"25", 2, 10, 0, false}, {"24", 2, 10, 86400, true},
	}
	for _, c := range cases {
		got, err := ParseInterval(c.text, c.unit, c.min)
		if (err == nil) != c.ok || got != c.want {
			t.Fatalf("%+v: %d %v", c, got, err)
		}
	}
	if n, u := SplitInterval(300); n != 5 || IntervalUnits[u].Name != "minutes" {
		t.Fatal(n, u)
	}
	if IntervalLabel(3600) != "1 hour" || IntervalLabel(90) != "90 seconds" {
		t.Fatal(IntervalLabel(3600), IntervalLabel(90))
	}
}

func TestMissedChecksShown(t *testing.T) {
	s, _ := monitor.OpenStore(":memory:")
	s.AddSite("http://ref", monitor.KindReference)
	s.AddSite("http://site", monitor.KindUser)
	start := time.Now().UTC().Add(-40 * time.Minute).Truncate(time.Minute)
	s.StartAudit(start, 5*time.Minute, time.Time{})
	for _, m := range []int{0, 5, 10, 30, 35} { // imon closed after :10, back at :30
		at := monitor.ISO(start.Add(time.Duration(m) * time.Minute))
		s.Record([]monitor.Result{res("http://ref", true, at), res("http://site", true, at)}, fmt.Sprintf("c%d", m))
		if m == 10 {
			s.RecordStop(start.Add(11*time.Minute), monitor.StopClosed)
		}
	}
	s.AddGap(start.Add(11*time.Minute), start.Add(30*time.Minute), monitor.ReasonClosed)
	d, _ := monitor.BuildDetails(s, "internet", "", monitor.ISO(start), "", 0, 0, "", time.Time{})
	rows := DetailRows(d)
	if len(rows) != 8 || rows[2][1].Text != "NOT MONITORED" || rows[2][1].Tone != ToneWarn || rows[2][2].Text != "-" || rows[2][4].Text != "Not checked: imon was closed" ||
		rows[2][4].Tone != ToneWarn || rows[0][4].Text != "" {
		t.Fatalf("%+v", rows)
	}
	if l, sh := DetailsLabel(d), DetailsShares(d); l != "Internet: 8 check(s)" ||
		sh != "Of 8 checks in this period: UP 5 (62.50%) · DOWN 0 (0.00%) · INCONCLUSIVE 3 (37.50%, 3 NOT MONITORED: imon was not checking)" {
		t.Fatal(l, sh)
	}
	d, _ = monitor.BuildDetails(s, "http://site", "", monitor.ISO(start), "", 0, 0, "not-monitored", time.Time{})
	if rows := DetailRows(d); len(rows) != 3 || rows[0][4].Text != "Not checked: imon was closed" || rows[0][5].Text != "-" {
		t.Fatalf("%+v", rows)
	}
	if l := DetailsLabel(d); l != "http://site: 3 check(s), only NOT MONITORED" {
		t.Fatal(l)
	}
	if d, _ = monitor.BuildDetails(s, "http://site", "", monitor.ISO(start), "", 0, 0, "inconclusive", time.Time{}); d.Total != 0 {
		t.Fatal("inconclusive: only checks made", d.Total)
	}
	a, _ := monitor.BuildAvailability(s, "", monitor.ISO(start), "", nil, time.Time{})
	if sum := ReportSummary(a); !strings.Contains(sum, "INCONCLUSIVE 37.50% of 8 checks due (3 NOT MONITORED: imon was not checking)") {
		t.Fatal(sum)
	}
}

func TestScheduleTexts(t *testing.T) {
	now := time.Date(2026, 11, 29, 9, 0, 0, 0, time.Local)
	sc := NewSchedule("details", "last-3d", now)
	sc.Category, sc.Result, sc.Email, sc.To, sc.Save, sc.Folder = "https://a.example", "fail,not-monitored", true, []string{"x@y.z"}, true, "C:\\Reports"
	if d := DescribeSchedule(sc); d != `Every day at 08:00 (from 2026-11-29): the checks of https://a.example (only FAIL or NOT MONITORED), last 3 days, PDF and CSV - emailed to x@y.z; saved in C:\Reports` {
		t.Fatal(d)
	}
	sc.Every, sc.EveryUnit = 4, "hours"
	if n := DefaultScheduleName(sc); n != "Every 4 hours: the checks of https://a.example (only FAIL or NOT MONITORED)" {
		t.Fatal(n)
	}
	sc.Every, sc.EveryUnit = 1, "days"
	if c, n, u := SchedulePeriodChoice(sc); SchedulePeriods[c].Value != ScheduleLastN || n != 3 || LastNUnits()[u].Label != "days" {
		t.Fatal(c, n, u)
	}
	if c, _, _ := SchedulePeriodChoice(monitor.Schedule{Period: "last-week"}); SchedulePeriods[c].Value != "last-week" {
		t.Fatal(c)
	}
	for _, p := range SchedulePeriods {
		if hint := SchedulePeriodHint(p.Value); (hint == "") != (p.Value == ScheduleLastN || p.Value == PeriodCustom) {
			t.Fatal("hint of", p.Value, hint)
		}
	}
	if v, err := SchedulePeriodValue(len(SchedulePeriods)-2, "90", 0); err != nil || v != "last-90min" {
		t.Fatal(v, err)
	}
	if _, err := SchedulePeriodValue(len(SchedulePeriods)-2, "0", 2); err == nil {
		t.Fatal("0 days accepted")
	}
	if v, _ := SchedulePeriodValue(len(SchedulePeriods)-1, "", 0); v != PeriodCustom {
		t.Fatal(v)
	}
	custom := monitor.Schedule{Period: PeriodCustom, Since: monitor.ISO(now.Add(-24 * time.Hour))}
	if l := SchedulePeriodLabel(custom); l != "From 2026-11-28 09:00 to the time it runs" {
		t.Fatal(l)
	}
	for _, c := range []struct {
		every int
		unit  string
		want  string
	}{
		{4, "hours", "Every 4 hours from 2026-11-29 09:00"}, {1, "hours", "Every hour from 2026-11-29 09:00"},
		{2, "weeks", "Every 2 weeks on Sunday at 09:00 (from 2026-11-29)"}, {1, "months", "Every month on day 29 at 09:00 (from 2026-11-29)"},
		{30, "minutes", "Every 30 minutes from 2026-11-29 09:00"},
	} {
		e := monitor.Schedule{Repeat: "every", Every: c.every, EveryUnit: c.unit, Start: monitor.ISO(now)}
		if got := ScheduleWhen(e); got != c.want {
			t.Fatal(got)
		}
	}
	sc.Repeat, sc.Weekday, sc.Hour = "weekly", 0, 8
	if ScheduleWhen(sc) != "Every Sunday at 08:00" {
		t.Fatal(ScheduleWhen(sc))
	}
	if got := NextScheduledText([]time.Time{now, now.Add(4 * time.Hour), now.Add(16 * time.Hour)}); got != "Sun 2026-11-29 09:00, 13:00, Mon 2026-11-30 01:00" {
		t.Fatal(got)
	}
	if FormatIndex([]string{"csv"}) != 2 {
		t.Fatal("formats")
	}
	c, n := KeepChoice("18mo")
	if c != 1 || n != 18 {
		t.Fatal(c, n)
	}
	if v, err := KeepValue(2, "3"); err != nil || v != "3y" {
		t.Fatal(v, err)
	}
	if _, err := KeepValue(1, "0"); err == nil {
		t.Fatal("0 months")
	}
	if v, _ := KeepValue(0, ""); v != "all" {
		t.Fatal(v)
	}
	if c, n := KeepChoice("365d"); c != 1 || n != 12 {
		t.Fatal(c, n)
	}
}
