//go:build windows

package gui

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	"github.com/kehsiaocuba-ux/imon/internal/version"
	// the window shows what package view computes (rows, banners, texts)
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

const (
	mainClass = "imonMainWindow"
	pageClass = "imonPage"
	appTitle  = "imon - Internet & website monitor"
)

// Control and menu IDs (the pagers get theirs from a.handle).
const (
	idBanner = 100 + iota
	idDetail
	idSpeedText
	idCheckAll
	idSpeedTest
	idIntervalLabel
	idInterval
	idIntervalSpin
	idIntervalUnit
	idTab
	idStatus

	idSiteEdit
	idSiteAdd
	idSiteTable
	idSiteCheck
	idSiteChange
	idSiteRemove
	idSiteClear
	idSiteHint

	idRefInfo
	idRefEdit
	idRefAdd
	idRefTable
	idRefCheck
	idRefChange
	idRefRemove
	idRefClear
	idRefWarn

	idKPI
	idReportTable
	idDetailLabel
	idDetailShares
	idResult
	idDetailTable
	idExportCSV
	idDetailEmail
	idExportPDF
	idExportReport
	idReportCSV
	idReportEmail

	idIncidentLabel
	idIncidentCSV
	idIncidentEmail
	idIncidentPDF
	idIncidentTable
	idRecentLabel
	idRecentURLLabel
	idRecentURL
	idRecentResultLabel
	idRecentResult
	idRecentErrorLabel
	idRecentError
	idRecentReset
	idRecentCSV
	idRecentEmail
	idRecentPDF
	idRecentTable

	idMenuEmail
	idMenuRemoved
	idMenuSchedules
	idMenuKeepHistory
	idMenuGuidePDF
	idMenuVideo
	idMenuOneCore
	idMenuStartup
	idMenuNotifications
	idMenuHide
	idMenuOpenData
	idMenuExit
	idMenuWebsite
	idMenuAbout
	idMenuHelp

	firstDynamicID = 1000
)

// Private messages posted by background work to the window.
const (
	msgRefresh   = w.WM_APP + 1 + iota // new results: redraw everything
	msgStatus                          // show a.pendingStatus
	msgSpeedDone                       // a speed test finished
	msgView                            // a new view is ready (applyView)
	msgLoaded                          // the history is loaded (or failed: a.loadErr)
	msgError                           // show a.pendingError in a message box
	msgInterval                        // the user left "Check every": save it (applyInterval)
)

const (
	pageWebsites = iota
	pageReference
	pageReports
	pageIncidents
	pageRecent
)

var tabTitles = []string{"Your websites", "Reference sites", "Reports", "Incidents", "Recent checks"}

// app is the single main window and everything it shows.
type app struct {
	inst, hwnd uintptr
	ready      bool // all controls exist (WM_SIZE can arrive earlier)
	dpi        int
	font       uintptr
	fontBold   uintptr
	fontBanner uintptr
	brushes    map[Tone]uintptr
	white      uintptr
	tables     []*table
	handlers   map[int]func(code uint32)
	nextID     int

	// header
	banner, detail, speedText, btnCheckAll, btnSpeed, intervalLabel uintptr
	interval, intervalSpin, intervalUnit                            uintptr // "Check every": number and unit
	settingInterval                                                 bool
	bannerTone                                                      Tone
	tab, status, optionsMenu                                        uintptr
	pages                                                           [5]uintptr
	page                                                            int
	pickers                                                         []*periodPicker

	// pages
	siteEdit, siteAdd, siteCheck, siteChange, siteRemove, siteClear, siteHint    uintptr
	refInfo, refEdit, refAdd, refCheck, refChange, refRemove, refClear, refWarn  uintptr
	reportPeriod, recentPeriod                                                   *periodPicker
	kpi, detailLabel, resultLabel, exportCSV, exportPDF, exportReport, reportCSV uintptr
	detailShares                                                                 uintptr // the shares of UP / DOWN / INCONCLUSIVE checks of the list
	reportEmail, incidentLabel, incidentCSV, incidentPDF                         uintptr
	recentLabel, recentCSV, recentPDF                                            uintptr
	recentURLLabel, recentURL, recentResultLabel                                 uintptr    // the filters of the recent checks
	recentResult, detailResult                                                   *checkDrop // the Result filters: tick one or more results
	drops                                                                        []*checkDrop
	recentErrorLabel, recentError, recentReset                                   uintptr
	recentURLs, recentErrs                                                       []string // the choices of those lists (after "All")
	detailEmail, incidentEmail, recentEmail                                      uintptr
	siteEvery, reportSchedule, detailSchedule, incidentSchedule, recentSchedule  uintptr
	siteTable, refTable, reportTable, incidentTable                              *pagedTable
	recentTable, detailTable                                                     *table // paged by the worker
	recentPager, detailPager                                                     *pager

	// data
	dataDir        string
	core           *service.Core // settings, monitoring, checks, email (shared with the Chromebook app)
	store          *monitor.Store
	loaded         bool // the history is loaded and monitoring runs
	background     bool // started with Windows: no window until the user opens it
	tray           trayState
	loadErr        error
	siteURLs       []string
	refURLs        []string
	categories     []ReportCategory
	shownDetailCat string
	refreshReq     chan struct{}
	help           helpWindow // Help > General
	stopReason     string     // why imon stops (monitor.Stop...), recorded for the time it does not run

	mu            sync.Mutex // guards the fields below
	params        viewParams
	pendingView   *view
	pendingStatus string
	pendingError  string
	exporting     bool // "Save all as CSV" of the recent checks is running
	speedRunning  bool
}

var theApp *app

