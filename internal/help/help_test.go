package help

import (
	"regexp"
	"strings"
	"testing"
)

func TestTopics(t *testing.T) {
	placeholder := regexp.MustCompile(`\{[A-Z]+\}`)
	for _, p := range []string{Windows, MacOS, Linux} {
		topics := Topics(p)
		if len(topics) != 11 || topics[0].Title != "General" || !strings.HasPrefix(topics[0].Body, "imon - Internet & website availability monitor") {
			t.Fatal(p, len(topics), topics[0].Title)
		}
		for _, tp := range topics {
			if m := placeholder.FindString(tp.Body); m != "" {
				t.Fatalf("%s / %s: %s left", p, tp.Title, m)
			}
			if strings.Contains(tp.Body, "127.0.0.1") {
				t.Fatalf("%s / %s: a test address", p, tp.Title)
			}
		}
		if tp, ok := Find(p, "examples"); !ok || !strings.Contains(tp.Body, "Not checked: imon was closed") {
			t.Fatal(p, "examples")
		}
		if !strings.Contains(Text(p), "Troubleshooting") {
			t.Fatal(p, "text")
		}
	}
	win := Text(Windows)
	for _, want := range []string{`%AppData%\imon`, "imon.exe --background", "/VERYSILENT", "Help: General"} {
		if !strings.Contains(win, want) {
			t.Fatal("windows guide without", want)
		}
	}
	if mac := Text(MacOS); !strings.Contains(mac, "~/Library/Application Support/imon") || strings.Contains(mac, "imon.exe --quit") {
		t.Fatal("macOS guide")
	}
	if lin := Text(Linux); !strings.Contains(lin, "systemctl --user") || !strings.Contains(lin, "~/.config/imon") {
		t.Fatal("Linux guide")
	}
	if _, ok := Find(Linux, "nothing like this"); ok {
		t.Fatal("unknown topic found")
	}
	if Topics("bogus")[1].Title != "Starting and stopping" {
		t.Fatal("unknown platform")
	}
}

func TestGuidePDF(t *testing.T) {
	for _, p := range []string{Windows, MacOS, Linux} {
		data := PDF(p)
		if !strings.HasPrefix(string(data), "%PDF-1.4") || !strings.Contains(string(data), "/Outlines") ||
			strings.Count(string(data), "/Subtype /Link") != 11 || !strings.Contains(string(data), "(Contents)") {
			t.Fatal(p, len(data))
		}
	}
}
