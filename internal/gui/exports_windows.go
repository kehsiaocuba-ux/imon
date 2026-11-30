//go:build windows

package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/pdf"
	// the window shows what package view computes (rows, banners, texts)
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

// checksPDFLimit caps the checks in a PDF (the CSV export has all of them).
const checksPDFLimit = 5000

const (
	csvFilter = "CSV files (*.csv)|*.csv|All files|*.*"
	pdfFilter = "PDF files (*.pdf)|*.pdf|All files|*.*"
)

func today() string { return time.Now().Format("2006-01-02") }

// exportReportCSV saves the report of the selected period as CSV (one row per category).
func (a *app) exportReportCSV() {
	period, since, until, err := a.reportPeriod.selection().Resolve()
	if err != nil {
		a.errorBox(err.Error())
		return
	}
	avail, err := monitor.BuildAvailability(a.store, period, since, until, nil, time.Time{})
	if err != nil {
		a.errorBox(err.Error())
		return
	}
	path := w.SaveFileDialog(a.hwnd, "Save the report as CSV", "imon-report-"+fileSlug(avail.Window.Period)+".csv", csvFilter, "csv")
	a.save(path, []byte(monitor.AvailabilityCSV(avail)))
}

// exportIncidents saves every incident of the user's websites.
func (a *app) exportIncidents(format string) {
	rep, err := monitor.BuildReport(a.store, "", "", nil)
	if err != nil {
		a.errorBox(err.Error())
		return
	}
	incidents := monitor.AllIncidents(rep)
	name := "imon-incidents-" + today()
	if format == "csv" {
		path := w.SaveFileDialog(a.hwnd, "Save the incidents as CSV", name+".csv", csvFilter, "csv")
		a.save(path, []byte(monitor.IncidentsCSV(incidents)))
		return
	}
	path := w.SaveFileDialog(a.hwnd, "Save the incidents as PDF", name+".pdf", pdfFilter, "pdf")
	a.save(path, pdf.RenderIncidents(incidents, LocalTime))
}

// checksQuery is the filters of the recent checks as a query, and a file
// name and a description of what they show.
func (a *app) checksQuery() (q monitor.Query, name, what string, ok bool) {
	f := a.recentFilter()
	q, win, err := f.Query(time.Time{})
	if err != nil {
		a.errorBox(err.Error())
		return q, "", "", false
	}
	name = "imon-checks-" + today()
	if f.URL != "" {
		name += "-" + fileSlug(f.URL)
	}
	if f.Result != "" {
		name += "-" + f.Result
	}
	return q, name, f.Describe(win), true
}

// exportChecksCSV streams the checks (and periods not monitored) matching
// the filters to a CSV file in the background (a year of checks is
// millions of rows).
func (a *app) exportChecksCSV() {
	a.mu.Lock()
	busy := a.exporting
	a.mu.Unlock()
	if busy {
		a.errorBox("The checks are already being saved. Wait until it finishes.")
		return
	}
	q, name, what, ok := a.checksQuery()
	if !ok {
		return
	}
	path := w.SaveFileDialog(a.hwnd, "Save the checks as CSV ("+what+")", name+".csv", csvFilter, "csv")
	if path == "" {
		return
	}
	a.mu.Lock()
	a.exporting = true
	a.mu.Unlock()
	w.EnableWindow(a.recentCSV, false)
	a.setStatus("Saving the checks (" + what + ") to " + path + "...")
	go func() {
		n, err := writeChecksFile(a.store, path, q)
		a.mu.Lock()
		a.exporting = false
		a.mu.Unlock()
		w.PostMessage(a.hwnd, msgRefresh, 0, 0) // re-enables the button
		if err != nil {
			a.postStatus("The checks could not be saved: " + err.Error())
			a.postError("The checks could not be saved:\n\n" + err.Error())
			return
		}
		a.postStatus(fmt.Sprintf("Saved %s row(s) to %s", Thousands(n), path))
	}()
}

// writeChecksFile writes the CSV next to path first, so a failed export
// never leaves half a file under the chosen name.
func writeChecksFile(store *monitor.Store, path string, q monitor.Query) (int, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".imon-export-*.csv")
	if err != nil {
		return 0, err
	}
	n, err := monitor.WriteChecksCSV(tmp, store, q)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		os.Remove(path) // Windows cannot rename over an existing file
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return n, err
}

// exportChecksPDF saves the newest checks matching the filters (at most
// checksPDFLimit) as PDF.
func (a *app) exportChecksPDF() {
	q, name, what, ok := a.checksQuery()
	if !ok {
		return
	}
	entries, total, err := a.store.Recent(q, checksPDFLimit, 0)
	if err != nil {
		a.errorBox(err.Error())
		return
	}
	note := fmt.Sprintf("%s: %s row(s), newest first.", what, Thousands(total))
	if total > len(entries) {
		note = fmt.Sprintf("%s: the newest %s of %s rows (save as CSV to get all of them).", what, Thousands(len(entries)), Thousands(total))
	}
	path := w.SaveFileDialog(a.hwnd, "Save the checks as PDF", name+".pdf", pdfFilter, "pdf")
	if path == "" {
		return
	}
	a.save(path, pdf.RenderChecks(entries, note, LocalTime))
}
