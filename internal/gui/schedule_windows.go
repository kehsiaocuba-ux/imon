//go:build windows

package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	// the window shows what package view computes (rows, banners, texts)
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

// --- scheduled reports ---------------------------------------------------------------------
//
// "Schedule..." next to Email... (Reports: the report, and the checks of the
// selected row; Incidents; Recent checks) opens the schedule dialog with
// what is shown; File > Scheduled reports... lists them.

// windowPeriod is the period selected in a Period list, for a schedule:
// a period key, or "custom" with its start and end (ISO).
func windowPeriod(sel PeriodSelection) (period, since, until string) {
	period, since, until, err := sel.Resolve()
	switch {
	case err != nil:
		return "", "", ""
	case since != "":
		return PeriodCustom, since, until
	}
	return period, "", ""
}

// newScheduleOf prepares a schedule of what with the period of the window.
func newScheduleOf(what string, sel PeriodSelection) monitor.Schedule {
	period, since, until := windowPeriod(sel)
	sc := NewSchedule(what, period, time.Now())
	if period == PeriodCustom {
		sc.Period, sc.Since, sc.Until = PeriodCustom, since, until
	}
	return sc
}

func (a *app) scheduleReport() {
	a.editSchedule(newScheduleOf("report", a.reportPeriod.selection()), true)
}

func (a *app) scheduleDetails() {
	a.mu.Lock()
	p := a.params
	a.mu.Unlock()
	if p.detailCat == "" {
		a.errorBox("Select a row of the report first.")
		return
	}
	sc := newScheduleOf("details", a.reportPeriod.selection())
	sc.Category, sc.Kind, sc.Result = p.detailCat, p.detailKind, p.result
	sc.Name = DefaultScheduleName(sc)
	a.editSchedule(sc, true)
}

func (a *app) scheduleIncidents() {
	a.editSchedule(NewSchedule("incidents", "last-week", time.Now()), true)
}

func (a *app) scheduleRecent() {
	f := a.recentFilter()
	sc := newScheduleOf("checks", f.Period)
	sc.URL, sc.Result, sc.Error = f.URL, f.Result, f.Error
	sc.Name = DefaultScheduleName(sc)
	a.editSchedule(sc, true)
}

// defaultReportFolder is where scheduled files go unless the user chooses.
func defaultReportFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return `C:\imon reports`
	}
	return filepath.Join(home, "Documents", "imon reports")
}

// Fields of the schedule dialog.
const (
	sfName = iota
	sfWhat
	sfPeriod
	sfPeriodDetail
	sfRepeat
	sfNext
	sfFormats
	sfEmail
	sfTo
	sfSubject
	sfSave
	sfFolder
	sfFileName
	sfOverwrite
)

// scheduleControls are the controls of the schedule dialog made by its
// custom rows: the number and unit of "Last ...", the dates of "From ...
// to ...", how often it repeats and its first run, the folder.
type scheduleControls struct {
	hint, lastLabel, lastN, lastUnit            uintptr
	fromLabel, from, toLabel, to, untilRun      uintptr
	every, everyUnit, startLabel, start, folder uintptr
	choose                                      uintptr
}

func (a *app) pickerAt(f *form, t time.Time, x, y, width int32) uintptr {
	h := a.control(f.hwnd, "SysDateTimePick32", "", 0, w.WS_TABSTOP, 0)
	w.SetDateTimeFormat(h, "yyyy-MM-dd  HH:mm")
	w.SetDateTime(h, toSystemTime(t))
	w.MoveWindow(h, x, y, width, a.px(24))
	return h
}

func pickerTime(h uintptr) time.Time {
	st, _ := w.GetDateTime(h)
	return fromSystemTime(st)
}

