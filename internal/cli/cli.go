// Package cli implements the imon command line.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/help"
	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/pdf"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	"github.com/kehsiaocuba-ux/imon/internal/speedtest"
	"github.com/kehsiaocuba-ux/imon/internal/version"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

// Streams are replaceable in tests.
var (
	stdout io.Writer = os.Stdout
	stderr io.Writer = os.Stderr
)

const usage = `imon command line - Internet and website availability monitor

Usage:
  imon-cli <command> [options]

Commands:
  check    Run a single availability check and exit
  watch    Actively monitor URLs on an interval and record history
  report   Show an availability report from recorded history
  speed    Measure internet speed now (download, upload, ping)
  export   Save every check or every incident as CSV or PDF
  forget   Delete the recorded checks of a website (clear its statistics)
  schedules List or run the scheduled reports (made by the app; "imon-cli schedules run-due" for cron)
  guide    The complete guide: running and administering imon, with examples
  version  Print the version

Run "imon-cli <command> -h" for the options of a command,
"imon-cli guide" for the guide ("imon-cli guide examples": one topic;
"imon-cli guide --pdf guide.pdf": as PDF with a table of contents).
Data folder (JSON files, shared with the imon app): %s
`

// Main runs the command line and returns the exit code.
func Main(args []string) int {
	args = dropPSN(args)
	if len(args) == 0 {
		fmt.Fprintf(stdout, usage, monitor.DefaultDataDir())
		return 2
	}
	// Backwards compatibility: "imon --url X" behaves like "imon check --url X".
	if strings.HasPrefix(args[0], "-") && !contains([]string{"-h", "-help", "--help", "-version", "--version"}, args[0]) {
		args = append([]string{"check"}, args...)
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "check":
		return cmdCheck(rest)
	case "watch":
		return cmdWatch(rest)
	case "report":
		return cmdReport(rest)
	case "export":
		return cmdExport(rest)
	case "speed":
		return cmdSpeed(rest)
	case "forget":
		return cmdForget(rest)
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, "imon", version.Version)
		return 0
	case "guide":
		return cmdGuide(rest)
	case "schedules":
		return cmdSchedules(rest)
	case "help", "-h", "-help", "--help":
		if len(rest) > 0 && rest[0] != "" && !strings.HasPrefix(rest[0], "-") { // help <command>
			return Main([]string{rest[0], "-h"})
		}
		fmt.Fprintf(stdout, usage, monitor.DefaultDataDir())
		return 0
	default:
		fmt.Fprintf(stderr, "imon: unknown command %q\n\n", cmd)
		fmt.Fprintf(stderr, usage, monitor.DefaultDataDir())
		return 2
	}
}

