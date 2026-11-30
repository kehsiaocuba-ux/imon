// Package pdf is a minimal PDF writer (standard library only) plus the
// detailed-report and availability-report PDFs.
//
// Only what the reports need: landscape A4 pages, the built-in Helvetica /
// Courier fonts (no embedding required), text, lines, filled rectangles and
// page numbers. Table rows use Courier so column widths are exact.
package pdf

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

// Page geometry (A4 landscape, points).
const (
	PageW       = 842.0
	PageH       = 595.0
	Margin      = 36.0
	courierChar = 0.6 // Courier glyph width in em
)

var fonts = []struct{ key, name string }{{"F1", "Helvetica"}, {"F2", "Helvetica-Bold"}, {"F3", "Courier"}, {"F4", "Courier-Bold"}}

// Color is an RGB colour with components in [0, 1].
type Color [3]float64

// Colours used by the reports.
var (
	Green    = Color{0.04, 0.49, 0.16}
	Red      = Color{0.69, 0.0, 0.13}
	Orange   = Color{0.63, 0.35, 0.0}
	Grey     = Color{0.4, 0.4, 0.4}
	Black    = Color{0, 0, 0}
	HeaderBG = Color{0.96, 0.97, 0.98}
	Rule     = Color{0.85, 0.85, 0.85}
)

// cp1252 maps the non-Latin-1 characters of Windows-1252 (0x80-0x9F).
var cp1252 = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89,
	'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95,
	'–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B, 'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
}

// Text encodes text for a PDF literal string (WinAnsi, unknown characters -> '?').
func Text(value string) []byte {
	var b bytes.Buffer
	for _, r := range value {
		var c byte
		switch {
		case r < 0x80 || (r >= 0xA0 && r <= 0xFF):
			c = byte(r)
		default:
			if v, ok := cp1252[r]; ok {
				c = v
			} else {
				c = '?'
			}
		}
		switch c {
		case '\\', '(', ')':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\r', '\n':
			b.WriteByte(' ')
		default:
			b.WriteByte(c)
		}
	}
	return b.Bytes()
}

func num(v float64) string {
	s := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 2, 64), "0"), ".")
	if s == "" {
		return "0"
	}
	return s
}

func colorOps(c Color) string { return num(c[0]) + " " + num(c[1]) + " " + num(c[2]) }

// Clip cuts a value to fit a Courier column of width points.
func Clip(value string, width, size float64) string {
	maxChars := int((width - 4) / (size * courierChar))
	if maxChars < 1 {
		maxChars = 1
	}
	if utf8.RuneCountInString(value) <= maxChars {
		return value
	}
	keep := maxChars - 1
	if keep < 1 {
		keep = 1
	}
	return string([]rune(value)[:keep]) + "\u2026"
}

// Cell is a table cell with an optional colour (zero value = black).
type Cell struct {
	Text  string
	Color *Color
}

// C makes a black cell; CC a coloured one.
func C(text string) Cell               { return Cell{Text: text} }
func CC(text string, color Color) Cell { return Cell{Text: text, Color: &color} }

// Column is a table column: title and width in points.
type Column struct {
	Title string
	Width float64
}

// Document is a PDF under construction.
type Document struct {
	Title   string
	pages   [][]byte
	Y       float64
	links   map[int][]link
	outline []OutlineEntry
}

// New starts a document.
func New(title string) *Document { return &Document{Title: title} }

// NewPage starts a new page.
func (d *Document) NewPage() {
	d.pages = append(d.pages, nil)
	d.Y = PageH - Margin
}

func (d *Document) op(s string) {
	i := len(d.pages) - 1
	d.pages[i] = append(d.pages[i], s...)
}

// Write adds text at (x, y).
func (d *Document) Write(x, y float64, s, font string, size float64, color Color) {
	d.op(fmt.Sprintf("BT %s rg /%s %s Tf %.1f %.1f Td (%s) Tj ET\n", colorOps(color), font, num(size), x, y, Text(s)))
}

