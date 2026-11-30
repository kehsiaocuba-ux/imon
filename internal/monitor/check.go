package monitor

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/version"
)

// DefaultTimeout is the per-request timeout used when none is given.
const DefaultTimeout = 5 * time.Second

// maxBody caps how much of a response body is read per check.
const maxBody = 50 << 20

var errTooManyRedirects = errors.New("too many redirects")

// UserAgent identifies imon (used for the speed test).
func UserAgent() string {
	return "Mozilla/5.0 (compatible; imon/" + version.Version + "; +https://github.com/kehsiaocuba-ux/imon)"
}

// BrowserUserAgent is what availability checks send by default: many sites
// (bot protection of Akamai, Cloudflare...) answer 403 to anything that does
// not look like a web browser, although they work fine for people.
const BrowserUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// browserHeaders are the headers a browser sends when opening a page.
var browserHeaders = [][2]string{
	{"Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8"},
	{"Accept-Language", "en-US,en;q=0.9"},
	{"Accept-Encoding", "gzip, deflate, br"},
	{"Cache-Control", "no-cache"},
	{"Pragma", "no-cache"},
	{"Sec-Ch-Ua", `"Google Chrome";v="131", "Chromium";v="131", "Not_A Brand";v="24"`},
	{"Sec-Ch-Ua-Mobile", "?0"},
	{"Sec-Ch-Ua-Platform", `"Windows"`},
	{"Sec-Fetch-Dest", "document"},
	{"Sec-Fetch-Mode", "navigate"},
	{"Sec-Fetch-Site", "none"},
	{"Sec-Fetch-User", "?1"},
	{"Upgrade-Insecure-Requests", "1"},
}

// BlockedStatus reports whether an HTTP status usually means "the site works
// but refuses automated checks": login required (401), forbidden by bot
// protection (403, 406), rate limited (429) or LinkedIn's 999.
func BlockedStatus(status int) bool {
	switch status {
	case 401, 403, 406, 429, 999:
		return true
	}
	return false
}

// Checker performs availability checks. Like the Python version (requests),
// the timeout applies to connecting and to every wait for data, not to the
// whole transfer; redirects are followed (up to 30) and the body is read.
//
// A site counts as up when it answers with a status below 400, or with a
// "blocked" status (see BlockedStatus): the server is running and answering,
// it only refuses automated checks. Set BlockedCountsAsDown to be strict.
type Checker struct {
	Timeout             time.Duration
	UserAgent           string // "" = BrowserUserAgent
	BlockedCountsAsDown bool
	client              *http.Client
}

// NewChecker returns a checker with the given per-request timeout.
func NewChecker(timeout time.Duration) *Checker {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   timeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: timeout,
		// a fresh connection per check, so DNS, TCP and TLS are tested every time
		DisableKeepAlives: true,
	}
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 30 {
				return errTooManyRedirects
			}
			return nil
		},
	}
	return &Checker{Timeout: timeout, client: client}
}

