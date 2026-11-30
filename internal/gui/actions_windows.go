//go:build windows

package gui

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/pdf"
	"github.com/kehsiaocuba-ux/imon/internal/speedtest"
	// the window shows what package view computes (rows, banners, texts)
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

func (a *app) errorBox(text string) {
	w.MessageBox(a.hwnd, text, "imon", w.MB_ICONWARNING)
}

// --- refreshing -------------------------------------------------------------------------------
//
// Reports are computed by a background worker (refreshLoop) so the window
// never freezes, however long the history is; the window thread only shows
// the finished view (applyView).

// viewParams is what the user has selected; the worker reads it when it starts.
type viewParams struct {
	period, since, until string // the report window (see PeriodSelection.Resolve)
	periodErr            string // the period controls hold an invalid value
	reports              bool   // the Reports tab is visible
	detailCat            string // category whose checks are listed ("" = none)
	detailKind           string // "internet", reference or user
	result               string // result filter of that list
	detailPage           int
	detailPer            int
	recent               RecentFilter // the filters of the recent checks
	recentErr            string       // they hold an invalid value
	recentPage           int
	recentPer            int
}

// view is everything the window shows, computed in the background.
type view struct {
	params            viewParams
	err               error
	banner            Banner
	speed             string
	siteRows, refRows []Row
	siteURLs, refURLs []string
	incidents         []Row
	recent            []Row
	recentTotal       int
	recentText        string
	recentDescribe    string
	recentURLs        []string // the choices of the filters
	recentErrs        []string
	kpi               string
	reportRows        []Row
	categories        []ReportCategory
	details           *monitor.Details
	detailRows        []Row
	detailErr         string
}

// requestRefresh asks the worker for a new view (requests are merged).
func (a *app) requestRefresh() {
	select {
	case a.refreshReq <- struct{}{}:
	default:
	}
}

func (a *app) refreshLoop() {
	for range a.refreshReq {
		a.mu.Lock()
		p := a.params
		a.mu.Unlock()
		v := a.computeView(p)
		a.mu.Lock()
		a.pendingView = v
		a.mu.Unlock()
		w.PostMessage(a.hwnd, msgView, 0, 0)
	}
}

func (a *app) computeView(p viewParams) *view {
	a.core.Prune()
	v := &view{params: p}
	rep, err := monitor.BuildReport(a.store, "", "", nil)
	if err != nil {
		v.err = err
		return v
	}
	sites, _ := a.store.Sites("")
	v.banner = InternetBanner(rep, sites)
	raw, _ := a.store.LatestSpeedtest()
	v.speed = SpeedText(speedtest.Parse(raw))
	v.siteRows, v.siteURLs = SiteRows(rep, sites, monitor.KindUser)
	v.refRows, v.refURLs = SiteRows(rep, sites, monitor.KindReference)
	v.incidents = IncidentRows(rep)

	// recent checks: one page of the checks and gaps matching the filters, newest first
	v.recentURLs = AddressChoices(a.store)
	if p.recentErr == "" {
		q, win, err := p.recent.Query(time.Time{})
		if err != nil {
			v.recentText = err.Error()
		} else {
			entries, total, err := a.store.Recent(q, p.recentPer, p.recentPage*p.recentPer)
			if err == nil && len(entries) == 0 && total > 0 { // past the end (fewer rows now): the last page
				last, _, _, _ := Page(total, p.recentPage, p.recentPer)
				v.params.recentPage = last
				entries, total, err = a.store.Recent(q, p.recentPer, last*p.recentPer)
			}
			if err != nil {
				v.recentText = err.Error()
			} else {
				v.recentTotal, v.recent = total, RecentRows(entries)
				v.recentDescribe = p.recent.Describe(win)
				v.recentText = fmt.Sprintf("%s: %s row(s), newest first. CSV: every row, for spreadsheets and programs. PDF: the newest %s.",
					v.recentDescribe, Thousands(total), Thousands(checksPDFLimit))
			}
			v.recentErrs, _ = a.store.ErrorTexts(monitor.Query{Since: q.Since, Until: q.Until, URL: q.URL})
		}
	}

	if p.reports && p.periodErr == "" {
		avail, err := monitor.BuildAvailability(a.store, p.period, p.since, p.until, nil, time.Time{})
		if err != nil {
			v.kpi = err.Error()
			return v
		}
		v.kpi = WindowText(avail.Window) + "\r\n" + ReportSummary(avail)
		v.reportRows, v.categories = ReportRows(avail)
		if p.detailCat != "" {
			d, err := monitor.BuildDetails(a.store, p.detailCat, p.period, p.since, p.until, p.detailPer, p.detailPage*p.detailPer, p.result, time.Time{})
			if err == nil && d.RowCount() == 0 && d.Total > 0 { // past the end (fewer rows now): last page
				last, _, _, _ := Page(d.Total, p.detailPage, p.detailPer)
				d, err = monitor.BuildDetails(a.store, p.detailCat, p.period, p.since, p.until, p.detailPer, last*p.detailPer, p.result, time.Time{})
			}
			if err != nil {
				v.detailErr = err.Error()
			} else {
				v.params.detailPage = d.Offset / p.detailPer
				v.details, v.detailRows = d, DetailRows(d)
			}
		}
	}
	return v
}

