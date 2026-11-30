package monitor

import (
	"sort"
	"strings"
)

// NotMonitoredError is the "error" of the gaps in the lists of checks (the
// Error filter selects them with it).
const NotMonitoredError = "Not monitored"

// ResultNotMonitored is the Result filter that keeps only the gaps.
const ResultNotMonitored = "not-monitored"

// Entry is one line of the list of checks: a check, or a period imon could
// not monitor (a gap).
type Entry struct {
	Check        *Result `json:"check,omitempty"`
	Gap          *Gap    `json:"gap,omitempty"`
	Kind         string  `json:"kind,omitempty"`         // of the site: reference, user, or removed
	Inconclusive bool    `json:"inconclusive,omitempty"` // a check that tells nothing (internet down, blocked here)
}

// At is the time of the entry (the start of a gap).
func (e Entry) At() string {
	if e.Gap != nil {
		return e.Gap.From
	}
	return e.Check.CheckedAt
}

// ResultSet is a Result filter of several results: "fail,inconclusive"
// keeps the checks that failed and the inconclusive ones; "" keeps
// everything. The results are ok, fail, inconclusive and not-monitored (up
// and down for the internet).
type ResultSet map[string]bool

// ParseResults reads a Result filter: one result or several separated by
// commas ("fail,not-monitored"); allowed lists the valid ones.
func ParseResults(s string, allowed []string) (ResultSet, error) {
	set := ResultSet{}
	for _, part := range strings.Split(strings.ToLower(s), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if part == "missed" || part == "not_monitored" || part == "notmonitored" {
			part = ResultNotMonitored
		}
		if !containsString(allowed, part) {
			return nil, inputError("result must be one or more of %s (separated by commas)", strings.Join(allowed, ", "))
		}
		set[part] = true
	}
	return set, nil
}

// All tells whether the set keeps everything (no filter).
func (r ResultSet) All() bool { return len(r) == 0 }

// Has tells whether the set keeps result (an empty set keeps everything).
func (r ResultSet) Has(result string) bool { return len(r) == 0 || r[result] }

// String is the filter as it is stored: the results in a fixed order, separated by commas.
func (r ResultSet) String() string {
	var out []string
	for _, x := range []string{"ok", "up", "fail", "down", "inconclusive", ResultNotMonitored} {
		if r[x] {
			out = append(out, x)
		}
	}
	return strings.Join(out, ",")
}

// checks tells whether the set keeps some checks made (not only the
// periods imon could not monitor).
func (r ResultSet) checks() bool {
	return len(r) == 0 || r["ok"] || r["fail"] || r["inconclusive"] || r["up"] || r["down"]
}

// NormalizeResults tidies a Result filter ("FAIL, ok" -> "ok,fail"); an
// invalid one is returned as it is (the store reports it).
func NormalizeResults(s string) string {
	set, err := ParseResults(s, append(append([]string{}, ResultFiltersSite...), "up", "down"))
	if err != nil {
		return s
	}
	return set.String()
}

// gapFilter tells whether the gaps are listed for q: with every result or
// when not-monitored is chosen (inconclusive checks are checks that were
// made; the periods imon could not monitor are a result of their own).
func gapFilter(q Query) bool {
	set, err := ParseResults(q.Result, ResultFiltersSite)
	if err != nil || !set.Has(ResultNotMonitored) {
		return false
	}
	return q.Error == "" || q.Error == NotMonitoredError
}

// checksFilter tells whether checks are listed for q.
func checksFilter(q Query) bool {
	set, err := ParseResults(q.Result, ResultFiltersSite)
	return err == nil && set.checks() && q.Error != NotMonitoredError
}

func (s *Store) entry(sr *series, r *rec, kinds map[string]string) Entry {
	res := s.toResult(sr.url, r)
	kind := kinds[sr.url]
	if kind == "" {
		kind = "removed"
	}
	inc := r.local()
	if !inc && !r.avail && !r.ref && r.cycle != 0 && s.cycles[r.cycle].down() {
		inc = true // a failure of a website while the internet was down
	}
	return Entry{Check: &res, Kind: kind, Inconclusive: inc}
}

// recentSetup prepares a query of the lists of checks (read lock held).
func (s *Store) recentSetup(q Query) (lo, hi int64, m *matcher, gaps []gapRec, err error) {
	q.PerCheckKind = true
	lo, hi, err = bounds(q.Since, q.Until)
	if err != nil {
		return
	}
	if q.Error == NotMonitoredError {
		q.Error = ""
	}
	m, err = s.compile(q)
	if err != nil {
		return
	}
	m.perCheckKind = true
	return lo, hi, m, s.gapsInLocked(lo, hi), nil
}

