package mailer

import (
	"fmt"
	"strings"

	"github.com/kehsiaocuba-ux/imon/internal/oauth"
)

// Preset is an email service people use, with everything imon needs to
// send through it: "Use Gmail", "Use Yahoo Mail"... The email settings show
// one button per preset; "Other" is the mail server entered by hand.
type Preset struct {
	ID     string // saved as EmailSettings.Provider
	Name   string // "Gmail"
	Detail string // the accounts it covers
	// Domains of the addresses of this service (to recognise an address).
	Domains []string
	// The mail (SMTP) server for a password or an app password.
	Host     string
	Port     int
	Security string
	// HostByDomain: another server for some domains (e.g. gmx.de).
	HostByDomain map[string]string
	// OAuth is the sign-in provider ("google", "microsoft", "yahoo"; "" none):
	// the user signs in and gives permission, no password is stored.
	OAuth string
	// PasswordName is what the service calls the password for other apps
	// ("app password"); PasswordURL is the page where it is created.
	PasswordName string
	PasswordURL  string
	PasswordPage string // the name of that page, for the "Open ..." button
	// Steps tell how to get that password, in plain words ({open} is the
	// label of the button that opens PasswordURL).
	Steps []string
	// Note is shown under the steps (a limitation worth knowing).
	Note string
	// AppPasswordLetters: the service's app passwords are exactly this many
	// letters (0: no fixed format). A different password is probably the
	// normal one, which the service refuses: imon asks before using it.
	AppPasswordLetters int
}

// Label is the button text, e.g. "Use Gmail".
func (p Preset) Label() string { return "Use " + p.Name }

// OpenLabel is the label of the button that opens PasswordURL ("" without one).
func (p Preset) OpenLabel() string {
	if p.PasswordURL == "" {
		return ""
	}
	return "Open " + p.PasswordPage
}

// StepsText returns the steps, numbered, one per line.
func (p Preset) StepsText() []string {
	out := make([]string, len(p.Steps))
	for i, s := range p.Steps {
		out[i] = fmt.Sprintf("%d. %s", i+1, strings.ReplaceAll(s, "{open}", "\""+p.OpenLabel()+"\""))
	}
	return out
}

// SignIn returns the sign-in provider of p when this copy of imon can use it.
func (p Preset) SignIn() (oauth.Provider, bool) {
	if p.OAuth == "" {
		return oauth.Provider{}, false
	}
	op, ok := oauth.Lookup(p.OAuth)
	return op, ok && op.Configured()
}

// ServerFor returns the mail server for address (some services have one per country).
func (p Preset) ServerFor(address string) string {
	if at := strings.LastIndex(address, "@"); at >= 0 && p.HostByDomain != nil {
		if h, ok := p.HostByDomain[strings.ToLower(address[at+1:])]; ok {
			return h
		}
	}
	return p.Host
}

