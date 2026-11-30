//go:build !windows

package monitor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// BootTime is when the computer started (zero when unknown).
func BootTime() time.Time {
	// Linux: "btime" in /proc/stat
	if b, err := os.ReadFile("/proc/stat"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Fields(l); len(f) == 2 && f[0] == "btime" {
				if sec, err := strconv.ParseInt(f[1], 10, 64); err == nil {
					return time.Unix(sec, 0)
				}
			}
		}
	}
	// macOS and BSD: sysctl kern.boottime ("{ sec = 1700000000, usec = 0 } ...")
	if out, err := exec.Command("/usr/sbin/sysctl", "-n", "kern.boottime").Output(); err == nil {
		s := string(out)
		if i := strings.Index(s, "sec = "); i >= 0 {
			f := strings.FieldsFunc(s[i+6:], func(r rune) bool { return r < '0' || r > '9' })
			if len(f) > 0 {
				if sec, err := strconv.ParseInt(f[0], 10, 64); err == nil {
					return time.Unix(sec, 0)
				}
			}
		}
	}
	return time.Time{}
}

// processNames lists the programs running (command names).
func processNames() []string {
	var out []string
	if dirs, err := filepath.Glob("/proc/[0-9]*/comm"); err == nil && len(dirs) > 0 {
		for _, d := range dirs {
			if b, err := os.ReadFile(d); err == nil {
				out = append(out, strings.TrimSpace(string(b)))
			}
		}
		return out
	}
	if b, err := exec.Command("/bin/ps", "-axco", "command").Output(); err == nil { // macOS
		for _, l := range strings.Split(string(b), "\n")[1:] {
			if l = strings.TrimSpace(l); l != "" {
				out = append(out, l)
			}
		}
	}
	return out
}

// localBlock tells whether errno means this computer refused the connection.
// unreachable tells whether errno means there is no route.
func unreachable(errno syscall.Errno) bool {
	return errno == syscall.ENETUNREACH || errno == syscall.EHOSTUNREACH || errno == syscall.ENETDOWN
}

func localBlock(errno syscall.Errno) bool { return errno == syscall.EACCES || errno == syscall.EPERM }
