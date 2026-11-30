package monitor

import (
	"math"
	"time"
)

// Category is the time-window availability of one category: the internet
// connection, one reference site or one of the user's websites.
type Category struct {
	Category                string   `json:"category"`
	URL                     *string  `json:"url"`
	Measures                int      `json:"measures"`
	MeasuresOK              int      `json:"measures_ok"`
	MeasuresFailed          int      `json:"measures_failed"`
	Inconclusive            int      `json:"inconclusive"`
	Incidents               int      `json:"incidents"`
	ObservedSeconds         int64    `json:"observed_seconds"`
	DowntimeSeconds         int64    `json:"downtime_seconds"`
	TimeWithoutIncidentsPct *float64 `json:"time_without_incidents_pct"`
	IncidentsPer1000OK      *float64 `json:"incidents_per_1000_ok"`
	FirstCheckedAt          *string  `json:"first_checked_at"`
	LastCheckedAt           *string  `json:"last_checked_at"`
	ReferenceTotal          *int     `json:"reference_total,omitempty"`
	// Missed: the checks that were due in the window but not made (imon
	// not running, computer off or asleep, no network...): inconclusive.
	Missed int `json:"missed_checks,omitempty"`
}

// Shares are the checks of a category in a window: made and missed, and how
// many were UP (OK), DOWN (failed) and INCONCLUSIVE (missed included).
type Shares struct {
	Total, Up, Down, Inconclusive, Missed int
}

// Pct is n as a percentage of the total.
func (x Shares) Pct(n int) float64 {
	if x.Total == 0 {
		return 0
	}
	return Round(100*float64(n)/float64(x.Total), 2)
}

// Shares of the category's checks.
func (c Category) Shares() Shares {
	return Shares{Total: c.Measures + c.Missed, Up: c.MeasuresOK, Down: c.MeasuresFailed, Inconclusive: c.Inconclusive + c.Missed,
		Missed: c.Missed}
}

// URLString is the category URL ("" for the internet).
func (c Category) URLString() string {
	if c.URL == nil {
		return ""
	}
	return *c.URL
}

// AvailabilitySummary totals the user's websites.
type AvailabilitySummary struct {
	Sites                   int      `json:"sites"`
	TimeWithoutIncidentsPct *float64 `json:"time_without_incidents_pct"`
	DowntimeSeconds         int64    `json:"downtime_seconds"`
	Incidents               int      `json:"incidents"`
	Measures                int      `json:"measures"`
	MeasuresOK              int      `json:"measures_ok"`
	MeasuresFailed          int      `json:"measures_failed"`
	Inconclusive            int      `json:"inconclusive"`
	IncidentsPer1000OK      *float64 `json:"incidents_per_1000_ok"`
	Missed                  int      `json:"missed_checks,omitempty"`
}

// Shares of the checks of the user's websites.
func (x AvailabilitySummary) Shares() Shares {
	return Shares{Total: x.Measures + x.Missed, Up: x.MeasuresOK, Down: x.MeasuresFailed, Inconclusive: x.Inconclusive + x.Missed,
		Missed: x.Missed}
}

// Availability is the report for a time window: % of time without incidents
// and incidents vs. measures without incidents, for the internet connection,
// each reference site and each of the user's websites.
type Availability struct {
	GeneratedAt string              `json:"generated_at"`
	Window      Window              `json:"window"`
	Internet    Category            `json:"internet"`
	Reference   []Category          `json:"reference"`
	Sites       []Category          `json:"sites"`
	Summary     AvailabilitySummary `json:"summary"`
	// NotMonitoredSeconds: the time of the window imon could not monitor
	// (Gaps, clipped to the window); left out of every measure above.
	NotMonitoredSeconds int64 `json:"not_monitored_seconds,omitempty"`
	Gaps                []Gap `json:"gaps,omitempty"`
	// Every: the check interval (seconds) at the end of the window, when known.
	Every int64 `json:"check_interval_seconds,omitempty"`
}

type statePoint struct {
	t     time.Time
	avail bool
}