// Line draws a line.
func (d *Document) Line(x1, y1, x2, y2 float64, color Color, width float64) {
	d.op(fmt.Sprintf("%s RG %s w %.1f %.1f m %.1f %.1f l S\n", colorOps(color), num(width), x1, y1, x2, y2))
}

// Rect draws a filled rectangle.
func (d *Document) Rect(x, y, w, h float64, color Color) {
	d.op(fmt.Sprintf("%s rg %.1f %.1f %.1f %.1f re f\n", colorOps(color), x, y, w, h))
}

// Space moves down.
func (d *Document) Space(points float64) { d.Y -= points }

// Paragraph writes text (wrapped conservatively on the usable width), moving down.
func (d *Document) Paragraph(s, font string, size float64, color Color, leading float64) {
	if leading == 0 {
		leading = size * 1.35
	}
	maxChars := int((PageW - 2*Margin) / (size * 0.5)) // Helvetica average ~0.5em
	line := ""
	for _, w := range strings.Split(s, " ") {
		if line != "" && utf8.RuneCountInString(line)+1+utf8.RuneCountInString(w) > maxChars {
			d.writeLine(line, font, size, color, leading)
			line = w
		} else {
			line = strings.TrimSpace(line + " " + w)
		}
	}
	if line != "" {
		d.writeLine(line, font, size, color, leading)
	}
}

func (d *Document) writeLine(line, font string, size float64, color Color, leading float64) {
	if d.Y-leading < Margin+20 {
		d.NewPage()
	}
	d.Y -= leading
	d.Write(Margin, d.Y, line, font, size, color)
}

// Table draws a table, repeating the header on every page. Text is clipped
// to the column width with an ellipsis.
func (d *Document) Table(columns []Column, rows [][]Cell, size, rowH float64) {
	if size == 0 {
		size = 8
	}
	if rowH == 0 {
		rowH = 12
	}
	x0 := Margin
	totalW := 0.0
	for _, c := range columns {
		totalW += c.Width
	}
	header := func() {
		if d.Y-rowH < Margin+20 {
			d.NewPage()
		}
		d.Y -= rowH
		d.Rect(x0, d.Y-3, totalW, rowH, HeaderBG)
		x := x0
		for _, c := range columns {
			d.Write(x+2, d.Y, Clip(c.Title, c.Width, size), "F4", size, Black)
			x += c.Width
		}
		d.Line(x0, d.Y-3, x0+totalW, d.Y-3, Rule, 0.5)
	}
	header()
	for _, row := range rows {
		if d.Y-rowH < Margin+20 {
			d.NewPage()
			header()
		}
		d.Y -= rowH
		x := x0
		for i, c := range columns {
			if i >= len(row) {
				break
			}
			color := Black
			if row[i].Color != nil {
				color = *row[i].Color
			}
			d.Write(x+2, d.Y, Clip(row[i].Text, c.Width, size), "F3", size, color)
			x += c.Width
		}
		d.Line(x0, d.Y-3, x0+totalW, d.Y-3, Rule, 0.5)
	}
}

// link is a clickable area of a page that goes to another page.
type link struct {
	x1, y1, x2, y2 float64
	page           int
}

// OutlineEntry is a bookmark of the document (the side panel of PDF
// readers): a title and the page it opens.
type OutlineEntry struct {
	Title string
	Page  int
}

// Link makes the area (x1, y1)-(x2, y2) of page a link to page target
// (0-based page numbers).
func (d *Document) Link(page int, x1, y1, x2, y2 float64, target int) {
	if d.links == nil {
		d.links = map[int][]link{}
	}
	d.links[page] = append(d.links[page], link{x1, y1, x2, y2, target})
}

// Bookmark adds a bookmark to page (0-based).
func (d *Document) Bookmark(title string, page int) {
	d.outline = append(d.outline, OutlineEntry{title, page})
}

// PageCount is the number of pages so far.
func (d *Document) PageCount() int { return len(d.pages) }

// WriteOn adds text at (x, y) of page (0-based), which may not be the last one.
func (d *Document) WriteOn(page int, x, y float64, s, font string, size float64, color Color) {
	d.pages[page] = append(d.pages[page], fmt.Sprintf("BT %s rg /%s %s Tf %.1f %.1f Td (%s) Tj ET\n", colorOps(color), font, num(size), x, y, Text(s))...)
}

