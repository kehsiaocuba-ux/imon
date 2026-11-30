//go:build darwin

package webui

import (
	"os"
	"strings"
	"testing"
)

func TestLaunchAgent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if on, _ := autostart(nil); on {
		t.Fatal("on without a LaunchAgent")
	}
	yes, no := true, false
	if on, err := autostart(&yes); err != nil || !on {
		t.Fatal(on, err)
	}
	b, _ := os.ReadFile(launchAgentPath())
	if !strings.Contains(string(b), "<string>--background</string>") || !strings.Contains(string(b), "<key>RunAtLoad</key>") {
		t.Fatal(string(b))
	}
	if on, err := autostart(&no); err != nil || on {
		t.Fatal(on, err)
	}
	if p := launchAgent("/Applications/imon.app/Contents/MacOS/imon"); !strings.Contains(p, "<string>/Applications/imon.app</string>") || !strings.Contains(p, "<string>-g</string>") {
		t.Fatal(p)
	}
}
