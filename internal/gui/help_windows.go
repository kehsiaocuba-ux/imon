//go:build windows

package gui

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/kehsiaocuba-ux/imon/internal/help"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

// The guide (Help > General, F1): the topics on the left, the text of the
// selected one on the right. It is a window of its own, so it can stay open
// next to imon.

const (
	helpClass  = "imonHelpWindow"
	idHelpList = 10 + iota
	idHelpText
	idHelpCopy
	idHelpClose
)

type helpWindow struct {
	hwnd, list, text, copyBtn, closeBtn uintptr
	font                                uintptr // fixed width: the examples have columns
	topics                              []help.Topic
}

func registerHelpClass(a *app) {
	w.RegisterClassEx(&w.WNDCLASSEXW{LpfnWndProc: w.NewCallback(helpProc), HInstance: a.inst,
		HIcon: w.LoadIcon(a.inst, 1, int(a.px(32))), HIconSm: w.LoadIcon(a.inst, 1, int(a.px(16))),
		HCursor: w.LoadCursor(w.IDC_ARROW), HbrBackground: w.COLOR_BTNFACE + 1, LpszClassName: w.Str(helpClass)})
}

// showHelp opens the guide at topic (0: General), or brings it to the front.
func (a *app) showHelp(topic int) {
	h := &a.help
	if h.hwnd == 0 {
		h.topics = help.Topics(help.Windows)
		width, height := a.px(1000), a.px(680)
		sw, sh := w.GetSystemMetrics(w.SM_CXSCREEN), w.GetSystemMetrics(w.SM_CYSCREEN)
		width, height = min(width, sw), min(height, sh-a.px(40))
		h.hwnd = w.CreateWindowEx(w.WS_EX_CONTROLPARENT, helpClass, "imon - Help", w.WS_OVERLAPPEDWINDOW|w.WS_CLIPCHILDREN,
			(sw-width)/2, (sh-height)/2, width, height, 0, 0, a.inst)
		if h.font == 0 {
			h.font = w.CreateFixedFont(-a.px(13), "Consolas")
		}
		ctl := func(class, text string, id int, style, ex uint32) uintptr {
			c := w.CreateWindowEx(ex, class, text, w.WS_CHILD|w.WS_VISIBLE|style, 0, 0, 10, 10, h.hwnd, uintptr(id), a.inst)
			w.SendMessage(c, w.WM_SETFONT, a.font, 1)
			return c
		}
		h.list = ctl("LISTBOX", "", idHelpList, w.WS_TABSTOP|w.WS_VSCROLL|w.LBS_NOTIFY|w.LBS_NOINTEGRALHEIGHT, w.WS_EX_CLIENTEDGE)
		for _, t := range h.topics {
			w.SendMessage(h.list, w.LB_ADDSTRING, 0, uintptr(unsafe.Pointer(w.Str(t.Title))))
		}
		h.text = ctl("EDIT", "", idHelpText, w.WS_TABSTOP|w.WS_VSCROLL|w.WS_HSCROLL|w.ES_MULTILINE|w.ES_READONLY|w.ES_AUTOVSCROLL|w.ES_AUTOHSCROLL,
			w.WS_EX_CLIENTEDGE)
		w.SendMessage(h.text, w.WM_SETFONT, h.font, 1)
		h.copyBtn = ctl("BUTTON", "Copy this topic", idHelpCopy, w.WS_TABSTOP|w.BS_PUSHBUTTON, 0)
		h.closeBtn = ctl("BUTTON", "Close", idHelpClose, w.WS_TABSTOP|w.BS_DEFPUSHBUTTON, 0)
		a.layoutHelp()
	}
	if topic < 0 || topic >= len(h.topics) {
		topic = 0
	}
	w.SendMessage(h.list, w.LB_SETCURSEL, uintptr(topic), 0)
	a.showHelpTopic(topic)
	if w.IsIconic(h.hwnd) {
		w.ShowWindow(h.hwnd, w.SW_RESTORE)
	} else {
		w.ShowWindow(h.hwnd, w.SW_SHOW)
	}
	w.SetForegroundWindow(h.hwnd)
	w.SetFocus(h.list)
}

func (a *app) showHelpTopic(i int) {
	h := &a.help
	if i < 0 || i >= len(h.topics) {
		return
	}
	text := strings.ReplaceAll(strings.ReplaceAll(h.topics[i].Body, "\r\n", "\n"), "\n", "\r\n") // an edit box needs CR LF
	w.SetWindowText(h.text, text)
	w.SetWindowText(h.hwnd, "imon - Help - "+h.topics[i].Title)
}