// editSchedule shows the schedule dialog; isNew: a schedule being created.
// It returns true when the schedule was saved.
func (a *app) editSchedule(sc monitor.Schedule, isNew bool) bool {
	e := a.core.Settings().Email
	now := time.Now()
	if isNew {
		sc.To = e.To
		sc.Email = e.Configured()
		sc.Save = !sc.Email
		sc.Folder = defaultReportFolder()
	}
	periodChoice, lastN, lastUnit := SchedulePeriodChoice(sc)
	every := service.AsEvery(sc, now) // schedules of version 3.1.0: shown as "every"
	start, ok := service.StartOf(every)
	if !ok {
		start = now.Add(time.Hour).Truncate(time.Hour)
	}
	since, until := now.Add(-24*time.Hour).Truncate(time.Hour), now.Truncate(time.Minute)
	if t, ok, err := monitor.ParseTimestamp(sc.Since); err == nil && ok {
		since = t.In(time.Local)
	}
	if t, ok, err := monitor.ParseTimestamp(sc.Until); err == nil && ok {
		until = t.In(time.Local)
	}
	var periods, formats, lastUnits, everyUnits []string
	for _, p := range SchedulePeriods {
		periods = append(periods, p.Label)
	}
	for _, f := range ScheduleFormats {
		formats = append(formats, f.Label)
	}
	for _, u := range LastNUnits() {
		lastUnits = append(lastUnits, u.Label)
	}
	for _, u := range EveryUnitChoices {
		everyUnits = append(everyUnits, u.Label)
	}
	c := &scheduleControls{}
	var f *form
	// the name follows the repeat ("Every 4 hours: ...") until the user types one
	autoName := ""
	if sc.Name == DefaultScheduleName(sc) || sc.Name == DefaultScheduleName(every) {
		autoName = sc.Name
	}
	// read reads the dialog into a schedule (errors are sentences to show)
	read := func() (monitor.Schedule, error) {
		out := sc
		out.Name = f.text(sfName)
		if out.Name == "" {
			out.Name = ScheduleWhat(sc)
		}
		period, err := SchedulePeriodValue(f.choice(sfPeriod), w.GetWindowText(c.lastN), int(int32(w.SendMessage(c.lastUnit, w.CB_GETCURSEL, 0, 0))))
		if err != nil {
			return out, err
		}
		out.Period, out.Since, out.Until = period, "", ""
		if period == PeriodCustom {
			out.Since = monitor.ISO(pickerTime(c.from))
			if w.SendMessage(c.untilRun, w.BM_GETCHECK, 0, 0) != 1 {
				out.Until = monitor.ISO(pickerTime(c.to))
			}
		}
		n, err := strconv.Atoi(strings.TrimSpace(w.GetWindowText(c.every)))
		if err != nil || n < 1 {
			return out, fmt.Errorf("Repeat every: type a whole number (like 4)")
		}
		unit := EveryUnitChoices[max(int(int32(w.SendMessage(c.everyUnit, w.CB_GETCURSEL, 0, 0))), 0)].Value
		out.Repeat, out.Every, out.EveryUnit, out.Start = service.RepeatEvery, n, unit, monitor.ISO(pickerTime(c.start))
		out.Hour, out.Minute, out.Day, out.Weekday = 0, 0, 0, 0
		out.Formats = ScheduleFormats[max(f.choice(sfFormats), 0)].Formats
		out.Email, out.Save, out.Overwrite = f.checked(sfEmail), f.checked(sfSave), f.checked(sfOverwrite)
		out.To = mailer.ParseRecipients(f.text(sfTo))
		out.Subject, out.Folder, out.FileName = f.text(sfSubject), strings.TrimSpace(w.GetWindowText(c.folder)), f.text(sfFileName)
		if out.Email && !e.Configured() {
			return out, fmt.Errorf("email is not set up yet: open File > Email settings... first, or only save the files")
		}
		return out, service.CheckSchedule(out)
	}
	// update shows the controls of the period chosen, enables the email and
	// folder fields, and tells the next runs
	update := func(f *form) {
		key := SchedulePeriods[max(f.choice(sfPeriod), 0)].Value
		show(key == ScheduleLastN, c.lastLabel, c.lastN, c.lastUnit)
		w.SetWindowText(c.hint, SchedulePeriodHint(key))
		show(SchedulePeriodHint(key) != "", c.hint)
		show(key == PeriodCustom, c.fromLabel, c.from, c.toLabel, c.to, c.untilRun)
		w.EnableWindow(c.to, w.SendMessage(c.untilRun, w.BM_GETCHECK, 0, 0) != 1)
		for _, i := range []int{sfTo, sfSubject} {
			f.enable(i, f.checked(sfEmail))
		}
		for _, i := range []int{sfFileName, sfOverwrite} {
			f.enable(i, f.checked(sfSave))
		}
		w.EnableWindow(c.folder, f.checked(sfSave))
		w.EnableWindow(c.choose, f.checked(sfSave))
		next := "-"
		if n, err := strconv.Atoi(strings.TrimSpace(w.GetWindowText(c.every))); err == nil && n >= 1 {
			unit := EveryUnitChoices[max(int(int32(w.SendMessage(c.everyUnit, w.CB_GETCURSEL, 0, 0))), 0)].Value
			probe := monitor.Schedule{Repeat: service.RepeatEvery, Every: n, EveryUnit: unit, Start: monitor.ISO(pickerTime(c.start))}
			next = NextScheduledText(service.NextRuns(probe, time.Now(), 3))
			if unit == service.EveryMinutes && n < service.MinEveryMinutes {
				next = fmt.Sprintf("at most every %d minutes", service.MinEveryMinutes)
			}
			if autoName != "" && f.text(sfName) == autoName {
				named := sc
				named.Repeat, named.Every, named.EveryUnit = service.RepeatEvery, n, unit
				autoName = DefaultScheduleName(named)
				f.setText(sfName, autoName)
			}
		}
		f.setText(sfNext, next)
	}
	changed := func(uint32) { update(f) }
	f = &form{title: "Schedule " + ScheduleWhat(sc), width: 720,
		intro: "imon makes " + ScheduleWhat(sc) + " automatically, for the period you choose, and emails the files and / or saves " +
			"them in a folder. It must be running at that time; a run it missed is made the next time it runs.\n" + ScheduleTokensText,
		fields: []*formField{
			sfName:   {label: "Name:", value: sc.Name},
			sfWhat:   {label: "Makes:", kind: fieldStatic, value: ScheduleWhat(sc)},
			sfPeriod: {label: "Period:", kind: fieldChoice, options: periods, choice: periodChoice},
			sfPeriodDetail: {kind: fieldCustom, build: func(f *form, x, y, width int32) uintptr {
				// "Last [3] [days]" or "From [date] to [date] [x] the time it runs",
				// or what a preset covers
				c.hint = a.control(f.hwnd, "STATIC", "", 0, w.SS_LEFT|w.SS_NOPREFIX, 0)
				w.MoveWindow(c.hint, x, y+a.px(4), width, a.px(20))
				c.lastLabel = a.control(f.hwnd, "STATIC", "Last", 0, w.SS_LEFT, 0)
				w.MoveWindow(c.lastLabel, x, y+a.px(4), a.px(34), a.px(20))
				c.lastN = a.control(f.hwnd, "EDIT", strconv.Itoa(lastN), 0, w.WS_TABSTOP|w.ES_NUMBER, w.WS_EX_CLIENTEDGE)
				w.MoveWindow(c.lastN, x+a.px(36), y, a.px(70), a.px(24))
				c.lastUnit = a.combo(f.hwnd, 0)
				for _, u := range lastUnits {
					a.comboAdd(c.lastUnit, u)
				}
				w.SendMessage(c.lastUnit, w.CB_SETCURSEL, uintptr(lastUnit), 0)
				w.MoveWindow(c.lastUnit, x+a.px(112), y, a.px(110), a.px(300))
				c.fromLabel = a.control(f.hwnd, "STATIC", "From", 0, w.SS_LEFT, 0)
				w.MoveWindow(c.fromLabel, x, y+a.px(4), a.px(36), a.px(20))
				c.from = a.pickerAt(f, since, x+a.px(38), y, a.px(150))
				c.toLabel = a.control(f.hwnd, "STATIC", "to", 0, w.SS_LEFT, 0)
				w.MoveWindow(c.toLabel, x+a.px(194), y+a.px(4), a.px(18), a.px(20))
				c.to = a.pickerAt(f, until, x+a.px(214), y, a.px(150))
				c.untilRun = a.control(f.hwnd, "BUTTON", "the time it runs", 0, w.WS_TABSTOP|w.BS_AUTOCHECKBOX, 0)
				w.MoveWindow(c.untilRun, x+a.px(372), y+a.px(2), width-a.px(372), a.px(22))
				if sc.Period == PeriodCustom && sc.Until == "" {
					w.SendMessage(c.untilRun, w.BM_SETCHECK, 1, 0)
				}
				f.on(c.untilRun, changed)
				return c.lastN
			}},
			sfRepeat: {label: "Repeat every:", kind: fieldCustom, build: func(f *form, x, y, width int32) uintptr {
				// "[4] [hours] first run [2026-11-29 08:00]"
				c.every = a.control(f.hwnd, "EDIT", strconv.Itoa(max(every.Every, 1)), 0, w.WS_TABSTOP|w.ES_NUMBER, w.WS_EX_CLIENTEDGE)
				w.MoveWindow(c.every, x, y, a.px(70), a.px(24))
				c.everyUnit = a.combo(f.hwnd, 0)
				for _, u := range everyUnits {
					a.comboAdd(c.everyUnit, u)
				}
				w.SendMessage(c.everyUnit, w.CB_SETCURSEL, uintptr(EveryUnitIndex(every.EveryUnit)), 0)
				w.MoveWindow(c.everyUnit, x+a.px(76), y, a.px(110), a.px(300))
				c.startLabel = a.control(f.hwnd, "STATIC", "first run:", 0, w.SS_LEFT, 0)
				w.MoveWindow(c.startLabel, x+a.px(196), y+a.px(4), a.px(60), a.px(20))
				c.start = a.pickerAt(f, start, x+a.px(258), y, a.px(150))
				f.on(c.every, func(code uint32) {
					if code == w.EN_CHANGE {
						update(f)
					}
				})
				f.on(c.everyUnit, changed)
				f.on(c.start, changed)
				return c.every
			}},
			sfNext:    {label: "Next runs:", kind: fieldStatic},
			sfFormats: {label: "Files:", kind: fieldChoice, options: formats, choice: FormatIndex(sc.Formats)},
			sfEmail:   {kind: fieldCheck, value: "Email them", checked: sc.Email},
			sfTo:      {label: "To:", value: strings.Join(sc.To, ", "), cue: "one or more addresses, separated by commas"},
			sfSubject: {label: "Subject:", value: sc.Subject},
			sfSave:    {kind: fieldCheck, value: "Save them in a folder", checked: sc.Save},
			sfFolder: {label: "Folder:", kind: fieldCustom, build: func(f *form, x, y, width int32) uintptr {
				bw := a.px(200)
				c.folder = a.control(f.hwnd, "EDIT", sc.Folder, 0, w.WS_TABSTOP|w.ES_AUTOHSCROLL, w.WS_EX_CLIENTEDGE)
				w.MoveWindow(c.folder, x, y, width-bw-a.px(8), a.px(24))
				c.choose = a.control(f.hwnd, "BUTTON", "Choose the folder and name...", 0, w.WS_TABSTOP|w.BS_PUSHBUTTON, 0)
				w.MoveWindow(c.choose, x+width-bw, y-a.px(2), bw, a.px(28))
				f.on(c.choose, func(code uint32) {
					if code != w.BN_CLICKED {
						return
					}
					name := f.text(sfFileName)
					if name == "" {
						name = service.DefaultFileName
					}
					path := w.SaveFileDialog(f.hwnd, "Where and under which name are the files saved?", name+".pdf",
						"PDF and CSV files|*.pdf;*.csv|All files|*.*", "pdf")
					if path == "" {
						return
					}
					w.SetWindowText(c.folder, filepath.Dir(path))
					base := filepath.Base(path)
					w.SetWindowText(f.fields[sfFileName].hwnd, strings.TrimSuffix(strings.TrimSuffix(base, ".pdf"), ".csv"))
				})
				return c.folder
			}},
			sfFileName: {label: "File name:", value: sc.FileName,
				cue: "imon-{what}-{from}-to-{to} (.pdf / .csv are added)"},
			sfOverwrite: {kind: fieldCheck, value: "Replace a file with the same name (otherwise \" (2)\" is added)", checked: sc.Overwrite},
		},
	}
	f.fields[sfPeriod].onChange = update
	f.fields[sfEmail].onClick = update
	f.fields[sfSave].onClick = update
	saved := false
	save := func(f *form, runNow bool) bool {
		out, err := read()
		if err != nil {
			f.warn(err.Error())
			return false
		}
		stored, err := a.core.SaveSchedule(out)
		if err != nil {
			f.warn("The schedule could not be saved: " + err.Error())
			return false
		}
		saved = true
		next := NextScheduledText(service.NextRuns(stored, time.Now(), 3))
		a.setStatus(fmt.Sprintf("Scheduled %q: next %s.", stored.Name, next))
		if runNow {
			a.setStatus(fmt.Sprintf("Making %q now (then next %s)...", stored.Name, next))
			a.core.RunScheduleNow(stored.ID, nil) //nolint:errcheck // it was just saved
		}
		return true
	}
	f.buttons = []*formButton{
		{text: "Save", primary: true, action: func(f *form) bool { return save(f, false) }},
		{text: "Save and run now", width: 140, action: func(f *form) bool { return save(f, true) }},
		{text: "Cancel"},
	}
	f.onShow = update
	a.runForm(f)
	return saved
}