// applyView shows a finished view (window thread).
func (a *app) applyView() {
	a.mu.Lock()
	v := a.pendingView
	a.pendingView = nil
	current := a.params
	a.mu.Unlock()
	if v == nil {
		return
	}
	if v.err != nil {
		log.Printf("imon: report: %v", v.err)
		return
	}
	a.updateTray(v)
	a.bannerTone = v.banner.Tone
	w.SetWindowText(a.banner, "  "+v.banner.Title)
	w.SetWindowText(a.detail, v.banner.Detail)
	w.InvalidateRect(a.banner, true)
	if !a.speedRunning {
		w.SetWindowText(a.speedText, v.speed)
	}
	a.siteURLs, a.refURLs = v.siteURLs, v.refURLs
	a.siteTable.setAll(v.siteRows)
	a.refTable.setAll(v.refRows)
	if len(v.siteRows) == 0 {
		w.SetWindowText(a.siteHint, "Type the address of a website above and click \"Add website\" to start monitoring it.")
	} else {
		w.SetWindowText(a.siteHint, "Select a website first, then click one of the buttons.")
	}
	if n := len(v.refURLs); n < monitor.MinReferenceSites {
		w.SetWindowText(a.refWarn, fmt.Sprintf("Only %d reference site(s): keep at least %d so one site going down "+
			"is not mistaken for an internet outage.", n, monitor.MinReferenceSites))
	} else {
		w.SetWindowText(a.refWarn, "")
	}
	a.incidentTable.setAll(v.incidents)
	ongoing := 0
	for _, r := range v.incidents {
		if r[5].Text == "ongoing" {
			ongoing++
		}
	}
	w.SetWindowText(a.incidentLabel, fmt.Sprintf("%s incident(s) of your websites (%d ongoing), newest first. "+
		"An incident ends at the next successful check.", Thousands(len(v.incidents)), ongoing))
	a.mu.Lock()
	exporting := a.exporting
	a.mu.Unlock()
	w.EnableWindow(a.recentCSV, !exporting)
	a.recentURLs = a.setChoices(a.recentURL, "All addresses", a.recentURLs, v.recentURLs)
	if current.recentErr != "" {
		w.SetWindowText(a.recentLabel, current.recentErr)
	} else if v.params.recent == current.recent && v.params.recentPer == current.recentPer {
		a.recentErrs = a.setChoices(a.recentError, "All errors", a.recentErrs, v.recentErrs)
		w.SetWindowText(a.recentLabel, v.recentText)
		a.recentPager.page = v.params.recentPage
		a.recentPager.setTotal(v.recentTotal)
		a.recentTable.setRows(v.recent)
	}

	if current.periodErr != "" {
		w.SetWindowText(a.kpi, current.periodErr)
		return
	}
	if !v.params.reports || v.params.period != current.period || v.params.since != current.since || v.params.until != current.until {
		return // the reports part is out of date (another view is on its way)
	}
	w.SetWindowText(a.kpi, v.kpi)
	a.categories = v.categories
	a.reportTable.setAll(v.reportRows)
	if v.params.detailCat == "" || v.params.detailCat != current.detailCat || v.params.result != current.result ||
		v.params.detailPer != current.detailPer {
		return
	}
	if v.detailErr != "" {
		w.SetWindowText(a.detailLabel, v.detailErr)
		w.SetWindowText(a.detailShares, "")
		a.detailTable.setRows(nil)
		a.detailPager.setTotal(0)
		return
	}
	d := v.details
	if a.shownDetailCat != d.Category { // another category: new columns and result choices
		a.shownDetailCat = d.Category
		a.detailResult.setChoices(DetailResults(d.IsInternet()), d.Result) // the filter kept from the previous category
		a.detailTable.setColumns(a, DetailColumns(d))
		for _, h := range []uintptr{a.exportCSV, a.exportPDF, a.detailEmail, a.detailSchedule} {
			w.EnableWindow(h, true)
		}
		a.detailResult.enable(true)
	} else if a.detailResult.value() != d.Result {
		a.detailResult.setValue(d.Result)
	}
	w.SetWindowText(a.detailLabel, DetailsLabel(d))
	w.SetWindowText(a.detailShares, DetailsShares(d))
	a.detailPager.page = v.params.detailPage
	a.detailPager.setTotal(d.Total)
	a.detailTable.setRows(v.detailRows)
}

