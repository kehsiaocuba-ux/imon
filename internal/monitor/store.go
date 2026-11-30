package monitor

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store keeps the monitored sites and the history of checks in plain JSON
// files inside one folder (no database):
//
//	sites.json               the monitored sites
//	history/YYYY-MM-DD.jsonl one line per check cycle (UTC day of the cycle)
//	speedtests.jsonl         one line per speed test
//
// Everything is loaded into memory when the store opens; each check cycle
// is appended to the file of its day, so writing stays cheap however long
// the history grows. Queries run on in-memory indexes (per URL, sorted by
// time), so reports never re-read the files.
//
// OpenStore(":memory:") gives a store without files (tests).
type Store struct {
	Dir string // "" when in memory only

	mu       sync.RWMutex
	closed   bool
	sites    []Site
	byURL    map[string]*series
	errs     []string
	errIdx   map[string]uint16
	cycles   []*cycleSum // index 0 unused
	cycleIdx map[string]uint32
	ordered  []*cycleSum // cycles sorted by (at, firstSeq), always
	seq      uint32
	speed    []json.RawMessage
	strs     interner
	recordMu sync.Mutex

	// the audit of the monitoring (audit.go)
	gaps         []gapRec  // sorted by start
	lastEvent    lineEvent // the latest start / stop event
	lastEventAt  int64
	lastActivity int64      // the latest check, gap or event (unix seconds)
	intervals    []everyRec // the check interval in effect from each time on (missed.go)
	// siteIntervals: the own interval of websites from each time on (0: as
	// often as the internet)
	siteIntervals map[string][]everyRec
	// Audit: checks run through checkTargets are audited (no network,
	// blocked by this computer); set by the apps, not by one-off commands.
	Audit bool
}

// rec is one stored check (32 bytes).
type rec struct {
	at     int64 // unix seconds
	lat    float64
	seq    uint32 // insertion order (tie-break of equal times)
	cycle  uint32 // index into cycles (0: none)
	err    uint16 // index into errs (0: none)
	status int16
	avail  bool
	ref    bool // the site was a reference site when checked
}

// series holds the checks of one URL sorted by (at, seq).
type series struct {
	url  string
	recs []rec
}

// cycleSum summarises the reference sites of one check cycle.
type cycleSum struct {
	id       string
	at       int64 // earliest check of the cycle
	firstSeq uint32
	refTotal int32
	refOK    int32
}

func (c *cycleSum) down() bool { return c.refTotal > 0 && c.refOK == 0 }

// localErr is the index of LocalBlockError in Store.errs.
const localErr = 1

// local reports whether this computer prevented the check (inconclusive).
func (r *rec) local() bool { return !r.avail && r.err == localErr }

// line is the JSON form of one history line (one Record call).
type line struct {
	Cycle   string     `json:"cycle,omitempty"`
	Results []lineItem `json:"results,omitempty"`
	Gap     *Gap       `json:"gap,omitempty"`   // audit: a period that was not monitored
	Event   *lineEvent `json:"event,omitempty"` // audit: imon started / stopped
}

type lineItem struct {
	URL    string  `json:"url"`
	At     string  `json:"at"`
	Status int     `json:"status"`
	MS     float64 `json:"ms"`
	OK     bool    `json:"ok"`
	Error  string  `json:"error,omitempty"`
	Ref    bool    `json:"ref,omitempty"`
	Cycle  string  `json:"cycle,omitempty"` // only when it differs from the line's cycle
}

func newStore(dir string) *Store {
	return &Store{
		Dir:      dir,
		byURL:    map[string]*series{},
		errs:     []string{"", LocalBlockError}, // index 1: localErr
		errIdx:   map[string]uint16{"": 0, LocalBlockError: localErr},
		cycles:   []*cycleSum{nil},
		cycleIdx: map[string]uint32{},
		strs:     interner{},
	}
}

// OpenStore opens (creating if needed) the data folder dir and loads it.
// ":memory:" keeps everything in memory.
func OpenStore(dir string) (*Store, error) {
	if dir == ":memory:" {
		return newStore(""), nil
	}
	if dir == "" {
		dir = DefaultDataDir()
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "history"), 0o755); err != nil {
		return nil, fmt.Errorf("cannot create the data folder %s: %w", dir, err)
	}
	s := newStore(dir)
	if err := s.load(); err != nil {
		return nil, fmt.Errorf("cannot read the data in %s: %w", dir, err)
	}
	return s, nil
}

func (s *Store) historyDir() string { return filepath.Join(s.Dir, "history") }