// cmdSchedules lists the scheduled reports, or runs one (by name or id) or
// those due now.
func cmdSchedules(args []string) int {
	fs := newFlagSet("schedules", "List the scheduled reports (imon-cli schedules), run one now (imon-cli schedules run NAME),\n"+
		"or run those that are due (imon-cli schedules run-due: for cron / Task Scheduler when the app does not run).\n"+
		"Create and change them in the app: Schedule... next to Email...")
	db := addDataArg(fs)
	if err := fs.Parse(flagsFirst(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	rest := fs.Args()
	core := service.New(*db)
	if len(rest) == 0 || rest[0] == "list" {
		list := core.Schedules()
		if len(list) == 0 {
			fmt.Fprintln(stdout, "No scheduled reports. Create one in the app: Schedule... next to Email...")
			return 0
		}
		for _, sc := range list {
			next := view.NextScheduledText(service.NextRuns(sc, time.Now(), 3))
			if sc.Paused {
				next = "paused"
			}
			fmt.Fprintf(stdout, "%s  [%s]\n  %s\n  next: %s\n", sc.Name, sc.ID, view.DescribeSchedule(sc), next)
			if sc.LastRun != "" {
				fmt.Fprintf(stdout, "  last: %s %s\n", view.LocalTime(sc.LastRun), sc.LastResult)
			}
		}
		return 0
	}
	if err := core.Open(false); err != nil {
		return fail(err)
	}
	defer core.Shutdown("")
	switch rest[0] {
	case "run-due":
		core.RunDueSchedules(time.Now())
		fmt.Fprintln(stdout, core.LastStatus())
		return 0
	case "run":
		name := strings.Join(rest[1:], " ")
		for _, sc := range core.Schedules() {
			if sc.ID == name || strings.EqualFold(sc.Name, name) {
				done := make(chan error, 1)
				core.RunScheduleNow(sc.ID, func(res string, err error) { //nolint:errcheck // it exists
					if err == nil {
						fmt.Fprintf(stdout, "%s: %s\n", sc.Name, res)
					}
					done <- err
				})
				if err := <-done; err != nil {
					return fail(err)
				}
				return 0
			}
		}
		fmt.Fprintf(stderr, "imon-cli: no scheduled report named %q (imon-cli schedules lists them)\n", name)
		return 2
	}
	fmt.Fprintf(stderr, "imon-cli schedules: list, run NAME or run-due\n")
	return 2
}

// flagsFirst moves the options (-x value) before the other arguments, so
// "schedules run NAME --data D" works.
func flagsFirst(args []string) []string {
	var flags, rest []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			flags = append(flags, args[i])
			if !strings.Contains(args[i], "=") && i+1 < len(args) && (args[i] == "--data" || args[i] == "-data") {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		rest = append(rest, args[i])
	}
	return append(flags, rest...)
}

// cmdGuide prints the guide, or one topic of it (its title or the start of it).
func cmdGuide(args []string) int {
	platform := help.Current()
	if len(args) == 2 && (args[0] == "--pdf" || args[0] == "-pdf") {
		if err := os.WriteFile(args[1], help.PDF(platform), 0o644); err != nil {
			return fail(err)
		}
		fmt.Fprintf(stderr, "imon-cli: wrote the guide to %s\n", args[1])
		return 0
	}
	if len(args) == 0 {
		fmt.Fprint(stdout, help.Text(platform))
		return 0
	}
	name := strings.Join(args, " ")
	if name == "-h" || name == "--help" || name == "-help" {
		name = ""
	}
	if t, ok := help.Find(platform, name); ok && name != "" {
		fmt.Fprint(stdout, t.Body)
		return 0
	}
	fmt.Fprintf(stderr, "The topics of the guide (imon-cli guide <topic>):\n")
	for _, t := range help.Topics(platform) {
		fmt.Fprintf(stderr, "  %s\n", t.Title)
	}
	if name == "" {
		return 0
	}
	return 2
}

// dropPSN removes the -psn_... argument older macOS versions pass to apps.
func dropPSN(args []string) []string {
	out := args[:0:0]
	for _, a := range args {
		if !strings.HasPrefix(a, "-psn_") {
			out = append(out, a)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// --- flags ---------------------------------------------------------------------

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ", ") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

type choiceFlag struct {
	value   string
	choices []string
}

func (c *choiceFlag) String() string { return c.value }
func (c *choiceFlag) Set(v string) error {
	if !contains(c.choices, v) {
		return fmt.Errorf("invalid choice %q (choose from %s)", v, strings.Join(c.choices, ", "))
	}
	c.value = v
	return nil
}

// resultsFlag accepts one result or several separated by commas (fail,inconclusive).
type resultsFlag struct {
	value   string
	choices []string
}

func (c *resultsFlag) String() string { return c.value }
func (c *resultsFlag) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); !contains(c.choices, part) {
			return fmt.Errorf("invalid choice %q (choose one or more of %s, separated by commas)", part, strings.Join(c.choices, ", "))
		}
	}
	c.value = v
	return nil
}

// periodFlag accepts the preset periods and last-<N><unit>.
type periodFlag struct{ value string }

func (p *periodFlag) String() string { return p.value }
func (p *periodFlag) Set(v string) error {
	if _, err := monitor.ResolvePeriod(v, "", "", time.Time{}); err != nil {
		return err
	}
	p.value = v
	return nil
}

func newFlagSet(name, summary string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: imon-cli %s [options]\n\n%s\n\nOptions:\n", name, summary)
		fs.PrintDefaults()
	}
	return fs
}