// Presets are the services offered in the email settings, most used first.
var Presets = []Preset{
	{
		ID: "gmail", Name: "Gmail", Detail: "Google account: gmail.com, googlemail.com, Google Workspace",
		Domains: []string{"gmail.com", "googlemail.com"},
		Host:    "smtp.gmail.com", Port: 587, Security: StartTLS,
		OAuth:        "google",
		PasswordName: "app password", PasswordURL: "https://myaccount.google.com/apppasswords", PasswordPage: "Google app passwords", AppPasswordLetters: 16,
		Steps: []string{
			"2-Step Verification must be on for your Google account (myaccount.google.com > Security).",
			"Click {open}, sign in, type imon as the app name and click Create.",
			"Google shows a 16-letter password: copy it and paste it below (spaces do not matter).",
		},
		Note: "Your normal Google password does not work here: Google only accepts an app password or \"Sign in with Google\".",
	},
	{
		ID: "outlook", Name: "Outlook.com / Hotmail", Detail: "Microsoft account: outlook.com, hotmail.com, live.com, msn.com",
		Domains: []string{"outlook.com", "hotmail.com", "live.com", "msn.com", "passport.com", "outlook.es", "outlook.fr",
			"outlook.de", "hotmail.es", "hotmail.fr", "hotmail.de", "hotmail.it", "hotmail.co.uk", "live.co.uk", "live.fr", "live.com.mx"},
		Host: "smtp-mail.outlook.com", Port: 587, Security: StartTLS,
		OAuth:        "microsoft",
		PasswordName: "app password", PasswordURL: "https://account.live.com/proofs/AppPassword", PasswordPage: "Microsoft app passwords",
		Steps: []string{
			"Two-step verification must be on for your Microsoft account (account.microsoft.com > Security).",
			"Click {open}, sign in and choose Create a new app password.",
			"Copy the password Microsoft shows and paste it below.",
		},
		Note: "Microsoft is turning off passwords for other apps: if sending fails, use \"Sign in with Microsoft\".",
	},
	{
		ID: "office365", Name: "Microsoft 365", Detail: "work or school account (Exchange Online)",
		Host: "smtp.office365.com", Port: 587, Security: StartTLS,
		OAuth:        "microsoft",
		PasswordName: "password",
		Steps: []string{
			"Enter your work or school email address and its password.",
			"If your organisation uses multi-factor sign-in, use \"Sign in with Microsoft\" instead.",
		},
		Note: "Many organisations switch off sending with a password (\"SMTP AUTH\"): ask your IT department, or sign in with Microsoft.",
	},
	{
		ID: "yahoo", Name: "Yahoo Mail", Detail: "yahoo.com, ymail.com, rocketmail.com",
		Domains: []string{"yahoo.com", "ymail.com", "rocketmail.com", "yahoo.co.uk", "yahoo.es", "yahoo.fr", "yahoo.de",
			"yahoo.it", "yahoo.com.mx", "yahoo.com.ar", "yahoo.com.br", "yahoo.ca", "yahoo.co.in", "yahoo.co.jp"},
		Host: "smtp.mail.yahoo.com", Port: 465, Security: TLS,
		OAuth:        "yahoo",
		PasswordName: "app password", PasswordURL: "https://login.yahoo.com/account/security/app-passwords", PasswordPage: "Yahoo app passwords", AppPasswordLetters: 16,
		Steps: []string{
			"Click {open} and sign in to your Yahoo account.",
			"Choose Generate app password (or Manage app passwords), type imon and click Generate.",
			"Copy the password Yahoo shows and paste it below.",
		},
		Note: "Your normal Yahoo password does not work here: Yahoo only accepts an app password, and after a few refused " +
			"tries it blocks other apps for about an hour (error AUTH005). Click \"Send test email\" once before saving.",
	},
	{
		ID: "icloud", Name: "iCloud Mail", Detail: "Apple account: icloud.com, me.com, mac.com",
		Domains: []string{"icloud.com", "me.com", "mac.com"},
		Host:    "smtp.mail.me.com", Port: 587, Security: StartTLS,
		PasswordName: "app-specific password", PasswordURL: "https://account.apple.com/account/manage", PasswordPage: "Apple account",
		Steps: []string{
			"Two-factor authentication must be on for your Apple account.",
			"Click {open}, sign in, open Sign-In and Security > App-Specific Passwords and create one named imon.",
			"Copy the password Apple shows and paste it below. Use your @icloud.com address as your email address.",
		},
	},
	{
		ID: "aol", Name: "AOL Mail", Detail: "aol.com, aim.com, verizon.net",
		Domains: []string{"aol.com", "aim.com", "verizon.net"},
		Host:    "smtp.aol.com", Port: 465, Security: TLS,
		PasswordName: "app password", PasswordURL: "https://login.aol.com/account/security", PasswordPage: "AOL account security", AppPasswordLetters: 16,
		Steps: []string{
			"Click {open} and sign in.",
			"Choose Generate app password (or Manage app passwords), type imon and click Generate.",
			"Copy the password AOL shows and paste it below.",
		},
		Note: "Your normal AOL password does not work here: AOL only accepts an app password, and blocks other apps for a while after a few refused tries.",
	},
	{
		ID: "zoho", Name: "Zoho Mail", Detail: "zoho.com, zohomail.com and Zoho business domains",
		Domains: []string{"zoho.com", "zohomail.com", "zoho.eu", "zohomail.eu", "zoho.in", "zohomail.in"},
		Host:    "smtp.zoho.com", Port: 465, Security: TLS,
		HostByDomain: map[string]string{"zoho.eu": "smtp.zoho.eu", "zohomail.eu": "smtp.zoho.eu", "zoho.in": "smtp.zoho.in", "zohomail.in": "smtp.zoho.in"},
		PasswordName: "application-specific password", PasswordURL: "https://accounts.zoho.com/home#security/app_password", PasswordPage: "Zoho app passwords",
		Steps: []string{
			"If two-factor authentication is on, click {open} and generate a password named imon.",
			"Paste it below (without two-factor authentication, use your Zoho password).",
		},
		Note: "Accounts hosted in Europe or India use smtp.zoho.eu / smtp.zoho.in: choose Other (advanced) if your address is on your own domain there.",
	},
	{
		ID: "proton", Name: "Proton Mail", Detail: "with Proton Mail Bridge (paid Proton plans)",
		Domains: []string{"proton.me", "protonmail.com", "protonmail.ch", "pm.me"},
		Host:    "127.0.0.1", Port: 1025, Security: StartTLS,
		PasswordName: "Bridge password", PasswordURL: "https://proton.me/mail/bridge", PasswordPage: "Proton Mail Bridge download",
		Steps: []string{
			"Proton Mail can only be used through Proton Mail Bridge, installed on this computer (paid Proton plans).",
			"Install and open Bridge, sign in, then open your account's Mailbox configuration (SMTP).",
			"Enter your address and the password Bridge shows (not your Proton password). Bridge must keep running.",
		},
	},
	{
		ID: "gmx", Name: "GMX", Detail: "gmx.com, gmx.net, gmx.de",
		Domains: []string{"gmx.com", "gmx.net", "gmx.de", "gmx.at", "gmx.ch", "gmx.us"},
		Host:    "mail.gmx.com", Port: 587, Security: StartTLS,
		HostByDomain: map[string]string{"gmx.net": "mail.gmx.net", "gmx.de": "mail.gmx.net", "gmx.at": "mail.gmx.net", "gmx.ch": "mail.gmx.net"},
		PasswordName: "password",
		Steps: []string{
			"In GMX, open Settings > POP3 & IMAP and allow access by other programs (POP3/IMAP/SMTP), then save.",
			"Enter your GMX address and password below.",
		},
	},
	{
		ID: "mailcom", Name: "mail.com", Detail: "mail.com, email.com, usa.com and other mail.com domains",
		Domains: []string{"mail.com", "email.com", "usa.com", "post.com", "consultant.com", "myself.com", "dr.com"},
		Host:    "smtp.mail.com", Port: 587, Security: StartTLS,
		PasswordName: "password",
		Steps: []string{
			"In mail.com, open Settings > POP3 & IMAP and allow access by other programs, then save.",
			"Enter your mail.com address and password below.",
		},
	},
	{
		ID: "webde", Name: "WEB.DE", Detail: "web.de",
		Domains: []string{"web.de"},
		Host:    "smtp.web.de", Port: 587, Security: StartTLS,
		PasswordName: "password",
		Steps: []string{
			"In WEB.DE, open Einstellungen > POP3/IMAP Abruf and allow access by other programs, then save.",
			"Enter your WEB.DE address and password below.",
		},
	},
	{
		ID: "yandex", Name: "Yandex Mail", Detail: "yandex.com, yandex.ru, ya.ru",
		Domains: []string{"yandex.com", "yandex.ru", "ya.ru", "yandex.by", "yandex.kz"},
		Host:    "smtp.yandex.com", Port: 465, Security: TLS,
		PasswordName: "app password", PasswordURL: "https://id.yandex.com/security/app-passwords", PasswordPage: "Yandex app passwords",
		Steps: []string{
			"Click {open}, sign in and create a password for Mail named imon.",
			"Copy it and paste it below.",
		},
	},
	{
		ID: "fastmail", Name: "Fastmail", Detail: "fastmail.com and Fastmail domains",
		Domains: []string{"fastmail.com", "fastmail.fm"},
		Host:    "smtp.fastmail.com", Port: 465, Security: TLS,
		PasswordName: "app password", PasswordURL: "https://app.fastmail.com/settings/security/apps", PasswordPage: "Fastmail app passwords",
		Steps: []string{
			"Click {open} and create a new app password with access to SMTP.",
			"Copy it and paste it below.",
		},
	},
	{
		ID: "xfinity", Name: "Xfinity / Comcast", Detail: "comcast.net",
		Domains: []string{"comcast.net"},
		Host:    "smtp.comcast.net", Port: 587, Security: StartTLS,
		PasswordName: "password", PasswordURL: "https://connect.xfinity.com/appsuite/", PasswordPage: "Xfinity Connect",
		Steps: []string{
			"In Xfinity Connect, open Settings > Security and turn on Third Party Access Security.",
			"Enter your comcast.net address and your Xfinity password below.",
		},
	},
	{
		ID: "att", Name: "AT&T Mail", Detail: "att.net, sbcglobal.net, bellsouth.net and other AT&T domains",
		Domains: []string{"att.net", "sbcglobal.net", "bellsouth.net", "pacbell.net", "swbell.net", "ameritech.net", "flash.net", "prodigy.net", "wans.net", "snet.net", "nvbell.net"},
		Host:    "smtp.mail.att.net", Port: 465, Security: TLS,
		PasswordName: "secure mail key", PasswordURL: "https://www.att.com/acctmgmt/signin", PasswordPage: "AT&T account",
		Steps: []string{
			"Click {open}, sign in and open Sign-in info > Secure mail key.",
			"Create a secure mail key named imon, copy it and paste it below.",
		},
	},
}

// PresetByID returns the preset with that ID.
func PresetByID(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// PresetForAddress recognises the service of an email address.
func PresetForAddress(address string) (Preset, bool) {
	at := strings.LastIndex(address, "@")
	if at < 0 {
		return Preset{}, false
	}
	domain := strings.ToLower(strings.TrimSpace(address[at+1:]))
	for _, p := range Presets {
		for _, d := range p.Domains {
			if d == domain {
				return p, true
			}
		}
	}
	return Preset{}, false
}
