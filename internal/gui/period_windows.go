//go:build windows

package gui

import (
	"strconv"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	// the window shows what package view computes (rows, banners, texts)
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

// periodPicker is a "Period:" list with the number and unit of the
// "Last ... days" choices and the dates of "From ... to ...". The Reports
// and Recent checks tabs each have one.
type periodPicker struct {
	label, combo, n, spin, unit, from, toLabel, to uintptr
	suffix                                         string // unit of the "Last ..." choice shown ("" = none)
	setting                                        bool   // the window changes the number: not the user
	onChange                                       func()
}

// lastDefaults is the number shown when a "Last ..." unit is chosen.
var lastDefaults = map[string]int{"min": 30, "h": 6, "d": 7, "w": 2, "mo": 3, "y": 1}

func (a *app) newPeriodPicker(parent uintptr, def string, onChange func()) *periodPicker {
	pp := &periodPicker{onChange: onChange}
	pp.label = a.label(parent, 0, "Period:", 0)
	pp.combo = a.combo(parent, a.handle(func(code uint32) {
		if code == w.CBN_SELCHANGE {
			pp.showControls()
			pp.onChange()
		}
	}))
	for i, pr := range ReportPeriods {
		a.comboAdd(pp.combo, pr.Label)
		if pr.Key == def {
			w.SendMessage(pp.combo, w.CB_SETCURSEL, uintptr(i), 0)
		}
	}
	pp.n = a.control(parent, "EDIT", "7", a.handle(func(code uint32) {
		if code == w.EN_CHANGE && !pp.setting {
			pp.onChange()
		}
	}), w.WS_TABSTOP|w.ES_NUMBER, w.WS_EX_CLIENTEDGE)
	pp.spin = a.control(parent, "msctls_updown32", "", 0, w.UDS_SETBUDDYINT|w.UDS_ALIGNRIGHT|w.UDS_ARROWKEYS|w.UDS_NOTHOUSANDS, 0)
	w.SendMessage(pp.spin, w.UDM_SETBUDDY, pp.n, 0)
	pp.unit = a.label(parent, 0, "days", 0)
	pp.from = a.control(parent, "SysDateTimePick32", "", 0, w.WS_TABSTOP, 0)
	pp.toLabel = a.label(parent, 0, "to", 0)
	pp.to = a.control(parent, "SysDateTimePick32", "", 0, w.WS_TABSTOP, 0)
	now := time.Now()
	for h, t := range map[uintptr]time.Time{pp.from: now.AddDate(0, 0, -1).Truncate(time.Minute), pp.to: now.Truncate(time.Minute)} {
		w.SetDateTimeFormat(h, "yyyy-MM-dd  HH:mm")
		w.SetDateTime(h, toSystemTime(t))
	}
	pp.showControls()
	a.pickers = append(a.pickers, pp)
	return pp
}

// selection reads the controls.
func (pp *periodPicker) selection() PeriodSelection {
	i := int(int32(w.SendMessage(pp.combo, w.CB_GETCURSEL, 0, 0)))
	sel := PeriodSelection{Key: monitor.DefaultPeriod}
	if i >= 0 && i < len(ReportPeriods) {
		sel.Key = ReportPeriods[i].Key
	}
	sel.N, _ = strconv.Atoi(w.GetWindowText(pp.n))
	if st, ok := w.GetDateTime(pp.from); ok {
		sel.From = fromSystemTime(st)
	}
	if st, ok := w.GetDateTime(pp.to); ok {
		sel.To = fromSystemTime(st)
	}
	return sel
}

// setKey selects a period.
func (pp *periodPicker) setKey(key string) {
	for i, pr := range ReportPeriods {
		if pr.Key == key {
			w.SendMessage(pp.combo, w.CB_SETCURSEL, uintptr(i), 0)
		}
	}
	pp.showControls()
}

// showControls shows the number and its unit, or the dates, of the choice.
func (pp *periodPicker) showControls() {
	key := pp.selection().Key
	suffix, name, max, last := LastUnit(key)
	show(last, pp.n, pp.spin, pp.unit)
	show(key == PeriodCustom, pp.from, pp.toLabel, pp.to)
	if last && suffix != pp.suffix { // another unit: its usual number
		pp.setting = true
		w.SetWindowText(pp.unit, name)
		w.SendMessage(pp.spin, w.UDM_SETRANGE32, 1, uintptr(max))
		w.SendMessage(pp.spin, w.UDM_SETPOS32, 0, uintptr(lastDefaults[suffix]))
		w.SetWindowText(pp.n, strconv.Itoa(lastDefaults[suffix]))
		pp.setting = false
	}
	pp.suffix = suffix
}

// isDate tells whether h is one of the date pickers.
func (pp *periodPicker) isDate(h uintptr) bool { return h == pp.from || h == pp.to }

// layout places the controls from (x, y) and returns the right end of the
// widest choice (the dates).
func (pp *periodPicker) layout(a *app, x, y int32) int32 {
	gap, rowH := a.px(8), a.px(24)
	w.MoveWindow(pp.label, x, y+a.px(4), a.px(48), a.px(20))
	x += a.px(50)
	w.MoveWindow(pp.combo, x, y, a.px(150), a.px(300))
	x += a.px(150) + gap
	w.MoveWindow(pp.n, x, y, a.px(64), rowH)
	w.SendMessage(pp.spin, w.UDM_SETBUDDY, pp.n, 0) // re-attach after moving the edit box
	w.MoveWindow(pp.unit, x+a.px(70), y+a.px(4), a.px(60), a.px(20))
	w.MoveWindow(pp.from, x, y, a.px(160), rowH)
	w.MoveWindow(pp.toLabel, x+a.px(166), y+a.px(4), a.px(20), a.px(20))
	w.MoveWindow(pp.to, x+a.px(190), y, a.px(160), rowH)
	return x + a.px(350)
}

func show(on bool, hs ...uintptr) {
	for _, h := range hs {
		if on {
			w.ShowWindow(h, w.SW_SHOW)
		} else {
			w.ShowWindow(h, w.SW_HIDE)
		}
	}
}

// --- "Check every": a number and a unit -------------------------------------------------------

// showInterval shows seconds in the "Check every" controls.
func (a *app) showInterval(seconds int) {
	n, u := SplitInterval(seconds)
	a.settingInterval = true
	defer func() { a.settingInterval = false }()
	w.SendMessage(a.intervalUnit, w.CB_SETCURSEL, uintptr(u), 0)
	a.intervalRange(u)
	w.SendMessage(a.intervalSpin, w.UDM_SETPOS32, 0, uintptr(n))
	w.SetWindowText(a.interval, strconv.Itoa(n))
}

// intervalRange limits the arrows of the number to the unit.
func (a *app) intervalRange(unit int) {
	lo, hi := 1, monitor.MaxIntervalSeconds/IntervalUnits[unit].Seconds
	if IntervalUnits[unit].Seconds == 1 {
		lo = a.core.MinIntervalSeconds()
	}
	w.SendMessage(a.intervalSpin, w.UDM_SETRANGE32, uintptr(lo), uintptr(hi))
}

// applyInterval saves what the "Check every" controls show (when the user
// leaves the number, presses Enter, clicks the arrows or picks a unit).
func (a *app) applyInterval() {
	if a.settingInterval {
		return
	}
	unit := int(int32(w.SendMessage(a.intervalUnit, w.CB_GETCURSEL, 0, 0)))
	current := a.core.Settings().IntervalSeconds
	seconds, err := ParseInterval(w.GetWindowText(a.interval), unit, a.core.MinIntervalSeconds())
	if err != nil {
		a.showInterval(current)
		a.errorBox(err.Error())
		return
	}
	a.intervalRange(unit)
	if seconds == current {
		return
	}
	if err := a.core.SetInterval(seconds); err != nil {
		a.showInterval(current)
		a.errorBox(err.Error())
		return
	}
	a.setStatus("imon now checks every " + IntervalLabel(seconds) + ".")
}
