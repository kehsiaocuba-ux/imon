package pdf

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

// CheckStructure validates header, xref offsets pointing at the right objects
// and the trailer; it returns the number of pages.
func CheckStructure(t *testing.T, data []byte) int {
	t.Helper()
	if !bytes.HasPrefix(data, []byte("%PDF-1.4")) || !bytes.HasSuffix(bytes.TrimRight(data, "\n"), []byte("%%EOF")) {
		t.Fatal("bad header/trailer")
	}
	i := bytes.LastIndex(data, []byte("startxref"))
	startxref, err := strconv.Atoi(strings.Fields(string(data[i+9:]))[0])
	if err != nil || string(data[startxref:startxref+4]) != "xref" {
		t.Fatal("bad startxref", err)
	}
	lines := strings.Split(string(data[startxref:]), "\n")
	count, _ := strconv.Atoi(strings.Fields(lines[1])[1])
	for n := 1; n < count; n++ {
		offset, _ := strconv.Atoi(strings.Fields(lines[2+n])[0])
		if !bytes.HasPrefix(data[offset:], []byte(fmt.Sprintf("%d 0 obj", n))) {
			t.Fatalf("object %d not at offset %d", n, offset)
		}
	}
	return bytes.Count(data, []byte("/Type /Page "))
}

func T0(minutes int) string {
	return monitor.ISO(time.Date(2024, 3, 10, 12, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute))
}

func res(u string, ok bool, at string, latency float64) monitor.Result {
	r := monitor.Result{URL: u, Status: 200, LatencyMS: latency, Available: ok, CheckedAt: at}
	if !ok {
		r.Status, r.LatencyMS, r.Error = 500, 0, "HTTPError"
	}
	return r
}

func seed(t *testing.T) *monitor.Store {
	s, err := monitor.OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, u := range []string{"http://r1", "http://r2", "http://r3"} {
		s.AddSite(u, monitor.KindReference)
	}
	r2 := []bool{true, false, true, false, true}
	r3 := []bool{true, true, true, true, false}
	for i := 0; i < 5; i++ {
		s.Record([]monitor.Result{res("http://r1", true, T0(i*10), 10), res("http://r2", r2[i], T0(i*10), 50), res("http://r3", r3[i], T0(i*10), 10)}, fmt.Sprintf("c%d", i))
	}
	s.AddSite("http://site", monitor.KindUser)
	for i := 0; i < 120; i++ {
		s.Record([]monitor.Result{res("http://site", i%17 != 3, T0(i), 10)}, fmt.Sprintf("c%d", i))
	}
	return s
}

func det(t *testing.T, s *monitor.Store, category, period, since, until, result string) *monitor.Details {
	d, err := monitor.BuildDetails(s, category, period, since, until, 0, 0, result, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRendering(t *testing.T) {
	s := seed(t)
	data := RenderDetails(det(t, s, "http://site", "all", "", "", ""))
	if n := CheckStructure(t, data); n != 4 { // 120 rows -> several pages, header repeated
		t.Fatal("pages", n)
	}
	if bytes.Contains(data, []byte("(Time (UTC))")) || bytes.Count(data, []byte(`(Time \(UTC\))`)) != 4 {
		t.Fatal("header escaping / repetition")
	}
	for _, want := range []string{"(Page 1 of 4)", "(Page 4 of 4)", "(FAIL)", "(OK)", "/BaseFont /Courier"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Fatal("missing", want)
		}
	}
	data = RenderDetails(det(t, s, "internet", "all", "", "", ""))
	if CheckStructure(t, data) != 1 {
		t.Fatal("internet pages")
	}
	for _, want := range []string{"(Reference site reliability in this window)", "(r2)", "(FAIL HTTPError)", "(60.00%)"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Fatal("missing", want)
		}
	}
	data = RenderDetails(det(t, s, "http://site", "all", "", "", "fail"))
	if !bytes.Contains(data, []byte(`(7 FAIL check\(s\), newest first.`)) || bytes.Contains(data, []byte("(OK)")) {
		t.Fatal("fail filter")
	}
	data = RenderDetails(det(t, s, "http://site", "", "2020-01-01", "2020-01-02", ""))
	if !bytes.Contains(data, []byte("No checks in this period.")) {
		t.Fatal("empty")
	}
	rep, err := monitor.BuildAvailability(s, "all", "", "", nil, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	data = RenderAvailability(rep)
	if CheckStructure(t, data) != 1 || !bytes.Contains(data, []byte(`(Internet \(3 reference sites\))`)) || !bytes.Contains(data, []byte("(  ref: http://r2)")) {
		t.Fatal("availability pdf")
	}
	if bytes.Contains(data, []byte("Not monitored")) {
		t.Fatal("no gaps, no section")
	}
	rep.NotMonitoredSeconds = 3600
	rep.Gaps = []monitor.Gap{{From: "2024-01-01T10:00:00+00:00", To: "2024-01-01T11:00:00+00:00", Reason: monitor.ReasonClosed}}
	if data = RenderAvailability(rep); !bytes.Contains(data, []byte("(Not monitored: 1h 0m)")) || !bytes.Contains(data, []byte("(imon was closed)")) {
		t.Fatal("not monitored section")
	}
}

func TestHelpers(t *testing.T) {
	if Clip("abc", 100, 8) != "abc" {
		t.Fatal("clip short")
	}
	c := Clip(strings.Repeat("a", 50), 50, 8)
	if !strings.HasSuffix(c, "\u2026") || len([]rune(c)) >= 50 {
		t.Fatal("clip long", c)
	}
	if got := string(Text("a(b)c\\d\n")); got != `a\(b\)c\\d ` {
		t.Fatal(got)
	}
	if got := Text("caf\u00e9 \u4e2d \u20ac"); !bytes.Equal(got, []byte("caf\xe9 ? \x80")) {
		t.Fatalf("%q", got)
	}
}

func TestIncidentsAndChecksPDF(t *testing.T) {
	s := seed(t)
	rep, _ := monitor.BuildReport(s, "", "", nil)
	inc := monitor.AllIncidents(rep)
	data := RenderIncidents(inc, nil)
	if n := CheckStructure(t, data); n < 1 || !bytes.Contains(data, []byte("(http://site)")) || !bytes.Contains(data, []byte("(resolved)")) {
		t.Fatal("incidents pdf", n)
	}
	if !bytes.Contains(RenderIncidents(nil, nil), []byte("No incidents recorded.")) {
		t.Fatal("empty incidents pdf")
	}
	entries, _, _ := s.Recent(monitor.Query{}, 130, 0)
	data = RenderChecks(entries, "The newest 130 checks.", nil)
	if n := CheckStructure(t, data); n != 4 || !bytes.Contains(data, []byte("(The newest 130 checks. Generated")) || !bytes.Contains(data, []byte("(reference)")) {
		t.Fatal("checks pdf", n)
	}
	gap := monitor.Gap{From: "2024-01-01T10:00:00+00:00", To: "2024-01-01T11:00:00+00:00", Reason: monitor.ReasonAsleep}
	data = RenderChecks([]monitor.Entry{{Gap: &gap, Inconclusive: true}}, "One gap.", nil)
	if CheckStructure(t, data) != 1 || !bytes.Contains(data, []byte("(NOT MONITORED)")) || !bytes.Contains(data, []byte("(The computer was asleep")) {
		t.Fatal("gap in checks pdf")
	}
	if !bytes.Contains(RenderChecks(nil, "", nil), []byte("No checks match.")) {
		t.Fatal("empty checks pdf")
	}
}