// Check performs one availability check of url.
func (c *Checker) Check(rawURL string) Result {
	start := time.Now()
	fail := func(name string) Result {
		return Result{URL: rawURL, Status: 0, LatencyMS: 0, Available: false, Error: name, CheckedAt: NowISO()}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var timedOut, connected atomic.Bool
	timer := time.AfterFunc(c.Timeout, func() { timedOut.Store(true); cancel() })
	defer timer.Stop()
	trace := &httptrace.ClientTrace{
		GotConn:              func(httptrace.GotConnInfo) { connected.Store(true); timer.Reset(c.Timeout) },
		GotFirstResponseByte: func() { timer.Reset(c.Timeout) },
	}
	if !strings.Contains(rawURL, "://") {
		return fail("MissingSchema")
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, rawURL, nil)
	if err != nil {
		return fail("InvalidURL")
	}
	ua := c.UserAgent
	if ua == "" {
		ua = BrowserUserAgent
	}
	req.Header.Set("User-Agent", ua)
	for _, h := range browserHeaders {
		req.Header.Set(h[0], h[1])
	}
	// a fresh cookie jar per check: some protections set a cookie and redirect
	jar, _ := cookiejar.New(nil)
	client := *c.client
	client.Jar = jar
	resp, err := client.Do(req)
	if err != nil {
		return fail(classifyError(err, timedOut.Load(), connected.Load()))
	}
	defer resp.Body.Close()
	buf := make([]byte, 32*1024)
	var read int64
	for read < maxBody {
		n, err := resp.Body.Read(buf)
		read += int64(n)
		if n > 0 {
			timer.Reset(c.Timeout)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			if timedOut.Load() {
				return fail("ReadTimeout")
			}
			return fail("ConnectionError")
		}
	}
	latency := float64(time.Since(start).Microseconds()) / 1000
	return Result{
		URL:       rawURL,
		Status:    resp.StatusCode,
		LatencyMS: latency,
		Available: resp.StatusCode < 400 || (!c.BlockedCountsAsDown && BlockedStatus(resp.StatusCode)),
		CheckedAt: NowISO(),
	}
}

// classifyError names a failure like the Python version did (exception class names).
func classifyError(err error, timedOut, connected bool) string {
	if timedOut {
		if connected {
			return "ReadTimeout"
		}
		return "ConnectTimeout"
	}
	if errors.Is(err, errTooManyRedirects) {
		return "TooManyRedirects"
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && localBlock(errno) {
		return LocalBlockError // a firewall or antivirus on this computer refused it
	}
	var certErr *tls.CertificateVerificationError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var invalidCert x509.CertificateInvalidError
	var recordErr tls.RecordHeaderError
	var alertErr tls.AlertError
	if errors.As(err, &certErr) || errors.As(err, &unknownAuth) || errors.As(err, &hostErr) ||
		errors.As(err, &invalidCert) || errors.As(err, &recordErr) || errors.As(err, &alertErr) {
		return "SSLError"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		if connected {
			return "ReadTimeout"
		}
		return "ConnectTimeout"
	}
	if strings.Contains(err.Error(), "unsupported protocol scheme") {
		return "InvalidSchema"
	}
	return "ConnectionError"
}

// CheckMany checks urls one after another (in order).
func (c *Checker) CheckMany(urls []string) []Result {
	out := make([]Result, 0, len(urls))
	for _, u := range urls {
		out = append(out, c.Check(u))
	}
	return out
}

// NewCycleID returns a random 32-character hex id (like uuid4().hex).
func NewCycleID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%032x", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant
	return hex.EncodeToString(b[:])
}

// CheckAll checks every registered site now and records the results as one cycle.
func CheckAll(store *Store, checker *Checker) ([]Result, error) {
	targets, err := store.SiteURLs("")
	if err != nil {
		return nil, err
	}
	return checkTargets(store, checker, targets)
}

// CheckURLs checks urls now, plus the reference sites (so the internet state
// of this cycle is known) unless includeReference is false, and records the
// results as one cycle. Reference sites come first.
func CheckURLs(store *Store, checker *Checker, urls []string, includeReference bool) ([]Result, error) {
	var targets []string
	if includeReference {
		refs, err := store.SiteURLs(KindReference)
		if err != nil {
			return nil, err
		}
		targets = append(targets, refs...)
	}
	seen := map[string]bool{}
	for _, t := range targets {
		seen[t] = true
	}
	for _, u := range urls {
		if !seen[u] {
			targets = append(targets, u)
			seen[u] = true
		}
	}
	return checkTargets(store, checker, targets)
}

// ErrNoNetwork: the computer is not connected to any network, so nothing
// was checked (the period is recorded as not monitored).
var ErrNoNetwork = errors.New("this computer is not connected to any network: nothing was checked")

// ErrBlockedHere: every check was refused by this computer itself (a
// firewall or antivirus), so nothing was recorded as up or down.
var ErrBlockedHere = errors.New("a security program on this computer blocked every check (firewall or antivirus)")

func checkTargets(store *Store, checker *Checker, targets []string) ([]Result, error) {
	start := now()
	if store.Audit && !NetworkUp() { // do not force checks that cannot tell anything
		if err := store.OpenGap(start, ReasonNoNetwork); err != nil {
			return nil, err
		}
		return nil, ErrNoNetwork
	}
	cycle := NewCycleID()
	results := checker.CheckMany(targets)
	for i := range results {
		results[i].Cycle = cycle
	}
	if store.Audit {
		if err := store.auditCycle(start, results); err != nil {
			return results, err
		}
	}
	if err := store.Record(results, ""); err != nil {
		return results, err
	}
	return results, nil
}

// auditCycle decides whether the results of a cycle started at start can be
// recorded: when this computer blocked every check the period is a gap
// (ErrBlockedHere); otherwise a gap that was going on ends.
func (s *Store) auditCycle(start time.Time, results []Result) error {
	blocked := len(results) > 0
	for _, r := range results {
		blocked = blocked && r.Error == LocalBlockError
	}
	if blocked {
		if err := s.OpenGap(start, BlockedReason()); err != nil {
			return err
		}
		return ErrBlockedHere
	}
	return s.CloseGap(start)
}

// ActiveMonitor checks the registered sites on their schedule and records
// the results. The internet (the reference sites) is checked every
// Interval; each website every Site.IntervalSeconds (0: with the internet).
// Whenever a website is checked the reference sites are checked with it, so
// its result can always be judged (a failure while the internet is down is
// inconclusive). The site list is re-read before every cycle, so sites
// added or removed (e.g. in the app) take effect at once.
type ActiveMonitor struct {
	Store     *Store
	Checker   *Checker
	Interval  time.Duration
	OnResults func([]Result)
	// OnSkipped is called when a cycle recorded nothing because this
	// computer could not check (ErrNoNetwork, ErrBlockedHere).
	OnSkipped func(error)

	mu       sync.Mutex
	cycles   int
	lastTook time.Duration // how long the last cycle took
	// the schedule: when each target ("" = the internet) was last checked
	// (start and end of its cycle)
	lastStart, lastEnd map[string]time.Time
	wake               chan struct{}
	stop               chan struct{}
	done               chan struct{}
	running            atomic.Bool
}

// NewActiveMonitor creates a monitor; urls are registered as user sites.
func NewActiveMonitor(store *Store, urls []string, interval, timeout time.Duration, onResults func([]Result)) (*ActiveMonitor, error) {
	if interval <= 0 {
		return nil, inputError("interval must be > 0")
	}
	if store == nil {
		return nil, inputError("store is required")
	}
	for _, u := range urls {
		if _, err := store.AddSite(u, KindUser); err != nil {
			return nil, err
		}
	}
	return &ActiveMonitor{Store: store, Checker: NewChecker(timeout), Interval: interval, OnResults: onResults,
		wake: make(chan struct{}, 1)}, nil
}

// Cycles is the number of completed cycles.
func (m *ActiveMonitor) Cycles() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cycles
}

