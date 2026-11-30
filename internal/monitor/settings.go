package monitor

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Settings are the user's preferences, kept in settings.json in the data folder.
type Settings struct {
	// IntervalSeconds between two check cycles.
	IntervalSeconds int `json:"interval_seconds"`
	// TimeoutSeconds for each request.
	TimeoutSeconds int `json:"timeout_seconds"`
	// KeepHistory is how much history is kept: "6mo", "2y", "90d" (older
	// days are deleted once a day, so a long history never slows imon down)
	// or "all". "" (settings of older versions): HistoryDays decides.
	KeepHistory string `json:"keep_history,omitempty"`
	// HistoryDays of history to keep (older days are deleted); 0 keeps
	// everything. Used when KeepHistory is "".
	HistoryDays int `json:"history_days"`
	// BlockedCountsAsDown: count 401/403/406/429 answers (sites refusing
	// automated checks) as down instead of up.
	BlockedCountsAsDown bool `json:"blocked_counts_as_down"`
	// UserAgent sent by the checks ("" = a regular web browser).
	UserAgent string `json:"user_agent,omitempty"`
	// CPUCores imon may use at the same time: 1 (the default) keeps slow
	// computers responsive; 0 uses every core (faster start with a long history).
	CPUCores int `json:"cpu_cores"`
	// WebPort is the port of the Chromebook / Linux app window (0 = automatic).
	WebPort int `json:"web_port,omitempty"`
	// Notifications: tell when the internet or a website goes down or comes back.
	Notifications bool `json:"notifications"`
	// TrayNoteShown: the note "imon keeps running in the notification area" was shown.
	TrayNoteShown bool `json:"tray_note_shown,omitempty"`
	// Email is how reports are sent by email.
	Email EmailSettings `json:"email"`
	// Schedules: reports, lists of checks and incidents made automatically
	// (emailed and / or saved as files).
	Schedules []Schedule `json:"schedules,omitempty"`
}

// Schedule is a report, a list of checks or the incidents made
// automatically on a schedule, and emailed and / or saved in a folder.
type Schedule struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// What: "report" (the figures of every category), "details" (the checks
	// of one category), "incidents" or "checks" (the recent checks).
	What string `json:"what"`
	// Period: resolved when it runs (yesterday, last-24h, last-week,
	// last-month, last-30min, last-3d, last-2w, last-3mo... see
	// ResolvePeriod), or "custom": from Since to Until (ISO times; Until ""
	// is the time it runs).
	Period   string `json:"period"`
	Since    string `json:"since,omitempty"`
	Until    string `json:"until,omitempty"`
	Category string `json:"category,omitempty"` // details: "internet" or a URL
	Kind     string `json:"kind,omitempty"`     // details: internet, reference or user
	Result   string `json:"result,omitempty"`   // details / checks: ok, fail, inconclusive, not-monitored (several: separated by commas)
	URL      string `json:"url,omitempty"`      // checks: one address
	Error    string `json:"error,omitempty"`    // checks: one error
	// Formats: "pdf" and / or "csv".
	Formats []string `json:"formats"`
	// Repeat: "every" - every Every EveryUnit (minutes, hours, days, weeks
	// or months) from Start (ISO; the first run, whose time of day the next
	// runs keep) - or, in schedules of version 3.1.0, "hourly" (at Minute),
	// "daily" (at Hour:Minute), "weekly" (Weekday: 0 Sunday .. 6 Saturday)
	// or "monthly" (Day 1-28).
	Repeat    string `json:"repeat"`
	Every     int    `json:"every,omitempty"`
	EveryUnit string `json:"every_unit,omitempty"`
	Start     string `json:"start,omitempty"`
	Weekday   int    `json:"weekday,omitempty"`
	Day       int    `json:"day,omitempty"`
	Hour      int    `json:"hour"`
	Minute    int    `json:"minute"`
	// Email the files to To with Subject ({tokens} allowed).
	Email   bool     `json:"email"`
	To      []string `json:"to,omitempty"`
	Subject string   `json:"subject,omitempty"`
	// Save the files in Folder as FileName (+ .pdf / .csv; {tokens}
	// allowed); an existing file is replaced only with Overwrite (otherwise
	// " (2)", " (3)"... is added).
	Save      bool   `json:"save"`
	Folder    string `json:"folder,omitempty"`
	FileName  string `json:"file_name,omitempty"`
	Overwrite bool   `json:"overwrite,omitempty"`
	// Paused: not run until resumed.
	Paused bool `json:"paused,omitempty"`
	// LastDue: the due time of the last run (ISO); LastRun: when it ran and
	// LastResult: what happened.
	LastDue    string `json:"last_due,omitempty"`
	LastRun    string `json:"last_run,omitempty"`
	LastResult string `json:"last_result,omitempty"`
}

