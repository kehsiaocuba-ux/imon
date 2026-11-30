package monitor

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteHistory(t *testing.T) {
	dir := t.TempDir()
	s := must[*Store](t)(OpenStore(dir))
	addSite(t, s, "http://ref", KindReference)
	addSite(t, s, "http://ref2", KindReference)
	addSite(t, s, "http://a?x=1&y=<2>", KindUser) // stored escaped in the files
	addSite(t, s, "http://b", KindUser)
	record(t, s, "c0", res("http://ref", true, ts(0)), res("http://ref2", false, ts(0)), res("http://a?x=1&y=<2>", true, ts(0)), res("http://b", false, ts(0)))
	record(t, s, "c1", res("http://a?x=1&y=<2>", false, at(0))) // a line with only this site (another day)
	record(t, s, "c2", res("http://ref", false, ts(5)), res("http://ref2", true, ts(5)), res("http://b", true, ts(5)))

	n := must[int](t)(s.DeleteHistory("http://a?x=1&y=<2>"))
	if n != 2 {
		t.Fatal(n)
	}
	if c := must[int](t)(s.Count(Query{URL: "http://a?x=1&y=<2>"})); c != 0 {
		t.Fatal("still in memory", c)
	}
	if _, err := os.Stat(filepath.Join(dir, "history", "2024-03-10.jsonl")); !os.IsNotExist(err) {
		t.Fatal("a day file left empty should be deleted")
	}
	// deleting a reference site's history updates the internet state of its cycles
	must[int](t)(s.DeleteHistory("http://ref2"))
	states := must[[]CycleState](t)(s.CycleStates("", "", 0, 0, ""))
	if len(states) != 2 || !states[0].Available || states[0].Total != 1 || states[1].Available || states[1].Total != 1 {
		t.Fatalf("%+v", states)
	}
	// everything else is untouched, also after a reload from disk
	s2 := must[*Store](t)(OpenStore(dir))
	for _, st := range []*Store{s, s2} {
		if c := must[int](t)(st.Count(Query{})); c != 4 {
			t.Fatal("remaining checks", c)
		}
		if c := must[int](t)(st.Count(Query{URL: "http://b"})); c != 2 {
			t.Fatal(c)
		}
		if got := must[[]CycleState](t)(st.CycleStates("", "", 0, 0, "")); len(got) != 2 || got[1].Available {
			t.Fatalf("%+v", got)
		}
	}
	if sites := must[[]string](t)(s2.SiteURLs("")); len(sites) != 4 {
		t.Fatal("sites must be kept", sites)
	}
}

func TestExports(t *testing.T) {
	s := memStore(t)
	seedWithReference(t, s)
	record(t, s, "x", res("http://gone", true, ts(9))) // a site that is not monitored any more
	var buf bytes.Buffer
	n, err := WriteChecksCSV(&buf, s, Query{})
	if err != nil || n != 16 {
		t.Fatal(n, err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 17 || strings.Join(rows[0], ",") != strings.Join(ChecksCSVHeader, ",") {
		t.Fatal(rows[:1], err)
	}
	if rows[1][0] != ts(0) || rows[len(rows)-1][2] != "removed" || rows[len(rows)-1][0] != ts(9) {
		t.Fatal("oldest first, removed sites marked", rows[1], rows[len(rows)-1])
	}
	for i := 2; i < len(rows); i++ {
		if rows[i][0] < rows[i-1][0] {
			t.Fatal("not in time order")
		}
	}
	// one site's window
	buf.Reset()
	if n, _ := WriteChecksCSV(&buf, s, Query{Since: ts(3), Until: ts(4)}); n != 6 {
		t.Fatal(n)
	}

	rep := must[*Report](t)(BuildReport(s, "", "", nil))
	inc := AllIncidents(rep)
	if len(inc) != 1 || inc[0].URL != "http://site" || !inc[0].Ongoing {
		t.Fatalf("%+v", inc)
	}
	if got := IncidentsCSV(inc); !strings.HasPrefix(got, "url,started_at,last_failed_at,status,failed_checks,error\r\n") ||
		!strings.Contains(got, "http://site,"+ts(4)+","+ts(4)+",ongoing,1,HTTPError") {
		t.Fatal(got)
	}
	a := must[*Availability](t)(BuildAvailability(s, "all", "", "", nil, T0))
	lines := strings.Split(strings.TrimSpace(AvailabilityCSV(a)), "\r\n")
	if len(lines) != 5 || !strings.HasPrefix(lines[0], "category,url,window_start") || !strings.HasPrefix(lines[1], "internet,,") ||
		!strings.HasPrefix(lines[2], "reference,http://ref1,") || !strings.HasPrefix(lines[4], "website,http://site,") {
		t.Fatal(lines)
	}
}
