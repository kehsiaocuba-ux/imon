//go:build windows

package gui

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync"

	"github.com/kehsiaocuba-ux/imon/internal/icon"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

// imon lives in the notification area (the tray, next to the clock): closing
// the window hides it and monitoring goes on; the icon shows the state
// (green: all good, amber: a website is down, red: the internet is down) and
// its menu opens the window or exits imon. With "Start imon when Windows
// starts" it runs in the background from the moment the user signs in.

const (
	msgTray      = w.WM_APP + 70 // notification area icon events
	msgAlert     = w.WM_APP + 71 // show the queued alerts (from a goroutine)
	msgShowMain  = w.WM_APP + 72 // another "imon.exe" asks to show the window
	msgQuitApp   = w.WM_APP + 73 // "imon.exe --quit" (installer, uninstaller)
	trayIconID   = 1
	runKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName = "imon"
)

// tray menu commands
const (
	trayOpen = 1 + iota
	trayCheck
	trayStartup
	trayNotifications
	trayExit
)

type trayState struct {
	added    bool
	icons    map[icon.Status]uintptr
	status   icon.Status
	tip      string
	created  uint32 // the "TaskbarCreated" message (Explorer restarted)
	mu       sync.Mutex
	alerts   []service.Alert
	exiting  bool
	hintDone bool
}

// startupCommand is what Windows runs at sign-in: imon in the background.
func startupCommand() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return `"` + exe + `" --background`
}

// startsWithWindows reports whether imon starts when the user signs in.
func startsWithWindows() bool {
	v, err := w.RegGetString(w.HKEY_CURRENT_USER, runKey, runValueName)
	return err == nil && v != ""
}

// setStartWithWindows turns the start at sign-in on or off (the installer
// writes the same registry value).
func setStartWithWindows(on bool) error {
	if !on {
		return w.RegDeleteValue(w.HKEY_CURRENT_USER, runKey, runValueName)
	}
	return w.RegSetString(w.HKEY_CURRENT_USER, runKey, runValueName, startupCommand())
}

func (a *app) initTray() {
	t := &a.tray
	t.created = w.RegisterWindowMessage("TaskbarCreated")
	size := int(w.GetSystemMetrics(w.SM_CXSMICON))
	if size <= 0 {
		size = 16
	}
	t.icons = map[icon.Status]uintptr{}
	for _, s := range []icon.Status{icon.StatusOK, icon.StatusWarning, icon.StatusDown, icon.StatusUnknown} {
		t.icons[s] = w.IconFromDIB(icon.StatusDIB(size, s), size)
	}
	t.status, t.tip = icon.StatusUnknown, "imon - loading your history..."
	a.addTrayIcon()
	// keep the registry value up to date when imon was moved or updated
	if startsWithWindows() {
		if err := setStartWithWindows(true); err != nil {
			log.Printf("imon: start with Windows: %v", err)
		}
	}
}

func (a *app) trayData() *w.NOTIFYICONDATAW {
	d := &w.NOTIFYICONDATAW{HWnd: a.hwnd, UID: trayIconID}
	return d
}

func (a *app) addTrayIcon() {
	t := &a.tray
	d := a.trayData()
	d.UFlags = w.NIF_MESSAGE | w.NIF_ICON | w.NIF_TIP
	d.UCallbackMessage = msgTray
	d.HIcon = t.icons[t.status]
	w.SetString(d.SzTip[:], t.tip)
	t.added = w.ShellNotifyIcon(w.NIM_ADD, d)
}

func (a *app) removeTrayIcon() {
	if a.tray.added {
		w.ShellNotifyIcon(w.NIM_DELETE, a.trayData())
		a.tray.added = false
	}
}

// updateTray shows the state of a new view in the icon and its tooltip.
func (a *app) updateTray(v *view) {
	t := &a.tray
	status := icon.StatusOK
	down, total := 0, len(v.siteRows)
	for _, r := range v.siteRows {
		if len(r) > 0 && r[0].Text == "DOWN" {
			down++
		}
	}
	switch {
	case v.banner.Tone == ToneBad:
		status = icon.StatusDown
	case v.banner.Tone != ToneGood:
		status = icon.StatusUnknown
	case down > 0:
		status = icon.StatusWarning
	}
	tip := "imon - " + v.banner.Title
	if total > 0 {
		tip += fmt.Sprintf("\n%d of %d website(s) up", total-down, total)
	}
	if status == t.status && tip == t.tip {
		return
	}
	t.status, t.tip = status, tip
	d := a.trayData()
	d.UFlags = w.NIF_ICON | w.NIF_TIP
	d.HIcon = t.icons[status]
	w.SetString(d.SzTip[:], tip)
	if !w.ShellNotifyIcon(w.NIM_MODIFY, d) {
		a.addTrayIcon()
	}
}

// balloon shows a notification next to the icon.
func (a *app) balloon(title, text string, warning bool) {
	d := a.trayData()
	d.UFlags = w.NIF_INFO
	w.SetString(d.SzInfoTitle[:], title)
	w.SetString(d.SzInfo[:], text)
	d.DwInfoFlags = w.NIIF_INFO
	if warning {
		d.DwInfoFlags = w.NIIF_WARNING
	}
	w.ShellNotifyIcon(w.NIM_MODIFY, d)
}

