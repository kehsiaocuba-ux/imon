package service

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/oauth/oauthtest"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

func TestCPULimit(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	if n := ApplyCPULimit(1); n != 1 || runtime.GOMAXPROCS(0) != 1 {
		t.Fatal(n)
	}
	if n := ApplyCPULimit(0); n != runtime.NumCPU() {
		t.Fatal(n)
	}
	LowerPriority() // must not fail or panic
	if d := monitor.DefaultSettings(); d.CPUCores != 1 {
		t.Fatal("one core is not the default")
	}
}

func TestBuildEmail(t *testing.T) {
	var cur monitor.EmailSettings
	cur.Hour = 8
	// password mode: the service's server, the address as sender, to yourself by default
	e, err := BuildEmail(cur, EmailForm{Mode: ModePassword, Preset: "gmail", Address: "me@gmail.com", Password: "abcd efgh ijkl mnop", Schedule: "daily", Hour: 7})
	cfg, _ := mailer.ConfigFrom(e)
	if err != nil || e.Host != "smtp.gmail.com" || e.Port != 587 || e.Security != "starttls" || cfg.Password != "abcdefghijklmnop" ||
		e.To[0] != "me@gmail.com" || e.From != `"imon" <me@gmail.com>` || e.Provider != "gmail" || e.Hour != 7 {
		t.Fatalf("%+v %v", e, err)
	}
	// the saved password stays when the same account is saved again
	again, err := BuildEmail(e, EmailForm{Mode: ModePassword, Preset: "gmail", Address: "me@gmail.com", To: "a@x.com, b@y.com", Schedule: ""})
	if err != nil || again.Password != e.Password || again.PasswordProtected != e.PasswordProtected || len(again.To) != 2 {
		t.Fatalf("%+v %v", again, err)
	}
	// ... but not for another account
	if _, err := BuildEmail(e, EmailForm{Mode: ModePassword, Preset: "gmail", Address: "other@gmail.com", Schedule: ""}); err == nil {
		t.Fatal("another account used the saved password")
	}
	gmx, _ := BuildEmail(cur, EmailForm{Mode: ModePassword, Preset: "gmx", Address: "a@gmx.de", Password: "p", Schedule: ""})
	if gmx.Host != "mail.gmx.net" {
		t.Fatal(gmx.Host)
	}
	for _, f := range []EmailForm{
		{Mode: ModePassword, Preset: "gmail", Address: "not an address", Password: "x"},
		{Mode: ModePassword, Preset: "nope", Address: "a@b.c", Password: "x"},
		{Mode: ModePassword, Preset: "gmail", Address: "a@gmail.com", Password: "x", To: "bad address"},
		{Mode: ModePassword, Preset: "gmail", Address: "a@gmail.com", Password: "x", Schedule: "hourly"},
		{Mode: ModeSignIn, Preset: "icloud"},
		{Mode: ModeSignIn, Preset: "gmail"}, // not signed in
		{Mode: ModeAdvanced, Host: "", Port: 587, Security: "starttls", To: "a@b.c"},
		{Mode: "other"},
	} {
		if _, err := BuildEmail(cur, f); err == nil {
			t.Fatalf("accepted %+v", f)
		}
	}
	// sign-in mode keeps no password or server
	s, err := BuildEmail(e, EmailForm{Mode: ModeSignIn, Preset: "outlook", Account: "me@outlook.com", Refresh: "rt", Schedule: "weekly", Hour: 9})
	if rt, _ := mailer.RefreshTokenOf(s); rt != "rt" {
		t.Fatal("refresh token", rt)
	}
	if err != nil || !s.OAuth() || s.Account != "me@outlook.com" || s.Host != "" || s.Password != "" || s.PasswordProtected != "" ||
		s.To[0] != "me@outlook.com" || !s.Configured() {
		t.Fatalf("%+v %v", s, err)
	}
	// advanced mode, from another service: its password is not reused
	adv, err := BuildEmail(e, EmailForm{Mode: ModeAdvanced, Host: "mail.example.com", Port: 25, Security: "none", From: "imon@example.com", To: "ops@example.com"})
	if err != nil || adv.Provider != "" || adv.Password != "" || adv.PasswordProtected != "" || adv.Username != "" {
		t.Fatalf("%+v %v", adv, err)
	}
}

type gmailAPI struct {
	mu     sync.Mutex
	mails  []string
	reject bool // the access token was withdrawn
}

