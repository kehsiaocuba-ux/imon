package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

var ioMu sync.Mutex

// run executes the command line and captures its output.
func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	ioMu.Lock()
	defer ioMu.Unlock()
	var out, errOut bytes.Buffer
	oldOut, oldErr := stdout, stderr
	stdout, stderr = &out, &errOut
	defer func() { stdout, stderr = oldOut, oldErr }()
	code := Main(args)
	return code, out.String(), errOut.String()
}

type target struct {
	URL     string
	healthy atomic.Bool
}

func newTarget(t *testing.T) *target {
	tg := &target{}
	tg.healthy.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tg.healthy.Load() {
			w.WriteHeader(200)
		} else {
			w.WriteHeader(503)
		}
	}))
	t.Cleanup(srv.Close)
	tg.URL = srv.URL + "/"
	return tg
}

func TestCheckAndLegacyInvocation(t *testing.T) {
	tg, ref := newTarget(t), newTarget(t)
	refArgs := []string{"--reference", ref.URL}
	code, out, _ := run(t, append([]string{"check", "--url", tg.URL}, refArgs...)...)
	if code != 0 || !strings.Contains(out, "INTERNET: UP (1/1") || !strings.Contains(out, "[UP] "+tg.URL) {
		t.Fatal(code, out)
	}
	if code, _, _ := run(t, append([]string{"--url", tg.URL}, refArgs...)...); code != 0 { // legacy form
		t.Fatal(code)
	}
	tg.healthy.Store(false)
	code, out, _ = run(t, append([]string{"--url", tg.URL}, refArgs...)...)
	if code != 1 || !strings.Contains(out, "[DOWN]") {
		t.Fatal(code, out)
	}
	ref.healthy.Store(false)
	code, out, _ = run(t, append([]string{"--url", tg.URL}, refArgs...)...)
	if code != 2 || !strings.Contains(out, "INTERNET: DOWN") || !strings.Contains(out, "inconclusive") {
		t.Fatal(code, out)
	}
}

func TestWatchThenReport(t *testing.T) {
	tg, ref := newTarget(t), newTarget(t)
	db := filepath.Join(t.TempDir(), "data")
	code, out, _ := run(t, "watch", "--url", tg.URL, "--data", db, "--interval", "0.05", "--cycles", "3", "--reference", ref.URL)
	if code != 0 || !strings.Contains(out, "1 reference site(s), 1 of your website(s)") ||
		strings.Count(out, "[UP] "+tg.URL) != 3 || strings.Count(out, "[UP] "+ref.URL) != 3 {
		t.Fatal(code, out)
	}
	code, out, _ = run(t, "report", "--data", db)
	if code != 0 || !strings.Contains(out, "INTERNET: UP") || !strings.Contains(out, tg.URL) || !strings.Contains(out, "100.00%") {
		t.Fatal(code, out)
	}
	code, out, _ = run(t, "report", "--data", db, "--json")
	var rep map[string]any
	if err := json.Unmarshal([]byte(out), &rep); err != nil || code != 0 {
		t.Fatal(err, out)
	}
	if rep["summary"].(map[string]any)["checks"].(float64) != 3 || rep["internet"].(map[string]any)["cycles"].(float64) != 3 {
		t.Fatal(rep)
	}
	// reference sites persist in the DB; a later run without --reference keeps them
	time.Sleep(1100 * time.Millisecond) // times are recorded to the second
	if code, _, _ := run(t, "watch", "--data", db, "--interval", "0.05", "--cycles", "1", "--quiet"); code != 0 {
		t.Fatal(code)
	}
	s, _ := monitor.OpenStore(db)
	defer s.Close()
	refs, _ := s.SiteURLs(monitor.KindReference)
	users, _ := s.SiteURLs(monitor.KindUser)
	if len(refs) != 1 || refs[0] != ref.URL || len(users) != 1 || users[0] != tg.URL {
		t.Fatal(refs, users)
	}
	// watch records when it stops, so the time until the next run is not monitored
	if gaps, _ := s.Gaps("", ""); len(gaps) != 1 || gaps[0].Reason != monitor.ReasonClosed {
		t.Fatalf("%+v", gaps)
	}
}

func at(minutes int) string {
	return monitor.ISO(time.Date(2024, 3, 10, 12, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute))
}

