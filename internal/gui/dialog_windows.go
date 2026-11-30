//go:build windows

package gui

import (
	"strings"
	"sync"
	"unsafe"

	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

func uintptrOf(p *uint16) uintptr { return uintptr(unsafe.Pointer(p)) }

const dialogClass = "imonFormDialog"

// A form is a small modal window: an explanation, optionally a grid of
// choice buttons, labelled fields and buttons at the bottom.
type fieldKind int

const (
	fieldText     fieldKind = iota
	fieldPassword           // text shown as dots
	fieldNumber             // digits only, narrow
	fieldChoice             // drop-down list
	fieldStatic             // read-only text (change it with form.setText)
	fieldButton             // a button in the value column
	fieldCheck              // a check box (value: its text) in the value column
	fieldList               // a list over the whole width (rows: its height)
	fieldCustom             // controls made by build, in the value column
)

type formField struct {
	label   string
	kind    fieldKind
	value   string   // initial text (fieldButton: the button text)
	cue     string   // grey hint shown while the box is empty
	options []string // fieldChoice
	choice  int      // fieldChoice: initial selection
	// onChange runs when another option of a fieldChoice is selected.
	onChange func(f *form)
	// onClick runs when a fieldButton is pressed.
	onClick func(f *form)
	width   int // fieldButton: width at 100 % (0: 220)
	bold    bool
	checked bool     // fieldCheck: initially checked
	rows    int      // fieldList: height in rows
	items   []string // fieldList
	// build makes the controls of a fieldCustom in the value column (x, y,
	// width: its place); it returns the first control (for the focus).
	build func(f *form, x, y, width int32) uintptr
	hwnd  uintptr
}

type formButton struct {
	text    string
	width   int
	primary bool // Enter presses it
	// action runs when the button is pressed; returning true closes the form.
	action func(f *form) bool
	hwnd   uintptr
}

type form struct {
	title      string
	intro      string
	introLines int // 0: measured from the text
	width      int
	grid       []*formButton // choice buttons in two columns under the intro
	fields     []*formField
	buttons    []*formButton
	hwnd       uintptr
	done       bool
	pressed    int // index of the button that closed the form (-1: cancelled; grid: 1000+i)
	onClose    func()
	onShow     func(f *form) // runs once the controls exist, before the form is shown

	// handlers of the controls made by fieldCustom (see on): WM_COMMAND
	// codes, and DTN_DATETIMECHANGE (code dateChanged) of date pickers
	handlers map[uintptr]func(code uint32)

	mu     sync.Mutex
	notice string
	calls  []func()
}

// dateChanged is the code given to a handler when a date picker changes.
const dateChanged = 0xFFFF

// on calls fn when the control h (made by a fieldCustom) notifies something.
func (f *form) on(h uintptr, fn func(code uint32)) {
	if f.handlers == nil {
		f.handlers = map[uintptr]func(uint32){}
	}
	f.handlers[h] = fn
}

const (
	msgFormNotice = w.WM_APP + 50 // show f.notice in a message box (from a goroutine)
	msgFormCall   = w.WM_APP + 51 // run the functions queued by f.post
	gridPressed   = 1000          // form.pressed of the first grid button
)

var currentForm *form

func registerDialogClass(a *app) {
	w.RegisterClassEx(&w.WNDCLASSEXW{LpfnWndProc: w.NewCallback(dialogProc), HInstance: a.inst,
		HCursor: w.LoadCursor(w.IDC_ARROW), HbrBackground: w.COLOR_BTNFACE + 1, LpszClassName: w.Str(dialogClass)})
}

func dialogProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	f := currentForm
	if f == nil || f.hwnd != hwnd {
		return w.DefWindowProc(hwnd, msg, wp, lp)
	}
	switch msg {
	case w.WM_NOTIFY:
		hdr := (*w.NMHDR)(w.Ptr(lp))
		if fn := f.handlers[hdr.HwndFrom]; fn != nil && int32(hdr.Code) == w.DTN_DATETIMECHANGE {
			fn(dateChanged)
		}
		return 0
	case w.WM_COMMAND:
		id := int(w.LoWord(wp))
		if fn := f.handlers[lp]; fn != nil && lp != 0 {
			fn(w.HiWord(wp))
			return 0
		}
		if w.HiWord(wp) == w.CBN_SELCHANGE && lp != 0 {
			for _, fl := range f.fields {
				if fl.hwnd == lp && fl.onChange != nil {
					fl.onChange(f)
					return 0
				}
			}
		}
		switch {
		case id == w.IDCANCEL:
			f.done, f.pressed = true, -1
		case id == w.IDOK: // Enter
			for i, b := range f.buttons {
				if b.primary {
					f.press(i)
				}
			}
		case id >= 100 && id-100 < len(f.buttons):
			f.press(id - 100)
		case id >= 200 && id-200 < len(f.grid):
			b := f.grid[id-200]
			if b.action == nil || b.action(f) {
				f.done, f.pressed = true, gridPressed+id-200
			}
		case id >= 300 && id-300 < len(f.fields):
			if fl := f.fields[id-300]; fl.onClick != nil && (fl.kind != fieldList || w.HiWord(wp) == w.LBN_SELCHANGE) {
				fl.onClick(f)
			}
		}
		return 0
	case w.WM_CLOSE:
		f.done, f.pressed = true, -1
		return 0
	case msgFormNotice:
		f.mu.Lock()
		text := f.notice
		f.mu.Unlock()
		w.MessageBox(hwnd, text, f.title, w.MB_ICONINFO)
		return 0
	case msgFormCall:
		f.mu.Lock()
		calls := f.calls
		f.calls = nil
		f.mu.Unlock()
		for _, fn := range calls {
			fn()
		}
		return 0
	}
	return w.DefWindowProc(hwnd, msg, wp, lp)
}