// PeriodArgs are the period of a schedule as ResolvePeriod takes it
// (period, since, until).
func (sc Schedule) PeriodArgs() (period, since, until string) {
	if sc.Period == "custom" {
		return "", sc.Since, sc.Until
	}
	return sc.Period, "", ""
}

// EmailSettings: the mail server, the recipients and the automatic report.
type EmailSettings struct {
	// Provider is the email service chosen in the settings ("gmail",
	// "outlook", "yahoo"... see mailer.Presets); "" is a mail server entered by hand.
	Provider string `json:"provider,omitempty"`
	// Auth is "oauth" when the user signed in with the provider (Google,
	// Microsoft...) and allowed imon to send email; "" uses a password.
	Auth string `json:"auth,omitempty"`
	// Account is the address the user signed in with (Auth "oauth").
	Account string `json:"account,omitempty"`
	// RefreshTokenProtected is the sign-in (OAuth refresh token) encrypted
	// for the Windows user; RefreshToken is the same in clear text on systems
	// without protection (settings.json is then readable by this user only).
	RefreshTokenProtected string `json:"refresh_token_protected,omitempty"`
	RefreshToken          string `json:"refresh_token,omitempty"`

	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"` // starttls, tls or none
	Username string `json:"username"`
	// PasswordProtected is the password encrypted for the Windows user (DPAPI).
	PasswordProtected string `json:"password_protected,omitempty"`
	// Password in clear text, for systems without protection (or use the
	// IMON_SMTP_PASSWORD environment variable).
	Password string   `json:"password,omitempty"`
	From     string   `json:"from"`
	To       []string `json:"to"`
	// Schedule of the automatic report: "" (never), "daily" or "weekly" (Mondays).
	Schedule string `json:"schedule"`
	// Hour (0-23, local time) when the automatic report is sent.
	Hour int `json:"hour"`
	// LastSent identifies the last automatic report sent (a day or a week).
	LastSent string `json:"last_sent,omitempty"`
}

// Configured reports whether the sender (a mail server, or a signed-in
// account) and a recipient are set.
func (e EmailSettings) Configured() bool {
	if len(e.To) == 0 {
		return false
	}
	if e.OAuth() {
		return e.Account != "" && (e.RefreshTokenProtected != "" || e.RefreshToken != "")
	}
	return e.Host != ""
}

// OAuth reports whether email is sent through a signed-in account.
func (e EmailSettings) OAuth() bool { return e.Auth == "oauth" }

// NewChecker returns a checker configured by these settings.
func (s Settings) NewChecker() *Checker {
	c := NewChecker(s.Timeout())
	c.BlockedCountsAsDown = s.BlockedCountsAsDown
	c.UserAgent = s.UserAgent
	return c
}

// Limits of "Check every": checking more often than MinIntervalSeconds
// only loads the computer and the network (a cycle must also have time to
// finish: see service.Core.MinIntervalSeconds), and once a day is the least.
const (
	DefaultIntervalSeconds = 300
	MinIntervalSeconds     = 10
	MaxIntervalSeconds     = 24 * 3600
)

// DefaultSettings: check every 5 minutes, 5 s timeout, keep one year of history.
func DefaultSettings() Settings {
	return Settings{IntervalSeconds: DefaultIntervalSeconds, TimeoutSeconds: 5, KeepHistory: "1y", HistoryDays: 365, CPUCores: 1, Notifications: true,
		Email: EmailSettings{Port: 587, Security: "starttls", Hour: 8}}
}

// Interval is the time between two cycles.
func (s Settings) Interval() time.Duration { return time.Duration(s.IntervalSeconds) * time.Second }

