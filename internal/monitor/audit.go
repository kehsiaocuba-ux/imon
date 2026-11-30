package monitor

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// The history is also an audit of the monitoring itself: whenever imon
// could not check - it was closed, the computer was off or asleep, not
// connected to any network, a security program blocked the checks, or the
// computer was too busy - that period is recorded as a Gap with its reason.
// Gaps are inconclusive for everything: reports leave them out of the
// measured time ("not monitored") instead of assuming the last state went on.

// Reasons of the gaps (the texts the user reads).
const (
	ReasonClosed    = "imon was closed"
	ReasonUpdate    = "imon was being updated or reinstalled"
	ReasonUninstall = "imon was uninstalled"
	ReasonShutdown  = "The computer was shut down or restarted"
	ReasonSignOut   = "The user signed out of the computer"
	ReasonSystem    = "imon was stopped by the system (shutdown, restart or sign-out)"
	ReasonPowerOff  = "The computer was turned off or restarted (a power cut, a forced shutdown or a system failure: imon could not record it)"
	ReasonNotRun    = "imon was not running (it was ended without being closed, or it failed)"
	ReasonNoRecord  = "imon was not running (the imon version used then did not record why: it was closed, updated, or the computer was off)"
	ReasonAsleep    = "The computer was asleep (sleep or hibernation)"
	ReasonBusy      = "imon could not check on time (the computer was too busy, or imon was paused)"
	ReasonNoNetwork = "The computer was not connected to any network (cable unplugged, Wi-Fi off or airplane mode)"
	ReasonBlocked   = "A security program on this computer blocked imon's connections (firewall or antivirus)"
)

// Stop reasons saved when imon closes normally (RecordStop).
const (
	StopClosed    = "closed"    // the user closed imon
	StopUpdate    = "update"    // the installer closed imon
	StopUninstall = "uninstall" // the uninstaller closed imon
	StopShutdown  = "shutdown"  // the computer shuts down or restarts
	StopSignOut   = "signout"   // the user signs out
	StopSystem    = "system"    // stopped by the system (SIGTERM)
)

var stopReasons = map[string]string{StopClosed: ReasonClosed, StopUpdate: ReasonUpdate, StopUninstall: ReasonUninstall, StopShutdown: ReasonShutdown,
	StopSignOut: ReasonSignOut, StopSystem: ReasonSystem}

// LocalBlockError is the error of a check that this computer itself
// prevented (a firewall or antivirus refused the connection): inconclusive,
// not a failure of the site.
const LocalBlockError = "BlockedOnThisComputer"

// Gap is a period when imon could not monitor.
type Gap struct {
	From   string `json:"from"`
	To     string `json:"to,omitempty"` // "" while it goes on
	Reason string `json:"reason"`
}

// Seconds is the length of the gap (until now when it goes on).
func (g Gap) Seconds() int64 {
	from, _ := mustParse(g.From)
	to := now()
	if g.To != "" {
		to, _ = mustParse(g.To)
	}
	if d := to.Sub(from).Seconds(); d > 0 {
		return int64(d + 0.5)
	}
	return 0
}

type lineEvent struct {
	Type   string `json:"type"` // "start", "stop" or "interval"
	At     string `json:"at"`
	Reason string `json:"reason,omitempty"`
	Every  int64  `json:"every,omitempty"` // the check interval (seconds) from then on
	// URL: the interval of this website only (Every 0: as often as the internet)
	URL string `json:"url,omitempty"`
}

// gapRec is a gap in memory.
type gapRec struct {
	from, to int64 // to == 0: open (goes on)
	reason   string
}

// span2 is a time interval [from, to) in unix seconds.
type span2 struct{ from, to int64 }

