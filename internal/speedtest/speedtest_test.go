package speedtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

// speedServer: GET ?bytes=N streams N bytes, POST swallows the body.
type speedServer struct {
	srv        *httptest.Server
	URL        string
	failUpload atomic.Bool
}

func newSpeedServer(t *testing.T) *speedServer {
	s := &speedServer{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			io.Copy(io.Discard, r.Body)
			if s.failUpload.Load() {
				w.WriteHeader(500)
			}
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
		if n == 0 {
			n = 1024
		}
		w.Header().Set("Content-Length", strconv.Itoa(n))
		chunk := []byte(strings.Repeat("x", 65536))
		for n > 0 {
			k := n
			if k > len(chunk) {
				k = len(chunk)
			}
			w.Write(chunk[:k])
			n -= k
		}
	}))
	s.URL = s.srv.URL + "/"
	t.Cleanup(s.srv.Close)
	return s
}

func (s *speedServer) opts(ping ...string) Options {
	return Options{DownloadURL: s.URL + "down?bytes={bytes}", UploadURL: s.URL + "up", DownloadBytes: 512 * 1024, UploadBytes: 128 * 1024, PingHosts: ping}
}

func TestMeasurements(t *testing.T) {
	ss := newSpeedServer(t)
	ref := newSpeedServer(t)
	d, err := MeasureDownload(ss.URL+"down?bytes={bytes}", 512*1024, 0, 0)
	if err != nil || d.Bytes != 512*1024 || *d.Mbps <= 0 || d.Seconds <= 0 {
		t.Fatal(d, err)
	}
	u, err := MeasureUpload(ss.URL+"up", 128*1024, 0, 0)
	if err != nil || u.Bytes != 128*1024 || *u.Mbps <= 0 {
		t.Fatal(u, err)
	}
	p := MeasurePing([]string{ref.URL, "http://127.0.0.1:1"}, 3, 0)
	if p[0].Host != "127.0.0.1" || p[0].MS == nil || *p[0].MS >= 1000 || p[1].MS != nil {
		t.Fatalf("%+v", p)
	}

	r := Run(ss.opts(ref.URL))
	if !r.OK || len(r.Errors) != 0 || *r.DownloadMbps <= 0 || *r.UploadMbps <= 0 || r.PingMS == nil {
		t.Fatalf("%+v", r)
	}
	if !strings.HasSuffix(r.MeasuredAt, "+00:00") || r.DurationSeconds < 0 {
		t.Fatal(r.MeasuredAt)
	}
	text := Format(r)
	if !strings.HasPrefix(text, "Download ") || !strings.Contains(text, " Mbps \u00b7 Upload ") || !strings.Contains(text, " \u00b7 Ping ") {
		t.Fatal(text)
	}
	if Format(nil) != "not measured yet" {
		t.Fatal("nil format")
	}

	// partial failure is reported, not returned
	ss.failUpload.Store(true)
	r = Run(ss.opts(ref.URL))
	if r.OK || r.Errors.Get("upload") == "" || r.UploadMbps != nil || *r.DownloadMbps <= 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(Format(r), "Upload failed") || !strings.HasPrefix(r.Errors.Get("upload"), "HTTPError: 500 Server Error") {
		t.Fatal(Format(r), r.Errors)
	}
	r = Run(Options{DownloadURL: "http://127.0.0.1:1/{bytes}", UploadURL: "http://127.0.0.1:1/"})
	if len(r.Errors) != 2 || r.Errors.Get("download") == "" || r.Errors.Get("upload") == "" || r.PingMS != nil {
		t.Fatalf("%+v", r.Errors)
	}
}

func TestRunsOneAtATime(t *testing.T) {
	ss := newSpeedServer(t)
	exclusive.Lock()
	if RunExclusive(ss.opts()) != nil {
		t.Fatal("ran while locked")
	}
	exclusive.Unlock()
	if r := RunExclusive(ss.opts()); r == nil || !r.OK {
		t.Fatal(r)
	}
}

func TestJSONRoundTripKeepsErrorOrder(t *testing.T) {
	r := &Result{MeasuredAt: "x", Errors: Errors{{"ping", "a"}, {"download", "b"}, {"upload", "c"}}, Ping: []Ping{}}
	b, err := json.Marshal(r)
	if err != nil || !strings.Contains(string(b), `"errors":{"ping":"a","download":"b","upload":"c"}`) {
		t.Fatal(string(b), err)
	}
	back := Parse(b)
	if back.ErrorSummary() != "ping: a; download: b; upload: c" {
		t.Fatal(back.ErrorSummary())
	}
	// records written by the Python version
	py := Parse(json.RawMessage(`{"measured_at": "2024-03-10T12:00:00+00:00", "download_mbps": 10.5, "upload_mbps": null, "ping_ms": 12.3, "errors": {"upload": "x"}}`))
	if py == nil || *py.DownloadMbps != 10.5 || py.UploadMbps != nil || py.Errors.Get("upload") != "x" {
		t.Fatalf("%+v", py)
	}
}

func TestStoreSpeedtests(t *testing.T) {
	s, err := monitor.OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if latest, _ := s.LatestSpeedtest(); latest != nil {
		t.Fatal("expected none")
	}
	a := &Result{MeasuredAt: "2024-03-10T12:00:00+00:00", DownloadMbps: monitor.F(10.5), UploadMbps: monitor.F(2), PingMS: monitor.F(12.3), Errors: Errors{}}
	b := &Result{MeasuredAt: "2024-03-10T12:01:00+00:00", UploadMbps: monitor.F(3), Errors: Errors{{"download", "x"}}}
	for _, r := range []*Result{a, b} {
		if err := s.RecordSpeedtest(r.Record()); err != nil {
			t.Fatal(err)
		}
	}
	latest, _ := s.LatestSpeedtest()
	l := Parse(latest)
	if l.MeasuredAt != b.MeasuredAt || l.DownloadMbps != nil || l.Errors.Get("download") != "x" {
		t.Fatalf("%+v", l)
	}
	all, _ := s.Speedtests(50)
	if len(all) != 2 || Parse(all[0]).MeasuredAt != b.MeasuredAt || Parse(all[1]).MeasuredAt != a.MeasuredAt {
		t.Fatal(all)
	}
}
