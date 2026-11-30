package monitor

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// target is a tiny local web server whose health can be flipped from tests.
type target struct {
	srv     *httptest.Server
	URL     string
	healthy atomic.Bool
}

func newTarget(t *testing.T) *target {
	t.Helper()
	tg := &target{}
	tg.healthy.Store(true)
	tg.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tg.healthy.Load() {
			w.WriteHeader(200)
		} else {
			w.WriteHeader(503)
		}
		w.Write([]byte("ok"))
	}))
	tg.URL = tg.srv.URL + "/"
	t.Cleanup(tg.srv.Close)
	return tg
}

func memStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func res(url string, available bool, checkedAt string) Result {
	r := Result{URL: url, Status: 200, LatencyMS: 10, Available: available, CheckedAt: checkedAt}
	if !available {
		r.Status, r.LatencyMS, r.Error = 500, 0, "HTTPError"
	}
	return r
}

func resLat(url string, available bool, checkedAt string, latency float64) Result {
	r := res(url, available, checkedAt)
	if available {
		r.LatencyMS = latency
	}
	return r
}

func ts(i int) string { return fmt.Sprintf("2024-01-01T00:%02d:00+00:00", i) }

var T0 = time.Date(2024, 3, 10, 12, 0, 0, 0, time.UTC)

func at(minutes int) string { return ISO(T0.Add(time.Duration(minutes) * time.Minute)) }

func atT(minutes int) time.Time { return T0.Add(time.Duration(minutes) * time.Minute) }

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func record(t *testing.T, s *Store, cycle string, rs ...Result) {
	t.Helper()
	if err := s.Record(rs, cycle); err != nil {
		t.Fatal(err)
	}
}

func addSite(t *testing.T, s *Store, u, kind string) {
	t.Helper()
	if _, err := s.AddSite(u, kind); err != nil {
		t.Fatal(err)
	}
}

// seed: http://a has one closed incident + one ongoing; http://b is up.
func seed(t *testing.T, s *Store) {
	addSite(t, s, "http://a", KindUser)
	addSite(t, s, "http://b", KindUser)
	for i, a := range []bool{true, false, false, true, false} {
		record(t, s, fmt.Sprintf("c%d", i), res("http://a", a, ts(i)))
	}
	record(t, s, "c0", resLat("http://b", true, ts(0), 20))
}

// seedWithReference: two reference sites + one user site over 5 cycles.
//
//	cycle: 0    1    2    3    4
//	ref1 : up   up   DOWN DOWN up
//	ref2 : up   DOWN DOWN DOWN up      -> internet down in cycles 2 and 3
//	site : up   up   DOWN DOWN DOWN    -> cycles 2,3 inconclusive; 4 is real downtime
func seedWithReference(t *testing.T, s *Store) {
	addSite(t, s, "http://ref1", KindReference)
	addSite(t, s, "http://ref2", KindReference)
	addSite(t, s, "http://site", KindUser)
	ref1 := []bool{true, true, false, false, true}
	ref2 := []bool{true, false, false, false, true}
	site := []bool{true, true, false, false, false}
	for i := 0; i < 5; i++ {
		record(t, s, fmt.Sprintf("c%d", i), res("http://ref1", ref1[i], ts(i)), res("http://ref2", ref2[i], ts(i)), res("http://site", site[i], ts(i)))
	}
}

// seedTimeline records one check every step minutes for http://site and a reference site.
func seedTimeline(t *testing.T, s *Store, states []bool, refStates []bool, step int) {
	addSite(t, s, "http://ref", KindReference)
	addSite(t, s, "http://site", KindUser)
	for i, st := range states {
		refOK := true
		if refStates != nil {
			refOK = refStates[i]
		}
		record(t, s, fmt.Sprintf("c%d", i), res("http://ref", refOK, at(i*step)), res("http://site", st, at(i*step)))
	}
}

// seedThreeReferences: r2 is flaky (fails in cycles 1 and 3), r3 dies in cycle 4.
func seedThreeReferences(t *testing.T, s *Store) {
	for _, u := range []string{"http://r1", "http://r2", "http://r3"} {
		addSite(t, s, u, KindReference)
	}
	r1 := []bool{true, true, true, true, true}
	r2 := []bool{true, false, true, false, true}
	r3 := []bool{true, true, true, true, false}
	for i := 0; i < 5; i++ {
		record(t, s, fmt.Sprintf("c%d", i), res("http://r1", r1[i], at(i*10)), resLat("http://r2", r2[i], at(i*10), 50), res("http://r3", r3[i], at(i*10)))
	}
}

func fp(v *float64) float64 {
	if v == nil {
		return -1
	}
	return *v
}
