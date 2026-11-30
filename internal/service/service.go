// Package service is the part of the imon apps that does the work, shared by
// the Windows window (internal/gui) and the Chromebook / Linux app
// (internal/webui): the settings, the monitoring loop, checks on demand, the
// speed test, deleting history, and email reports (on demand and automatic).
//
// It also keeps imon light on slow computers: by default imon runs on one
// processor core at a lower priority than the programs the user works with.
package service

import (
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/speedtest"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

// Core is one running imon: its data folder, history and monitoring.
type Core struct {
	DataDir string
	Store   *monitor.Store
	Mon     *monitor.ActiveMonitor

	// OnResults is called (from a background goroutine) when the history
	// changed: new check results or deleted history.
	OnResults func()
	// OnStatus is called with a message for the status line.
	OnStatus func(text string)
	// OnAlert is called when the internet or a website goes down or comes
	// back, if notifications are on (Settings.Notifications).
	OnAlert func(a Alert)

	mu           sync.Mutex
	settings     monitor.Settings
	settingsErr  error
	checker      *monitor.Checker
	checking     bool
	speedRunning bool
	prunedDay    string
	lastStatus   string
	// refusedAccount: the sign-in the mail server refused for the automatic
	// report (see signInOf); it is not retried until the settings change
	refusedAccount string
	alerts         alertState
	logFile        *os.File
	heartbeatStop  chan struct{}
	stopped        bool
}

// New reads the settings of dataDir and applies the processor limits.
func New(dataDir string) *Core {
	c := &Core{DataDir: dataDir}
	s, err := monitor.LoadSettings(dataDir)
	if err != nil {
		c.settingsErr = err
		s = monitor.DefaultSettings()
	}
	c.settings = s
	ApplyCPULimit(s.CPUCores)
	LowerPriority()
	if err := oauth.LoadClients(dataDir); err != nil {
		log.Printf("imon: %v", err)
	}
	return c
}

// Open creates the data folder, starts the log (imon.log; also on stderr
// when alsoStderr) and loads the history. It can take a few seconds with a
// long history.
func (c *Core) Open(alsoStderr bool) error {
	if err := os.MkdirAll(c.DataDir, 0o755); err != nil {
		return err
	}
	if f, err := os.OpenFile(filepath.Join(c.DataDir, "imon.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		c.logFile = f
		if alsoStderr {
			log.SetOutput(io.MultiWriter(f, os.Stderr))
		} else {
			log.SetOutput(f)
		}
	}
	if c.settingsErr != nil {
		log.Printf("imon: settings.json: %v (using the defaults)", c.settingsErr)
	}
	store, err := monitor.OpenStore(c.DataDir)
	if err != nil {
		return err
	}
	if _, err := store.EnsureReferenceSites(nil); err != nil {
		store.Close()
		return err
	}
	c.Store = store
	c.mu.Lock()
	c.checker = c.settings.NewChecker()
	c.mu.Unlock()
	c.Prune()
	return nil
}

// Settings returns a copy of the current settings.
func (c *Core) Settings() monitor.Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.settings
	s.Email.To = append([]string(nil), s.Email.To...)
	s.Schedules = append([]monitor.Schedule(nil), s.Schedules...)
	for i := range s.Schedules {
		s.Schedules[i].To = append([]string(nil), s.Schedules[i].To...)
		s.Schedules[i].Formats = append([]string(nil), s.Schedules[i].Formats...)
	}
	return s
}

// UpdateSettings changes the settings and saves settings.json.
func (c *Core) UpdateSettings(change func(s *monitor.Settings)) error {
	c.mu.Lock()
	change(&c.settings)
	s := c.settings
	c.mu.Unlock()
	return monitor.SaveSettings(c.DataDir, s)
}

// Prune deletes the history older than the settings keep (once a day).
func (c *Core) Prune() {
	today := time.Now().UTC().Format("2006-01-02")
	c.mu.Lock()
	if c.prunedDay == today || c.Store == nil {
		c.mu.Unlock()
		return
	}
	c.prunedDay = today
	c.mu.Unlock()
	c.pruneNow()
}

// pruneNow deletes the history older than the settings keep; it returns
// how many days were deleted.
func (c *Core) pruneNow() (int, error) {
	s := c.Settings()
	cutoff, ok := s.HistoryCutoff(time.Now())
	if !ok || c.Store == nil {
		return 0, nil
	}
	n, err := c.Store.PruneBefore(cutoff)
	if err != nil {
		log.Printf("imon: cleaning old history: %v", err)
	} else if n > 0 {
		log.Printf("imon: removed %d day(s) of history older than %s", n, monitor.KeepLabel(s.Keep()))
	}
	return n, err
}

// SetKeepHistory changes how much history is kept ("6mo", "2y", "all") and
// deletes what is older at once, in the background (done is called after).
func (c *Core) SetKeepHistory(keep string, done func(deleted int, err error)) error {
	if _, _, ok := monitor.ParseKeep(keep); !ok {
		return fmt.Errorf("keep the history of 1 to 120 months, 1 to 10 years, or everything")
	}
	if err := c.UpdateSettings(func(s *monitor.Settings) { s.KeepHistory = keep }); err != nil {
		return err
	}
	go func() {
		n, err := c.pruneNow()
		switch {
		case err != nil:
			c.status("The old history could not be deleted: " + err.Error())
		case n > 0:
			c.status(fmt.Sprintf("imon keeps %s of history: %d older day(s) deleted.", monitor.KeepLabel(keep), n))
			c.changed()
		default:
			c.status(fmt.Sprintf("imon keeps %s of history.", monitor.KeepLabel(keep)))
		}
		if done != nil {
			done(n, err)
		}
	}()
	return nil
}

func (c *Core) status(text string) {
	c.mu.Lock()
	c.lastStatus = text
	c.mu.Unlock()
	if c.OnStatus != nil {
		c.OnStatus(text)
	}
}

// LastStatus is the last status message.
func (c *Core) LastStatus() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastStatus
}