// queueAlert is called by the monitoring (any goroutine).
func (a *app) queueAlert(al service.Alert) {
	a.tray.mu.Lock()
	a.tray.alerts = append(a.tray.alerts, al)
	a.tray.mu.Unlock()
	w.PostMessage(a.hwnd, msgAlert, 0, 0)
}

func (a *app) showAlerts() {
	a.tray.mu.Lock()
	alerts := a.tray.alerts
	a.tray.alerts = nil
	a.tray.mu.Unlock()
	switch len(alerts) {
	case 0:
		return
	case 1:
		a.balloon(alerts[0].Title, alerts[0].Text, alerts[0].Down)
	default: // one balloon: Windows shows only the last one anyway
		var lines []string
		down := false
		for _, al := range alerts {
			lines = append(lines, al.Title+": "+strings.ReplaceAll(al.Text, "\n", ", "))
			down = down || al.Down
		}
		a.balloon("imon", strings.Join(lines, "\n"), down)
	}
}

// trayEvent handles clicks on the icon.
func (a *app) trayEvent(lp uintptr) {
	switch uint32(lp & 0xffff) {
	case w.WM_LBUTTONUP, w.WM_LBUTTONDBLCLK, w.NIN_BALLOONUSERCLICK:
		a.showMain()
	case w.WM_RBUTTONUP, w.WM_CONTEXTMENU:
		a.trayMenu()
	}
}

func (a *app) trayMenu() {
	m := w.CreatePopupMenu()
	defer w.DestroyMenu(m)
	w.AppendMenu(m, w.MF_STRING, trayOpen, "Open imon")
	w.SetMenuDefaultItem(m, trayOpen)
	flags := uint32(w.MF_STRING)
	if !a.loaded {
		flags |= w.MF_GRAYED
	}
	w.AppendMenu(m, flags, trayCheck, "Check all now")
	w.AppendMenu(m, w.MF_SEPARATOR, 0, "")
	w.AppendMenu(m, w.MF_STRING, trayStartup, "Start imon when Windows starts")
	w.CheckMenuItem(m, trayStartup, startsWithWindows())
	w.AppendMenu(m, w.MF_STRING, trayNotifications, "Notify me when the internet or a website goes down")
	w.CheckMenuItem(m, trayNotifications, a.core.Settings().Notifications)
	w.AppendMenu(m, w.MF_SEPARATOR, 0, "")
	w.AppendMenu(m, w.MF_STRING, trayExit, "Exit imon (stop monitoring)")
	switch w.PopupMenuAtCursor(a.hwnd, m) {
	case trayOpen:
		a.showMain()
	case trayCheck:
		a.checkAll()
	case trayStartup:
		a.toggleStartup()
	case trayNotifications:
		a.toggleNotifications()
	case trayExit:
		a.exit(monitor.StopClosed)
	}
}

func (a *app) toggleStartup() {
	on := !startsWithWindows()
	if err := setStartWithWindows(on); err != nil {
		a.errorBox("The setting could not be changed: " + err.Error())
		return
	}
	w.CheckMenuItem(a.optionsMenu, idMenuStartup, on)
	if on {
		a.setStatus("imon now starts in the background when you sign in to Windows.")
	} else {
		a.setStatus("imon no longer starts with Windows.")
	}
}

func (a *app) toggleNotifications() {
	on := !a.core.Settings().Notifications
	if err := a.core.SetNotifications(on); err != nil {
		a.errorBox("The setting could not be saved: " + err.Error())
	}
	w.CheckMenuItem(a.optionsMenu, idMenuNotifications, on)
	if on {
		a.setStatus("imon tells you when the internet or one of your websites goes down or comes back.")
	} else {
		a.setStatus("Notifications are off.")
	}
}

// showMain brings the window back from the notification area.
func (a *app) showMain() {
	if w.IsIconic(a.hwnd) {
		w.ShowWindow(a.hwnd, w.SW_RESTORE)
	}
	w.ShowWindow(a.hwnd, w.SW_SHOW)
	w.SetForegroundWindow(a.hwnd)
	w.RedrawAll(a.hwnd)
}

// hideToTray hides the window (the close button); monitoring goes on.
func (a *app) hideToTray() {
	w.ShowWindow(a.hwnd, w.SW_HIDE)
	if !a.tray.added {
		a.addTrayIcon()
	}
	if !a.core.Settings().TrayNoteShown && !a.tray.hintDone {
		a.tray.hintDone = true
		a.balloon("imon keeps monitoring", "imon runs in the notification area. Click its icon to open it; right-click it to exit.", false)
		a.core.UpdateSettings(func(s *monitor.Settings) { s.TrayNoteShown = true }) //nolint:errcheck
	}
}

// exit stops monitoring and ends imon (menu Exit, tray menu, --quit);
// reason (monitor.Stop...) is why.
func (a *app) exit(reason string) {
	a.tray.exiting = true
	a.stopReason = reason // core.Shutdown records it when the window is gone (Run)
	a.removeTrayIcon()
	w.DestroyWindow(a.hwnd)
}
