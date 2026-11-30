package monitor

import (
	"sort"
	"time"
)

// Missed checks: imon checks on a schedule (every "interval"), so every
// check that should have been made but was not - imon was not running, the
// computer was off or asleep, there was no network... - is known. Reports
// list those missed checks (with the reason when it was
// recorded) as NOT MONITORED and count them as inconclusive, so the shares
// of UP / DOWN / INCONCLUSIVE checks of a period tell how much of it was
// really monitored.
//
// A check is missed when no check came within half an interval after the
// time it was due (the last check + the interval). The interval is the one
// in effect then: imon records it when monitoring starts and when it
// changes ("every" in the start / interval events). For histories of older
// versions, which did not record it, the usual spacing of the checks is
// used, and only where a period not monitored was recorded.

// ReasonUnknown explains a missed check without a recorded reason.
const ReasonUnknown = "imon did not check at this time (no record of why: it was late or not running, or the computer was off)"

// MissedCheckError is the error of the missed checks in lists and exports.
const MissedCheckError = "Not checked"

// everyRec is the interval in effect from at on.
type everyRec struct {
	at    int64
	every int64 // seconds
}

func (s *Store) applyEvery(at, every int64) {
	i := sort.Search(len(s.intervals), func(i int) bool { return s.intervals[i].at > at })
	s.intervals = append(s.intervals, everyRec{})
	copy(s.intervals[i+1:], s.intervals[i:])
	s.intervals[i] = everyRec{at, every}
}

// everyAtLocked is the recorded interval in effect at t (0: unknown).
func (s *Store) everyAtLocked(t int64) int64 {
	i := sort.Search(len(s.intervals), func(i int) bool { return s.intervals[i].at > t })
	if i == 0 {
		return 0
	}
	return s.intervals[i-1].every
}

func (s *Store) applySiteEvery(url string, at, every int64) {
	if s.siteIntervals == nil {
		s.siteIntervals = map[string][]everyRec{}
	}
	list := s.siteIntervals[url]
	i := sort.Search(len(list), func(i int) bool { return list[i].at > at })
	list = append(list, everyRec{})
	copy(list[i+1:], list[i:])
	list[i] = everyRec{at, every}
	s.siteIntervals[url] = list
}

// everyForLocked is the interval of the checks of url at t: its own, or
// (url "" - the internet -, or a website following it) the general one;
// 0: unknown.
func (s *Store) everyForLocked(url string, t int64) int64 {
	if url != "" {
		list := s.siteIntervals[url]
		if i := sort.Search(len(list), func(i int) bool { return list[i].at > t }); i > 0 && list[i-1].every > 0 {
			return list[i-1].every
		}
	}
	return s.everyAtLocked(t)
}