func (s *Store) applyGap(g *Gap) {
	from, ok := mustParse(g.From)
	if !ok {
		return
	}
	r := gapRec{from: from.Unix(), reason: g.Reason}
	if g.To != "" {
		if to, ok := mustParse(g.To); ok && !to.Before(from) {
			r.to = to.Unix()
		}
	}
	// a complete record replaces the open one with the same start; the same
	// record twice is kept once
	for i := range s.gaps {
		same := s.gaps[i].from == r.from
		if same && ((s.gaps[i].to == 0 && r.to != 0) || s.gaps[i] == r) {
			s.gaps[i] = r
			s.touch(max(r.from, r.to))
			return
		}
	}
	i := sort.Search(len(s.gaps), func(i int) bool { return s.gaps[i].from > r.from })
	s.gaps = append(s.gaps, gapRec{})
	copy(s.gaps[i+1:], s.gaps[i:])
	s.gaps[i] = r
	s.touch(max(r.from, r.to))
}

func (s *Store) applyEvent(e *lineEvent) {
	t, ok := mustParse(e.At)
	if !ok {
		return
	}
	switch {
	case e.URL != "":
		s.applySiteEvery(e.URL, t.Unix(), e.Every)
	case e.Every > 0:
		s.applyEvery(t.Unix(), e.Every)
	}
	if (e.Type == "start" || e.Type == "stop") && t.Unix() >= s.lastEventAt {
		s.lastEvent, s.lastEventAt = *e, t.Unix()
	}
	s.touch(t.Unix())
}

// touch records activity at unix time t.
func (s *Store) touch(t int64) {
	if t > s.lastActivity {
		s.lastActivity = t
	}
}

// writeAudit appends an audit line to the day file of t and applies it.
func (s *Store) writeAudit(l line, t time.Time) error {
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errClosed
	}
	if s.Dir != "" {
		if err := appendLine(filepath.Join(s.historyDir(), t.UTC().Format("2006-01-02")+".jsonl"), data); err != nil {
			return err
		}
	}
	if l.Gap != nil {
		s.applyGap(l.Gap)
	}
	if l.Event != nil {
		s.applyEvent(l.Event)
	}
	return nil
}

// AddGap records a finished gap.
func (s *Store) AddGap(from, to time.Time, reason string) error {
	if !to.After(from) {
		return nil
	}
	return s.writeAudit(line{Gap: &Gap{From: ISO(from), To: ISO(to), Reason: reason}}, from)
}

// OpenGap starts a gap that goes on (until CloseGap). An open gap with the
// same reason is kept; one with another reason is closed first.
func (s *Store) OpenGap(from time.Time, reason string) error {
	if g, ok := s.OpenGapNow(); ok {
		if g.Reason == reason {
			return nil
		}
		if err := s.CloseGap(from); err != nil {
			return err
		}
	}
	return s.writeAudit(line{Gap: &Gap{From: ISO(from), Reason: reason}}, from)
}

// CloseGap ends the open gap at to (nothing when there is none).
func (s *Store) CloseGap(to time.Time) error {
	g, ok := s.OpenGapNow()
	if !ok {
		return nil
	}
	from, _ := mustParse(g.From)
	if to.Before(from) {
		to = from
	}
	return s.writeAudit(line{Gap: &Gap{From: g.From, To: ISO(to), Reason: g.Reason}}, from)
}

// OpenGapNow returns the gap that goes on, if any.
func (s *Store) OpenGapNow() (Gap, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := len(s.gaps) - 1; i >= 0; i-- {
		if s.gaps[i].to == 0 {
			return s.gaps[i].gap(), true
		}
	}
	return Gap{}, false
}

func (g gapRec) gap() Gap {
	out := Gap{From: ISO(time.Unix(g.from, 0)), Reason: g.reason}
	if g.to != 0 {
		out.To = ISO(time.Unix(g.to, 0))
	}
	return out
}

// Gaps returns the gaps that overlap [since, until] (both optional), oldest first.
func (s *Store) Gaps(since, until string) ([]Gap, error) {
	lo, hi, err := bounds(since, until)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Gap
	for _, g := range s.gapsInLocked(lo, hi) {
		out = append(out, g.gap())
	}
	return out, nil
}

func (s *Store) gapsInLocked(lo, hi int64) []gapRec {
	var out []gapRec
	nowU := now().Unix()
	for _, g := range s.gaps {
		to := g.to
		if to == 0 {
			to = nowU
		}
		if g.from <= hi && to >= lo {
			out = append(out, g)
		}
	}
	return out
}