func (f *form) press(i int) {
	b := f.buttons[i]
	if b.action == nil || b.action(f) {
		f.done, f.pressed = true, i
	}
}

// text returns the current text of field i.
func (f *form) text(i int) string { return strings.TrimSpace(w.GetWindowText(f.fields[i].hwnd)) }

// setText changes the text of field i (a fieldStatic, a button...).
func (f *form) setText(i int, text string) { w.SetWindowText(f.fields[i].hwnd, text) }

// enable enables or disables field i.
func (f *form) enable(i int, on bool) { w.EnableWindow(f.fields[i].hwnd, on) }

// checked tells whether the check box field i is checked.
func (f *form) checked(i int) bool { return w.SendMessage(f.fields[i].hwnd, w.BM_GETCHECK, 0, 0) == 1 }

// setChecked checks or unchecks the check box field i.
func (f *form) setChecked(i int, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	w.SendMessage(f.fields[i].hwnd, w.BM_SETCHECK, v, 0)
}

// setList replaces the items of the list field i, keeping the selection.
func (f *form) setList(i int, items []string) {
	sel := f.listIndex(i)
	h := f.fields[i].hwnd
	w.SendMessage(h, w.LB_RESETCONTENT, 0, 0)
	for _, it := range items {
		w.SendMessage(h, w.LB_ADDSTRING, 0, uintptrOf(w.Str(it)))
	}
	if sel >= len(items) {
		sel = len(items) - 1
	}
	if sel >= 0 {
		w.SendMessage(h, w.LB_SETCURSEL, uintptr(sel), 0)
	}
}

// listIndex is the selected item of the list field i (-1: none).
func (f *form) listIndex(i int) int {
	return int(int32(w.SendMessage(f.fields[i].hwnd, w.LB_GETCURSEL, 0, 0)))
}

// choice returns the selected option of field i.
func (f *form) choice(i int) int {
	return int(int32(w.SendMessage(f.fields[i].hwnd, w.CB_GETCURSEL, 0, 0)))
}

// warn shows a message over the form (window thread).
func (f *form) warn(text string) { w.MessageBox(f.hwnd, text, f.title, w.MB_ICONWARNING) }

// notify shows a message over the form from a background goroutine.
func (f *form) notify(text string) {
	f.mu.Lock()
	f.notice = text
	f.mu.Unlock()
	w.PostMessage(f.hwnd, msgFormNotice, 0, 0)
}

// post runs fn on the window thread (from a background goroutine); nothing
// happens when the form is closed by then.
func (f *form) post(fn func()) {
	f.mu.Lock()
	f.calls = append(f.calls, fn)
	f.mu.Unlock()
	w.PostMessage(f.hwnd, msgFormCall, 0, 0)
}

// noMnemonic shows "&" as it is on a button (Windows reads "&T" as a shortcut).
func noMnemonic(s string) string { return strings.ReplaceAll(s, "&", "&&") }

