//go:build darwin

package webui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/icon"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	"github.com/kehsiaocuba-ux/imon/internal/tray"
)

// On macOS imon is an app (imon.app) that lives in the menu bar, top right
// of the screen: the icon shows the state and its menu opens the window
// (shown by the web browser), checks now, or quits. "Start imon at login"
// is a LaunchAgent in ~/Library/LaunchAgents.

// menu bar commands
const (
	menuState = iota + 1
	menuOpen
	menuCheck
	menuLogin
	menuNotify
	menuQuit
)

// open shows the window of the running imon, or runs imon (with its menu
// bar icon) in this process.
func open(dataDir string, noBrowser, background bool) int {
	if info, ok := readInfo(dataDir); ok && running(info) {
		if !background && !noBrowser {
			openBrowser(windowURL(info))
		}
		return 0
	}
	return runApp(dataDir, background || noBrowser)
}

func runApp(dataDir string, background bool) int {
	in, isRunning, err := startServer(dataDir, false)
	if err != nil {
		alertDialog("imon could not start: " + err.Error())
		return 1
	}
	if isRunning { // started at the same moment by someone else
		if info, err := waitWindow(dataDir); err == nil && !background {
			openBrowser(windowURL(info))
		}
		return 0
	}
	if _, err := autostart(nil); err == nil {
		refreshLaunchAgent() // the app may have been moved or updated
	}
	if !background {
		openBrowser(windowURL(in.info))
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	var reason atomic.Value
	reason.Store(monitor.StopClosed)
	if !tray.Available { // a build without the menu bar icon (made without cgo)
		select {
		case sig := <-signals:
			reason.Store(stopReason(sig))
		case <-in.srv.Quit:
		}
		in.stop(reason.Load().(string))
		return 0
	}
	go func() { // "Stop imon" in the window, or the system logs out
		select {
		case sig := <-signals:
			reason.Store(stopReason(sig))
		case <-in.srv.Quit:
		}
		tray.Quit()
	}()
	go func() { // keep the icon up to date
		var v uint64
		last := ""
		for {
			v = in.srv.Wait(v, 30*time.Second)
			status, line, tip := in.srv.Summary()
			if key := fmt.Sprint(status, line); key != last {
				last = key
				tray.SetStatus(line, tip, icon.StatusPNG(36, status))
			}
		}
	}()
	login, _ := autostart(nil)
	items := []tray.Item{
		{ID: menuState, Title: "imon - loading your history...", Kind: tray.Label},
		{Kind: tray.Separator},
		{ID: menuOpen, Title: "Open imon"},
		{ID: menuCheck, Title: "Check all now"},
		{Kind: tray.Separator},
		{ID: menuLogin, Title: "Start imon at login", Kind: tray.Checkbox, Checked: login},
		{ID: menuNotify, Title: "Notify me when the internet or a website goes down", Kind: tray.Checkbox, Checked: in.core.Settings().Notifications},
		{Kind: tray.Separator},
		{ID: menuQuit, Title: "Quit imon (stop monitoring)"},
	}
	tray.Run(icon.StatusPNG(36, icon.StatusUnknown), items, func(id int) {
		switch id {
		case menuOpen:
			openBrowser(windowURL(in.info))
		case menuCheck:
			in.core.RunCheck(nil, false)
		case menuLogin:
			on, _ := autostart(nil)
			on = !on
			if now, err := autostart(&on); err == nil {
				tray.SetChecked(menuLogin, now)
			}
		case menuNotify:
			on := !in.core.Settings().Notifications
			if in.core.SetNotifications(on) == nil {
				tray.SetChecked(menuNotify, on)
			}
		case menuQuit:
			tray.Quit()
		}
	})
	in.stop(reason.Load().(string))
	return 0
}

// desktopNotify shows an alert in the macOS notifications.
func desktopNotify(a service.Alert) {
	q := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ").Replace(s) + `"`
	}
	script := "display notification " + q(a.Text) + " with title " + q("imon") + " subtitle " + q(a.Title)
	cmd := exec.Command("/usr/bin/osascript", "-e", script)
	if cmd.Start() == nil {
		go cmd.Wait() //nolint:errcheck
	}
}

// alertDialog shows a message when there is no window yet.
func alertDialog(text string) {
	exec.Command("/usr/bin/osascript", "-e", `display alert "imon" message `+`"`+strings.ReplaceAll(text, `"`, `'`)+`"`).Run() //nolint:errcheck
	fmt.Fprintln(os.Stderr, "imon:", text)
}

// --- start at login (LaunchAgent) --------------------------------------------------------

func launchAgentPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel+".plist")
}

// autostart reports (enable == nil) or changes whether imon starts at login.
func autostart(enable *bool) (bool, error) {
	path := launchAgentPath()
	if enable != nil {
		if *enable {
			exe, err := os.Executable()
			if err != nil {
				return false, err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return false, err
			}
			if err := os.WriteFile(path, []byte(launchAgent(exe)), 0o644); err != nil {
				return false, err
			}
		} else if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	_, err := os.Stat(path)
	return err == nil, nil
}

// refreshLaunchAgent rewrites the start at login with the current location of imon.
func refreshLaunchAgent() {
	on := true
	autostart(&on) //nolint:errcheck
}

func firstRunOnChromeOS(string) {}