func (c *Core) changed() {
	if c.OnResults != nil {
		c.OnResults()
	}
}

// StartMonitor checks every site now and then at the configured interval.
// It also starts the audit of the monitoring: the time since imon last ran
// is recorded as not monitored, with its reason (see monitor.Gap).
func (c *Core) StartMonitor() error {
	s := c.Settings()
	var mon *monitor.ActiveMonitor
	mon, err := monitor.NewActiveMonitor(c.Store, nil, s.Interval(), s.Timeout(), func(results []monitor.Result) {
		up := 0
		for _, r := range results {
			if r.Available {
				up++
			}
		}
		c.status(fmt.Sprintf("Last check at %s: %d of %d sites answered. Next check at %s.",
			time.Now().Format("15:04:05"), up, len(results), mon.NextDue().Format("15:04:05")))
		c.observe(results)
		c.changed()
	})
	if err != nil {
		return err
	}
	mon.Checker = s.NewChecker()
	mon.OnSkipped = func(err error) {
		c.status(fmt.Sprintf("%s: %s. imon records this time as not monitored and tries again at %s.",
			time.Now().Format("15:04:05"), skippedText(err), mon.NextDue().Format("15:04:05")))
		c.changed()
	}
	c.startAudit(s)
	c.Mon = mon
	mon.Start()
	return nil
}

// skippedText explains a cycle that could not check.
func skippedText(err error) string {
	if errors.Is(err, monitor.ErrNoNetwork) {
		return "This computer is not connected to any network (cable unplugged, Wi-Fi off or airplane mode): nothing was checked"
	}
	if errors.Is(err, monitor.ErrBlockedHere) {
		return "A security program on this computer (firewall or antivirus) blocked every check"
	}
	return err.Error()
}

