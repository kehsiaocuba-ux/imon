package webui

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/oauth/oauthtest"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

type harness struct {
	t      *testing.T
	srv    *Server
	ts     *httptest.Server
	client *http.Client
	site   *httptest.Server // a website that answers 200
}

func at(minutes int) string {
	return time.Date(2024, 3, 10, 12, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute).Format("2006-01-02T15:04:05+00:00")
}

func start(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	t.Cleanup(site.Close)
	store, err := monitor.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	store.AddSite(site.URL+"/ref", monitor.KindReference)
	store.AddSite("http://site.example", monitor.KindUser)
	for i, ok := range []bool{true, false, false, true} {
		r := monitor.Result{URL: "http://site.example", Status: 200, LatencyMS: 10, Available: ok, CheckedAt: at(i * 10)}
		if !ok {
			r.Status, r.Error = 500, "HTTPError"
		}
		ref := monitor.Result{URL: site.URL + "/ref", Status: 200, LatencyMS: 5, Available: true, CheckedAt: at(i * 10)}
		if err := store.Record([]monitor.Result{ref, r}, fmt.Sprintf("c%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	store.Close()
	settings := monitor.DefaultSettings()
	settings.KeepHistory = "all" // the test history is old: keep it
	monitor.SaveSettings(dir, settings)
	core := service.New(dir)
	if err := core.Open(false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { core.Shutdown(monitor.StopClosed) })
	srv := New(core, "secret-key")
	srv.Loaded(nil)
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	u, _ := url.Parse(ts.URL)
	fmt.Sscan(u.Port(), &srv.Port)
	jar, _ := cookiejar.New(nil)
	h := &harness{t: t, srv: srv, ts: ts, client: &http.Client{Jar: jar, Timeout: 30 * time.Second}, site: site}
	resp, err := h.client.Get(ts.URL + "/?key=secret-key") // what the launcher opens
	if err != nil || resp.StatusCode != 200 || resp.Request.URL.RawQuery != "" {
		t.Fatal("open with key", err, resp.Request.URL)
	}
	resp.Body.Close()
	return h
}

func (h *harness) get(path string, out any) int {
	h.t.Helper()
	resp, err := h.client.Get(h.ts.URL + path)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func (h *harness) post(path string, body any, out any) int {
	h.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, h.ts.URL+path, bytes.NewReader(b))
	req.Header.Set("X-Imon", "1")
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func TestAccessIsProtected(t *testing.T) {
	h := start(t)
	// no key
	resp, _ := http.Get(h.ts.URL + "/api/state")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("state without key:", resp.Status)
	}
	resp, _ = http.Get(h.ts.URL + "/export/checks.csv")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("export without key:", resp.Status)
	}
	// a change without the X-Imon header (a form posted by another web page)
	resp, _ = h.client.Post(h.ts.URL+"/api/check", "application/json", strings.NewReader(`{"what":"all"}`))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("post without header:", resp.Status)
	}
	// a wrong key is not kept
	jar, _ := cookiejar.New(nil)
	other := &http.Client{Jar: jar}
	other.Get(h.ts.URL + "/?key=wrong")
	if resp, _ := other.Get(h.ts.URL + "/api/state"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("wrong key accepted")
	}
	// another host name (DNS rebinding)
	req, _ := http.NewRequest(http.MethodGet, h.ts.URL+"/api/ping", nil)
	req.Host = "evil.example:80"
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != http.StatusForbidden {
		t.Fatal("foreign host:", resp.Status)
	}
	// the ping, the window and its files need no key
	for _, p := range []string{"/api/ping", "/", "/app.js", "/app.css", "/sw.js", "/manifest.webmanifest", "/icon-192.png"} {
		if resp, _ := http.Get(h.ts.URL + p); resp.StatusCode != 200 {
			t.Fatal(p, resp.Status)
		}
	}
	resp, _ = http.Get(h.ts.URL + "/")
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Fatal("csp", csp)
	}
}

