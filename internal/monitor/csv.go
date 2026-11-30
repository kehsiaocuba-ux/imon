package monitor

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strings"
)

// DetailsCSV renders a details report as CSV (the same columns as imon 1.x).
func DetailsCSV(d *Details) string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	if d.IsInternet() {
		header := []string{"checked_at", "internet", "reference_reachable", "reference_total"}
		for _, u := range d.ReferenceURLs {
			header = append(header, u+" result")
		}
		for _, u := range d.ReferenceURLs {
			header = append(header, u+" latency_ms")
		}
		header = append(header, "note")
		w.Write(header) //nolint:errcheck // strings.Builder cannot fail
		for _, r := range d.InetRows {
			row := []string{r.CheckedAt, csvResult(r.Result), fmt.Sprint(r.Reachable), fmt.Sprint(r.Total)}
			for _, x := range r.Sites {
				switch {
				case x.Available == nil:
					row = append(row, "")
				case *x.Available:
					row = append(row, "OK")
				default:
					row = append(row, x.ErrorOrStatus())
				}
			}
			for _, x := range r.Sites {
				if x.Available != nil && *x.Available {
					row = append(row, fmt.Sprintf("%.1f", x.LatencyMS))
				} else {
					row = append(row, "")
				}
			}
			note := ""
			if r.Missed {
				note = MissedCheckError + ": " + r.Note
			}
			w.Write(append(row, note)) //nolint:errcheck
		}
	} else {
		w.Write([]string{"checked_at", "url", "result", "http_status", "latency_ms", "error", "internet"}) //nolint:errcheck
		for _, r := range d.SiteRows {
			latency, errText, inet := "", "", ""
			if r.Result == "OK" {
				latency = fmt.Sprintf("%.1f", r.LatencyMS)
			}
			if r.Error != nil {
				errText = *r.Error
			}
			if r.Internet != nil {
				inet = *r.Internet
			}
			w.Write([]string{r.CheckedAt, d.Category, csvResult(r.Result), fmt.Sprint(r.Status), latency, errText, inet}) //nolint:errcheck
		}
	}
	w.Flush()
	return b.String()
}

// csvResult writes NOT MONITORED as NOT_MONITORED, as in the checks export.
func csvResult(result string) string { return strings.ReplaceAll(result, " ", "_") }

// ChecksCSVHeader is the header of the checks export.
var ChecksCSVHeader = []string{"checked_at", "url", "kind", "result", "http_status", "latency_ms", "error", "cycle", "until"}

// WriteChecksCSV writes every check and gap matching q (see Store.Recent),
// oldest first, as CSV: UTC ISO times, the site kind (reference, user, or
// removed when it is no longer monitored), OK / FAIL / INCONCLUSIVE (a check
// that tells nothing: the internet was down or this computer blocked it) or
// NOT_MONITORED (a period imon could not monitor: checked_at is its start,
// until its end, error its reason), the HTTP status (0 when there was no
// answer), the latency in ms and the check cycle id. It returns the number of rows.
func WriteChecksCSV(out io.Writer, store *Store, q Query) (int, error) {
	w := csv.NewWriter(out)
	w.UseCRLF = true
	if err := w.Write(ChecksCSVHeader); err != nil {
		return 0, err
	}
	n := 0
	err := store.ScanEntries(q, func(e Entry) error {
		n++
		return w.Write(entryRecord(e))
	})
	w.Flush()
	if err == nil {
		err = w.Error()
	}
	return n, err
}

// ChecksCSV renders entries (in their order) like WriteChecksCSV.
func ChecksCSV(entries []Entry) []byte {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	w.Write(ChecksCSVHeader) //nolint:errcheck
	for _, e := range entries {
		w.Write(entryRecord(e)) //nolint:errcheck
	}
	w.Flush()
	return []byte(b.String())
}

func entryRecord(e Entry) []string {
	if g := e.Gap; g != nil {
		return []string{g.From, "", "imon", "NOT_MONITORED", "0", "0.000", g.Reason, "", g.To}
	}
	r := e.Check
	result := "FAIL"
	switch {
	case r.Available:
		result = "OK"
	case e.Inconclusive:
		result = "INCONCLUSIVE"
	}
	errText := r.Error
	if !r.Available && errText == "" && r.Status != 0 {
		errText = fmt.Sprintf("HTTP %d", r.Status) // as the Error filter names it
	}
	return []string{r.CheckedAt, r.URL, e.Kind, result, fmt.Sprint(r.Status), fmt.Sprintf("%.3f", r.LatencyMS), errText, r.Cycle, ""}
}

// IncidentRecord is one incident of one of the user's websites.
type IncidentRecord struct {
	URL string
	Incident
}

// AllIncidents lists the incidents of a status report, newest first.
func AllIncidents(rep *Report) []IncidentRecord {
	var out []IncidentRecord
	for _, s := range rep.Sites {
		for _, i := range s.Incidents {
			out = append(out, IncidentRecord{s.URL, i})
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Start != out[b].Start {
			return out[a].Start > out[b].Start
		}
		return out[a].URL > out[b].URL
	})
	return out
}

// IncidentsCSV renders incidents: started_at is the first failed check,
// last_failed_at the last one (the site answered again at the next check).
func IncidentsCSV(incidents []IncidentRecord) string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	w.Write([]string{"url", "started_at", "last_failed_at", "status", "failed_checks", "error"}) //nolint:errcheck
	for _, x := range incidents {
		status := "resolved"
		if x.Ongoing {
			status = "ongoing"
		}
		w.Write([]string{x.URL, x.Start, x.End, status, fmt.Sprint(x.Checks), x.Error}) //nolint:errcheck
	}
	w.Flush()
	return b.String()
}

// AvailabilityCSV renders a time-window report: one row per category.
func AvailabilityCSV(a *Availability) string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	w.Write([]string{"category", "url", "window_start", "window_end", "time_without_incidents_pct", "downtime_seconds", "incidents", //nolint:errcheck
		"measures", "measures_ok", "measures_failed", "inconclusive", "incidents_per_1000_ok", "first_checked_at", "last_checked_at", "not_monitored_seconds", "missed_checks"})
	opt := func(v *float64) string {
		if v == nil {
			return ""
		}
		return PyFloat(*v)
	}
	str := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}
	rows := append([]Category{a.Internet}, a.Reference...)
	rows = append(rows, a.Sites...)
	for _, c := range rows {
		w.Write([]string{c.Category, c.URLString(), a.Window.StartOr(""), a.Window.End, opt(c.TimeWithoutIncidentsPct), //nolint:errcheck
			fmt.Sprint(c.DowntimeSeconds), fmt.Sprint(c.Incidents), fmt.Sprint(c.Measures), fmt.Sprint(c.MeasuresOK),
			fmt.Sprint(c.MeasuresFailed), fmt.Sprint(c.Inconclusive), opt(c.IncidentsPer1000OK), str(c.FirstCheckedAt), str(c.LastCheckedAt), fmt.Sprint(a.NotMonitoredSeconds), fmt.Sprint(c.Missed)})
	}
	w.Flush()
	return b.String()
}