// Run starts the desktop application and returns when its window is closed.
// It must be called from the main goroutine.
func Run() int {
	runtime.LockOSThread()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("imon: crash: %v\n%s", r, debug.Stack())
			w.MessageBox(0, fmt.Sprintf("imon stopped because of an unexpected error:\n\n%v", r), "imon", w.MB_ICONERROR)
		}
	}()

	background, quit, uninstall := false, false, uintptr(0)
	for _, arg := range os.Args[1:] {
		switch strings.TrimLeft(arg, "-/") {
		case "background": // started with Windows: only the icon in the notification area
			background = true
		case "quit": // the installer or uninstaller stops a running imon
			quit = true
		case "uninstall": // --quit --uninstall: the uninstaller
			uninstall = 1
		}
	}
	// One window only: opening imon again brings the running window to the front.
	if _, existed := w.CreateMutex(`Local\imon-desktop-app`); existed || quit {
		if h := w.FindWindow(mainClass); h != 0 {
			switch {
			case quit:
				w.PostMessage(h, msgQuitApp, uninstall, 0)
				for i := 0; i < 50 && w.FindWindow(mainClass) != 0; i++ {
					time.Sleep(100 * time.Millisecond) // let it save and close
				}
			case !background:
				w.AllowSetForegroundWindow()
				w.PostMessage(h, msgShowMain, 0, 0)
			}
		}
		return 0
	}

	a := &app{inst: w.GetModuleHandle(), dataDir: monitor.DefaultDataDir(), refreshReq: make(chan struct{}, 1),
		handlers: map[int]func(uint32){}, nextID: firstDynamicID, background: background}
	a.params = viewParams{period: monitor.DefaultPeriod, recentPer: PageSizes[0], detailPer: PageSizes[0],
		recent: RecentFilter{Period: PeriodSelection{Key: PeriodAll}}}
	theApp = a
	monitor.PeriodLocation = time.Local
	a.core = service.New(a.dataDir) // reads the settings; one processor core, lower priority

	// The window opens at once; the history loads in the background.
	w.InitCommonControls()
	a.createWindow()
	a.initTray()
	go func() {
		err := a.openData()
		a.mu.Lock()
		a.loadErr = err
		a.mu.Unlock()
		w.PostMessage(a.hwnd, msgLoaded, 0, 0)
	}()
	defer func() {
		if a.store != nil {
			a.core.Shutdown(a.stopReason)
		}
	}()

	var msg w.MSG
	for w.GetMessage(&msg) {
		if openDrop != nil && w.IsDialogMessage(openDrop.popup, &msg) { // a list of check boxes: Tab, Space, Escape
			continue
		}
		if w.IsDialogMessage(a.hwnd, &msg) { // Tab / Enter / arrow keys between controls
			continue
		}
		if a.help.hwnd != 0 && w.IsDialogMessage(a.help.hwnd, &msg) { // the guide: Tab, Escape
			continue
		}
		w.TranslateMessage(&msg)
		w.DispatchMessage(&msg)
	}
	return 0
}

func (a *app) openData() error {
	if err := a.core.Open(false); err != nil {
		return err
	}
	a.store = a.core.Store
	return nil
}

// startMonitor checks every site now and then at the configured interval.
func (a *app) startMonitor() {
	a.core.OnStatus = a.postStatus
	a.core.OnAlert = a.queueAlert
	a.core.OnResults = func() { w.PostMessage(a.hwnd, msgRefresh, 0, 0) }
	if err := a.core.StartMonitor(); err != nil {
		log.Printf("imon: %v", err)
	}
}

// px scales a length given at 100 % (96 DPI) to the screen.
func (a *app) px(v int) int32 { return int32(v * a.dpi / 96) }

func (a *app) toneColor(t Tone) uint32 {
	switch t {
	case ToneGood:
		return w.RGB(0x0a, 0x7d, 0x28)
	case ToneBad:
		return w.RGB(0xb0, 0x00, 0x20)
	case ToneWarn:
		return w.RGB(0xa0, 0x5a, 0x00)
	case ToneMuted:
		return w.RGB(0x70, 0x70, 0x70)
	}
	return w.GetSysColor(w.COLOR_WINDOWTEXT)
}

var bannerBackground = map[Tone]uint32{
	ToneGood:  w.RGB(0xe3, 0xf6, 0xe8),
	ToneBad:   w.RGB(0xfd, 0xe8, 0xea),
	ToneWarn:  w.RGB(0xff, 0xf3, 0xe0),
	ToneMuted: w.RGB(0xee, 0xf0, 0xf3),
	ToneNone:  w.RGB(0xee, 0xf0, 0xf3),
}

// handle registers a command handler and returns the control ID to use.
func (a *app) handle(fn func(code uint32)) int {
	id := a.nextID
	a.nextID++
	a.handlers[id] = fn
	return id
}

// --- window creation -----------------------------------------------------------------

