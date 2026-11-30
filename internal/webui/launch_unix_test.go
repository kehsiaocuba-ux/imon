//go:build linux

package webui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// a fake systemctl that keeps the enabled state in a file
const fakeSystemctl = `#!/bin/sh
state="$HOME/enabled"
echo "$@" >> "$HOME/calls"
case "$2" in
  enable) touch "$state" ;;
  disable) rm -f "$state" ;;
  is-enabled) if [ -f "$state" ]; then echo enabled; else echo disabled; exit 1; fi ;;
esac
`

func TestAutostartWithSystemd(t *testing.T) {
	home := t.TempDir()
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "systemctl"), []byte(fakeSystemctl), 0o755)
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := autostart(nil); err == nil {
		if _, err := os.Stat("/usr/lib/systemd/user/imon.service"); err != nil {
			t.Fatal("offered without the imon.service unit")
		}
	}
	os.MkdirAll(filepath.Join(home, ".config/systemd/user"), 0o755)
	os.WriteFile(filepath.Join(home, ".config/systemd/user/imon.service"), []byte("[Service]\n"), 0o644)
	if on, err := autostart(nil); err != nil || on {
		t.Fatal(on, err)
	}
	yes, no := true, false
	if on, err := autostart(&yes); err != nil || !on {
		t.Fatal(on, err)
	}
	if on, _ := autostart(nil); !on {
		t.Fatal("not enabled")
	}
	if on, err := autostart(&no); err != nil || on {
		t.Fatal(on, err)
	}
	calls, _ := os.ReadFile(filepath.Join(home, "calls"))
	if !strings.Contains(string(calls), "--user enable imon.service") {
		t.Fatal(string(calls))
	}
	// first start on a Chromebook: turned on once, then left to the user
	dir := t.TempDir()
	firstRunOnChromeOS(dir)
	if on, _ := autostart(nil); !on {
		t.Fatal("first run did not turn it on")
	}
	autostart(&no)
	firstRunOnChromeOS(dir)
	if on, _ := autostart(nil); on {
		t.Fatal("the user's choice was overridden")
	}
}
