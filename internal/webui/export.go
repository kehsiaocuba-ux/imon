package webui

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/pdf"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

// checksPDFLimit caps the checks in a PDF (the CSV export has all of them).
const checksPDFLimit = 5000

func fileSlug(s string) string {
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		s = u.Host + u.Path
	}
	s = strings.Trim(s, "/")
	return strings.Map(func(r rune) rune {
		if r == '.' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, s)
}

// export serves the downloads: /export/<what>.<csv|pdf>?<period>...
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		http.Error(w, "Open imon from the app launcher first.", http.StatusUnauthorized)
		return
	}
	if err := s.ready(); err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/export/")
	what, format, _ := strings.Cut(name, ".")
	if format != "csv" && format != "pdf" {
		http.NotFound(w, r)
		return
	}
	store := s.core.Store
	today := time.Now().Format("2006-01-02")
	send := func(filename string, data []byte) {
		if format == "csv" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		} else {
			w.Header().Set("Content-Type", "application/pdf")
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		w.Header().Set("Cache-Control", "no-store")
		w.Write(data) //nolint:errcheck
	}
	fail := func(err error) { http.Error(w, err.Error(), http.StatusBadRequest) }
	switch what {
	case "incidents":
		rep, err := monitor.BuildReport(store, "", "", nil)
		if err != nil {
			fail(err)
			return
		}
		inc := monitor.AllIncidents(rep)
		if format == "csv" {
			send("imon-incidents-"+today+".csv", []byte(monitor.IncidentsCSV(inc)))
		} else {
			send("imon-incidents-"+today+".pdf", pdf.RenderIncidents(inc, view.LocalTime))
		}
	case "checks":
		f, err := recentFilter(r)
		if err != nil {
			fail(err)
			return
		}
		q, win, err := f.Query(time.Time{})
		if err != nil {
			fail(err)
			return
		}
		base := "imon-checks-" + today
		if f.URL != "" {
			base += "-" + fileSlug(f.URL)
		}
		if f.Result != "" {
			base += "-" + f.Result
		}
		if format == "csv" { // streamed: a long history is millions of rows
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", base+".csv"))
			if _, err := monitor.WriteChecksCSV(w, store, q); err != nil {
				logf("exporting the checks: %v", err)
			}
			return
		}
		entries, total, err := store.Recent(q, checksPDFLimit, 0)
		if err != nil {
			fail(err)
			return
		}
		note := fmt.Sprintf("%s: %s row(s), newest first.", f.Describe(win), view.Thousands(total))
		if total > len(entries) {
			note = fmt.Sprintf("%s: the newest %s of %s rows (save as CSV to get all of them).", f.Describe(win),
				view.Thousands(len(entries)), view.Thousands(total))
		}
		send(base+".pdf", pdf.RenderChecks(entries, note, view.LocalTime))
	case "report":
		key, since, until, err := period(r)
		if err != nil {
			fail(err)
			return
		}
		avail, err := monitor.BuildAvailability(store, key, since, until, nil, time.Time{})
		if err != nil {
			fail(err)
			return
		}
		base := "imon-report-" + fileSlug(avail.Window.Period)
		if format == "csv" {
			send(base+".csv", []byte(monitor.AvailabilityCSV(avail)))
		} else {
			send(base+".pdf", pdf.RenderAvailability(avail))
		}
	case "details":
		key, since, until, err := period(r)
		if err != nil {
			fail(err)
			return
		}
		q := r.URL.Query()
		d, err := monitor.BuildDetails(store, q.Get("cat"), key, since, until, 0, 0, view.MapResultFilter(q.Get("result"), q.Get("kind")), time.Time{})
		if err != nil {
			fail(err)
			return
		}
		base := "imon-" + fileSlug(d.Category) + "-" + fileSlug(d.Window.Period)
		if d.Result != "" {
			base += "-" + d.Result
		}
		if format == "csv" {
			send(base+".csv", []byte(monitor.DetailsCSV(d)))
		} else {
			send(base+".pdf", pdf.RenderDetails(d))
		}
	default:
		http.NotFound(w, r)
	}
}