func (g *gmailAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	reject := g.reject
	g.mu.Unlock()
	if reject {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var m struct{ Raw string }
	json.NewDecoder(r.Body).Decode(&m)
	raw, _ := base64.RawURLEncoding.DecodeString(m.Raw)
	g.mu.Lock()
	g.mails = append(g.mails, string(raw))
	g.mu.Unlock()
	w.Write([]byte(`{}`))
}

func TestAutomaticReportWithSignIn(t *testing.T) {
	fake := oauthtest.Start(t, "google", "me@gmail.com")
	api := &gmailAPI{}
	ts := httptest.NewServer(api)
	defer ts.Close()
	defer func(old string) { mailer.GmailSendURL = old }(mailer.GmailSendURL)
	mailer.GmailSendURL = ts.URL

	dir := t.TempDir()
	c := New(dir)
	if err := c.Open(false); err != nil {
		t.Fatal(err)
	}
	defer c.Shutdown(monitor.StopClosed)
	var statuses []string
	c.OnStatus = func(s string) { statuses = append(statuses, s) }
	p, _ := oauth.Lookup("google")
	tok, err := oauth.SignIn(t.Context(), p, oauthtest.Browser)
	if err != nil {
		t.Fatal(err)
	}
	e, err := BuildEmail(c.Settings().Email, EmailForm{Mode: ModeSignIn, Preset: "gmail", Account: tok.Email, Refresh: tok.RefreshToken, Schedule: "daily", Hour: 8})
	if err != nil {
		t.Fatal(err)
	}
	c.UpdateSettings(func(s *monitor.Settings) { s.Email = e })
	var retry time.Time
	morning := time.Date(2026, 11, 25, 9, 0, 0, 0, time.Local)
	if !c.SendDueReport(morning, &retry) {
		t.Fatal("not sent", statuses)
	}
	if c.SendDueReport(morning.Add(time.Hour), &retry) {
		t.Fatal("sent twice the same day")
	}
	if c.Settings().Email.LastSent != "2026-11-25" || len(api.mails) != 1 || !strings.Contains(api.mails[0], "Yesterday (2026-11-24)") {
		t.Fatal(c.Settings().Email.LastSent, len(api.mails))
	}
	// a withdrawn sign-in: the report fails and is not retried until the settings change
	fake.Revoked = true
	api.mu.Lock()
	api.reject = true
	api.mu.Unlock()
	next := morning.AddDate(0, 0, 1)
	if c.SendDueReport(next.Add(2*time.Hour), &retry) {
		t.Fatal("a failed report was counted as sent")
	}
	if last := statuses[len(statuses)-1]; !strings.Contains(last, "after you change the email settings") || !strings.Contains(last, "sign in again") {
		t.Fatal(last)
	}
	tries := fake.Refreshed
	if c.SendDueReport(next.Add(5*time.Hour), &retry) || fake.Refreshed != tries {
		t.Fatal("the refused sign-in was tried again")
	}
	// a new sign-in: sent at the next minute
	fake.Revoked = false
	api.mu.Lock()
	api.reject = false
	api.mu.Unlock()
	tok2, err := oauth.SignIn(t.Context(), p, oauthtest.Browser)
	if err != nil {
		t.Fatal(err)
	}
	e2, _ := BuildEmail(c.Settings().Email, EmailForm{Mode: ModeSignIn, Preset: "gmail", Account: tok2.Email, Refresh: tok2.RefreshToken, Schedule: "daily", Hour: 8})
	c.UpdateSettings(func(s *monitor.Settings) { s.Email = e2 })
	if !c.SendDueReport(next.Add(5*time.Hour), &retry) {
		t.Fatal("not sent after signing in again", statuses[len(statuses)-1])
	}
}

func TestPasswordLooksWrong(t *testing.T) {
	var cur monitor.EmailSettings
	_, err := BuildEmail(cur, EmailForm{Mode: ModePassword, Preset: "yahoo", Address: "me@yahoo.com", Password: "MyYahooPassword1"})
	var pf *mailer.PasswordFormatError
	if !errors.As(err, &pf) {
		t.Fatal(err)
	}
	if _, err := BuildEmail(cur, EmailForm{Mode: ModePassword, Preset: "yahoo", Address: "me@yahoo.com", Password: "MyYahooPassword1", Force: true}); err != nil {
		t.Fatal("confirmed password refused:", err)
	}
}

func TestMailsOfDetailsIncidentsAndChecks(t *testing.T) {
	oauthtest.Start(t, "google", "me@gmail.com")
	api := &gmailAPI{}
	ts := httptest.NewServer(api)
	defer ts.Close()
	defer func(old string) { mailer.GmailSendURL = old }(mailer.GmailSendURL)
	mailer.GmailSendURL = ts.URL
	dir := t.TempDir()
	c := New(dir)
	if err := c.Open(false); err != nil {
		t.Fatal(err)
	}
	defer c.Shutdown(monitor.StopClosed)
	c.Store.AddSite("http://site.example", monitor.KindUser)
	refs, _ := c.Store.SiteURLs(monitor.KindReference)
	now := time.Now().UTC()
	for i, ok := range []bool{true, false, false, true, false} {
		at := monitor.ISO(now.Add(time.Duration(i-10) * time.Minute))
		r := monitor.Result{URL: "http://site.example", Status: 200, Available: ok, CheckedAt: at}
		if !ok {
			r.Status, r.Error = 503, "HTTP 503"
		}
		c.Store.Record([]monitor.Result{{URL: refs[0], Status: 200, Available: true, CheckedAt: at}, r}, fmt.Sprintf("c%d", i))
	}
	p, _ := oauth.Lookup("google")
	tok, _ := oauth.SignIn(t.Context(), p, oauthtest.Browser)
	e, _ := BuildEmail(c.Settings().Email, EmailForm{Mode: ModeSignIn, Preset: "gmail", Account: tok.Email, Refresh: tok.RefreshToken})
	if err := c.SendDetails(e, []string{"boss@example.com"}, "http://site.example", "last-hour", "", "", "fail"); err != nil {
		t.Fatal(err)
	}
	if err := c.SendIncidents(e, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.SendChecks(e, nil, view.RecentFilter{Period: view.PeriodSelection{Key: view.PeriodAll}}); err != nil {
		t.Fatal(err)
	}
	if len(api.mails) != 3 {
		t.Fatal(len(api.mails))
	}
	for i, want := range []string{"Subject: imon checks of http://site.example, only FAIL - Last hour: 3 check(s)", "Subject: imon incidents: 2 incident(s) of your websites, 1 ongoing",
		"Subject: imon checks: All time, all addresses (10 row(s))"} {
		if !strings.Contains(api.mails[i], want) || !strings.Contains(api.mails[i], "application/pdf") || !strings.Contains(api.mails[i], "text/csv") {
			t.Fatalf("mail %d: %.600s", i, api.mails[i])
		}
	}
	if !strings.Contains(api.mails[0], "To: <boss@example.com>") || !strings.Contains(api.mails[1], "To: <me@gmail.com>") {
		t.Fatal("recipients")
	}
}

func TestAuditOfTheMonitoring(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer site.Close()
	dir := t.TempDir()
	c := New(dir)
	if err := c.Open(false); err != nil {
		t.Fatal(err)
	}
	refs, _ := c.Store.SiteURLs(monitor.KindReference)
	for _, u := range refs {
		c.Store.RemoveSite(u)
	}
	c.Store.AddSite(site.URL, monitor.KindReference)
	// the safe minimum of "Check every": 10 s, twice the time-out
	if m := c.MinIntervalSeconds(); m != 10 {
		t.Fatal(m)
	}
	c.UpdateSettings(func(s *monitor.Settings) { s.TimeoutSeconds = 8 })
	if err := c.SetInterval(12); err == nil || c.MinIntervalSeconds() != 16 {
		t.Fatal("12 s accepted with an 8 s time-out", err)
	}
	if err := c.SetInterval(120); err != nil || c.Settings().IntervalSeconds != 120 {
		t.Fatal(err)
	}
	if err := c.SetInterval(2 * 86400); err == nil {
		t.Fatal("two days accepted")
	}
	if err := c.StartMonitor(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && c.Mon.Cycles() == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	// A very fast cycle can last 0 on a coarse clock (Windows), so a cycle that ran is told by Cycles, not by its duration.
	if !c.Store.Audit || c.Mon.Cycles() == 0 {
		t.Fatal("not audited")
	}
	if a, _ := monitor.BuildAvailability(c.Store, "last-24h", "", "", nil, time.Time{}); a.Every != 120 {
		t.Fatal("interval not recorded at the start", a.Every)
	}
	if err := c.SetInterval(60); err != nil {
		t.Fatal(err)
	}
	if a, _ := monitor.BuildAvailability(c.Store, "last-24h", "", "", nil, time.Time{}); a.Every != 60 {
		t.Fatal("new interval not recorded", a.Every)
	}
	// asleep: not monitored until it wakes up
	c.Suspend()
	if g, open := c.Store.OpenGapNow(); !open || g.Reason != monitor.ReasonAsleep {
		t.Fatalf("%+v", g)
	}
	c.Resume()
	if _, open := c.Store.OpenGapNow(); open {
		t.Fatal("still asleep")
	}
	c.Shutdown(monitor.StopSignOut)
	c.Shutdown(monitor.StopClosed) // only the first counts

	// started again later: the time in between is not monitored, signed out
	again := New(dir)
	if err := again.Open(false); err != nil {
		t.Fatal(err)
	}
	defer again.Shutdown(monitor.StopClosed)
	if _, err := again.Store.StartAudit(time.Now().Add(10*time.Minute), 2*time.Minute, time.Time{}); err != nil {
		t.Fatal(err)
	}
	gaps, _ := again.Store.Gaps("", "")
	if len(gaps) != 2 || gaps[0].Reason != monitor.ReasonAsleep || gaps[1].Reason != monitor.ReasonSignOut {
		t.Fatalf("%+v", gaps)
	}
}
