//go:build !windows && !darwin

package webui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/service"
)

// On Linux and Chromebooks imon runs in the background ("imon serve", often
// started by systemd) and its window is shown by the web browser.

// open shows the window of the running imon, starting it first if needed.
func open(dataDir string, noBrowser, background bool) int {
	info, ok := readInfo(dataDir)
	if !ok || !running(info) {
		if err := startBackground(dataDir); err != nil {
			fmt.Fprintln(os.Stderr, "imon:", err)
			return 1
		}
		var err error
		if info, err = waitWindow(dataDir); err != nil {
			fmt.Fprintln(os.Stderr, "imon:", err)
			return 1
		}
	}
	if background {
		return 0
	}
	u := windowURL(info)
	if noBrowser || !openBrowser(u) {
		fmt.Println("imon runs. Open this address in your web browser:")
		fmt.Println("  " + u)
		if IsChromeOS() {
			fmt.Printf("(If it does not open: Settings > About ChromeOS > Developers > Linux development environment >\n Port forwarding, add port %d; or use http://penguin.linux.test:%d/?key=%s)\n", info.Port, info.Port, info.Key)
		}
	}
	return 0
}

// startBackground starts "imon serve": through the automatic start
// (systemd) when it is enabled, otherwise as a background process.
func startBackground(dataDir string) error {
	if dataDir == monitor.DefaultDataDir() {
		if on, err := autostart(nil); err == nil && on {
			if exec.Command("systemctl", "--user", "start", "imon.service").Run() == nil {
				return nil
			}
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer devnull.Close()
	cmd := exec.Command(exe, "serve", "--data", dataDir)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = devnull, devnull, devnull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // keeps running when the launcher ends
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot start imon: %w", err)
	}
	return cmd.Process.Release()
}

// desktopNotify shows an alert as a system notification (notify-send; on a
// Chromebook it appears in ChromeOS's notifications).
func desktopNotify(a service.Alert) {
	path, err := exec.LookPath("notify-send")
	if err != nil {
		return
	}
	args := []string{"--app-name=imon", "--icon=imon"}
	if a.Down {
		args = append(args, "--urgency=critical")
	}
	cmd := exec.Command(path, append(args, "imon: "+a.Title, a.Text)...)
	if cmd.Start() == nil {
		go cmd.Wait() //nolint:errcheck
	}
}

// --- automatic start (systemd user service) -----------------------------------------------

const unitName = "imon.service"

var errNoAutostart = errors.New("the automatic start is not available here")

// autostart reports (enable == nil) or changes whether imon starts when
// Linux starts. It needs systemd and the imon.service unit installed with imon.
func autostart(enable *bool) (bool, error) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false, errNoAutostart
	}
	found := false
	home, _ := os.UserHomeDir()
	for _, dir := range []string{"/usr/lib/systemd/user", "/lib/systemd/user", "/etc/systemd/user", filepath.Join(home, ".config/systemd/user")} {
		if _, err := os.Stat(filepath.Join(dir, unitName)); err == nil {
			found = true
		}
	}
	if !found {
		return false, errNoAutostart
	}
	if enable != nil {
		action := "disable"
		if *enable {
			action = "enable"
		}
		out, err := exec.Command("systemctl", "--user", action, unitName).CombinedOutput()
		if err != nil {
			return false, fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
	}
	out, _ := exec.Command("systemctl", "--user", "is-enabled", unitName).Output()
	return strings.TrimSpace(string(out)) == "enabled", nil
}

// firstRunOnChromeOS turns the automatic start on the first time imon runs
// on a Chromebook: monitoring then resumes whenever Linux starts.
func firstRunOnChromeOS(dataDir string) {
	marker := filepath.Join(dataDir, ".autostart-set")
	if _, err := os.Stat(marker); err == nil {
		return
	}
	on := true
	if _, err := autostart(&on); err == nil {
		os.WriteFile(marker, []byte("automatic start turned on at the first start; change it in the imon menu\n"), 0o644) //nolint:errcheck
	}
}