// parse parses flags; it returns the exit code to use when parsing stops the command.
func parse(fs *flag.FlagSet, args []string) (int, bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "imon-cli %s: unexpected argument %q\n", fs.Name(), fs.Arg(0))
		return 2, false
	}
	return 0, true
}

type urlArgs struct {
	urls      multiFlag
	reference multiFlag
	timeout   float64
}

func addURLArgs(fs *flag.FlagSet) *urlArgs {
	a := &urlArgs{}
	fs.Var(&a.urls, "url", "Your website to monitor (repeatable)")
	fs.Var(&a.reference, "reference", "Highly available site used to detect whether the internet is up\n(repeatable; default: "+strings.Join(monitor.DefaultReferenceSites, ", ")+")")
	fs.Float64Var(&a.timeout, "timeout", 5, "Per-request timeout in seconds")
	return a
}

func (a *urlArgs) timeoutDuration() time.Duration { return seconds(a.timeout) }

func seconds(v float64) time.Duration { return time.Duration(v * float64(time.Second)) }

func addDataArg(fs *flag.FlagSet) *string {
	return fs.String("data", monitor.DefaultDataDir(), "Data folder (JSON files)")
}

type speedArgs struct {
	downloadURL, uploadURL string
	downloadMB, uploadMB   float64
}

func addSpeedArgs(fs *flag.FlagSet) *speedArgs {
	a := &speedArgs{}
	fs.StringVar(&a.downloadURL, "speed-download-url", speedtest.DefaultDownloadURL, "URL serving a large response for the download test ('{bytes}' is replaced by the size)")
	fs.StringVar(&a.uploadURL, "speed-upload-url", speedtest.DefaultUploadURL, "URL accepting a POST body for the upload test")
	fs.Float64Var(&a.downloadMB, "speed-download-mb", float64(speedtest.DefaultDownloadBytes)/1048576, "Download test size in MB")
	fs.Float64Var(&a.uploadMB, "speed-upload-mb", float64(speedtest.DefaultUploadBytes)/1048576, "Upload test size in MB")
	return a
}

func (a *speedArgs) options() speedtest.Options {
	return speedtest.Options{DownloadURL: a.downloadURL, UploadURL: a.uploadURL,
		DownloadBytes: int64(a.downloadMB * 1048576), UploadBytes: int64(a.uploadMB * 1048576)}
}

func printResults(results []monitor.Result, prefix string) {
	for _, r := range results {
		state, detail := "DOWN", r.ErrorOrStatus()
		if r.Available {
			state, detail = "UP", fmt.Sprintf("%.2fms", r.LatencyMS)
		}
		fmt.Fprintf(stdout, "%s[%s] %s - %s\n", prefix, state, r.URL, detail)
	}
}

func fail(err error) int {
	fmt.Fprintf(stderr, "imon: %v\n", err)
	return 2
}

// setupStore opens the history, seeds the reference sites and registers --url sites.
func setupStore(db string, a *urlArgs) (*monitor.Store, error) {
	store, err := monitor.OpenStore(db)
	if err != nil {
		return nil, err
	}
	if _, err := store.EnsureReferenceSites(a.reference); err != nil {
		store.Close()
		return nil, err
	}
	for _, u := range a.urls {
		if _, err := store.AddSite(u, monitor.KindUser); err != nil {
			store.Close()
			return nil, err
		}
	}
	return store, nil
}

func describe(store *monitor.Store, interval float64, db string) {
	refs, _ := store.SiteURLs(monitor.KindReference)
	users, _ := store.SiteURLs(monitor.KindUser)
	fmt.Fprintf(stdout, "imon: %d reference site(s), %d of your website(s), checking every %ss, history -> %s\n",
		len(refs), len(users), strconv.FormatFloat(interval, 'g', 6, 64), db)
}

// interrupted returns a channel that receives Ctrl+C / termination.
func interrupted() <-chan os.Signal {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	return ch
}

// --- commands ------------------------------------------------------------------------