func mustParse(ts string) (time.Time, bool) {
	t, ok, err := ParseTimestamp(ts)
	return t, ok && err == nil
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// availAcc computes the time-based availability of one category inside a
// window in a single pass over its checks. A check's state holds until the
// next conclusive check; inconclusive checks do not change the state.
type availAcc struct {
	measures, ok, failed, inconclusive int
	firstAt, lastAt                    int64
	seen                               bool
	points                             []statePoint // state transitions
	state                              int8         // -1 unknown, 0 down, 1 up
	// gaps (not monitored) cut the timeline: the state is unknown from a
	// gap until the next conclusive check, which always starts a new point
	gaps      []span2
	gi        int   // first gap not yet passed
	lastCheck int64 // time of the last check (or of the state before the window)
	force     bool  // a gap came since the last point: the next conclusive check adds one
}

func newAvailAcc(gaps []span2) *availAcc {
	return &availAcc{state: -1, gaps: gaps, lastCheck: -1 << 62}
}

func boolState(b bool) int8 {
	if b {
		return 1
	}
	return 0
}

// previous sets the state at the window start (the last conclusive check
// before it, made at prevAt) - unless a gap came in between: then the state
// at the start is unknown.
func (a *availAcc) previous(start time.Time, avail bool, prevAt int64) {
	for _, g := range a.gaps {
		if g.from >= prevAt && g.from < start.Unix() {
			a.lastCheck = prevAt
			return
		}
	}
	a.points = append(a.points, statePoint{start, avail})
	a.state = boolState(avail)
	a.lastCheck = prevAt
}

// passGaps notes the gaps that started before at.
func (a *availAcc) passGaps(at int64) {
	for a.gi < len(a.gaps) && a.gaps[a.gi].from < at {
		if a.gaps[a.gi].to > a.lastCheck {
			a.force = true
		}
		a.gi++
	}
}

func (a *availAcc) add(at int64, avail, inconclusive bool) {
	a.passGaps(at)
	a.lastCheck = at
	a.measures++
	if !a.seen {
		a.firstAt, a.seen = at, true
	}
	a.lastAt = at
	if avail {
		a.ok++
	}
	if inconclusive {
		a.inconclusive++
		return
	}
	if !avail {
		a.failed++
	}
	if a.state != boolState(avail) || a.force {
		a.points = append(a.points, statePoint{time.Unix(at, 0).UTC(), avail})
		a.state = boolState(avail)
		a.force = false
	}
}

// knownUntil is where the known part of a segment starting at from ends:
// the next gap (after it the state is unknown until the next check).
func (a *availAcc) knownUntil(from, end time.Time) time.Time {
	for _, g := range a.gaps {
		if g.from >= from.Unix() && g.from < end.Unix() {
			return time.Unix(g.from, 0).UTC()
		}
	}
	return end
}

// firstTime is the time of the first check (or def when there is none).
func (a *availAcc) firstTime(def time.Time) time.Time {
	if !a.seen {
		return def
	}
	return time.Unix(a.firstAt, 0).UTC()
}

func (a *availAcc) finish(url *string, start, end time.Time, category string) Category {
	c := Category{Category: category, URL: url, Measures: a.measures, MeasuresOK: a.ok, MeasuresFailed: a.failed,
		Inconclusive: a.inconclusive}
	if a.seen {
		c.FirstCheckedAt = S(ISO(time.Unix(a.firstAt, 0)))
		c.LastCheckedAt = S(ISO(time.Unix(a.lastAt, 0)))
	}
	points := a.points
	if len(points) == 0 {
		return c
	}
	observedStart := maxTime(points[0].t, start)
	observedEnd := maxTime(end, observedStart)
	downtime, observed := 0.0, 0.0
	incidents := 0
	inIncident := false
	for i, p := range points {
		segStart := maxTime(p.t, observedStart)
		segEnd := observedEnd
		if i+1 < len(points) {
			segEnd = points[i+1].t
		}
		segEnd = minTime(segEnd, observedEnd)
		if len(a.gaps) > 0 && segEnd.After(segStart) {
			segEnd = a.knownUntil(segStart, segEnd) // not monitored from the next gap on
		}
		if segEnd.After(segStart) {
			observed += segEnd.Sub(segStart).Seconds()
		}
		if !p.avail {
			if !inIncident {
				incidents++
				inIncident = true
			}
			if segEnd.After(segStart) {
				downtime += segEnd.Sub(segStart).Seconds()
			}
		} else {
			inIncident = false
		}
	}
	var pct float64
	if observed > 0 {
		pct = Round(100*(observed-downtime)/observed, 2)
	} else if inIncident { // first check happened just now: the state so far is the whole story
		pct = 0
	} else {
		pct = 100
	}
	c.Incidents = incidents
	c.ObservedSeconds = int64(math.RoundToEven(observed))
	c.DowntimeSeconds = int64(math.RoundToEven(downtime))
	c.TimeWithoutIncidentsPct = F(pct)
	if a.ok > 0 {
		c.IncidentsPer1000OK = F(Round(1000*float64(incidents)/float64(a.ok), 2))
	}
	return c
}

// BuildAvailability builds the report for a time window (a preset period or a
// custom since/until). Every registered website is listed, even before its
// first check. urls limits the websites reported. A zero nowT means now.
func BuildAvailability(store *Store, period, since, until string, urls []string, nowT time.Time) (*Availability, error) {
	if nowT.IsZero() {
		nowT = now()
	}
	nowT = nowT.UTC()
	window, err := ResolvePeriod(period, since, until, nowT)
	if err != nil {
		return nil, err
	}
	var start time.Time
	hasStart := window.Start != nil
	if hasStart {
		start, _ = mustParse(*window.Start)
	}
	// Compute against the real clock (not truncated to seconds) so a check
	// made in the current second still yields an observation, and never
	// extend into the future.
	end, _ := mustParse(window.End)
	if window.End == ISO(nowT) {
		end = nowT
	} else {
		end = minTime(end, nowT)
	}
	lo, hi, err := bounds(window.StartOr(""), window.End)
	if err != nil {
		return nil, err
	}

	s := store
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx := siteIndex{sites: s.sitesLocked(""), kinds: map[string]string{}}
	for _, st := range idx.sites {
		idx.kinds[st.URL] = st.Kind
	}
	targets := urls
	if len(targets) == 0 {
		targets = idx.urls(KindUser)
	}
	var filtered []string
	for _, u := range targets {
		if idx.kindOf(u) == KindUser {
			filtered = append(filtered, u)
		}
	}
	targets = filtered

	// Periods imon could not monitor (gaps) are left out of every measure.
	gapsLo := lo
	if gapsLo > -1<<61 {
		gapsLo -= 366 * 24 * 3600 // a gap between the check before the window and its start
	}
	gaps := s.gapSpansLocked(gapsLo, end.Unix())

	// Internet category: one "measure" per reference cycle.
	refCycles := s.cyclesInLocked(lo, hi)
	acc := newAvailAcc(gaps)
	if hasStart {
		if c := s.cycleBeforeLocked(lo); c != nil {
			acc.previous(minTime(start, end), c.refOK > 0, c.at)
		}
	}
	for _, c := range refCycles {
		acc.add(c.at, c.refOK > 0, false)
	}
	inetStart := end
	if hasStart {
		inetStart = start
	} else if len(refCycles) > 0 {
		inetStart = time.Unix(refCycles[0].at, 0).UTC()
	}
	if len(acc.points) > 0 && hasStart {
		acc.points[0].t = minTime(inetStart, end)
	}
	internet := acc.finish(nil, minTime(inetStart, end), end, "internet")
	inetTimes := s.cycleTimesLocked(lo, hi)
	internet.Missed = missedCount(s.missedLocked("", inetTimes, lo, end.Unix()))
	refTotal := len(idx.urls(KindReference))
	internet.ReferenceTotal = &refTotal

	// scan feeds the checks of u in the window (after the one just before it).
	scan := func(u string, acc *availAcc, win *cycleWindow, siteStart func(*availAcc) time.Time) {
		sr := s.byURL[u]
		var recs []rec
		if sr != nil {
			i, j := span(sr.recs, lo, hi)
			recs = sr.recs[i:j]
		}
		var prev *rec
		if hasStart {
			prev = s.lastBeforeLocked(u, lo)
		}
		if prev != nil && !(win != nil && win.inconclusive(prev)) {
			acc.previous(start, prev.avail, prev.at) // prev exists only with a window start
		}
		for k := range recs {
			r := &recs[k]
			acc.add(r.at, r.avail, win != nil && win.inconclusive(r))
		}
		if prev != nil && len(acc.points) > 0 && acc.points[0].t.IsZero() {
			acc.points[0].t = siteStart(acc)
		}
	}
	startOf := func(a *availAcc) time.Time {
		if hasStart {
			return start
		}
		return minTime(a.firstTime(end), end)
	}

	// Each reference site on its own, so an unreliable one can be spotted and
	// substituted. Reference sites are never "inconclusive".
	reference := []Category{}
	refWin := &cycleWindow{s: s, all: true} // only checks this computer blocked are inconclusive
	for _, u := range idx.urls(KindReference) {
		a := newAvailAcc(gaps)
		scan(u, a, refWin, startOf)
		c := a.finish(S(u), startOf(a), end, "reference")
		c.Missed = s.siteMissedLocked(u, lo, hi, end.Unix(), true)
		reference = append(reference, c)
	}

	// The internet state per cycle classifies website failures; it has to
	// cover each site's previous check too, so it starts a bit earlier.
	inetLo := int64(-1 << 62)
	if hasStart {
		inetLo = lo
		for _, u := range targets {
			if p := s.lastBeforeLocked(u, lo); p != nil && p.at < inetLo {
				inetLo = p.at
			}
		}
	}
	win := &cycleWindow{s: s, lo: inetLo, hi: hi}

	sites := []Category{}
	for _, u := range targets {
		sr := s.byURL[u]
		if _, registered := idx.kinds[u]; !registered {
			if sr == nil {
				continue // unknown URL without history: nothing to report
			}
			if i, j := span(sr.recs, lo, hi); i == j {
				continue
			}
		}
		a := newAvailAcc(gaps)
		scan(u, a, win, startOf)
		c := a.finish(S(u), startOf(a), end, "website")
		_, registered := idx.kinds[u]
		c.Missed = s.siteMissedLocked(u, lo, hi, end.Unix(), registered)
		sites = append(sites, c)
	}

	var observed, downtime int64
	sum := AvailabilitySummary{Sites: len(sites)}
	for _, x := range sites {
		if x.TimeWithoutIncidentsPct != nil {
			observed += x.ObservedSeconds
			downtime += x.DowntimeSeconds
		}
		sum.MeasuresOK += x.MeasuresOK
		sum.Incidents += x.Incidents
		sum.Measures += x.Measures
		sum.MeasuresFailed += x.MeasuresFailed
		sum.Inconclusive += x.Inconclusive
		sum.Missed += x.Missed
	}
	sum.DowntimeSeconds = downtime
	if observed > 0 {
		sum.TimeWithoutIncidentsPct = F(Round(100*float64(observed-downtime)/float64(observed), 2))
	}
	if sum.MeasuresOK > 0 {
		sum.IncidentsPer1000OK = F(Round(1000*float64(sum.Incidents)/float64(sum.MeasuresOK), 2))
	}
	out := &Availability{
		GeneratedAt: NowISO(), Window: window, Internet: internet, Reference: reference, Sites: sites, Summary: sum,
		Every: s.everyAtLocked(end.Unix()),
	}
	if out.Every == 0 {
		out.Every = s.usualSpacingAtLocked(end.Unix())
	}
	// the gaps inside the window (from the first check on, for "all time")
	winStart := minTime(inetStart, end)
	for _, g := range s.gapsInLocked(winStart.Unix(), end.Unix()) {
		out.Gaps = append(out.Gaps, g.gap())
	}
	for _, sp := range gaps {
		a, b := maxTime(time.Unix(sp.from, 0).UTC(), winStart), minTime(time.Unix(sp.to, 0).UTC(), end)
		if b.After(a) {
			out.NotMonitoredSeconds += int64(b.Sub(a).Seconds() + 0.5)
		}
	}
	return out, nil
}