func (a *app) layoutHelp() {
	h := &a.help
	rc := w.GetClientRect(h.hwnd)
	m, gap, btnH := a.px(10), a.px(8), a.px(28)
	listW := a.px(210)
	bottom := rc.Bottom - m - btnH
	w.MoveWindow(h.list, m, m, listW, bottom-gap-m)
	w.MoveWindow(h.text, m+listW+gap, m, rc.Right-2*m-listW-gap, bottom-gap-m)
	w.MoveWindow(h.closeBtn, rc.Right-m-a.px(100), bottom, a.px(100), btnH)
	w.MoveWindow(h.copyBtn, rc.Right-m-a.px(100)-gap-a.px(130), bottom, a.px(130), btnH)
}

func helpProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	a := theApp
	if a == nil || a.help.hwnd != hwnd {
		return w.DefWindowProc(hwnd, msg, wp, lp)
	}
	h := &a.help
	switch msg {
	case w.WM_SIZE:
		a.layoutHelp()
		return 0
	case w.WM_GETMINMAXINFO:
		mmi := (*w.MINMAXINFO)(w.Ptr(lp))
		mmi.PtMinTrackSize = w.POINT{X: a.px(600), Y: a.px(400)}
		return 0
	case w.WM_CTLCOLORSTATIC: // the read-only text on white, like a page
		if lp == h.text {
			w.SetBkColor(wp, w.GetSysColor(w.COLOR_WINDOW))
			return a.white
		}
	case w.WM_COMMAND:
		switch int(w.LoWord(wp)) {
		case idHelpList:
			if w.HiWord(wp) == w.LBN_SELCHANGE {
				a.showHelpTopic(int(int32(w.SendMessage(h.list, w.LB_GETCURSEL, 0, 0))))
			}
		case idHelpCopy:
			w.SendMessage(h.text, w.EM_SETSEL, 0, ^uintptr(0))
			w.SendMessage(h.text, w.WM_COPY, 0, 0)
			w.SendMessage(h.text, w.EM_SETSEL, 0, 0)
			a.setStatus("The help topic was copied: paste it where you want.")
		case idHelpClose, w.IDCANCEL, w.IDOK:
			w.DestroyWindow(hwnd)
		}
		return 0
	case w.WM_HELP: // F1 in the guide: its first topic
		a.showHelp(0)
		return 1
	case w.WM_CLOSE:
		w.DestroyWindow(hwnd)
		return 0
	case w.WM_DESTROY:
		h.hwnd = 0
		return 0
	}
	return w.DefWindowProc(hwnd, msg, wp, lp)
}

// openGuidePDF opens the guide as PDF: imon-guide.pdf next to imon.exe
// (installed with it), or a copy made now in the temporary folder.
func (a *app) openGuidePDF() {
	path := ""
	if exe, err := os.Executable(); err == nil {
		path = filepath.Join(filepath.Dir(exe), "imon-guide.pdf")
	}
	if _, err := os.Stat(path); err != nil {
		path = filepath.Join(os.TempDir(), "imon-guide.pdf")
		if err := os.WriteFile(path, help.PDF(help.Windows), 0o644); err != nil {
			a.errorBox("The guide could not be saved: " + err.Error())
			return
		}
	}
	a.openFile(path, "the guide (a PDF file)")
}

// openFile opens a file with the program Windows uses for its type; when
// there is none, it says where the file is and shows it in Explorer.
func (a *app) openFile(path, what string) {
	if w.ShellOpen(a.hwnd, path) {
		return
	}
	a.errorBox("Windows has no program set up to open " + what + ".\n\nThe file is here:\n" + path +
		"\n\nIts folder opens now; you can copy the file or open it with another program.")
	w.ShowInExplorer(a.hwnd, path)
}

// openVideo opens the video of the command line examples installed next to
// imon.exe.
func (a *app) openVideo() {
	if exe, err := os.Executable(); err == nil {
		path := filepath.Join(filepath.Dir(exe), "imon-cli-examples.mp4")
		if _, err := os.Stat(path); err == nil {
			a.openFile(path, "the video (an MP4 file)")
			return
		}
	}
	a.errorBox("The video of the command line examples is installed with imon (imon-cli-examples.mp4 in its folder); " +
		"it is also in the download archives.")
}