// Build serialises the document.
func (d *Document) Build() []byte {
	n := len(d.pages)
	// object numbers: the fonts, a content stream and a page per page, the
	// page tree, the catalog, the information, the links, the bookmarks
	fontBase := 1
	contentID := func(i int) int { return fontBase + len(fonts) + 2*i }
	pageID := func(i int) int { return contentID(i) + 1 }
	pagesID := fontBase + len(fonts) + 2*n
	catalogID, infoID := pagesID+1, pagesID+2
	next := infoID + 1
	annots := map[int][]int{}
	for i := 0; i < n; i++ {
		for range d.links[i] {
			annots[i] = append(annots[i], next)
			next++
		}
	}
	outlinesID := 0
	if len(d.outline) > 0 {
		outlinesID = next
		next += 1 + len(d.outline)
	}
	objects := make([][]byte, next-1)
	set := func(id int, body string) { objects[id-1] = []byte(body) }

	refs := make([]string, len(fonts))
	for i, f := range fonts {
		set(fontBase+i, fmt.Sprintf("<< /Type /Font /Subtype /Type1 /BaseFont /%s /Encoding /WinAnsiEncoding >>", f.name))
		refs[i] = fmt.Sprintf("/%s %d 0 R", f.key, fontBase+i)
	}
	resources := "<< /Font << " + strings.Join(refs, " ") + " >> >>"
	dest := func(page int) string {
		page = min(max(page, 0), n-1)
		return fmt.Sprintf("[%d 0 R /XYZ 0 %s 0]", pageID(page), num(PageH))
	}
	pageRefs := make([]string, 0, n)
	for i, ops := range d.pages {
		footer := fmt.Sprintf("BT %s rg /F1 8 Tf %.1f %.1f Td (%s) Tj ET\n", colorOps(Grey), PageW-Margin-60, Margin-14,
			Text(fmt.Sprintf("Page %d of %d", i+1, n)))
		stream := append(append([]byte{}, ops...), footer...)
		objects[contentID(i)-1] = append(append([]byte(fmt.Sprintf("<< /Length %d >>\nstream\n", len(stream))), stream...), "\nendstream"...)
		extra := ""
		if ids := annots[i]; len(ids) > 0 {
			var list []string
			for k, id := range ids {
				l := d.links[i][k]
				list = append(list, fmt.Sprintf("%d 0 R", id))
				set(id, fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [%s %s %s %s] /Border [0 0 0] /Dest %s >>",
					num(l.x1), num(l.y1), num(l.x2), num(l.y2), dest(l.page)))
			}
			extra = " /Annots [" + strings.Join(list, " ") + "]"
		}
		set(pageID(i), fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Contents %d 0 R /Resources %s%s >>",
			pagesID, num(PageW), num(PageH), contentID(i), resources, extra))
		pageRefs = append(pageRefs, fmt.Sprintf("%d 0 R", pageID(i)))
	}
	set(pagesID, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(pageRefs, " "), n))
	catalog := fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R", pagesID)
	if outlinesID > 0 {
		catalog += fmt.Sprintf(" /Outlines %d 0 R /PageMode /UseOutlines", outlinesID)
		first, last := outlinesID+1, outlinesID+len(d.outline)
		set(outlinesID, fmt.Sprintf("<< /Type /Outlines /First %d 0 R /Last %d 0 R /Count %d >>", first, last, len(d.outline)))
		for k, e := range d.outline {
			id := outlinesID + 1 + k
			item := fmt.Sprintf("<< /Title (%s) /Parent %d 0 R /Dest %s", Text(e.Title), outlinesID, dest(e.Page))
			if k > 0 {
				item += fmt.Sprintf(" /Prev %d 0 R", id-1)
			}
			if k < len(d.outline)-1 {
				item += fmt.Sprintf(" /Next %d 0 R", id+1)
			}
			set(id, item+" >>")
		}
	}
	set(catalogID, catalog+" >>")
	objects[infoID-1] = append(append([]byte("<< /Title ("), Text(d.Title)...), ") /Producer (imon) >>"...)

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects))
	for i, body := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n", i+1)
		out.Write(body)
		out.WriteString("\nendobj\n")
	}
	pos := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, catalogID, infoID, pos)
	return out.Bytes()
}