// startAudit records why imon was not monitoring since it last ran and
// keeps a heartbeat (the last moment imon was seen running, for power cuts).
func (c *Core) startAudit(s monitor.Settings) {
	c.Store.Audit = true
	gap, err := c.Store.StartAudit(time.Now(), s.Interval(), monitor.BootTime())
	if err != nil {
		log.Printf("imon: recording the time imon was not running: %v", err)
	}
	if gap != nil {
		log.Printf("imon: not monitored from %s to %s: %s", gap.From, gap.To, gap.Reason)
	}
	stop := make(chan struct{})
	c.mu.Lock()
	c.heartbeatStop = stop
	c.mu.Unlock()
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-t.C:
				if err := c.Store.Heartbeat(now); err != nil {
					log.Printf("imon: heartbeat: %v", err)
				}
			}
		}
	}()
}

// Suspend is called when the computer goes to sleep: until Resume the time
// is recorded as not monitored (asleep).
func (c *Core) Suspend() {
	if c.Store == nil || !c.Store.Audit {
		return
	}
	if err := c.Store.OpenGap(time.Now(), monitor.ReasonAsleep); err != nil {
		log.Printf("imon: recording sleep: %v", err)
	}
}

// Resume is called when the computer wakes up: the sleep gap ends and the
// sites are checked again soon.
func (c *Core) Resume() {
	if c.Store == nil || !c.Store.Audit {
		return
	}
	if g, ok := c.Store.OpenGapNow(); ok && g.Reason == monitor.ReasonAsleep {
		if err := c.Store.CloseGap(time.Now()); err != nil {
			log.Printf("imon: recording the wake-up: %v", err)
		}
	}
	c.changed()
}

// MinIntervalSeconds is the safe minimum of "Check every" on this computer:
// at least monitor.MinIntervalSeconds, twice the time-out of a check, and
// half again the time the last check of every site took.
func (c *Core) MinIntervalSeconds() int {
	s := c.Settings()
	m := max(monitor.MinIntervalSeconds, 2*s.TimeoutSeconds)
	if c.Mon != nil {
		if d := c.Mon.LastCycleDuration(); d > 0 {
			m = max(m, int(math.Ceil(d.Seconds()*1.5)))
		}
	}
	return m
}

// SetInterval changes the time between two checks (refused below
// MinIntervalSeconds).
func (c *Core) SetInterval(seconds int) error {
	if min := c.MinIntervalSeconds(); seconds < min {
		return view.TooOftenError(min)
	}
	if seconds > monitor.MaxIntervalSeconds {
		return view.TooRarelyError()
	}
	err := c.UpdateSettings(func(s *monitor.Settings) { s.IntervalSeconds = seconds })
	if c.Mon != nil {
		c.Mon.SetInterval(c.Settings().Interval())
	}
	if c.Store != nil && c.Store.Audit { // the checks due from now on (missed checks are counted with it)
		if rerr := c.Store.RecordInterval(time.Now(), time.Duration(seconds)*time.Second); rerr != nil {
			log.Printf("imon: recording the interval: %v", rerr)
		}
	}
	return err
}

// SetSiteInterval changes how often the website u is checked (seconds; 0:
// as often as the internet); it is checked now and then on its new schedule.
func (c *Core) SetSiteInterval(u string, seconds int) error {
	if seconds != 0 {
		if min := c.MinIntervalSeconds(); seconds < min {
			return view.TooOftenError(min)
		}
		if seconds > monitor.MaxIntervalSeconds {
			return view.TooRarelyError()
		}
	}
	if err := c.Store.SetSiteInterval(u, seconds); err != nil {
		return err
	}
	if c.Mon != nil {
		c.Mon.Reschedule(u)
	}
	c.changed()
	return nil
}

// SetNotifications turns the notifications (alerts) on or off.
func (c *Core) SetNotifications(on bool) error {
	return c.UpdateSettings(func(s *monitor.Settings) { s.Notifications = on })
}

// SetCPUCores changes how many processor cores imon may use (0 = all).
func (c *Core) SetCPUCores(n int) error {
	ApplyCPULimit(n)
	return c.UpdateSettings(func(s *monitor.Settings) { s.CPUCores = n })
}

// Checking reports whether a check started with RunCheck is running.
func (c *Core) Checking() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.checking
}