// refreshAll recomputes everything in the background.
func (a *app) refreshAll() { a.requestRefresh() }

// updateParams records the user's selection and asks for a new view.
func (a *app) updateParams(change func(p *viewParams)) {
	a.mu.Lock()
	change(&a.params)
	a.mu.Unlock()
	a.requestRefresh()
}

// setChoices fills a filter list with "All ..." and values, keeping the
// value chosen (it stays in the list even when no row has it any more); it
// returns the values after "All".
func (a *app) setChoices(combo uintptr, all string, old, values []string) []string {
	i := int(int32(w.SendMessage(combo, w.CB_GETCURSEL, 0, 0)))
	keep := ""
	if i > 0 && i <= len(old) {
		keep = old[i-1]
	}
	if keep != "" && !slices.Contains(values, keep) {
		values = append(values, keep)
	}
	if slices.Equal(old, values) {
		return old
	}
	w.SendMessage(combo, w.CB_RESETCONTENT, 0, 0)
	a.comboAdd(combo, all)
	sel := 0
	for j, v := range values {
		a.comboAdd(combo, v)
		if v == keep {
			sel = j + 1
		}
	}
	w.SendMessage(combo, w.CB_SETCURSEL, uintptr(sel), 0)
	return values
}

// recentFilter reads the filters of the recent checks.
func (a *app) recentFilter() RecentFilter {
	f := RecentFilter{Period: a.recentPeriod.selection()}
	if i := int(int32(w.SendMessage(a.recentURL, w.CB_GETCURSEL, 0, 0))); i > 0 && i <= len(a.recentURLs) {
		f.URL = a.recentURLs[i-1]
	}
	f.Result = a.recentResult.value()
	if i := int(int32(w.SendMessage(a.recentError, w.CB_GETCURSEL, 0, 0))); i > 0 && i <= len(a.recentErrs) {
		f.Error = a.recentErrs[i-1]
	}
	return f
}

// refreshRecent is called when a filter of the recent checks changes.
func (a *app) refreshRecent() {
	f := a.recentFilter()
	_, _, err := f.Query(time.Time{})
	a.updateParams(func(p *viewParams) {
		if err != nil {
			p.recentErr = err.Error()
			return
		}
		if p.recent != f {
			p.recentPage = 0 // other filters start on the first page
		}
		p.recent, p.recentErr = f, ""
	})
	if err != nil {
		w.SetWindowText(a.recentLabel, err.Error())
	}
}

// resetRecentFilters shows every check and gap again.
func (a *app) resetRecentFilters() {
	a.recentPeriod.setKey(PeriodAll)
	for _, c := range []uintptr{a.recentURL, a.recentError} {
		w.SendMessage(c, w.CB_SETCURSEL, 0, 0)
	}
	a.recentResult.setValue("")
	a.refreshRecent()
}

// refreshReports is called when the period changes or the Reports tab opens.
func (a *app) refreshReports() {
	period, since, until, err := a.reportPeriod.selection().Resolve()
	reports := a.page == pageReports
	a.updateParams(func(p *viewParams) {
		if err != nil {
			p.periodErr = err.Error()
			return
		}
		if p.period != period || p.since != since || p.until != until {
			p.detailPage = 0 // a new window starts on the first page
		}
		p.period, p.since, p.until, p.periodErr, p.reports = period, since, until, "", reports
	})
}

