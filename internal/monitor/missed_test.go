package monitor

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// fiveMinutes records cycles every 5 minutes at the given minutes (after T0).
func fiveMinutes(t *testing.T, s *Store, minutes ...int) {
	t.Helper()
	for _, m := range minutes {
		record(t, s, fmt.Sprintf("c%03d", m), res("http://ref", true, at(m)), res("http://site", m != 10, at(m)))
	}
}

func setNow(t *testing.T, when time.Time) {
	old := now
	now = func() time.Time { return when }
	t.Cleanup(func() { now = old })
}

func TestMissedChecksOfAClosedImon(t *testing.T) {
	s := memStore(t)
	addSite(t, s, "http://ref", KindReference)
	addSite(t, s, "http://site", KindUser)
	if _, err := s.StartAudit(atT(0), 5*time.Minute, time.Time{}); err != nil {
		t.Fatal(err)
	}
	// checks every 5 minutes until :15, imon closed, started again at :35
	fiveMinutes(t, s, 0, 5, 10, 15)
	s.RecordStop(atT(15).Add(20*time.Second), StopClosed)
	if _, err := s.StartAudit(atT(35), 5*time.Minute, time.Time{}); err != nil {
		t.Fatal(err)
	}
	fiveMinutes(t, s, 35, 40)
	setNow(t, atT(42))

	d, err := BuildDetails(s, "internet", "", at(0), at(42), 0, 0, "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range d.InetRows {
		got = append(got, r.CheckedAt[14:16]+" "+r.Result)
	}
	want := "40 UP,35 UP,30 NOT MONITORED,25 NOT MONITORED,20 NOT MONITORED,15 UP,10 UP,05 UP,00 UP"
	if strings.Join(got, ",") != want || d.Total != 9 {
		t.Fatalf("%d %s", d.Total, strings.Join(got, ","))
	}
	if r := d.InetRows[2]; !r.Missed || r.Note != ReasonClosed || r.Sites[0].Error == nil || *r.Sites[0].Error != MissedCheckError {
		t.Fatalf("%+v", r)
	}
	if d.Counts != (DetailCounts{Up: 6, Down: 0, Inconclusive: 3, Missed: 3}) {
		t.Fatalf("%+v", d.Counts)
	}
	// filters and pages
	if d, _ = BuildDetails(s, "internet", "", at(0), at(42), 0, 0, "inconclusive", time.Time{}); d.Total != 3 || !d.InetRows[0].Missed {
		t.Fatalf("%+v", d)
	}
	if d, _ = BuildDetails(s, "internet", "", at(0), at(42), 0, 0, "not-monitored", time.Time{}); d.Total != 3 || !d.InetRows[0].Missed {
		t.Fatalf("%+v", d)
	}
	if d, _ = BuildDetails(s, "internet", "", at(0), at(42), 0, 0, "up,not-monitored", time.Time{}); d.Total != 9 {
		t.Fatal(d.Total)
	}
	if d, _ = BuildDetails(s, "internet", "", at(0), at(42), 0, 0, "up", time.Time{}); d.Total != 6 {
		t.Fatal(d.Total)
	}
	if d, _ = BuildDetails(s, "internet", "", at(0), at(42), 2, 2, "", time.Time{}); d.Total != 9 || len(d.InetRows) != 2 ||
		d.InetRows[0].CheckedAt != at(30) || d.InetRows[1].CheckedAt != at(25) {
		t.Fatalf("%+v", d.InetRows)
	}
	// a website: its own checks, FAIL at :10, the missed ones
	d, _ = BuildDetails(s, "http://site", "", at(0), at(42), 0, 0, "", time.Time{})
	if d.Total != 9 || d.SiteRows[3].Result != "NOT MONITORED" || !d.SiteRows[3].Missed || *d.SiteRows[3].Error != "Not checked: "+ReasonClosed {
		t.Fatalf("%+v", d.SiteRows)
	}
	if d.Counts != (DetailCounts{Up: 5, Down: 1, Inconclusive: 3, Missed: 3}) {
		t.Fatalf("%+v", d.Counts)
	}
	if d, _ = BuildDetails(s, "http://site", "", at(0), at(42), 0, 0, "fail", time.Time{}); d.Total != 1 {
		t.Fatal(d.Total)
	}
	// several results at once; inconclusive: only checks made
	for filter, want := range map[string]int{"inconclusive": 0, "not-monitored": 3, "fail,not-monitored": 4, "ok,fail": 6, "OK, Fail,inconclusive,not-monitored": 9} {
		if d, err = BuildDetails(s, "http://site", "", at(0), at(42), 0, 0, filter, time.Time{}); err != nil || d.Total != want {
			t.Fatal(filter, d.Total, err)
		}
	}
	if _, err = BuildDetails(s, "http://site", "", at(0), at(42), 0, 0, "ok,sometimes", time.Time{}); err == nil {
		t.Fatal("accepted an unknown result")
	}
	// the report: shares of UP / DOWN / INCONCLUSIVE checks
	a, err := BuildAvailability(s, "", at(0), at(42), nil, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if sh := a.Internet.Shares(); sh != (Shares{Total: 9, Up: 6, Down: 0, Inconclusive: 3, Missed: 3}) || sh.Pct(3) != 33.33 {
		t.Fatalf("%+v", sh)
	}
	if sh := a.Summary.Shares(); sh != (Shares{Total: 9, Up: 5, Down: 1, Inconclusive: 3, Missed: 3}) || a.Every != 300 {
		t.Fatalf("%+v %d", sh, a.Every)
	}
	// imon closed again now: the checks due since then are missed too
	s.RecordStop(atT(40).Add(10*time.Second), StopClosed)
	setNow(t, atT(62))
	a, _ = BuildAvailability(s, "", at(0), at(62), nil, time.Time{})
	if a.Internet.Missed != 6 { // :20 :25 :30, then :45 :50 :55 (:60 is not half an interval late yet)
		t.Fatal(a.Internet.Missed)
	}
	setNow(t, atT(63))
	d, _ = BuildDetails(s, "internet", "", at(0), at(63), 1, 0, "", time.Time{})
	if d.InetRows[0].CheckedAt != at(60) || d.InetRows[0].Note != ReasonClosed {
		t.Fatalf("%+v", d.InetRows[0])
	}
}

func TestMissedChecksFollowTheInterval(t *testing.T) {
	s := memStore(t)
	addSite(t, s, "http://ref", KindReference)
	addSite(t, s, "http://site", KindUser)
	s.StartAudit(atT(0), 5*time.Minute, time.Time{})
	fiveMinutes(t, s, 0, 5)
	s.RecordInterval(atT(6), time.Minute) // every minute from :06
	fiveMinutes(t, s, 6, 7, 12)           // :08 .. :11 missed (due after the check at :07)
	setNow(t, atT(12))
	a, _ := BuildAvailability(s, "", at(0), at(12), nil, time.Time{})
	if a.Internet.Missed != 4 || a.Every != 60 {
		t.Fatal(a.Internet.Missed, a.Every)
	}
	// a longer interval from :13: the check due at :14 under the old one is
	// missed, then one an hour later
	s.RecordInterval(atT(13), time.Hour)
	fiveMinutes(t, s, 50)
	setNow(t, atT(50))
	if a, _ = BuildAvailability(s, "", at(0), at(50), nil, time.Time{}); a.Internet.Missed != 4 { // only :08 .. :11
		t.Fatal("a longer interval", a.Internet.Missed)
	}
	fiveMinutes(t, s, 150) // next check 1h40m after :50 (due 1:50 + half an hour of slack): 1 missed
	setNow(t, atT(150))
	if a, _ = BuildAvailability(s, "", at(0), at(150), nil, time.Time{}); a.Internet.Missed != 5 {
		t.Fatal("an hour late", a.Internet.Missed)
	}
	// a check a little late is not missed; half an interval late is
	s2 := memStore(t)
	addSite(t, s2, "http://ref", KindReference)
	s2.StartAudit(atT(0), 10*time.Minute, time.Time{})
	record(t, s2, "a", res("http://ref", true, at(0)))
	record(t, s2, "b", res("http://ref", true, at(14)))
	record(t, s2, "c", res("http://ref", true, at(30)))
	setNow(t, atT(30))
	if a, _ := BuildAvailability(s2, "", at(0), at(30), nil, time.Time{}); a.Internet.Missed != 1 { // due :24, came :30
		t.Fatal(a.Internet.Missed)
	}
	if runs := s2.missedLocked("", []int64{atT(14).Unix(), atT(30).Unix()}, atT(0).Unix(), atT(30).Unix()); len(runs) != 1 ||
		runs[0].first != atT(24).Unix() {
		t.Fatalf("%+v", runs)
	}
}

func TestMissedChecksOfOlderHistories(t *testing.T) {
	// no interval recorded and no period not monitored (imon 2): nothing is guessed
	s := memStore(t)
	addSite(t, s, "http://ref", KindReference)
	addSite(t, s, "http://site", KindUser)
	fiveMinutes(t, s, 0, 5, 10, 15, 35, 40)
	setNow(t, atT(42))
	a, _ := BuildAvailability(s, "", at(0), at(42), nil, time.Time{})
	if a.Internet.Missed != 0 || a.Summary.Missed != 0 || a.Every != 300 {
		t.Fatal(a.Internet.Missed, a.Summary.Missed, a.Every)
	}
	// imon 3.0 recorded the period it was closed, not the interval: the
	// usual spacing of the checks tells what was missed
	if err := s.AddGap(atT(15), atT(35), ReasonClosed); err != nil {
		t.Fatal(err)
	}
	a, _ = BuildAvailability(s, "", at(0), at(42), nil, time.Time{})
	if a.Internet.Missed != 3 || a.Summary.Missed != 3 {
		t.Fatal(a.Internet.Missed, a.Summary.Missed)
	}
	// the period before the first check is not missed
	a, _ = BuildAvailability(s, "", ISO(atT(-600)), at(42), nil, time.Time{})
	if a.Internet.Missed != 3 {
		t.Fatal(a.Internet.Missed)
	}
	// a window starting in the middle of the missed checks counts only those in it
	a, _ = BuildAvailability(s, "", at(22), at(42), nil, time.Time{})
	if a.Internet.Missed != 2 { // :25 :30
		t.Fatal(a.Internet.Missed)
	}
}

func TestEachWebsiteOnItsOwnSchedule(t *testing.T) {
	ref, fast, slow := newTarget(t), newTarget(t), newTarget(t)
	s := memStore(t)
	addSite(t, s, ref.URL, KindReference)
	addSite(t, s, fast.URL, KindUser)
	addSite(t, s, slow.URL, KindUser)
	if err := s.SetSiteInterval(slow.URL, 5); err == nil {
		t.Fatal("5 seconds accepted")
	}
	if err := s.SetSiteInterval(ref.URL, 60); err == nil {
		t.Fatal("a reference site has its own interval")
	}
	// the internet every 100 ms, the slow website 4 times less often
	m, _ := NewActiveMonitor(s, nil, 100*time.Millisecond, time.Second, nil)
	s.mu.Lock()
	for i := range s.sites {
		if s.sites[i].URL == slow.URL {
			s.sites[i].IntervalSeconds = 1 // (below the minimum, for the test)
		}
	}
	s.mu.Unlock()
	m.Interval = 250 * time.Millisecond
	m.Start()
	time.Sleep(2300 * time.Millisecond)
	m.Stop(time.Second)
	count := func(u string) int { n, _ := s.Count(Query{URL: u}); return n }
	if r, f, sl := count(ref.URL), count(fast.URL), count(slow.URL); f < 7 || r < f || sl < 2 || sl > 4 || sl >= f {
		t.Fatal("checks:", r, f, sl)
	}
	if due := m.NextDue(); due.IsZero() {
		t.Fatal("no next check")
	}
}

func TestMissedChecksOfWebsitesWithTheirOwnInterval(t *testing.T) {
	s := memStore(t)
	addSite(t, s, "http://ref", KindReference)
	addSite(t, s, "http://site", KindUser)
	s.StartAudit(atT(0), 5*time.Minute, time.Time{})
	setNow(t, atT(0))
	if err := s.SetSiteInterval("http://site", 3600); err != nil {
		t.Fatal(err)
	}
	// the internet every 5 minutes, the website every hour
	for m := 0; m <= 125; m += 5 {
		rs := []Result{res("http://ref", true, at(m))}
		if m%60 == 0 {
			rs = append(rs, res("http://site", true, at(m)))
		}
		record(t, s, fmt.Sprintf("c%d", m), rs...)
	}
	setNow(t, atT(126))
	a, _ := BuildAvailability(s, "", at(0), at(126), nil, time.Time{})
	if a.Internet.Missed != 0 || a.Sites[0].Missed != 0 || a.Sites[0].Measures != 3 {
		t.Fatal(a.Internet.Missed, a.Sites[0].Missed, a.Sites[0].Measures)
	}
	// back to every 5 minutes from 2:10: the checks of the website are then due with the internet's
	s.SetSiteInterval("http://site", 0)
	for m := 130; m <= 150; m += 5 {
		record(t, s, fmt.Sprintf("d%d", m), res("http://ref", true, at(m)))
	}
	setNow(t, atT(151))
	a, _ = BuildAvailability(s, "", at(0), at(151), nil, time.Time{})
	if a.Sites[0].Missed < 4 {
		t.Fatal("missed with the internet's interval", a.Sites[0].Missed)
	}
	// the interval survives a restart (recorded in the history)
	if d, _ := BuildDetails(s, "http://site", "", at(0), at(126), 0, 0, "not-monitored", time.Time{}); d.Total != 0 {
		t.Fatal("hourly checks counted as missed", d.Total)
	}
}

func TestPruningKeepsTheInterval(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	addSite(t, s, "http://ref", KindReference)
	addSite(t, s, "http://site", KindUser)
	day := 24 * 60
	s.StartAudit(atT(0), 5*time.Minute, time.Time{})
	setNow(t, atT(0))
	s.SetSiteInterval("http://site", 3600)
	for _, m := range []int{0, day, 2 * day, 2*day + 60} {
		record(t, s, fmt.Sprintf("c%d", m), res("http://ref", true, at(m)), res("http://site", true, at(m)))
	}
	if n, err := s.PruneBefore(atT(2 * day)); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	s.Close()
	again, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	again.mu.RLock()
	defer again.mu.RUnlock()
	if again.everyForLocked("", atT(2*day+30).Unix()) != 300 || again.everyForLocked("http://site", atT(2*day+30).Unix()) != 3600 {
		t.Fatal("the intervals were lost with the old days", again.intervals, again.siteIntervals)
	}
}