func (a *app) createWindow() {
	a.dpi = w.SystemDPI()
	a.font = w.CreateFont(-a.px(12), 400, "Segoe UI")
	a.fontBold = w.CreateFont(-a.px(12), 600, "Segoe UI")
	a.fontBanner = w.CreateFont(-a.px(22), 600, "Segoe UI")
	a.brushes = map[Tone]uintptr{}
	for tone, c := range bannerBackground {
		a.brushes[tone] = w.CreateSolidBrush(c)
	}
	a.white = w.GetSysColorBrush(w.COLOR_WINDOW)

	icon := w.LoadIcon(a.inst, 1, int(a.px(32)))
	iconSmall := w.LoadIcon(a.inst, 1, int(a.px(16)))
	w.RegisterClassEx(&w.WNDCLASSEXW{LpfnWndProc: w.NewCallback(mainProc), HInstance: a.inst, HIcon: icon, HIconSm: iconSmall,
		HCursor: w.LoadCursor(w.IDC_ARROW), HbrBackground: w.COLOR_BTNFACE + 1, LpszClassName: w.Str(mainClass)})
	w.RegisterClassEx(&w.WNDCLASSEXW{LpfnWndProc: w.NewCallback(pageProc), HInstance: a.inst,
		HCursor: w.LoadCursor(w.IDC_ARROW), HbrBackground: w.COLOR_WINDOW + 1, LpszClassName: w.Str(pageClass)})
	registerDialogClass(a)
	registerHelpClass(a)

	width, height := a.px(1100), a.px(760)
	sw, sh := w.GetSystemMetrics(w.SM_CXSCREEN), w.GetSystemMetrics(w.SM_CYSCREEN)
	if width > sw {
		width = sw
	}
	if height > sh-a.px(40) {
		height = sh - a.px(40)
	}
	a.hwnd = w.CreateWindowEx(w.WS_EX_CONTROLPARENT, mainClass, appTitle, w.WS_OVERLAPPEDWINDOW|w.WS_CLIPCHILDREN,
		(sw-width)/2, (sh-height)/2, width, height, 0, 0, a.inst)
	a.createMenu()

	// header
	a.banner = a.label(a.hwnd, idBanner, "", w.SS_CENTERIMAGE|w.SS_NOPREFIX)
	w.SendMessage(a.banner, w.WM_SETFONT, a.fontBanner, 1)
	a.detail = a.label(a.hwnd, idDetail, "", w.SS_NOPREFIX|w.SS_ENDELLIPSIS)
	a.speedText = a.label(a.hwnd, idSpeedText, "", w.SS_NOPREFIX|w.SS_ENDELLIPSIS)
	a.btnCheckAll = a.button(a.hwnd, idCheckAll, "Check all now")
	a.btnSpeed = a.button(a.hwnd, idSpeedTest, "Test internet speed")
	a.intervalLabel = a.label(a.hwnd, idIntervalLabel, "Check the internet every:", w.SS_RIGHT)
	a.interval = a.control(a.hwnd, "EDIT", "", idInterval, w.WS_TABSTOP|w.ES_NUMBER, w.WS_EX_CLIENTEDGE)
	a.intervalSpin = a.control(a.hwnd, "msctls_updown32", "", idIntervalSpin, w.UDS_SETBUDDYINT|w.UDS_ALIGNRIGHT|w.UDS_ARROWKEYS|w.UDS_NOTHOUSANDS, 0)
	w.SendMessage(a.intervalSpin, w.UDM_SETBUDDY, a.interval, 0)
	a.intervalUnit = a.combo(a.hwnd, idIntervalUnit)
	for _, u := range IntervalUnits {
		a.comboAdd(a.intervalUnit, u.Name)
	}
	a.showInterval(a.core.Settings().IntervalSeconds)

	a.tab = w.CreateWindowEx(0, "SysTabControl32", "", w.WS_CHILD|w.WS_VISIBLE|w.WS_CLIPSIBLINGS|w.WS_TABSTOP,
		0, 0, 100, 100, a.hwnd, idTab, a.inst)
	w.SendMessage(a.tab, w.WM_SETFONT, a.font, 1)
	for i, title := range tabTitles {
		item := w.TCITEMW{Mask: w.TCIF_TEXT, PszText: w.Str(title)}
		w.SendMessage(a.tab, w.TCM_INSERTITEMW, uintptr(i), uintptr(unsafe.Pointer(&item)))
	}
	for i := range a.pages {
		style := uint32(w.WS_CHILD | w.WS_CLIPCHILDREN)
		if i == 0 {
			style |= w.WS_VISIBLE
		}
		a.pages[i] = w.CreateWindowEx(w.WS_EX_CONTROLPARENT, pageClass, "", style, 0, 0, 100, 100, a.hwnd, 0, a.inst)
	}
	a.status = w.CreateWindowEx(0, "msctls_statusbar32", "", w.WS_CHILD|w.WS_VISIBLE|w.SBARS_SIZEGRIP, 0, 0, 0, 0, a.hwnd, idStatus, a.inst)
	w.SendMessage(a.status, w.WM_SETFONT, a.font, 1)

	// "Your websites"
	p := a.pages[pageWebsites]
	a.siteEdit = a.edit(p, idSiteEdit, "https://www.example.com")
	a.siteAdd = a.button(p, idSiteAdd, "Add website")
	a.siteTable = a.newPagedTable(p, idSiteTable, WebsiteColumns)
	a.siteCheck = a.button(p, idSiteCheck, "Check now")
	a.siteChange = a.button(p, idSiteChange, "Change address...")
	a.siteEvery = a.button(p, a.handle(func(uint32) { a.siteEveryDialog() }), "Check every...")
	a.siteClear = a.button(p, idSiteClear, "Clear history...")
	a.siteRemove = a.button(p, idSiteRemove, "Remove...")
	a.siteHint = a.label(p, idSiteHint, "", w.SS_NOPREFIX|w.SS_ENDELLIPSIS)

	// "Reference sites"
	p = a.pages[pageReference]
	a.refInfo = a.label(p, idRefInfo, "Reference sites are highly available sites used to tell whether your internet connection works. "+
		"The internet counts as UP when at least one of them answers; while it is DOWN, failed checks of your websites are "+
		"recorded as inconclusive instead of downtime.", w.SS_NOPREFIX)
	a.refEdit = a.edit(p, idRefEdit, "https://www.example.com (a highly available site)")
	a.refAdd = a.button(p, idRefAdd, "Add reference site")
	a.refTable = a.newPagedTable(p, idRefTable, ReferenceColumns)
	a.refCheck = a.button(p, idRefCheck, "Check reference sites now")
	a.refChange = a.button(p, idRefChange, "Change address...")
	a.refClear = a.button(p, idRefClear, "Clear history...")
	a.refRemove = a.button(p, idRefRemove, "Remove...")
	a.refWarn = a.label(p, idRefWarn, "", w.SS_NOPREFIX)

	// "Reports"
	p = a.pages[pageReports]
	a.reportPeriod = a.newPeriodPicker(p, monitor.DefaultPeriod, a.refreshReports)
	a.reportEmail = a.button(p, idReportEmail, "Email report...")
	a.reportCSV = a.button(p, idReportCSV, "Save CSV...")
	a.exportReport = a.button(p, idExportReport, "Save PDF...")
	a.reportSchedule = a.button(p, a.handle(func(uint32) { a.scheduleReport() }), "Schedule...")
	a.kpi = a.label(p, idKPI, "", w.SS_NOPREFIX)
	a.reportTable = a.newPagedTable(p, idReportTable, ReportColumns)
	a.detailLabel = a.label(p, idDetailLabel, "Select a row above to see every check of it.", w.SS_NOPREFIX|w.SS_ENDELLIPSIS)
	w.SendMessage(a.detailLabel, w.WM_SETFONT, a.fontBold, 1)
	a.detailShares = a.label(p, idDetailShares, "", w.SS_NOPREFIX|w.SS_ENDELLIPSIS)
	a.resultLabel = a.label(p, idResult, "Result:", 0)
	a.detailResult = a.newCheckDrop(p, "All checks", a.resultChanged)
	a.detailEmail = a.button(p, idDetailEmail, "Email...")
	a.detailSchedule = a.button(p, a.handle(func(uint32) { a.scheduleDetails() }), "Schedule...")
	a.exportCSV = a.button(p, idExportCSV, "Save as CSV...")
	a.exportPDF = a.button(p, idExportPDF, "Save as PDF...")
	a.detailTable = a.newTable(p, idDetailTable, []Column{{Title: "Time", Width: 140}, {Title: "Result", Width: 100}})
	a.detailPager = a.newPager(p, func() {
		page, per := a.detailPager.page, a.detailPager.per
		a.updateParams(func(pr *viewParams) { pr.detailPage, pr.detailPer = page, per })
	})
	for _, h := range []uintptr{a.exportCSV, a.exportPDF, a.detailEmail, a.detailSchedule} {
		w.EnableWindow(h, false)
	}
	a.detailResult.setChoices(RecentResults, "")
	a.detailResult.enable(false)

	p = a.pages[pageIncidents]
	a.incidentLabel = a.label(p, idIncidentLabel, "Outages of your websites, newest first.", w.SS_NOPREFIX|w.SS_ENDELLIPSIS)
	a.incidentEmail = a.button(p, idIncidentEmail, "Email...")
	a.incidentSchedule = a.button(p, a.handle(func(uint32) { a.scheduleIncidents() }), "Schedule...")
	a.incidentCSV = a.button(p, idIncidentCSV, "Save as CSV...")
	a.incidentPDF = a.button(p, idIncidentPDF, "Save as PDF...")
	a.incidentTable = a.newPagedTable(p, idIncidentTable, IncidentColumns)
	p = a.pages[pageRecent]
	a.recentPeriod = a.newPeriodPicker(p, PeriodAll, a.refreshRecent)
	a.recentURLLabel = a.label(p, idRecentURLLabel, "Address:", 0)
	a.recentURL = a.combo(p, idRecentURL)
	a.comboAdd(a.recentURL, "All addresses")
	w.SendMessage(a.recentURL, w.CB_SETCURSEL, 0, 0)
	a.recentResultLabel = a.label(p, idRecentResultLabel, "Result:", 0)
	a.recentResult = a.newCheckDrop(p, AllResults, a.refreshRecent)
	a.recentResult.setChoices(RecentResults, "")
	a.recentErrorLabel = a.label(p, idRecentErrorLabel, "Error:", 0)
	a.recentError = a.combo(p, idRecentError)
	a.comboAdd(a.recentError, "All errors")
	w.SendMessage(a.recentError, w.CB_SETCURSEL, 0, 0)
	a.recentReset = a.button(p, idRecentReset, "Show all")
	a.recentLabel = a.label(p, idRecentLabel, "Every check, newest first.", w.SS_NOPREFIX|w.SS_ENDELLIPSIS)
	a.recentEmail = a.button(p, idRecentEmail, "Email...")
	a.recentSchedule = a.button(p, a.handle(func(uint32) { a.scheduleRecent() }), "Schedule...")
	a.recentCSV = a.button(p, idRecentCSV, "Save as CSV...")
	a.recentPDF = a.button(p, idRecentPDF, "Save as PDF...")
	a.recentTable = a.newTable(p, idRecentTable, RecentColumns)
	a.recentPager = a.newPager(a.pages[pageRecent], func() {
		page, per := a.recentPager.page, a.recentPager.per
		a.updateParams(func(pr *viewParams) { pr.recentPage, pr.recentPer = page, per })
	})

	a.ready = true
	a.layout()
	a.bannerTone = ToneMuted
	w.SetWindowText(a.banner, "  Loading your history...")
	a.setStatus("Loading " + a.dataDir + "...")
	if !a.background {
		w.ShowWindow(a.hwnd, w.SW_SHOWNORMAL)
		w.RedrawAll(a.hwnd) // every control, including those placed before the window was shown
		w.SetFocus(a.siteEdit)
	}
}