// Timeout is the per-request timeout.
func (s Settings) Timeout() time.Duration { return time.Duration(s.TimeoutSeconds) * time.Second }

func (s Settings) normalized() Settings {
	d := DefaultSettings()
	switch {
	case s.IntervalSeconds <= 0:
		s.IntervalSeconds = d.IntervalSeconds
	case s.IntervalSeconds < MinIntervalSeconds:
		s.IntervalSeconds = MinIntervalSeconds
	case s.IntervalSeconds > MaxIntervalSeconds:
		s.IntervalSeconds = MaxIntervalSeconds
	}
	if s.TimeoutSeconds < 1 {
		s.TimeoutSeconds = d.TimeoutSeconds
	}
	if s.HistoryDays < 0 {
		s.HistoryDays = d.HistoryDays
	}
	if _, _, ok := ParseKeep(s.KeepHistory); !ok && s.KeepHistory != "" {
		s.KeepHistory = d.KeepHistory
	}
	if s.CPUCores < 0 {
		s.CPUCores = d.CPUCores
	}
	if s.WebPort < 0 || s.WebPort > 65535 {
		s.WebPort = 0
	}
	if s.Email.Hour < 0 || s.Email.Hour > 23 {
		s.Email.Hour = 8
	}
	return s
}

// LoadSettings reads settings.json from dir (defaults when it does not exist).
func LoadSettings(dir string) (Settings, error) {
	s := DefaultSettings()
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	s.KeepHistory = "" // settings of older versions: history_days decides
	if err := json.Unmarshal(b, &s); err != nil {
		return DefaultSettings(), err
	}
	return s.normalized(), nil
}

// SaveSettings writes settings.json in dir.
func SaveSettings(dir string, s Settings) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // keep "imon <me@example.com>" readable
	enc.SetIndent("", "  ")
	if err := enc.Encode(s.normalized()); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// readable by this user only: it can hold the email password or sign-in
	return writeAtomicMode(filepath.Join(dir, "settings.json"), b.Bytes(), 0o600)
}

// KeepUnits are the units of KeepHistory: d (days), mo (months), y (years).
var KeepUnits = []struct {
	Suffix, Singular, Plural string
	Max                      int
}{{"d", "day", "days", 3650}, {"mo", "month", "months", 120}, {"y", "year", "years", 10}}

// ParseKeep reads a KeepHistory value: n and unit ("d", "mo", "y"), or
// n == 0 for "all" (keep everything).
func ParseKeep(v string) (n int, unit string, ok bool) {
	if v == "all" {
		return 0, "", true
	}
	for _, u := range KeepUnits {
		if num, found := strings.CutSuffix(v, u.Suffix); found && num != "" {
			if x, err := strconv.Atoi(num); err == nil && x >= 1 && x <= u.Max && !strings.HasSuffix(num, "m") {
				return x, u.Suffix, true
			}
		}
	}
	return 0, "", false
}

// KeepLabel describes a KeepHistory value: "1 year", "6 months", "everything".
func KeepLabel(v string) string {
	n, unit, ok := ParseKeep(v)
	if !ok {
		return v
	}
	if n == 0 {
		return "everything"
	}
	for _, u := range KeepUnits {
		if u.Suffix == unit {
			if n == 1 {
				return "1 " + u.Singular
			}
			return strconv.Itoa(n) + " " + u.Plural
		}
	}
	return v
}

// Keep is the KeepHistory in effect ("all", "1y", "90d"...), older settings
// files (HistoryDays) included.
func (s Settings) Keep() string {
	if s.KeepHistory != "" {
		return s.KeepHistory
	}
	if s.HistoryDays <= 0 {
		return "all"
	}
	return strconv.Itoa(s.HistoryDays) + "d"
}

// HistoryCutoff is the time before which history is deleted at nowT
// (false: everything is kept).
func (s Settings) HistoryCutoff(nowT time.Time) (time.Time, bool) {
	n, unit, ok := ParseKeep(s.Keep())
	if !ok || n == 0 {
		return time.Time{}, false
	}
	switch unit {
	case "y":
		return nowT.AddDate(-n, 0, 0), true
	case "mo":
		return nowT.AddDate(0, -n, 0), true
	}
	return nowT.AddDate(0, 0, -n), true
}
