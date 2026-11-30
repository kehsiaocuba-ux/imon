package service

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

// Ways to send the reports, as chosen in the email settings.
const (
	ModeSignIn   = "signin"   // signed in with the provider (Google, Microsoft...)
	ModePassword = "password" // the provider's mail server with an (app) password
	ModeAdvanced = "advanced" // any mail server, every setting by hand
)

// EmailForm is what the user entered in the email settings (both apps).
type EmailForm struct {
	Mode   string `json:"mode"`
	Preset string `json:"preset"` // mailer.Presets ID (sign-in and password modes)
	// sign-in mode: a new sign-in (empty: keep the saved one)
	Account string `json:"-"`
	Refresh string `json:"-"`
	// password mode: the account; advanced mode: Username
	Address  string `json:"address"`
	Password string `json:"password"` // "" keeps the saved password of the same account
	// advanced mode
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"`
	Username string `json:"username"`
	From     string `json:"from"`
	// every mode
	To       string `json:"to"` // addresses separated by commas
	Schedule string `json:"schedule"`
	Hour     int    `json:"hour"`
	// Force uses a password that does not look like the service's app
	// passwords (the user confirmed it).
	Force bool `json:"force"`
}

// BuildEmail turns the form into email settings, starting from the saved
// ones (cur), and checks them. The time of the last automatic report stays.
func BuildEmail(cur monitor.EmailSettings, f EmailForm) (monitor.EmailSettings, error) {
	e := cur
	valid := false
	for _, c := range view.ScheduleChoices {
		valid = valid || c.Value == f.Schedule
	}
	if !valid {
		return e, fmt.Errorf("unknown automatic report %q", f.Schedule)
	}
	if f.Hour < 0 || f.Hour > 23 {
		return e, errors.New("the hour of the automatic report must be from 0 to 23")
	}
	e.Schedule, e.Hour = f.Schedule, f.Hour
	e.To = mailer.ParseRecipients(f.To)

	switch f.Mode {
	case ModeSignIn:
		p, ok := mailer.PresetByID(f.Preset)
		if !ok || p.OAuth == "" {
			return e, fmt.Errorf("%q cannot be used with a sign-in", f.Preset)
		}
		switch {
		case f.Refresh != "":
			if err := mailer.SetSignIn(&e, p.ID, f.Account, f.Refresh); err != nil {
				return e, err
			}
		case cur.OAuth() && cur.Provider == p.ID && cur.Account != "":
			// keep the saved sign-in
		default:
			return e, errors.New("sign in first (the \"" + mailer.SignInName(p) + "\" button)")
		}
		e.From = ""
		if len(e.To) == 0 {
			e.To = []string{e.Account} // to yourself
		}
	case ModePassword:
		p, ok := mailer.PresetByID(f.Preset)
		if !ok {
			return e, fmt.Errorf("unknown email service %q", f.Preset)
		}
		addr := strings.TrimSpace(f.Address)
		if a, err := mail.ParseAddress(addr); err != nil || a.Address != addr {
			return e, errors.New("enter your " + p.Name + " email address (like you@" + firstDomain(p) + ")")
		}
		password := f.Password
		if strings.Contains(p.PasswordName, "app") {
			password = strings.ReplaceAll(password, " ", "") // Google shows "abcd efgh ijkl mnop"
		}
		samePassword := !cur.OAuth() && cur.Provider == p.ID && strings.EqualFold(cur.Username, addr) &&
			(cur.PasswordProtected != "" || cur.Password != "")
		if password == "" && !samePassword {
			return e, errors.New("enter the " + p.PasswordName)
		}
		if err := mailer.CheckAppPassword(p, password); err != nil && !f.Force {
			return e, err // the apps ask "use it anyway?" (mailer.PasswordFormatError)
		}
		mailer.ClearSignIn(&e)
		e.Provider = p.ID
		e.Host, e.Port, e.Security = p.ServerFor(addr), p.Port, p.Security
		e.Username = addr
		e.From = (&mail.Address{Name: "imon", Address: addr}).String()
		if password != "" {
			if err := mailer.SetPassword(&e, password); err != nil {
				return e, err
			}
		}
		if len(e.To) == 0 {
			e.To = []string{addr} // to yourself
		}
	case ModeAdvanced:
		wasOther := cur.Provider != "" || cur.OAuth()
		mailer.ClearSignIn(&e)
		e.Provider = ""
		e.Host, e.Port, e.Security = strings.TrimSpace(f.Host), f.Port, f.Security
		e.Username = strings.TrimSpace(f.Username)
		e.From = strings.TrimSpace(f.From)
		if e.From == "" && strings.Contains(e.Username, "@") {
			e.From = e.Username
		}
		switch {
		case f.Password != "" || e.Username == "":
			if err := mailer.SetPassword(&e, f.Password); err != nil {
				return e, err
			}
		case wasOther || !strings.EqualFold(cur.Username, e.Username) || !strings.EqualFold(cur.Host, e.Host):
			mailer.SetPassword(&e, "") //nolint:errcheck // another account: its password is needed
		}
	default:
		return e, fmt.Errorf("unknown email mode %q", f.Mode)
	}

	if len(e.To) == 0 {
		return e, errors.New("enter at least one address that receives the reports")
	}
	for _, to := range e.To {
		if _, err := mail.ParseAddress(to); err != nil {
			return e, fmt.Errorf("%q is not a valid email address", to)
		}
	}
	if !e.OAuth() {
		cfg, err := mailer.ConfigFrom(e)
		if err == nil {
			err = cfg.Validate()
		}
		if err != nil {
			return e, err
		}
	}
	return e, nil
}

func firstDomain(p mailer.Preset) string {
	if len(p.Domains) > 0 {
		return p.Domains[0]
	}
	return "example.com"
}
