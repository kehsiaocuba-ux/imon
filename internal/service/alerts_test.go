package service

import (
	"strings"
	"testing"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

func TestAlerts(t *testing.T) {
	c := New(t.TempDir())
	if err := c.Open(false); err != nil {
		t.Fatal(err)
	}
	defer c.Shutdown(monitor.StopClosed)
	c.Store.AddSite("http://a.example", monitor.KindUser)
	c.Store.AddSite("http://b.example", monitor.KindUser)
	refs, _ := c.Store.SiteURLs(monitor.KindReference)
	var got []Alert
	c.OnAlert = func(a Alert) { got = append(got, a) }
	cycle := func(internet bool, a, b bool) []Alert {
		got = nil
		var rs []monitor.Result
		for _, r := range refs {
			rs = append(rs, monitor.Result{URL: r, Available: internet})
		}
		rs = append(rs, monitor.Result{URL: "http://a.example", Available: a, Status: 503},
			monitor.Result{URL: "http://b.example", Available: b, Error: "ConnectionError"})
		c.observe(rs)
		return got
	}
	titles := func(as []Alert) string {
		var t []string
		for _, a := range as {
			t = append(t, a.Title)
		}
		return strings.Join(t, "|")
	}
	if s := titles(cycle(true, true, false)); s != "Website DOWN" || !strings.Contains(got[0].Text, "http://b.example (ConnectionError)") {
		t.Fatal("first cycle:", s, got)
	}
	if s := titles(cycle(true, true, false)); s != "" {
		t.Fatal("repeated:", s)
	}
	if s := titles(cycle(true, false, true)); s != "Website back UP|Website DOWN" || !strings.Contains(got[1].Text, "HTTP 503") {
		t.Fatal(s)
	}
	if s := titles(cycle(false, false, false)); s != "Internet is DOWN" {
		t.Fatal("internet down, sites inconclusive:", s)
	}
	if s := titles(cycle(true, true, true)); s != "Internet is back UP|Website back UP" {
		t.Fatal(s)
	}
	c.SetNotifications(false)
	if s := titles(cycle(true, false, false)); s != "" {
		t.Fatal("notifications off:", s)
	}
}
