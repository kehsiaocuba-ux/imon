package monitor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// --- checks --------------------------------------------------------------------

func TestCheckURLFailure(t *testing.T) {
	r := NewChecker(time.Second).Check("https://invalid-domain-xyz-99999.invalid")
	if r.Available || r.Status != 0 || r.Error == "" || r.CheckedAt == "" {
		t.Fatalf("unexpected %+v", r)
	}
	// refused at once on Linux/macOS; Windows retries for ~2 s first
	r = NewChecker(time.Second).Check("http://127.0.0.1:1/")
	if r.Available || (r.Error != "ConnectionError" && r.Error != "ConnectTimeout") {
		t.Fatalf("refused connection: %+v", r)
	}
	if r = NewChecker(time.Second).Check("example.com"); r.Error != "MissingSchema" {
		t.Fatalf("missing scheme: %+v", r)
	}
}

func TestCheckURLSuccessAndHTTPError(t *testing.T) {
	tg := newTarget(t)
	c := NewChecker(5 * time.Second)
	ok := c.Check(tg.URL)
	// A very fast local answer can measure 0 on a coarse clock (Windows counts in ticks of up to 15 ms), so only a negative latency is wrong.
	if !ok.Available || ok.Status != 200 || ok.LatencyMS < 0 {
		t.Fatalf("unexpected %+v", ok)
	}
	tg.healthy.Store(false)
	bad := c.Check(tg.URL)
	if bad.Available || bad.Status != 503 {
		t.Fatalf("unexpected %+v", bad)
	}
}

// --- store ---------------------------------------------------------------------

func TestStoreRecordsAndFilters(t *testing.T) {
	s := memStore(t)
	record(t, s, "", res("http://a", true, ts(0)))
	record(t, s, "c1", res("http://a", false, ts(1)), res("http://b", true, ts(1)))
	if got := must[[]string](t)(s.URLs()); !reflect.DeepEqual(got, []string{"http://a", "http://b"}) {
		t.Fatal(got)
	}
	if n := len(must[[]Result](t)(s.Results(Query{}))); n != 3 {
		t.Fatal(n)
	}
	if n := len(must[[]Result](t)(s.Results(Query{URL: "http://a"}))); n != 2 {
		t.Fatal(n)
	}
	if n := len(must[[]Result](t)(s.Results(Query{Since: ts(1)}))); n != 2 {
		t.Fatal(n)
	}
	newest := must[[]Result](t)(s.Results(Query{Limit: 1}))
	if len(newest) != 1 || newest[0].CheckedAt != ts(1) || newest[0].Cycle != "c1" {
		t.Fatal(newest)
	}
	if must[[]Result](t)(s.Results(Query{URL: "http://a"}))[1].Available {
		t.Fatal("second result of a should be down")
	}
}

func TestStoreManagesSites(t *testing.T) {
	s := memStore(t)
	if len(must[[]Site](t)(s.Sites(""))) != 0 {
		t.Fatal("expected no sites")
	}
	refs := must[[]string](t)(s.EnsureReferenceSites(nil))
	if len(refs) != 3 {
		t.Fatal(refs)
	}
	if again := must[[]string](t)(s.EnsureReferenceSites([]string{"http://other"})); !reflect.DeepEqual(again, refs) {
		t.Fatal("re-seeded", again)
	}
	if added := must[bool](t)(s.AddSite("https://mine.example/ ", KindUser)); !added {
		t.Fatal("not added")
	}
	if added := must[bool](t)(s.AddSite("https://mine.example/", KindUser)); added {
		t.Fatal("duplicate added")
	}
	if got := must[[]string](t)(s.SiteURLs(KindUser)); !reflect.DeepEqual(got, []string{"https://mine.example/"}) {
		t.Fatal(got)
	}
	if must[map[string]string](t)(s.SiteKinds())["https://mine.example/"] != KindUser {
		t.Fatal("kind")
	}
	if got := must[[]string](t)(s.SiteURLs(""))[:3]; !reflect.DeepEqual(got, refs) {
		t.Fatal("reference sites not first", got)
	}
	if !must[bool](t)(s.RemoveSite("https://mine.example/")) || must[bool](t)(s.RemoveSite("https://mine.example/")) {
		t.Fatal("remove")
	}
	if _, err := s.AddSite("ftp://nope", KindUser); err == nil {
		t.Fatal("ftp accepted")
	}
	if _, err := s.AddSite("https://a", "bogus"); err == nil {
		t.Fatal("bogus kind accepted")
	}
}