func cmdCheck(args []string) int {
	fs := newFlagSet("check", "Run a single availability check and exit.\nExit code: 0 all good, 1 one of your sites is down, 2 the internet is down.")
	a := addURLArgs(fs)
	recordFlag := fs.Bool("record", false, "Also save the results to the history database")
	db := addDataArg(fs)
	if code, ok := parse(fs, args); !ok {
		return code
	}
	reference := []string(a.reference)
	if len(reference) == 0 {
		reference = monitor.DefaultReferenceSites
	}
	checker := monitor.NewChecker(a.timeoutDuration())
	results := checker.CheckMany(append(append([]string{}, reference...), a.urls...))
	refResults, userResults := results[:len(reference)], results[len(reference):]
	up := 0
	for _, r := range refResults {
		if r.Available {
			up++
		}
	}
	if *recordFlag {
		store, err := setupStore(*db, a)
		if err != nil {
			return fail(err)
		}
		err = store.Record(results, monitor.NewCycleID())
		store.Close()
		if err != nil {
			return fail(err)
		}
	}
	state := "DOWN"
	if up > 0 {
		state = "UP"
	}
	fmt.Fprintf(stdout, "INTERNET: %s (%d/%d reference sites reachable)\n", state, up, len(refResults))
	printResults(refResults, "  ")
	if len(userResults) > 0 {
		note := ""
		if up == 0 {
			note = " (internet is down - results are inconclusive)"
		}
		fmt.Fprintln(stdout, "YOUR WEBSITES:"+note)
		printResults(userResults, "  ")
	}
	if up == 0 {
		return 2
	}
	for _, r := range userResults {
		if !r.Available {
			return 1
		}
	}
	return 0
}