func (s *Store) load() error {
	b, err := os.ReadFile(filepath.Join(s.Dir, "sites.json"))
	switch {
	case err == nil:
		var f struct {
			Sites []Site `json:"sites"`
		}
		if err := json.Unmarshal(b, &f); err != nil {
			return fmt.Errorf("sites.json: %w", err)
		}
		s.sites = f.Sites
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	files, err := filepath.Glob(filepath.Join(s.historyDir(), "*.jsonl"))
	if err != nil {
		return err
	}
	sort.Strings(files) // YYYY-MM-DD names: chronological
	bad, err := s.loadHistory(files)
	if err != nil {
		return err
	}
	_, err = s.readLines(filepath.Join(s.Dir, "speedtests.jsonl"), func(data []byte) error {
		if !json.Valid(data) {
			return errors.New("invalid JSON")
		}
		s.speed = append(s.speed, json.RawMessage(append([]byte(nil), data...)))
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if bad > 0 {
		log.Printf("imon: skipped %d unreadable history line(s) (e.g. cut off by a crash)", bad)
	}
	return nil
}

// loadHistory reads the day files in parallel and applies them in
// chronological order. It returns the number of unreadable lines.
func (s *Store) loadHistory(files []string) (int, error) {
	type result struct {
		lines []parsedLine
		bad   int
		err   error
	}
	workers := runtime.GOMAXPROCS(0) // the cores imon may use (see Settings.CPUCores)
	if workers > 8 {
		workers = 8
	}
	results := make([]chan result, len(files))
	for i := range results {
		results[i] = make(chan result, 1)
	}
	next := make(chan int, len(files))
	for i := range files {
		next <- i
	}
	close(next)
	// A worker takes a read-ahead slot before taking the next file, so the
	// oldest file not yet applied always has a worker (no deadlock), and at
	// most 2*workers parsed files wait in memory.
	ahead := make(chan struct{}, 2*workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			in := interner{}
			for {
				ahead <- struct{}{}
				i, ok := <-next
				if !ok {
					<-ahead
					return
				}
				var r result
				r.bad, r.err = s.readLines(files[i], func(data []byte) error {
					l, err := parseLine(data, in)
					if err == nil {
						r.lines = append(r.lines, l)
					}
					return err
				})
				results[i] <- r
			}
		}()
	}
	bad := 0
	var firstErr error
	for i := range files {
		r := <-results[i]
		<-ahead
		if r.err != nil && firstErr == nil {
			firstErr = r.err
		}
		bad += r.bad
		for _, l := range r.lines {
			s.apply(l)
		}
	}
	wg.Wait()
	for _, sr := range s.byURL { // drop the growth slack of the slices
		sr.recs = append([]rec(nil), sr.recs...)
	}
	return bad, firstErr
}

// readLines calls fn for every non-empty line of path; it returns the number
// of lines fn rejected.
func (s *Store) readLines(path string, fn func([]byte) error) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	bad := 0
	for sc.Scan() {
		data := bytes.TrimSpace(sc.Bytes())
		if len(data) == 0 {
			continue
		}
		if fn(data) != nil {
			bad++
		}
	}
	return bad, sc.Err()
}

// Close marks the store closed (everything is already on disk).
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	return nil
}

var errClosed = errors.New("the history is closed")

// --- writing files ---------------------------------------------------------------

// writeAtomic replaces path with data (write to a temporary file, then rename).
func writeAtomic(path string, data []byte) error { return writeAtomicMode(path, data, 0o644) }

// writeAtomicMode writes a complete new file and then replaces path with it.
func writeAtomicMode(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	os.Remove(tmp) // a leftover would keep its old permissions
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func appendLine(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (s *Store) saveSites() error {
	if s.Dir == "" {
		return nil
	}
	b, err := json.MarshalIndent(struct {
		Sites []Site `json:"sites"`
	}{s.sites}, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.Dir, "sites.json"), append(b, '\n'))
}

// --- speed tests -------------------------------------------------------------------

// RecordSpeedtest stores a speed test result.
func (s *Store) RecordSpeedtest(result SpeedtestRecord) error {
	raw, err := json.Marshal(result.Raw)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errClosed
	}
	if s.Dir != "" {
		if err := appendLine(filepath.Join(s.Dir, "speedtests.jsonl"), raw); err != nil {
			return err
		}
	}
	s.speed = append(s.speed, raw)
	return nil
}

// LatestSpeedtest returns the raw JSON of the most recent speed test (nil if none).
func (s *Store) LatestSpeedtest() (json.RawMessage, error) {
	list, err := s.Speedtests(1)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return list[0], nil
}

// Speedtests returns the raw JSON of the newest speed tests, newest first.
func (s *Store) Speedtests(limit int) ([]json.RawMessage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []json.RawMessage{}
	for i := len(s.speed) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, s.speed[i])
	}
	return out, nil
}

// --- sites -------------------------------------------------------------------------

