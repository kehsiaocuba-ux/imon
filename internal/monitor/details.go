package monitor

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// SiteDetailRow is one check of a website or reference site.
type SiteDetailRow struct {
	CheckedAt string  `json:"checked_at"`
	Result    string  `json:"result"` // OK, FAIL, INCONCLUSIVE or NOT MONITORED (a check due while imon was not checking)
	Status    int     `json:"status"`
	LatencyMS float64 `json:"latency_ms"`
	Error     *string `json:"error"`
	Internet  *string `json:"internet"`         // UP, DOWN or null (unknown)
	Missed    bool    `json:"missed,omitempty"` // a check that was due but not made (NOT MONITORED)
}

// ResultLabelNotMonitored is the result of a check that was due while imon
// was not checking (a missed check). In the shares of the checks of a
// period it counts as inconclusive: it tells nothing about the site.
const ResultLabelNotMonitored = "NOT MONITORED"

// RefCell is the result of one reference site in one cycle.
type RefCell struct {
	URL       string  `json:"url"`
	Available *bool   `json:"available"` // nil: not checked in that cycle
	Status    int     `json:"status"`
	LatencyMS float64 `json:"latency_ms"`
	Error     *string `json:"error"`
}

// ErrorOrStatus is the failure text of a reference cell.
func (c RefCell) ErrorOrStatus() string {
	if c.Error != nil && *c.Error != "" {
		return *c.Error
	}
	return fmt.Sprintf("HTTP %d", c.Status)
}

// InternetDetailRow is one check cycle with the result of every reference site.
type InternetDetailRow struct {
	CheckedAt string    `json:"checked_at"`
	Result    string    `json:"result"` // UP, DOWN or NOT MONITORED
	Reachable int       `json:"reachable"`
	Total     int       `json:"total"`
	Sites     []RefCell `json:"sites"`
	Missed    bool      `json:"missed,omitempty"` // a check that was due but not made (NOT MONITORED)
	Note      string    `json:"note,omitempty"`   // why it was not made
}

// DetailCounts are the checks of a details list, whatever its filter:
// OK (UP), FAIL (DOWN) and INCONCLUSIVE, the missed checks included.
type DetailCounts struct {
	Up           int `json:"up"`
	Down         int `json:"down"`
	Inconclusive int `json:"inconclusive"`
	Missed       int `json:"missed"`
}

// Shares of the counts.
func (c DetailCounts) Shares() Shares {
	return Shares{Total: c.Up + c.Down + c.Inconclusive, Up: c.Up, Down: c.Down, Inconclusive: c.Inconclusive, Missed: c.Missed}
}

// Details lists every check of one category in a window, newest first.
type Details struct {
	GeneratedAt string
	Category    string
	Kind        string
	Label       string
	Window      Window
	Result      string // "" = all; one result or several separated by commas
	Total       int
	Offset      int
	Limit       int // 0 = no limit
	SiteRows    []SiteDetailRow
	InetRows    []InternetDetailRow
	Truncated   bool
	Counts      DetailCounts
	// internet category only
	ReferenceURLs    []string
	ReferenceSummary []Aggregate
}

// IsInternet reports whether this is the internet category.
func (d *Details) IsInternet() bool { return d.Category == "internet" }

// RowCount is the number of rows on this page.
func (d *Details) RowCount() int {
	if d.IsInternet() {
		return len(d.InetRows)
	}
	return len(d.SiteRows)
}

// MarshalJSON renders the same structure as the Python API.
func (d *Details) MarshalJSON() ([]byte, error) {
	type base struct {
		GeneratedAt string        `json:"generated_at"`
		Category    string        `json:"category"`
		Kind        string        `json:"kind"`
		Label       string        `json:"label"`
		Window      Window        `json:"window"`
		Result      *string       `json:"result"`
		Total       int           `json:"total"`
		Offset      int           `json:"offset"`
		Limit       *int          `json:"limit"`
		Rows        any           `json:"rows"`
		Truncated   bool          `json:"truncated"`
		Counts      *DetailCounts `json:"counts,omitempty"`
	}
	b := base{GeneratedAt: d.GeneratedAt, Category: d.Category, Kind: d.Kind, Label: d.Label, Window: d.Window,
		Total: d.Total, Offset: d.Offset, Truncated: d.Truncated}
	if d.Counts.Missed > 0 {
		c := d.Counts
		b.Counts = &c
	}
	if d.Result != "" {
		b.Result = S(d.Result)
	}
	if d.Limit > 0 {
		l := d.Limit
		b.Limit = &l
	}
	if d.IsInternet() {
		b.Rows = d.InetRows
		return json.Marshal(struct {
			base
			ReferenceURLs    []string    `json:"reference_urls"`
			ReferenceSummary []Aggregate `json:"reference_summary"`
		}{b, d.ReferenceURLs, d.ReferenceSummary})
	}
	b.Rows = d.SiteRows
	return json.Marshal(b)
}