// RunCheck checks urls (plus the reference sites when withReference) in the
// background and records them as one cycle; urls == nil and !withReference
// checks every site. It returns false when a check is already running.
func (c *Core) RunCheck(urls []string, withReference bool) bool {
	c.mu.Lock()
	if c.checking {
		c.mu.Unlock()
		return false
	}
	c.checking = true
	checker := c.checker
	c.mu.Unlock()
	go func() {
		defer func() {
			c.mu.Lock()
			c.checking = false
			c.mu.Unlock()
			c.changed()
		}()
		var results []monitor.Result
		var err error
		if urls == nil && !withReference {
			results, err = monitor.CheckAll(c.Store, checker)
		} else {
			results, err = monitor.CheckURLs(c.Store, checker, urls, withReference)
		}
		if errors.Is(err, monitor.ErrNoNetwork) || errors.Is(err, monitor.ErrBlockedHere) {
			c.status(skippedText(err) + ". imon records this time as not monitored.")
			return
		}
		if err != nil {
			c.status("The check could not be saved: " + err.Error())
			return
		}
		kinds, _ := c.Store.SiteKinds()
		c.status(view.CheckMessage(results, kinds))
		c.observe(results)
	}()
	return true
}

// SpeedRunning reports whether a speed test runs.
func (c *Core) SpeedRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.speedRunning
}

// SpeedTest measures the internet speed in the background (up to about 30
// seconds) and calls done with the result (nil: another test was running).
func (c *Core) SpeedTest(done func(r *speedtest.Result)) bool {
	c.mu.Lock()
	if c.speedRunning {
		c.mu.Unlock()
		return false
	}
	c.speedRunning = true
	c.mu.Unlock()
	refs, _ := c.Store.SiteURLs(monitor.KindReference)
	go func() {
		r := speedtest.RunExclusive(speedtest.Options{PingHosts: refs})
		if r != nil {
			if err := c.Store.RecordSpeedtest(r.Record()); err != nil {
				log.Printf("imon: saving the speed test: %v", err)
			}
			msg := "Internet speed: " + speedtest.Format(r)
			if len(r.Errors) > 0 {
				msg += " - " + r.ErrorSummary()
			}
			c.status(msg)
		}
		c.mu.Lock()
		c.speedRunning = false
		c.mu.Unlock()
		if done != nil {
			done(r)
		}
		c.changed()
	}()
	return true
}

// DeleteHistory deletes the checks of urls in the background; what names
// them in the status messages ("the history of https://...").
func (c *Core) DeleteHistory(urls []string, what string, done func(err error)) {
	c.status("Deleting " + what + "...")
	go func() {
		n, err := c.Store.DeleteHistory(urls...)
		if err != nil {
			c.status("Could not delete " + what + ": " + err.Error())
		} else {
			c.status(fmt.Sprintf("Deleted %s - %s check(s) removed.", what, view.Thousands(n)))
		}
		if done != nil {
			done(err)
		}
		c.changed()
	}()
}

// RemovedSites lists the sites that are no longer monitored but still have
// recorded checks, and how many checks they have in total.
func (c *Core) RemovedSites() ([]string, int) {
	urls, _ := c.Store.URLs()
	kinds, _ := c.Store.SiteKinds()
	var removed []string
	total := 0
	for _, u := range urls {
		if _, monitored := kinds[u]; !monitored {
			n, _ := c.Store.Count(monitor.Query{URL: u})
			removed = append(removed, u)
			total += n
		}
	}
	return removed, total
}

// --- email ----------------------------------------------------------------------------

// saveRefresh keeps a renewed sign-in (the provider replaced the refresh token).
func (c *Core) saveRefresh(token string) {
	err := c.UpdateSettings(func(s *monitor.Settings) {
		if s.Email.OAuth() {
			if err := mailer.SetRefreshToken(&s.Email, token); err != nil {
				log.Printf("imon: keeping the renewed sign-in: %v", err)
			}
		}
	})
	if err != nil {
		log.Printf("imon: saving settings: %v", err)
	}
}

// Deliver sends a mail with the email settings e.
func (c *Core) Deliver(e monitor.EmailSettings, m mailer.Message) error {
	saved := c.Settings().Email
	save := func(token string) {
		// only the saved account is renewed in settings.json (not one being set up)
		if saved.OAuth() && saved.Account == e.Account && saved.Provider == e.Provider {
			c.saveRefresh(token)
		}
	}
	return mailer.Deliver(e, m, save)
}

