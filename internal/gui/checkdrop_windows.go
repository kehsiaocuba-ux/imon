//go:build windows

package gui

import (
	"strings"

	// the window shows what package view computes (rows, banners, texts)
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

// checkDrop is a drop-down list with a check box left of each choice (the
// Result filters): it looks like the other drop-down lists; a click opens
// a small window of check boxes under it - "All ..." first - where the
// user ticks one or more choices; each tick applies at once. Tab / Space
// move and tick in it, Escape or Enter (or a click elsewhere) closes it.
type checkDrop struct {
	a        *app
	button   uintptr // owner-drawn: shows the choices ticked
	popup    uintptr
	all      uintptr
	boxes    []uintptr
	choices  []Choice
	ticked   map[string]bool
	allLabel string
	onChange func()
	closedAt uint32 // when the popup closed (a click on the button then does not reopen it)
}

const checkDropClass = "imonCheckDrop"

// Control IDs in the popup.
const (
	dropAllID   = 10
	dropFirstID = 11
)

var dropClassRegistered bool

func (a *app) newCheckDrop(parent uintptr, allLabel string, onChange func()) *checkDrop {
	if !dropClassRegistered {
		dropClassRegistered = true
		w.RegisterClassEx(&w.WNDCLASSEXW{LpfnWndProc: w.NewCallback(checkDropProc), HInstance: a.inst,
			HCursor: w.LoadCursor(w.IDC_ARROW), HbrBackground: w.COLOR_WINDOW + 1, LpszClassName: w.Str(checkDropClass)})
	}
	d := &checkDrop{a: a, allLabel: allLabel, onChange: onChange, ticked: map[string]bool{}}
	d.button = a.control(parent, "BUTTON", allLabel, a.handle(func(code uint32) {
		if code == w.BN_CLICKED {
			d.toggle()
		}
	}), w.WS_TABSTOP|w.BS_OWNERDRAW, 0)
	d.popup = w.CreateWindowEx(w.WS_EX_TOOLWINDOW|w.WS_EX_CONTROLPARENT, checkDropClass, "", w.WS_POPUP|w.WS_BORDER,
		0, 0, 10, 10, a.hwnd, 0, a.inst)
	a.drops = append(a.drops, d)
	return d
}

// setChoices shows choices and ticks the values of value ("fail,inconclusive").
func (d *checkDrop) setChoices(choices []Choice, value string) {
	for _, b := range d.boxes {
		w.DestroyWindow(b)
	}
	if d.all != 0 {
		w.DestroyWindow(d.all)
	}
	d.choices, d.boxes = choices, nil
	d.all = d.a.control(d.popup, "BUTTON", noMnemonic(d.allLabel), dropAllID, w.WS_TABSTOP|w.BS_AUTOCHECKBOX, 0)
	for i, c := range choices {
		d.boxes = append(d.boxes, d.a.control(d.popup, "BUTTON", noMnemonic(c.Label), dropFirstID+i, w.WS_TABSTOP|w.BS_AUTOCHECKBOX, 0))
	}
	d.setValue(value)
}

// setValue ticks the values of value ("" ticks "All").
func (d *checkDrop) setValue(value string) {
	d.ticked = map[string]bool{}
	for _, v := range SplitResults(value) {
		for _, c := range d.choices {
			if c.Value == v {
				d.ticked[v] = true
			}
		}
	}
	d.update()
}

// value is the values ticked, separated by commas ("" for all).
func (d *checkDrop) value() string {
	var ticked []string
	for _, c := range d.choices {
		if d.ticked[c.Value] {
			ticked = append(ticked, c.Value)
		}
	}
	if len(ticked) == len(d.choices) {
		return ""
	}
	return strings.Join(ticked, ",")
}

// label is what the button shows: "All results", "FAIL, INCONCLUSIVE".
func (d *checkDrop) label() string {
	var out []string
	for _, c := range d.choices {
		if d.ticked[c.Value] {
			out = append(out, c.Label)
		}
	}
	if len(out) == 0 || len(out) == len(d.choices) {
		return d.allLabel
	}
	return strings.Join(out, ", ")
}

func (d *checkDrop) update() {
	check := func(h uintptr, on bool) {
		v := uintptr(0)
		if on {
			v = 1
		}
		w.SendMessage(h, w.BM_SETCHECK, v, 0)
	}
	check(d.all, d.value() == "")
	for i, c := range d.choices {
		check(d.boxes[i], d.ticked[c.Value])
	}
	w.SetWindowText(d.button, d.label())
	w.InvalidateRect(d.button, true)
}

func (d *checkDrop) enable(on bool) {
	w.EnableWindow(d.button, on)
	if !on {
		d.close()
	}
}

// toggle opens or closes the popup (a click on the button).
func (d *checkDrop) toggle() {
	if w.IsWindowVisible(d.popup) {
		d.close()
		return
	}
	if w.TickCount()-d.closedAt < 250 { // this click closed it (the popup lost the focus)
		return
	}
	a := d.a
	r := w.GetWindowRect(d.button)
	rowH, pad := a.px(24), a.px(4)
	width := r.Right - r.Left
	for _, text := range append([]string{d.allLabel}, labels(d.choices)...) {
		width = max(width, w.TextWidth(a.font, text)+a.px(40))
	}
	height := int32(len(d.choices)+1)*rowH + 2*pad + a.px(2)
	w.MoveWindow(d.all, pad+a.px(4), pad, width-2*pad-a.px(6), rowH)
	for i, b := range d.boxes {
		w.MoveWindow(b, pad+a.px(4), pad+int32(i+1)*rowH, width-2*pad-a.px(6), rowH)
	}
	w.MoveWindow(d.popup, r.Left, r.Bottom+a.px(1), width, height)
	w.ShowWindow(d.popup, w.SW_SHOW)
	w.SetForegroundWindow(d.popup)
	w.SetFocus(d.all)
	openDrop = d
	w.InvalidateRect(d.button, true)
}

// close hides the popup and gives the focus back to the button.
func (d *checkDrop) close() {
	if !w.IsWindowVisible(d.popup) {
		return
	}
	d.closedAt = w.TickCount()
	openDrop = nil
	w.ShowWindow(d.popup, w.SW_HIDE)
	w.SetForegroundWindow(d.a.hwnd)
	w.SetFocus(d.button)
	w.InvalidateRect(d.button, true)
}

// clicked handles a tick in the popup (id: dropAllID or dropFirstID+i).
func (d *checkDrop) clicked(id int) {
	if id == dropAllID {
		d.ticked = map[string]bool{}
	} else if i := id - dropFirstID; i >= 0 && i < len(d.choices) {
		on := w.SendMessage(d.boxes[i], w.BM_GETCHECK, 0, 0) == 1
		d.ticked[d.choices[i].Value] = on
		if !on {
			delete(d.ticked, d.choices[i].Value)
		}
	}
	d.update()
	d.onChange()
}

// draw paints the button like a drop-down list showing the choices ticked.
func (d *checkDrop) draw(di *w.DRAWITEMSTRUCT) {
	disabled := di.ItemState&w.ODS_DISABLED != 0
	pressed := di.ItemState&w.ODS_SELECTED != 0 || w.IsWindowVisible(d.popup)
	text := w.DrawComboBox(d.button, di.HDC, di.RcItem, pressed, disabled)
	old := w.SelectFont(di.HDC, d.a.font)
	defer w.SelectFont(di.HDC, old)
	w.SetBkMode(di.HDC, w.TRANSPARENT)
	color := w.GetSysColor(w.COLOR_WINDOWTEXT)
	if disabled {
		color = w.GetSysColor(17 /*COLOR_GRAYTEXT*/)
	}
	w.SetTextColor(di.HDC, color)
	w.DrawText(di.HDC, d.label(), &text)
	if di.ItemState&w.ODS_FOCUS != 0 {
		focus := w.RECT{Left: di.RcItem.Left + 3, Top: di.RcItem.Top + 3, Right: text.Right, Bottom: di.RcItem.Bottom - 3}
		w.DrawFocusRect(di.HDC, &focus)
	}
}

func labels(choices []Choice) []string {
	var out []string
	for _, c := range choices {
		out = append(out, c.Label)
	}
	return out
}

// openDrop is the check-box list open now (for the message loop: Tab, Space, Escape).
var openDrop *checkDrop

func checkDropProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	a := theApp
	var d *checkDrop
	if a != nil {
		for _, x := range a.drops {
			if x.popup == hwnd {
				d = x
			}
		}
	}
	if d == nil {
		return w.DefWindowProc(hwnd, msg, wp, lp)
	}
	switch msg {
	case w.WM_COMMAND:
		switch id := int(w.LoWord(wp)); id {
		case w.IDCANCEL, w.IDOK: // Escape, Enter
			d.close()
		default:
			if w.HiWord(wp) == w.BN_CLICKED {
				d.clicked(id)
			}
		}
		return 0
	case w.WM_ACTIVATE:
		if w.LoWord(wp) == w.WA_INACTIVE && w.IsWindowVisible(hwnd) {
			d.closedAt = w.TickCount()
			openDrop = nil
			w.ShowWindow(hwnd, w.SW_HIDE)
			w.InvalidateRect(d.button, true)
		}
		return 0
	case w.WM_CTLCOLORSTATIC: // the check boxes on the white popup
		w.SetBkColor(wp, w.GetSysColor(w.COLOR_WINDOW))
		return a.white
	case w.WM_CLOSE:
		d.close()
		return 0
	}
	return w.DefWindowProc(hwnd, msg, wp, lp)
}