func TestStoreReplaceSite(t *testing.T) {
	s := memStore(t)
	must[[]string](t)(s.EnsureReferenceSites([]string{"http://r1", "http://r2"}))
	addSite(t, s, "http://mine", KindUser)
	if !must[bool](t)(s.ReplaceSite("http://r1", "http://r9")) {
		t.Fatal("not replaced")
	}
	if got := must[[]string](t)(s.SiteURLs(KindReference)); !reflect.DeepEqual(got, []string{"http://r2", "http://r9"}) {
		t.Fatal(got)
	}
	if must[bool](t)(s.ReplaceSite("http://nope", "http://x")) {
		t.Fatal("replaced unknown")
	}
	if _, err := s.ReplaceSite("http://r9", "http://mine"); err == nil {
		t.Fatal("collision accepted")
	}
	if _, err := s.ReplaceSite("http://r9", "garbage"); err == nil {
		t.Fatal("garbage accepted")
	}
	if !must[bool](t)(s.ReplaceSite("http://r9", "http://r9")) {
		t.Fatal("no-op replace should succeed")
	}
}

func TestValidateURL(t *testing.T) {
	if u, err := ValidateURL(" HTTPS://example.com "); err != nil || u != "HTTPS://example.com" {
		t.Fatal(u, err)
	}
	for _, bad := range []string{"", "example.com", "http://", "http://a b"} {
		if _, err := ValidateURL(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestStorePersistsToDisk(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s := must[*Store](t)(OpenStore(dir))
	addSite(t, s, "http://a", KindUser)
	addSite(t, s, "http://ref", KindReference)
	record(t, s, "", Result{URL: "http://a", Status: 200, LatencyMS: 1, Available: true})
	record(t, s, "c1", res("http://ref", false, ts(1)), res("http://a", false, ts(1)))
	record(t, s, "c0", res("http://ref", true, ts(0)), resLat("http://a", true, ts(0), 12.345)) // out of order
	if err := s.RecordSpeedtest(SpeedtestRecord{MeasuredAt: ts(2), Raw: map[string]any{"measured_at": ts(2)}}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := s.Record([]Result{res("http://a", true, ts(3))}, "x"); err == nil {
		t.Fatal("closed store accepted a record")
	}
	// one file per UTC day, one JSON object per line
	files, _ := filepath.Glob(filepath.Join(dir, "history", "*.jsonl"))
	if len(files) != 2 {
		t.Fatal(files)
	}
	for _, name := range []string{"sites.json", "speedtests.jsonl"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	// a line cut off by a crash is skipped
	f, _ := os.OpenFile(filepath.Join(dir, "history", "2024-01-01.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"cycle":"broken","results":[{"url":"http://a"`)
	f.Close()

	s2 := must[*Store](t)(OpenStore(dir))
	defer s2.Close()
	all := must[[]Result](t)(s2.Results(Query{URL: "http://a"}))
	if len(all) != 3 || all[0].CheckedAt != ts(0) || all[0].LatencyMS != 12.345 || all[1].Error != "HTTPError" || all[1].Cycle != "c1" {
		t.Fatalf("%+v", all)
	}
	if got := must[[]string](t)(s2.SiteURLs("")); !reflect.DeepEqual(got, []string{"http://ref", "http://a"}) {
		t.Fatal(got)
	}
	// the reference summary is rebuilt: cycle c1 had no reachable reference site
	states := must[[]CycleState](t)(s2.CycleStates("", "", 0, 0, ""))
	if len(states) != 2 || states[0].Cycle != "c0" || !states[0].Available || states[1].Available {
		t.Fatalf("%+v", states)
	}
	rep := must[*Report](t)(BuildReport(s2, "", "", nil))
	if rep.Sites[0].Inconclusive != 1 {
		t.Fatalf("%+v", rep.Sites[0])
	}
	if latest, _ := s2.LatestSpeedtest(); !strings.Contains(string(latest), ts(2)) {
		t.Fatal(string(latest))
	}
}

func TestPruneBefore(t *testing.T) {
	dir := t.TempDir()
	s := must[*Store](t)(OpenStore(dir))
	addSite(t, s, "http://ref", KindReference)
	for day := 1; day <= 3; day++ {
		at := fmt.Sprintf("2024-01-0%dT12:00:00+00:00", day)
		record(t, s, fmt.Sprintf("c%d", day), res("http://ref", true, at))
	}
	n, err := s.PruneBefore(time.Date(2024, 1, 2, 15, 0, 0, 0, time.UTC))
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if c := must[int](t)(s.Count(Query{})); c != 2 {
		t.Fatal(c)
	}
	if c := must[int](t)(s.CountCycles("", "", "")); c != 2 {
		t.Fatal(c)
	}
	s2 := must[*Store](t)(OpenStore(dir))
	if c := must[int](t)(s2.Count(Query{})); c != 2 {
		t.Fatal("pruned day still on disk", c)
	}
}

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	st, err := LoadSettings(dir)
	if err != nil || !reflect.DeepEqual(st, DefaultSettings()) {
		t.Fatal(st, err)
	}
	if err := SaveSettings(dir, Settings{IntervalSeconds: 300, TimeoutSeconds: 10, HistoryDays: 0}); err != nil {
		t.Fatal(err)
	}
	st, _ = LoadSettings(dir)
	if st.Interval() != 5*time.Minute || st.Timeout() != 10*time.Second || st.HistoryDays != 0 {
		t.Fatal(st)
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"interval_seconds": 1}`), 0o644)
	if st, _ = LoadSettings(dir); st.IntervalSeconds != MinIntervalSeconds {
		t.Fatal("too short interval accepted", st)
	}
	// how much history is kept: older settings files had history_days
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"history_days": 0}`), 0o644)
	if st, _ = LoadSettings(dir); st.Keep() != "all" {
		t.Fatal("history_days 0 keeps everything", st.Keep())
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"history_days": 90}`), 0o644)
	if st, _ = LoadSettings(dir); st.Keep() != "90d" {
		t.Fatal(st.Keep())
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"keep_history": "6mo", "history_days": 90}`), 0o644)
	nowT := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	if st, _ = LoadSettings(dir); st.Keep() != "6mo" || KeepLabel(st.Keep()) != "6 months" {
		t.Fatal(st.Keep())
	}
	if c, ok := st.HistoryCutoff(nowT); !ok || !c.Equal(time.Date(2026, 5, 28, 12, 0, 0, 0, time.UTC)) {
		t.Fatal(c, ok)
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"keep_history": "bogus"}`), 0o644)
	if st, _ = LoadSettings(dir); st.Keep() != "1y" {
		t.Fatal("bogus kept", st.Keep())
	}
	for v, want := range map[string]bool{"all": true, "2y": true, "11y": false, "0mo": false, "120mo": true, "30d": true, "mo": false, "5x": false} {
		if _, _, ok := ParseKeep(v); ok != want {
			t.Fatal(v, ok)
		}
	}
	if _, ok := (Settings{KeepHistory: "all"}).HistoryCutoff(nowT); ok {
		t.Fatal("all has a cutoff")
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"interval_seconds": 0}`), 0o644)
	if st, _ = LoadSettings(dir); st.IntervalSeconds != 300 {
		t.Fatal("default interval", st)
	}
}