func TestStateAndWaiting(t *testing.T) {
	h := start(t)
	var st struct {
		Version uint64
		Loaded  bool
		Banner  struct{ Title string }
		Sites   struct {
			Rows [][]struct{ Text string }
			URLs []string
		}
		Incidents struct{ Text string }
		Periods   []map[string]any
		Settings  struct {
			OneCore     bool
			Interval    int
			MinInterval int
		}
	}
	if code := h.get("/api/state", &st); code != 200 || !st.Loaded || st.Banner.Title != "Internet is UP" || len(st.Sites.URLs) != 1 ||
		!strings.Contains(st.Incidents.Text, "1 incident(s)") || len(st.Periods) != 12 || !st.Settings.OneCore ||
		st.Periods[6]["unit"] != "days" || st.Periods[4]["unit"] != "minutes" || st.Settings.Interval != 300 || st.Settings.MinInterval != 10 {
		t.Fatalf("%d %+v", code, st)
	}
	// waiting for a change returns as soon as something changes
	done := make(chan time.Duration)
	go func() {
		t0 := time.Now()
		var again struct{ Version uint64 }
		h.get(fmt.Sprintf("/api/state?v=%d", st.Version), &again)
		done <- time.Since(t0)
	}()
	time.Sleep(200 * time.Millisecond)
	h.srv.Changed()
	select {
	case d := <-done:
		if d > 5*time.Second {
			t.Fatal("waited", d)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the change did not wake the window")
	}
}

func TestReportsDetailsAndExports(t *testing.T) {
	h := start(t)
	q := "period=custom&from=" + url.QueryEscape(time.Date(2024, 3, 10, 12, 0, 0, 0, time.UTC).In(time.Local).Format("2006-01-02T15:04")) +
		"&to=" + url.QueryEscape(time.Date(2024, 3, 10, 13, 0, 0, 0, time.UTC).In(time.Local).Format("2006-01-02T15:04"))
	var rep struct {
		Window     string
		Summary    []string
		Rows       [][]struct{ Text string }
		Categories []struct{ Key, Kind string }
	}
	if code := h.get("/api/report?"+q, &rep); code != 200 || len(rep.Rows) != 3 || rep.Categories[2].Key != "http://site.example" ||
		!strings.Contains(rep.Summary[3], "1 / 2") || !strings.HasPrefix(rep.Summary[0], "Internet checks: UP 100.00%") {
		t.Fatalf("%d %+v", code, rep)
	}
	var bad struct{ Error string }
	if code := h.get("/api/report?period=last-hours&hours=0", &bad); code != 400 || !strings.Contains(bad.Error, "number of hours") {
		t.Fatal(code, bad)
	}
	var det struct {
		Label   string
		Total   int
		Result  string
		Filters struct{ Values []string }
	}
	if code := h.get("/api/details?"+q+"&cat=http://site.example&kind=user&result=fail", &det); code != 200 || det.Total != 2 || det.Result != "fail" {
		t.Fatalf("%d %+v", code, det)
	}
	// the filter is kept for the internet row (FAIL becomes DOWN)
	if h.get("/api/details?"+q+"&cat=internet&kind=internet&result=fail", &det); det.Result != "down" {
		t.Fatalf("%+v", det)
	}
	for path, want := range map[string]string{
		"/export/report.csv?" + q: "category,url,window_start",
		"/export/report.pdf?" + q: "%PDF",
		"/export/details.csv?" + q + "&cat=http://site.example&kind=user": "checked_at",
		"/export/incidents.csv": "url,started_at,last_failed_at,status",
		"/export/incidents.pdf": "%PDF",
		"/export/checks.csv":    "checked_at,url,kind,result",
		"/export/checks.pdf":    "%PDF",
	} {
		resp, err := h.client.Get(h.ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !bytes.HasPrefix(body, []byte(want)) || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment;") {
			t.Fatalf("%s: %s %q %q", path, resp.Status, resp.Header.Get("Content-Disposition"), body[:min(len(body), 80)])
		}
	}
	var recent struct {
		Total  int
		Rows   [][]struct{ Text string }
		Text   string
		URLs   []string
		Errors []string
	}
	if h.get("/api/recent?page=0&per=25", &recent); recent.Total != 8 || len(recent.Rows) != 8 || len(recent.URLs) < 2 ||
		!strings.HasPrefix(recent.Text, "All time, all addresses: 8 row(s)") {
		t.Fatalf("%+v", recent)
	}
	// the filters: one address, its failures, an error
	if h.get("/api/recent?url=http://site.example&result=fail", &recent); recent.Total != 2 || recent.Rows[0][2].Text != "FAIL" {
		t.Fatalf("%+v", recent)
	}
	if len(recent.Errors) == 0 {
		t.Fatal("no error choices")
	}
	// several results at once
	if h.get("/api/recent?url=http://site.example&result=ok,fail", &recent); recent.Total != 4 {
		t.Fatalf("%+v", recent)
	}
	if code := h.get("/api/recent?result=fail,up", &struct{}{}); code != 400 {
		t.Fatal("up is not a result of the recent checks", code)
	}
	if h.get("/api/recent?error="+url.QueryEscape(recent.Errors[0]), &recent); recent.Total == 0 {
		t.Fatalf("%+v", recent)
	}
	if h.get("/api/recent?period=last-days&n=2", &recent); recent.Total != 0 { // the checks are from 2024
		t.Fatalf("%+v", recent)
	}
	var out struct{ Error string }
	if code := h.get("/api/recent?result=bogus", &out); code != 400 {
		t.Fatal("bad result filter", code)
	}
	if code := h.get("/api/recent?period=last-months&n=0", &out); code != 400 || !strings.Contains(out.Error, "months") {
		t.Fatal("0 months", code, out)
	}
	resp, _ := h.client.Get(h.ts.URL + "/export/checks.csv?url=http://site.example&result=fail")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if lines := strings.Split(strings.TrimSpace(string(body)), "\r\n"); len(lines) != 3 ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), "site.example-fail") {
		t.Fatalf("filtered csv: %q %s", lines, resp.Header.Get("Content-Disposition"))
	}
}