// Recent returns one page of the list of checks and gaps, newest first,
// filtered by q (Since, Until, URL, Result - ok, fail, inconclusive or
// not-monitored - and Error), and how many there are in total.
func (s *Store) Recent(q Query, limit, offset int) ([]Entry, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lo, hi, m, gaps, err := s.recentSetup(q)
	if err != nil {
		return nil, 0, err
	}
	withChecks, withGaps := checksFilter(q), gapFilter(q)
	if !withGaps {
		gaps = nil
	}
	kinds := map[string]string{}
	for _, st := range s.sitesLocked("") {
		kinds[st.URL] = st.Kind
	}
	type cursor struct {
		sr     *series
		lo, hi int
	}
	var cur []cursor
	total := len(gaps)
	if withChecks {
		for _, sr := range s.selectSeries(q) {
			i, j := span(sr.recs, lo, hi)
			if i >= j {
				continue
			}
			cur = append(cur, cursor{sr, i, j})
			if m.trivial() {
				total += j - i
				continue
			}
			for k := i; k < j; k++ {
				if m.match(&sr.recs[k]) {
					total++
				}
			}
		}
	}
	gi := len(gaps) - 1 // gaps newest first
	var out []Entry
	skip := offset
	for limit <= 0 || len(out) < limit {
		best := -1
		for k := range cur {
			if cur[k].hi > cur[k].lo && (best < 0 || before(hit{"", &cur[best].sr.recs[cur[best].hi-1]}, hit{"", &cur[k].sr.recs[cur[k].hi-1]})) {
				best = k
			}
		}
		var e Entry
		switch {
		case gi >= 0 && (best < 0 || gaps[gi].from >= cur[best].sr.recs[cur[best].hi-1].at):
			g := gaps[gi].gap()
			e = Entry{Gap: &g, Inconclusive: true}
			gi--
		case best >= 0:
			c := &cur[best]
			c.hi--
			r := &c.sr.recs[c.hi]
			if !m.match(r) {
				continue
			}
			e = s.entry(c.sr, r, kinds)
		default:
			return out, total, nil
		}
		if skip > 0 {
			skip--
			continue
		}
		out = append(out, e)
	}
	return out, total, nil
}

// ScanEntries calls fn for every check and gap matching q (as Recent),
// oldest first, without building a list in memory (exports). fn must not
// call the store; an error from fn stops the scan.
func (s *Store) ScanEntries(q Query, fn func(Entry) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lo, hi, m, gaps, err := s.recentSetup(q)
	if err != nil {
		return err
	}
	if !gapFilter(q) {
		gaps = nil
	}
	kinds := map[string]string{}
	for _, st := range s.sitesLocked("") {
		kinds[st.URL] = st.Kind
	}
	type cursor struct {
		sr     *series
		at, hi int
	}
	var cur []cursor
	if checksFilter(q) {
		for _, sr := range s.selectSeries(q) {
			if i, j := span(sr.recs, lo, hi); i < j {
				cur = append(cur, cursor{sr, i, j})
			}
		}
	}
	gi := 0
	for {
		best := -1
		for k := range cur {
			if cur[k].at < cur[k].hi && (best < 0 || before(hit{"", &cur[k].sr.recs[cur[k].at]}, hit{"", &cur[best].sr.recs[cur[best].at]})) {
				best = k
			}
		}
		if gi < len(gaps) && (best < 0 || gaps[gi].from <= cur[best].sr.recs[cur[best].at].at) {
			g := gaps[gi].gap()
			gi++
			if err := fn(Entry{Gap: &g, Inconclusive: true}); err != nil {
				return err
			}
			continue
		}
		if best < 0 {
			return nil
		}
		c := &cur[best]
		r := &c.sr.recs[c.at]
		c.at++
		if !m.match(r) {
			continue
		}
		if err := fn(s.entry(c.sr, r, kinds)); err != nil {
			return err
		}
	}
}

// ErrorTexts lists the errors of the failed checks matching q (its Error
// filter ignored), sorted, plus NotMonitoredError when gaps are listed: the
// choices of the Error filter.
func (s *Store) ErrorTexts(q Query) ([]string, error) {
	q.Error, q.Result = "", ""
	s.mu.RLock()
	defer s.mu.RUnlock()
	lo, hi, err := bounds(q.Since, q.Until)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, sr := range s.selectSeries(q) {
		i, j := span(sr.recs, lo, hi)
		for k := i; k < j; k++ {
			if r := &sr.recs[k]; !r.avail {
				seen[s.errorOf(r)] = true
			}
		}
	}
	out := make([]string, 0, len(seen)+1)
	for e := range seen {
		out = append(out, e)
	}
	sort.Strings(out)
	if len(s.gapsInLocked(lo, hi)) > 0 {
		out = append(out, NotMonitoredError)
	}
	return out, nil
}

// GapUntil describes the end of a gap: "until 2026-11-28 09:12:00 (2h 5m)"
// or "still going on (15m 0s)", with localTime formatting the time.
func GapUntil(g Gap, localTime func(string) string) string {
	d := FormatDuration(float64(g.Seconds()))
	if g.To == "" {
		return "still going on (" + d + ")"
	}
	return "until " + localTime(g.To) + " (" + d + ")"
}