// AddSite registers a site to monitor. It returns true if it was newly added.
func (s *Store) AddSite(rawURL, kind string) (bool, error) {
	u, err := ValidateURL(rawURL)
	if err != nil {
		return false, err
	}
	if kind == "" {
		kind = KindUser
	}
	if kind != KindReference && kind != KindUser {
		return false, inputError("kind must be 'reference' or 'user'")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.sites {
		if st.URL == u {
			return false, nil
		}
	}
	s.sites = append(s.sites, Site{URL: u, Kind: kind, AddedAt: NowISO()})
	if err := s.saveSites(); err != nil {
		s.sites = s.sites[:len(s.sites)-1]
		return false, err
	}
	return true, nil
}

// SetSiteInterval changes how often the website u is checked (seconds; 0 =
// as often as the internet). The change is recorded in the history, so the
// checks it misses later are counted with the right interval.
func (s *Store) SetSiteInterval(u string, seconds int) error {
	if seconds != 0 && (seconds < MinIntervalSeconds || seconds > MaxIntervalSeconds) {
		return inputError("the interval must be from %d seconds to %d hours", MinIntervalSeconds, MaxIntervalSeconds/3600)
	}
	s.mu.Lock()
	idx := -1
	for i, st := range s.sites {
		if st.URL == u {
			idx = i
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		return inputError("%s is not monitored", u)
	}
	if s.sites[idx].Kind == KindReference {
		s.mu.Unlock()
		return inputError("reference sites are checked as often as the internet")
	}
	prev := s.sites[idx].IntervalSeconds
	s.sites[idx].IntervalSeconds = seconds
	if err := s.saveSites(); err != nil {
		s.sites[idx].IntervalSeconds = prev
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()
	if prev == seconds {
		return nil
	}
	at := now()
	return s.writeAudit(line{Event: &lineEvent{Type: "interval", At: ISO(at), URL: u, Every: int64(seconds)}}, at)
}

// SiteInterval is how often u is checked (0: as often as the internet).
func (s *Store) SiteInterval(u string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, st := range s.sites {
		if st.URL == u {
			return st.IntervalSeconds
		}
	}
	return 0
}

// RemoveSite stops monitoring url (its history is kept). Returns true if removed.
func (s *Store) RemoveSite(u string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, st := range s.sites {
		if st.URL == u {
			old := s.sites
			s.sites = append(append([]Site{}, s.sites[:i]...), s.sites[i+1:]...)
			if err := s.saveSites(); err != nil {
				s.sites = old
				return false, err
			}
			return true, nil
		}
	}
	return false, nil
}

// ReplaceSite substitutes oldURL with newURL keeping its kind. Returns true if replaced.
func (s *Store) ReplaceSite(oldURL, newURL string) (bool, error) {
	nu, err := ValidateURL(newURL)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, st := range s.sites {
		if st.URL == nu && nu != oldURL {
			return false, inputError("%s is already monitored", nu)
		}
		if st.URL == oldURL {
			idx = i
		}
	}
	if idx < 0 {
		return false, nil
	}
	prev := s.sites[idx].URL
	s.sites[idx].URL = nu
	if err := s.saveSites(); err != nil {
		s.sites[idx].URL = prev
		return false, err
	}
	return true, nil
}

// Sites lists registered sites (reference sites first, then by date added), optionally of one kind.
func (s *Store) Sites(kind string) ([]Site, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sitesLocked(kind), nil
}

func (s *Store) sitesLocked(kind string) []Site {
	out := []Site{}
	for _, st := range s.sites {
		if kind == "" || st.Kind == kind {
			out = append(out, st)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := out[i].Kind == KindReference, out[j].Kind == KindReference
		if ri != rj {
			return ri
		}
		if out[i].AddedAt != out[j].AddedAt {
			return out[i].AddedAt < out[j].AddedAt
		}
		return out[i].URL < out[j].URL
	})
	return out
}

// SiteURLs lists the URLs of registered sites (reference sites first).
func (s *Store) SiteURLs(kind string) ([]string, error) {
	sites, _ := s.Sites(kind)
	out := make([]string, len(sites))
	for i, st := range sites {
		out[i] = st.URL
	}
	return out, nil
}

// SiteKinds maps every registered URL to its kind.
func (s *Store) SiteKinds() (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.sites))
	for _, st := range s.sites {
		out[st.URL] = st.Kind
	}
	return out, nil
}

// EnsureReferenceSites seeds urls (or the defaults) when no reference site exists.
func (s *Store) EnsureReferenceSites(urls []string) ([]string, error) {
	existing, _ := s.Sites(KindReference)
	if len(existing) == 0 {
		if len(urls) == 0 {
			urls = DefaultReferenceSites
		}
		for _, u := range urls {
			if _, err := s.AddSite(u, KindReference); err != nil {
				return nil, err
			}
		}
	}
	return s.SiteURLs(KindReference)
}

// --- recording ----------------------------------------------------------------------

func (s *Store) internErr(e string) uint16 {
	if i, ok := s.errIdx[e]; ok {
		return i
	}
	if len(s.errs) >= 1<<16-1 { // absurdly many distinct errors: keep the text generic
		return s.internErr("error")
	}
	s.errs = append(s.errs, e)
	i := uint16(len(s.errs) - 1)
	s.errIdx[e] = i
	return i
}

func less(a, b *cycleSum) bool {
	if a.at != b.at {
		return a.at < b.at
	}
	return a.firstSeq < b.firstSeq
}

// orderedIndex finds c in the ordered cycle list (-1 if absent).
func (s *Store) orderedIndex(c *cycleSum) int {
	i := sort.Search(len(s.ordered), func(i int) bool { return !less(s.ordered[i], c) })
	for ; i < len(s.ordered) && s.ordered[i].at == c.at; i++ {
		if s.ordered[i] == c {
			return i
		}
	}
	return -1
}

// insertOrdered adds c to the ordered cycle list at its place.
func (s *Store) insertOrdered(c *cycleSum) {
	n := len(s.ordered)
	if n == 0 || !less(c, s.ordered[n-1]) {
		s.ordered = append(s.ordered, c)
		return
	}
	i := sort.Search(n, func(i int) bool { return less(c, s.ordered[i]) })
	s.ordered = append(s.ordered, nil)
	copy(s.ordered[i+1:], s.ordered[i:])
	s.ordered[i] = c
}

// apply adds one history line to the in-memory indexes (write lock held, or loading).
func (s *Store) apply(l parsedLine) {
	if l.gap != nil {
		s.applyGap(l.gap)
	}
	if l.event != nil {
		s.applyEvent(l.event)
	}
	for _, it := range l.items {
		s.touch(it.at)
		c := it.cycle
		if c == "" {
			c = l.cycle
		}
		s.seq++
		r := rec{at: it.at, seq: s.seq, lat: it.ms, status: int16(it.status), err: s.internErr(it.err), avail: it.ok, ref: it.ref}
		if c != "" {
			idx, known := s.cycleIdx[c]
			if !known {
				s.cycles = append(s.cycles, &cycleSum{id: c, at: r.at, firstSeq: r.seq})
				idx = uint32(len(s.cycles) - 1)
				s.cycleIdx[c] = idx
				s.insertOrdered(s.cycles[idx])
			}
			cs := s.cycles[idx]
			if r.at < cs.at { // an earlier check of a known cycle: move it
				if i := s.orderedIndex(cs); i >= 0 {
					s.ordered = append(s.ordered[:i], s.ordered[i+1:]...)
				}
				cs.at = r.at
				s.insertOrdered(cs)
			}
			if r.ref && !r.local() { // a check this computer blocked says nothing about the internet
				cs.refTotal++
				if r.avail {
					cs.refOK++
				}
			}
			r.cycle = idx
		}
		sr := s.byURL[it.url]
		if sr == nil {
			sr = &series{url: it.url}
			s.byURL[it.url] = sr
		}
		// keep (at, seq) order: append, or insert after equal timestamps
		n := len(sr.recs)
		if n == 0 || sr.recs[n-1].at <= r.at {
			sr.recs = append(sr.recs, r)
		} else {
			i := sort.Search(n, func(i int) bool { return sr.recs[i].at > r.at })
			sr.recs = append(sr.recs, rec{})
			copy(sr.recs[i+1:], sr.recs[i:])
			sr.recs[i] = r
		}
	}
}

// Record persists results as one history line. cycle tags results that do
// not carry their own.
func (s *Store) Record(results []Result, cycle string) error {
	if len(results) == 0 {
		return nil
	}
	kinds, _ := s.SiteKinds()
	s.recordMu.Lock() // serialises the use of s.strs
	defer s.recordMu.Unlock()
	l := line{Cycle: cycle}
	if l.Cycle == "" {
		l.Cycle = results[0].Cycle
	}
	for _, r := range results {
		at := r.CheckedAt
		if at == "" {
			at = NowISO()
		}
		t, ok, err := ParseTimestamp(at)
		if err != nil || !ok {
			return inputError("invalid check time %q", at)
		}
		it := lineItem{URL: r.URL, At: ISO(t), Status: r.Status, MS: r.LatencyMS, OK: r.Available, Error: r.Error,
			Ref: kinds[r.URL] == KindReference}
		if r.Cycle != "" && r.Cycle != l.Cycle {
			it.Cycle = r.Cycle
		}
		l.Results = append(l.Results, it)
	}
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	parsed, err := parseLine(data, s.strs)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errClosed
	}
	if s.Dir != "" {
		day := l.Results[0].At[:10]
		if err := appendLine(filepath.Join(s.historyDir(), day+".jsonl"), data); err != nil {
			return err
		}
	}
	s.apply(parsed)
	return nil
}