func toSystemTime(t time.Time) w.SYSTEMTIME {
	return w.SYSTEMTIME{Year: uint16(t.Year()), Month: uint16(t.Month()), DayOfWeek: uint16(t.Weekday()), Day: uint16(t.Day()),
		Hour: uint16(t.Hour()), Minute: uint16(t.Minute()), Second: uint16(t.Second())}
}

func fromSystemTime(st w.SYSTEMTIME) time.Time {
	return time.Date(int(st.Year), time.Month(st.Month), int(st.Day), int(st.Hour), int(st.Minute), 0, 0, time.Local)
}

func (a *app) createMenu() {
	bar := w.CreateMenu()
	file := w.CreatePopupMenu()
	w.AppendMenu(file, w.MF_STRING, idMenuEmail, "Email settings...")
	w.AppendMenu(file, w.MF_STRING, idMenuSchedules, "Scheduled reports...")
	w.AppendMenu(file, w.MF_STRING, idMenuRemoved, "Delete history of removed sites...")
	w.AppendMenu(file, w.MF_SEPARATOR, 0, "")
	w.AppendMenu(file, w.MF_STRING, idMenuOpenData, "Open data folder")
	w.AppendMenu(file, w.MF_SEPARATOR, 0, "")
	w.AppendMenu(file, w.MF_STRING, idMenuHide, "Close window (imon keeps monitoring)")
	w.AppendMenu(file, w.MF_STRING, idMenuExit, "Exit imon (stop monitoring)")
	w.AppendMenu(bar, w.MF_POPUP, file, "&File")
	a.optionsMenu = w.CreatePopupMenu()
	w.AppendMenu(a.optionsMenu, w.MF_STRING, idMenuStartup, "Start imon when Windows starts (in the notification area)")
	w.CheckMenuItem(a.optionsMenu, idMenuStartup, startsWithWindows())
	w.AppendMenu(a.optionsMenu, w.MF_STRING, idMenuNotifications, "Notify me when the internet or a website goes down")
	w.CheckMenuItem(a.optionsMenu, idMenuNotifications, a.core.Settings().Notifications)
	w.AppendMenu(a.optionsMenu, w.MF_STRING, idMenuKeepHistory, "Keep history... (delete old history automatically)")
	w.AppendMenu(a.optionsMenu, w.MF_STRING, idMenuOneCore, "Use only one processor core (recommended for slow computers)")
	w.CheckMenuItem(a.optionsMenu, idMenuOneCore, a.core.Settings().CPUCores == 1)
	w.AppendMenu(bar, w.MF_POPUP, a.optionsMenu, "&Options")
	help := w.CreatePopupMenu()
	w.AppendMenu(help, w.MF_STRING, idMenuHelp, "General\tF1")
	w.AppendMenu(help, w.MF_STRING, idMenuGuidePDF, "The guide as PDF (with a table of contents)")
	w.AppendMenu(help, w.MF_STRING, idMenuVideo, "Video: the command line examples")
	w.AppendMenu(help, w.MF_SEPARATOR, 0, "")
	w.AppendMenu(help, w.MF_STRING, idMenuWebsite, "imon on GitHub")
	w.AppendMenu(help, w.MF_STRING, idMenuAbout, "About imon")
	w.AppendMenu(bar, w.MF_POPUP, help, "&Help")
	w.SetMenu(a.hwnd, bar)
}