// LastCycleDuration is how long the last cycle took (0 before the first).
func (m *ActiveMonitor) LastCycleDuration() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastTook
}

// dueAtLocked is when target is due: its interval after the start of its
// last check, but never sooner than a fifth of it after that check ended
// (a slow check is not followed at once by another). Zero: due now.
func (m *ActiveMonitor) dueAtLocked(target string, every time.Duration) time.Time {
	start, ok := m.lastStart[target]
	if !ok {
		return time.Time{}
	}
	due := start.Add(every)
	if rest := m.lastEnd[target].Add(every / 5); rest.After(due) {
		due = rest
	}
	return due
}

// schedule reads the sites and returns them by URL, with the websites.
func (m *ActiveMonitor) schedule() (sites map[string]Site, refs, users []string) {
	list, _ := m.Store.Sites("")
	sites = map[string]Site{}
	for _, st := range list {
		sites[st.URL] = st
		if st.Kind == KindReference {
			refs = append(refs, st.URL)
		} else {
			users = append(users, st.URL)
		}
	}
	return sites, refs, users
}

// NextDue is when the next check is due (zero: now).
func (m *ActiveMonitor) NextDue() time.Time {
	sites, _, users := m.schedule()
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.dueAtLocked("", m.Interval)
	for _, u := range users {
		if d := m.dueAtLocked(u, m.everyLocked(u, sites)); d.Before(next) {
			next = d
		}
	}
	return next
}

func (m *ActiveMonitor) everyLocked(target string, sites map[string]Site) time.Duration {
	if st, ok := sites[target]; ok && st.Kind == KindUser && st.IntervalSeconds > 0 {
		return time.Duration(st.IntervalSeconds) * time.Second
	}
	return m.Interval
}

