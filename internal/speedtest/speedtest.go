// Package speedtest measures internet speed: download, upload and ping.
//
//   - download: streams DownloadBytes from DownloadURL and measures the
//     throughput from the first byte received (a time cap keeps slow links
//     from blocking the app for too long);
//   - upload: POSTs UploadBytes of random data to UploadURL;
//   - ping: TCP connect time to the reference sites (ICMP would need
//     administrator rights), best of a few attempts per host; the reported
//     ping is the best host.
//
// The defaults use Cloudflare's public speed-test endpoints; any URL that
// serves a large response / accepts a POST body works.
package speedtest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

// Defaults.
const (
	DefaultDownloadURL   = "https://speed.cloudflare.com/__down?bytes={bytes}"
	DefaultUploadURL     = "https://speed.cloudflare.com/__up"
	DefaultDownloadBytes = 10 * 1024 * 1024
	DefaultUploadBytes   = 2 * 1024 * 1024
	MaxSeconds           = 15 // per direction
	defaultTimeout       = 10 * time.Second
)

// Options configure a speed test. Zero values mean the defaults.
type Options struct {
	DownloadURL   string
	UploadURL     string
	DownloadBytes int64
	UploadBytes   int64
	PingHosts     []string
	Timeout       time.Duration
}

func (o Options) withDefaults() Options {
	if o.DownloadURL == "" {
		o.DownloadURL = DefaultDownloadURL
	}
	if o.UploadURL == "" {
		o.UploadURL = DefaultUploadURL
	}
	if o.DownloadBytes <= 0 {
		o.DownloadBytes = DefaultDownloadBytes
	}
	if o.UploadBytes <= 0 {
		o.UploadBytes = DefaultUploadBytes
	}
	if o.Timeout <= 0 {
		o.Timeout = defaultTimeout
	}
	return o
}

// Measure is one direction of a speed test.
type Measure struct {
	Bytes   int64    `json:"bytes"`
	Seconds float64  `json:"seconds"`
	Mbps    *float64 `json:"mbps"`
}

// Ping is the TCP connect time to one host (MS nil when unreachable).
type Ping struct {
	Host string   `json:"host"`
	MS   *float64 `json:"ms"`
}

// Errors keeps failures in the order they happened (ping, download, upload).
type Errors []ErrorEntry

// ErrorEntry is one failed part of a speed test.
type ErrorEntry struct{ Part, Message string }