// --- active monitor --------------------------------------------------------------

func TestActiveMonitorRunsCyclesAndRecords(t *testing.T) {
	tg := newTarget(t)
	s := memStore(t)
	var seen [][]Result
	am := must[*ActiveMonitor](t)(NewActiveMonitor(s, []string{tg.URL}, 50*time.Millisecond, 5*time.Second, func(r []Result) { seen = append(seen, r) }))
	if kinds := must[map[string]string](t)(s.SiteKinds()); !reflect.DeepEqual(kinds, map[string]string{tg.URL: KindUser}) {
		t.Fatal(kinds)
	}
	am.Run(3)
	if am.Cycles() != 3 || len(seen) != 3 {
		t.Fatal(am.Cycles(), len(seen))
	}
	rs := must[[]Result](t)(s.Results(Query{URL: tg.URL}))
	cycles := map[string]bool{}
	for _, r := range rs {
		cycles[r.Cycle] = true
	}
	if len(rs) != 3 || len(cycles) != 3 {
		t.Fatal(rs)
	}
}

func TestActiveMonitorPicksUpSiteChanges(t *testing.T) {
	tg, ref := newTarget(t), newTarget(t)
	s := memStore(t)
	am := must[*ActiveMonitor](t)(NewActiveMonitor(s, nil, 50*time.Millisecond, 5*time.Second, nil))
	addSite(t, s, ref.URL, KindReference)
	am.RunOnce()
	if got := must[[]string](t)(s.URLs()); !reflect.DeepEqual(got, []string{ref.URL}) {
		t.Fatal(got)
	}
	addSite(t, s, tg.URL, KindUser)
	am.RunOnce()
	if got := must[[]string](t)(s.URLs()); len(got) != 2 {
		t.Fatal(got)
	}
	must[bool](t)(s.RemoveSite(tg.URL))
	n := len(must[[]Result](t)(s.Results(Query{URL: tg.URL})))
	am.RunOnce()
	if len(must[[]Result](t)(s.Results(Query{URL: tg.URL}))) != n {
		t.Fatal("removed site still checked")
	}
}

