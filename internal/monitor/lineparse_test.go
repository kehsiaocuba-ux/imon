package monitor

import (
	"encoding/json"
	"math/rand"
	"reflect"
	"testing"
	"time"
)

func TestFastISO(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		ts := time.Unix(rnd.Int63n(1<<34)-1<<33, 0).UTC() // about 1698 to 2242
		got, ok := fastISO([]byte(ISO(ts)))
		if !ok || got != ts.Unix() {
			t.Fatalf("%s: %d, want %d", ISO(ts), got, ts.Unix())
		}
	}
	for _, bad := range []string{"2024-01-01T00:00:00Z", "2024-13-01T00:00:00+00:00", "2024-01-01 00:00:00+00:00", "x024-01-01T00:00:00+00:00"} {
		if _, ok := fastISO([]byte(bad)); ok {
			t.Fatal("accepted", bad)
		}
	}
}

func TestParseLineFastPathMatchesEncodingJSON(t *testing.T) {
	lines := []string{
		`{"cycle":"c1","results":[{"url":"https://a.example/?q=1\u0026x=\u003cy\u003e","at":"2024-03-01T10:00:00+00:00","status":200,"ms":12.5,"ok":true,"ref":true},` +
			`{"url":"http://b","at":"2024-03-01T10:00:02+00:00","status":0,"ms":0,"ok":false,"error":"ConnectionError"}]}`,
		` { "results" : [ { "ok" : false , "url" : "http://\u00e9t\u00e9/\ud83d\ude00" , "at" : "2024-03-01T10:00:00+00:00", "status":503, "ms":0 } ] , "cycle" : "c2" } `,
		`{"results":[{"url":"http://c","at":"2024-03-01T10:00:00+00:00","status":200,"ms":1e2,"ok":true,"cycle":"own"}]}`,
	}
	for _, l := range lines {
		fast := lineReader{b: []byte(l), in: interner{}}
		got, ok := fast.line()
		if !ok {
			t.Fatalf("fast path refused %s", l)
		}
		var ref line
		if err := json.Unmarshal([]byte(l), &ref); err != nil {
			t.Fatal(err)
		}
		want := parsedLine{cycle: ref.Cycle}
		for _, it := range ref.Results {
			at, _, _ := ParseTimestamp(it.At)
			want.items = append(want.items, parsedItem{url: it.URL, at: at.Unix(), status: it.Status, ms: it.MS, ok: it.OK, err: it.Error, ref: it.Ref, cycle: it.Cycle})
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("\n got %+v\nwant %+v", got, want)
		}
	}
	// other valid JSON (an unknown key, another time format) goes through encoding/json
	l, err := parseLine([]byte(`{"note":"edited","results":[{"url":"http://d","at":"2024-03-01T12:00:00+02:00","status":200,"ms":3,"ok":true}]}`), interner{})
	if err != nil || len(l.items) != 1 || l.items[0].at != time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC).Unix() {
		t.Fatal(l, err)
	}
	if _, err := parseLine([]byte(`{"results":[{"url":"http://d"`), interner{}); err == nil {
		t.Fatal("a cut-off line was accepted")
	}
}