// PruneBefore deletes the history of the days before cutoff (UTC days),
// from disk and memory. It returns the number of day files removed.
func (s *Store) PruneBefore(cutoff time.Time) (int, error) {
	day := cutoff.UTC().Format("2006-01-02")
	limit := time.Date(cutoff.Year(), cutoff.Month(), cutoff.Day(), 0, 0, 0, 0, time.UTC).Unix()
	removed, keep, err := s.pruneLocked(day, limit)
	// the intervals in effect at the cutoff were recorded in the deleted days:
	// record them again on the first day kept
	for _, e := range keep {
		if werr := s.writeAudit(line{Event: &e}, time.Unix(limit, 0)); werr != nil && err == nil {
			err = werr
		}
	}
	return removed, err
}

func (s *Store) pruneLocked(day string, limit int64) (int, []lineEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var keep []lineEvent
	at := ISO(time.Unix(limit, 0))
	if i := sort.Search(len(s.intervals), func(i int) bool { return s.intervals[i].at >= limit }); i > 0 {
		keep = append(keep, lineEvent{Type: "interval", At: at, Every: s.intervals[i-1].every})
	}
	for u, list := range s.siteIntervals {
		if i := sort.Search(len(list), func(i int) bool { return list[i].at >= limit }); i > 0 && list[i-1].every > 0 {
			keep = append(keep, lineEvent{Type: "interval", At: at, URL: u, Every: list[i-1].every})
		}
	}
	removed := 0
	if s.Dir != "" {
		files, _ := filepath.Glob(filepath.Join(s.historyDir(), "*.jsonl"))
		for _, f := range files {
			name := strings.TrimSuffix(filepath.Base(f), ".jsonl")
			if len(name) == 10 && name < day {
				if err := os.Remove(f); err != nil {
					return removed, nil, err
				}
				removed++
			}
		}
	}
	for _, sr := range s.byURL {
		i := sort.Search(len(sr.recs), func(i int) bool { return sr.recs[i].at >= limit })
		sr.recs = append([]rec(nil), sr.recs[i:]...)
	}
	kept := s.ordered[:0]
	for _, c := range s.ordered {
		if c.at >= limit {
			kept = append(kept, c)
		}
	}
	s.ordered = kept
	gaps := s.gaps[:0]
	for _, g := range s.gaps {
		if g.from >= limit || g.to == 0 || g.to >= limit {
			gaps = append(gaps, g)
		}
	}
	s.gaps = gaps
	if removed == 0 {
		keep = nil // nothing was deleted
	}
	return removed, keep, nil
}