// SendTest sends a short test mail with the (maybe not yet saved) settings e.
func (c *Core) SendTest(e monitor.EmailSettings) error {
	return c.Deliver(e, mailer.Message{Subject: "imon test email",
		Text: "This is a test email from imon.\n\nSent with: " + mailer.DescribeSender(e) +
			"\nReports will be sent to: " + strings.Join(e.To, ", ") + "\n-- \nimon"})
}

// SendReport builds the report of a window and mails it. label and slug
// rename the window (automatic reports: "Yesterday (2026-11-26)").
func (c *Core) SendReport(e monitor.EmailSettings, period, since, until, label, slug string) error {
	if !e.Configured() {
		return errors.New("email is not set up yet: open the email settings first")
	}
	avail, err := monitor.BuildAvailability(c.Store, period, since, until, nil, time.Time{})
	if err != nil {
		return err
	}
	if label != "" {
		avail.Window.Label, avail.Window.Period = label, slug
	}
	return c.Deliver(e, mailer.ReportMessage(avail, view.ReportEmailText(avail)))
}

// Limits of the lists sent by email (attachments must stay small enough for
// every mail service; saving as CSV in the app has no limit).
const (
	MailPDFRows = 5000
	MailCSVRows = 50000
)

// recipients replaces the recipients of e when to is not empty.
func recipients(e monitor.EmailSettings, to []string) monitor.EmailSettings {
	if len(to) > 0 {
		e.To = to
	}
	return e
}

// SendDetails mails the checks of one report category (with a result
// filter): the newest MailPDFRows in the PDF, MailCSVRows in the CSV.
func (c *Core) SendDetails(e monitor.EmailSettings, to []string, category, period, since, until, result string) error {
	e = recipients(e, to)
	if !e.Configured() {
		return errors.New("email is not set up yet: open the email settings first")
	}
	forPDF, err := monitor.BuildDetails(c.Store, category, period, since, until, MailPDFRows, 0, result, time.Time{})
	if err != nil {
		return err
	}
	forCSV, err := monitor.BuildDetails(c.Store, category, period, since, until, MailCSVRows, 0, result, time.Time{})
	if err != nil {
		return err
	}
	m := mailer.DetailsMessage(forPDF, view.DetailsEmailText(forPDF, forPDF.RowCount()))
	m.Attachments[1].Data = []byte(monitor.DetailsCSV(forCSV))
	return c.Deliver(e, m)
}

// SendIncidents mails every incident of the user's websites.
func (c *Core) SendIncidents(e monitor.EmailSettings, to []string) error {
	e = recipients(e, to)
	if !e.Configured() {
		return errors.New("email is not set up yet: open the email settings first")
	}
	rep, err := monitor.BuildReport(c.Store, "", "", nil)
	if err != nil {
		return err
	}
	incidents := monitor.AllIncidents(rep)
	return c.Deliver(e, mailer.IncidentsMessage(incidents, view.IncidentsEmailText(incidents), view.LocalTime))
}

// SendChecks mails the checks (and the periods not monitored) matching
// the filter f: the newest MailPDFRows in the PDF, the newest MailCSVRows
// in the CSV.
func (c *Core) SendChecks(e monitor.EmailSettings, to []string, f view.RecentFilter) error {
	e = recipients(e, to)
	if !e.Configured() {
		return errors.New("email is not set up yet: open the email settings first")
	}
	q, w, err := f.Query(time.Time{})
	if err != nil {
		return err
	}
	forCSV, total, err := c.Store.Recent(q, MailCSVRows, 0) // newest first
	if err != nil {
		return err
	}
	newest := forCSV[:min(len(forCSV), MailPDFRows)]
	oldestFirst := make([]monitor.Entry, len(forCSV))
	for i, x := range forCSV {
		oldestFirst[len(forCSV)-1-i] = x
	}
	note := fmt.Sprintf("%s - %s row(s), newest first.", f.Describe(w), view.Thousands(total))
	if total > len(newest) {
		note = fmt.Sprintf("%s - the newest %s of %s rows (the CSV has the newest %s).", f.Describe(w), view.Thousands(len(newest)),
			view.Thousands(total), view.Thousands(len(forCSV)))
	}
	title := fmt.Sprintf("%s (%s row(s))", f.Describe(w), view.Thousands(total))
	m := mailer.ChecksMessage(title, newest, note, monitor.ChecksCSV(oldestFirst), view.ChecksEmailText(newest, total, note), view.LocalTime)
	return c.Deliver(e, m)
}

