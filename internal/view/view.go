// Package view turns reports into what imon's windows show (table rows,
// banner texts, report summaries). It is shared by the Windows app
// (internal/gui) and the Chromebook / Linux app (internal/webui), and has no
// platform code, so it is tested everywhere.
package view

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/speedtest"
)

// BlockedNote explains a 401/403/429 answer that counts as up.
const BlockedNote = "site answers, but blocks automated checks (counted as up)"

// BlockedShortNote is the same for the narrow "Last status" column.
const BlockedShortNote = "(blocks bots)"

// Tone colours a cell or the banner.
type Tone int

// Tones.
const (
	ToneNone Tone = iota
	ToneGood
	ToneBad
	ToneWarn
	ToneMuted
)

// Cell is one table cell.
type Cell struct {
	Text string `json:"text"`
	Tone Tone   `json:"tone,omitempty"`
}

// Row is one table row.
type Row []Cell

// Column describes a table column (width in pixels at 100 % scaling).
type Column struct {
	Title string `json:"title"`
	Width int    `json:"width"`
	Right bool   `json:"right,omitempty"`
}

func toneOf(state string) Tone {
	switch state {
	case "UP", "OK":
		return ToneGood
	case "DOWN", "FAIL":
		return ToneBad
	case "UNKNOWN", "INCONCLUSIVE", monitor.ResultLabelNotMonitored:
		return ToneWarn
	case "WAITING", "PENDING":
		return ToneMuted
	}
	return ToneNone
}

// LocalTime shows a stored UTC timestamp in the computer's time zone.
func LocalTime(iso string) string {
	t, ok, err := monitor.ParseTimestamp(iso)
	if err != nil || !ok {
		return iso
	}
	return t.In(time.Local).Format("2006-01-02 15:04:05")
}

// Thousands formats n with thousands separators (1,440).
func Thousands(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		return "-" + s
	}
	return s
}

func latency(ms *float64) string {
	if ms == nil {
		return "-"
	}
	return fmt.Sprintf("%.1f ms", *ms)
}

func pct(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f%%", *v)
}

// Banner is the internet state shown at the top of the window.
type Banner struct {
	Tone   Tone
	Title  string
	Detail string
}

// InternetBanner summarises the internet state.
func InternetBanner(rep *monitor.Report, sites []monitor.Site) Banner {
	inet := rep.Internet
	refs := 0
	for _, s := range sites {
		if s.Kind == monitor.KindReference {
			refs++
		}
	}
	if inet.Cycles == 0 && inet.LastCheckedAt == nil {
		return Banner{ToneMuted, "Checking your internet connection...",
			fmt.Sprintf("The first check of %d reference site(s) is running.", refs)}
	}
	b := Banner{Tone: toneOf(inet.State), Title: "Internet is " + inet.State}
	parts := []string{fmt.Sprintf("%d of %d reference sites reachable", inet.ReferenceUp, inet.ReferenceTotal)}
	if inet.Cycles > 0 {
		parts = append(parts, fmt.Sprintf("up in %.2f%% of %s checks", inet.UptimePct, Thousands(inet.Cycles)))
	}
	if inet.LastCheckedAt != nil {
		parts = append(parts, "last check "+LocalTime(*inet.LastCheckedAt))
	}
	b.Detail = strings.Join(parts, "  ·  ")
	return b
}

// SpeedText describes the latest speed test.
func SpeedText(r *speedtest.Result) string {
	if r == nil {
		return "Internet speed: not measured yet - click \"Test internet speed\"."
	}
	val := func(v *float64, unit string) string {
		if v == nil {
			return "failed"
		}
		return monitor.PyFloat(*v) + " " + unit
	}
	s := fmt.Sprintf("Internet speed: download %s  ·  upload %s  ·  ping %s  (measured %s)",
		val(r.DownloadMbps, "Mbps"), val(r.UploadMbps, "Mbps"), val(r.PingMS, "ms"), LocalTime(r.MeasuredAt))
	return s
}

// Columns of the site tables.
var (
	WebsiteColumns = []Column{{"State", 70, false}, {"Address", 200, false}, {"Uptime", 70, true}, {"Checks", 65, true},
		{"Inconclusive", 85, true}, {"Avg latency", 85, true}, {"Incidents", 65, true}, {"Last status", 125, false}, {"Last check", 140, false},
		{"Check every", 120, false}}
	ReferenceColumns = []Column{{"State", 70, false}, {"Address", 300, false}, {"Uptime", 70, true}, {"Checks", 65, true},
		{"Avg latency", 85, true}, {"Last status", 150, false}, {"Last check", 140, false}}
)