// sharesLine is "UP 86.81% - DOWN 0.69% - INCONCLUSIVE 12.50% of 288
// checks due (33 NOT MONITORED: imon was not checking)".
func sharesLine(sh monitor.Shares, up, down string) string {
	text := fmt.Sprintf("%s %.2f%% - %s %.2f%% - INCONCLUSIVE %.2f%% of %d checks due", up, sh.Pct(sh.Up), down, sh.Pct(sh.Down),
		sh.Pct(sh.Inconclusive), sh.Total)
	if sh.Missed > 0 {
		text += fmt.Sprintf(" (%d NOT MONITORED: imon was not checking)", sh.Missed)
	}
	return text
}

func resultColor(result string) Color {
	switch result {
	case "OK", "UP":
		return Green
	case "FAIL", "DOWN":
		return Red
	case "INCONCLUSIVE", monitor.ResultLabelNotMonitored:
		return Orange
	}
	return Black
}

func ms(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.1f ms", *v)
}

// RenderDetails builds the PDF of a detailed report.
func RenderDetails(det *monitor.Details) []byte {
	w := det.Window
	doc := New("imon detailed report - " + det.Label)
	doc.NewPage()
	doc.Paragraph("imon detailed report: "+det.Label, "F2", 15, Black, 18)
	what := fmt.Sprintf("%d check(s)", det.Total)
	if det.Result != "" {
		var names []string
		for _, r := range strings.Split(det.Result, ",") {
			names = append(names, strings.ToUpper(strings.ReplaceAll(r, "-", " ")))
		}
		what = fmt.Sprintf("%d %s check(s)", det.Total, strings.Join(names, " or "))
	}
	doc.Paragraph(fmt.Sprintf("Window: %s  (%s -> %s)", w.Label, w.StartOr("beginning"), w.End), "F1", 9, Grey, 0)
	doc.Paragraph(fmt.Sprintf("%s, newest first. Generated %s (all times UTC).", what, det.GeneratedAt), "F1", 9, Grey, 0)
	if sh := det.Counts.Shares(); sh.Total > 0 {
		up, down := "OK", "FAIL"
		if det.IsInternet() {
			up, down = "UP", "DOWN"
		}
		doc.Paragraph(sharesLine(sh, up, down), "F2", 10, Black, 14)
		if sh.Missed > 0 {
			doc.Paragraph("Missed checks were due but not made (imon was not running, the computer was off or asleep, no network...): "+
				"they are listed as INCONCLUSIVE with the reason.", "F1", 8, Grey, 0)
		}
	}
	doc.Space(6)

	usable := PageW - 2*Margin
	if det.IsInternet() {
		doc.Paragraph("Reference site reliability in this window", "F2", 11, Black, 16)
		doc.Paragraph("The internet counts as UP when at least one reference site answers; a reference site that "+
			"fails often should be substituted.", "F1", 8, Grey, 0)
		doc.Space(2)
		cols := []Column{{"Reference site", 300}, {"Success rate", 80}, {"Checks", 60}, {"OK", 60}, {"Failed", 60},
			{"Avg latency", 80}, {"Max latency", 80}}
		var rows [][]Cell
		for _, x := range det.ReferenceSummary {
			color := Grey
			if x.Checks > 0 && x.Failed == 0 {
				color = Green
			} else if x.Failed > 0 {
				color = Red
			}
			rows = append(rows, []Cell{C(x.URL), CC(fmt.Sprintf("%.2f%%", x.UptimePct), color), C(fmt.Sprint(x.Checks)),
				C(fmt.Sprint(x.OK)), C(fmt.Sprint(x.Failed)), C(ms(x.AvgLatencyMS)), C(ms(x.MaxLatencyMS))})
		}
		if len(rows) == 0 {
			rows = [][]Cell{emptyRow("No reference sites configured.", 7)}
		}
		doc.Table(cols, rows, 0, 0)
		doc.Space(10)
		doc.Paragraph("Every check", "F2", 11, Black, 16)
		doc.Space(2)
		fixed := []Column{{"Time (UTC)", 130}, {"Internet", 50}, {"Reach.", 45}}
		fixedW := 0.0
		for _, c := range fixed {
			fixedW += c.Width
		}
		n := len(det.ReferenceURLs)
		if n < 1 {
			n = 1
		}
		perRef := (usable - fixedW) / float64(n)
		cols = append([]Column{}, fixed...)
		for _, u := range det.ReferenceURLs {
			cols = append(cols, Column{monitor.ShortHost(u), perRef})
		}
		rows = nil
		for _, r := range det.InetRows {
			if r.Missed {
				cells := []Cell{C(r.CheckedAt), CC("NOT MON.", Orange), CC("-", Grey), CC(monitor.MissedCheckError+": "+r.Note, Orange)}
				for i := 1; i < len(r.Sites); i++ {
					cells = append(cells, CC("-", Grey))
				}
				rows = append(rows, cells)
				continue
			}
			cells := []Cell{C(r.CheckedAt), CC(r.Result, resultColor(r.Result)), C(fmt.Sprintf("%d/%d", r.Reachable, r.Total))}
			for _, x := range r.Sites {
				switch {
				case x.Available == nil:
					cells = append(cells, CC("-", Grey))
				case *x.Available:
					cells = append(cells, CC(fmt.Sprintf("OK %.0f ms", x.LatencyMS), Green))
				default:
					cells = append(cells, CC("FAIL "+x.ErrorOrStatus(), Red))
				}
			}
			rows = append(rows, cells)
		}
		if len(rows) == 0 {
			rows = [][]Cell{emptyRow("No checks in this period.", len(cols))}
		}
		doc.Table(cols, rows, 0, 0)
	} else {
		cols := []Column{{"Time (UTC)", 130}, {"Result", 80}, {"HTTP", 40}, {"Latency", 70}, {"Error", 340}, {"Internet", 60}}
		var rows [][]Cell
		for _, r := range det.SiteRows {
			status := "-"
			if r.Status != 0 {
				status = fmt.Sprint(r.Status)
			}
			latency := "-"
			if r.Result == "OK" {
				latency = ms(&r.LatencyMS)
			}
			errText, inet := "", "unknown"
			if r.Error != nil {
				errText = *r.Error
			}
			inetColor, errColor := Black, Black
			if r.Internet != nil {
				inet = *r.Internet
				inetColor = resultColor(inet)
			}
			result := r.Result
			if r.Missed {
				inet, inetColor, errColor, result = "-", Grey, Orange, "NOT MON."
			}
			rows = append(rows, []Cell{C(r.CheckedAt), CC(result, resultColor(r.Result)), C(status), C(latency), CC(errText, errColor), CC(inet, inetColor)})
		}
		if len(rows) == 0 {
			rows = [][]Cell{emptyRow("No checks in this period.", 6)}
		}
		doc.Table(cols, rows, 0, 0)
	}
	return doc.Build()
}