// changesLocked are the times in (a, b) when the interval of url changed.
func (s *Store) changesLocked(url string, a, b int64) []int64 {
	var out []int64
	add := func(list []everyRec) {
		for i := sort.Search(len(list), func(i int) bool { return list[i].at > a }); i < len(list) && list[i].at < b; i++ {
			out = append(out, list[i].at)
		}
	}
	add(s.intervals)
	if url != "" {
		add(s.siteIntervals[url])
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// RecordInterval notes a new check interval (when the user changes it).
func (s *Store) RecordInterval(at time.Time, interval time.Duration) error {
	return s.writeAudit(line{Event: &lineEvent{Type: "interval", At: ISO(at), Every: int64(interval / time.Second)}}, at)
}

// missedRun is a run of consecutive missed checks: n checks due at first,
// first+every, ... before the next check made (or the end of the period).
type missedRun struct {
	after        int64 // the check made before the run
	first, every int64
	n            int
}

func (m missedRun) at(k int) int64 { return m.first + int64(k)*m.every }

// gapOverlapsLocked reports whether a recorded period not monitored
// overlaps (lo, hi).
func (s *Store) gapOverlapsLocked(lo, hi int64) bool {
	i := sort.Search(len(s.gaps), func(i int) bool { return s.gaps[i].from >= hi })
	nowU := now().Unix()
	for j := i - 1; j >= 0 && j >= i-8; j-- {
		to := s.gaps[j].to
		if to == 0 {
			to = nowU
		}
		if to > lo {
			return true
		}
	}
	return false
}

// usualSpacingAtLocked is the usual time between the check cycles made
// just before t (the interval in effect then), or around t when there are
// too few before it.
func (s *Store) usualSpacingAtLocked(t int64) int64 {
	i := sort.Search(len(s.ordered), func(i int) bool { return s.ordered[i].at > t })
	collect := func(from, to int) []int64 {
		var times []int64
		for k := max(0, from); k < len(s.ordered) && k < to; k++ {
			if s.ordered[k].refTotal > 0 {
				times = append(times, s.ordered[k].at)
			}
		}
		return times
	}
	if times := collect(i-12, i); len(times) >= 4 {
		return usualSpacing(times)
	}
	return usualSpacing(collect(i-50, i+50))
}

// usualSpacing is the median time between consecutive checks (0: unknown).
func usualSpacing(times []int64) int64 {
	var d []int64
	for i := 1; i < len(times); i++ {
		if x := times[i] - times[i-1]; x >= MinIntervalSeconds/2 {
			d = append(d, x)
		}
	}
	if len(d) == 0 {
		return 0
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return d[len(d)/2]
}

// missedLocked lists the checks missed between the checks made at times
// (sorted; the first may be before lo: the check before the period) and
// until end, counting only those due in [lo, end). Nothing is missed
// before the first check ever made.
// url is the website (or reference site) they are of; "" for the internet.
func (s *Store) missedLocked(url string, times []int64, lo, end int64) []missedRun {
	if len(times) == 0 {
		return nil
	}
	var out []missedRun
	for i, a := range times {
		b := end
		if i+1 < len(times) {
			b = times[i+1]
		}
		if b <= a {
			continue
		}
		every := s.everyForLocked(url, a)
		if every > 0 {
			out = append(out, s.scheduledLocked(url, a, b, lo)...)
			continue
		}
		// an older history: only where a period not monitored was recorded
		if !s.gapOverlapsLocked(a, b) {
			continue
		}
		if every = s.usualSpacingAtLocked(a); every <= 0 {
			continue
		}
		// the check due at a+k*every is missed when none came before it + every/2
		d := b - a - every/2
		n := (d - 1) / every
		if n < 1 {
			continue
		}
		k0 := int64(1)
		if a+every < lo {
			k0 = (lo - a + every - 1) / every
		}
		if n < k0 {
			continue
		}
		// the interval is a guess: only the checks due while imon was known
		// not to be monitoring
		for _, sp := range s.gapSpansLocked(a, b) {
			kFrom := max(k0, (sp.from-a+every-1)/every)
			kTo := min(n, (sp.to-1-a)/every)
			if kTo >= kFrom {
				out = append(out, missedRun{after: a, first: a + kFrom*every, every: every, n: int(kTo - kFrom + 1)})
			}
		}
	}
	return out
}

// scheduledLocked lists the checks of url missed between the checks made
// at a and b. When the interval changes in between, imon schedules the next
// check from a with the new one: the checks due after the change follow it.
func (s *Store) scheduledLocked(url string, a, b, lo int64) []missedRun {
	var out []missedRun
	changes := s.changesLocked(url, a, b)
	segStart := a
	for i := 0; ; i++ {
		every := s.everyForLocked(url, segStart)
		segEnd := b
		if i < len(changes) {
			segEnd = changes[i]
		}
		if every > 0 {
			// the slots a+k*every due in [segStart, segEnd), in the period, and
			// not followed by a check within half an interval
			n := (b - a - every/2 - 1) / every
			kFrom := max(1, (segStart-a+every-1)/every, (lo-a+every-1)/every)
			kTo := min(n, (segEnd-1-a)/every)
			if kTo >= kFrom {
				out = append(out, missedRun{after: a, first: a + kFrom*every, every: every, n: int(kTo - kFrom + 1)})
			}
		}
		if segEnd == b {
			return out
		}
		segStart = segEnd
	}
}

// missedCount is the number of checks in runs.
func missedCount(runs []missedRun) int {
	n := 0
	for _, r := range runs {
		n += r.n
	}
	return n
}

// missedReasonLocked tells why the check due at t was not made: the
// recorded period not monitored that holds it, or the reason imon gave
// when it stopped after the check made at last.
func (s *Store) missedReasonLocked(t, last int64) string {
	i := sort.Search(len(s.gaps), func(i int) bool { return s.gaps[i].from > t })
	for j := i - 1; j >= 0 && j >= i-8; j-- {
		g := s.gaps[j]
		if g.to == 0 || g.to > t {
			return g.reason
		}
	}
	if s.lastEvent.Type == "stop" && s.lastEventAt >= last && s.lastEventAt <= t {
		if r, ok := stopReasons[s.lastEvent.Reason]; ok {
			return r
		}
	}
	return ReasonUnknown
}

// cycleTimesLocked are the times of the reference cycles in [lo, hi], after
// the one just before lo (if any).
func (s *Store) cycleTimesLocked(lo, hi int64) []int64 {
	var times []int64
	if c := s.cycleBeforeLocked(lo); c != nil {
		times = append(times, c.at)
	}
	for _, c := range s.cyclesInLocked(lo, hi) {
		times = append(times, c.at)
	}
	return times
}

// checkTimesLocked are the times of the checks of url in [lo, hi], after the
// one just before lo (if any).
func (s *Store) checkTimesLocked(url string, lo, hi int64) []int64 {
	var times []int64
	if p := s.lastBeforeLocked(url, lo); p != nil {
		times = append(times, p.at)
	}
	if sr := s.byURL[url]; sr != nil {
		i, j := span(sr.recs, lo, hi)
		for k := i; k < j; k++ {
			times = append(times, sr.recs[k].at)
		}
	}
	return times
}

// periodEnd is the end of the expected checks of a window ending at hi:
// now at the latest.
func periodEnd(hi int64) int64 {
	if n := now().Unix(); hi > n {
		return n
	}
	return hi
}

// siteMissedLocked counts the missed checks of url in the window [lo, hi]
// ending at end; a site no longer monitored (registered false) is not
// expected after its last check.
func (s *Store) siteMissedLocked(url string, lo, hi, end int64, registered bool) int {
	times := s.checkTimesLocked(url, lo, hi)
	if len(times) == 0 {
		return 0
	}
	if !registered {
		end = times[len(times)-1]
	}
	return missedCount(s.missedLocked(url, times, lo, end))
}

// missedWalker hands out the missed checks newest first, merged into a
// newest-first walk over the checks made, counting rows for paging.
type missedWalker struct {
	s      *Store
	runs   []missedRun
	ri     int
	skip   bool // the result filter leaves the missed checks out
	n      *int // rows counted so far (shared with the walk over the checks)
	offset int
	limit  int
	emit   func(at int64, reason string)
}

func newMissedWalker(s *Store, runs []missedRun, skip bool, n *int, offset, limit int, emit func(int64, string)) *missedWalker {
	return &missedWalker{s: s, runs: runs, ri: len(runs) - 1, skip: skip, n: n, offset: offset, limit: limit, emit: emit}
}

// until emits the runs that come after the check made at t (newest first).
func (w *missedWalker) until(t int64) {
	for ; w.ri >= 0 && w.runs[w.ri].after >= t; w.ri-- {
		r := w.runs[w.ri]
		if w.skip {
			continue
		}
		// rows n .. n+r.n-1 are the slots r.n-1 .. 0; emit those on the page
		for j := 0; j < r.n; j++ {
			row := *w.n + j
			if row < w.offset {
				j += w.offset - row - 1
				continue
			}
			if w.limit > 0 && row >= w.offset+w.limit {
				break
			}
			at := r.at(r.n - 1 - j)
			w.emit(at, w.s.missedReasonLocked(at, r.after))
		}
		*w.n += r.n
	}
}