func (a *app) control(parent uintptr, class, text string, id int, style uint32, exStyle uint32) uintptr {
	h := w.CreateWindowEx(exStyle, class, text, w.WS_CHILD|w.WS_VISIBLE|style, 0, 0, 10, 10, parent, uintptr(id), a.inst)
	w.SendMessage(h, w.WM_SETFONT, a.font, 1)
	return h
}

func (a *app) label(parent uintptr, id int, text string, style uint32) uintptr {
	return a.control(parent, "STATIC", text, id, w.SS_LEFT|style, 0)
}

func (a *app) button(parent uintptr, id int, text string) uintptr {
	return a.control(parent, "BUTTON", text, id, w.WS_TABSTOP|w.BS_PUSHBUTTON, 0)
}

func (a *app) edit(parent uintptr, id int, cue string) uintptr {
	h := a.control(parent, "EDIT", "", id, w.WS_TABSTOP|w.ES_AUTOHSCROLL, w.WS_EX_CLIENTEDGE)
	w.SendMessage(h, w.EM_SETCUEBANNER, 1, uintptr(unsafe.Pointer(w.Str(cue))))
	return h
}

func (a *app) combo(parent uintptr, id int) uintptr {
	return a.control(parent, "COMBOBOX", "", id, w.WS_TABSTOP|w.WS_VSCROLL|w.CBS_DROPDOWNLIST, 0)
}

func (a *app) comboAdd(h uintptr, text string) {
	w.SendMessage(h, w.CB_ADDSTRING, 0, uintptr(unsafe.Pointer(w.Str(text))))
}

// --- layout ----------------------------------------------------------------------------

func (a *app) layout() {
	if !a.ready {
		return
	}
	rc := w.GetClientRect(a.hwnd)
	W, H := rc.Right, rc.Bottom
	if W <= 0 || H <= 0 {
		return
	}
	m := a.px(12)
	w.SendMessage(a.status, w.WM_SIZE, 0, 0)
	sr := w.GetWindowRect(a.status)
	statusH := sr.Bottom - sr.Top
	parts := [2]int32{W - a.px(360), -1}
	w.SendMessage(a.status, w.SB_SETPARTS, 2, uintptr(unsafe.Pointer(&parts[0])))

	btnW, btnH := a.px(150), a.px(28)
	w.MoveWindow(a.btnSpeed, W-m-btnW, a.px(10), btnW, btnH)
	w.MoveWindow(a.btnCheckAll, W-m-2*btnW-a.px(8), a.px(10), btnW, btnH)
	w.MoveWindow(a.intervalLabel, W-m-btnW-a.px(164), a.px(50), a.px(160), a.px(20))
	w.MoveWindow(a.interval, W-m-btnW, a.px(46), a.px(62), a.px(24))
	w.SendMessage(a.intervalSpin, w.UDM_SETBUDDY, a.interval, 0) // re-attach after moving the edit box
	w.MoveWindow(a.intervalUnit, W-m-btnW+a.px(66), a.px(46), btnW-a.px(66), a.px(300))
	w.MoveWindow(a.banner, m, a.px(8), W-3*m-2*btnW-a.px(8), a.px(40))
	w.MoveWindow(a.detail, m, a.px(52), W-3*m-btnW-a.px(174), a.px(20))
	w.MoveWindow(a.speedText, m, a.px(74), W-2*m, a.px(20))

	tabY := a.px(100)
	tabH := H - tabY - statusH - a.px(6)
	w.MoveWindow(a.tab, m, tabY, W-2*m, tabH)
	page := w.RECT{Left: 0, Top: 0, Right: W - 2*m, Bottom: tabH}
	w.SendMessage(a.tab, w.TCM_ADJUSTRECT, 0, uintptr(unsafe.Pointer(&page)))
	px, py, pw, ph := m+page.Left, tabY+page.Top, page.Right-page.Left, page.Bottom-page.Top
	for _, p := range a.pages {
		w.MoveWindow(p, px, py, pw, ph)
	}
	a.layoutPages(pw, ph)
}