// gapSpansLocked returns the gaps overlapping [lo, hi] as merged intervals
// (open gaps end now), sorted.
func (s *Store) gapSpansLocked(lo, hi int64) []span2 {
	var out []span2
	nowU := now().Unix()
	for _, g := range s.gapsInLocked(lo, hi) {
		to := g.to
		if to == 0 {
			to = nowU
		}
		if n := len(out); n > 0 && g.from <= out[n-1].to {
			if to > out[n-1].to {
				out[n-1].to = to
			}
			continue
		}
		out = append(out, span2{g.from, to})
	}
	return out
}

// RecordStop notes that imon stops normally, and why (Stop... constants).
func (s *Store) RecordStop(at time.Time, reason string) error {
	return s.writeAudit(line{Event: &lineEvent{Type: "stop", At: ISO(at), Reason: reason}}, at)
}

// heartbeat is the last moment a running imon was seen alive (overwritten
// every minute): after a power cut it tells when imon stopped.
func (s *Store) heartbeatPath() string { return filepath.Join(s.Dir, "heartbeat.json") }

// Heartbeat writes the heartbeat file.
func (s *Store) Heartbeat(at time.Time) error {
	if s.Dir == "" {
		return nil
	}
	b, _ := json.Marshal(map[string]any{"at": ISO(at), "pid": os.Getpid()})
	return writeAtomic(s.heartbeatPath(), b)
}

func (s *Store) lastHeartbeat() int64 {
	if s.Dir == "" {
		return 0
	}
	b, err := os.ReadFile(s.heartbeatPath())
	if err != nil {
		return 0
	}
	var hb struct{ At string }
	if json.Unmarshal(b, &hb) != nil {
		return 0
	}
	t, ok := mustParse(hb.At)
	if !ok {
		return 0
	}
	return t.Unix()
}

// StartAudit is called when monitoring starts: it records why imon was not
// monitoring since its last activity - the reason saved when it stopped, or
// (without one) a power cut when the computer started after that, else an
// unexpected end - when at least one check (interval) was missed. It
// returns the gap recorded, if any.
func (s *Store) StartAudit(at time.Time, interval time.Duration, booted time.Time) (*Gap, error) {
	s.mu.RLock()
	last := s.lastActivity
	ev, evAt := s.lastEvent, s.lastEventAt
	audited := ev.Type != "" || len(s.gaps) > 0 // imon 3 or later ran on this history
	s.mu.RUnlock()
	hb := s.lastHeartbeat()
	if hb > last && hb <= at.Unix() {
		last = hb
	}
	audited = audited || hb > 0
	// a gap left open by a crash (e.g. while offline) ends when imon was last seen
	if g, ok := s.OpenGapNow(); ok {
		from, _ := mustParse(g.From)
		end := time.Unix(last, 0)
		if end.Before(from) {
			end = from
		}
		if err := s.CloseGap(end); err != nil {
			return nil, err
		}
	}
	var gap *Gap
	if last > 0 {
		from := time.Unix(last, 0).UTC()
		reason := ReasonNotRun
		switch {
		case ev.Type == "stop" && evAt >= last-1:
			from = time.Unix(evAt, 0).UTC()
			if r, ok := stopReasons[ev.Reason]; ok {
				reason = r
			} else {
				reason = ReasonClosed
			}
		case !booted.IsZero() && booted.Unix() > last:
			reason = ReasonPowerOff
		case !audited:
			reason = ReasonNoRecord
		}
		if at.Sub(from) > interval {
			g := Gap{From: ISO(from), To: ISO(at), Reason: reason}
			if err := s.AddGap(from, at, reason); err != nil {
				return nil, err
			}
			gap = &g
		}
	}
	if err := s.writeAudit(line{Event: &lineEvent{Type: "start", At: ISO(at), Every: int64(interval / time.Second)}}, at); err != nil {
		return gap, err
	}
	return gap, s.Heartbeat(at)
}