// schedulesDialog lists the schedules: edit, run now, pause, delete.
func (a *app) schedulesDialog() {
	lines := func() []string {
		var out []string
		for _, sc := range a.core.Schedules() {
			line := sc.Name + "  -  " + DescribeSchedule(sc)
			if !sc.Paused {
				line += "  -  next: " + NextScheduledText(service.NextRuns(sc, time.Now(), 1))
			}
			if sc.LastRun != "" {
				line += "  -  last: " + LocalTime(sc.LastRun) + " " + sc.LastResult
			}
			out = append(out, line)
		}
		if len(out) == 0 {
			out = []string{"No scheduled reports yet: use Schedule... next to Email... on the Reports, Incidents and Recent checks tabs."}
		}
		return out
	}
	selected := func(f *form) (monitor.Schedule, bool) {
		list := a.core.Schedules()
		i := f.listIndex(0)
		if i < 0 || i >= len(list) {
			f.warn("Select a scheduled report in the list first.")
			return monitor.Schedule{}, false
		}
		return list[i], true
	}
	f := &form{title: "Scheduled reports", width: 820,
		intro: "Reports, lists of checks and incidents imon makes automatically, emails and / or saves as files. " +
			"Create one with Schedule... next to Email... on the Reports, Incidents and Recent checks tabs.",
		fields: []*formField{{kind: fieldList, rows: 10, items: lines()}}}
	f.buttons = []*formButton{
		{text: "Edit...", action: func(f *form) bool {
			if sc, ok := selected(f); ok && a.editSchedule(sc, false) {
				f.setList(0, lines())
			}
			return false
		}},
		{text: "Run now", action: func(f *form) bool {
			if sc, ok := selected(f); ok {
				a.core.RunScheduleNow(sc.ID, func(res string, err error) { //nolint:errcheck // it exists
					f.post(func() { f.setList(0, lines()) })
					if err != nil {
						f.notify(fmt.Sprintf("%q could not be made:\n\n%v", sc.Name, err))
					} else {
						f.notify(fmt.Sprintf("%q: %s.", sc.Name, res))
					}
				})
			}
			return false
		}},
		{text: "Pause / resume", width: 120, action: func(f *form) bool {
			if sc, ok := selected(f); ok {
				if err := a.core.PauseSchedule(sc.ID, !sc.Paused); err != nil {
					f.warn(err.Error())
				}
				f.setList(0, lines())
			}
			return false
		}},
		{text: "Delete", action: func(f *form) bool {
			if sc, ok := selected(f); ok && w.MessageBox(f.hwnd, "Delete the scheduled report "+strconv.Quote(sc.Name)+"?",
				"Scheduled reports", w.MB_YESNO|w.MB_ICONQUESTION) == w.IDYES {
				if err := a.core.DeleteSchedule(sc.ID); err != nil {
					f.warn(err.Error())
				}
				f.setList(0, lines())
			}
			return false
		}},
		{text: "Close", primary: true},
	}
	a.runForm(f)
}