// MarshalJSON writes the errors as an object, in order.
func (e Errors) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, x := range e {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(x.Part)
		v, _ := json.Marshal(x.Message)
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// UnmarshalJSON reads an object keeping the key order.
func (e *Errors) UnmarshalJSON(data []byte) error {
	*e = nil
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil { // null
		return nil
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return errors.New("errors: expected an object")
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		var v any
		if err := dec.Decode(&v); err != nil {
			return err
		}
		msg, ok := v.(string)
		if !ok {
			msg = fmt.Sprint(v)
		}
		*e = append(*e, ErrorEntry{fmt.Sprint(kt), msg})
	}
	return nil
}

// Get returns the message of one part ("" if it did not fail).
func (e Errors) Get(part string) string {
	for _, x := range e {
		if x.Part == part {
			return x.Message
		}
	}
	return ""
}

// Result of a speed test.
type Result struct {
	MeasuredAt      string   `json:"measured_at"`
	DownloadMbps    *float64 `json:"download_mbps"`
	UploadMbps      *float64 `json:"upload_mbps"`
	PingMS          *float64 `json:"ping_ms"`
	Download        *Measure `json:"download"`
	Upload          *Measure `json:"upload"`
	Ping            []Ping   `json:"ping"`
	Errors          Errors   `json:"errors"`
	DurationSeconds float64  `json:"duration_seconds"`
	OK              bool     `json:"ok"`
}

// Record converts the result for storage.
func (r *Result) Record() monitor.SpeedtestRecord {
	return monitor.SpeedtestRecord{MeasuredAt: r.MeasuredAt, DownloadMbps: r.DownloadMbps, UploadMbps: r.UploadMbps, PingMS: r.PingMS, Raw: r}
}

// ErrorSummary is "part: message; part: message".
func (r *Result) ErrorSummary() string {
	parts := make([]string, len(r.Errors))
	for i, e := range r.Errors {
		parts[i] = e.Part + ": " + e.Message
	}
	return strings.Join(parts, "; ")
}

func mbps(numBytes int64, seconds float64) *float64 {
	if seconds <= 0 {
		return nil
	}
	return monitor.F(monitor.Round(float64(numBytes)*8/seconds/1e6, 2))
}

// minSeconds is the shortest time a transfer is reported to have taken: a
// very fast transfer (a test on the loopback, or a coarse clock such as the
// one on Windows) can finish within one clock tick and measure as 0 seconds,
// which would leave the speed missing.
const minSeconds = 0.001

// atLeast returns seconds, but never less than minSeconds.
func atLeast(seconds float64) float64 {
	if seconds < minSeconds {
		return minSeconds
	}
	return seconds
}

// idleTimer cancels a request when no progress is made for timeout.
type idleTimer struct {
	timer   *time.Timer
	timeout time.Duration
}

func newIdleTimer(timeout time.Duration, cancel func()) *idleTimer {
	return &idleTimer{time.AfterFunc(timeout, cancel), timeout}
}

func (t *idleTimer) touch() { t.timer.Reset(t.timeout) }
func (t *idleTimer) stop()  { t.timer.Stop() }

var client = &http.Client{Transport: &http.Transport{
	Proxy:               http.ProxyFromEnvironment,
	DialContext:         (&net.Dialer{Timeout: defaultTimeout}).DialContext,
	ForceAttemptHTTP2:   true,
	TLSHandshakeTimeout: defaultTimeout,
	DisableCompression:  true, // measure the real transfer
}}

type httpStatusError struct {
	code int
	url  string
}

func (e *httpStatusError) Error() string {
	kind := "Client"
	if e.code >= 500 {
		kind = "Server"
	}
	return fmt.Sprintf("%d %s Error: %s for url: %s", e.code, kind, http.StatusText(e.code), e.url)
}

// errName names an error like the Python version (exception class names).
func errName(err error) string {
	var hs *httpStatusError
	switch {
	case errors.As(err, &hs):
		return "HTTPError"
	case errors.Is(err, errNoData):
		return "RuntimeError"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "Timeout"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "Timeout"
	}
	return "ConnectionError"
}

var errNoData = errors.New("no data received")

func describe(err error) string {
	msg := errName(err) + ": " + err.Error()
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200])
	}
	return msg
}

// MeasureDownload streams numBytes from rawURL ("{bytes}" is replaced by the size).
func MeasureDownload(rawURL string, numBytes int64, timeout time.Duration, maxSeconds float64) (*Measure, error) {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if maxSeconds <= 0 {
		maxSeconds = MaxSeconds
	}
	rawURL = strings.ReplaceAll(rawURL, "{bytes}", strconv.FormatInt(numBytes, 10))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idle := newIdleTimer(timeout, cancel)
	defer idle.stop()
	requested := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", monitor.UserAgent())
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, &httpStatusError{resp.StatusCode, rawURL}
	}
	idle.touch()
	buf := make([]byte, 64*1024)
	var first time.Time
	var received int64
	for {
		n, rerr := resp.Body.Read(buf)
		nowT := time.Now()
		if n > 0 {
			idle.touch()
			if first.IsZero() {
				first = nowT
			}
			received += int64(n)
			if received >= numBytes || nowT.Sub(first).Seconds() >= maxSeconds {
				break
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			if received == 0 {
				return nil, rerr
			}
			break
		}
	}
	done := time.Now()
	if received == 0 {
		return nil, errNoData
	}
	// Throughput from the first byte excludes connection latency; when the
	// transfer is too short for that to be meaningful, use the whole request.
	elapsed := done.Sub(first).Seconds()
	if elapsed < 0.05 {
		elapsed = done.Sub(requested).Seconds()
	}
	elapsed = atLeast(elapsed)
	return &Measure{Bytes: received, Seconds: monitor.Round(elapsed, 4), Mbps: mbps(received, elapsed)}, nil
}