func urlsOf(rs []Result) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.URL)
	}
	return out
}

func TestCheckNowAllAndSingle(t *testing.T) {
	tg, ref := newTarget(t), newTarget(t)
	s := memStore(t)
	c := NewChecker(5 * time.Second)
	addSite(t, s, ref.URL, KindReference)
	addSite(t, s, tg.URL, KindUser)
	rs := must[[]Result](t)(CheckAll(s, c))
	if !reflect.DeepEqual(urlsOf(rs), []string{ref.URL, tg.URL}) || rs[0].Cycle != rs[1].Cycle {
		t.Fatal(rs)
	}
	// a single-site check also checks the reference sites (same cycle)
	rs = must[[]Result](t)(CheckURLs(s, c, []string{tg.URL}, true))
	if !reflect.DeepEqual(urlsOf(rs), []string{ref.URL, tg.URL}) {
		t.Fatal(rs)
	}
	if n := len(must[[]Result](t)(s.Results(Query{URL: ref.URL}))); n != 2 {
		t.Fatal(n)
	}
	if rs := must[[]Result](t)(CheckURLs(s, c, []string{ref.URL}, true)); len(rs) == 0 {
		t.Fatal("empty")
	}
	if n := len(must[[]Result](t)(s.Results(Query{URL: ref.URL}))); n != 3 {
		t.Fatal(n)
	}
	only := must[[]Result](t)(CheckURLs(s, c, []string{tg.URL}, false))
	if !reflect.DeepEqual(urlsOf(only), []string{tg.URL}) {
		t.Fatal(only)
	}
	if got := urlsOf(must[[]Result](t)(CheckURLs(s, c, nil, true))); !reflect.DeepEqual(got, []string{ref.URL}) {
		t.Fatal(got)
	}
}

