package webui

import "strings"

// launchAgentLabel names imon's LaunchAgent (macOS start at login).
const launchAgentLabel = "io.github.kehsiaocuba-ux.imon"

// launchAgent is the plist that starts imon at login: the app through
// LaunchServices (like a double-click), or the plain program.
func launchAgent(exe string) string {
	args := []string{exe, "--background"}
	if i := strings.Index(exe, ".app/Contents/MacOS/"); i >= 0 {
		args = []string{"/usr/bin/open", "-g", "-a", exe[:i+4], "--args", "--background"}
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + launchAgentLabel + `</string>
	<key>ProgramArguments</key>
	<array>
`)
	for _, a := range args {
		b.WriteString("\t\t<string>" + xmlEscape(a) + "</string>\n")
	}
	b.WriteString(`	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>ProcessType</key>
	<string>Interactive</string>
</dict>
</plist>
`)
	return b.String()
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
