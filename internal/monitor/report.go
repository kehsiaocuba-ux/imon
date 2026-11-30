package monitor

import (
	"fmt"
	"time"
)

// Incident is a contiguous run of conclusive failed checks.
type Incident struct {
	Start   string `json:"start"`
	End     string `json:"end"`
	Checks  int    `json:"checks"`
	Ongoing bool   `json:"ongoing"`
	Error   string `json:"error"`
}

// SiteSummary summarises one site's checks in the status report.
type SiteSummary struct {
	URL            string     `json:"url"`
	Kind           string     `json:"kind"`
	Checks         int        `json:"checks"`
	Up             int        `json:"up"`
	Down           int        `json:"down"`
	Inconclusive   int        `json:"inconclusive"`
	UptimePct      float64    `json:"uptime_pct"`
	AvgLatencyMS   *float64   `json:"avg_latency_ms"`
	MinLatencyMS   *float64   `json:"min_latency_ms"`
	MaxLatencyMS   *float64   `json:"max_latency_ms"`
	CurrentState   string     `json:"current_state"`
	LastAvailable  bool       `json:"last_available"`
	LastStatus     int        `json:"last_status"`
	LastError      *string    `json:"last_error"`
	LastCheckedAt  string     `json:"last_checked_at"`
	FirstCheckedAt string     `json:"first_checked_at"`
	Incidents      []Incident `json:"incidents"`
}

// InternetStatus is the internet state derived from the reference sites.
type InternetStatus struct {
	State          string  `json:"state"`
	LastCheckedAt  *string `json:"last_checked_at"`
	ReferenceUp    int     `json:"reference_up"`
	ReferenceTotal int     `json:"reference_total"`
	Cycles         int     `json:"cycles"`
	UptimePct      float64 `json:"uptime_pct"`
}

// ReportSummary is the overall summary of the user's websites.
type ReportSummary struct {
	Sites            int     `json:"sites"`
	SitesUp          int     `json:"sites_up"`
	SitesDown        int     `json:"sites_down"`
	Checks           int     `json:"checks"`
	Inconclusive     int     `json:"inconclusive"`
	OverallUptimePct float64 `json:"overall_uptime_pct"`
	OpenIncidents    int     `json:"open_incidents"`
}

// Report is the status report (same data as `imon report --json`).
type Report struct {
	GeneratedAt string         `json:"generated_at"`
	Since       *string        `json:"since"`
	Until       *string        `json:"until"`
	Internet    InternetStatus `json:"internet"`
	Reference   []SiteSummary  `json:"reference"`
	Sites       []SiteSummary  `json:"sites"`
	Summary     ReportSummary  `json:"summary"`
}

func inconclusive(available bool, cycle string, byCycle map[string]bool) bool {
	if available || cycle == "" {
		return false
	}
	up, known := byCycle[cycle]
	return known && !up
}

// cycleWindow tells the internet state of a cycle, if the cycle is one of
// the reference cycles in [lo, hi] (the window a report looks at).
type cycleWindow struct {
	s      *Store
	lo, hi int64
	all    bool // no reference cycle is known (the internet category)
}

func (w cycleWindow) inconclusive(r *rec) bool {
	if r.local() {
		return true // this computer prevented the check
	}
	if w.all || r.avail || r.cycle == 0 {
		return false
	}
	c := w.s.cycles[r.cycle]
	return c.refTotal > 0 && c.at >= w.lo && c.at <= w.hi && c.refOK == 0
}

// siteAcc summarises one site's checks in a single pass. For user sites,
// failures in cycles where the internet was down are inconclusive: neither
// up nor down, and they do not open incidents.
type siteAcc struct {
	user           bool
	win            cycleWindow
	checks, up     int
	conclusive     int
	inconclusive   int
	incidents      []Incident
	open           bool
	startAt, endAt int64
	incChecks      int
	incErr         string
	first, last    *rec
	lastConclusive bool
	ok             int
	sum, min, max  float64
}

