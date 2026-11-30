package mailer

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

// Explain turns a refused sign-in into advice for the user's email service
// (what to do, in plain words); the server's own answer stays at the end.
// Other errors are returned unchanged.
func Explain(e monitor.EmailSettings, err error) error {
	var ae *AuthError
	if err == nil || !errors.As(err, &ae) || ae.OAuth {
		return err
	}
	answer := ae.Err.Error()
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(strings.ToLower(answer), strings.ToLower(p)) {
				return true
			}
		}
		return false
	}
	p, ok := PresetByID(e.Provider)
	if !ok {
		return &explained{fmt.Sprintf("the mail server %s refused the user name or the password. Check them (your email provider may need an app password). Server answer: %s", ae.Host, answer), err}
	}
	open := ""
	if p.OpenLabel() != "" {
		open = fmt.Sprintf(" (button \"%s\")", p.OpenLabel())
	}
	var advice string
	switch {
	case p.ID == "gmail" && has("5.7.9", "application-specific password required"):
		advice = "Gmail needs an app password, not your Google password. Create one" + open + " and paste its 16 letters."
	case p.ID == "gmail":
		advice = "Gmail did not accept this password. Use an app password (16 letters), not your Google password: create a new one" + open +
			" and paste it completely."
	case (p.ID == "yahoo" || p.ID == "aol") && has("auth005", "too many bad auth"):
		advice = fmt.Sprintf("%s refused the password (error AUTH005). %s only accepts an app password, not your normal password, "+
			"and after several refused tries it blocks other apps for a while. Create a new app password%s, wait about an hour, "+
			"then click \"Send test email\" once. imon does not retry by itself.", p.Name, strings.Fields(p.Name)[0], open)
	case p.ID == "yahoo" || p.ID == "aol":
		advice = p.Name + " only accepts an app password, not your normal password: create one" + open + " and paste it."
	case (p.ID == "outlook" || p.ID == "office365") && has("5.7.139", "basic authentication is disabled", "smtpclientauthentication is disabled"):
		advice = "Microsoft no longer accepts a password from other apps for this account. Use \"Sign in with Microsoft\"" +
			" (or ask your IT department to allow SMTP AUTH)."
	case p.ID == "icloud":
		advice = "iCloud Mail needs an app-specific password, not your Apple account password: create one" + open +
			" and use your @icloud.com address."
	case p.PasswordName != "" && strings.Contains(p.PasswordName, "app"):
		advice = fmt.Sprintf("%s did not accept the email address or the %s. Check your address, and create a new %s%s.", p.Name, p.PasswordName, p.PasswordName, open)
	default:
		advice = fmt.Sprintf("%s did not accept the email address or the password. Check them; %s may need to be allowed for other programs (see the steps).", p.Name, p.Name)
	}
	return &explained{fmt.Sprintf("%s (Server answer: %s)", advice, answer), err}
}

// explained is an error with advice; errors.As still finds the AuthError.
type explained struct {
	msg string
	err error
}

func (e *explained) Error() string { return e.msg }
func (e *explained) Unwrap() error { return e.err }

// PasswordFormatError: the password does not look like the app password
// the service gives (probably the normal password, which would be refused).
type PasswordFormatError struct{ Preset Preset }

func (e *PasswordFormatError) Error() string {
	return fmt.Sprintf("a %s app password has %d letters (shown like \"abcd efgh ijkl mnop\"). What you entered looks different: "+
		"maybe your normal password, which %s refuses. Create an app password with \"%s\"", e.Preset.Name, e.Preset.AppPasswordLetters,
		e.Preset.Name, e.Preset.OpenLabel())
}

// CheckAppPassword tells whether password looks like p's app passwords.
func CheckAppPassword(p Preset, password string) error {
	if p.AppPasswordLetters == 0 || password == "" {
		return nil
	}
	letters := 0
	for _, r := range password {
		if !unicode.IsLetter(r) || r > unicode.MaxASCII {
			return &PasswordFormatError{p}
		}
		letters++
	}
	if letters != p.AppPasswordLetters {
		return &PasswordFormatError{p}
	}
	return nil
}