// runForm shows f and returns the index of the button that closed it
// (-1: cancelled; gridPressed+i: grid button i).
func (a *app) runForm(f *form) int {
	if f.width == 0 {
		f.width = 480
	}
	m, gap, rowH, labelW := a.px(14), a.px(8), a.px(24), a.px(150)
	width := a.px(f.width)
	owner, outer := a.hwnd, currentForm // a form may open another one
	if outer != nil {
		owner = outer.hwnd
	}
	currentForm = f
	defer func() { currentForm = outer }()
	f.done, f.pressed = false, -1
	// created first, so the text can be measured at the real width; sized below
	f.hwnd = w.CreateWindowEx(w.WS_EX_DLGMODALFRAME|w.WS_EX_CONTROLPARENT, dialogClass, f.title,
		w.WS_POPUP|w.WS_CAPTION|w.WS_SYSMENU, 0, 0, width, a.px(400), owner, 0, a.inst)
	wr, rc := w.GetWindowRect(f.hwnd), w.GetClientRect(f.hwnd)
	cw := rc.Right
	frameH := (wr.Bottom - wr.Top) - rc.Bottom // caption and borders
	introH := int32(0)
	if f.intro != "" {
		if f.introLines > 0 {
			introH = a.px(16*f.introLines) + gap
		} else {
			introH = w.TextHeight(a.font, f.intro, cw-2*m) + a.px(2) + gap
		}
	}
	gridRows := int32((len(f.grid) + 1) / 2)
	gridH := int32(0)
	if gridRows > 0 {
		gridH = gridRows*(a.px(30)+a.px(6)) + gap
	}
	fieldsH := int32(0)
	for _, fl := range f.fields {
		fieldsH += a.fieldHeight(fl) + gap
	}
	clientH := m + introH + gridH + fieldsH + gap + a.px(28) + m
	height := clientH + frameH
	r := w.GetWindowRect(owner)
	x, y := r.Left+(r.Right-r.Left-width)/2, r.Top+(r.Bottom-r.Top-height)/2
	if y < 0 {
		y = 0
	}
	w.MoveWindow(f.hwnd, x, y, width, height)
	rc = w.GetClientRect(f.hwnd)
	top := m
	if f.intro != "" {
		intro := a.control(f.hwnd, "STATIC", f.intro, 0, w.SS_LEFT|w.SS_NOPREFIX, 0)
		w.MoveWindow(intro, m, top, cw-2*m, introH-gap)
		top += introH
	}
	var first uintptr
	if len(f.grid) > 0 {
		colW := (cw - 2*m - a.px(10)) / 2
		for i, b := range f.grid {
			b.hwnd = a.control(f.hwnd, "BUTTON", noMnemonic(b.text), 200+i, w.WS_TABSTOP|w.BS_PUSHBUTTON, 0)
			col, row := int32(i%2), int32(i/2)
			w.MoveWindow(b.hwnd, m+col*(colW+a.px(10)), top+row*(a.px(30)+a.px(6)), colW, a.px(30))
			if first == 0 {
				first = b.hwnd
			}
		}
		top += gridH
	}
	for i, fl := range f.fields {
		if fl.label != "" {
			lbl := a.control(f.hwnd, "STATIC", fl.label, 0, w.SS_LEFT|w.SS_NOPREFIX, 0)
			w.MoveWindow(lbl, m, top+a.px(4), labelW, a.px(20))
		}
		x0, fw := m+labelW, cw-2*m-labelW
		switch fl.kind {
		case fieldChoice:
			fl.hwnd = a.combo(f.hwnd, 0)
			for _, o := range fl.options {
				a.comboAdd(fl.hwnd, o)
			}
			w.SendMessage(fl.hwnd, w.CB_SETCURSEL, uintptr(fl.choice), 0)
			w.MoveWindow(fl.hwnd, x0, top, fw, a.px(300))
		case fieldStatic:
			fl.hwnd = a.control(f.hwnd, "STATIC", fl.value, 0, w.SS_LEFT|w.SS_NOPREFIX|w.SS_ENDELLIPSIS, 0)
			if fl.bold {
				w.SendMessage(fl.hwnd, w.WM_SETFONT, a.fontBold, 1)
			}
			w.MoveWindow(fl.hwnd, x0, top+a.px(4), fw, a.px(20))
		case fieldCheck:
			fl.hwnd = a.control(f.hwnd, "BUTTON", noMnemonic(fl.value), 300+i, w.WS_TABSTOP|w.BS_AUTOCHECKBOX, 0)
			if fl.checked {
				w.SendMessage(fl.hwnd, w.BM_SETCHECK, 1, 0)
			}
			w.MoveWindow(fl.hwnd, x0, top+a.px(2), fw, a.px(22))
		case fieldList:
			fl.hwnd = a.control(f.hwnd, "LISTBOX", "", 300+i, w.WS_TABSTOP|w.WS_VSCROLL|w.WS_HSCROLL|w.LBS_NOTIFY|w.LBS_NOINTEGRALHEIGHT,
				w.WS_EX_CLIENTEDGE)
			for _, it := range fl.items {
				w.SendMessage(fl.hwnd, w.LB_ADDSTRING, 0, uintptrOf(w.Str(it)))
			}
			w.SendMessage(fl.hwnd, 0x0194 /* LB_SETHORIZONTALEXTENT */, uintptr(a.px(2000)), 0)
			if len(fl.items) > 0 {
				w.SendMessage(fl.hwnd, w.LB_SETCURSEL, 0, 0)
			}
			if fl.label == "" {
				x0, fw = m, cw-2*m
			}
			w.MoveWindow(fl.hwnd, x0, top, fw, a.fieldHeight(fl))
		case fieldCustom:
			fl.hwnd = fl.build(f, x0, top, fw)
		case fieldButton:
			bw := a.px(fl.width)
			if fl.width == 0 {
				bw = a.px(220)
			}
			fl.hwnd = a.control(f.hwnd, "BUTTON", noMnemonic(fl.value), 300+i, w.WS_TABSTOP|w.BS_PUSHBUTTON, 0)
			w.MoveWindow(fl.hwnd, x0, top-a.px(2), bw, a.px(28))
		default:
			style := uint32(w.WS_TABSTOP | w.ES_AUTOHSCROLL)
			switch fl.kind {
			case fieldPassword:
				style |= w.ES_PASSWORD
			case fieldNumber:
				style |= w.ES_NUMBER
				fw = a.px(90)
			}
			fl.hwnd = a.control(f.hwnd, "EDIT", fl.value, 0, style, w.WS_EX_CLIENTEDGE)
			if fl.cue != "" {
				w.SendMessage(fl.hwnd, w.EM_SETCUEBANNER, 1, uintptrOf(w.Str(fl.cue)))
			}
			w.MoveWindow(fl.hwnd, x0, top, fw, rowH)
		}
		if first == 0 && fl.kind != fieldStatic {
			first = fl.hwnd
		}
		top += a.fieldHeight(fl) + gap
	}
	bx := cw - m
	for i := len(f.buttons) - 1; i >= 0; i-- {
		b := f.buttons[i]
		style := uint32(w.WS_TABSTOP | w.BS_PUSHBUTTON)
		if b.primary {
			style = w.WS_TABSTOP | w.BS_DEFPUSHBUTTON
		}
		bw := a.px(b.width)
		if b.width == 0 {
			bw = a.px(100)
		}
		bx -= bw
		b.hwnd = a.control(f.hwnd, "BUTTON", noMnemonic(b.text), 100+i, style, 0)
		w.MoveWindow(b.hwnd, bx, rc.Bottom-m-a.px(28), bw, a.px(28))
		bx -= a.px(8)
		if first == 0 && b.primary {
			first = b.hwnd
		}
	}

	if f.onShow != nil {
		f.onShow(f)
	}
	w.EnableWindow(owner, false)
	w.ShowWindow(f.hwnd, w.SW_SHOW)
	if first != 0 {
		w.SetFocus(first)
		w.SendMessage(first, 0x00B1 /* EM_SETSEL */, 0, ^uintptr(0))
	}
	var msg w.MSG
	for !f.done {
		if !w.GetMessage(&msg) {
			w.PostQuitMessage(0) // the application is closing: let the main loop see it
			break
		}
		if w.IsDialogMessage(f.hwnd, &msg) {
			continue
		}
		w.TranslateMessage(&msg)
		w.DispatchMessage(&msg)
	}
	if f.onClose != nil {
		f.onClose()
	}
	w.EnableWindow(owner, true)
	w.DestroyWindow(f.hwnd)
	w.SetForegroundWindow(owner)
	return f.pressed
}

// fieldHeight is the height of a field row.
func (a *app) fieldHeight(fl *formField) int32 {
	if fl.kind == fieldList {
		return a.px(18*max(fl.rows, 3) + 4)
	}
	return a.px(24)
}

// promptURL asks for an address; ok is false when cancelled.
func (a *app) promptURL(title, label, initial string) (string, bool) {
	f := &form{title: title, intro: label, fields: []*formField{{label: "Address:", value: initial}},
		buttons: []*formButton{{text: "OK", primary: true}, {text: "Cancel"}}}
	var value string
	f.buttons[0].action = func(f *form) bool { value = f.text(0); return true }
	if a.runForm(f) != 0 {
		return "", false
	}
	return value, true
}