func waitIdle(t *testing.T, core *service.Core) {
	for i := 0; i < 200 && core.Checking(); i++ {
		time.Sleep(50 * time.Millisecond)
	}
}

func TestSitesAndHistory(t *testing.T) {
	h := start(t)
	core := h.srv.core
	var out struct{ Message, Error string }
	if code := h.post("/api/sites/add", map[string]string{"url": h.site.URL + "/new", "kind": "user"}, &out); code != 200 || !strings.Contains(out.Message, "Added") {
		t.Fatal(code, out)
	}
	waitIdle(t, core)
	if code := h.post("/api/sites/add", map[string]string{"url": h.site.URL + "/new"}, &out); code != 400 || !strings.Contains(out.Error, "already monitored") {
		t.Fatal(code, out)
	}
	if n, _ := core.Store.Count(monitor.Query{URL: h.site.URL + "/new"}); n != 1 {
		t.Fatal("the new site was not checked", n)
	}
	h.post("/api/sites/clear", map[string]string{"url": "http://site.example"}, &out)
	for i := 0; i < 100; i++ {
		if n, _ := core.Store.Count(monitor.Query{URL: "http://site.example"}); n == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n, _ := core.Store.Count(monitor.Query{URL: "http://site.example"}); n != 0 {
		t.Fatal("history not cleared", n)
	}
	// remove and keep the history, then delete the history of removed sites
	h.post("/api/sites/remove", map[string]any{"url": h.site.URL + "/new", "kind": "user"}, &out)
	var removed struct {
		URLs  []string
		Total int
	}
	if h.get("/api/removed", &removed); len(removed.URLs) != 1 || removed.Total != 1 {
		t.Fatalf("%+v", removed)
	}
	h.post("/api/removed/delete", map[string]any{}, &out)
	for i := 0; i < 100; i++ {
		if urls, _ := core.RemovedSites(); len(urls) == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if urls, _ := core.RemovedSites(); len(urls) != 0 {
		t.Fatal(urls)
	}
	// the last reference site cannot be removed
	refs, _ := core.Store.SiteURLs(monitor.KindReference)
	if code := h.post("/api/sites/remove", map[string]any{"url": refs[0], "kind": "reference"}, &out); code != 400 || !strings.Contains(out.Error, "last reference") {
		t.Fatal(code, out)
	}
	// options
	if code := h.post("/api/settings", map[string]any{"interval": 300, "oneCore": false}, &out); code != 200 {
		t.Fatal(code, out)
	}
	if s := core.Settings(); s.IntervalSeconds != 300 || s.CPUCores != 0 {
		t.Fatalf("%+v", s)
	}
	if code := h.post("/api/settings", map[string]any{"interval": 7}, &out); code != 400 || !strings.Contains(out.Error, "at most every 10 seconds") {
		t.Fatal("too short interval accepted", out)
	}
	if code := h.post("/api/settings", map[string]any{"interval": 2 * 3600}, &out); code != 200 || core.Settings().IntervalSeconds != 7200 {
		t.Fatal("2 hours", out)
	}
	h.post("/api/settings", map[string]any{"oneCore": true}, &out)
}

// fakeGmail records the mails sent through the Gmail API.
type fakeGmail struct {
	mu    sync.Mutex
	mails []string
}

func (f *fakeGmail) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var m struct{ Raw string }
	json.NewDecoder(r.Body).Decode(&m)
	raw, _ := base64.RawURLEncoding.DecodeString(m.Raw)
	f.mu.Lock()
	f.mails = append(f.mails, string(raw))
	f.mu.Unlock()
	w.Write([]byte(`{"id":"1"}`))
}

func TestSignInWithGoogleAndEmailReports(t *testing.T) {
	oauthtest.Start(t, "google", "me@gmail.com")
	gmail := &fakeGmail{}
	api := httptest.NewServer(gmail)
	defer api.Close()
	defer func(old string) { mailer.GmailSendURL = old }(mailer.GmailSendURL)
	mailer.GmailSendURL = api.URL
	h := start(t)

	var info struct {
		Presets []struct{ ID, SignIn, SignInMissing string }
	}
	h.get("/api/email", &info)
	if info.Presets[0].ID != "gmail" || info.Presets[0].SignIn != "Sign in with Google" || len(info.Presets) != len(mailer.Presets) {
		t.Fatalf("%+v", info.Presets[:2])
	}
	var begin struct{ URL, State, Error string }
	if code := h.post("/api/email/signin", map[string]string{"preset": "gmail"}, &begin); code != 200 {
		t.Fatal(code, begin.Error)
	}
	u, _ := url.Parse(begin.URL)
	if r := u.Query().Get("redirect_uri"); r != fmt.Sprintf("http://127.0.0.1:%d/oauth/callback", h.srv.Port) {
		t.Fatal(r)
	}
	var result struct{ Status, Account, Error string }
	if h.get("/api/email/signin/result?state="+begin.State, &result); result.Status != "waiting" {
		t.Fatal(result)
	}
	// the browser: the provider asks for permission, then sends the answer to imon
	if err := oauthtest.Browser(begin.URL); err != nil {
		t.Fatal(err)
	}
	if h.get("/api/email/signin/result?state="+begin.State, &result); result.Status != "done" || result.Account != "me@gmail.com" {
		t.Fatal(result)
	}
	form := map[string]any{"mode": "signin", "preset": "gmail", "state": begin.State, "to": "", "schedule": "daily", "hour": 8}
	var out struct{ Message, Error string }
	if code := h.post("/api/email/test", form, &out); code != 200 || !strings.Contains(out.Message, "me@gmail.com") {
		t.Fatal(code, out)
	}
	if code := h.post("/api/email/save", form, &out); code != 200 || !strings.Contains(out.Message, "signed in as me@gmail.com") {
		t.Fatal(code, out)
	}
	e := h.srv.core.Settings().Email
	if !e.Configured() || !e.OAuth() || e.Account != "me@gmail.com" || e.To[0] != "me@gmail.com" || e.Schedule != "daily" || e.Host != "" {
		t.Fatalf("%+v", e)
	}
	if code := h.post("/api/email/send?period=all", map[string]any{"what": "report"}, &out); code != 200 {
		t.Fatal(code, out)
	}
	gmail.mu.Lock()
	n, last := len(gmail.mails), gmail.mails[len(gmail.mails)-1]
	gmail.mu.Unlock()
	if n != 2 || !strings.Contains(last, "Subject: imon report - All time") || !strings.Contains(last, "imon-report-all-") {
		t.Fatal(n, last[:200])
	}
	// the checks of one report row with its filter, the incidents and the recent checks, to other recipients
	for what, subject := range map[string]string{
		"details":   "Subject: imon checks of http://site.example, only FAIL - All time: 2 check(s)",
		"incidents": "Subject: imon incidents: 1 incident(s) of your websites, 0 ongoing",
		"checks":    "Subject: imon checks: All time, all addresses, only FAIL (2 row(s))",
	} {
		if code := h.post("/api/email/send?period=all&cat=http://site.example&kind=user&result=fail", map[string]any{"what": what, "to": "a@example.com, b@example.com"}, &out); code != 200 {
			t.Fatal(what, code, out)
		}
		gmail.mu.Lock()
		last = gmail.mails[len(gmail.mails)-1]
		gmail.mu.Unlock()
		if !strings.Contains(last, subject) || !strings.Contains(last, "To: <a@example.com>, <b@example.com>") {
			t.Fatalf("%s: %.300s", what, last)
		}
	}
	if code := h.post("/api/email/send", map[string]any{"what": "incidents", "to": "not an address"}, &out); code != 400 {
		t.Fatal("bad recipient accepted")
	}
	// saving again without a new sign-in keeps the saved one
	form["state"], form["to"] = "", "boss@example.com"
	if code := h.post("/api/email/save", form, &out); code != 200 {
		t.Fatal(code, out)
	}
	if e := h.srv.core.Settings().Email; e.Account != "me@gmail.com" || e.To[0] != "boss@example.com" {
		t.Fatalf("%+v", e)
	}
	// a sign-in answer that does not belong to a sign-in
	resp, _ := http.Get(h.ts.URL + "/oauth/callback?state=forged&code=x")
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "sign-in not found") {
		t.Fatal(string(body))
	}
}