func emptyRow(text string, n int) []Cell {
	row := []Cell{C(text)}
	for i := 1; i < n; i++ {
		row = append(row, C(""))
	}
	return row
}

func pct(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f%%", *v)
}

func floatOrNA(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return monitor.PyFloat(*v)
}

// RenderAvailability builds the PDF of a time-window availability report.
func RenderAvailability(rep *monitor.Availability) []byte {
	w, sm, inet := rep.Window, rep.Summary, rep.Internet
	doc := New("imon availability report - " + w.Label)
	doc.NewPage()
	doc.Paragraph("imon availability report: "+w.Label, "F2", 15, Black, 18)
	doc.Paragraph(fmt.Sprintf("Window: %s -> %s. Generated %s (all times UTC).", w.StartOr("beginning"), w.End, rep.GeneratedAt), "F1", 9, Grey, 0)
	doc.Space(6)
	if sh := inet.Shares(); sh.Total > 0 {
		doc.Paragraph("Internet checks: "+sharesLine(sh, "UP", "DOWN"), "F2", 10, Black, 14)
	}
	if sh := sm.Shares(); sh.Total > 0 {
		doc.Paragraph("Website checks: "+sharesLine(sh, "OK", "FAIL"), "F2", 10, Black, 14)
	}
	doc.Paragraph(fmt.Sprintf("Time without incidents (your websites): %s  (downtime %s)", pct(sm.TimeWithoutIncidentsPct),
		monitor.FormatDuration(float64(sm.DowntimeSeconds))), "F2", 10, Black, 14)
	doc.Paragraph(fmt.Sprintf("Incidents / measures without incidents: %d / %d  (%s per 1000 OK measures)", sm.Incidents, sm.MeasuresOK,
		floatOrNA(sm.IncidentsPer1000OK)), "F2", 10, Black, 14)
	doc.Paragraph(fmt.Sprintf("Internet without outages: %s  (%d outage(s), %d of %d cycles OK)", pct(inet.TimeWithoutIncidentsPct),
		inet.Incidents, inet.MeasuresOK, inet.Measures), "F2", 10, Black, 14)
	doc.Space(6)
	cols := []Column{{"Category", 300}, {"No-incident %", 80}, {"Downtime", 70}, {"Incidents", 60}, {"OK", 60},
		{"Failed", 60}, {"Inconcl.", 60}, {"Inc/1000 OK", 80}}
	type entry struct {
		label string
		x     monitor.Category
	}
	refTotal := 0
	if inet.ReferenceTotal != nil {
		refTotal = *inet.ReferenceTotal
	}
	entries := []entry{{fmt.Sprintf("Internet (%d reference sites)", refTotal), inet}}
	for _, x := range rep.Reference {
		entries = append(entries, entry{"  ref: " + x.URLString(), x})
	}
	for _, x := range rep.Sites {
		entries = append(entries, entry{x.URLString(), x})
	}
	var rows [][]Cell
	for _, e := range entries {
		x := e.x
		color := Grey
		if x.TimeWithoutIncidentsPct != nil && *x.TimeWithoutIncidentsPct == 100 {
			color = Green
		} else if x.Incidents > 0 {
			color = Red
		}
		rows = append(rows, []Cell{C(e.label), CC(pct(x.TimeWithoutIncidentsPct), color), C(monitor.FormatDuration(float64(x.DowntimeSeconds))),
			C(fmt.Sprint(x.Incidents)), C(fmt.Sprint(x.MeasuresOK)), C(fmt.Sprint(x.MeasuresFailed)), C(fmt.Sprint(x.Inconclusive)),
			C(floatOrNA(x.IncidentsPer1000OK))})
	}
	doc.Table(cols, rows, 0, 0)
	notMonitored(doc, rep)
	return doc.Build()
}