// --- how much history is kept -----------------------------------------------------------------

func (a *app) keepHistoryDialog() {
	keep := a.core.Settings().Keep()
	choice, n := KeepChoice(keep)
	var labels []string
	for _, c := range KeepChoices {
		labels = append(labels, c.Label)
	}
	f := &form{title: "Keep history", width: 560,
		intro: "imon deletes the days of history older than you choose, once a day, so a long history never slows it down " +
			"(the reports can only cover the history kept). Now: " + HistorySizeText(a.store.HistorySize()),
		fields: []*formField{
			{label: "History:", kind: fieldChoice, options: labels, choice: choice},
			{label: "Older than:", kind: fieldNumber, value: strconv.Itoa(n)},
		}}
	update := func(f *form) { f.enable(1, f.choice(0) > 0) }
	f.fields[0].onChange = update
	f.onShow = update
	f.buttons = []*formButton{
		{text: "Save", primary: true, action: func(f *form) bool {
			v, err := KeepValue(f.choice(0), f.text(1))
			if err != nil {
				f.warn(err.Error())
				return false
			}
			if v != keep && v != "all" {
				if cutoff, ok := (monitor.Settings{KeepHistory: v}).HistoryCutoff(time.Now()); ok && w.MessageBox(f.hwnd,
					"The history older than "+cutoff.Format("2006-01-02")+" will be deleted now. This cannot be undone.",
					"Keep history", w.MB_YESNO|w.MB_ICONQUESTION) != w.IDYES {
					return false
				}
			}
			if err := a.core.SetKeepHistory(v, nil); err != nil {
				f.warn(err.Error())
				return false
			}
			return true
		}},
		{text: "Cancel"},
	}
	a.runForm(f)
}