// SiteRows lists the registered sites of one kind with their statistics;
// urls[i] is the address of row i.
func SiteRows(rep *monitor.Report, sites []monitor.Site, kind string) (rows []Row, urls []string) {
	summaries := rep.Sites
	if kind == monitor.KindReference {
		summaries = rep.Reference
	}
	byURL := map[string]monitor.SiteSummary{}
	for _, s := range summaries {
		byURL[s.URL] = s
	}
	for _, site := range sites {
		if site.Kind != kind {
			continue
		}
		urls = append(urls, site.URL)
		s, ok := byURL[site.URL]
		if !ok {
			row := Row{{"WAITING", ToneMuted}, {site.URL, ToneNone}, {"", ToneNone}, {"0", ToneNone}}
			if kind == monitor.KindUser {
				row = append(row, Cell{})
			}
			row = append(row, Cell{"-", ToneNone})
			if kind == monitor.KindUser {
				row = append(row, Cell{})
			}
			row = append(row, Cell{"waiting for the first check", ToneMuted}, Cell{})
			if kind == monitor.KindUser {
				row = append(row, Cell{SiteEvery(site), ToneNone})
			}
			rows = append(rows, row)
			continue
		}
		lastStatus, lastTone := "error", ToneBad
		if s.LastStatus != 0 {
			lastStatus = "HTTP " + strconv.Itoa(s.LastStatus)
			if s.LastStatus < 400 {
				lastTone = ToneNone
			} else if s.LastAvailable { // answered, but refuses automated checks
				lastStatus += " " + BlockedShortNote
				lastTone = ToneWarn
			}
		}
		if s.LastError != nil && *s.LastError != "" {
			lastStatus = *s.LastError
		}
		row := Row{{s.CurrentState, toneOf(s.CurrentState)}, {s.URL, ToneNone}, {fmt.Sprintf("%.2f%%", s.UptimePct), ToneNone},
			{Thousands(s.Checks), ToneNone}}
		if kind == monitor.KindUser {
			row = append(row, Cell{Thousands(s.Inconclusive), ToneNone})
		}
		row = append(row, Cell{latency(s.AvgLatencyMS), ToneNone})
		if kind == monitor.KindUser {
			row = append(row, Cell{strconv.Itoa(len(s.Incidents)), ToneNone})
		}
		row = append(row, Cell{lastStatus, lastTone}, Cell{LocalTime(s.LastCheckedAt), ToneNone})
		if kind == monitor.KindUser {
			row = append(row, Cell{SiteEvery(site), ToneNone})
		}
		rows = append(rows, row)
	}
	return rows, urls
}

// IncidentColumns / IncidentRows: every outage of the user's websites, newest first.
var IncidentColumns = []Column{{"Website", 260, false}, {"Started", 140, false}, {"Ended", 140, false}, {"Failed checks", 90, true},
	{"Error", 150, false}, {"Status", 80, false}}

// IncidentRows lists incidents newest first.
func IncidentRows(rep *monitor.Report) []Row {
	list := monitor.AllIncidents(rep)
	rows := make([]Row, 0, len(list))
	for _, x := range list {
		end, status, tone := LocalTime(x.End), "resolved", ToneGood
		if x.Ongoing {
			end, status, tone = "-", "ongoing", ToneBad
		}
		rows = append(rows, Row{{x.URL, ToneNone}, {LocalTime(x.Start), ToneNone}, {end, ToneNone},
			{strconv.Itoa(x.Checks), ToneNone}, {x.Error, ToneNone}, {status, tone}})
	}
	return rows
}

// RecentColumns / RecentRows: the checks, newest first, and the periods
// imon could not monitor.
var RecentColumns = []Column{{"Time", 140, false}, {"Address", 260, false}, {"Result", 125, false}, {"HTTP status", 80, true},
	{"Latency", 80, true}, {"Error / note", 360, false}}

// AllSites is the address of the periods imon could not monitor (they
// concern every site).
const AllSites = "(all sites)"

// RecentRows shows entries (checks and gaps) in their order.
func RecentRows(entries []monitor.Entry) []Row {
	rows := make([]Row, 0, len(entries))
	for _, e := range entries {
		if g := e.Gap; g != nil {
			rows = append(rows, Row{{LocalTime(g.From), ToneNone}, {AllSites, ToneMuted}, {"NOT MONITORED", ToneWarn}, {"-", ToneNone},
				{"-", ToneNone}, {g.Reason + " - " + monitor.GapUntil(*g, LocalTime), ToneWarn}})
			continue
		}
		r := e.Check
		res, tone, lat, status := "FAIL", ToneBad, "-", "-"
		note := Cell{r.Error, ToneNone}
		if !r.Available && r.Error == "" && r.Status != 0 {
			note.Text = fmt.Sprintf("HTTP %d", r.Status)
		}
		switch {
		case r.Available:
			res, tone, lat = "OK", ToneGood, fmt.Sprintf("%.1f ms", r.LatencyMS)
			if r.Status >= 400 {
				note = Cell{BlockedNote, ToneWarn}
			}
		case e.Inconclusive:
			res, tone = "INCONCLUSIVE", ToneWarn
			if r.Error == monitor.LocalBlockError {
				note = Cell{LocalBlockNote, ToneWarn}
			} else {
				note = Cell{strings.TrimSpace(r.Error + " " + InternetDownNote), ToneNone}
			}
		}
		if r.Status != 0 {
			status = strconv.Itoa(r.Status)
		}
		rows = append(rows, Row{{LocalTime(r.CheckedAt), ToneNone}, {r.URL, ToneNone}, {res, tone}, {status, ToneNone},
			{lat, ToneNone}, note})
	}
	return rows
}

// Notes of the inconclusive checks.
const (
	LocalBlockNote   = "blocked by this computer (firewall or antivirus): tells nothing about the site"
	InternetDownNote = "(the internet was down: tells nothing about the site)"
)

// Choice is one choice of a list: what it shows and its value.
type Choice struct{ Label, Value string }

// RecentResults are the choices of the Result filter of the recent checks:
// the user ticks one or more of them (none ticked: every result).
// INCONCLUSIVE: checks made that tell nothing (the internet was down, this
// computer blocked them); NOT MONITORED: the periods imon could not check.
var RecentResults = []Choice{
	{"OK", "ok"},
	{"FAIL", "fail"},
	{"INCONCLUSIVE", "inconclusive"},
	{"NOT MONITORED", monitor.ResultNotMonitored},
}

// AllResults is what a Result filter shows when every result is kept.
const AllResults = "All results"