// HistorySize describes the history on disk: how many day files, the
// oldest day, and how many bytes.
type HistorySize struct {
	Days   int
	Oldest string // YYYY-MM-DD ("" without history)
	Bytes  int64
}

// HistorySize measures the history on disk.
func (s *Store) HistorySize() HistorySize {
	var h HistorySize
	if s.Dir == "" {
		return h
	}
	files, _ := filepath.Glob(filepath.Join(s.historyDir(), "*.jsonl"))
	sort.Strings(files)
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".jsonl")
		if len(name) != 10 {
			continue
		}
		if h.Oldest == "" {
			h.Oldest = name
		}
		h.Days++
		if fi, err := os.Stat(f); err == nil {
			h.Bytes += fi.Size()
		}
	}
	return h
}

// DeleteHistory deletes every recorded check of urls, from the day files and
// from memory; the sites themselves are not touched. It returns the number of
// checks deleted. Day files are rewritten safely (temporary file + rename);
// lines of other sites are kept as they are.
func (s *Store) DeleteHistory(urls ...string) (int, error) {
	drop := map[string]bool{}
	for _, u := range urls {
		drop[u] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, errClosed
	}
	if s.Dir != "" {
		if err := s.rewriteHistory(drop); err != nil {
			return 0, err
		}
	}
	deleted := 0
	for u := range drop {
		sr := s.byURL[u]
		if sr == nil {
			continue
		}
		for i := range sr.recs { // the reference summary of the cycles loses these checks
			r := &sr.recs[i]
			if r.ref && r.cycle != 0 && !r.local() {
				c := s.cycles[r.cycle]
				c.refTotal--
				if r.avail {
					c.refOK--
				}
			}
		}
		deleted += len(sr.recs)
		delete(s.byURL, u)
	}
	return deleted, nil
}

func (s *Store) rewriteHistory(drop map[string]bool) error {
	files, err := filepath.Glob(filepath.Join(s.historyDir(), "*.jsonl"))
	if err != nil {
		return err
	}
	var needles [][]byte // the URLs as they appear in the files (JSON-escaped)
	for u := range drop {
		b, _ := json.Marshal(u)
		needles = append(needles, b[1:len(b)-1], []byte(u))
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var out bytes.Buffer
		changed := false
		for _, raw := range bytes.Split(data, []byte("\n")) {
			if len(bytes.TrimSpace(raw)) == 0 {
				continue
			}
			mentions := false
			for _, n := range needles {
				if bytes.Contains(raw, n) {
					mentions = true
					break
				}
			}
			var l line
			if !mentions || json.Unmarshal(raw, &l) != nil {
				out.Write(raw) // other sites only (or unreadable: keep it as it is)
				out.WriteByte('\n')
				continue
			}
			kept := l.Results[:0]
			for _, it := range l.Results {
				if !drop[it.URL] {
					kept = append(kept, it)
				}
			}
			if len(kept) == len(l.Results) {
				out.Write(raw)
				out.WriteByte('\n')
				continue
			}
			changed = true
			if len(kept) == 0 {
				continue
			}
			l.Results = kept
			b, err := json.Marshal(l)
			if err != nil {
				return err
			}
			out.Write(b)
			out.WriteByte('\n')
		}
		if !changed {
			continue
		}
		if out.Len() == 0 {
			if err := os.Remove(f); err != nil {
				return err
			}
			continue
		}
		if err := writeAtomic(f, out.Bytes()); err != nil {
			return err
		}
	}
	return nil
}