// Reschedule makes url due now (its interval changed, or it was added).
func (m *ActiveMonitor) Reschedule(url string) {
	m.mu.Lock()
	delete(m.lastStart, url)
	m.mu.Unlock()
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// RunDue runs one cycle with what is due at now: the internet when due,
// and the websites that are due (with the reference sites). It returns
// nil when nothing was due.
func (m *ActiveMonitor) RunDue(now time.Time) []Result {
	sites, refs, users := m.schedule()
	// due within a moment: checked now rather than a moment later
	isDue := func(target string, every time.Duration) bool {
		return !m.dueAtLocked(target, every).After(now.Add(min(time.Second, every/10)))
	}
	m.mu.Lock()
	inetDue := isDue("", m.Interval)
	var due []string
	for _, u := range users {
		if isDue(u, m.everyLocked(u, sites)) {
			due = append(due, u)
		}
	}
	m.mu.Unlock()
	if !inetDue && len(due) == 0 {
		return nil
	}
	return m.run(append(append([]string{}, refs...), due...), due)
}

// RunOnce runs one check cycle of every site.
func (m *ActiveMonitor) RunOnce() []Result {
	_, refs, users := m.schedule()
	return m.run(append(append([]string{}, refs...), users...), users)
}

// run checks targets (the reference sites and the websites users), records
// them and updates the schedule.
func (m *ActiveMonitor) run(targets, users []string) []Result {
	started := time.Now()
	var results []Result
	var err error
	if len(targets) > 0 {
		results, err = checkTargets(m.Store, m.Checker, targets)
	}
	if err != nil && !errors.Is(err, ErrNoNetwork) && !errors.Is(err, ErrBlockedHere) {
		log.Printf("imon: could not record results: %v", err)
	}
	ended := time.Now()
	m.mu.Lock()
	if m.lastStart == nil {
		m.lastStart, m.lastEnd = map[string]time.Time{}, map[string]time.Time{}
	}
	m.cycles++
	m.lastTook = ended.Sub(started)
	for _, t := range append([]string{""}, users...) { // the internet was checked with them
		m.lastStart[t], m.lastEnd[t] = started, ended
	}
	m.mu.Unlock()
	if (errors.Is(err, ErrNoNetwork) || errors.Is(err, ErrBlockedHere)) && m.OnSkipped != nil {
		m.OnSkipped(err)
	} else if m.OnResults != nil && len(results) > 0 {
		m.OnResults(results)
	}
	return results
}

// Run blocks and runs cycles until Stop is called or maxCycles (>0) is reached.
func (m *ActiveMonitor) Run(maxCycles int) {
	stop := make(chan struct{})
	m.mu.Lock()
	m.stop = stop
	m.mu.Unlock()
	m.loop(stop, maxCycles)
}

func (m *ActiveMonitor) loop(stop chan struct{}, maxCycles int) {
	var planned, sleptAt time.Time // when the next checks were due, and when the wait for them began
	for {
		if m.Store.Audit && !planned.IsZero() {
			m.auditWake(sleptAt, planned, time.Now())
		}
		if m.Store.Audit && !m.waitNetwork(stop) {
			return
		}
		m.RunDue(time.Now())
		if maxCycles > 0 && m.Cycles() >= maxCycles {
			return
		}
		for { // wait for the next check due (recomputed when the schedule changes)
			next := m.NextDue()
			sleptAt, planned = time.Now(), next
			remaining := time.Until(next)
			if remaining <= 0 {
				break
			}
			timer := time.NewTimer(remaining)
			select {
			case <-stop:
				timer.Stop()
				return
			case <-m.wake:
				timer.Stop()
				continue
			case <-timer.C:
			}
			break
		}
	}
}

// NetworkWait is how long a cycle waits for a network connection before it
// gives up (after waking up, Wi-Fi takes a few seconds to reconnect).
var NetworkWait = 20 * time.Second

// waitNetwork waits up to NetworkWait for a network connection; it returns
// false when the monitor is stopped meanwhile.
func (m *ActiveMonitor) waitNetwork(stop chan struct{}) bool {
	deadline := time.Now().Add(NetworkWait)
	for time.Now().Before(deadline) && !NetworkUp() {
		select {
		case <-stop:
			return false
		case <-time.After(min(2*time.Second, time.Until(deadline))):
		}
	}
	return true
}

// auditWake records a gap when imon woke up (at now) much later than
// planned - the wait began at sleptAt: the computer was asleep (its clock
// went on while imon was frozen) or too busy to run imon.
func (m *ActiveMonitor) auditWake(sleptAt, planned, now time.Time) {
	interval := m.interval()
	late := now.Round(0).Sub(planned.Round(0)) // on the clock on the wall
	if late < interval || late < time.Minute { // no check was missed
		return
	}
	if m.Store.covered(planned, now) { // already recorded (e.g. the system said it went to sleep)
		return
	}
	wall := now.Round(0).Sub(sleptAt.Round(0))
	mono := now.Sub(sleptAt) // the time imon ran (stops while asleep on most systems)
	reason := ReasonBusy
	if wall-mono > late/2 {
		reason = ReasonAsleep
	}
	if err := m.Store.AddGap(planned.UTC(), now.UTC(), reason); err != nil {
		log.Printf("imon: recording a gap: %v", err)
	}
}

func (m *ActiveMonitor) interval() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Interval
}

// SetInterval changes the time between cycles; it applies to the current wait.
func (m *ActiveMonitor) SetInterval(d time.Duration) {
	if d <= 0 {
		return
	}
	m.mu.Lock()
	m.Interval = d
	m.mu.Unlock()
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Start runs the monitor in the background.
func (m *ActiveMonitor) Start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running.Load() {
		return
	}
	stop, done := make(chan struct{}), make(chan struct{})
	m.stop, m.done = stop, done
	m.running.Store(true)
	go func() {
		defer close(done)
		defer m.running.Store(false)
		m.loop(stop, 0)
	}()
}

// Stop stops a background monitor, waiting up to joinTimeout for the current cycle.
func (m *ActiveMonitor) Stop(joinTimeout time.Duration) {
	m.mu.Lock()
	if m.stop != nil {
		select {
		case <-m.stop:
		default:
			close(m.stop)
		}
	}
	done := m.done
	m.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-time.After(joinTimeout):
		}
	}
}

// Running reports whether the background loop is active.
func (m *ActiveMonitor) Running() bool { return m.running.Load() }