func (a *app) layoutPages(pw, ph int32) {
	m, gap := a.px(10), a.px(8)
	rowH, btnH := a.px(24), a.px(28)
	addW := a.px(160)

	// Your websites
	w.MoveWindow(a.siteEdit, m, m, pw-2*m-addW-gap, rowH)
	w.MoveWindow(a.siteAdd, pw-m-addW, m-a.px(2), addW, btnH)
	bottom := ph - m - btnH
	top := m + rowH + gap + a.px(2)
	a.siteTable.move(a, m, top, pw-2*m, bottom-gap-top)
	x := m
	for _, b := range []struct {
		h uintptr
		w int32
	}{{a.siteCheck, a.px(100)}, {a.siteChange, a.px(130)}, {a.siteEvery, a.px(115)}, {a.siteClear, a.px(120)}, {a.siteRemove, a.px(100)}} {
		w.MoveWindow(b.h, x, bottom, b.w, btnH)
		x += b.w + gap
	}
	w.MoveWindow(a.siteHint, x+gap, bottom+a.px(6), pw-x-gap-m, a.px(20))

	// Reference sites
	infoH := a.px(36)
	w.MoveWindow(a.refInfo, m, m, pw-2*m, infoH)
	y := m + infoH + gap
	w.MoveWindow(a.refEdit, m, y, pw-2*m-addW-gap, rowH)
	w.MoveWindow(a.refAdd, pw-m-addW, y-a.px(2), addW, btnH)
	y += rowH + gap + a.px(2)
	a.refTable.move(a, m, y, pw-2*m, bottom-gap-y)
	x = m
	for _, b := range []struct {
		h uintptr
		w int32
	}{{a.refCheck, a.px(170)}, {a.refChange, a.px(130)}, {a.refClear, a.px(120)}, {a.refRemove, a.px(100)}} {
		w.MoveWindow(b.h, x, bottom, b.w, btnH)
		x += b.w + gap
	}
	w.MoveWindow(a.refWarn, x+gap, bottom-a.px(2), pw-x-gap-m, btnH+a.px(4))

	// Reports: period row
	a.reportPeriod.layout(a, m, m)
	x = pw - m
	for _, b := range []struct {
		h uintptr
		w int32
	}{{a.reportSchedule, a.px(92)}, {a.exportReport, a.px(92)}, {a.reportCSV, a.px(92)}, {a.reportEmail, a.px(112)}} {
		x -= b.w
		w.MoveWindow(b.h, x, m-a.px(2), b.w, btnH)
		x -= gap
	}
	kpiH := a.px(118) // the window and up to six figures
	w.MoveWindow(a.kpi, m, m+btnH+gap, pw-2*m, kpiH)
	y = m + btnH + gap + kpiH + gap
	avail := ph - y - m
	topH := avail * 40 / 100
	a.reportTable.move(a, m, y, pw-2*m, topH)
	y += topH + gap
	exportW, emailW := a.px(112), a.px(80)
	w.MoveWindow(a.detailSchedule, pw-m-a.px(92), y, a.px(92), btnH)
	sx := pw - m - a.px(92) - gap
	w.MoveWindow(a.exportPDF, sx-exportW, y, exportW, btnH)
	w.MoveWindow(a.exportCSV, sx-2*exportW-gap, y, exportW, btnH)
	w.MoveWindow(a.detailEmail, sx-2*exportW-emailW-2*gap, y, emailW, btnH)
	right := 2*exportW + emailW + a.px(92) + 4*gap
	w.MoveWindow(a.detailResult.button, pw-m-right-a.px(210), y+a.px(2), a.px(210), a.px(24))
	w.MoveWindow(a.resultLabel, pw-m-right-a.px(260), y+a.px(6), a.px(46), a.px(20))
	w.MoveWindow(a.detailLabel, m, y+a.px(6), pw-2*m-right-a.px(270), a.px(20))
	y += btnH + a.px(4)
	w.MoveWindow(a.detailShares, m, y, pw-2*m, a.px(18))
	y += a.px(18) + a.px(4)
	pagerH := a.px(pagerHeight)
	w.MoveWindow(a.detailTable.hwnd, m, y, pw-2*m, ph-y-m-pagerH-a.px(4))
	a.detailPager.move(a, m, ph-m-pagerH, pw-2*m)

	// Incidents and Recent checks: a label and export buttons above the list
	x = pw - m
	for _, b := range []struct {
		h uintptr
		w int32
	}{{a.incidentSchedule, a.px(92)}, {a.incidentPDF, a.px(112)}, {a.incidentCSV, a.px(112)}, {a.incidentEmail, a.px(80)}} {
		x -= b.w
		w.MoveWindow(b.h, x, m-a.px(2), b.w, btnH)
		x -= gap
	}
	w.MoveWindow(a.incidentLabel, m, m+a.px(4), x-m-gap, a.px(20))
	y = m + btnH + gap
	a.incidentTable.move(a, m, y, pw-2*m, ph-y-m)
	// Recent checks: the period and the buttons, the other filters, a label, the list
	a.recentPeriod.layout(a, m, m)
	x = pw - m
	for _, b := range []struct {
		h uintptr
		w int32
	}{{a.recentSchedule, a.px(92)}, {a.recentPDF, a.px(105)}, {a.recentCSV, a.px(105)}, {a.recentEmail, a.px(80)}} {
		x -= b.w
		w.MoveWindow(b.h, x, m-a.px(2), b.w, btnH)
		x -= gap
	}
	y = m + btnH + gap
	x = m
	for _, f := range []struct {
		label, combo uintptr
		lw, cw       int
		drop         bool
	}{{a.recentURLLabel, a.recentURL, 56, 300, false}, {a.recentResultLabel, a.recentResult.button, 46, 230, true},
		{a.recentErrorLabel, a.recentError, 40, 200, false}} {
		w.MoveWindow(f.label, x, y+a.px(4), a.px(f.lw), a.px(20))
		x += a.px(f.lw + 2)
		h := a.px(300) // a drop-down list: with the height of its list
		if f.drop {
			h = a.px(24)
		}
		w.MoveWindow(f.combo, x, y, a.px(f.cw), h)
		x += a.px(f.cw) + a.px(14)
	}
	w.MoveWindow(a.recentReset, x, y-a.px(2), a.px(80), btnH)
	y += btnH + gap
	w.MoveWindow(a.recentLabel, m, y, pw-2*m, a.px(20))
	y += a.px(20) + gap
	w.MoveWindow(a.recentTable.hwnd, m, y, pw-2*m, ph-y-m-pagerH-a.px(4))
	a.recentPager.move(a, m, ph-m-pagerH, pw-2*m)
}

func (a *app) showPage(i int) {
	a.page = i
	for j, p := range a.pages {
		if j == i {
			w.ShowWindow(p, w.SW_SHOW)
			w.RedrawAll(p) // controls changed while the tab was hidden
		} else {
			w.ShowWindow(p, w.SW_HIDE)
		}
	}
	a.refreshReports() // the reports are computed only while their tab is visible
}

func (a *app) setStatus(text string) {
	w.SendMessage(a.status, w.SB_SETTEXTW, 0, uintptr(unsafe.Pointer(w.Str(" "+text))))
	w.SendMessage(a.status, w.SB_SETTEXTW, 1, uintptr(unsafe.Pointer(w.Str(" Data: "+a.dataDir))))
}

// postStatus shows a message from a background goroutine.
func (a *app) postStatus(text string) {
	a.mu.Lock()
	a.pendingStatus = text
	a.mu.Unlock()
	w.PostMessage(a.hwnd, msgStatus, 0, 0)
}

