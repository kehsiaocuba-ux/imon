package pdf

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// GuideSection is one chapter of the guide: a title and preformatted text
// (examples keep their columns, so it is set in a fixed-width font).
type GuideSection struct {
	Title string
	Body  string
}

// Guide layout: Courier at bodySize (a character is 0.6 of it wide).
const (
	guideBodySize = 8.5
	guideLeading  = 10.6
)

// RenderGuide builds the PDF of the guide: a cover, the table of contents
// (with links to the chapters and page numbers) and one chapter per
// section, each starting on a new page; PDF readers also show the chapters
// as bookmarks.
func RenderGuide(title, subtitle string, lines []string, sections []GuideSection) []byte {
	doc := New(title)
	// cover
	doc.NewPage()
	doc.Rect(0, PageH-200, PageW, 200, Color{0.12, 0.43, 0.92})
	doc.Write(Margin+20, PageH-110, title, "F2", 36, Color{1, 1, 1})
	doc.Write(Margin+22, PageH-145, subtitle, "F1", 15, Color{1, 1, 1})
	y := PageH - 250
	for _, l := range lines {
		doc.Write(Margin+22, y, l, "F1", 12, Black)
		y -= 20
	}
	// the table of contents, filled in once the chapters are laid out
	doc.NewPage()
	tocPage := doc.PageCount() - 1
	starts := make([]int, len(sections))
	for i, sec := range sections {
		doc.NewPage()
		starts[i] = doc.PageCount() - 1
		doc.Bookmark(fmt.Sprintf("%d. %s", i+1, sec.Title), starts[i])
		doc.chapterHeading(fmt.Sprintf("%d. %s", i+1, sec.Title))
		doc.preformatted(sec.Body)
	}
	top := PageH - Margin - 10
	doc.WriteOn(tocPage, Margin, top, "Contents", "F2", 22, Black)
	y = top - 40
	for i, sec := range sections {
		label := fmt.Sprintf("%2d.  %s", i+1, sec.Title)
		pageNo := fmt.Sprint(starts[i] + 1)
		width := 96 // characters of the line, dots included
		dots := width - utf8.RuneCountInString(label) - len(pageNo) - 2
		line := label + " " + strings.Repeat(".", max(dots, 3)) + " " + pageNo
		doc.WriteOn(tocPage, Margin+10, y, line, "F3", 11, Black)
		doc.Link(tocPage, Margin+5, y-4, Margin+15+float64(utf8.RuneCountInString(line))*11*courierChar, y+11, starts[i])
		y -= 22
	}
	doc.WriteOn(tocPage, Margin+10, y-14, "Click a chapter to open it; PDF readers also list the chapters as bookmarks.", "F1", 9, Grey)
	return doc.Build()
}

// chapterHeading writes the title of a chapter at the top of the page.
func (d *Document) chapterHeading(title string) {
	d.Rect(Margin, d.Y-30, PageW-2*Margin, 30, HeaderBG)
	d.Write(Margin+10, d.Y-21, title, "F2", 16, Black)
	d.Line(Margin, d.Y-30, PageW-Margin, d.Y-30, Rule, 0.8)
	d.Y -= 44
}

// preformatted writes text line by line in a fixed-width font, wrapping
// the lines too long for the page (continued with the same indentation);
// a title underlined with "=" at the top is left out (the chapter heading
// shows it); lines in capitals are bold (the headings of the text).
func (d *Document) preformatted(text string) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) >= 2 && strings.Trim(lines[1], "=") == "" && lines[1] != "" {
		lines = lines[2:]
		for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
			lines = lines[1:]
		}
	}
	usable := PageW - 2*Margin - 10
	maxChars := int(usable / (guideBodySize * courierChar))
	for _, line := range lines {
		font := "F3"
		if isHeading(line) {
			font = "F4"
		}
		runes := []rune(line)
		indent := len(runes) - len([]rune(strings.TrimLeft(line, " ")))
		first := true
		for first || len(runes) > 0 {
			part := runes
			if len(part) > maxChars {
				cut := maxChars
				for k := maxChars; k > maxChars/2; k-- { // at a space when possible
					if part[k] == ' ' {
						cut = k
						break
					}
				}
				part = runes[:cut]
			}
			runes = runes[len(part):]
			if !first {
				part = append([]rune(strings.Repeat(" ", min(indent+4, maxChars/2))), []rune(strings.TrimLeft(string(part), " "))...)
			}
			if d.Y-guideLeading < Margin+10 {
				d.NewPage()
			}
			d.Y -= guideLeading
			d.Write(Margin+5, d.Y, string(part), font, guideBodySize, Black)
			first = false
		}
	}
}

// isHeading: a line in capitals at the start of the line ("QUICK START").
func isHeading(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || line[0] == ' ' || len(t) < 4 || strings.ContainsAny(t, "$>=") {
		return false
	}
	letters := 0
	for _, r := range t {
		if r >= 'a' && r <= 'z' {
			return false
		}
		if r >= 'A' && r <= 'Z' {
			letters++
		}
	}
	return letters >= 3
}
