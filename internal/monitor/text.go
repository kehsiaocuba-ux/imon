package monitor

import (
	"fmt"
	"net/url"
	"strings"
)

// runeCut returns the first n code points of s.
func runeCut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// shorten keeps s when it has at most max code points, else cuts it and adds "...".
func shorten(s string, max int) string {
	if len([]rune(s)) <= max {
		return s
	}
	return runeCut(s, max-3) + "..."
}

func pctOrNA(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f%%", *v)
}

func floatOrNA(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return PyFloat(*v)
}

// ShortHost is the host of url without a leading "www.".
func ShortHost(raw string) string {
	host := raw
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		host = u.Host
	}
	return strings.TrimPrefix(host, "www.")
}

// FormatAvailabilityText renders an availability report as plain text.
func FormatAvailabilityText(rep *Availability) string {
	w, sm, inet := rep.Window, rep.Summary, rep.Internet
	lines := []string{"imon availability report - " + w.Label}
	lines = append(lines, fmt.Sprintf("window:    %s -> %s", w.StartOr("beginning"), w.End))
	lines = append(lines, "generated: "+rep.GeneratedAt, "")
	if sh := inet.Shares(); sh.Total > 0 {
		lines = append(lines, "INTERNET CHECKS: "+sharesText(sh, "UP", "DOWN"))
	}
	if sh := sm.Shares(); sh.Total > 0 {
		lines = append(lines, "WEBSITE CHECKS:  "+sharesText(sh, "OK", "FAIL"))
	}
	if rep.NotMonitoredSeconds > 0 {
		lines = append(lines, fmt.Sprintf("NOT MONITORED: %s (left out of the times below)", FormatDuration(float64(rep.NotMonitoredSeconds))))
	}
	lines = append(lines, fmt.Sprintf("INTERNET WITHOUT OUTAGES: %s  (%d outage(s), %d of %d cycles OK, downtime %s)",
		pctOrNA(inet.TimeWithoutIncidentsPct), inet.Incidents, inet.MeasuresOK, inet.Measures, FormatDuration(float64(inet.DowntimeSeconds))))
	lines = append(lines, fmt.Sprintf("TIME WITHOUT INCIDENTS: %s  (downtime %s)", pctOrNA(sm.TimeWithoutIncidentsPct), FormatDuration(float64(sm.DowntimeSeconds))))
	lines = append(lines, fmt.Sprintf("INCIDENTS / MEASURES WITHOUT INCIDENTS: %d / %d  (%s per 1000 OK measures; %d failed, %d inconclusive)",
		sm.Incidents, sm.MeasuresOK, floatOrNA(sm.IncidentsPer1000OK), sm.MeasuresFailed, sm.Inconclusive))
	lines = append(lines, "")
	row := "%-40s %12s %10s %9v %8v %8v %6v %12s"
	header := fmt.Sprintf(row, "CATEGORY", "NO-INCIDENT%", "DOWNTIME", "INCIDENTS", "OK", "FAILED", "INCON", "INC/1000 OK")
	lines = append(lines, header, strings.Repeat("-", len([]rune(header))))
	for _, s := range rep.Reference {
		u := s.URLString()
		label := "  ref: " + u
		if len([]rune(u)) > 33 {
			label = "  ref: " + runeCut(u, 30) + "..."
		}
		lines = append(lines, fmt.Sprintf(row, label, pctOrNA(s.TimeWithoutIncidentsPct), FormatDuration(float64(s.DowntimeSeconds)),
			s.Incidents, s.MeasuresOK, s.MeasuresFailed, s.Inconclusive, "-"))
	}
	if len(rep.Sites) == 0 {
		lines = append(lines, "No websites monitored yet.")
		return strings.Join(lines, "\n")
	}
	for _, s := range rep.Sites {
		lines = append(lines, fmt.Sprintf(row, shorten(s.URLString(), 40), pctOrNA(s.TimeWithoutIncidentsPct),
			FormatDuration(float64(s.DowntimeSeconds)), s.Incidents, s.MeasuresOK, s.MeasuresFailed, s.Inconclusive,
			floatOrNA(s.IncidentsPer1000OK)))
	}
	return strings.Join(lines, "\n")
}

// sharesText is "UP 86.81%  DOWN 0.69%  INCONCLUSIVE 12.50% of 288 checks (33 NOT MONITORED)".
func sharesText(sh Shares, up, down string) string {
	text := fmt.Sprintf("%s %.2f%%  %s %.2f%%  INCONCLUSIVE %.2f%% of %d checks due", up, sh.Pct(sh.Up),
		down, sh.Pct(sh.Down), sh.Pct(sh.Inconclusive), sh.Total)
	if sh.Missed > 0 {
		text += fmt.Sprintf(" (%d NOT MONITORED: imon was not checking)", sh.Missed)
	}
	return text
}