func cmdWatch(args []string) int {
	fs := newFlagSet("watch", "Actively monitor URLs on an interval and record history (Ctrl+C to stop).")
	a := addURLArgs(fs)
	db := addDataArg(fs)
	interval := fs.Float64("interval", monitor.DefaultIntervalSeconds, "Seconds between checks (10 or more recommended)")
	cycles := fs.Int("cycles", 0, "Stop after this many cycles (default: run forever)")
	quiet := fs.Bool("quiet", false, "Do not print each result")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	// a long-running monitor stays light: the processor cores of the app's
	// settings (one by default) at a lower priority
	if s, err := monitor.LoadSettings(*db); err == nil {
		service.ApplyCPULimit(s.CPUCores)
	}
	service.LowerPriority()
	store, err := setupStore(*db, a)
	if err != nil {
		return fail(err)
	}
	defer store.Close()
	var onResults func([]monitor.Result)
	if !*quiet {
		onResults = func(results []monitor.Result) { printResults(results, results[0].CheckedAt+" ") }
	}
	am, err := monitor.NewActiveMonitor(store, nil, seconds(*interval), a.timeoutDuration(), onResults)
	if err != nil {
		return fail(err)
	}
	am.OnSkipped = func(err error) { fmt.Fprintf(stderr, "%s nothing recorded: %v\n", monitor.NowISO(), err) }
	if *interval < monitor.MinIntervalSeconds {
		fmt.Fprintf(stderr, "imon-cli: checking more often than every %d seconds is not recommended\n", monitor.MinIntervalSeconds)
	}
	// the time since the last run is recorded as not monitored, with its reason
	store.Audit = true
	if gap, err := store.StartAudit(time.Now(), seconds(*interval), monitor.BootTime()); err != nil {
		return fail(err)
	} else if gap != nil {
		fmt.Fprintf(stdout, "imon: not monitored from %s to %s: %s\n", gap.From, gap.To, gap.Reason)
	}
	describe(store, *interval, *db)
	stop := interrupted()
	done := make(chan struct{})
	go func() {
		am.Run(*cycles)
		close(done)
	}()
	reason := monitor.StopClosed
	select {
	case <-done:
	case sig := <-stop:
		if sig == syscall.SIGTERM {
			reason = monitor.StopSystem
		}
		am.Stop(0)
		select { // let a check in progress finish recording
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	if err := store.RecordStop(time.Now(), reason); err != nil {
		return fail(err)
	}
	return 0
}

func cmdReport(args []string) int {
	fs := newFlagSet("report", "Show an availability report from recorded history (times in UTC).\nExit code: 0 all good, 1 one of your sites is down, 2 the internet is down.")
	db := addDataArg(fs)
	period := &periodFlag{}
	fs.Var(period, "period", "Time window: "+strings.Join(monitor.PeriodKeys(), ", ")+" or last-<N>min / last-<N>h / last-<N>d / last-<N>w / last-<N>mo / last-<N>y, e.g. last-30min, last-6h, last-2w, last-3mo (default "+monitor.DefaultPeriod+")")
	since := fs.String("since", "", "Custom window start, ISO-8601 (naive = UTC), e.g. 2024-03-01T08:00")
	until := fs.String("until", "", "Custom window end, ISO-8601 (default: now)")
	var urls multiFlag
	fs.Var(&urls, "url", "Limit the report to these URLs (repeatable)")
	detail := fs.String("detail", "", "List every check of one category in the window: 'internet' or a monitored URL")
	result := &resultsFlag{choices: []string{"ok", "fail", "inconclusive", "up", "down", monitor.ResultNotMonitored}}
	fs.Var(result, "result", "With -detail: only checks with these results, separated by commas (ok/fail/inconclusive/not-monitored for a site, up/down/not-monitored for internet; not-monitored: the checks missed while imon was not checking)")
	asJSON := fs.Bool("json", false, "Emit JSON instead of text")
	pdfFile := fs.String("pdf", "", "Write a PDF (of the detailed report with -detail, otherwise of the availability report)")
	email := fs.Bool("email", false, "Email the availability report (PDF and CSV attached) with the email settings of the imon app")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	store, err := monitor.OpenStore(*db)
	if err != nil {
		return fail(err)
	}
	defer store.Close()
	avail, err := monitor.BuildAvailability(store, period.value, *since, *until, urls, time.Time{})
	if err != nil {
		return fail(err)
	}
	rep, err := monitor.BuildReport(store, avail.Window.StartOr(""), "", urls)
	if err != nil {
		return fail(err)
	}
	var det *monitor.Details
	if *detail != "" {
		if det, err = monitor.BuildDetails(store, *detail, period.value, *since, *until, 0, 0, result.value, time.Time{}); err != nil {
			return fail(err)
		}
	}
	if *email {
		settings, err := monitor.LoadSettings(*db)
		if err != nil {
			return fail(err)
		}
		if !settings.Email.Configured() {
			return fail(errors.New("email is not set up yet: choose your email in the imon app (File > Email settings)"))
		}
		_ = oauth.LoadClients(*db)
		keep := func(token string) { // the provider renewed the sign-in
			if s, err := monitor.LoadSettings(*db); err == nil && mailer.SetRefreshToken(&s.Email, token) == nil {
				monitor.SaveSettings(*db, s) //nolint:errcheck // best effort
			}
		}
		if err := mailer.Deliver(settings.Email, mailer.ReportMessage(avail, monitor.FormatAvailabilityText(avail)), keep); err != nil {
			return fail(err)
		}
		fmt.Fprintf(stderr, "imon: report emailed to %s\n", strings.Join(settings.Email.To, ", "))
	}
	if *pdfFile != "" {
		var data []byte
		if det != nil {
			data = pdf.RenderDetails(det)
		} else {
			data = pdf.RenderAvailability(avail)
		}
		if err := os.WriteFile(*pdfFile, data, 0o644); err != nil {
			return fail(err)
		}
		fmt.Fprintf(stderr, "imon: wrote %s\n", *pdfFile)
	}
	if *asJSON {
		out := struct {
			*monitor.Report
			Availability *monitor.Availability `json:"availability"`
			Details      *monitor.Details      `json:"details,omitempty"`
		}{rep, avail, det}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Fprintln(stdout, string(b))
	} else {
		fmt.Fprintln(stdout, monitor.FormatReportText(rep))
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, monitor.FormatAvailabilityText(avail))
		if det != nil {
			fmt.Fprintln(stdout)
			fmt.Fprintln(stdout, monitor.FormatDetailsText(det))
		}
	}
	if rep.Internet.State == "DOWN" {
		return 2
	}
	if rep.Summary.SitesDown > 0 {
		return 1
	}
	return 0
}

func cmdSpeed(args []string) int {
	fs := newFlagSet("speed", "Measure internet speed now (download, upload, ping).")
	sp := addSpeedArgs(fs)
	db := addDataArg(fs)
	asJSON := fs.Bool("json", false, "Emit JSON")
	recordFlag := fs.Bool("record", false, "Save the result so the imon app shows it")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	store, err := monitor.OpenStore(*db)
	if err != nil {
		return fail(err)
	}
	defer store.Close()
	opts := sp.options()
	opts.PingHosts, _ = store.SiteURLs(monitor.KindReference)
	if len(opts.PingHosts) == 0 {
		opts.PingHosts = monitor.DefaultReferenceSites
	}
	r := speedtest.Run(opts)
	if *recordFlag {
		if err := store.RecordSpeedtest(r.Record()); err != nil {
			return fail(err)
		}
	}
	if *asJSON {
		b, _ := json.MarshalIndent(r, "", "  ")
		fmt.Fprintln(stdout, string(b))
	} else {
		fmt.Fprintf(stdout, "INTERNET SPEED: %s  (measured %s, %ss)\n", speedtest.Format(r), r.MeasuredAt, monitor.PyFloat(r.DurationSeconds))
		for _, p := range r.Ping {
			ms := "unreachable"
			if p.MS != nil {
				ms = monitor.PyFloat(*p.MS) + " ms"
			}
			fmt.Fprintf(stdout, "  ping %-40s %s\n", p.Host, ms)
		}
		for _, e := range r.Errors {
			fmt.Fprintf(stdout, "  %s failed: %s\n", e.Part, e.Message)
		}
	}
	if r.OK {
		return 0
	}
	return 1
}

// pdfChecksLimit caps the checks of a checks PDF (a CSV has them all).
const pdfChecksLimit = 5000

func cmdExport(args []string) int {
	if len(args) == 0 || (args[0] != "checks" && args[0] != "incidents") {
		fmt.Fprintln(stderr, "Usage: imon-cli export checks|incidents [options]   (imon-cli export checks -h for the options)")
		return 2
	}
	what := args[0]
	fs := newFlagSet("export "+what, "Save every "+map[string]string{"checks": "check and every period imon could not monitor, matching the filters (oldest first in CSV, newest first in PDF),",
		"incidents": "incident of your websites (newest first)"}[what]+" as CSV (for spreadsheets and programs) or PDF.")
	db := addDataArg(fs)
	format := &choiceFlag{value: "csv", choices: []string{"csv", "pdf"}}
	fs.Var(format, "format", "csv or pdf")
	output := fs.String("output", "", "File to write (default: the terminal for CSV; required for PDF)")
	period := &periodFlag{value: "all"}
	fs.Var(period, "period", "Time window: "+strings.Join(monitor.PeriodKeys(), ", ")+" or last-<N>min / last-<N>h / last-<N>d / last-<N>w / last-<N>mo / last-<N>y")
	since := fs.String("since", "", "Custom window start, ISO-8601 (naive = UTC)")
	until := fs.String("until", "", "Custom window end, ISO-8601 (default: now)")
	var urlFilter, errFilter *string
	result := &resultsFlag{choices: []string{"ok", "fail", "inconclusive", monitor.ResultNotMonitored}}
	if what == "checks" {
		urlFilter = fs.String("url", "", "Only the checks of this address")
		fs.Var(result, "result", "Only these results, separated by commas: ok, fail, inconclusive, not-monitored (the periods imon could not check), e.g. fail,inconclusive")
		errFilter = fs.String("error", "", `Only the checks with this error (e.g. "HTTP 503"; "Not monitored" for the periods imon could not check)`)
	}
	if code, ok := parse(fs, args[1:]); !ok {
		return code
	}
	if format.value == "pdf" && *output == "" {
		fmt.Fprintln(stderr, "imon-cli: a PDF needs --output FILE")
		return 2
	}
	w, err := monitor.ResolvePeriod(period.value, *since, *until, time.Time{})
	if err != nil {
		return fail(err)
	}
	store, err := monitor.OpenStore(*db)
	if err != nil {
		return fail(err)
	}
	defer store.Close()
	var out io.Writer = stdout
	var file *os.File
	if *output != "" {
		if file, err = os.Create(*output); err != nil {
			return fail(err)
		}
		defer file.Close()
		out = file
	}
	n := 0
	var q monitor.Query
	if what == "checks" {
		q = monitor.Query{Since: w.StartOr(""), Until: w.End, URL: *urlFilter, Result: result.value, Error: *errFilter}
	}
	switch {
	case what == "checks" && format.value == "csv":
		n, err = monitor.WriteChecksCSV(out, store, q)
	case what == "checks":
		var rows []monitor.Entry
		var total int
		if rows, total, err = store.Recent(q, pdfChecksLimit, 0); err == nil {
			note := fmt.Sprintf("%s: %d row(s), newest first.", w.Label, total)
			if total > len(rows) {
				note = fmt.Sprintf("%s: the newest %d of %d rows (export as CSV for all of them).", w.Label, len(rows), total)
			}
			_, err = out.Write(pdf.RenderChecks(rows, note, nil))
			n = len(rows)
		}
	default:
		var rep *monitor.Report
		if rep, err = monitor.BuildReport(store, w.StartOr(""), w.End, nil); err == nil {
			inc := monitor.AllIncidents(rep)
			n = len(inc)
			if format.value == "csv" {
				_, err = io.WriteString(out, monitor.IncidentsCSV(inc))
			} else {
				_, err = out.Write(pdf.RenderIncidents(inc, nil))
			}
		}
	}
	if err != nil {
		return fail(err)
	}
	if *output != "" {
		fmt.Fprintf(stderr, "imon-cli: wrote %d %s to %s\n", n, what, *output)
	}
	return 0
}

func cmdForget(args []string) int {
	fs := newFlagSet("forget", "Delete every recorded check of the given websites, so their statistics start again from zero.\n"+
		"The sites stay monitored unless they were removed. This cannot be undone.")
	var urls multiFlag
	fs.Var(&urls, "url", "Website whose history is deleted (repeatable)")
	removed := fs.Bool("removed", false, "Delete the history of every site that is no longer monitored")
	olderThan := fs.String("older-than", "", "Delete every day of history older than this: 6mo, 2y, 90d (the app does it by itself: Keep history)")
	db := addDataArg(fs)
	if code, ok := parse(fs, args); !ok {
		return code
	}
	if len(urls) == 0 && !*removed && *olderThan == "" {
		fmt.Fprintln(stderr, "imon-cli: give --url URL (repeatable), --removed or --older-than 6mo")
		return 2
	}
	store, err := monitor.OpenStore(*db)
	if err != nil {
		return fail(err)
	}
	defer store.Close()
	if *olderThan != "" {
		cutoff, ok := (monitor.Settings{KeepHistory: *olderThan}).HistoryCutoff(time.Now())
		if n, _, valid := monitor.ParseKeep(*olderThan); !valid || n == 0 || !ok {
			fmt.Fprintln(stderr, "imon-cli: --older-than is a number of days, months or years: 90d, 6mo, 2y")
			return 2
		}
		days, err := store.PruneBefore(cutoff)
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(stdout, "Deleted %d day(s) of history older than %s (%s).\n", days, monitor.KeepLabel(*olderThan), cutoff.Format("2006-01-02"))
		if len(urls) == 0 && !*removed {
			return 0
		}
	}
	targets := append([]string(nil), urls...)
	if *removed {
		all, _ := store.URLs()
		kinds, _ := store.SiteKinds()
		for _, u := range all {
			if _, monitored := kinds[u]; !monitored && !contains(targets, u) {
				targets = append(targets, u)
			}
		}
	}
	if len(targets) == 0 {
		fmt.Fprintln(stdout, "Nothing to delete: every recorded check belongs to a monitored site.")
		return 0
	}
	n, err := store.DeleteHistory(targets...)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "Deleted %d check(s) of %d site(s):\n", n, len(targets))
	for _, u := range targets {
		fmt.Fprintln(stdout, "  "+u)
	}
	return 0
}