// MeasureUpload POSTs numBytes of random data to rawURL.
func MeasureUpload(rawURL string, numBytes int64, timeout time.Duration, maxSeconds float64) (*Measure, error) {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if maxSeconds <= 0 {
		maxSeconds = MaxSeconds
	}
	payload := make([]byte, numBytes)
	if _, err := rand.Read(payload); err != nil {
		return nil, err
	}
	readTimeout := timeout
	if d := time.Duration(maxSeconds * float64(time.Second)); d > readTimeout {
		readTimeout = d
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout+readTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("User-Agent", monitor.UserAgent())
	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20)) //nolint:errcheck // the body is irrelevant
	resp.Body.Close()
	elapsed := time.Since(started).Seconds()
	if resp.StatusCode >= 400 {
		return nil, &httpStatusError{resp.StatusCode, rawURL}
	}
	elapsed = atLeast(elapsed)
	return &Measure{Bytes: numBytes, Seconds: monitor.Round(elapsed, 4), Mbps: mbps(numBytes, elapsed)}, nil
}

// MeasurePing returns the TCP connect latency per host (MS nil when unreachable).
func MeasurePing(hosts []string, attempts int, timeout time.Duration) []Ping {
	if attempts <= 0 {
		attempts = 3
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	out := []Ping{}
	for _, raw := range hosts {
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		host, port := "", ""
		if u, err := url.Parse(raw); err == nil {
			host, port = u.Hostname(), u.Port()
			if port == "" {
				port = "443"
				if u.Scheme == "http" {
					port = "80"
				}
			}
		}
		var best *float64
		for i := 0; i < attempts && host != ""; i++ {
			t0 := time.Now()
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), timeout)
			if err != nil {
				continue
			}
			ms := float64(time.Since(t0).Microseconds()) / 1000
			conn.Close()
			if best == nil || ms < *best {
				best = monitor.F(ms)
			}
		}
		p := Ping{Host: host}
		if best != nil {
			p.MS = monitor.F(monitor.Round(*best, 1))
		}
		out = append(out, p)
	}
	return out
}

// Run runs all three measurements; failures are reported per part, not returned.
func Run(o Options) *Result {
	o = o.withDefaults()
	r := &Result{MeasuredAt: monitor.NowISO(), Ping: []Ping{}, Errors: Errors{}}
	t0 := time.Now()
	pingTimeout := o.Timeout
	if pingTimeout > 3*time.Second {
		pingTimeout = 3 * time.Second
	}
	r.Ping = MeasurePing(o.PingHosts, 3, pingTimeout)
	for _, p := range r.Ping {
		if p.MS != nil && (r.PingMS == nil || *p.MS < *r.PingMS) {
			r.PingMS = monitor.F(*p.MS)
		}
	}
	if r.PingMS == nil && len(o.PingHosts) > 0 {
		r.Errors = append(r.Errors, ErrorEntry{"ping", "no reference site reachable"})
	}
	if d, err := MeasureDownload(o.DownloadURL, o.DownloadBytes, o.Timeout, MaxSeconds); err != nil {
		r.Errors = append(r.Errors, ErrorEntry{"download", describe(err)})
	} else {
		r.Download, r.DownloadMbps = d, d.Mbps
	}
	if u, err := MeasureUpload(o.UploadURL, o.UploadBytes, o.Timeout, MaxSeconds); err != nil {
		r.Errors = append(r.Errors, ErrorEntry{"upload", describe(err)})
	} else {
		r.Upload, r.UploadMbps = u, u.Mbps
	}
	r.DurationSeconds = monitor.Round(time.Since(t0).Seconds(), 1)
	r.OK = len(r.Errors) == 0
	return r
}

var exclusive sync.Mutex

// RunExclusive runs a speed test unless one is already running (then it returns nil).
func RunExclusive(o Options) *Result {
	if !exclusive.TryLock() {
		return nil
	}
	defer exclusive.Unlock()
	return Run(o)
}

// Format is a one-line summary, e.g. "Download 93.4 Mbps · Upload 21.0 Mbps · Ping 12.3 ms".
func Format(r *Result) string {
	if r == nil {
		return "not measured yet"
	}
	part := func(label string, v *float64, unit string) string {
		if v == nil {
			return label + " failed"
		}
		return label + " " + monitor.PyFloat(*v) + " " + unit
	}
	return strings.Join([]string{
		part("Download", r.DownloadMbps, "Mbps"),
		part("Upload", r.UploadMbps, "Mbps"),
		part("Ping", r.PingMS, "ms"),
	}, " \u00b7 ")
}

// Parse decodes a stored result (nil input gives nil).
func Parse(raw json.RawMessage) *Result {
	if len(raw) == 0 {
		return nil
	}
	var r Result
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil
	}
	return &r
}