// Clear deletes every result (sites are kept).
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Dir != "" {
		files, _ := filepath.Glob(filepath.Join(s.historyDir(), "*.jsonl"))
		for _, f := range files {
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	fresh := newStore(s.Dir)
	s.byURL, s.errs, s.errIdx, s.cycles, s.cycleIdx, s.ordered = fresh.byURL, fresh.errs, fresh.errIdx, fresh.cycles, fresh.cycleIdx, nil
	return nil
}

// --- querying ----------------------------------------------------------------------------

// bounds converts optional ISO since/until into an inclusive range of unix seconds.
func bounds(since, until string) (int64, int64, error) {
	lo, hi := int64(-1<<62), int64(1<<62)
	if t, ok, err := ParseTimestamp(since); err != nil {
		return 0, 0, err
	} else if ok {
		lo = t.Unix()
		if t.Nanosecond() > 0 {
			lo++
		}
	}
	if t, ok, err := ParseTimestamp(until); err != nil {
		return 0, 0, err
	} else if ok {
		hi = t.Unix()
	}
	return lo, hi, nil
}

// span returns the index range of recs with lo <= at <= hi.
func span(recs []rec, lo, hi int64) (int, int) {
	i := sort.Search(len(recs), func(i int) bool { return recs[i].at >= lo })
	j := sort.Search(len(recs), func(i int) bool { return recs[i].at > hi })
	if j < i {
		j = i
	}
	return i, j
}

// matcher is the compiled form of a Query's per-result filters.
type matcher struct {
	s            *Store
	cycle        uint32
	noCycle      bool // asked for a cycle that does not exist
	cycles       map[uint32]bool
	available    *bool
	results      ResultSet // ok, fail, inconclusive (empty: every result)
	none         bool      // the filter keeps no check made (only not-monitored)
	refSite      bool
	perCheckKind bool
	errText      string // only failures with this error ("HTTP 404", "ConnectionError")
}

func (s *Store) compile(q Query) (*matcher, error) {
	m := &matcher{s: s, available: q.Available, refSite: q.ReferenceSite, perCheckKind: q.PerCheckKind, errText: q.Error}
	set, err := ParseResults(q.Result, ResultFiltersSite)
	if err != nil {
		return nil, err
	}
	if !set.All() {
		m.results = ResultSet{}
		for _, x := range []string{"ok", "fail", "inconclusive"} {
			if set[x] {
				m.results[x] = true
			}
		}
		m.none = len(m.results) == 0 // only not-monitored: no check made
	}
	if q.Cycle != "" {
		idx, ok := s.cycleIdx[q.Cycle]
		m.cycle, m.noCycle = idx, !ok
	}
	if q.FilterCycles {
		m.cycles = map[uint32]bool{}
		for _, c := range q.Cycles {
			if idx, ok := s.cycleIdx[c]; ok {
				m.cycles[idx] = true
			}
		}
	}
	return m, nil
}

func (m *matcher) trivial() bool {
	return m.cycle == 0 && !m.noCycle && m.cycles == nil && m.available == nil && m.results == nil && !m.none && m.errText == ""
}

func (m *matcher) cycleDown(idx uint32) bool { return idx != 0 && m.s.cycles[idx].down() }

// isRef: in lists of every site (PerCheckKind), a check of a reference site
// is never inconclusive.
func (m *matcher) isRef(r *rec) bool { return m.perCheckKind && r.ref }

func (m *matcher) match(r *rec) bool {
	if m.noCycle || (m.cycle != 0 && r.cycle != m.cycle) {
		return false
	}
	if m.cycles != nil && !m.cycles[r.cycle] {
		return false
	}
	if m.available != nil && r.avail != *m.available {
		return false
	}
	if m.errText != "" && (r.avail || m.s.errorOf(r) != m.errText) {
		return false
	}
	if m.none {
		return false
	}
	if m.results == nil {
		return true
	}
	return m.results[m.verdict(r)]
}

// verdict is ok, fail or inconclusive: failures while the internet was
// down, or blocked by this computer, tell nothing about the site.
func (m *matcher) verdict(r *rec) string {
	switch {
	case r.avail:
		return "ok"
	case r.local() || (!m.refSite && !m.isRef(r) && m.cycleDown(r.cycle)):
		return "inconclusive"
	}
	return "fail"
}

// selectSeries returns the series a query looks at, sorted by URL.
func (s *Store) selectSeries(q Query) []*series {
	var out []*series
	switch {
	case q.URL != "":
		if q.FilterURLs && !containsString(q.URLs, q.URL) {
			return nil
		}
		if sr := s.byURL[q.URL]; sr != nil {
			out = append(out, sr)
		}
	case q.FilterURLs:
		seen := map[string]bool{}
		for _, u := range q.URLs {
			if sr := s.byURL[u]; sr != nil && !seen[u] {
				seen[u] = true
				out = append(out, sr)
			}
		}
	default:
		for _, sr := range s.byURL {
			out = append(out, sr)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].url < out[j].url })
	return out
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Store) toResult(url string, r *rec) Result {
	out := Result{URL: url, Status: int(r.status), LatencyMS: r.lat, Available: r.avail, Error: s.errs[r.err],
		CheckedAt: ISO(time.Unix(r.at, 0))}
	if r.cycle != 0 {
		out.Cycle = s.cycles[r.cycle].id
	}
	return out
}

type hit struct {
	url string
	r   *rec
}

func before(a, b hit) bool {
	if a.r.at != b.r.at {
		return a.r.at < b.r.at
	}
	return a.r.seq < b.r.seq
}