// RenderIncidents builds the PDF of the incidents of the user's websites.
// localTime formats a stored UTC time for the reader (nil: as stored, UTC).
func RenderIncidents(incidents []monitor.IncidentRecord, localTime func(string) string) []byte {
	if localTime == nil {
		localTime = func(s string) string { return s }
	}
	doc := New("imon incidents")
	doc.NewPage()
	doc.Paragraph("imon incidents of your websites", "F2", 15, Black, 18)
	ongoing := 0
	for _, x := range incidents {
		if x.Ongoing {
			ongoing++
		}
	}
	doc.Paragraph(fmt.Sprintf("%d incident(s), %d ongoing, newest first. Generated %s.", len(incidents), ongoing,
		localTime(monitor.NowISO())), "F1", 9, Grey, 0)
	doc.Paragraph("An incident is a run of failed checks while the internet worked; it ends at the next successful check.",
		"F1", 8, Grey, 0)
	doc.Space(6)
	cols := []Column{{"Website", 250}, {"Started", 115}, {"Last failed check", 115}, {"Failed", 50}, {"Error", 170}, {"Status", 70}}
	var rows [][]Cell
	for _, x := range incidents {
		end, status, color := localTime(x.End), "resolved", Green
		if x.Ongoing {
			end, status, color = "-", "ongoing", Red
		}
		rows = append(rows, []Cell{C(x.URL), C(localTime(x.Start)), C(end), C(fmt.Sprint(x.Checks)), C(x.Error), CC(status, color)})
	}
	if len(rows) == 0 {
		rows = [][]Cell{emptyRow("No incidents recorded.", len(cols))}
	}
	doc.Table(cols, rows, 0, 0)
	return doc.Build()
}