func (a *app) reportSelectionChanged() {
	i := a.reportTable.selectedIndex()
	if i < 0 || i >= len(a.categories) {
		return
	}
	cat := a.categories[i]
	a.mu.Lock()
	same := a.params.detailCat == cat.Key
	a.mu.Unlock()
	if same {
		return
	}
	w.SetWindowText(a.detailLabel, "Loading the checks of "+cat.Key+"...")
	a.updateParams(func(p *viewParams) {
		// keep the result filter (OK <-> UP, FAIL <-> DOWN for the internet)
		p.detailCat, p.detailKind, p.result, p.detailPage = cat.Key, cat.Kind, MapResultFilter(p.result, cat.Kind), 0
	})
}

// resultChanged is called when the result filter of the details list changes.
func (a *app) resultChanged() {
	result := a.detailResult.value()
	a.updateParams(func(p *viewParams) { p.result, p.detailPage = result, 0 })
}

// speedResult is read on the window thread after msgSpeedDone.
var speedResult struct {
	sync.Mutex
	r *speedtest.Result
}

// --- sites -------------------------------------------------------------------------------------

func (a *app) addSite(kind string) {
	edit := a.siteEdit
	if kind == monitor.KindReference {
		edit = a.refEdit
	}
	text := strings.TrimSpace(w.GetWindowText(edit))
	if text == "" {
		w.SetFocus(edit)
		return
	}
	if !strings.Contains(text, "://") { // "example.com" -> "https://example.com"
		text = "https://" + text
	}
	added, err := a.store.AddSite(text, kind)
	if err != nil {
		a.errorBox(fmt.Sprintf("%s\n\n%s", text, err))
		return
	}
	if !added {
		a.errorBox(text + " is already monitored.")
		return
	}
	w.SetWindowText(edit, "")
	a.setStatus("Added " + text + " - checking it now...")
	a.refreshAll()
	a.runCheck([]string{text}, true)
}

func (a *app) selectedURL(kind string) (string, bool) {
	t, urls := a.siteTable, a.siteURLs
	if kind == monitor.KindReference {
		t, urls = a.refTable, a.refURLs
	}
	i := t.selectedIndex()
	if i < 0 || i >= len(urls) {
		a.errorBox("Select a site in the list first.")
		return "", false
	}
	return urls[i], true
}

func (a *app) changeSelected(kind string) {
	old, ok := a.selectedURL(kind)
	if !ok {
		return
	}
	nu, ok := a.promptURL("Change address", "New address for "+old+":", old)
	if !ok || nu == old {
		return
	}
	if !strings.Contains(nu, "://") {
		nu = "https://" + nu
	}
	if _, err := a.store.ReplaceSite(old, nu); err != nil {
		a.errorBox(fmt.Sprintf("%s\n\n%s", nu, err))
		return
	}
	a.setStatus(fmt.Sprintf("Replaced %s with %s - checking it now...", old, nu))
	a.refreshAll()
	a.runCheck([]string{nu}, true)
}

func (a *app) removeSelected(kind string) {
	u, ok := a.selectedURL(kind)
	if !ok {
		return
	}
	if kind == monitor.KindReference && len(a.refURLs) <= 1 {
		a.errorBox("This is the last reference site. Add a replacement first, then remove this one.")
		return
	}
	n, _ := a.store.Count(monitor.Query{URL: u})
	intro := "Stop monitoring " + u + "?"
	buttons := []*formButton{{text: "Remove", primary: true, width: 110}, {text: "Cancel"}}
	if n > 0 {
		intro += fmt.Sprintf("\n\nIt has %s recorded check(s). Delete them too, or keep them for the reports "+
			"(you can delete them later with File > Delete history of removed sites).", Thousands(n))
		buttons = []*formButton{{text: "Remove and delete its history", width: 210}, {text: "Remove, keep history", primary: true, width: 160},
			{text: "Cancel"}}
	}
	f := &form{title: "Remove " + kindName(kind), intro: intro, width: 600, buttons: buttons}
	pressed := a.runForm(f)
	if pressed < 0 || pressed == len(buttons)-1 {
		return
	}
	if _, err := a.store.RemoveSite(u); err != nil {
		a.errorBox(err.Error())
		return
	}
	if n > 0 && pressed == 0 {
		a.deleteHistory([]string{u}, "the history of "+u)
	} else {
		a.setStatus("Removed " + u)
	}
	a.refreshAll()
}

