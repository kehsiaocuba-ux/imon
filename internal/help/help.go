// Package help is imon's guide: how to run and administer the app and the
// command line, with examples and their output. The Windows window shows it
// (Help > General), the macOS / Chromebook / Linux window too (Menu > Help),
// and "imon-cli guide" prints it.
package help

import (
	"runtime"
	"strings"

	"github.com/kehsiaocuba-ux/imon/internal/pdf"
	"github.com/kehsiaocuba-ux/imon/internal/version"
)

// Platforms of the guide.
const (
	Windows = "windows"
	MacOS   = "macos"
	Linux   = "linux" // Chromebooks and Linux
)

// Topic is one page of the guide.
type Topic struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// Current is the platform imon runs on.
func Current() string {
	switch runtime.GOOS {
	case "windows":
		return Windows
	case "darwin":
		return MacOS
	}
	return Linux
}

// Topics is the guide for platform (Windows, MacOS or Linux), "General" first.
func Topics(platform string) []Topic { return TopicsFor(platform, version.Version) }

// TopicsFor is the guide of version ver (the release tool builds it).
func TopicsFor(platform, ver string) []Topic {
	vars, ok := platforms[platform]
	if !ok {
		platform, vars = Linux, platforms[Linux]
	}
	start, menus, admin, trouble := startLinux, menusOther, adminLinux, troubleLinux
	switch platform {
	case Windows:
		start, menus, admin, trouble = startWindows, menusWindows, adminWindows, troubleWindows
	case MacOS:
		start, admin, trouble = startMac, adminMac, troubleMac
	}
	cli := strings.Replace(cliTopic, "{UNDERLINE}", strings.Repeat("=", len("Command line ()")+len(vars["CLI"])), 1)
	pages := []Topic{
		{"General", general},
		{"Starting and stopping", start},
		{"The window", strings.Replace(window, "{MENUS}", menus, 1)},
		{"Checks and missed checks", checks},
		{"Reports and exports", reports},
		{"Email", email},
		{"Scheduled reports", schedules},
		{"Command line", cli},
		{"Command line examples", cliExamples},
		{"Administration", adminCommon + admin},
		{"Troubleshooting", strings.Replace(trouble2, "{TROUBLEPLAT}", trouble, 1)},
	}
	repl := []string{"{VERSION}", ver}
	for k, v := range vars {
		repl = append(repl, "{"+k+"}", v)
	}
	r := strings.NewReplacer(repl...)
	for i := range pages {
		pages[i].Body = strings.TrimRight(r.Replace(pages[i].Body), "\n") + "\n"
	}
	return pages
}

// Find returns the topic whose title starts with name (any case), else
// the first one that has it ("examples": Command line examples), or false.
func Find(platform, name string) (Topic, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return Topic{}, false
	}
	topics := Topics(platform)
	for _, t := range topics {
		if strings.HasPrefix(strings.ToLower(t.Title), name) {
			return t, true
		}
	}
	for _, t := range topics {
		if strings.Contains(strings.ToLower(t.Title), name) {
			return t, true
		}
	}
	return Topic{}, false
}

// Text is the whole guide as plain text.
func Text(platform string) string {
	var b strings.Builder
	for i, t := range Topics(platform) {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(t.Body)
	}
	return b.String()
}

// PlatformName names a platform for people.
func PlatformName(platform string) string {
	switch platform {
	case Windows:
		return "Windows"
	case MacOS:
		return "macOS"
	}
	return "Chromebooks and Linux"
}

// PDF is the guide as a PDF: a cover, the table of contents and one
// chapter per topic (installed with imon as imon-guide.pdf).
func PDF(platform string) []byte { return PDFFor(platform, version.Version) }

// PDFFor is the guide of version ver as a PDF.
func PDFFor(platform, ver string) []byte {
	var sections []pdf.GuideSection
	for _, t := range TopicsFor(platform, ver) {
		sections = append(sections, pdf.GuideSection{Title: t.Title, Body: t.Body})
	}
	return pdf.RenderGuide("imon guide", "Internet & website availability monitor - version "+ver+" - "+PlatformName(platform),
		[]string{
			"How to run and administer imon: the app (the window) and the command line (imon-cli),",
			"with examples and their output.",
			"",
			"The same guide is in imon: " + map[bool]string{true: "Help > General (F1).", false: "Menu > Help (F1)."}[platform == Windows],
			"In a terminal: imon-cli guide.",
			"",
			"https://github.com/kehsiaocuba-ux/imon",
		}, sections)
}