// --- how often a website is checked ---------------------------------------------------------

func (a *app) siteEveryDialog() {
	u, ok := a.selectedURL(monitor.KindUser)
	if !ok {
		return
	}
	own := a.store.SiteInterval(u)
	internet := a.core.Settings().IntervalSeconds
	seconds := own
	if seconds == 0 {
		seconds = internet
	}
	n, unit := SplitInterval(seconds)
	var units []string
	for _, x := range IntervalUnits {
		units = append(units, x.Name)
	}
	choice := 1
	if own == 0 {
		choice = 0
	}
	f := &form{title: "Check every", width: 560,
		intro: fmt.Sprintf("How often is %s checked? The internet is checked every %s (top of the window); a website can be "+
			"checked less often - every hour, for example - or more often. The reference sites are checked with it, so its "+
			"failures can always be told from internet outages.", u, IntervalLabel(internet)),
		fields: []*formField{
			{label: "Check:", kind: fieldChoice, options: []string{"With the internet (every " + IntervalLabel(internet) + ")", "Every:"}, choice: choice},
			{label: "Every:", kind: fieldNumber, value: strconv.Itoa(n)},
			{label: "Unit:", kind: fieldChoice, options: units, choice: unit},
			{kind: fieldCheck, value: "Use this for every website"},
		}}
	update := func(f *form) {
		f.enable(1, f.choice(0) == 1)
		f.enable(2, f.choice(0) == 1)
	}
	f.fields[0].onChange = update
	f.onShow = update
	f.buttons = []*formButton{
		{text: "Save", primary: true, action: func(f *form) bool {
			value := 0
			if f.choice(0) == 1 {
				v, err := ParseInterval(f.text(1), f.choice(2), a.core.MinIntervalSeconds())
				if err != nil {
					f.warn(err.Error())
					return false
				}
				value = v
			}
			targets := []string{u}
			if f.checked(3) {
				targets = a.siteURLs
			}
			for _, t := range targets {
				if err := a.core.SetSiteInterval(t, value); err != nil {
					f.warn(err.Error())
					return false
				}
			}
			label := WithInternet
			if value > 0 {
				label = "every " + IntervalLabel(value)
			}
			if len(targets) > 1 {
				a.setStatus(fmt.Sprintf("Every website is now checked %s.", label))
			} else {
				a.setStatus(fmt.Sprintf("%s is now checked %s.", u, label))
			}
			a.refreshAll()
			return true
		}},
		{text: "Cancel"},
	}
	a.runForm(f)
}