func kindName(kind string) string {
	if kind == monitor.KindReference {
		return "reference site"
	}
	return "website"
}

// --- checks ------------------------------------------------------------------------------------

// runCheck checks urls (plus the reference sites) in the background;
// urls == nil with withReference == false checks every site.
func (a *app) runCheck(urls []string, withReference bool) {
	if !a.core.RunCheck(urls, withReference) {
		a.setStatus("A check is already running...")
	}
}

func (a *app) checkSelected(kind string) {
	if u, ok := a.selectedURL(kind); ok {
		a.setStatus("Checking " + u + "...")
		a.runCheck([]string{u}, true)
	}
}

func (a *app) checkReferences() {
	a.setStatus("Checking the reference sites...")
	a.runCheck([]string{}, true)
}

func (a *app) checkAll() {
	a.setStatus("Checking all sites...")
	a.runCheck(nil, false)
}

// --- speed test --------------------------------------------------------------------------------

func (a *app) speedTest() {
	if a.speedRunning {
		return
	}
	a.speedRunning = true
	w.EnableWindow(a.btnSpeed, false)
	w.SetWindowText(a.btnSpeed, "Testing speed...")
	w.SetWindowText(a.speedText, "Internet speed: measuring download, upload and ping (up to about 30 seconds)...")
	a.core.SpeedTest(func(r *speedtest.Result) {
		speedResult.Lock()
		speedResult.r = r
		speedResult.Unlock()
		w.PostMessage(a.hwnd, msgSpeedDone, 0, 0)
	})
}

func (a *app) speedDone() {
	speedResult.Lock()
	r := speedResult.r
	speedResult.Unlock()
	a.speedRunning = false
	w.EnableWindow(a.btnSpeed, true)
	w.SetWindowText(a.btnSpeed, "Test internet speed")
	if r == nil {
		a.setStatus("A speed test is already running.")
		return
	}
	w.SetWindowText(a.speedText, SpeedText(r))
}

// --- settings ----------------------------------------------------------------------------------

// --- exports -----------------------------------------------------------------------------------

func fileSlug(category string) string {
	if category == "internet" {
		return "internet"
	}
	if u, err := url.Parse(category); err == nil && u.Host != "" {
		category = u.Host
	}
	return strings.Map(func(r rune) rune {
		if r == '.' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, category)
}

func (a *app) exportDetails(kind string) {
	a.mu.Lock()
	p := a.params
	a.mu.Unlock()
	if p.detailCat == "" {
		return
	}
	d, err := monitor.BuildDetails(a.store, p.detailCat, p.period, p.since, p.until, 0, 0, p.result, time.Time{})
	if err != nil {
		a.errorBox(err.Error())
		return
	}
	name := "imon-" + fileSlug(d.Category) + "-" + fileSlug(d.Window.Period)
	if d.Result != "" {
		name += "-" + d.Result
	}
	var data []byte
	var path string
	if kind == "csv" {
		path = w.SaveFileDialog(a.hwnd, "Save the checks as CSV", name+".csv", "CSV files (*.csv)|*.csv|All files|*.*", "csv")
		data = []byte(monitor.DetailsCSV(d))
	} else {
		path = w.SaveFileDialog(a.hwnd, "Save the checks as PDF", name+".pdf", "PDF files (*.pdf)|*.pdf|All files|*.*", "pdf")
		data = pdf.RenderDetails(d)
	}
	a.save(path, data)
}

func (a *app) exportReportPDF() {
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
	path := w.SaveFileDialog(a.hwnd, "Save the report as PDF", "imon-report-"+fileSlug(avail.Window.Period)+".pdf",
		"PDF files (*.pdf)|*.pdf|All files|*.*", "pdf")
	a.save(path, pdf.RenderAvailability(avail))
}

func (a *app) save(path string, data []byte) {
	if path == "" {
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		a.errorBox("The file could not be saved:\n\n" + err.Error())
		return
	}
	a.setStatus("Saved " + path)
}