// --- window procedures ------------------------------------------------------------------

func mainProc(hwnd uintptr, msg uint32, wp, lp uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("imon: error: %v\n%s", r, debug.Stack())
			ret = 0
		}
	}()
	a := theApp
	if a == nil || a.hwnd == 0 || !a.ready {
		return w.DefWindowProc(hwnd, msg, wp, lp)
	}
	if a.tray.created != 0 && msg == a.tray.created { // Explorer restarted: show the icon again
		a.tray.added = false
		a.addTrayIcon()
		return 0
	}
	switch msg {
	case w.WM_SIZE:
		a.layout()
		return 0
	case w.WM_GETMINMAXINFO:
		mmi := (*w.MINMAXINFO)(w.Ptr(lp))
		mmi.PtMinTrackSize = w.POINT{X: a.px(1060), Y: a.px(640)}
		return 0
	case w.WM_CLOSE: // the close button: imon keeps monitoring in the notification area
		if a.tray.added && !a.tray.exiting {
			a.hideToTray()
		} else {
			a.exit(monitor.StopClosed)
		}
		return 0
	case w.WM_QUERYENDSESSION:
		return 1
	case w.WM_ENDSESSION: // signing out, shutting down, or the installer closes imon
		if wp != 0 {
			reason := monitor.StopShutdown
			switch {
			case uint32(lp)&w.ENDSESSION_CLOSEAPP != 0:
				reason = monitor.StopUpdate
			case uint32(lp)&w.ENDSESSION_LOGOFF != 0:
				reason = monitor.StopSignOut
			}
			// Windows may end imon as soon as this returns: record why now
			a.tray.exiting = true
			a.stopReason = reason
			a.core.Shutdown(reason)
			a.removeTrayIcon()
			w.DestroyWindow(a.hwnd)
		}
		return 0
	case w.WM_POWERBROADCAST:
		switch wp {
		case w.PBT_APMSUSPEND: // going to sleep: not monitored until it wakes up
			a.core.Suspend()
		case w.PBT_APMRESUMESUSPEND, w.PBT_APMRESUMEAUTOMATIC:
			a.core.Resume()
		}
		return 1
	case msgTray:
		a.trayEvent(lp)
		return 0
	case msgAlert:
		a.showAlerts()
		return 0
	case msgShowMain:
		a.showMain()
		return 0
	case msgQuitApp: // the installer (wp 0) or the uninstaller (wp 1)
		if wp == 1 {
			a.exit(monitor.StopUninstall)
		} else {
			a.exit(monitor.StopUpdate)
		}
		return 0
	case w.WM_DESTROY:
		w.PostQuitMessage(0)
		return 0
	case msgRefresh:
		a.refreshAll()
		return 0
	case msgStatus:
		a.mu.Lock()
		text := a.pendingStatus
		a.mu.Unlock()
		a.setStatus(text)
		return 0
	case msgSpeedDone:
		a.speedDone()
		return 0
	case msgView:
		a.applyView()
		return 0
	case msgLoaded:
		a.dataLoaded()
		return 0
	case w.WM_VSCROLL: // the arrows of "Check every" (when the button is released)
		if lp == a.intervalSpin && w.LoWord(wp) == w.SB_ENDSCROLL {
			a.applyInterval()
		}
		return 0
	case w.WM_HELP: // F1 (also from the controls and the tab pages)
		a.showHelp(0)
		return 1
	case msgInterval:
		if f := w.GetFocus(); f != a.interval && f != a.intervalUnit { // not while going from the number to its unit
			a.applyInterval()
		}
		return 0
	case msgError:
		a.mu.Lock()
		text := a.pendingError
		a.mu.Unlock()
		a.errorBox(text)
		return 0
	}
	if r, handled := a.handleChild(msg, wp, lp); handled {
		return r
	}
	return w.DefWindowProc(hwnd, msg, wp, lp)
}

// pageProc forwards the notifications of the controls on a tab page.
func pageProc(hwnd uintptr, msg uint32, wp, lp uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("imon: error: %v\n%s", r, debug.Stack())
			ret = 0
		}
	}()
	if a := theApp; a != nil && a.ready {
		if r, handled := a.handleChild(msg, wp, lp); handled {
			return r
		}
	}
	return w.DefWindowProc(hwnd, msg, wp, lp)
}

// handleChild handles WM_COMMAND, WM_NOTIFY and colours of the controls.
func (a *app) handleChild(msg uint32, wp, lp uintptr) (uintptr, bool) {
	switch msg {
	case w.WM_COMMAND:
		a.command(int(w.LoWord(wp)), w.HiWord(wp))
		return 0, true
	case w.WM_NOTIFY:
		return a.notify((*w.NMHDR)(w.Ptr(lp)), lp)
	case w.WM_DRAWITEM:
		di := (*w.DRAWITEMSTRUCT)(w.Ptr(lp))
		for _, d := range a.drops {
			if d.button == di.HwndItem {
				d.draw(di)
				return 1, true
			}
		}
	case w.WM_CTLCOLORSTATIC:
		hdc, ctl := wp, lp
		switch ctl {
		case a.banner:
			w.SetTextColor(hdc, a.toneColor(a.bannerTone))
			w.SetBkColor(hdc, bannerBackground[a.bannerTone])
			return a.brushes[a.bannerTone], true
		case a.detail, a.speedText, a.intervalLabel:
			return 0, false
		case a.refWarn:
			w.SetTextColor(hdc, a.toneColor(ToneWarn))
		}
		w.SetBkColor(hdc, w.GetSysColor(w.COLOR_WINDOW)) // labels on the white tab pages
		return a.white, true
	}
	return 0, false
}