// covered reports whether recorded gaps already cover most of [from, to).
func (s *Store) covered(from, to time.Time) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	total := to.Sub(from).Seconds()
	if total <= 0 {
		return true
	}
	var in float64
	for _, sp := range s.gapSpansLocked(from.Unix(), to.Unix()) {
		a, b := max(sp.from, from.Unix()), min(sp.to, to.Unix())
		if b > a {
			in += float64(b - a)
		}
	}
	return in >= 0.8*total
}

// --- what this computer can do ------------------------------------------------------------

// NetworkUp reports whether this computer is connected to a network that
// could reach the internet: it asks the system for a route to public
// addresses (nothing is sent). A configured proxy counts as connected; when
// the system cannot tell, a network adapter that is up with an address does.
var NetworkUp = func() bool {
	for _, env := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		if os.Getenv(env) != "" {
			return true
		}
	}
	unknown := false
	for _, addr := range []string{"1.1.1.1:53", "8.8.8.8:53", "[2606:4700:4700::1111]:53"} {
		c, err := net.Dial("udp", addr)
		if err == nil {
			c.Close()
			return true
		}
		var errno syscall.Errno
		if !errors.As(err, &errno) || !unreachable(errno) {
			unknown = true // another error: the system could not tell
		}
	}
	return unknown && adapterUp()
}

// adapterUp reports whether a network adapter (not the loopback) is up and
// has a routable address.
func adapterUp() bool {
	ifs, err := net.Interfaces()
	if err != nil {
		return true // cannot tell: never stop monitoring on a guess
	}
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagRunning == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.IsGlobalUnicast() {
				return true
			}
		}
	}
	return false
}

// securityPrograms maps the process names of common security programs
// (lower case) to the product; BlockedReason names the ones running.
var securityPrograms = map[string]string{
	"nortonsecurity.exe": "Norton", "ns.exe": "Norton", "nortonui.exe": "Norton", "navw32.exe": "Norton", "norton360.exe": "Norton 360",
	"mcshield.exe": "McAfee", "mfemms.exe": "McAfee", "mcuicnt.exe": "McAfee", "mfevtps.exe": "McAfee",
	"avastsvc.exe": "Avast", "avastui.exe": "Avast", "avgsvc.exe": "AVG", "avgui.exe": "AVG",
	"avp.exe": "Kaspersky", "avpui.exe": "Kaspersky", "bdagent.exe": "Bitdefender", "vsserv.exe": "Bitdefender",
	"bdservicehost.exe": "Bitdefender", "ekrn.exe": "ESET", "egui.exe": "ESET", "savservice.exe": "Sophos",
	"sophosui.exe": "Sophos", "sophoshealth.exe": "Sophos", "mbamservice.exe": "Malwarebytes", "mbam.exe": "Malwarebytes",
	"wrsa.exe": "Webroot", "pccntmon.exe": "Trend Micro", "tmbmsrv.exe": "Trend Micro", "coreserviceshell.exe": "Trend Micro",
	"fsav32.exe": "F-Secure", "fshoster32.exe": "F-Secure", "cmdagent.exe": "Comodo", "cis.exe": "Comodo",
	"zlclient.exe": "ZoneAlarm", "zonealarm.exe": "ZoneAlarm", "glasswire.exe": "GlassWire", "simplewall.exe": "simplewall",
	"msmpeng.exe": "Microsoft Defender", "psanhost.exe": "Panda", "avguard.exe": "Avira", "avira.servicehost.exe": "Avira",
	"little snitch agent": "Little Snitch", "littlesnitch": "Little Snitch", "lulu": "LuLu", "intego": "Intego",
	"opensnitch-ui": "OpenSnitch", "opensnitchd": "OpenSnitch",
}

// BlockedReason is ReasonBlocked with the security programs running here.
func BlockedReason() string {
	seen := map[string]bool{}
	var found []string
	for _, p := range processNames() {
		if name, ok := securityPrograms[strings.ToLower(p)]; ok && !seen[name] {
			seen[name] = true
			found = append(found, name)
		}
	}
	if len(found) == 0 {
		return ReasonBlocked
	}
	sort.Strings(found)
	return ReasonBlocked + "; running here: " + strings.Join(found, ", ")
}
