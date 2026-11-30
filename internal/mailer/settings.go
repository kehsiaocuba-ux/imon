package mailer

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/secret"
)

// ConfigFrom turns the saved settings into a mail configuration. The
// password comes from IMON_SMTP_PASSWORD, the protected password or the clear
// text one, in that order.
func ConfigFrom(e monitor.EmailSettings) (Config, error) {
	c := Config{Host: e.Host, Port: e.Port, Security: e.Security, Username: e.Username, From: e.From, To: e.To}
	switch {
	case os.Getenv("IMON_SMTP_PASSWORD") != "":
		c.Password = os.Getenv("IMON_SMTP_PASSWORD")
	case e.PasswordProtected != "":
		p, err := secret.Unprotect(e.PasswordProtected)
		if err != nil {
			return c, fmt.Errorf("the saved email password cannot be read (enter it again in the email settings): %w", err)
		}
		c.Password = p
	default:
		c.Password = e.Password
	}
	if !e.Configured() {
		return c, errors.New("email is not set up yet: enter the mail server and the recipients in the email settings")
	}
	return c, nil
}

// SetPassword stores password in e: protected when the system allows it.
func SetPassword(e *monitor.EmailSettings, password string) error {
	e.PasswordProtected, e.Password = "", ""
	if password == "" {
		return nil
	}
	if secret.Supported() {
		p, err := secret.Protect(password)
		if err != nil {
			return err
		}
		e.PasswordProtected = p
		return nil
	}
	e.Password = password
	return nil
}

// Scheduled is an automatic report that is due.
type Scheduled struct {
	Key          string // identifies the day or the week (saved as LastSent)
	Since, Until string // the report window
	Label        string // e.g. "Yesterday (2026-11-26)"
	Slug         string // for file names, e.g. "daily-2026-11-26"
}

// Due tells whether the automatic report is due at now (local time): the
// daily report (yesterday) from the configured hour on, the weekly report
// (the previous Monday-to-Sunday week) from Monday at that hour on. A report
// missed while imon was closed is sent when it runs again.
func Due(e monitor.EmailSettings, now time.Time) (Scheduled, bool) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch e.Schedule {
	case "daily":
		key := midnight.Format("2006-01-02")
		if e.LastSent == key || now.Hour() < e.Hour {
			return Scheduled{}, false
		}
		start := midnight.AddDate(0, 0, -1)
		return Scheduled{Key: key, Since: monitor.ISO(start), Until: monitor.ISO(midnight),
			Label: "Yesterday (" + start.Format("2006-01-02") + ")", Slug: "daily-" + start.Format("2006-01-02")}, true
	case "weekly":
		monday := midnight.AddDate(0, 0, -((int(now.Weekday()) + 6) % 7))
		y, wk := monday.ISOWeek()
		key := fmt.Sprintf("%d-W%02d", y, wk)
		if e.LastSent == key || (now.Weekday() == time.Monday && now.Hour() < e.Hour) {
			return Scheduled{}, false
		}
		start := monday.AddDate(0, 0, -7)
		return Scheduled{Key: key, Since: monitor.ISO(start), Until: monitor.ISO(monday),
			Label: "Last week (" + start.Format("2006-01-02") + " to " + monday.AddDate(0, 0, -1).Format("2006-01-02") + ")",
			Slug:  "weekly-" + start.Format("2006-01-02")}, true
	}
	return Scheduled{}, false
}