func (a *siteAcc) closeIncident(ongoing bool) {
	a.incidents = append(a.incidents, Incident{Start: ISO(time.Unix(a.startAt, 0)), End: ISO(time.Unix(a.endAt, 0)),
		Checks: a.incChecks, Ongoing: ongoing, Error: a.incErr})
	a.open = false
}

func (a *siteAcc) add(s *Store, r *rec) {
	a.checks++
	if a.first == nil {
		a.first = r
	}
	a.last = r
	if r.avail { // latency figures of the OK checks
		if a.ok == 0 || r.lat < a.min {
			a.min = r.lat
		}
		if a.ok == 0 || r.lat > a.max {
			a.max = r.lat
		}
		a.ok++
		a.sum += r.lat
	}
	if (a.user && a.win.inconclusive(r)) || r.local() {
		a.inconclusive++
		a.lastConclusive = false
		return
	}
	a.lastConclusive = true
	a.conclusive++
	if r.avail {
		a.up++
		if a.open {
			a.closeIncident(false)
		}
		return
	}
	if !a.open {
		a.open, a.startAt, a.incChecks = true, r.at, 0
		a.incErr = errorText(s.errs[r.err], int(r.status))
	}
	a.endAt = r.at
	a.incChecks++
}

func (a *siteAcc) summary(s *Store, url, kind string) SiteSummary {
	if a.open {
		a.closeIncident(true)
	}
	if a.incidents == nil {
		a.incidents = []Incident{}
	}
	state := "UNKNOWN" // latest check failed while the internet was down: cannot tell
	if a.last.avail {
		state = "UP"
	} else if a.conclusive > 0 && a.lastConclusive {
		state = "DOWN"
	}
	out := SiteSummary{
		URL: url, Kind: kind, Checks: a.checks, Up: a.up, Down: a.conclusive - a.up, Inconclusive: a.inconclusive,
		CurrentState: state, LastAvailable: a.last.avail, LastStatus: int(a.last.status),
		LastCheckedAt: ISO(time.Unix(a.last.at, 0)), FirstCheckedAt: ISO(time.Unix(a.first.at, 0)), Incidents: a.incidents,
	}
	if a.conclusive > 0 {
		out.UptimePct = Round(100*float64(a.up)/float64(a.conclusive), 2)
	}
	if a.ok > 0 {
		out.AvgLatencyMS = F(Round(a.sum/float64(a.ok), 2))
		out.MinLatencyMS = F(Round(a.min, 2))
		out.MaxLatencyMS = F(Round(a.max, 2))
	}
	if e := s.errs[a.last.err]; e != "" {
		out.LastError = S(e)
	}
	return out
}

// internetByCycle maps cycle id -> internet up (any reference site answered),
// plus the id and time of the most recent cycle.
func internetByCycle(store *Store, since, until string) (map[string]bool, string, string, error) {
	states, err := store.CycleStates(since, until, 0, 0, "")
	if err != nil {
		return nil, "", "", err
	}
	byCycle := make(map[string]bool, len(states))
	var lastCycle, lastTS string
	for _, c := range states {
		byCycle[c.Cycle] = c.Available
		lastCycle, lastTS = c.Cycle, c.CheckedAt
	}
	return byCycle, lastCycle, lastTS, nil
}

// siteIndex is the ordered list of registered sites plus a kind lookup.
type siteIndex struct {
	sites []Site
	kinds map[string]string
}

func loadSites(store *Store) (siteIndex, error) {
	sites, err := store.Sites("")
	if err != nil {
		return siteIndex{}, err
	}
	kinds := make(map[string]string, len(sites))
	for _, s := range sites {
		kinds[s.URL] = s.Kind
	}
	return siteIndex{sites, kinds}, nil
}

func (x siteIndex) urls(kind string) []string {
	out := []string{}
	for _, s := range x.sites {
		if kind == "" || s.Kind == kind {
			out = append(out, s.URL)
		}
	}
	return out
}

func (x siteIndex) kindOf(u string) string {
	if k, ok := x.kinds[u]; ok {
		return k
	}
	return KindUser
}