// FormatDetailsText renders a details report (every check of one category) as plain text.
func FormatDetailsText(d *Details) string {
	w := d.Window
	withResult := ""
	if d.Result != "" {
		var names []string
		for _, r := range strings.Split(d.Result, ",") {
			names = append(names, strings.ToUpper(strings.ReplaceAll(r, "-", " ")))
		}
		withResult = " with result " + strings.Join(names, " or ")
	}
	lines := []string{fmt.Sprintf("imon detailed report - %s - %d check(s)%s, %s -> %s",
		d.Label, d.Total, withResult, w.StartOr("beginning"), w.End)}
	if d.Truncated || d.Offset > 0 {
		lines = append(lines, fmt.Sprintf("(showing checks %d-%d of %d, newest first)", d.Offset+1, d.Offset+d.RowCount(), d.Total))
	}
	if sh := d.Counts.Shares(); sh.Total > 0 {
		up, down := "OK", "FAIL"
		if d.IsInternet() {
			up, down = "UP", "DOWN"
		}
		lines = append(lines, "Checks in this window: "+sharesText(sh, up, down))
	}
	if d.IsInternet() {
		lines = append(lines, "Reference site reliability in this window:")
		for _, x := range d.ReferenceSummary {
			avg := "-"
			if x.AvgLatencyMS != nil {
				avg = fmt.Sprintf("%.1f ms", *x.AvgLatencyMS)
			}
			lines = append(lines, fmt.Sprintf("  %-40s %7.2f%%  %6d checks  %5d failed  avg %s", x.URL, x.UptimePct, x.Checks, x.Failed, avg))
		}
		lines = append(lines, "")
		cols := make([]string, len(d.ReferenceURLs))
		for i, u := range d.ReferenceURLs {
			cols[i] = fmt.Sprintf("%-22s", ShortHost(u))
		}
		lines = append(lines, fmt.Sprintf("%-25s %-6s %9s  %s", "TIME", "STATE", "REACHABLE", strings.Join(cols, "  ")))
		for _, r := range d.InetRows {
			if r.Missed {
				lines = append(lines, fmt.Sprintf("%-25s %-16s  %s: %s", r.CheckedAt, ResultLabelNotMonitored, MissedCheckError, r.Note))
				continue
			}
			cells := make([]string, len(r.Sites))
			for i, x := range r.Sites {
				var c string
				switch {
				case x.Available == nil:
					c = "-"
				case *x.Available:
					c = fmt.Sprintf("OK %.0f ms", x.LatencyMS)
				default:
					c = "FAIL " + x.ErrorOrStatus()
				}
				cells[i] = fmt.Sprintf("%-22s", runeCut(c, 22))
			}
			lines = append(lines, fmt.Sprintf("%-25s %-6s %9s  %s", r.CheckedAt, r.Result, fmt.Sprintf("%d/%d", r.Reachable, r.Total),
				strings.Join(cells, "  ")))
		}
	} else {
		lines = append(lines, fmt.Sprintf("%-25s %-12s %6s %10s  %-18s %s", "TIME", "RESULT", "HTTP", "LATENCY", "ERROR", "INTERNET"))
		for _, r := range d.SiteRows {
			status := "-"
			if r.Status != 0 {
				status = fmt.Sprint(r.Status)
			}
			latency := "-"
			if r.Result == "OK" {
				latency = fmt.Sprintf("%.1f ms", r.LatencyMS)
			}
			errText, inet := "", "unknown"
			if r.Error != nil {
				errText = *r.Error
			}
			if r.Internet != nil {
				inet = *r.Internet
			}
			if r.Missed { // "NOT MONITORED" is one letter wider than the column
				lines = append(lines, fmt.Sprintf("%-25s %-13s%6s %10s  %-18s %s", r.CheckedAt, r.Result, status, latency, errText, "-"))
				continue
			}
			lines = append(lines, fmt.Sprintf("%-25s %-12s %6s %10s  %-18s %s", r.CheckedAt, r.Result, status, latency, errText, inet))
		}
	}
	if d.RowCount() == 0 {
		lines = append(lines, "No checks in this period.")
	}
	return strings.Join(lines, "\n")
}

func siteTable(sites []SiteSummary) []string {
	header := fmt.Sprintf("%-7s %-40s %8s %7s %6s %10s %9s %s", "STATE", "URL", "UPTIME", "CHECKS", "INCON", "AVG ms", "INCIDENTS", "LAST CHECK")
	lines := []string{header, strings.Repeat("-", len([]rune(header)))}
	for _, s := range sites {
		avg := "-"
		if s.AvgLatencyMS != nil {
			avg = fmt.Sprintf("%.1f", *s.AvgLatencyMS)
		}
		lines = append(lines, fmt.Sprintf("%-7s %-40s %7.2f%% %7d %6d %10s %9d %s",
			s.CurrentState, shorten(s.URL, 40), s.UptimePct, s.Checks, s.Inconclusive, avg, len(s.Incidents), s.LastCheckedAt))
	}
	return lines
}

// FormatReportText renders a status report as plain text for the terminal.
func FormatReportText(rep *Report) string {
	sm, inet := rep.Summary, rep.Internet
	lines := []string{"imon availability report", "generated: " + rep.GeneratedAt}
	if rep.Since != nil {
		lines = append(lines, "window:    since "+*rep.Since)
	}
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("INTERNET: %s (%d/%d reference sites reachable, %.2f%% of %d cycles)",
		inet.State, inet.ReferenceUp, inet.ReferenceTotal, inet.UptimePct, inet.Cycles))
	if len(rep.Reference) > 0 {
		lines = append(lines, siteTable(rep.Reference)...)
	}
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("YOUR WEBSITES: %d  up: %d  down: %d  checks: %d  inconclusive: %d  overall uptime: %.2f%%  open incidents: %d",
		sm.Sites, sm.SitesUp, sm.SitesDown, sm.Checks, sm.Inconclusive, sm.OverallUptimePct, sm.OpenIncidents))
	switch {
	case len(rep.Sites) > 0:
		lines = append(lines, siteTable(rep.Sites)...)
	case len(rep.Reference) == 0:
		lines = append(lines, "No results recorded yet. Start the imon app or run `imon-cli watch` to start monitoring.")
	default:
		lines = append(lines, "No user websites monitored yet. Add one with `--url` or in the imon app.")
	}
	return strings.Join(lines, "\n")
}