// JoinResults makes the value of a Result filter from the values ticked
// ("" when none or all of choices are ticked: every result).
func JoinResults(choices []Choice, ticked []string) string {
	if len(ticked) == len(choices) {
		return ""
	}
	var out []string
	for _, c := range choices {
		for _, t := range ticked {
			if t == c.Value {
				out = append(out, c.Value)
			}
		}
	}
	return strings.Join(out, ",")
}

// SplitResults are the values of a Result filter ("fail,inconclusive").
func SplitResults(result string) []string {
	var out []string
	for _, part := range strings.Split(result, ",") {
		if part = strings.TrimSpace(strings.ToLower(part)); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// ResultsLabel is what a Result filter shows: "All results", "FAIL",
// "FAIL, INCONCLUSIVE" (the labels of choices).
func ResultsLabel(choices []Choice, result string) string {
	values := SplitResults(result)
	if len(values) == 0 {
		return AllResults
	}
	var out []string
	for _, c := range choices {
		for _, v := range values {
			if v == c.Value {
				out = append(out, c.Label)
			}
		}
	}
	if len(out) == 0 || len(out) == len(choices) {
		return AllResults
	}
	return strings.Join(out, ", ")
}

// ResultsText names the results of a filter in a sentence: "FAIL or
// INCONCLUSIVE" ("" for every result).
func ResultsText(result string) string {
	var names []string
	for _, v := range SplitResults(result) {
		switch v {
		case monitor.ResultNotMonitored:
			names = append(names, "NOT MONITORED")
		default:
			names = append(names, strings.ToUpper(v))
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// ValidRecentResult tells whether result is a valid Result filter of the recent checks.
func ValidRecentResult(result string) bool {
	for _, v := range SplitResults(result) {
		found := false
		for _, c := range RecentResults {
			found = found || c.Value == v
		}
		if !found {
			return false
		}
	}
	return true
}

// AddressChoices are the addresses of the Address filter of the recent
// checks: the user's websites, the reference sites, then the removed sites
// that still have checks.
func AddressChoices(store *monitor.Store) []string {
	var out []string
	seen := map[string]bool{}
	add := func(urls []string) {
		sorted := append([]string(nil), urls...)
		sort.Strings(sorted)
		for _, u := range sorted {
			if !seen[u] {
				seen[u] = true
				out = append(out, u)
			}
		}
	}
	users, _ := store.SiteURLs(monitor.KindUser)
	refs, _ := store.SiteURLs(monitor.KindReference)
	all, _ := store.URLs()
	add(users)
	add(refs)
	add(all)
	return out
}

// RecentFilter is what the user picked above the recent checks: the
// period, an address ("" = all), a result and an error ("" = all).
type RecentFilter struct {
	Period PeriodSelection
	URL    string
	Result string
	Error  string
}

// Query turns the filter into a store query and the window it covers.
func (f RecentFilter) Query(nowT time.Time) (monitor.Query, monitor.Window, error) {
	period, since, until, err := f.Period.Resolve()
	if err != nil {
		return monitor.Query{}, monitor.Window{}, err
	}
	return f.QueryWindow(period, since, until, nowT)
}

// QueryWindow is Query with the period given as ResolvePeriod takes it
// (f.Period is not used).
func (f RecentFilter) QueryWindow(period, since, until string, nowT time.Time) (monitor.Query, monitor.Window, error) {
	w, err := monitor.ResolvePeriod(period, since, until, nowT)
	if err != nil {
		return monitor.Query{}, monitor.Window{}, err
	}
	q := monitor.Query{URL: f.URL, Result: f.Result, Error: f.Error}
	if w.Start != nil {
		q.Since = *w.Start
	}
	if monitor.FixedEnd(w.Period) {
		q.Until = w.End // a fixed end; otherwise up to now, new checks included
	}
	return q, w, nil
}

// Describe tells what the filter shows: "Last 24 hours, https://a.example, only FAIL".
func (f RecentFilter) Describe(w monitor.Window) string {
	parts := []string{w.Label}
	if w.Period == "custom" {
		parts[0] = fmt.Sprintf("%s to %s", LocalTime(w.StartOr("")), LocalTime(w.End))
	}
	if f.URL != "" {
		parts = append(parts, f.URL)
	} else {
		parts = append(parts, "all addresses")
	}
	if r := ResultsText(f.Result); r != "" {
		parts = append(parts, "only "+r)
	}
	if f.Error != "" {
		parts = append(parts, "error "+strconv.Quote(f.Error))
	}
	return strings.Join(parts, ", ")
}

// ReportColumns / ReportRows: the time-window report, one row per category.
var ReportColumns = []Column{{"Category", 300, false}, {"Time without incidents", 140, true}, {"Downtime", 80, true},
	{"Incidents", 70, true}, {"OK", 70, true}, {"Failed", 60, true}, {"Inconclusive", 85, true}, {"Incidents / 1000 OK", 120, true}}

// ReportCategory is what a report row is about: "internet" or a URL, and its kind.
type ReportCategory struct {
	Key  string
	Kind string // "internet", monitor.KindReference or monitor.KindUser
}

// ReportRows returns the rows and, for each, its category.
func ReportRows(a *monitor.Availability) (rows []Row, categories []ReportCategory) {
	add := func(label string, x monitor.Category, category ReportCategory) {
		state := "UNKNOWN"
		text := pct(x.TimeWithoutIncidentsPct)
		switch {
		case x.Measures == 0 && x.TimeWithoutIncidentsPct == nil:
			state, text = "PENDING", "no measures yet"
		case x.TimeWithoutIncidentsPct != nil && *x.TimeWithoutIncidentsPct == 100:
			state = "UP"
		case x.Incidents > 0:
			state = "DOWN"
		}
		rate := "n/a"
		if x.IncidentsPer1000OK != nil {
			rate = monitor.PyFloat(*x.IncidentsPer1000OK)
		}
		rows = append(rows, Row{{label, ToneNone}, {text, toneOf(state)}, {monitor.FormatDuration(float64(x.DowntimeSeconds)), ToneNone},
			{Thousands(x.Incidents), ToneNone}, {Thousands(x.MeasuresOK), ToneNone}, {Thousands(x.MeasuresFailed), ToneNone},
			{Thousands(x.Inconclusive), ToneNone}, {rate, ToneNone}})
		categories = append(categories, category)
	}
	refTotal := 0
	if a.Internet.ReferenceTotal != nil {
		refTotal = *a.Internet.ReferenceTotal
	}
	add(fmt.Sprintf("Internet (%d reference sites)", refTotal), a.Internet, ReportCategory{"internet", "internet"})
	for _, x := range a.Reference {
		add("    reference: "+x.URLString(), x, ReportCategory{x.URLString(), monitor.KindReference})
	}
	for _, x := range a.Sites {
		add(x.URLString(), x, ReportCategory{x.URLString(), monitor.KindUser})
	}
	return rows, categories
}

// ReportSummary is the three key figures of a report, one per line.
func ReportSummary(a *monitor.Availability) string {
	sm, inet := a.Summary, a.Internet
	rate := "n/a"
	if sm.IncidentsPer1000OK != nil {
		rate = monitor.PyFloat(*sm.IncidentsPer1000OK)
	}
	var lines []string
	if sh := inet.Shares(); sh.Total > 0 {
		lines = append(lines, "Internet checks: "+SharesText(sh, "UP", "DOWN"))
	}
	if sh := sm.Shares(); sh.Total > 0 {
		lines = append(lines, "Website checks: "+SharesText(sh, "OK", "FAIL"))
	}
	lines = append(lines,
		fmt.Sprintf("Your websites: %s of the time without incidents (downtime %s)", pct(sm.TimeWithoutIncidentsPct),
			monitor.FormatDuration(float64(sm.DowntimeSeconds))),
		fmt.Sprintf("Incidents / measures without incidents: %s / %s (%s per 1000 OK measures)", Thousands(sm.Incidents),
			Thousands(sm.MeasuresOK), rate),
		fmt.Sprintf("Internet: %s without outages, %s outage(s), %s of %s checks OK", pct(inet.TimeWithoutIncidentsPct),
			Thousands(inet.Incidents), Thousands(inet.MeasuresOK), Thousands(inet.Measures)),
	)
	if nm := NotMonitoredText(a); nm != "" {
		lines = append(lines, nm)
	}
	return strings.Join(lines, "\r\n")
}

// SharesText is "UP 86.81% · DOWN 0.69% · INCONCLUSIVE 12.50% of 288 checks
// due (33 NOT MONITORED: imon was not checking)": the shares of the checks of a
// period, the checks that were due but not made included.
func SharesText(sh monitor.Shares, up, down string) string {
	text := fmt.Sprintf("%s %.2f%% · %s %.2f%% · INCONCLUSIVE %.2f%% of %s checks due", up, sh.Pct(sh.Up), down, sh.Pct(sh.Down),
		sh.Pct(sh.Inconclusive), Thousands(sh.Total))
	if sh.Missed > 0 {
		text += fmt.Sprintf(" (%s NOT MONITORED: imon was not checking)", Thousands(sh.Missed))
	}
	return text
}

// DetailsLabel names a list of checks: "Internet: 288 check(s)".
func DetailsLabel(d *monitor.Details) string {
	if d.Result != "" {
		return fmt.Sprintf("%s: %s check(s), only %s", d.Label, Thousands(d.Total), ResultsText(d.Result))
	}
	return fmt.Sprintf("%s: %s check(s)", d.Label, Thousands(d.Total))
}

// DetailsShares are the shares of the checks of the category in the period
// (whatever the filter): "UP 250 (86.81%) · DOWN 2 (0.69%) · INCONCLUSIVE
// 36 (12.50%, 33 NOT MONITORED: imon was not checking)"; "" without checks.
func DetailsShares(d *monitor.Details) string {
	sh := d.Counts.Shares()
	if sh.Total == 0 {
		return ""
	}
	up, down := "OK", "FAIL"
	if d.IsInternet() {
		up, down = "UP", "DOWN"
	}
	text := fmt.Sprintf("Of %s checks in this period: %s %s (%.2f%%) · %s %s (%.2f%%) · INCONCLUSIVE %s (%.2f%%", Thousands(sh.Total),
		up, Thousands(sh.Up), sh.Pct(sh.Up), down, Thousands(sh.Down), sh.Pct(sh.Down), Thousands(sh.Inconclusive), sh.Pct(sh.Inconclusive))
	if sh.Missed > 0 {
		text += fmt.Sprintf(", %s NOT MONITORED: imon was not checking", Thousands(sh.Missed))
	}
	return text + ")"
}

// NotMonitoredText is "Not monitored: 2h 5m (The computer was asleep; imon
// was closed)" - the time of the window imon could not monitor and why -
// or "" when it monitored the whole window.
func NotMonitoredText(a *monitor.Availability) string {
	if a.NotMonitoredSeconds <= 0 {
		return ""
	}
	var reasons []string
	seen := map[string]bool{}
	for _, g := range a.Gaps {
		r := g.Reason
		if i := strings.Index(r, " ("); i > 0 {
			r = r[:i]
		}
		if i := strings.Index(r, ";"); i > 0 {
			r = r[:i]
		}
		if !seen[r] {
			seen[r] = true
			reasons = append(reasons, r)
		}
	}
	text := "Not monitored (left out of the figures): " + monitor.FormatDuration(float64(a.NotMonitoredSeconds))
	switch {
	case len(reasons) > 2:
		text += fmt.Sprintf(" - %s; and %d other reason(s)", strings.Join(reasons[:2], "; "), len(reasons)-2)
	case len(reasons) > 0:
		text += " - " + strings.Join(reasons, "; ")
	}
	return text
}

// DetailColumns returns the columns of a details list.
func DetailColumns(d *monitor.Details) []Column {
	if !d.IsInternet() {
		return []Column{{"Time", 140, false}, {"Result", 120, false}, {"HTTP status", 80, true}, {"Latency", 80, true},
			{"Error / note", 280, false}, {"Internet", 70, false}}
	}
	cols := []Column{{"Time", 140, false}, {"Internet", 120, false}, {"Reachable", 75, true}}
	for _, u := range d.ReferenceURLs {
		cols = append(cols, Column{monitor.ShortHost(u), 140, false})
	}
	return append(cols, Column{"Note", 330, false})
}

// DetailRows lists every check of a details report, newest first.
func DetailRows(d *monitor.Details) []Row {
	var rows []Row
	if d.IsInternet() {
		for _, r := range d.InetRows {
			row := Row{{LocalTime(r.CheckedAt), ToneNone}, {r.Result, toneOf(r.Result)}, {fmt.Sprintf("%d/%d", r.Reachable, r.Total), ToneNone}}
			if r.Missed {
				row[2] = Cell{"-", ToneMuted}
			}
			for _, x := range r.Sites {
				switch {
				case x.Available == nil:
					row = append(row, Cell{"-", ToneMuted})
				case *x.Available:
					row = append(row, Cell{fmt.Sprintf("OK %.0f ms", x.LatencyMS), ToneGood})
				default:
					row = append(row, Cell{"FAIL " + x.ErrorOrStatus(), ToneBad})
				}
			}
			note := Cell{}
			if r.Missed {
				note = Cell{monitor.MissedCheckError + ": " + r.Note, ToneWarn}
			}
			rows = append(rows, append(row, note))
		}
		return rows
	}
	for _, r := range d.SiteRows {
		status, lat, errText, inet := "-", "-", "", "unknown"
		if r.Status != 0 {
			status = strconv.Itoa(r.Status)
		}
		if r.Result == "OK" {
			lat = fmt.Sprintf("%.1f ms", r.LatencyMS)
		}
		if r.Error != nil {
			errText = *r.Error
		}
		errTone := ToneNone
		switch {
		case r.Result == "OK" && r.Status >= 400:
			errText, errTone = BlockedNote, ToneWarn
		case r.Missed:
			errTone, inet = ToneWarn, "-"
		}
		if r.Internet != nil {
			inet = *r.Internet
		}
		rows = append(rows, Row{{LocalTime(r.CheckedAt), ToneNone}, {r.Result, toneOf(r.Result)}, {status, ToneNone}, {lat, ToneNone},
			{errText, errTone}, {inet, toneOf(inet)}})
	}
	return rows
}

// DetailResults are the choices of the Result filter of a details list
// (the user ticks one or more; none ticked: every check). A check of the
// internet is never inconclusive: only the checks it missed, NOT MONITORED.
func DetailResults(internet bool) []Choice {
	if internet {
		return []Choice{{"UP", "up"}, {"DOWN", "down"}, {"NOT MONITORED", monitor.ResultNotMonitored}}
	}
	return RecentResults
}

// ResultFilters are the result choices of a details list.
func ResultFilters(d *monitor.Details) (labels, values []string) {
	for _, c := range DetailResults(d.IsInternet()) {
		labels, values = append(labels, c.Label), append(values, c.Value)
	}
	return labels, values
}

// IntervalUnits are the units of "Check every" (a number and a unit).
var IntervalUnits = []struct {
	Name    string
	Seconds int
}{{"seconds", 1}, {"minutes", 60}, {"hours", 3600}}

// SplitInterval shows seconds in the largest unit that divides it
// (300 -> 5 minutes); it returns the number and the index of the unit.
func SplitInterval(seconds int) (n, unit int) {
	for i := len(IntervalUnits) - 1; i > 0; i-- {
		if seconds >= IntervalUnits[i].Seconds && seconds%IntervalUnits[i].Seconds == 0 {
			return seconds / IntervalUnits[i].Seconds, i
		}
	}
	return seconds, 0
}

// CheckMessage summarises a manual check for the status bar.
func CheckMessage(results []monitor.Result, kinds map[string]string) string {
	if len(results) == 0 {
		return "Nothing to check - add a website first."
	}
	var down []string
	refSeen, refUp := false, false
	for _, r := range results {
		if kinds[r.URL] == monitor.KindReference {
			refSeen = true
			refUp = refUp || r.Available
		}
		if !r.Available {
			down = append(down, r.URL)
		}
	}
	msg := fmt.Sprintf("Checked %d site(s) at %s: %d up, %d down", len(results), LocalTime(results[len(results)-1].CheckedAt),
		len(results)-len(down), len(down))
	if refSeen && !refUp {
		msg += " - the internet is DOWN, failures of your websites are inconclusive"
	} else if len(down) > 0 {
		msg += " (" + strings.Join(down, ", ") + ")"
	}
	return msg
}

// ParseInterval reads "Check every" (a number typed by the user and the
// index of its unit) as seconds, within the limits of the settings
// (minSeconds: the safe minimum for this computer). Its errors are
// sentences to show as they are.
func ParseInterval(number string, unit, minSeconds int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(number))
	if unit < 0 || unit >= len(IntervalUnits) {
		unit = 0
	}
	if err != nil || n < 1 {
		return 0, fmt.Errorf("Check every: type a whole number of %s (like 5).", IntervalUnits[unit].Name)
	}
	if n > monitor.MaxIntervalSeconds/IntervalUnits[unit].Seconds {
		return 0, TooRarelyError()
	}
	seconds := n * IntervalUnits[unit].Seconds
	if minSeconds < monitor.MinIntervalSeconds {
		minSeconds = monitor.MinIntervalSeconds
	}
	if seconds < minSeconds {
		return 0, TooOftenError(minSeconds)
	}
	return seconds, nil
}

// TooOftenError explains the safe minimum of "Check every".
func TooOftenError(minSeconds int) error {
	return fmt.Errorf("That is too often. Checking every site takes time on this computer and network: to keep "+
		"the measures reliable and the computer responsive, imon checks at most every %s. Choose %s or more.",
		IntervalLabel(minSeconds), IntervalLabel(minSeconds))
}

// TooRarelyError explains the maximum of "Check every".
func TooRarelyError() error {
	return fmt.Errorf("imon checks at least once a day: choose %s or less.", IntervalLabel(monitor.MaxIntervalSeconds))
}

// SiteEvery tells how often a website is checked: "1 hour", or "with the
// internet" (as often as the internet).
func SiteEvery(site monitor.Site) string {
	if site.IntervalSeconds <= 0 {
		return WithInternet
	}
	return IntervalLabel(site.IntervalSeconds)
}

// WithInternet: a website checked as often as the internet.
const WithInternet = "with the internet"

// KeepChoices are the choices of "Keep history" (the unit of the number
// typed, or everything).
var KeepChoices = []struct{ Label, Unit string }{
	{"Keep everything", ""},
	{"Delete history older than ... months", "mo"},
	{"Delete history older than ... years", "y"},
}

// KeepChoice shows a KeepHistory value in those choices: the index and the
// number (days are shown as months).
func KeepChoice(keep string) (choice, n int) {
	n, unit, ok := monitor.ParseKeep(keep)
	switch {
	case !ok || n == 0:
		return 0, 12
	case unit == "y":
		return 2, n
	case unit == "d":
		return 1, max(1, (n+15)/30)
	}
	return 1, n
}

// KeepValue is the KeepHistory value of a choice and the number typed.
func KeepValue(choice int, number string) (string, error) {
	if choice <= 0 || choice >= len(KeepChoices) {
		return "all", nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(number))
	v := strconv.Itoa(n) + KeepChoices[choice].Unit
	if _, _, ok := monitor.ParseKeep(v); err != nil || !ok || n < 1 {
		if KeepChoices[choice].Unit == "y" {
			return "", fmt.Errorf("type a number of years from 1 to 10")
		}
		return "", fmt.Errorf("type a number of months from 1 to 120")
	}
	return v, nil
}

// HistorySizeText is "412 days of history (since 2025-10-12), 85.2 MB".
func HistorySizeText(h monitor.HistorySize) string {
	if h.Days == 0 {
		return "No history recorded yet."
	}
	return fmt.Sprintf("%s day(s) of history (since %s), %.1f MB on disk.", Thousands(h.Days), h.Oldest, float64(h.Bytes)/1e6)
}

// IntervalLabel describes a check interval ("30 seconds", "5 minutes", "1 hour").
func IntervalLabel(seconds int) string {
	n, u := SplitInterval(seconds)
	name := IntervalUnits[u].Name
	if n == 1 {
		name = strings.TrimSuffix(name, "s")
	}
	return fmt.Sprintf("%d %s", n, name)
}

// MapResultFilter keeps a details filter (one result or several,
// separated by commas) when another category is selected: OK <-> UP and
// FAIL <-> DOWN between websites and the internet; NOT MONITORED stays
// (every category has missed checks); INCONCLUSIVE is left out for the
// internet (its checks are never inconclusive). Unknown values are dropped.
func MapResultFilter(result, toKind string) string {
	internet := toKind == "internet"
	seen := map[string]bool{}
	var out []string
	for _, v := range SplitResults(result) {
		switch v {
		case "ok", "up":
			v = "ok"
			if internet {
				v = "up"
			}
		case "fail", "down":
			v = "fail"
			if internet {
				v = "down"
			}
		case "inconclusive":
			if internet {
				continue
			}
		case monitor.ResultNotMonitored, "missed":
			v = monitor.ResultNotMonitored
		default:
			continue
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	if len(out) == len(DetailResults(internet)) {
		return "" // every result
	}
	return JoinResults(DetailResults(internet), out)
}

// Period choices of the Reports tab.
const (
	PeriodLastMinutes = "last-minutes" // "Last ... minutes" (number typed by the user)
	PeriodLastHours   = "last-hours"   // "Last ... hours"
	PeriodLastDays    = "last-days"    // "Last ... days"
	PeriodLastWeeks   = "last-weeks"   // "Last ... weeks"
	PeriodLastMonths  = "last-months"  // "Last ... months"
	PeriodLastYears   = "last-years"   // "Last ... years"
	PeriodCustom      = "custom"       // from a date to another date
	PeriodAll         = "all"
)

// ReportPeriods are the choices of the "Period" lists, in order.
var ReportPeriods = []struct{ Label, Key string }{
	{"Last 24 hours", "last-24h"},
	{"Today", "today"},
	{"Yesterday", "yesterday"},
	{"Last 30 days", "last-30d"},
	{"Last ... minutes", PeriodLastMinutes},
	{"Last ... hours", PeriodLastHours},
	{"Last ... days", PeriodLastDays},
	{"Last ... weeks", PeriodLastWeeks},
	{"Last ... months", PeriodLastMonths},
	{"Last ... years", PeriodLastYears},
	{"All time", PeriodAll},
	{"From ... to ...", PeriodCustom},
}

// lastChoices maps the "Last ..." choices to the suffix of their unit.
var lastChoices = map[string]string{PeriodLastMinutes: "min", PeriodLastHours: "h", PeriodLastDays: "d", PeriodLastWeeks: "w",
	PeriodLastMonths: "mo", PeriodLastYears: "y"}

// LastUnit tells the unit of a "Last ..." choice: its suffix in the period
// key (min, h, d, w, mo, y), its name and the largest number allowed.
func LastUnit(key string) (suffix, name string, max int, ok bool) {
	suffix, ok = lastChoices[key]
	if !ok {
		return "", "", 0, false
	}
	for _, u := range monitor.LastUnits {
		if u.Suffix == suffix {
			return u.Suffix, u.Plural, u.Max, true
		}
	}
	return "", "", 0, false
}

// LastChoice is the "Last ..." choice of a unit suffix (h -> PeriodLastHours).
func LastChoice(suffix string) string {
	for k, v := range lastChoices {
		if v == suffix {
			return k
		}
	}
	return ""
}

// SelectionOf is the selection that shows a period key: a preset, or a
// "Last ..." choice with its number (last-3d: Last ... days, 3).
func SelectionOf(key string) PeriodSelection {
	for _, p := range ReportPeriods {
		if p.Key == key {
			return PeriodSelection{Key: key}
		}
	}
	if n, unit, ok := monitor.LastPeriod(key); ok {
		if c := LastChoice(unit); c != "" {
			return PeriodSelection{Key: c, N: n}
		}
	}
	return PeriodSelection{Key: key}
}

// PeriodSelection is what the user picked in a Period list.
type PeriodSelection struct {
	Key      string // a preset, a "Last ..." choice (PeriodLastDays...) or PeriodCustom
	N        int    // for the "Last ..." choices
	From, To time.Time
}

// Resolve turns the selection into (period, since, until) for the monitor package.
func (p PeriodSelection) Resolve() (period, since, until string, err error) {
	if suffix, name, max, ok := LastUnit(p.Key); ok {
		if p.N < 1 || p.N > max {
			return "", "", "", fmt.Errorf("type a number of %s from 1 to %d", name, max)
		}
		return monitor.LastPeriodKey(p.N, suffix), "", "", nil
	}
	switch p.Key {
	case PeriodCustom:
		if !p.From.Before(p.To) {
			return "", "", "", fmt.Errorf("the start of the period must be before its end")
		}
		return "", monitor.ISO(p.From), monitor.ISO(p.To), nil
	case "":
		return monitor.DefaultPeriod, "", "", nil
	}
	return p.Key, "", "", nil
}

// WindowText describes a report window in local time.
func WindowText(w monitor.Window) string {
	from := "the first check"
	if w.Start != nil {
		from = LocalTime(*w.Start)
	}
	to := LocalTime(w.End)
	if !monitor.FixedEnd(w.Period) {
		to = "now"
	}
	label := w.Label
	if w.Period == "custom" {
		label = "Custom period"
	}
	return fmt.Sprintf("%s: from %s to %s", label, from, to)
}

// PageSizes are the choices of the "per page" lists.
var PageSizes = []int{25, 50, 100}

// Page clamps page (0-based) to the pages of total rows and returns the page,
// the number of pages and the row range [from, to) it shows.
func Page(total, page, per int) (p, pages, from, to int) {
	if per <= 0 {
		per = PageSizes[0]
	}
	pages = (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	p = page
	if p >= pages {
		p = pages - 1
	}
	if p < 0 {
		p = 0
	}
	from = p * per
	to = from + per
	if to > total {
		to = total
	}
	return p, pages, from, to
}

// PageText is like "Page 2 of 9  ·  rows 26-50 of 213".
func PageText(total, page, per int) string {
	p, pages, from, to := Page(total, page, per)
	if total == 0 {
		return "No rows"
	}
	return fmt.Sprintf("Page %s of %s  ·  rows %s-%s of %s", Thousands(p+1), Thousands(pages), Thousands(from+1), Thousands(to), Thousands(total))
}

// ReportEmailText is the body of a report mail: the period, the key figures
// and one line per category (times of this computer).
func ReportEmailText(a *monitor.Availability) string {
	var b strings.Builder
	fmt.Fprintf(&b, "imon report - %s\n", a.Window.Label)
	from := "the first check"
	if a.Window.Start != nil {
		from = LocalTime(*a.Window.Start)
	}
	fmt.Fprintf(&b, "Period: %s to %s (times of the computer running imon)\n\n", from, LocalTime(a.Window.End))
	if mailer.NothingRecorded(a) {
		b.WriteString("No checks were recorded in this period: imon was not running (or the computer was off).\n")
		return b.String()
	}
	b.WriteString(strings.ReplaceAll(ReportSummary(a), "\r\n", "\n") + "\n\n")
	line := func(label string, x monitor.Category) {
		if x.Measures == 0 {
			fmt.Fprintf(&b, "- %s: no checks recorded\n", label)
			return
		}
		fmt.Fprintf(&b, "- %s: %s without incidents, %d incident(s), downtime %s, %s OK / %s failed checks\n", label,
			pct(x.TimeWithoutIncidentsPct), x.Incidents, monitor.FormatDuration(float64(x.DowntimeSeconds)),
			Thousands(x.MeasuresOK), Thousands(x.MeasuresFailed))
	}
	line("Internet", a.Internet)
	for _, x := range a.Reference {
		line("reference site "+x.URLString(), x)
	}
	if len(a.Sites) > 0 {
		b.WriteString("\nYour websites:\n")
	}
	for _, x := range a.Sites {
		line(x.URLString(), x)
	}
	return b.String()
}

// Email choices of the settings dialog.
var (
	SecurityChoices = []struct{ Label, Value string }{
		{"STARTTLS (usually port 587)", "starttls"},
		{"SSL/TLS (usually port 465)", "tls"},
		{"None (a mail relay on this computer or network)", "none"},
	}
	ScheduleChoices = []struct{ Label, Value string }{
		{"Never", ""},
		{"Every day: yesterday's report", "daily"},
		{"Every Monday: last week's report", "weekly"},
	}
)

// --- texts of the other mails ------------------------------------------------------------

// DetailsEmailText is the body of the mail with the checks of one report
// category: what they are, the period, the filter and how many.
func DetailsEmailText(d *monitor.Details, shown int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "imon - checks of %s\n", d.Label)
	from := "the first check"
	if d.Window.Start != nil {
		from = LocalTime(*d.Window.Start)
	}
	fmt.Fprintf(&b, "Period: %s (%s to %s, times of the computer running imon)\n", d.Window.Label, from, LocalTime(d.Window.End))
	filter := "all checks"
	if d.Result != "" {
		filter = "only " + ResultsText(d.Result) + " checks"
	}
	fmt.Fprintf(&b, "Shown: %s - %s check(s)\n", filter, Thousands(d.Total))
	if sh := DetailsShares(d); sh != "" {
		b.WriteString(sh + "\n")
	}
	if shown < d.Total {
		fmt.Fprintf(&b, "The attachments hold the newest %s of them (save the list as CSV in imon for all of them).\n", Thousands(shown))
	}
	return b.String()
}

// IncidentsEmailText is the body of the incidents mail: the ongoing
// incidents, then the newest resolved ones.
func IncidentsEmailText(incidents []monitor.IncidentRecord) string {
	var b strings.Builder
	var ongoing, resolved []monitor.IncidentRecord
	for _, x := range incidents {
		if x.Ongoing {
			ongoing = append(ongoing, x)
		} else {
			resolved = append(resolved, x)
		}
	}
	fmt.Fprintf(&b, "imon - incidents of your websites\n%s incident(s), %d ongoing (times of the computer running imon).\n",
		Thousands(len(incidents)), len(ongoing))
	if len(ongoing) > 0 {
		b.WriteString("\nOngoing:\n")
		for _, x := range ongoing {
			fmt.Fprintf(&b, "- %s: down since %s, %d failed check(s), %s\n", x.URL, LocalTime(x.Start), x.Checks, x.Error)
		}
	}
	if len(resolved) > 0 {
		b.WriteString("\nNewest resolved:\n")
		for i, x := range resolved {
			if i == 10 {
				fmt.Fprintf(&b, "... and %s more in the attachments\n", Thousands(len(resolved)-10))
				break
			}
			fmt.Fprintf(&b, "- %s: %s to %s, %d failed check(s), %s\n", x.URL, LocalTime(x.Start), LocalTime(x.End), x.Checks, x.Error)
		}
	}
	if len(incidents) == 0 {
		b.WriteString("\nNo incidents: your websites answered every check.\n")
	}
	return b.String()
}

// ChecksEmailText is the body of the recent checks mail: what the filter
// shows (note) and the newest entries.
func ChecksEmailText(entries []monitor.Entry, total int, note string) string {
	var b strings.Builder
	ok, fail, inc, gaps := 0, 0, 0, 0
	for _, e := range entries {
		switch {
		case e.Gap != nil:
			gaps++
		case e.Check.Available:
			ok++
		case e.Inconclusive:
			inc++
		default:
			fail++
		}
	}
	fmt.Fprintf(&b, "imon - checks\n%s\n%s row(s) match; in the attached PDF: %s OK, %s FAIL, %s INCONCLUSIVE, %s period(s) NOT MONITORED.\n",
		note, Thousands(total), Thousands(ok), Thousands(fail), Thousands(inc), Thousands(gaps))
	if len(entries) > 0 {
		b.WriteString("\nNewest (times of the computer running imon):\n")
		for i, e := range entries {
			if i == 15 {
				break
			}
			if g := e.Gap; g != nil {
				fmt.Fprintf(&b, "- %s  NOT MONITORED %s: %s\n", LocalTime(g.From), monitor.GapUntil(*g, LocalTime), g.Reason)
				continue
			}
			r := e.Check
			res := "OK"
			if !r.Available {
				res = "FAIL"
				if e.Inconclusive {
					res = "INCONCLUSIVE"
				}
				if r.Error != "" {
					res += " (" + r.Error + ")"
				} else if r.Status != 0 {
					res += fmt.Sprintf(" (HTTP %d)", r.Status)
				}
			}
			fmt.Fprintf(&b, "- %s  %s  %s\n", LocalTime(r.CheckedAt), r.URL, res)
		}
	}
	return b.String()
}
