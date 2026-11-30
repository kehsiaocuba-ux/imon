package monitor

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func win(t *testing.T, period, since, until string, n time.Time) Window {
	t.Helper()
	w, err := ResolvePeriod(period, since, until, n)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestResolvePeriodPresets(t *testing.T) {
	n := time.Date(2024, 3, 10, 15, 30, 0, 0, time.UTC)
	if !reflect.DeepEqual(PeriodKeys(), []string{"last-hour", "today", "yesterday", "last-24h", "last-7d", "last-30d", "this-week", "last-week", "this-month", "last-month", "all"}) {
		t.Fatal(PeriodKeys())
	}
	check := func(period, start, end string) {
		t.Helper()
		w := win(t, period, "", "", n)
		if w.StartOr("") != start || (end != "" && w.End != end) {
			t.Fatalf("%s: %+v", period, w)
		}
	}
	check("last-hour", "2024-03-10T14:30:00+00:00", "2024-03-10T15:30:00+00:00")
	check("today", "2024-03-10T00:00:00+00:00", "2024-03-10T15:30:00+00:00")
	check("yesterday", "2024-03-09T00:00:00+00:00", "2024-03-10T00:00:00+00:00")
	check("last-24h", "2024-03-09T15:30:00+00:00", "")
	check("last-7d", "2024-03-03T15:30:00+00:00", "")
	check("last-30d", "2024-02-09T15:30:00+00:00", "")
	if w := win(t, "all", "", "", n); w.Start != nil {
		t.Fatal(w)
	}
	if w := win(t, "", "", "", n); w.Period != "last-24h" {
		t.Fatal(w)
	}
	if _, err := ResolvePeriod("last-century", "", "", n); err == nil {
		t.Fatal("accepted unknown period")
	}
}

func TestResolvePeriodCustomInterval(t *testing.T) {
	n := time.Date(2024, 3, 10, 15, 30, 0, 0, time.UTC)
	w := win(t, "", "2024-03-01T10:00", "2024-03-02", n) // naive = UTC
	if w.Period != "custom" || *w.Start != "2024-03-01T10:00:00+00:00" || w.End != "2024-03-02T00:00:00+00:00" {
		t.Fatalf("%+v", w)
	}
	w = win(t, "last-7d", "2024-03-01T10:00:00Z", "", n) // custom wins over preset
	if w.Period != "custom" || w.End != "2024-03-10T15:30:00+00:00" {
		t.Fatalf("%+v", w)
	}
	w = win(t, "", "2024-03-01T12:00:00+02:00", "", n)
	if *w.Start != "2024-03-01T10:00:00+00:00" {
		t.Fatalf("%+v", w)
	}
	if _, err := ResolvePeriod("", "2024-03-05", "2024-03-01", n); err == nil {
		t.Fatal("since after until accepted")
	}
	if _, _, err := ParseTimestamp("not a date"); err == nil || !strings.Contains(err.Error(), "invalid timestamp: 'not a date'") {
		t.Fatal(err)
	}
	if _, ok, err := ParseTimestamp(""); ok || err != nil {
		t.Fatal("empty should be absent")
	}
	a, _, _ := ParseTimestamp("2024-03-01T10:00:00 00:00")
	b, _, _ := ParseTimestamp("2024-03-01T10:00:00+00:00")
	if !a.Equal(b) {
		t.Fatal(a, b)
	}
	// a space-separated naive date-time is accepted too
	c, ok, err := ParseTimestamp("2024-03-01 10:00")
	if err != nil || !ok || ISO(c) != "2024-03-01T10:00:00+00:00" {
		t.Fatal(c, err)
	}
	for _, v := range []string{"2024-13-01", "2024-02-30", "2024-03-01T25:00", "20240301"} {
		if _, _, err := ParseTimestamp(v); err == nil {
			t.Fatal("accepted", v)
		}
	}
}

func avail(t *testing.T, s *Store, period, since, until string, urls []string, n time.Time) *Availability {
	t.Helper()
	rep, err := BuildAvailability(s, period, since, until, urls, n)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestAvailabilityTimeWithoutIncidents(t *testing.T) {
	s := memStore(t)
	// 7 checks, 10 min apart: up up DOWN DOWN up up up -> 20 min down of 60
	seedTimeline(t, s, []bool{true, true, false, false, true, true, true}, nil, 10)
	rep := avail(t, s, "", at(0), at(60), nil, atT(60))
	if rep.Window.Period != "custom" {
		t.Fatal(rep.Window)
	}
	site := rep.Sites[0]
	if site.URLString() != "http://site" || site.ObservedSeconds != 3600 || site.DowntimeSeconds != 1200 ||
		fp(site.TimeWithoutIncidentsPct) != 66.67 || site.Incidents != 1 {
		t.Fatalf("%+v", site)
	}
	if site.Measures != 7 || site.MeasuresOK != 5 || site.MeasuresFailed != 2 || site.Inconclusive != 0 || fp(site.IncidentsPer1000OK) != 200 {
		t.Fatalf("%+v", site)
	}
	sm := rep.Summary
	if sm.Sites != 1 || sm.Incidents != 1 || sm.MeasuresOK != 5 || fp(sm.TimeWithoutIncidentsPct) != 66.67 {
		t.Fatalf("%+v", sm)
	}
	if _, err := json.Marshal(rep); err != nil {
		t.Fatal(err)
	}
}

func TestAvailabilityWindowUsesStateBeforeWindow(t *testing.T) {
	s := memStore(t)
	seedTimeline(t, s, []bool{true, true, false, false, true, true, true}, nil, 10)
	// window 12:25 -> 12:45: state at 12:25 comes from the 12:20 check (down)
	site := avail(t, s, "", at(25), at(45), nil, atT(60)).Sites[0]
	if site.ObservedSeconds != 1200 || site.DowntimeSeconds != 900 || fp(site.TimeWithoutIncidentsPct) != 25 || site.Incidents != 1 {
		t.Fatalf("%+v", site)
	}
	if site.Measures != 2 || site.MeasuresOK != 1 || site.MeasuresFailed != 1 {
		t.Fatalf("%+v", site)
	}
	site = avail(t, s, "", at(41), at(59), nil, atT(60)).Sites[0]
	if fp(site.TimeWithoutIncidentsPct) != 100 || site.Incidents != 0 || site.Measures != 1 {
		t.Fatalf("%+v", site)
	}
}

func TestAvailabilityOngoingIncidentCountsUntilNow(t *testing.T) {
	s := memStore(t)
	seedTimeline(t, s, []bool{true, false}, nil, 10) // down since 12:10
	site := avail(t, s, "", at(0), "", nil, atT(30)).Sites[0]
	if site.ObservedSeconds != 1800 || site.DowntimeSeconds != 1200 || fp(site.TimeWithoutIncidentsPct) != 33.33 || site.Incidents != 1 {
		t.Fatalf("%+v", site)
	}
}

func TestAvailabilityIgnoresInconclusiveChecks(t *testing.T) {
	s := memStore(t)
	states := []bool{true, true, false, false, true, true, true}
	seedTimeline(t, s, states, states, 10)
	rep := avail(t, s, "", at(0), at(60), nil, atT(60))
	site := rep.Sites[0]
	if fp(site.TimeWithoutIncidentsPct) != 100 || site.DowntimeSeconds != 0 || site.Incidents != 0 || site.Inconclusive != 2 || site.MeasuresFailed != 0 {
		t.Fatalf("%+v", site)
	}
	if rep.Summary.Inconclusive != 2 {
		t.Fatal(rep.Summary)
	}
}

func TestAvailabilityPresetsAndEmptyWindow(t *testing.T) {
	s := memStore(t)
	seedTimeline(t, s, []bool{true, true, false, true}, nil, 10)
	n := atT(40)
	rep := avail(t, s, "last-hour", "", "", nil, n)
	if rep.Window.Period != "last-hour" || rep.Window.Label != "Last hour" || rep.Sites[0].Incidents != 1 || rep.Sites[0].DowntimeSeconds != 600 {
		t.Fatalf("%+v", rep)
	}
	// observation starts at the first check (12:00), not at the window start (11:40)
	if rep.Sites[0].ObservedSeconds != 2400 {
		t.Fatal(rep.Sites[0].ObservedSeconds)
	}
	rep = avail(t, s, "all", "", "", nil, n)
	if rep.Window.Start != nil || rep.Sites[0].Incidents != 1 {
		t.Fatalf("%+v", rep)
	}
	// a window before any data: the site is still listed, without measures
	rep = avail(t, s, "", "2024-01-01", "2024-01-02", nil, n)
	if len(rep.Sites) != 1 || rep.Sites[0].URLString() != "http://site" || rep.Sites[0].Measures != 0 || rep.Sites[0].TimeWithoutIncidentsPct != nil {
		t.Fatalf("%+v", rep.Sites)
	}
	if rep.Summary.TimeWithoutIncidentsPct != nil {
		t.Fatal("summary pct should be nil")
	}
	for _, x := range avail(t, s, "all", "", "", nil, n).Sites {
		if x.URLString() == "http://ref" {
			t.Fatal("reference site in websites")
		}
	}
}

func TestFormatAvailabilityTextAndDuration(t *testing.T) {
	for in, want := range map[float64]string{5: "5s", 125: "2m 5s", 3700: "1h 1m", 90000: "1d 1h", 0: "0s", 59.5: "1m 0s", 0.5: "0s", 1.5: "2s"} {
		if got := FormatDuration(in); got != want {
			t.Fatalf("%v -> %q, want %q", in, got, want)
		}
	}
	s := memStore(t)
	seedTimeline(t, s, []bool{true, true, false, false, true, true, true}, nil, 10)
	text := FormatAvailabilityText(avail(t, s, "", at(0), at(60), nil, atT(60)))
	for _, want := range []string{"TIME WITHOUT INCIDENTS: 66.67%  (downtime 20m 0s)", "INCIDENTS / MEASURES WITHOUT INCIDENTS: 1 / 5",
		"INTERNET WITHOUT OUTAGES: 100.00%  (0 outage(s), 7 of 7 cycles OK", "http://site", "66.67%", "200.0"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "66.667") {
		t.Fatal("three decimals")
	}
	if !strings.Contains(FormatAvailabilityText(avail(t, memStore(t), "", "", "", nil, time.Time{})), "No websites monitored yet") {
		t.Fatal("empty")
	}
}

func TestAvailabilityInternetCategory(t *testing.T) {
	s := memStore(t)
	seedTimeline(t, s, []bool{true, true, true, true, true, true, true}, []bool{true, true, false, false, true, true, true}, 10)
	addSite(t, s, "http://ref2", KindReference)
	inet := avail(t, s, "", at(0), at(60), nil, atT(60)).Internet
	if inet.Category != "internet" || *inet.ReferenceTotal != 2 || inet.Measures != 7 || inet.MeasuresOK != 5 || inet.MeasuresFailed != 2 ||
		inet.Incidents != 1 || inet.DowntimeSeconds != 1200 || fp(inet.TimeWithoutIncidentsPct) != 66.67 {
		t.Fatalf("%+v", inet)
	}
	inet = avail(t, s, "", at(25), at(45), nil, atT(60)).Internet
	if inet.Incidents != 1 || inet.DowntimeSeconds != 900 {
		t.Fatalf("%+v", inet)
	}
	inet = avail(t, memStore(t), "", "", "", nil, time.Time{}).Internet
	if inet.Measures != 0 || inet.TimeWithoutIncidentsPct != nil || *inet.ReferenceTotal != 0 {
		t.Fatalf("%+v", inet)
	}
	b, _ := json.Marshal(inet)
	if !strings.Contains(string(b), `"reference_total":0`) || !strings.Contains(string(b), `"url":null`) {
		t.Fatal(string(b))
	}
}

func TestAvailabilityNewlyAddedSiteShowsUpImmediately(t *testing.T) {
	s := memStore(t)
	addSite(t, s, "http://ref", KindReference)
	record(t, s, "c0", res("http://ref", true, ts(0)))
	addSite(t, s, "http://new", KindUser)
	rep := avail(t, s, "last-24h", "", "", nil, time.Time{})
	if len(rep.Sites) != 1 || rep.Sites[0].URLString() != "http://new" || rep.Sites[0].Measures != 0 || rep.Sites[0].TimeWithoutIncidentsPct != nil {
		t.Fatalf("%+v", rep.Sites)
	}
	// first check happens "right now" (same second as the window end): 100%, not n/a
	n := time.Now().UTC()
	record(t, s, "c1", res("http://ref", true, ISO(n)), res("http://new", true, ISO(n)))
	rep = avail(t, s, "last-24h", "", "", nil, n)
	if x := rep.Sites[0]; x.Measures != 1 || fp(x.TimeWithoutIncidentsPct) != 100 || x.Incidents != 0 {
		t.Fatalf("%+v", x)
	}
	if fp(rep.Internet.TimeWithoutIncidentsPct) != 100 {
		t.Fatal(rep.Internet)
	}
	// ... and 0% when that very first check failed
	addSite(t, s, "http://bad", KindUser)
	record(t, s, "c1", res("http://bad", false, ISO(n)))
	for _, x := range avail(t, s, "last-24h", "", "", nil, n).Sites {
		if x.URLString() == "http://bad" && (fp(x.TimeWithoutIncidentsPct) != 0 || x.Incidents != 1) {
			t.Fatalf("%+v", x)
		}
	}
}

func TestAvailabilityWindowEndInFutureIsClippedToNow(t *testing.T) {
	s := memStore(t)
	seedTimeline(t, s, []bool{true, false}, nil, 10)
	x := avail(t, s, "", at(0), at(120), nil, atT(20)).Sites[0]
	if x.ObservedSeconds != 1200 || x.DowntimeSeconds != 600 || fp(x.TimeWithoutIncidentsPct) != 50 {
		t.Fatalf("%+v", x)
	}
}

func TestAvailabilityReportListsReferenceSites(t *testing.T) {
	s := memStore(t)
	seedThreeReferences(t, s)
	rep := avail(t, s, "", at(0), at(50), nil, atT(50))
	ref := map[string]Category{}
	for _, x := range rep.Reference {
		ref[x.URLString()] = x
		if x.Category != "reference" {
			t.Fatal(x.Category)
		}
	}
	if len(ref) != 3 || fp(ref["http://r1"].TimeWithoutIncidentsPct) != 100 || ref["http://r1"].Incidents != 0 ||
		ref["http://r2"].Incidents != 2 || ref["http://r2"].DowntimeSeconds != 1200 ||
		ref["http://r3"].Incidents != 1 || fp(ref["http://r3"].TimeWithoutIncidentsPct) != 80 || rep.Internet.Incidents != 0 {
		t.Fatalf("%+v", ref)
	}
	text := FormatAvailabilityText(rep)
	if !strings.Contains(text, "  ref: http://r2") || !strings.Contains(text, "60.00%") {
		t.Fatal(text)
	}
}

// --- details -----------------------------------------------------------------------

func details(t *testing.T, s *Store, category, period, since, until string, limit, offset int, result string) *Details {
	t.Helper()
	d, err := BuildDetails(s, category, period, since, until, limit, offset, result, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func siteResults(d *Details) []string {
	out := []string{}
	for _, r := range d.SiteRows {
		out = append(out, r.Result)
	}
	return out
}

func siteTimes(d *Details) []string {
	out := []string{}
	for _, r := range d.SiteRows {
		out = append(out, r.CheckedAt)
	}
	return out
}

func TestBuildDetailsWebsiteAndInternet(t *testing.T) {
	s := memStore(t)
	seedTimeline(t, s, []bool{true, true, false, false, true, true, true}, []bool{true, true, true, false, true, true, true}, 10)
	d := details(t, s, "http://site", "", at(0), at(60), 0, 0, "")
	if d.Label != "http://site" || d.Total != 7 || d.Truncated {
		t.Fatalf("%+v", d)
	}
	if got := siteResults(d); !reflect.DeepEqual(got, []string{"OK", "OK", "OK", "INCONCLUSIVE", "FAIL", "OK", "OK"}) {
		t.Fatal(got)
	}
	if d.SiteRows[0].CheckedAt != at(60) || *d.SiteRows[3].Internet != "DOWN" || d.SiteRows[4].Status != 500 || *d.SiteRows[4].Error != "HTTPError" {
		t.Fatalf("%+v", d.SiteRows)
	}
	d = details(t, s, "internet", "", at(0), at(60), 0, 0, "")
	results := []string{}
	for _, r := range d.InetRows {
		results = append(results, r.Result)
	}
	if d.Label != "Internet" || d.Total != 7 || !reflect.DeepEqual(results, []string{"UP", "UP", "UP", "DOWN", "UP", "UP", "UP"}) {
		t.Fatal(results)
	}
	if r := d.InetRows[3]; r.Reachable != 0 || r.Total != 1 || r.Sites[0].URL != "http://ref" {
		t.Fatalf("%+v", r)
	}
	d = details(t, s, "http://site", "", at(0), at(60), 3, 0, "")
	if d.Total != 7 || len(d.SiteRows) != 3 || !d.Truncated {
		t.Fatal(d)
	}
	d = details(t, s, "http://site", "", at(0), at(60), 3, 3, "")
	if !reflect.DeepEqual(siteTimes(d), []string{at(30), at(20), at(10)}) || !d.Truncated {
		t.Fatal(siteTimes(d))
	}
	d = details(t, s, "http://site", "", at(0), at(60), 3, 6, "")
	if !reflect.DeepEqual(siteTimes(d), []string{at(0)}) || d.Truncated {
		t.Fatal(siteTimes(d))
	}
	if !strings.Contains(FormatDetailsText(d), "(showing checks 7-7 of 7") {
		t.Fatal(FormatDetailsText(d))
	}
	if len(details(t, s, "http://site", "", at(100), at(200), 0, 0, "").SiteRows) != 0 {
		t.Fatal("rows outside window")
	}
	if _, err := BuildDetails(s, "http://not-monitored", "all", "", "", 0, 0, "", time.Time{}); err == nil {
		t.Fatal("unknown category accepted")
	}
	text := FormatDetailsText(details(t, s, "http://site", "", at(0), at(60), 0, 0, ""))
	for _, want := range []string{"7 check(s)", "INCONCLUSIVE", "FAIL"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	text = FormatDetailsText(details(t, s, "internet", "", at(0), at(60), 0, 0, ""))
	for _, want := range []string{"Internet", "DOWN", "0/1"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	b, _ := json.Marshal(details(t, s, "http://site", "", at(0), at(60), 0, 0, ""))
	if !strings.Contains(string(b), `"result":null`) || !strings.Contains(string(b), `"limit":null`) {
		t.Fatal(string(b))
	}
}

func TestInternetDetailsShowEveryReferenceSite(t *testing.T) {
	s := memStore(t)
	seedThreeReferences(t, s)
	d := details(t, s, "internet", "", at(0), at(60), 0, 0, "")
	if !reflect.DeepEqual(d.ReferenceURLs, []string{"http://r1", "http://r2", "http://r3"}) || d.Total != 5 {
		t.Fatal(d)
	}
	for _, r := range d.InetRows {
		if r.Result != "UP" || len(r.Sites) != 3 || r.Sites[0].URL != "http://r1" || r.Sites[2].URL != "http://r3" {
			t.Fatalf("%+v", r)
		}
	}
	newest := d.InetRows[0]
	if newest.CheckedAt != at(40) || newest.Reachable != 2 || newest.Total != 3 || !*newest.Sites[0].Available || !*newest.Sites[1].Available || *newest.Sites[2].Available {
		t.Fatalf("%+v", newest)
	}
	sum := map[string]Aggregate{}
	for _, x := range d.ReferenceSummary {
		sum[x.URL] = x
	}
	if sum["http://r1"].UptimePct != 100 || sum["http://r1"].Failed != 0 || sum["http://r2"].UptimePct != 60 || sum["http://r2"].Failed != 2 ||
		fp(sum["http://r2"].AvgLatencyMS) != 50 || sum["http://r3"].UptimePct != 80 || *sum["http://r3"].LastCheckedAt != at(40) {
		t.Fatalf("%+v", sum)
	}
	text := FormatDetailsText(d)
	if !strings.Contains(text, "Reference site reliability") || !strings.Contains(text, "http://r2") || !strings.Contains(text, "60.00%") ||
		!strings.Contains(text, "FAIL HTTPError") || strings.Count(text, "OK 50 ms") != 3 {
		t.Fatal(text)
	}
	// a reference site that was not part of a cycle (added later) shows as "not checked"
	addSite(t, s, "http://r4", KindReference)
	d = details(t, s, "internet", "", at(0), at(60), 0, 0, "")
	if d.InetRows[0].Sites[3].Available != nil || d.InetRows[0].Total != 3 {
		t.Fatalf("%+v", d.InetRows[0])
	}
}

func TestDetailsLimitAppliedInDatabase(t *testing.T) {
	s := memStore(t)
	seedThreeReferences(t, s)
	addSite(t, s, "http://site", KindUser)
	for i := 0; i < 5; i++ {
		record(t, s, "c"+string(rune('0'+i)), res("http://site", i != 2, at(i*10)))
	}
	d := details(t, s, "internet", "", at(0), at(60), 2, 0, "")
	if d.Total != 5 || len(d.InetRows) != 2 || !d.Truncated || d.InetRows[0].CheckedAt != at(40) || d.InetRows[1].CheckedAt != at(30) {
		t.Fatal(d)
	}
	for _, r := range d.InetRows {
		if r.Total != 3 {
			t.Fatal("incomplete cycle")
		}
	}
	d = details(t, s, "http://site", "", at(0), at(60), 3, 0, "")
	if d.Total != 5 || !reflect.DeepEqual(siteTimes(d), []string{at(40), at(30), at(20)}) || d.SiteRows[2].Result != "FAIL" || *d.SiteRows[2].Internet != "UP" {
		t.Fatal(d)
	}
	d = details(t, s, "http://r2", "", at(0), at(60), 0, 0, "")
	if d.Kind != KindReference || !reflect.DeepEqual(siteResults(d), []string{"OK", "FAIL", "OK", "FAIL", "OK"}) {
		t.Fatal(siteResults(d))
	}
}

func TestStoreCountAndAggregate(t *testing.T) {
	s := memStore(t)
	seedThreeReferences(t, s)
	if n := must[int](t)(s.Count(Query{})); n != 15 {
		t.Fatal(n)
	}
	if n := must[int](t)(s.Count(Query{URL: "http://r2"})); n != 5 {
		t.Fatal(n)
	}
	if n := must[int](t)(s.Count(Query{URLs: []string{"http://r1", "http://r3"}, FilterURLs: true, Since: at(10)})); n != 8 {
		t.Fatal(n)
	}
	if n := must[int](t)(s.CountCycles("", "", "")); n != 5 {
		t.Fatal(n)
	}
	if n := must[int](t)(s.CountCycles(at(30), "", "")); n != 2 {
		t.Fatal(n)
	}
	if n := must[int](t)(s.CountCycles("", at(10), "")); n != 2 {
		t.Fatal(n)
	}
	// cycles without any reference site are not internet measures
	addSite(t, s, "http://user", KindUser)
	record(t, s, "user-only", res("http://user", true, at(90)))
	if n := must[int](t)(s.CountCycles("", "", "")); n != 5 {
		t.Fatal(n)
	}
	if c := must[*CycleState](t)(s.CycleBefore(at(95))); c.CheckedAt != at(40) {
		t.Fatal(c)
	}
	if c := must[*CycleState](t)(s.CycleBefore(at(0))); c != nil {
		t.Fatal(c)
	}
	agg := must[map[string]Aggregate](t)(s.Aggregate([]string{"http://r2"}, "", ""))
	if a := agg["http://r2"]; a.Checks != 5 || a.OK != 3 || fp(a.MaxLatencyMS) != 50 {
		t.Fatalf("%+v", a)
	}
	if agg := must[map[string]Aggregate](t)(s.Aggregate([]string{"http://nothing"}, "", "")); len(agg) != 0 {
		t.Fatal(agg)
	}
	if agg := must[map[string]Aggregate](t)(s.Aggregate(nil, "", "")); len(agg) != 0 {
		t.Fatal("empty url list must match nothing", agg)
	}
}

func TestStoreCycleStates(t *testing.T) {
	s := memStore(t)
	seedThreeReferences(t, s)
	states := must[[]CycleState](t)(s.CycleStates("", "", 0, 0, ""))
	type st struct {
		at     string
		a      bool
		r, tot int
	}
	var got []st
	for _, c := range states {
		got = append(got, st{c.CheckedAt, c.Available, c.Reachable, c.Total})
	}
	want := []st{{at(0), true, 3, 3}, {at(10), true, 2, 3}, {at(20), true, 3, 3}, {at(30), true, 2, 3}, {at(40), true, 2, 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	times := func(cs []CycleState) []string {
		out := []string{}
		for _, c := range cs {
			out = append(out, c.CheckedAt)
		}
		return out
	}
	if got := times(must[[]CycleState](t)(s.CycleStates("", "", 2, 0, ""))); !reflect.DeepEqual(got, []string{at(30), at(40)}) {
		t.Fatal(got)
	}
	if got := times(must[[]CycleState](t)(s.CycleStates(at(10), at(20), 0, 0, ""))); !reflect.DeepEqual(got, []string{at(10), at(20)}) {
		t.Fatal(got)
	}
	if got := times(must[[]CycleState](t)(s.CycleStates("", "", 2, 3, ""))); !reflect.DeepEqual(got, []string{at(0), at(10)}) {
		t.Fatal(got)
	}
	record(t, s, "c5", res("http://r1", false, at(50)), res("http://r2", false, at(50)))
	all := must[[]CycleState](t)(s.CycleStates("", "", 0, 0, ""))
	if all[len(all)-1].Available {
		t.Fatal("cycle with nothing answering should be down")
	}
	series := must[[]Point](t)(s.Series("http://r2", at(30), ""))
	wantSeries := []Point{{at(30), false, "c3"}, {at(40), true, "c4"}, {at(50), false, "c5"}}
	if !reflect.DeepEqual(series, wantSeries) {
		t.Fatal(series)
	}
}

func TestDetailsResultFilter(t *testing.T) {
	s := memStore(t)
	// site: 7 checks -> 4 OK, 1 FAIL (internet up), 2 INCONCLUSIVE (internet down in cycles 2,3)
	seedTimeline(t, s, []bool{true, true, false, false, true, false, true}, []bool{true, true, false, false, true, true, true}, 10)
	for result, expected := range map[string]int{"ok": 4, "fail": 1, "inconclusive": 2, "": 7} {
		d := details(t, s, "http://site", "", at(0), at(60), 0, 0, result)
		if d.Total != expected || len(d.SiteRows) != expected || d.Result != result {
			t.Fatal(result, d.Total)
		}
		for _, r := range d.SiteRows {
			if result != "" && r.Result != strings.ToUpper(result) {
				t.Fatal(result, r.Result)
			}
		}
	}
	if details(t, s, "http://site", "", at(0), at(60), 0, 0, "FAIL").Total != 1 {
		t.Fatal("case-insensitive")
	}
	if details(t, s, "http://site", "", at(0), at(60), 0, 0, "fail").SiteRows[0].CheckedAt != at(50) {
		t.Fatal("fail row")
	}
	d := details(t, s, "http://site", "", at(0), at(60), 3, 3, "ok")
	if !reflect.DeepEqual(siteTimes(d), []string{at(0)}) || d.Total != 4 {
		t.Fatal(siteTimes(d))
	}
	if details(t, s, "http://ref", "", at(0), at(60), 0, 0, "fail").Total != 2 || details(t, s, "http://ref", "", at(0), at(60), 0, 0, "inconclusive").Total != 0 {
		t.Fatal("reference filters")
	}
	if details(t, s, "internet", "", at(0), at(60), 0, 0, "up").Total != 5 {
		t.Fatal("up")
	}
	d = details(t, s, "internet", "", at(0), at(60), 0, 0, "down")
	if d.Total != 2 || d.InetRows[0].CheckedAt != at(30) || d.InetRows[1].CheckedAt != at(20) {
		t.Fatal(d)
	}
	for _, bad := range [][2]string{{"http://site", "up"}, {"internet", "ok"}, {"http://site", "bogus"}} {
		if _, err := BuildDetails(s, bad[0], "", at(0), at(60), 0, 0, bad[1], time.Time{}); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	if !strings.Contains(FormatDetailsText(details(t, s, "http://site", "", at(0), at(60), 0, 0, "fail")), "with result FAIL") {
		t.Fatal("text")
	}
}

func TestRoundAndPyFloat(t *testing.T) {
	cases := map[float64]float64{66.666666: 66.67, 2.675: 2.67, 0.125: 0.12, 0.375: 0.38, 100: 100}
	for in, want := range cases {
		if got := Round(in, 2); got != want {
			t.Fatalf("Round(%v) = %v, want %v", in, got, want)
		}
	}
	for in, want := range map[float64]string{200: "200.0", 66.67: "66.67", 0: "0.0", 1e16: "1e+16", 0.00001: "1e-05"} {
		if got := PyFloat(in); got != want {
			t.Fatalf("PyFloat(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestLastHoursPeriods(t *testing.T) {
	n := time.Date(2024, 3, 10, 15, 30, 0, 0, time.UTC)
	w := win(t, "last-6h", "", "", n)
	if w.Period != "last-6h" || w.Label != "Last 6 hours" || *w.Start != "2024-03-10T09:30:00+00:00" || w.End != "2024-03-10T15:30:00+00:00" {
		t.Fatalf("%+v", w)
	}
	if w := win(t, "last-24h", "", "", n); w.Label != "Last 24 hours" {
		t.Fatal(w.Label) // the preset keeps its label
	}
	if w := win(t, LastHoursPeriod(48), "", "", n); *w.Start != "2024-03-08T15:30:00+00:00" {
		t.Fatal(*w.Start)
	}
	for _, want := range []struct{ key, label, start string }{
		{"last-6d", "Last 6 days", "2024-03-04T15:30:00+00:00"},
		{"last-1d", "Last day", "2024-03-09T15:30:00+00:00"},
		{"last-3mo", "Last 3 months", "2023-12-10T15:30:00+00:00"},
		{"last-2y", "Last 2 years", "2022-03-10T15:30:00+00:00"},
		{"last-30min", "Last 30 minutes", "2024-03-10T15:00:00+00:00"},
		{"last-1min", "Last minute", "2024-03-10T15:29:00+00:00"},
		{"last-2w", "Last 2 weeks", "2024-02-25T15:30:00+00:00"},
	} {
		if w := win(t, want.key, "", "", n); w.Label != want.label || *w.Start != want.start {
			t.Fatalf("%s: %+v", want.key, w)
		}
	}
	for _, bad := range []string{"last-0h", "last-h", "last-99999h", "last-6x", "last-6m", "last-0min", "last-521w", "last--1h", "last-121mo", "last-21y", "last-0d"} {
		if _, err := ResolvePeriod(bad, "", "", n); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestWeekAndMonthPeriods(t *testing.T) {
	nowT := time.Date(2026, 11, 26, 15, 0, 0, 0, time.UTC) // a Thursday
	for period, want := range map[string][2]string{
		"this-week":  {"2026-11-23T00:00:00+00:00", "2026-11-26T15:00:00+00:00"},
		"last-week":  {"2026-11-16T00:00:00+00:00", "2026-11-23T00:00:00+00:00"},
		"this-month": {"2026-11-01T00:00:00+00:00", "2026-11-26T15:00:00+00:00"},
		"last-month": {"2026-10-01T00:00:00+00:00", "2026-11-01T00:00:00+00:00"},
	} {
		w, err := ResolvePeriod(period, "", "", nowT)
		if err != nil || *w.Start != want[0] || w.End != want[1] {
			t.Fatal(period, w, err)
		}
	}
	// Monday is the first day of its own week
	if w, _ := ResolvePeriod("this-week", "", "", time.Date(2026, 11, 23, 8, 0, 0, 0, time.UTC)); *w.Start != "2026-11-23T00:00:00+00:00" {
		t.Fatal(*w.Start)
	}
	if !FixedEnd("last-month") || FixedEnd("this-month") {
		t.Fatal("fixed ends")
	}
}