// BuildReport aggregates recorded results into the status report for checks
// between since and until (both optional ISO timestamps). Reference sites are
// always evaluated (they define the internet state); urls only filters which
// user sites are reported (URLs with history that are no longer registered
// are included when asked for explicitly).
func BuildReport(store *Store, since, until string, urls []string) (*Report, error) {
	lo, hi, err := bounds(since, until)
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
	refURLs := idx.urls(KindReference)
	var targets []string
	if len(urls) > 0 {
		targets = append(targets, refURLs...)
		isRef := map[string]bool{}
		for _, u := range refURLs {
			isRef[u] = true
		}
		for _, u := range urls {
			if !isRef[u] {
				targets = append(targets, u)
			}
		}
	} else {
		targets = idx.urls("")
	}
	win := cycleWindow{s: s, lo: lo, hi: hi}

	reference, sites := []SiteSummary{}, []SiteSummary{}
	for _, u := range targets {
		sr := s.byURL[u]
		if sr == nil {
			continue
		}
		i, j := span(sr.recs, lo, hi)
		if i == j {
			continue
		}
		kind := idx.kindOf(u)
		acc := siteAcc{user: kind == KindUser, win: win}
		for k := i; k < j; k++ {
			acc.add(s, &sr.recs[k])
		}
		summary := acc.summary(s, u, kind)
		if kind == KindReference {
			reference = append(reference, summary)
		} else {
			sites = append(sites, summary)
		}
	}

	// Internet: one measure per reference cycle in the window; the current
	// state is the state of the most recent one.
	inet := InternetStatus{State: "UNKNOWN", ReferenceTotal: len(reference)}
	cycles := s.cyclesInLocked(lo, hi)
	if n := len(cycles); n > 0 {
		inet.State = "DOWN"
		if cycles[n-1].refOK > 0 {
			inet.State = "UP"
		}
		inet.LastCheckedAt = S(ISO(time.Unix(cycles[n-1].at, 0)))
	} else if len(reference) > 0 {
		inet.State = "DOWN"
		latest := ""
		for _, st := range reference {
			if st.LastAvailable {
				inet.State = "UP"
			}
			if st.LastCheckedAt > latest {
				latest = st.LastCheckedAt
			}
		}
		inet.LastCheckedAt = S(latest)
	}
	for _, st := range reference {
		if st.LastAvailable {
			inet.ReferenceUp++
		}
	}
	inet.Cycles = len(cycles)
	if inet.Cycles > 0 {
		upCycles := 0
		for _, c := range cycles {
			if c.refOK > 0 {
				upCycles++
			}
		}
		inet.UptimePct = Round(100*float64(upCycles)/float64(inet.Cycles), 2)
	}

	sum := ReportSummary{Sites: len(sites)}
	totalUp := 0
	for _, st := range sites {
		sum.Checks += st.Checks - st.Inconclusive
		totalUp += st.Up
		sum.Inconclusive += st.Inconclusive
		switch st.CurrentState {
		case "UP":
			sum.SitesUp++
		case "DOWN":
			sum.SitesDown++
		}
		for _, i := range st.Incidents {
			if i.Ongoing {
				sum.OpenIncidents++
			}
		}
	}
	if sum.Checks > 0 {
		sum.OverallUptimePct = Round(100*float64(totalUp)/float64(sum.Checks), 2)
	}
	rep := &Report{
		GeneratedAt: NowISO(), Internet: inet, Reference: reference, Sites: sites, Summary: sum,
	}
	if since != "" {
		rep.Since = S(since)
	}
	if until != "" {
		rep.Until = S(until)
	}
	return rep, nil
}

// errorText is the error of a failed result for display.
// errorOf is the error text of a check: its error name, or "HTTP <status>".
func (s *Store) errorOf(r *rec) string { return errorText(s.errs[r.err], int(r.status)) }

func errorText(errText string, status int) string {
	if errText != "" {
		return errText
	}
	return fmt.Sprintf("HTTP %d", status)
}
