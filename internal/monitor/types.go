package monitor

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Site kinds.
const (
	KindReference = "reference"
	KindUser      = "user"
)

// MinReferenceSites is the recommended minimum for trustworthy detection.
const MinReferenceSites = 3

// DefaultReferenceSites are highly available sites used to decide whether the internet is reachable.
var DefaultReferenceSites = []string{
	"https://www.google.com",
	"https://www.cloudflare.com",
	"https://www.microsoft.com",
}

// Result filters of the lists of checks: one or several of these,
// separated by commas (see ParseResults). not-monitored keeps the checks
// that were due while imon was not checking (and, in the recent checks, the
// periods it could not monitor); for the internet, inconclusive means the
// same (a check of the internet is never inconclusive otherwise).
var (
	ResultFiltersSite     = []string{"ok", "fail", "inconclusive", ResultNotMonitored}
	ResultFiltersInternet = []string{"up", "down", "inconclusive", ResultNotMonitored}
)

// DefaultDataDir is where imon keeps its JSON files:
// Windows %AppData%\imon, macOS ~/Library/Application Support/imon, Linux ~/.config/imon.
func DefaultDataDir() string {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "imon")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}
	return filepath.Join(home, ".imon")
}

// ValidateURL returns a normalised URL or an error if it is not http(s).
func ValidateURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	lower := strings.ToLower(u)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "", inputError("URL must start with http:// or https://")
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" || strings.Contains(u, " ") {
		return "", inputError("URL is not valid")
	}
	return u, nil
}

// Site is a monitored site.
type Site struct {
	URL     string `json:"url"`
	Kind    string `json:"kind"`
	AddedAt string `json:"added_at"`
	// IntervalSeconds: how often this website is checked; 0 (and always for
	// reference sites) = as often as the internet (Settings.IntervalSeconds).
	IntervalSeconds int `json:"interval_seconds,omitempty"`
}

// Result is one availability check. Error and Cycle are empty when unset.
type Result struct {
	URL       string  `json:"url"`
	Status    int     `json:"status"`
	LatencyMS float64 `json:"latency_ms"`
	Available bool    `json:"available"`
	Error     string  `json:"error"`
	CheckedAt string  `json:"checked_at"`
	Cycle     string  `json:"cycle"`
}

// MarshalJSON writes empty Error/Cycle as null.
func (r Result) MarshalJSON() ([]byte, error) {
	type plain struct {
		URL       string  `json:"url"`
		Status    int     `json:"status"`
		LatencyMS float64 `json:"latency_ms"`
		Available bool    `json:"available"`
		Error     *string `json:"error"`
		CheckedAt string  `json:"checked_at"`
		Cycle     *string `json:"cycle"`
	}
	p := plain{URL: r.URL, Status: r.Status, LatencyMS: r.LatencyMS, Available: r.Available, CheckedAt: r.CheckedAt}
	if r.Error != "" {
		p.Error = &r.Error
	}
	if r.Cycle != "" {
		p.Cycle = &r.Cycle
	}
	return json.Marshal(p)
}

// ErrorOrStatus is the error text, or "HTTP <status>" when there is none.
func (r Result) ErrorOrStatus() string {
	if r.Error != "" {
		return r.Error
	}
	return fmt.Sprintf("HTTP %d", r.Status)
}

// Point is one entry of a light timeline (series).
type Point struct {
	CheckedAt string `json:"checked_at"`
	Available bool   `json:"available"`
	Cycle     string `json:"cycle"`
}

// CycleState summarises the reference sites of one check cycle.
type CycleState struct {
	Cycle     string `json:"cycle"`
	CheckedAt string `json:"checked_at"`
	Available bool   `json:"available"` // at least one reference site answered
	Reachable int    `json:"reachable"`
	Total     int    `json:"total"`
}

// Aggregate holds per-URL totals.
type Aggregate struct {
	URL           string   `json:"url"`
	Checks        int      `json:"checks"`
	OK            int      `json:"ok"`
	Failed        int      `json:"failed"`
	UptimePct     float64  `json:"uptime_pct"`
	AvgLatencyMS  *float64 `json:"avg_latency_ms"`
	MinLatencyMS  *float64 `json:"min_latency_ms"`
	MaxLatencyMS  *float64 `json:"max_latency_ms"`
	LastCheckedAt *string  `json:"last_checked_at"`
}

// Query filters results. URLs/Cycles are only applied when FilterURLs /
// FilterCycles is set (an empty list then matches nothing). Limit/Offset
// select a page counted from the newest result.
type Query struct {
	URL          string
	URLs         []string
	FilterURLs   bool
	Since, Until string
	Cycle        string
	Cycles       []string
	FilterCycles bool
	Available    *bool
	// Result filters by verdict: ok, fail, inconclusive or not-monitored,
	// or several of them separated by commas (see ParseResults).
	Result string
	// ReferenceSite: failures are plain failures, never inconclusive.
	ReferenceSite bool
	// PerCheckKind: in lists of every site, failures of reference sites are
	// plain failures (each check by the kind of its site when it was made).
	PerCheckKind bool
	// Error keeps the failures with this error text ("HTTP 404", "ConnectionError").
	Error         string
	Limit, Offset int
}

// SpeedtestRecord is what the store needs to persist a speed test; Raw is
// the full result, stored as JSON and returned as-is by LatestSpeedtest.
type SpeedtestRecord struct {
	MeasuredAt   string
	DownloadMbps *float64
	UploadMbps   *float64
	PingMS       *float64
	Raw          any
}