func TestPasswordAndAdvancedEmailSettings(t *testing.T) {
	h := start(t)
	var out struct{ Message, Error string }
	// a password that does not look like a Yahoo app password: the window must confirm
	var conf struct {
		Error   string
		Confirm bool
	}
	normal := map[string]any{"mode": "password", "preset": "yahoo", "address": "me@yahoo.com", "password": "MyYahooPassword!", "to": "", "schedule": "", "hour": 8}
	if code := h.post("/api/email/save", normal, &conf); code != 409 || !conf.Confirm || !strings.Contains(conf.Error, "16 letters") {
		t.Fatal(code, conf)
	}
	normal["force"] = true
	if code := h.post("/api/email/save", normal, &out); code != 200 {
		t.Fatal("confirmed password refused:", code, out)
	}
	form := map[string]any{"mode": "password", "preset": "yahoo", "address": "me@yahoo.com", "password": "", "to": "", "schedule": "", "hour": 8}
	if code := h.post("/api/email/save", map[string]any{"mode": "password", "preset": "yahoo", "address": "other@yahoo.com", "password": "", "schedule": "", "hour": 8}, &out); code != 400 || !strings.Contains(out.Error, "Enter the app password") {
		t.Fatal(code, out)
	}
	form["password"] = "abcd efgh ijkl mnop"
	if code := h.post("/api/email/save", form, &out); code != 200 {
		t.Fatal(code, out)
	}
	e := h.srv.core.Settings().Email
	if e.Provider != "yahoo" || e.Host != "smtp.mail.yahoo.com" || e.Port != 465 || e.Security != "tls" || e.Username != "me@yahoo.com" ||
		(e.Password != "abcdefghijklmnop" && e.PasswordProtected == "") || e.To[0] != "me@yahoo.com" {
		t.Fatalf("%+v", e)
	}
	// saved again without retyping the password: it is kept
	form["password"] = ""
	if code := h.post("/api/email/save", form, &out); code != 200 {
		t.Fatal(code, out)
	}
	var info struct{ Settings map[string]any }
	if h.get("/api/email", &info); info.Settings["mode"] != "password" || info.Settings["passwordSaved"] != true || info.Settings["preset"] != "yahoo" {
		t.Fatalf("%+v", info.Settings)
	}
	if _, leaked := info.Settings["password"]; leaked {
		t.Fatal("the password is sent to the window")
	}
	adv := map[string]any{"mode": "advanced", "host": "mail.example.com", "port": 587, "security": "starttls", "username": "u@example.com",
		"password": "", "from": "", "to": "a@example.com", "schedule": "weekly", "hour": 7}
	if code := h.post("/api/email/save", adv, &out); code != 400 || !strings.Contains(out.Error, "password") {
		t.Fatal("another server kept the Yahoo password:", code, out)
	}
	adv["password"] = "pw"
	if code := h.post("/api/email/save", adv, &out); code != 200 {
		t.Fatal(code, out)
	}
	if e := h.srv.core.Settings().Email; e.Provider != "" || e.Host != "mail.example.com" || e.From != "u@example.com" || e.Schedule != "weekly" {
		t.Fatalf("%+v", e)
	}
	if code := h.post("/api/email/signin", map[string]string{"preset": "icloud"}, &out); code != 400 {
		t.Fatal("sign-in for a service without one")
	}
}