// Results returns results oldest first, filtered by q. With a Limit the page
// is counted from the newest result (page 1 = Offset 0), still oldest first.
func (s *Store) Results(q Query) ([]Result, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lo, hi, err := bounds(q.Since, q.Until)
	if err != nil {
		return nil, err
	}
	m, err := s.compile(q)
	if err != nil {
		return nil, err
	}
	list := s.selectSeries(q)
	type cursor struct {
		sr     *series
		lo, hi int // remaining range [lo, hi)
	}
	cur := make([]cursor, 0, len(list))
	for _, sr := range list {
		i, j := span(sr.recs, lo, hi)
		if i < j {
			cur = append(cur, cursor{sr, i, j})
		}
	}
	var hits []hit
	if q.Limit > 0 {
		// newest first across all series, skipping Offset matches
		skip := q.Offset
		for len(hits) < q.Limit {
			best := -1
			for k := range cur {
				if cur[k].hi > cur[k].lo && (best < 0 || before(hit{"", &cur[best].sr.recs[cur[best].hi-1]}, hit{"", &cur[k].sr.recs[cur[k].hi-1]})) {
					best = k
				}
			}
			if best < 0 {
				break
			}
			c := &cur[best]
			c.hi--
			r := &c.sr.recs[c.hi]
			if !m.match(r) {
				continue
			}
			if skip > 0 {
				skip--
				continue
			}
			hits = append(hits, hit{c.sr.url, r})
		}
		reverse(hits)
	} else {
		for _, c := range cur {
			for i := c.lo; i < c.hi; i++ {
				if r := &c.sr.recs[i]; m.match(r) {
					hits = append(hits, hit{c.sr.url, r})
				}
			}
		}
		if len(cur) > 1 {
			sort.Slice(hits, func(i, j int) bool { return before(hits[i], hits[j]) })
		}
	}
	out := make([]Result, len(hits))
	for i, h := range hits {
		out[i] = s.toResult(h.url, h.r)
	}
	return out, nil
}

// ScanResults calls fn for every check between since and until (both optional),
// oldest first, without building a list in memory (exports of long histories).
// fn must not call the store. A non-nil error from fn stops the scan.
func (s *Store) ScanResults(since, until string, fn func(Result) error) error {
	lo, hi, err := bounds(since, until)
	if err != nil {
		return err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	type cursor struct {
		sr     *series
		at, hi int
	}
	var cur []cursor
	for _, sr := range s.selectSeries(Query{}) {
		if i, j := span(sr.recs, lo, hi); i < j {
			cur = append(cur, cursor{sr, i, j})
		}
	}
	for {
		best := -1
		for k := range cur {
			if cur[k].at < cur[k].hi && (best < 0 || before(hit{"", &cur[k].sr.recs[cur[k].at]}, hit{"", &cur[best].sr.recs[cur[best].at]})) {
				best = k
			}
		}
		if best < 0 {
			return nil
		}
		c := &cur[best]
		r := &c.sr.recs[c.at]
		c.at++
		if err := fn(s.toResult(c.sr.url, r)); err != nil {
			return err
		}
	}
}

// Count returns the number of results matching q.
func (s *Store) Count(q Query) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lo, hi, err := bounds(q.Since, q.Until)
	if err != nil {
		return 0, err
	}
	m, err := s.compile(q)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, sr := range s.selectSeries(q) {
		i, j := span(sr.recs, lo, hi)
		if m.trivial() {
			n += j - i
			continue
		}
		for k := i; k < j; k++ {
			if m.match(&sr.recs[k]) {
				n++
			}
		}
	}
	return n, nil
}

// Series is the light timeline of one URL (checked_at / available / cycle), oldest first.
func (s *Store) Series(u, since, until string) ([]Point, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lo, hi, err := bounds(since, until)
	if err != nil {
		return nil, err
	}
	out := []Point{}
	sr := s.byURL[u]
	if sr == nil {
		return out, nil
	}
	i, j := span(sr.recs, lo, hi)
	out = make([]Point, 0, j-i)
	for k := i; k < j; k++ {
		r := &sr.recs[k]
		p := Point{CheckedAt: ISO(time.Unix(r.at, 0)), Available: r.avail}
		if r.cycle != 0 {
			p.Cycle = s.cycles[r.cycle].id
		}
		out = append(out, p)
	}
	return out, nil
}

// LastBefore returns the most recent result for url strictly before ts (nil if none).
func (s *Store) LastBefore(u, ts string) (*Result, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok, err := ParseTimestamp(ts)
	if err != nil || !ok {
		return nil, err
	}
	limit := t.Unix()
	if t.Nanosecond() > 0 {
		limit++
	}
	sr := s.byURL[u]
	if sr == nil {
		return nil, nil
	}
	i := sort.Search(len(sr.recs), func(i int) bool { return sr.recs[i].at >= limit })
	if i == 0 {
		return nil, nil
	}
	r := s.toResult(u, &sr.recs[i-1])
	return &r, nil
}