// BuildDetails lists every check of one category ("internet" or a monitored
// URL) in a window, newest first. limit/offset select a page while Total
// always holds the full count. result filters rows: ok/fail/inconclusive/
// not-monitored for a site, up/down/not-monitored for the internet, or
// several of them separated by commas.
func BuildDetails(store *Store, category, period, since, until string, limit, offset int, result string, nowT time.Time) (*Details, error) {
	window, err := ResolvePeriod(period, since, until, nowT)
	if err != nil {
		return nil, err
	}
	result = NormalizeResults(result)
	lo, hi, err := bounds(window.StartOr(""), window.End)
	if err != nil {
		return nil, err
	}
	s := store
	s.mu.RLock()
	defer s.mu.RUnlock()
	kinds := map[string]string{}
	var refURLs []string
	for _, st := range s.sitesLocked("") {
		kinds[st.URL] = st.Kind
		if st.Kind == KindReference {
			refURLs = append(refURLs, st.URL)
		}
	}
	d := &Details{GeneratedAt: NowISO(), Category: category, Window: window, Result: result, Offset: offset, Limit: limit}
	if category == "internet" {
		if err := s.internetDetails(d, refURLs, lo, hi); err != nil {
			return nil, err
		}
	} else {
		kind, ok := kinds[category]
		if !ok {
			return nil, inputError("%s is not monitored", category)
		}
		d.Kind, d.Label = kind, category
		if err := s.siteDetails(d, kind == KindReference, lo, hi); err != nil {
			return nil, err
		}
	}
	d.Truncated = d.Total > offset+d.RowCount()
	return d, nil
}

// page reports whether the n-th match (0-based, newest first) is on the page.
func onPage(n, offset, limit int) bool { return n >= offset && (limit <= 0 || n < offset+limit) }

func (s *Store) internetDetails(d *Details, refURLs []string, lo, hi int64) error {
	d.Kind, d.Label = "internet", "Internet"
	set, err := ParseResults(d.Result, ResultFiltersInternet)
	if err != nil {
		return err
	}
	if set["inconclusive"] { // a check of the internet is inconclusive only when it was not made
		delete(set, "inconclusive")
		set[ResultNotMonitored] = true
	}
	cycles := s.cyclesInLocked(lo, hi)
	runs := s.missedLocked("", s.cycleTimesLocked(lo, hi), lo, periodEnd(hi))
	d.InetRows = []InternetDetailRow{}
	n := 0
	missed := newMissedWalker(s, runs, !set.Has(ResultNotMonitored), &n, d.Offset, d.Limit, func(at int64, reason string) {
		row := InternetDetailRow{CheckedAt: ISO(time.Unix(at, 0)), Result: ResultLabelNotMonitored, Sites: []RefCell{}, Missed: true, Note: reason}
		for _, u := range refURLs {
			row.Sites = append(row.Sites, RefCell{URL: u, Error: S(MissedCheckError)})
		}
		d.InetRows = append(d.InetRows, row)
	})
	for k := len(cycles) - 1; k >= 0; k-- { // newest first
		c := cycles[k]
		missed.until(c.at)
		if c.refOK > 0 {
			d.Counts.Up++
		} else {
			d.Counts.Down++
		}
		if (c.refOK > 0 && !set.Has("up")) || (c.refOK == 0 && !set.Has("down")) {
			continue
		}
		if onPage(n, d.Offset, d.Limit) {
			d.InetRows = append(d.InetRows, s.cycleRow(c, refURLs))
		}
		n++
	}
	missed.until(-1 << 62)
	d.Counts.Missed = missedCount(runs)
	d.Counts.Inconclusive = d.Counts.Missed
	d.Total = n
	d.ReferenceURLs = refURLs
	if d.ReferenceURLs == nil {
		d.ReferenceURLs = []string{}
	}
	d.ReferenceSummary = []Aggregate{}
	for _, u := range refURLs {
		d.ReferenceSummary = append(d.ReferenceSummary, s.aggregateLocked(u, lo, hi))
	}
	return nil
}