func TestQuit(t *testing.T) {
	h := start(t)
	h.post("/api/quit", map[string]any{}, nil)
	select {
	case <-h.srv.Quit:
	case <-time.After(3 * time.Second):
		t.Fatal("not stopped")
	}
}

func TestAlertsReachTheWindow(t *testing.T) {
	h := start(t)
	var got []string
	h.srv.OnAlert = func(a service.Alert) { got = append(got, a.Title) }
	h.srv.alert(service.Alert{Title: "Website DOWN", Text: "http://site.example (HTTP 503)", Down: true})
	var st struct {
		Alerts []struct {
			ID    int
			Title string
			Down  bool
		}
		Settings struct{ Notifications bool }
	}
	h.get("/api/state", &st)
	if len(st.Alerts) != 1 || st.Alerts[0].Title != "Website DOWN" || !st.Alerts[0].Down || len(got) != 1 || !st.Settings.Notifications {
		t.Fatalf("%+v %v", st, got)
	}
	var out struct{ Message string }
	h.post("/api/settings", map[string]any{"notifications": false}, &out)
	if h.srv.core.Settings().Notifications || !strings.Contains(out.Message, "off") {
		t.Fatal("notifications not turned off")
	}
}

func TestSiteIntervalHistoryAndSchedules(t *testing.T) {
	h := start(t)
	var out struct {
		Message, Error string
	}
	if code := h.post("/api/sites/interval", map[string]any{"url": "http://site.example", "seconds": 3600}, &out); code != 200 ||
		!strings.Contains(out.Message, "every 1 hour") {
		t.Fatal(code, out)
	}
	if code := h.post("/api/sites/interval", map[string]any{"url": "http://site.example", "seconds": 3}, &out); code != 400 {
		t.Fatal("3 seconds accepted", code)
	}
	var st struct {
		Sites struct{ Rows [][]struct{ Text string } }
	}
	h.get("/api/state", &st)
	if row := st.Sites.Rows[0]; row[len(row)-1].Text != "1 hour" {
		t.Fatalf("%+v", row)
	}
	// how much history is kept
	var hist struct {
		Choice, N int
		Size      string
	}
	if code := h.get("/api/history", &hist); code != 200 || hist.Choice != 0 || !strings.Contains(hist.Size, "day(s) of history") {
		t.Fatal(code, hist)
	}
	if code := h.post("/api/history/keep", map[string]any{"choice": 1, "n": "0"}, &out); code != 400 {
		t.Fatal("0 months accepted")
	}
	if code := h.post("/api/history/keep", map[string]any{"choice": 2, "n": "10"}, &out); code != 200 || !strings.Contains(out.Message, "10 years") {
		t.Fatal(code, out)
	}
	// a scheduled report, saved in a folder
	var nw struct {
		Schedule monitor.Schedule
		What     string
		Form     struct {
			Period, Unit, EveryUnit, Start string
			N, Every                       int
		}
	}
	if code := h.get("/api/schedules/new?what=details&period=last-days&n=3&cat=http://site.example&kind=user&result=fail,not-monitored", &nw); code != 200 ||
		nw.Schedule.Period != "last-3d" || nw.Schedule.Result != "fail,not-monitored" || !strings.Contains(nw.What, "only FAIL or NOT MONITORED") ||
		nw.Form.Period != view.ScheduleLastN || nw.Form.N != 3 || nw.Form.Unit != "d" || nw.Form.Every != 1 || nw.Form.EveryUnit != "days" || nw.Form.Start == "" {
		t.Fatal(code, nw)
	}
	// a period from a date to another becomes the period of the schedule
	var custom struct{ Schedule monitor.Schedule }
	if code := h.get("/api/schedules/new?what=report&period=custom&from=2024-03-01T00:00&to=2024-03-08T00:00", &custom); code != 200 ||
		custom.Schedule.Period != "custom" || custom.Schedule.Since == "" || custom.Schedule.Until == "" {
		t.Fatal(code, custom)
	}
	sc := nw.Schedule
	sc.Save, sc.Email, sc.Folder = true, false, t.TempDir()
	sc.Every, sc.EveryUnit = 4, "hours"
	var preview struct{ Next string }
	if code := h.post("/api/schedules/save", map[string]any{"schedule": sc, "start": "2024-03-10T08:00", "preview": true}, &preview); code != 200 ||
		strings.Count(preview.Next, ":00") != 3 {
		t.Fatal(code, preview)
	}
	sc.EveryUnit, sc.Every = "minutes", 2
	if code := h.post("/api/schedules/save", map[string]any{"schedule": sc, "start": "2024-03-10T08:00"}, &out); code != 400 {
		t.Fatal("every 2 minutes accepted", code)
	}
	sc.EveryUnit, sc.Every = "hours", 4
	var saved struct{ Message, ID string }
	if code := h.post("/api/schedules/save", map[string]any{"schedule": sc, "start": nw.Form.Start, "to": "", "runNow": true}, &saved); code != 200 || saved.ID == "" {
		t.Fatal(code, saved)
	}
	var list struct {
		Schedules []struct {
			Schedule monitor.Schedule
			Text     string
			Next     string
		}
	}
	for i := 0; i < 50; i++ {
		h.get("/api/schedules", &list)
		if len(list.Schedules) == 1 && list.Schedules[0].Schedule.LastRun != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(list.Schedules) != 1 || !strings.Contains(list.Schedules[0].Schedule.LastResult, "saved") || list.Schedules[0].Next == "" {
		t.Fatalf("%+v", list)
	}
	if files, _ := filepath.Glob(filepath.Join(sc.Folder, "*")); len(files) != 2 {
		t.Fatal(files)
	}
	if s := list.Schedules[0].Schedule; s.Repeat != "every" || s.Every != 4 || s.EveryUnit != "hours" || !strings.HasPrefix(list.Schedules[0].Text, "Every 4 hours from ") {
		t.Fatalf("%+v", list.Schedules[0])
	}
	sc.Email, sc.Save = true, false // email is not set up in this test
	if code := h.post("/api/schedules/save", map[string]any{"schedule": sc, "start": nw.Form.Start, "to": "a@b.c"}, &out); code != 400 {
		t.Fatal("email without settings", code)
	}
	for _, action := range []string{"pause", "resume", "delete"} {
		if code := h.post("/api/schedules/action", map[string]any{"id": saved.ID, "action": action}, &out); code != 200 {
			t.Fatal(action, code, out)
		}
	}
	if h.get("/api/schedules", &list); len(list.Schedules) != 0 {
		t.Fatal("not deleted")
	}
	// the guide as PDF
	resp, _ := h.client.Get(h.ts.URL + "/guide.pdf")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.HasPrefix(body, []byte("%PDF")) {
		t.Fatal("guide.pdf")
	}
}