func (a *app) notify(hdr *w.NMHDR, lp uintptr) (uintptr, bool) {
	code := int32(hdr.Code)
	if hdr.HwndFrom == a.tab && code == w.TCN_SELCHANGE {
		a.showPage(int(w.SendMessage(a.tab, w.TCM_GETCURSEL, 0, 0)))
		return 0, true
	}
	if code == w.DTN_DATETIMECHANGE {
		for _, pp := range a.pickers {
			if pp.isDate(hdr.HwndFrom) {
				pp.onChange()
				return 0, true
			}
		}
	}
	for _, t := range a.tables {
		if hdr.HwndFrom != t.hwnd {
			continue
		}
		switch code {
		case w.LVN_GETDISPINFOW:
			t.dispInfo((*w.NMLVDISPINFOW)(w.Ptr(lp)))
			return 0, true
		case w.NM_CUSTOMDRAW:
			return t.customDraw(a, (*w.NMLVCUSTOMDRAW)(w.Ptr(lp))), true
		case w.LVN_ITEMCHANGED:
			if t == a.reportTable.table {
				a.reportSelectionChanged()
			}
			return 0, true
		case w.NM_DBLCLK:
			switch t {
			case a.siteTable.table:
				a.checkSelected(monitor.KindUser)
			case a.refTable.table:
				a.checkSelected(monitor.KindReference)
			}
			return 0, true
		}
	}
	return 0, false
}

func (a *app) command(id int, code uint32) {
	if !a.loaded {
		switch id {
		case idMenuExit, idMenuWebsite, idMenuAbout, idMenuHelp, idMenuGuidePDF, idMenuVideo, idMenuOpenData, idMenuEmail, idMenuOneCore, idMenuStartup, idMenuNotifications, idMenuHide:
		default:
			return // still loading the history
		}
	}
	if fn, ok := a.handlers[id]; ok {
		fn(code)
		return
	}
	switch id {
	case w.IDOK: // Enter
		switch w.GetFocus() {
		case a.siteEdit:
			a.addSite(monitor.KindUser)
		case a.refEdit:
			a.addSite(monitor.KindReference)
		case a.interval:
			a.applyInterval()
		}
	case idSiteAdd:
		a.addSite(monitor.KindUser)
	case idRefAdd:
		a.addSite(monitor.KindReference)
	case idSiteCheck:
		a.checkSelected(monitor.KindUser)
	case idRefCheck:
		a.checkReferences()
	case idSiteChange:
		a.changeSelected(monitor.KindUser)
	case idRefChange:
		a.changeSelected(monitor.KindReference)
	case idSiteRemove:
		a.removeSelected(monitor.KindUser)
	case idRefRemove:
		a.removeSelected(monitor.KindReference)
	case idCheckAll:
		a.checkAll()
	case idSpeedTest:
		a.speedTest()
	case idInterval:
		// typing: saved when the user leaves the number and its unit, or presses
		// Enter; the arrows: at once
		switch {
		case code == w.EN_KILLFOCUS:
			w.PostMessage(a.hwnd, msgInterval, 0, 0)
		case code == w.EN_CHANGE && w.GetFocus() != a.interval:
			a.applyInterval()
		}
	case idIntervalUnit:
		switch code {
		case w.CBN_SELCHANGE:
			a.applyInterval()
		case w.CBN_KILLFOCUS:
			w.PostMessage(a.hwnd, msgInterval, 0, 0)
		}
	case idRecentURL, idRecentError:
		if code == w.CBN_SELCHANGE {
			a.refreshRecent()
		}
	case idRecentReset:
		a.resetRecentFilters()
	case idExportCSV:
		a.exportDetails("csv")
	case idExportPDF:
		a.exportDetails("pdf")
	case idExportReport:
		a.exportReportPDF()
	case idReportCSV:
		a.exportReportCSV()
	case idReportEmail:
		a.emailReport()
	case idSiteClear:
		a.clearHistory(monitor.KindUser)
	case idRefClear:
		a.clearHistory(monitor.KindReference)
	case idDetailEmail:
		a.emailDetails()
	case idIncidentEmail:
		a.emailList("incidents")
	case idRecentEmail:
		a.emailList("checks")
	case idIncidentCSV:
		a.exportIncidents("csv")
	case idIncidentPDF:
		a.exportIncidents("pdf")
	case idRecentCSV:
		a.exportChecksCSV()
	case idRecentPDF:
		a.exportChecksPDF()
	case idMenuEmail:
		a.emailSettingsDialog()
	case idMenuSchedules:
		a.schedulesDialog()
	case idMenuKeepHistory:
		a.keepHistoryDialog()
	case idMenuGuidePDF:
		a.openGuidePDF()
	case idMenuVideo:
		a.openVideo()
	case idMenuRemoved:
		a.removedSitesHistory()
	case idMenuOneCore:
		cores := 1
		if a.core.Settings().CPUCores == 1 {
			cores = 0 // all cores
		}
		if err := a.core.SetCPUCores(cores); err != nil {
			a.errorBox("The setting could not be saved: " + err.Error())
		}
		w.CheckMenuItem(a.optionsMenu, idMenuOneCore, cores == 1)
		if cores == 1 {
			a.setStatus("imon now uses one processor core, so your computer stays responsive.")
		} else {
			a.setStatus(fmt.Sprintf("imon now uses all %d processor cores (faster start with a long history, more load).", runtime.NumCPU()))
		}
	case idMenuOpenData:
		w.ShellOpen(a.hwnd, a.dataDir)
	case idMenuExit:
		a.exit(monitor.StopClosed)
	case idMenuStartup:
		a.toggleStartup()
	case idMenuNotifications:
		a.toggleNotifications()
	case idMenuHide:
		a.hideToTray()
	case idMenuWebsite:
		w.ShellOpen(a.hwnd, "https://github.com/kehsiaocuba-ux/imon")
	case idMenuHelp:
		a.showHelp(0)
	case idMenuAbout:
		w.MessageBox(a.hwnd, fmt.Sprintf("imon %s\nInternet & website availability monitor\n\nYour data: %s\n\n"+
			"Copyright (c) 2026 Alejandro Castaneda\nMIT License", version.Version, a.dataDir), "About imon", w.MB_ICONINFO)
	}
}

// dataLoaded starts monitoring once the history is loaded (window thread).
func (a *app) dataLoaded() {
	a.mu.Lock()
	err := a.loadErr
	a.mu.Unlock()
	if err != nil {
		w.MessageBox(a.hwnd, "imon could not open its data folder:\n\n"+err.Error(), "imon", w.MB_ICONERROR)
		a.removeTrayIcon()
		w.DestroyWindow(a.hwnd)
		return
	}
	a.loaded = true
	go a.refreshLoop()
	a.refreshRecent()
	a.refreshReports()
	a.startMonitor()
	go a.core.ScheduleLoop()
	a.setStatus("Starting the first check...")
}