// aggregateLocked computes the totals of one URL in [lo, hi] (zero values when it has no checks).
func (s *Store) aggregateLocked(u string, lo, hi int64) Aggregate {
	a := Aggregate{URL: u}
	sr := s.byURL[u]
	if sr == nil {
		return a
	}
	i, j := span(sr.recs, lo, hi)
	if i == j {
		return a
	}
	a.Checks = j - i
	var sum, minL, maxL float64
	var last int64
	for k := i; k < j; k++ {
		r := &sr.recs[k]
		if r.at > last {
			last = r.at
		}
		if !r.avail {
			continue
		}
		if a.OK == 0 || r.lat < minL {
			minL = r.lat
		}
		if a.OK == 0 || r.lat > maxL {
			maxL = r.lat
		}
		a.OK++
		sum += r.lat
	}
	a.Failed = a.Checks - a.OK
	a.UptimePct = Round(100*float64(a.OK)/float64(a.Checks), 2)
	if a.OK > 0 {
		a.AvgLatencyMS = F(Round(sum/float64(a.OK), 2))
		a.MinLatencyMS = F(Round(minL, 2))
		a.MaxLatencyMS = F(Round(maxL, 2))
	}
	a.LastCheckedAt = S(ISO(time.Unix(last, 0)))
	return a
}

// Aggregate computes per-URL totals: checks, ok, avg/min/max latency of OK checks.
func (s *Store) Aggregate(urls []string, since, until string) (map[string]Aggregate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lo, hi, err := bounds(since, until)
	if err != nil {
		return nil, err
	}
	out := map[string]Aggregate{}
	for _, u := range urls {
		if a := s.aggregateLocked(u, lo, hi); a.Checks > 0 {
			out[u] = a
		}
	}
	return out, nil
}

// URLs lists distinct URLs that have at least one recorded result.
func (s *Store) URLs() ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []string{}
	for u, sr := range s.byURL {
		if len(sr.recs) > 0 {
			out = append(out, u)
		}
	}
	sort.Strings(out)
	return out, nil
}

// cycleRange returns the reference cycles in [since, until] (ordered oldest
// first) that match state ("", "up" or "down").
func (s *Store) cycleRange(since, until, state string) ([]*cycleSum, error) {
	switch state {
	case "", "up", "down":
	default:
		return nil, inputError("result must be one of %s", strings.Join(ResultFiltersInternet, ", "))
	}
	lo, hi, err := bounds(since, until)
	if err != nil {
		return nil, err
	}
	i := sort.Search(len(s.ordered), func(i int) bool { return s.ordered[i].at >= lo })
	var out []*cycleSum
	for ; i < len(s.ordered) && s.ordered[i].at <= hi; i++ {
		c := s.ordered[i]
		if c.refTotal == 0 || (state == "up" && c.refOK == 0) || (state == "down" && c.refOK > 0) {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

// cyclesInLocked returns the reference cycles with lo <= at <= hi, oldest first.
func (s *Store) cyclesInLocked(lo, hi int64) []*cycleSum {
	i := sort.Search(len(s.ordered), func(i int) bool { return s.ordered[i].at >= lo })
	var out []*cycleSum
	for ; i < len(s.ordered) && s.ordered[i].at <= hi; i++ {
		if s.ordered[i].refTotal > 0 {
			out = append(out, s.ordered[i])
		}
	}
	return out
}

// cycleBeforeLocked is the last reference cycle with at < t (nil if none).
func (s *Store) cycleBeforeLocked(t int64) *cycleSum {
	i := sort.Search(len(s.ordered), func(i int) bool { return s.ordered[i].at >= t })
	for i--; i >= 0; i-- {
		if s.ordered[i].refTotal > 0 {
			return s.ordered[i]
		}
	}
	return nil
}

// lastBeforeLocked is the last check of url with at < t (nil if none).
func (s *Store) lastBeforeLocked(url string, t int64) *rec {
	sr := s.byURL[url]
	if sr == nil {
		return nil
	}
	i := sort.Search(len(sr.recs), func(i int) bool { return sr.recs[i].at >= t })
	if i == 0 {
		return nil
	}
	return &sr.recs[i-1]
}

func toState(c *cycleSum) CycleState {
	return CycleState{Cycle: c.id, CheckedAt: ISO(time.Unix(c.at, 0)), Available: c.refOK > 0, Reachable: int(c.refOK), Total: int(c.refTotal)}
}

// CycleStates returns one entry per check cycle that included reference
// sites, oldest first. Limit/Offset page from the newest cycle.
func (s *Store) CycleStates(since, until string, limit, offset int, state string) ([]CycleState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list, err := s.cycleRange(since, until, state)
	if err != nil {
		return nil, err
	}
	if limit > 0 {
		end := len(list) - offset
		if end < 0 {
			end = 0
		}
		start := end - limit
		if start < 0 {
			start = 0
		}
		list = list[start:end]
	}
	out := make([]CycleState, len(list))
	for i, c := range list {
		out[i] = toState(c)
	}
	return out, nil
}

// CountCycles returns the number of check cycles that included reference sites.
func (s *Store) CountCycles(since, until, state string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list, err := s.cycleRange(since, until, state)
	return len(list), err
}

// CycleBefore returns the last reference cycle strictly before ts (nil if none).
func (s *Store) CycleBefore(ts string) (*CycleState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok, err := ParseTimestamp(ts)
	if err != nil || !ok {
		return nil, err
	}
	limit := t.Unix()
	if t.Nanosecond() > 0 {
		limit++
	}
	i := sort.Search(len(s.ordered), func(i int) bool { return s.ordered[i].at >= limit })
	for i--; i >= 0; i-- {
		if c := s.ordered[i]; c.refTotal > 0 {
			st := toState(c)
			return &st, nil
		}
	}
	return nil, nil
}
