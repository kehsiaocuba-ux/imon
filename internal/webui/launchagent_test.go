package webui

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestLaunchAgentPlist(t *testing.T) {
	for exe, want := range map[string][]string{
		"/Applications/imon.app/Contents/MacOS/imon": {"/usr/bin/open", "-g", "-a", "/Applications/imon.app", "--args", "--background"},
		"/Users/me/bin/imon & co/imon":               {"/Users/me/bin/imon & co/imon", "--background"},
	} {
		p := launchAgent(exe)
		var doc struct {
			Dict struct {
				Keys  []string `xml:"key"`
				Array struct {
					Strings []string `xml:"string"`
				} `xml:"array"`
			} `xml:"dict"`
		}
		if err := xml.Unmarshal([]byte(p[strings.Index(p, "<plist"):]), &doc); err != nil {
			t.Fatal(err, p)
		}
		if strings.Join(doc.Dict.Array.Strings, "|") != strings.Join(want, "|") || strings.Join(doc.Dict.Keys, ",") != "Label,ProgramArguments,RunAtLoad,ProcessType" {
			t.Fatalf("%q %q", doc.Dict.Array.Strings, doc.Dict.Keys)
		}
	}
}