// RenderChecks builds the PDF of a list of checks and of the periods imon
// could not monitor (newest first as given). note is printed under the
// title (e.g. "the newest 5,000 of 81,204 checks").
func RenderChecks(entries []monitor.Entry, note string, localTime func(string) string) []byte {
	if localTime == nil {
		localTime = func(s string) string { return s }
	}
	doc := New("imon checks")
	doc.NewPage()
	doc.Paragraph("imon checks", "F2", 15, Black, 18)
	doc.Paragraph(fmt.Sprintf("%s Generated %s.", note, localTime(monitor.NowISO())), "F1", 9, Grey, 0)
	doc.Paragraph("INCONCLUSIVE: the check tells nothing about the site (the internet was down, or this computer blocked it). "+
		"NOT MONITORED: a period imon could not check, with its reason.", "F1", 8, Grey, 0)
	doc.Space(6)
	cols := []Column{{"Time", 115}, {"Address", 265}, {"Kind", 55}, {"Result", 95}, {"HTTP", 35}, {"Latency", 55}, {"Error / note", 150}}
	var rows [][]Cell
	for _, e := range entries {
		if g := e.Gap; g != nil {
			rows = append(rows, []Cell{C(localTime(g.From)), CC(monitor.GapUntil(*g, localTime), Orange), C("imon"),
				CC("NOT MONITORED", Orange), C("-"), C("-"), C(g.Reason)})
			continue
		}
		r := e.Check
		res, color, lat, status := "FAIL", Red, "-", "-"
		switch {
		case r.Available:
			res, color, lat = "OK", Green, fmt.Sprintf("%.1f ms", r.LatencyMS)
		case e.Inconclusive:
			res, color = "INCONCLUSIVE", Orange
		}
		if r.Status != 0 {
			status = fmt.Sprint(r.Status)
		}
		errText := r.Error
		if r.Available && r.Status >= 400 {
			errText = "blocks automated checks"
		} else if !r.Available && errText == "" && r.Status != 0 {
			errText = fmt.Sprintf("HTTP %d", r.Status)
		}
		rows = append(rows, []Cell{C(localTime(r.CheckedAt)), C(r.URL), C(e.Kind), CC(res, color), C(status), C(lat), C(errText)})
	}
	if len(rows) == 0 {
		rows = [][]Cell{emptyRow("No checks match.", len(cols))}
	}
	doc.Table(cols, rows, 0, 0)
	return doc.Build()
}

// notMonitored writes the "Not monitored" section of an availability report.
func notMonitored(doc *Document, rep *monitor.Availability) {
	if rep.NotMonitoredSeconds <= 0 && len(rep.Gaps) == 0 {
		return
	}
	doc.Space(10)
	doc.Paragraph(fmt.Sprintf("Not monitored: %s", monitor.FormatDuration(float64(rep.NotMonitoredSeconds))), "F2", 11, Orange, 16)
	doc.Paragraph("imon could not check during these periods; they are left out of every figure above (inconclusive, "+
		"neither up nor down).", "F1", 8, Grey, 0)
	doc.Space(2)
	cols := []Column{{"From (UTC)", 130}, {"To (UTC)", 130}, {"Duration", 70}, {"Reason", 440}}
	var rows [][]Cell
	for _, g := range rep.Gaps {
		to := g.To
		if to == "" {
			to = "still going on"
		}
		rows = append(rows, []Cell{C(g.From), C(to), C(monitor.FormatDuration(float64(g.Seconds()))), C(g.Reason)})
	}
	doc.Table(cols, rows, 0, 0)
}