func seedTimeline(t *testing.T, db string) {
	s, err := monitor.OpenStore(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.AddSite("http://ref", monitor.KindReference)
	s.AddSite("http://site", monitor.KindUser)
	for i, ok := range []bool{true, true, false, false, true, true, true} {
		site := monitor.Result{URL: "http://site", Status: 200, LatencyMS: 10, Available: ok, CheckedAt: at(i * 10)}
		if !ok {
			site.Status, site.LatencyMS, site.Error = 500, 0, "HTTPError"
		}
		ref := monitor.Result{URL: "http://ref", Status: 200, LatencyMS: 10, Available: true, CheckedAt: at(i * 10)}
		if err := s.Record([]monitor.Result{ref, site}, fmt.Sprintf("c%d", i)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReportPeriods(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data")
	seedTimeline(t, db)
	code, out, _ := run(t, "report", "--data", db, "--since", at(0), "--until", at(60))
	if code != 0 || !strings.Contains(out, "TIME WITHOUT INCIDENTS: 66.67%") || !strings.Contains(out, "INCIDENTS / MEASURES WITHOUT INCIDENTS: 1 / 5") ||
		!strings.Contains(out, "imon availability report - 2024-03-10T12:00:00+00:00 to 2024-03-10T13:00:00+00:00") {
		t.Fatal(code, out)
	}
	code, out, _ = run(t, "report", "--data", db, "--period", "all", "--json")
	var d map[string]any
	json.Unmarshal([]byte(out), &d)
	av := d["availability"].(map[string]any)
	if code != 0 || av["window"].(map[string]any)["period"] != "all" || av["sites"].([]any)[0].(map[string]any)["incidents"].(float64) != 1 ||
		d["internet"].(map[string]any)["state"] != "UP" {
		t.Fatal(code, out)
	}
	code, _, errOut := run(t, "report", "--data", db, "--since", "nonsense")
	if code != 2 || !strings.Contains(errOut, "invalid timestamp") {
		t.Fatal(code, errOut)
	}
	code, out, _ = run(t, "report", "--data", db, "--period", "all", "--detail", "http://site")
	if code != 0 || !strings.Contains(out, "imon detailed report - http://site - 7 check(s)") || strings.Count(out, " FAIL    ") != 2 ||
		strings.Contains(out, "100.0%") || !strings.Contains(out, "100.00%") {
		t.Fatal(code, out)
	}
	code, out, _ = run(t, "report", "--data", db, "--period", "all", "--detail", "internet", "--json")
	json.Unmarshal([]byte(out), &d)
	if code != 0 || d["details"].(map[string]any)["total"].(float64) != 7 {
		t.Fatal(code, out)
	}
	if code, _, _ := run(t, "report", "--data", db, "--detail", "http://nope"); code != 2 {
		t.Fatal(code)
	}
	if code, _, _ := run(t, "report", "--data", db, "--period", "bogus"); code != 2 {
		t.Fatal("bogus period accepted")
	}
	if code, out, _ := run(t, "report", "--data", db, "--period", "last-6h"); code != 0 || !strings.Contains(out, "imon availability report - Last 6 hours") {
		t.Fatal(code, out)
	}
	pdfPath := filepath.Join(t.TempDir(), "detail.pdf")
	if code, _, _ := run(t, "report", "--data", db, "--period", "all", "--detail", "http://site", "--result", "fail", "--pdf", pdfPath); code != 0 {
		t.Fatal(code)
	}
	data, _ := os.ReadFile(pdfPath)
	if !bytes.HasPrefix(data, []byte("%PDF-1.4")) || !bytes.Contains(data, []byte(`(2 FAIL check\(s\), newest first.`)) {
		t.Fatal("pdf")
	}
	run(t, "report", "--data", db, "--period", "all", "--pdf", pdfPath)
	if data, _ := os.ReadFile(pdfPath); !bytes.Contains(data, []byte("(imon availability report: All time)")) {
		t.Fatal("availability pdf")
	}
}

func TestReportExitCodes(t *testing.T) {
	tg, ref := newTarget(t), newTarget(t)
	db := filepath.Join(t.TempDir(), "data")
	tg.healthy.Store(false)
	run(t, "check", "--url", tg.URL, "--data", db, "--record", "--reference", ref.URL)
	code, out, _ := run(t, "report", "--data", db)
	if code != 1 || !strings.Contains(out, "DOWN") {
		t.Fatal(code, out)
	}
	ref.healthy.Store(false)
	run(t, "check", "--url", tg.URL, "--data", db, "--record", "--reference", ref.URL)
	code, out, _ = run(t, "report", "--data", db)
	if code != 2 || !strings.Contains(out, "INTERNET: DOWN") || !strings.Contains(out, "UNKNOWN") {
		t.Fatal(code, out)
	}
}

func TestSpeed(t *testing.T) {
	var failUpload atomic.Bool
	speed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			io.Copy(io.Discard, r.Body)
			if failUpload.Load() {
				w.WriteHeader(500)
			}
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
		w.Write(bytes.Repeat([]byte("x"), n))
	}))
	defer speed.Close()
	ref := newTarget(t)
	db := filepath.Join(t.TempDir(), "data")
	s, _ := monitor.OpenStore(db)
	s.AddSite(ref.URL, monitor.KindReference) // ping target (the defaults are unreachable offline)
	s.Close()
	args := []string{"speed", "--data", db, "--speed-download-url", speed.URL + "/down?bytes={bytes}", "--speed-upload-url", speed.URL + "/up",
		"--speed-download-mb", "0.5", "--speed-upload-mb", "0.125"}
	code, out, _ := run(t, append(args, "--record")...)
	if code != 0 || !strings.HasPrefix(out, "INTERNET SPEED: Download ") || !strings.Contains(out, "ping ") {
		t.Fatal(code, out)
	}
	s, _ = monitor.OpenStore(db)
	latest, _ := s.LatestSpeedtest()
	s.Close()
	if !strings.Contains(string(latest), `"bytes":524288`) {
		t.Fatal(string(latest))
	}
	code, out, _ = run(t, append(args, "--json")...)
	var d map[string]any
	if json.Unmarshal([]byte(out), &d); code != 0 || d["ok"] != true {
		t.Fatal(code, out)
	}
	failUpload.Store(true)
	code, out, _ = run(t, args...)
	if code != 1 || !strings.Contains(out, "upload failed") {
		t.Fatal(code, out)
	}
}

func TestHelpVersionAndErrors(t *testing.T) {
	if code, out, _ := run(t, "--help"); code != 0 || !strings.Contains(out, "Commands:") {
		t.Fatal(code, out)
	}
	if code, out, _ := run(t, "version"); code != 0 || !strings.HasPrefix(out, "imon ") {
		t.Fatal(code, out)
	}
	if code, _, _ := run(t, "bogus"); code != 2 {
		t.Fatal(code)
	}
	if code, _, _ := run(t, "check", "-h"); code != 0 {
		t.Fatal(code)
	}
	if code, out, _ := run(t); code != 2 || !strings.Contains(out, "Commands:") {
		t.Fatal("no command", code)
	}
	if code, _, _ := run(t, "check", "--nope"); code != 2 {
		t.Fatal(code)
	}
	if got := dropPSN([]string{"-psn_0_12345", "report"}); len(got) != 1 || got[0] != "report" {
		t.Fatal(got)
	}
}

func TestExport(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data")
	seedTimeline(t, db)
	code, out, _ := run(t, "export", "checks", "--data", db)
	lines := strings.Split(strings.TrimSpace(out), "\r\n")
	if code != 0 || len(lines) != 15 || !strings.HasPrefix(lines[0], "checked_at,url,kind,result") || !strings.Contains(lines[1], ",reference,OK,") {
		t.Fatal(code, lines[:2])
	}
	code, out, _ = run(t, "export", "incidents", "--data", db)
	if code != 0 || !strings.Contains(out, "http://site,"+at(20)+","+at(30)+",resolved,2,HTTPError") {
		t.Fatal(code, out)
	}
	pdfPath := filepath.Join(t.TempDir(), "checks.pdf")
	if code, _, errOut := run(t, "export", "checks", "--format", "pdf", "--output", pdfPath, "--data", db); code != 0 || !strings.Contains(errOut, "wrote 14 checks") {
		t.Fatal(code, errOut)
	}
	if data, _ := os.ReadFile(pdfPath); !bytes.Contains(data, []byte(`All time: 14 row\(s\), newest first.`)) {
		t.Fatal("checks pdf")
	}
	code, out, _ = run(t, "export", "checks", "--data", db, "--url", "http://site", "--result", "fail")
	if lines = strings.Split(strings.TrimSpace(out), "\r\n"); code != 0 || len(lines) != 3 || !strings.Contains(lines[1], "http://site,user,FAIL") {
		t.Fatal("filtered export", code, lines)
	}
	if code, _, _ := run(t, "export", "checks", "--data", db, "--result", "bogus"); code != 2 {
		t.Fatal("bad result filter")
	}
	if code, _, _ := run(t, "export", "incidents", "--format", "pdf", "--data", db); code != 2 {
		t.Fatal("pdf without --output")
	}
	if code, _, _ := run(t, "export", "bogus"); code != 2 {
		t.Fatal("unknown export")
	}
	if code, _, errOut := run(t, "report", "--data", db, "--email"); code != 2 || !strings.Contains(errOut, "not set up") {
		t.Fatal("email without settings", code, errOut)
	}
}

func TestForget(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data")
	seedTimeline(t, db)
	if code, _, _ := run(t, "forget", "--data", db); code != 2 {
		t.Fatal("forget without targets")
	}
	if code, out, _ := run(t, "forget", "--removed", "--data", db); code != 0 || !strings.Contains(out, "Nothing to delete") {
		t.Fatal(code, out)
	}
	code, out, _ := run(t, "forget", "--url", "http://site", "--data", db)
	if code != 0 || !strings.Contains(out, "Deleted 7 check(s) of 1 site(s)") {
		t.Fatal(code, out)
	}
	s, err := monitor.OpenStore(db)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := s.Count(monitor.Query{URL: "http://site"})
	refs, _ := s.Count(monitor.Query{URL: "http://ref"})
	s.RemoveSite("http://ref")
	s.Close()
	if n != 0 || refs != 7 {
		t.Fatal("after forget", n, refs)
	}
	code, out, _ = run(t, "forget", "--removed", "--data", db)
	if code != 0 || !strings.Contains(out, "Deleted 7 check(s) of 1 site(s)") || !strings.Contains(out, "http://ref") {
		t.Fatal(code, out)
	}
}

func TestGuide(t *testing.T) {
	code, out, _ := run(t, "guide")
	if code != 0 || !strings.HasPrefix(out, "imon - Internet & website availability monitor") || !strings.Contains(out, "Command line examples") {
		t.Fatal(code, out[:min(len(out), 200)])
	}
	code, out, _ = run(t, "guide", "command", "line", "ex")
	if code != 0 || !strings.HasPrefix(out, "Command line examples") || !strings.Contains(out, "Not checked: imon was closed") {
		t.Fatal(code, out[:min(len(out), 200)])
	}
	if code, _, errOut := run(t, "guide", "nothing"); code != 2 || !strings.Contains(errOut, "Troubleshooting") {
		t.Fatal(code, errOut)
	}
	if code, out, _ := run(t, "--help"); code != 0 || !strings.Contains(out, "imon-cli guide") {
		t.Fatal(code, out)
	}
	if code, _, errOut := run(t, "help", "watch"); code != 0 || !strings.Contains(errOut, "-interval") {
		t.Fatal(code, errOut)
	}
}

func TestForgetOlderThanAndSchedules(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data")
	seedTimeline(t, db) // checks of 2024
	if code, _, _ := run(t, "forget", "--data", db, "--older-than", "5x"); code != 2 {
		t.Fatal("bad --older-than accepted")
	}
	code, out, _ := run(t, "forget", "--data", db, "--older-than", "6mo")
	if code != 0 || !strings.Contains(out, "Deleted 1 day(s) of history older than 6 months") {
		t.Fatal(code, out)
	}
	if code, out, _ := run(t, "schedules", "--data", db); code != 0 || !strings.Contains(out, "No scheduled reports") {
		t.Fatal(code, out)
	}
	folder := t.TempDir()
	s := monitor.DefaultSettings()
	s.Schedules = []monitor.Schedule{{ID: "abc", Name: "Daily report", What: "report", Period: "today", Formats: []string{"csv"},
		Repeat: "daily", Hour: 8, Save: true, Folder: folder, FileName: "report"}}
	monitor.SaveSettings(db, s)
	if code, out, _ := run(t, "schedules", "--data", db); code != 0 || !strings.Contains(out, "Daily report  [abc]") ||
		!strings.Contains(out, "Every day at 08:00: the report") {
		t.Fatal(code, out)
	}
	if code, out, errOut := run(t, "schedules", "run", "daily report", "--data", db); code != 0 || !strings.Contains(out, "saved") {
		t.Fatal(code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(folder, "report.csv")); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run(t, "schedules", "run", "nope", "--data", db); code != 2 {
		t.Fatal("unknown schedule")
	}
	if code, _, _ := run(t, "schedules", "run-due", "--data", db); code != 0 {
		t.Fatal("run-due")
	}
	pdfPath := filepath.Join(t.TempDir(), "guide.pdf")
	if code, _, _ := run(t, "guide", "--pdf", pdfPath); code != 0 {
		t.Fatal("guide pdf")
	}
	if b, _ := os.ReadFile(pdfPath); !bytes.HasPrefix(b, []byte("%PDF")) {
		t.Fatal("not a pdf")
	}
}
