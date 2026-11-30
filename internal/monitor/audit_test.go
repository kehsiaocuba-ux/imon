package monitor

import (
	"errors"
	"net"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// a store where the reference site and one website are checked every 10
// minutes from T0, with a gap (imon closed) from minute 15 to 45 and the
// website down at 45
func gapStore(t *testing.T) *Store {
	s := memStore(t)
	s.AddSite("http://ref", KindReference)
	s.AddSite("http://site", KindUser)
	for _, m := range []int{0, 10, 45, 55} {
		ok := m != 45
		if err := s.Record([]Result{res("http://ref", true, at(m)), res("http://site", ok, at(m))}, "c"+at(m)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddGap(atT(15), atT(45), ReasonClosed); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestGapsAreNotMonitored(t *testing.T) {
	s := gapStore(t)
	a, err := BuildAvailability(s, "", at(0), at(60), nil, atT(60))
	if err != nil {
		t.Fatal(err)
	}
	site := a.Sites[0]
	// known: 0-15 up, 45-55 down, 55-60 up = 30 minutes, 10 of them down
	if site.ObservedSeconds != 1800 || site.DowntimeSeconds != 600 || *site.TimeWithoutIncidentsPct != 66.67 || site.Incidents != 1 {
		t.Fatalf("%+v %v", site, *site.TimeWithoutIncidentsPct)
	}
	if a.Internet.ObservedSeconds != 1800 || *a.Internet.TimeWithoutIncidentsPct != 100 {
		t.Fatalf("%+v", a.Internet)
	}
	if a.NotMonitoredSeconds != 1800 || len(a.Gaps) != 1 || a.Gaps[0].Reason != ReasonClosed {
		t.Fatalf("%d %+v", a.NotMonitoredSeconds, a.Gaps)
	}
	// a window starting inside the gap: the state before it does not carry over
	b, _ := BuildAvailability(s, "", at(20), at(60), nil, atT(60))
	if b.Sites[0].ObservedSeconds != 900 || b.NotMonitoredSeconds != 1500 {
		t.Fatalf("%+v %d", b.Sites[0], b.NotMonitoredSeconds)
	}
	// a window after the gap, starting after a check: the state of that check holds
	c, _ := BuildAvailability(s, "", at(50), at(60), nil, atT(60))
	if c.Sites[0].ObservedSeconds != 600 || c.Sites[0].DowntimeSeconds != 300 || c.NotMonitoredSeconds != 0 {
		t.Fatalf("%+v", c.Sites[0])
	}
	// the same data without the gap: the old computation
	s2 := memStore(t)
	s2.AddSite("http://ref", KindReference)
	s2.AddSite("http://site", KindUser)
	for _, m := range []int{0, 10, 45, 55} {
		s2.Record([]Result{res("http://ref", true, at(m)), res("http://site", m != 45, at(m))}, "c"+at(m))
	}
	d, _ := BuildAvailability(s2, "", at(0), at(60), nil, atT(60))
	if d.Sites[0].ObservedSeconds != 3600 || d.Sites[0].DowntimeSeconds != 600 || d.NotMonitoredSeconds != 0 || d.Gaps != nil {
		t.Fatalf("%+v", d.Sites[0])
	}
}

func TestStartAuditReasons(t *testing.T) {
	interval := 5 * time.Minute
	fresh := func() *Store {
		s, err := OpenStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		s.AddSite("http://ref", KindReference)
		s.Record([]Result{res("http://ref", true, at(0))}, "c0")
		return s
	}
	// closed by the user: the gap starts when it closed
	s := fresh()
	s.RecordStop(atT(2), StopClosed)
	g, err := s.StartAudit(atT(120), interval, atT(-60))
	if err != nil || g == nil || g.Reason != ReasonClosed || g.From != at(2) || g.To != at(120) {
		t.Fatalf("%+v %v", g, err)
	}
	// no stop recorded, the computer started after imon was last seen: power off
	s = fresh()
	if g, _ := s.StartAudit(atT(120), interval, atT(100)); g == nil || g.Reason != ReasonPowerOff || g.From != at(0) {
		t.Fatalf("%+v", g)
	}
	// no stop, same boot: imon was ended
	s = fresh()
	s.writeAudit(line{Event: &lineEvent{Type: "start", At: at(0)}}, atT(0))
	if g, _ := s.StartAudit(atT(120), interval, atT(-100)); g == nil || g.Reason != ReasonNotRun {
		t.Fatalf("%+v", g)
	}
	// a history of imon 2 (no audit at all): why is unknown
	s = fresh()
	if g, _ := s.StartAudit(atT(120), interval, atT(-100)); g == nil || g.Reason != ReasonNoRecord {
		t.Fatalf("%+v", g)
	}
	// the heartbeat tells when imon was last alive
	s = fresh()
	s.Heartbeat(atT(30))
	if g, _ := s.StartAudit(atT(120), interval, atT(-100)); g == nil || g.From != at(30) {
		t.Fatalf("%+v", g)
	}
	// restarted quickly (no check missed): no gap
	s = fresh()
	s.RecordStop(atT(1), StopUpdate)
	if g, _ := s.StartAudit(atT(4), interval, atT(-100)); g != nil {
		t.Fatalf("%+v", g)
	}
	// a gap left open (offline) by a crash ends when imon was last seen
	s = fresh()
	s.OpenGap(atT(10), ReasonNoNetwork)
	s.Heartbeat(atT(60))
	if _, err := s.StartAudit(atT(120), interval, atT(-100)); err != nil {
		t.Fatal(err)
	}
	gaps, _ := s.Gaps("", "")
	if len(gaps) != 2 || gaps[0].Reason != ReasonNoNetwork || gaps[0].To != at(60) || gaps[1].From != at(60) || gaps[1].Reason != ReasonNotRun {
		t.Fatalf("%+v", gaps)
	}
	// everything survives a reload, the complete gap replacing the open one
	dir := s.Dir
	s.Close()
	again, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	gaps2, _ := again.Gaps("", "")
	if len(gaps2) != 2 || gaps2[0] != gaps[0] || gaps2[1] != gaps[1] {
		t.Fatalf("%+v", gaps2)
	}
	if _, open := again.OpenGapNow(); open {
		t.Fatal("a closed gap is open again")
	}
}

func TestAuditedCycles(t *testing.T) {
	s := memStore(t)
	s.Audit = true
	tg := newTarget(t)
	s.AddSite(tg.URL, KindReference)
	old := NetworkUp
	defer func() { NetworkUp = old }()
	NetworkUp = func() bool { return false }
	if _, err := CheckAll(s, NewChecker(time.Second)); !errors.Is(err, ErrNoNetwork) {
		t.Fatal(err)
	}
	if g, open := s.OpenGapNow(); !open || g.Reason != ReasonNoNetwork {
		t.Fatalf("%+v", g)
	}
	if n, _ := s.Count(Query{}); n != 0 {
		t.Fatal("checked without a network")
	}
	NetworkUp = func() bool { return true }
	if _, err := CheckAll(s, NewChecker(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, open := s.OpenGapNow(); open {
		t.Fatal("the gap did not end")
	}
	if n, _ := s.Count(Query{}); n != 1 {
		t.Fatal("not recorded")
	}
	// every check blocked by this computer: a gap, nothing recorded
	blocked := []Result{{URL: tg.URL, Error: LocalBlockError, CheckedAt: NowISO()}}
	if err := s.auditCycle(time.Now(), blocked); !errors.Is(err, ErrBlockedHere) {
		t.Fatal(err)
	}
	if g, open := s.OpenGapNow(); !open || !strings.HasPrefix(g.Reason, ReasonBlocked) {
		t.Fatalf("%+v", g)
	}
}

func TestLocalBlockIsInconclusive(t *testing.T) {
	if e := classifyError(&net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.EACCES)}, false, false); e != LocalBlockError {
		t.Fatal(e)
	}
	s := memStore(t)
	s.AddSite("http://ref", KindReference)
	s.AddSite("http://site", KindUser)
	// the reference site is blocked here: the internet is not "down"; the site blocked: inconclusive
	s.Record([]Result{{URL: "http://ref", Error: LocalBlockError, CheckedAt: at(0)}, res("http://ref2", true, at(0)),
		{URL: "http://site", Error: LocalBlockError, CheckedAt: at(0)}}, "c0")
	rep, _ := BuildReport(s, "", "", nil)
	if rep.Sites[0].Inconclusive != 1 || rep.Sites[0].Down != 0 || len(rep.Sites[0].Incidents) != 0 {
		t.Fatalf("%+v", rep.Sites[0])
	}
	if n, _ := s.Count(Query{Result: "inconclusive", PerCheckKind: true}); n != 2 {
		t.Fatal("inconclusive", n)
	}
	if n, _ := s.Count(Query{Result: "fail", PerCheckKind: true}); n != 0 {
		t.Fatal("fail", n)
	}
	if n, _ := s.Count(Query{Error: LocalBlockError}); n != 2 {
		t.Fatal("error filter", n)
	}
}

func TestLateCyclesAreGaps(t *testing.T) {
	s := memStore(t)
	s.Audit = true
	m := &ActiveMonitor{Store: s, Interval: 30 * time.Second, wake: make(chan struct{}, 1)}
	now := time.Now()
	m.auditWake(now.Add(-40*time.Second), now.Add(-10*time.Second), now) // a little late: nothing missed
	if gaps, _ := s.Gaps("", ""); len(gaps) != 0 {
		t.Fatalf("%+v", gaps)
	}
	m.auditWake(now.Add(-10*time.Minute), now.Add(-570*time.Second), now) // 9.5 minutes late: the checks were missed
	gaps, _ := s.Gaps("", "")
	if len(gaps) != 1 || gaps[0].Reason != ReasonBusy || gaps[0].Seconds() < 500 {
		t.Fatalf("%+v", gaps)
	}
	m.auditWake(now.Add(-10*time.Minute), now.Add(-570*time.Second), now) // already recorded
	if gaps, _ := s.Gaps("", ""); len(gaps) != 1 {
		t.Fatal("recorded twice")
	}
}

func TestMonitorWaitsForTheNetwork(t *testing.T) {
	s := memStore(t)
	s.Audit = true
	old, oldWait := NetworkUp, NetworkWait
	defer func() { NetworkUp, NetworkWait = old, oldWait }()
	NetworkUp = func() bool { return false }
	NetworkWait = time.Hour
	m, err := NewActiveMonitor(s, nil, time.Minute, time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Start()
	time.Sleep(50 * time.Millisecond)
	t0 := time.Now()
	m.Stop(5 * time.Second)
	if d := time.Since(t0); d > time.Second || m.Running() {
		t.Fatal("stopping waited for the network", d)
	}
	if m.Cycles() != 0 {
		t.Fatal("checked without a network")
	}
	// the network comes back during the wait: the cycle runs
	up := make(chan struct{})
	NetworkUp = func() bool {
		select {
		case <-up:
			return true
		default:
			return false
		}
	}
	m.Start()
	close(up)
	for i := 0; i < 100 && m.Cycles() == 0; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	m.Stop(time.Second)
	if m.Cycles() == 0 {
		t.Fatal("no cycle after the network came back")
	}
}

func TestNoRouteErrors(t *testing.T) {
	noRoute, other := syscall.ENETUNREACH, syscall.EACCES
	if runtime.GOOS == "windows" {
		noRoute, other = syscall.Errno(10051), syscall.Errno(10045) // WSAENETUNREACH; WSAEOPNOTSUPP (Wine)
	}
	if !unreachable(noRoute) || unreachable(other) {
		t.Fatal("no-route errors")
	}
	adapterUp() // must not fail, whatever the computer has
}
