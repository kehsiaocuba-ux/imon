package mailer

import (
	"fmt"
	"strings"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/pdf"
)

func pct(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f%%", *v)
}

// ReportSubject summarises a report in the subject line.
func ReportSubject(a *monitor.Availability) string {
	if NothingRecorded(a) {
		return fmt.Sprintf("imon report - %s: no checks were recorded", a.Window.Label)
	}
	return fmt.Sprintf("imon report - %s: websites %s without incidents, internet %s", a.Window.Label,
		pct(a.Summary.TimeWithoutIncidentsPct), pct(a.Internet.TimeWithoutIncidentsPct))
}

// ReportMessage is the mail of a time-window report: body is the text of the
// mail (the key figures), the PDF and CSV of the report are attached.
func ReportMessage(a *monitor.Availability, body string) Message {
	slug := strings.NewReplacer(":", "", "+", "", " ", "_").Replace(a.Window.Period)
	day := a.GeneratedAt
	if len(day) >= 10 {
		day = day[:10]
	}
	name := "imon-report-" + slug + "-" + day
	return Message{
		Subject: ReportSubject(a),
		Text:    body + "\n\nThe full report is attached as PDF (to read) and CSV (for spreadsheets and programs).\n-- \nimon",
		Attachments: []Attachment{
			{Name: name + ".pdf", ContentType: "application/pdf", Data: pdf.RenderAvailability(a)},
			{Name: name + ".csv", ContentType: "text/csv; charset=utf-8", Data: []byte(monitor.AvailabilityCSV(a))},
		},
	}
}

// NothingRecorded tells whether a report window holds no checks at all
// (imon was not running then).
func NothingRecorded(a *monitor.Availability) bool {
	if a.Internet.Measures > 0 {
		return false
	}
	for _, c := range append(append([]monitor.Category(nil), a.Reference...), a.Sites...) {
		if c.Measures > 0 {
			return false
		}
	}
	return true
}

const signature = "\n-- \nimon"

// DetailsMessage is the mail of the checks of one report category (with its
// result filter): body is the text of the mail; the PDF and CSV are attached.
func DetailsMessage(d *monitor.Details, body string) Message {
	what := d.Label
	if d.Result != "" {
		var names []string
		for _, r := range strings.Split(d.Result, ",") {
			names = append(names, strings.ToUpper(strings.ReplaceAll(r, "-", " ")))
		}
		what += ", only " + strings.Join(names, " or ")
	}
	name := "imon-" + slugify(d.Category) + "-" + slugify(d.Window.Period)
	if d.Result != "" {
		name += "-" + strings.ReplaceAll(d.Result, ",", "-")
	}
	return Message{
		Subject: fmt.Sprintf("imon checks of %s - %s: %d check(s)", what, d.Window.Label, d.Total),
		Text:    body + "\n\nThe checks are attached as PDF (to read) and CSV (for spreadsheets and programs)." + signature,
		Attachments: []Attachment{
			{Name: name + ".pdf", ContentType: "application/pdf", Data: pdf.RenderDetails(d)},
			{Name: name + ".csv", ContentType: "text/csv; charset=utf-8", Data: []byte(monitor.DetailsCSV(d))},
		},
	}
}

// IncidentsMessage is the mail of the incidents of the user's websites.
func IncidentsMessage(incidents []monitor.IncidentRecord, body string, localTime func(string) string) Message {
	ongoing := 0
	for _, x := range incidents {
		if x.Ongoing {
			ongoing++
		}
	}
	name := "imon-incidents-" + monitor.NowISO()[:10]
	return Message{
		Subject: fmt.Sprintf("imon incidents: %d incident(s) of your websites, %d ongoing", len(incidents), ongoing),
		Text:    body + "\n\nEvery incident is attached as PDF (to read) and CSV (for spreadsheets and programs)." + signature,
		Attachments: []Attachment{
			{Name: name + ".pdf", ContentType: "application/pdf", Data: pdf.RenderIncidents(incidents, localTime)},
			{Name: name + ".csv", ContentType: "text/csv; charset=utf-8", Data: []byte(monitor.IncidentsCSV(incidents))},
		},
	}
}

// ChecksMessage is the mail of the checks: title (what they are) in the
// subject, pdfRows (newest first) in the PDF, csv (already rendered)
// attached as CSV.
func ChecksMessage(title string, pdfRows []monitor.Entry, note string, csv []byte, body string, localTime func(string) string) Message {
	name := "imon-checks-" + monitor.NowISO()[:10]
	return Message{
		Subject: "imon checks: " + title,
		Text:    body + "\n\nThe checks are attached as PDF (to read) and CSV (for spreadsheets and programs)." + signature,
		Attachments: []Attachment{
			{Name: name + ".pdf", ContentType: "application/pdf", Data: pdf.RenderChecks(pdfRows, note, localTime)},
			{Name: name + ".csv", ContentType: "text/csv; charset=utf-8", Data: csv},
		},
	}
}

func slugify(s string) string {
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	s = strings.Trim(s, "/")
	return strings.Map(func(r rune) rune {
		if r == '.' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, s)
}