func TestActiveMonitorValidation(t *testing.T) {
	if _, err := NewActiveMonitor(nil, []string{"http://a"}, time.Second, time.Second, nil); err == nil {
		t.Fatal("nil store accepted")
	}
	if _, err := NewActiveMonitor(memStore(t), []string{"http://a"}, 0, time.Second, nil); err == nil {
		t.Fatal("zero interval accepted")
	}
}

func TestActiveMonitorBackgroundStartStop(t *testing.T) {
	tg := newTarget(t)
	s := memStore(t)
	am := must[*ActiveMonitor](t)(NewActiveMonitor(s, []string{tg.URL}, 50*time.Millisecond, 5*time.Second, nil))
	am.Start()
	if !am.Running() {
		t.Fatal("not running")
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(must[[]Result](t)(s.Results(Query{}))) < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	am.Stop(5 * time.Second)
	if am.Running() {
		t.Fatal("still running")
	}
	if len(must[[]Result](t)(s.Results(Query{}))) < 2 {
		t.Fatal("too few results")
	}
}

// --- status report ---------------------------------------------------------------------

func TestBuildReportSummaryAndIncidents(t *testing.T) {
	s := memStore(t)
	seed(t, s)
	rep := must[*Report](t)(BuildReport(s, "", "", nil))
	if rep.Internet.State != "UNKNOWN" || len(rep.Reference) != 0 {
		t.Fatalf("%+v", rep.Internet)
	}
	by := map[string]SiteSummary{}
	for _, x := range rep.Sites {
		by[x.URL] = x
	}
	a := by["http://a"]
	if a.Checks != 5 || a.Up != 2 || a.Down != 3 || a.UptimePct != 40 || fp(a.AvgLatencyMS) != 10 || a.CurrentState != "DOWN" {
		t.Fatalf("%+v", a)
	}
	if len(a.Incidents) != 2 || a.Incidents[0].Ongoing || a.Incidents[0].Checks != 2 || !a.Incidents[1].Ongoing ||
		a.Incidents[0].Error != "HTTPError" || a.Incidents[1].Error != "HTTPError" {
		t.Fatalf("%+v", a.Incidents)
	}
	if fp(a.MinLatencyMS) != 10 || fp(a.MaxLatencyMS) != 10 {
		t.Fatal("latency")
	}
	b := by["http://b"]
	if b.UptimePct != 100 || b.CurrentState != "UP" || len(b.Incidents) != 0 {
		t.Fatalf("%+v", b)
	}
	want := ReportSummary{Sites: 2, SitesUp: 1, SitesDown: 1, Checks: 6, Inconclusive: 0, OverallUptimePct: 50, OpenIncidents: 1}
	if rep.Summary != want {
		t.Fatalf("%+v", rep.Summary)
	}
	if _, err := json.Marshal(rep); err != nil {
		t.Fatal(err)
	}
}

func TestReportInternetStateFromReferenceSites(t *testing.T) {
	s := memStore(t)
	seedWithReference(t, s)
	rep := must[*Report](t)(BuildReport(s, "", "", nil))
	inet := rep.Internet
	if inet.State != "UP" || inet.ReferenceUp != 2 || inet.ReferenceTotal != 2 || inet.Cycles != 5 || inet.UptimePct != 60 {
		t.Fatalf("%+v", inet)
	}
	if rep.Reference[0].URL != "http://ref1" || rep.Reference[1].URL != "http://ref2" ||
		rep.Reference[0].UptimePct != 60 || rep.Reference[1].UptimePct != 40 || rep.Reference[0].Kind != KindReference {
		t.Fatalf("%+v", rep.Reference)
	}
}

func TestReportMarksUserFailuresInconclusiveWhenInternetDown(t *testing.T) {
	s := memStore(t)
	seedWithReference(t, s)
	site := must[*Report](t)(BuildReport(s, "", "", nil)).Sites[0]
	if site.URL != "http://site" || site.Kind != KindUser || site.Checks != 5 || site.Inconclusive != 2 ||
		site.Up != 2 || site.Down != 1 || site.UptimePct != Round(100*2.0/3, 2) || site.CurrentState != "DOWN" {
		t.Fatalf("%+v", site)
	}
	if len(site.Incidents) != 1 || site.Incidents[0].Start != ts(4) || !site.Incidents[0].Ongoing {
		t.Fatalf("%+v", site.Incidents)
	}
}

func TestReportStateUnknownWhenLatestCheckInconclusive(t *testing.T) {
	s := memStore(t)
	addSite(t, s, "http://ref", KindReference)
	addSite(t, s, "http://site", KindUser)
	record(t, s, "c0", res("http://ref", true, ts(0)), res("http://site", true, ts(0)))
	record(t, s, "c1", res("http://ref", false, ts(1)), res("http://site", false, ts(1)))
	rep := must[*Report](t)(BuildReport(s, "", "", nil))
	site := rep.Sites[0]
	if rep.Internet.State != "DOWN" || site.CurrentState != "UNKNOWN" || len(site.Incidents) != 0 || site.UptimePct != 100 {
		t.Fatalf("%+v %+v", rep.Internet, site)
	}
	if rep.Summary.SitesDown != 0 || rep.Summary.Inconclusive != 1 {
		t.Fatalf("%+v", rep.Summary)
	}
}

func TestOneReferenceSiteUpMeansInternetUp(t *testing.T) {
	s := memStore(t)
	for _, u := range []string{"http://r1", "http://r2", "http://r3"} {
		addSite(t, s, u, KindReference)
	}
	record(t, s, "c0", res("http://r1", false, ts(0)), res("http://r2", false, ts(0)), res("http://r3", true, ts(0)))
	inet := must[*Report](t)(BuildReport(s, "", "", nil)).Internet
	if inet.State != "UP" || inet.ReferenceUp != 1 {
		t.Fatalf("%+v", inet)
	}
}

func TestBuildReportFilters(t *testing.T) {
	s := memStore(t)
	seed(t, s)
	rep := must[*Report](t)(BuildReport(s, ts(3), "", []string{"http://a"}))
	if len(rep.Sites) != 1 || rep.Sites[0].URL != "http://a" || rep.Sites[0].Checks != 2 {
		t.Fatalf("%+v", rep.Sites)
	}
	s2 := memStore(t)
	seedWithReference(t, s2)
	rep = must[*Report](t)(BuildReport(s2, "", "", []string{"http://site"}))
	if rep.Internet.State != "UP" || rep.Sites[0].Inconclusive != 2 {
		t.Fatalf("%+v", rep)
	}
}

func TestFormatReportText(t *testing.T) {
	s := memStore(t)
	if !strings.Contains(FormatReportText(must[*Report](t)(BuildReport(s, "", "", nil))), "No results recorded yet") {
		t.Fatal("empty text")
	}
	seed(t, s)
	text := FormatReportText(must[*Report](t)(BuildReport(s, "", "", nil)))
	for _, want := range []string{"http://a", "DOWN", "40.00%", "overall uptime: 50.00%", "INTERNET: UNKNOWN"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
	s2 := memStore(t)
	seedWithReference(t, s2)
	text = FormatReportText(must[*Report](t)(BuildReport(s2, "", "", nil)))
	for _, want := range []string{"INTERNET: UP (2/2 reference sites reachable, 60.00% of 5 cycles)", "http://ref1", "http://site", "inconclusive: 2"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
}

func TestActiveMonitorSetInterval(t *testing.T) {
	tg := newTarget(t)
	s := memStore(t)
	am := must[*ActiveMonitor](t)(NewActiveMonitor(s, []string{tg.URL}, time.Hour, 5*time.Second, nil))
	am.Start()
	defer am.Stop(5 * time.Second)
	deadline := time.Now().Add(5 * time.Second)
	for am.Cycles() < 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	am.SetInterval(50 * time.Millisecond) // applies to the hour-long wait already running
	for am.Cycles() < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if am.Cycles() < 3 {
		t.Fatal("new interval not applied", am.Cycles())
	}
}

func TestPeriodLocation(t *testing.T) {
	defer func(l *time.Location) { PeriodLocation = l }(PeriodLocation)
	PeriodLocation = time.FixedZone("UTC-5", -5*3600)
	n := time.Date(2024, 3, 10, 3, 0, 0, 0, time.UTC) // 22:00 on March 9 locally
	w, _ := ResolvePeriod("today", "", "", n)
	if *w.Start != "2024-03-09T05:00:00+00:00" {
		t.Fatal(*w.Start)
	}
	w, _ = ResolvePeriod("yesterday", "", "", n)
	if *w.Start != "2024-03-08T05:00:00+00:00" || w.End != "2024-03-09T05:00:00+00:00" {
		t.Fatal(w)
	}
}

// The app records checks while its background worker builds reports.
func TestConcurrentRecordAndReports(t *testing.T) {
	s := must[*Store](t)(OpenStore(t.TempDir()))
	addSite(t, s, "http://ref", KindReference)
	addSite(t, s, "http://site", KindUser)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 300; i++ {
			at := ISO(T0.Add(time.Duration(i) * time.Minute))
			if err := s.Record([]Result{res("http://ref", i%7 != 0, at), res("http://site", i%5 != 0, at)}, fmt.Sprintf("c%d", i)); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		if _, err := BuildReport(s, "", "", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := BuildAvailability(s, "all", "", "", nil, time.Time{}); err != nil {
			t.Fatal(err)
		}
		if _, err := BuildDetails(s, "internet", "all", "", "", 50, 0, "", time.Time{}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Results(Query{Limit: 20}); err != nil {
			t.Fatal(err)
		}
	}
	if n := must[int](t)(s.Count(Query{})); n != 600 {
		t.Fatal(n)
	}
}

// Sites behind bot protection answer 403 to clients that do not look like a browser.
func TestCheckLooksLikeABrowser(t *testing.T) {
	guarded := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		browser := strings.Contains(r.UserAgent(), "Chrome/") && r.Header.Get("Accept-Language") != "" &&
			r.Header.Get("Sec-Fetch-Mode") == "navigate" && strings.HasPrefix(r.Header.Get("Accept"), "text/html")
		if !browser {
			w.WriteHeader(403)
			return
		}
		w.Write([]byte("<html>welcome</html>"))
	}))
	defer guarded.Close()
	// a cookie check: the first visit gets a cookie and is redirected back
	cookie := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("bm"); err != nil {
			http.SetCookie(w, &http.Cookie{Name: "bm", Value: "1", Path: "/"})
			http.Redirect(w, r, r.URL.String(), http.StatusFound)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer cookie.Close()
	c := NewChecker(5 * time.Second)
	for _, u := range []string{guarded.URL, cookie.URL} {
		if r := c.Check(u); !r.Available || r.Status != 200 {
			t.Fatalf("%s: %+v", u, r)
		}
	}
}

func TestBlockedStatusCountsAsUp(t *testing.T) {
	status := 403
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
	defer srv.Close()
	c := NewChecker(5 * time.Second)
	for _, code := range []int{401, 403, 406, 429} {
		status = code
		if r := c.Check(srv.URL); !r.Available || r.Status != code || r.Error != "" {
			t.Fatalf("%d: %+v", code, r)
		}
	}
	for _, code := range []int{404, 410, 500, 503} {
		status = code
		if r := c.Check(srv.URL); r.Available {
			t.Fatalf("%d counted as up", code)
		}
	}
	status = 403
	strict := Settings{TimeoutSeconds: 5, BlockedCountsAsDown: true}.NewChecker()
	if r := strict.Check(srv.URL); r.Available {
		t.Fatal("strict mode: 403 counted as up")
	}
}