// cycleRow is one check cycle with the result of every reference site.
func (s *Store) cycleRow(c *cycleSum, refURLs []string) InternetDetailRow {
	idx := s.cycleIdx[c.id]
	row := InternetDetailRow{CheckedAt: ISO(time.Unix(c.at, 0)), Sites: []RefCell{}}
	for _, u := range refURLs {
		r := s.findInCycle(u, idx, c.at)
		if r == nil {
			row.Sites = append(row.Sites, RefCell{URL: u, Error: S("not checked")})
			continue
		}
		avail := r.avail
		cell := RefCell{URL: u, Available: &avail, Status: int(r.status), LatencyMS: r.lat}
		if e := s.errs[r.err]; e != "" {
			cell.Error = S(e)
		}
		row.Total++
		if avail {
			row.Reachable++
		}
		row.Sites = append(row.Sites, cell)
	}
	row.Result = "DOWN"
	if row.Reachable > 0 {
		row.Result = "UP"
	}
	return row
}

// findInCycle finds the check of url that belongs to cycle idx (its checks
// start at the cycle time; a cycle takes seconds, an hour is generous).
func (s *Store) findInCycle(url string, idx uint32, at int64) *rec {
	sr := s.byURL[url]
	if sr == nil {
		return nil
	}
	for i := sort.Search(len(sr.recs), func(i int) bool { return sr.recs[i].at >= at }); i < len(sr.recs) && sr.recs[i].at <= at+3600; i++ {
		if sr.recs[i].cycle == idx {
			return &sr.recs[i]
		}
	}
	return nil
}

func (s *Store) siteDetails(d *Details, isRef bool, lo, hi int64) error {
	set, err := ParseResults(d.Result, ResultFiltersSite)
	if err != nil {
		return err
	}
	m, err := s.compile(Query{Result: d.Result, ReferenceSite: isRef})
	if err != nil {
		return err
	}
	d.SiteRows = []SiteDetailRow{}
	sr := s.byURL[d.Category]
	if sr == nil {
		return nil
	}
	i, j := span(sr.recs, lo, hi)
	// a page holds checks made and missed checks, newest first
	type item struct {
		r      *rec
		at     int64
		reason string
	}
	var page []item
	n := 0
	runs := s.missedLocked(d.Category, s.checkTimesLocked(d.Category, lo, hi), lo, periodEnd(hi))
	missed := newMissedWalker(s, runs, !set.Has(ResultNotMonitored), &n, d.Offset, d.Limit, func(at int64, reason string) {
		page = append(page, item{at: at, reason: reason})
	})
	for k := j - 1; k >= i; k-- { // newest first
		r := &sr.recs[k]
		missed.until(r.at)
		switch {
		case r.avail:
			d.Counts.Up++
		case r.local() || (!isRef && r.cycle != 0 && s.cycles[r.cycle].down()):
			d.Counts.Inconclusive++
		default:
			d.Counts.Down++
		}
		if !m.match(r) {
			continue
		}
		if onPage(n, d.Offset, d.Limit) {
			page = append(page, item{r: r, at: r.at})
		}
		n++
	}
	missed.until(-1 << 62)
	d.Counts.Missed = missedCount(runs)
	d.Counts.Inconclusive += d.Counts.Missed
	d.Total = n
	// the internet state of each check, from the oldest check on the page on
	inetLo := lo
	if len(page) > 0 {
		inetLo = page[len(page)-1].at
	}
	for _, it := range page {
		if it.r == nil {
			d.SiteRows = append(d.SiteRows, SiteDetailRow{CheckedAt: ISO(time.Unix(it.at, 0)), Result: ResultLabelNotMonitored,
				Error: S(MissedCheckError + ": " + it.reason), Missed: true})
			continue
		}
		r := it.r
		verdict := "FAIL"
		if r.avail {
			verdict = "OK"
		}
		row := SiteDetailRow{CheckedAt: ISO(time.Unix(r.at, 0)), Status: int(r.status), LatencyMS: r.lat}
		if e := s.errs[r.err]; e != "" {
			row.Error = S(e)
		}
		if r.cycle != 0 {
			if c := s.cycles[r.cycle]; c.refTotal > 0 && c.at >= inetLo && c.at <= hi {
				if c.refOK > 0 {
					row.Internet = S("UP")
				} else {
					row.Internet = S("DOWN")
					if !isRef && !r.avail {
						verdict = "INCONCLUSIVE"
					}
				}
			}
		}
		if r.local() {
			verdict = "INCONCLUSIVE"
		}
		row.Result = verdict
		d.SiteRows = append(d.SiteRows, row)
	}
	return nil
}

func reverse[T any](s []T) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}