// ScheduleLoop sends the automatic report and runs the scheduled reports
// when they are due (checked every minute; it never returns). A failure of
// the automatic report is retried 30 minutes later.
func (c *Core) ScheduleLoop() {
	var retryAfter time.Time
	time.Sleep(30 * time.Second) // let the first check finish first
	for {
		c.SendDueReport(time.Now(), &retryAfter)
		c.RunDueSchedules(time.Now())
		time.Sleep(time.Minute)
	}
}

// SendDueReport sends the automatic report if it is due at now; it returns
// true when one was sent. After a failure nothing is tried before *retryAfter.
func (c *Core) SendDueReport(now time.Time, retryAfter *time.Time) bool {
	s := c.Settings()
	due, ok := mailer.Due(s.Email, now)
	if !ok || !s.Email.Configured() || now.Before(*retryAfter) {
		return false
	}
	account := signInOf(s.Email)
	c.mu.Lock()
	refused := c.refusedAccount != "" && c.refusedAccount == account
	c.mu.Unlock()
	if refused {
		return false // the server refused this password: wait until the settings change
	}
	if err := c.SendReport(s.Email, "", due.Since, due.Until, due.Label, due.Slug); err != nil {
		log.Printf("imon: automatic report: %v", err)
		var ae *mailer.AuthError
		if errors.As(err, &ae) || errors.Is(err, oauth.ErrExpired) {
			// trying the same password again only gets the account blocked
			c.mu.Lock()
			c.refusedAccount = account
			c.mu.Unlock()
			c.status("The automatic report was not sent: " + err.Error() + " imon will try again after you change the email settings.")
			return false
		}
		c.status("The automatic report could not be sent (imon tries again in 30 minutes): " + err.Error())
		*retryAfter = now.Add(30 * time.Minute)
		return false
	}
	if err := c.UpdateSettings(func(st *monitor.Settings) { st.Email.LastSent = due.Key }); err != nil {
		log.Printf("imon: saving settings: %v", err)
	}
	c.status(fmt.Sprintf("The automatic report (%s) was sent to %s.", due.Label, strings.Join(s.Email.To, ", ")))
	return true
}

// signInOf identifies the account and password (or sign-in) of e.
func signInOf(e monitor.EmailSettings) string {
	return strings.Join([]string{e.Provider, e.Host, e.Username, e.Account, e.PasswordProtected, e.Password,
		e.RefreshTokenProtected, e.RefreshToken}, "\x00")
}

// Shutdown stops monitoring and closes the history; reason (a
// monitor.Stop... constant) tells why imon stops: the time until it runs
// again is recorded as not monitored for that reason. Only the first call
// counts.
func (c *Core) Shutdown(reason string) {
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	c.stopped = true
	if c.heartbeatStop != nil {
		close(c.heartbeatStop)
	}
	c.mu.Unlock()
	if c.Mon != nil {
		c.Mon.Stop(3 * time.Second)
	}
	if c.Store != nil {
		if c.Store.Audit {
			if reason == "" {
				reason = monitor.StopClosed
			}
			now := time.Now()
			if err := c.Store.CloseGap(now); err != nil { // e.g. no network until now
				log.Printf("imon: recording the stop: %v", err)
			}
			if err := c.Store.RecordStop(now, reason); err != nil {
				log.Printf("imon: recording the stop: %v", err)
			}
		}
		c.Store.Close()
	}
	if c.logFile != nil {
		log.SetOutput(os.Stderr)
		c.logFile.Close()
	}
}
