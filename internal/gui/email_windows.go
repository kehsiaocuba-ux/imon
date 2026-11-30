//go:build windows

package gui

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	. "github.com/kehsiaocuba-ux/imon/internal/view"
	w "github.com/kehsiaocuba-ux/imon/internal/win32"
)

// --- email settings -------------------------------------------------------------------
//
// File > Email settings: first "Which email do you use?" (Use Gmail, Use
// Outlook.com / Hotmail, Use Yahoo Mail, ...), then that service's page:
// "Sign in with Google" (the provider asks the user for permission; no
// password is stored) or a guided app password. "Other email or my own mail
// server" is the form with every SMTP setting, for experts.

// emailStep is where the email settings continue after a page closes.
type emailStep int

const (
	stepSaved  emailStep = iota // the settings were saved
	stepCancel                  // closed without saving
	stepBack                    // back to the choice of the service
	stepSwitch                  // the other way to use the same service
)

const advancedID = "custom" // the choice "Other email or my own mail server"

// emailSettingsDialog shows the email settings; it returns true when they were saved.
func (a *app) emailSettingsDialog() bool {
	cur := a.core.Settings().Email
	id := ""
	signIn := true
	if cur.Configured() || cur.Host != "" {
		id, signIn = cur.Provider, cur.OAuth()
		if id == "" {
			id = advancedID
		}
	}
	for {
		if id == "" {
			chosen, ok := a.chooseEmailService()
			if !ok {
				return false
			}
			id, signIn = chosen, true
		}
		var step emailStep
		if preset, ok := mailer.PresetByID(id); ok {
			if _, can := preset.SignIn(); can && signIn {
				step = a.emailSignInDialog(preset, cur)
			} else {
				step = a.emailPasswordDialog(preset, cur)
			}
		} else {
			step = a.emailAdvancedDialog(cur)
		}
		switch step {
		case stepSaved:
			s := a.core.Settings().Email
			msg := "Email settings saved: " + mailer.DescribeSender(s) + "."
			if s.Schedule != "" {
				msg += fmt.Sprintf(" The automatic report is sent %s at %02d:00.", map[string]string{"daily": "every day", "weekly": "every Monday"}[s.Schedule], s.Hour)
			}
			a.setStatus(msg)
			return true
		case stepCancel:
			return false
		case stepBack:
			id = ""
		case stepSwitch:
			signIn = !signIn
		}
	}
}

// chooseEmailService asks which email the user has ("Use Gmail", ...).
func (a *app) chooseEmailService() (string, bool) {
	f := &form{title: "Email reports", width: 560,
		intro:   "Which email do you use? imon sends the reports from that account to the addresses you choose.",
		buttons: []*formButton{{text: "Cancel"}}}
	for _, p := range mailer.Presets {
		f.grid = append(f.grid, &formButton{text: p.Label()})
	}
	f.grid = append(f.grid, &formButton{text: "Other email or my own mail server (advanced)"})
	pressed := a.runForm(f)
	i := pressed - gridPressed
	switch {
	case i >= 0 && i < len(mailer.Presets):
		return mailer.Presets[i].ID, true
	case i == len(mailer.Presets):
		return advancedID, true
	}
	return "", false
}

// scheduleFields are the recipients and the automatic report, common to every page.
func scheduleFields(cur monitor.EmailSettings, defaultTo string) []*formField {
	hours := make([]string, 24)
	for h := range hours {
		hours[h] = fmt.Sprintf("%02d:00", h)
	}
	scheduleLabels := make([]string, len(ScheduleChoices))
	schedule := 0
	for i, c := range ScheduleChoices {
		scheduleLabels[i] = c.Label
		if c.Value == cur.Schedule {
			schedule = i
		}
	}
	to := strings.Join(cur.To, ", ")
	if to == "" {
		to = defaultTo
	}
	return []*formField{
		{label: "Send reports to:", value: to, cue: "one or more addresses, separated by commas"},
		{label: "Automatic report:", kind: fieldChoice, options: scheduleLabels, choice: schedule},
		{label: "Send it at:", kind: fieldChoice, options: hours, choice: cur.Hour},
	}
}

// scheduleForm reads the fields of scheduleFields (starting at field i) into ef.
func scheduleForm(f *form, i int, ef service.EmailForm) service.EmailForm {
	ef.To = f.text(i)
	ef.Schedule = ScheduleChoices[max(0, f.choice(i+1))].Value
	ef.Hour = max(0, f.choice(i+2))
	return ef
}

// buildEmail checks the page and returns the settings to save.
func buildEmail(f *form, cur monitor.EmailSettings, ef service.EmailForm) (monitor.EmailSettings, bool) {
	e, err := service.BuildEmail(cur, ef)
	var pf *mailer.PasswordFormatError
	if errors.As(err, &pf) { // probably the normal password: the service would refuse it
		msg := err.Error()
		if w.MessageBox(f.hwnd, strings.ToUpper(msg[:1])+msg[1:]+".\n\nUse this password anyway?", f.title, w.MB_YESNO|w.MB_ICONWARNING) != w.IDYES {
			return e, false
		}
		ef.Force = true
		e, err = service.BuildEmail(cur, ef)
	}
	if err != nil {
		msg := err.Error()
		f.warn(strings.ToUpper(msg[:1]) + msg[1:] + ".")
		return e, false
	}
	return e, true
}

// saveEmail keeps e (the time of the last automatic report stays).
func (a *app) saveEmail(f *form, e monitor.EmailSettings) bool {
	if err := a.core.UpdateSettings(func(s *monitor.Settings) { e.LastSent = s.Email.LastSent; s.Email = e }); err != nil {
		f.warn("The settings could not be saved: " + err.Error())
		return false
	}
	return true
}

// testEmail sends a test mail with e in the background.
func (a *app) testEmail(f *form, e monitor.EmailSettings) {
	go func() {
		if err := a.core.SendTest(e); err != nil {
			f.notify("The test email could not be sent:\n\n" + err.Error())
		} else {
			f.notify("The test email was sent to " + strings.Join(e.To, ", ") + ".\nCheck the inbox (and the spam folder).")
		}
	}()
}

// emailSignInDialog: "Sign in with Google / Microsoft"; the provider asks the
// user to allow imon to send email. No password is stored.
func (a *app) emailSignInDialog(p mailer.Preset, cur monitor.EmailSettings) emailStep {
	provider, _ := p.SignIn()
	account, refresh := "", ""
	if cur.Provider == p.ID && cur.OAuth() {
		account = cur.Account
	}
	accountText := func() string {
		if account == "" {
			return "Not signed in yet"
		}
		return "Signed in as " + account
	}
	ctx, cancel := context.WithCancel(context.Background())
	const (
		fAccount = iota
		fSignIn
		fTo
	)
	f := &form{title: "Email reports with " + p.Name, width: 640, onClose: cancel,
		intro: fmt.Sprintf("Click \"%s\" and sign in with your %s account in the web browser. %s\n\n"+
			"The reports are sent from your account to the addresses below.", mailer.SignInName(p), p.Name, provider.Permission),
		fields: append([]*formField{
			{label: "Account:", kind: fieldStatic, value: accountText(), bold: true},
			{kind: fieldButton, value: signInLabel(p, account), width: 240},
		}, scheduleFields(cur, account)...)}
	f.fields[fSignIn].onClick = func(f *form) {
		f.enable(fSignIn, false)
		f.setText(fAccount, "Waiting for the sign-in in the web browser...")
		go func() {
			tctx, tcancel := context.WithTimeout(ctx, 10*time.Minute)
			defer tcancel()
			tok, err := oauth.SignIn(tctx, provider, func(u string) error {
				f.post(func() { w.ShellOpen(f.hwnd, u) })
				return nil
			})
			f.post(func() {
				f.enable(fSignIn, true)
				if err != nil {
					f.setText(fAccount, accountText())
					f.warn("The sign-in did not work:\n\n" + err.Error())
					return
				}
				if tok.Email == "" {
					f.setText(fAccount, accountText())
					f.warn(p.Name + " did not tell which account you signed in with. Try again, or use an app password.")
					return
				}
				mailer.RememberToken(tok)
				account, refresh = tok.Email, tok.RefreshToken
				f.setText(fAccount, accountText())
				f.setText(fSignIn, signInLabel(p, account))
				if f.text(fTo) == "" {
					w.SetWindowText(f.fields[fTo].hwnd, account)
				}
				w.SetForegroundWindow(f.hwnd)
			})
		}()
	}
	// build returns the settings of the page (with the new sign-in, if any).
	build := func(f *form) (monitor.EmailSettings, bool) {
		if account == "" {
			f.warn("Click \"" + mailer.SignInName(p) + "\" first.")
			return cur, false
		}
		return buildEmail(f, cur, scheduleForm(f, fTo, service.EmailForm{Mode: service.ModeSignIn, Preset: p.ID, Account: account, Refresh: refresh}))
	}
	step := stepCancel
	f.buttons = []*formButton{
		{text: "Send test email", width: 120, action: func(f *form) bool {
			if e, ok := build(f); ok {
				a.testEmail(f, e)
			}
			return false
		}},
		{text: "Save", primary: true, width: 80, action: func(f *form) bool {
			e, ok := build(f)
			if ok && a.saveEmail(f, e) {
				step = stepSaved
				return true
			}
			return false
		}},
		{text: "< Back", width: 80, action: func(*form) bool { step = stepBack; return true }},
		{text: "Cancel", width: 80},
	}
	if p.PasswordName != "" {
		f.buttons = append([]*formButton{{text: "Use " + article(p.PasswordName) + " instead", width: 190,
			action: func(*form) bool { step = stepSwitch; return true }}}, f.buttons...)
	}
	a.runForm(f)
	return step
}

// emailPasswordDialog: the service's mail server with the address and an
// (app) password, with the steps to create that password.
func (a *app) emailPasswordDialog(p mailer.Preset, cur monitor.EmailSettings) emailStep {
	address, saved := "", false
	if cur.Provider == p.ID && !cur.OAuth() {
		address, saved = cur.Username, cur.PasswordProtected != "" || cur.Password != ""
	}
	intro := strings.Join(p.StepsText(), "\n")
	if p.Note != "" {
		intro += "\n\n" + p.Note
	}
	if p.OAuth != "" {
		if _, can := p.SignIn(); !can {
			if op, ok := oauth.Lookup(p.OAuth); ok {
				intro += fmt.Sprintf("\n\n(\"Sign in with %s\" is not set up in this copy of imon.)", op.Name)
			}
		}
	}
	passwordCue := ""
	if saved {
		passwordCue = "saved - leave empty to keep it"
	}
	fields := []*formField{}
	if p.PasswordURL != "" {
		fields = append(fields, &formField{kind: fieldButton, value: p.OpenLabel() + "...", width: 280,
			onClick: func(f *form) { w.ShellOpen(f.hwnd, p.PasswordURL) }})
	}
	first := len(fields) // index of "Your email address"
	fields = append(fields,
		&formField{label: "Your email address:", value: address, cue: "you@" + firstDomain(p)},
		&formField{label: capitalize(p.PasswordName) + ":", kind: fieldPassword, cue: passwordCue})
	fields = append(fields, scheduleFields(cur, address)...)
	f := &form{title: "Email reports with " + p.Name, width: 660, intro: intro, fields: fields}
	build := func(f *form) (monitor.EmailSettings, bool) {
		return buildEmail(f, cur, scheduleForm(f, first+2, service.EmailForm{Mode: service.ModePassword, Preset: p.ID,
			Address: f.text(first), Password: w.GetWindowText(f.fields[first+1].hwnd)}))
	}
	step := stepCancel
	f.buttons = []*formButton{
		{text: "Send test email", width: 120, action: func(f *form) bool {
			if e, ok := build(f); ok {
				a.testEmail(f, e)
			}
			return false
		}},
		{text: "Save", primary: true, width: 80, action: func(f *form) bool {
			e, ok := build(f)
			if ok && a.saveEmail(f, e) {
				step = stepSaved
				return true
			}
			return false
		}},
		{text: "< Back", width: 80, action: func(*form) bool { step = stepBack; return true }},
		{text: "Cancel", width: 80},
	}
	if _, can := p.SignIn(); can {
		f.buttons = append([]*formButton{{text: mailer.SignInName(p) + " instead", width: 190,
			action: func(*form) bool { step = stepSwitch; return true }}}, f.buttons...)
	}
	a.runForm(f)
	return step
}

// signInLabel is the text of the sign-in button.
func signInLabel(p mailer.Preset, account string) string {
	if account != "" {
		return "Sign in with another account..."
	}
	return mailer.SignInName(p) + "..."
}

func firstDomain(p mailer.Preset) string {
	if len(p.Domains) > 0 {
		return p.Domains[0]
	}
	return "example.com"
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// article: "an app password", "a password".
func article(s string) string {
	if s != "" && strings.ContainsRune("aeiou", rune(s[0])) {
		return "an " + s
	}
	return "a " + s
}

const emailHelp = "For experts: any mail (SMTP) server, for example your company's or your own.\n" +
	"Ask your email provider or IT department for the server, port and security."

// emailAdvancedDialog edits every SMTP setting by hand.
func (a *app) emailAdvancedDialog(saved monitor.EmailSettings) emailStep {
	cur := saved
	if cur.Provider != "" || cur.OAuth() { // start from the defaults, not another service's settings
		d := monitor.DefaultSettings().Email
		d.To, d.Schedule, d.Hour, d.LastSent = cur.To, cur.Schedule, cur.Hour, cur.LastSent
		cur = d
	}
	security := 0
	for i, c := range SecurityChoices {
		if c.Value == cur.Security {
			security = i
		}
	}
	securityLabels := make([]string, len(SecurityChoices))
	for i, c := range SecurityChoices {
		securityLabels[i] = c.Label
	}
	passwordCue := ""
	if cur.PasswordProtected != "" || cur.Password != "" {
		passwordCue = "saved - leave empty to keep it"
	}
	port := ""
	if cur.Port > 0 {
		port = strconv.Itoa(cur.Port)
	}
	f := &form{title: "Email settings (advanced)", intro: emailHelp, width: 620, fields: append([]*formField{
		{label: "Mail server:", value: cur.Host, cue: "smtp.example.com"},
		{label: "Port:", kind: fieldNumber, value: port},
		{label: "Security:", kind: fieldChoice, options: securityLabels, choice: security, onChange: func(f *form) {
			// follow the usual port of the chosen security unless the user typed another one
			ports := map[string]string{"starttls": "587", "tls": "465", "none": "25"}
			switch f.text(1) {
			case "", "587", "465", "25":
				w.SetWindowText(f.fields[1].hwnd, ports[SecurityChoices[max(0, f.choice(2))].Value])
			}
		}},
		{label: "User name:", value: cur.Username, cue: "usually your email address"},
		{label: "Password:", kind: fieldPassword, cue: passwordCue},
		{label: "From:", value: cur.From, cue: "imon <you@example.com>"},
	}, scheduleFields(cur, "")...)}
	read := func(f *form) (monitor.EmailSettings, bool) {
		port, _ := strconv.Atoi(f.text(1))
		return buildEmail(f, saved, scheduleForm(f, 6, service.EmailForm{Mode: service.ModeAdvanced, Host: f.text(0), Port: port,
			Security: SecurityChoices[max(0, f.choice(2))].Value, Username: f.text(3), Password: w.GetWindowText(f.fields[4].hwnd),
			From: f.text(5)}))
	}
	step := stepCancel
	f.buttons = []*formButton{
		{text: "Send test email", width: 120, action: func(f *form) bool {
			if e, ok := read(f); ok {
				a.testEmail(f, e)
			}
			return false
		}},
		{text: "Save", primary: true, width: 80, action: func(f *form) bool {
			e, ok := read(f)
			if ok && a.saveEmail(f, e) {
				step = stepSaved
				return true
			}
			return false
		}},
		{text: "< Back", width: 80, action: func(*form) bool { step = stepBack; return true }},
		{text: "Cancel", width: 80},
	}
	a.runForm(f)
	return step
}

// --- sending reports --------------------------------------------------------------------

// ensureEmail offers the email settings when email is not set up yet.
func (a *app) ensureEmail(title string) bool {
	if a.core.Settings().Email.Configured() {
		return true
	}
	w.MessageBox(a.hwnd, "Set up email first: choose your email and the addresses that receive the reports.", title, w.MB_ICONINFO)
	return a.emailSettingsDialog()
}

// askRecipients asks who receives a mail (the usual recipients are proposed).
func (a *app) askRecipients(title, what string) ([]string, bool) {
	if !a.ensureEmail(title) {
		return nil, false
	}
	e := a.core.Settings().Email
	var to []string
	f := &form{title: title, width: 560,
		intro:  what + "\n\nSent with: " + mailer.DescribeSender(e) + ".",
		fields: []*formField{{label: "Send to:", value: strings.Join(e.To, ", "), cue: "one or more addresses, separated by commas"}}}
	f.buttons = []*formButton{
		{text: "Send", primary: true, action: func(f *form) bool {
			to = mailer.ParseRecipients(f.text(0))
			if len(to) == 0 {
				f.warn("Enter at least one address.")
				return false
			}
			for _, addr := range to {
				if _, err := mail.ParseAddress(addr); err != nil {
					f.warn(fmt.Sprintf("%q is not a valid email address.", addr))
					return false
				}
			}
			return true
		}},
		{text: "Cancel"},
	}
	if a.runForm(f) != 0 {
		return nil, false
	}
	return to, true
}

// sendInBackground runs send and reports the result in the status bar (and
// in a message box when it fails).
func (a *app) sendInBackground(what string, to []string, send func() error) {
	a.setStatus("Sending " + what + " to " + strings.Join(to, ", ") + "...")
	go func() {
		if err := send(); err != nil {
			a.postStatus("Could not send " + what + ": " + err.Error())
			a.postError("Could not send " + what + ":\n\n" + err.Error())
			return
		}
		a.postStatus("Sent " + what + " to " + strings.Join(to, ", ") + ".")
	}()
}

// emailReport sends the report of the selected period (Reports tab).
func (a *app) emailReport() {
	period, since, until, err := a.reportPeriod.selection().Resolve()
	if err != nil {
		a.errorBox(err.Error())
		return
	}
	to, ok := a.askRecipients("Email report", "Email the report of the selected period (key figures in the mail, PDF and CSV attached).")
	if !ok {
		return
	}
	e := a.core.Settings().Email
	e.To = to
	a.sendInBackground("the report", to, func() error { return a.core.SendReport(e, period, since, until, "", "") })
}

// emailDetails sends the checks of the selected report row, with its filter.
func (a *app) emailDetails() {
	a.mu.Lock()
	p := a.params
	a.mu.Unlock()
	if p.detailCat == "" {
		return
	}
	filter := "every check"
	if p.result != "" {
		filter = "only the " + ResultsText(p.result) + " checks"
	}
	to, ok := a.askRecipients("Email these checks", fmt.Sprintf("Email the checks of %s in the selected period (%s), as PDF and CSV "+
		"(the newest %s in the PDF, %s in the CSV).", categoryName(p.detailCat), filter,
		Thousands(service.MailPDFRows), Thousands(service.MailCSVRows)))
	if !ok {
		return
	}
	a.sendInBackground("the checks of "+categoryName(p.detailCat), to, func() error {
		return a.core.SendDetails(a.core.Settings().Email, to, p.detailCat, p.period, p.since, p.until, p.result)
	})
}

func categoryName(cat string) string {
	if cat == "internet" {
		return "the internet"
	}
	return cat
}

// emailList sends the incidents or the recent checks.
func (a *app) emailList(what string) {
	if what == "incidents" {
		to, ok := a.askRecipients("Email incidents", "Email every incident of your websites (the ongoing ones in the mail, all of them as PDF and CSV).")
		if ok {
			a.sendInBackground("the incidents", to, func() error { return a.core.SendIncidents(a.core.Settings().Email, to) })
		}
		return
	}
	f := a.recentFilter()
	_, win, err := f.Query(time.Time{})
	if err != nil {
		a.errorBox(err.Error())
		return
	}
	to, ok := a.askRecipients("Email these checks", fmt.Sprintf("Email the checks shown with the filters above (%s): the newest %s as PDF "+
		"and the newest %s as CSV. (\"Save as CSV\" saves all of them.)", f.Describe(win), Thousands(service.MailPDFRows), Thousands(service.MailCSVRows)))
	if ok {
		a.sendInBackground("the checks", to, func() error { return a.core.SendChecks(a.core.Settings().Email, to, f) })
	}
}

// postError shows an error box from a background goroutine.
func (a *app) postError(text string) {
	a.mu.Lock()
	a.pendingError = text
	a.mu.Unlock()
	w.PostMessage(a.hwnd, msgError, 0, 0)
}

// --- deleting history ----------------------------------------------------------------------

// clearHistory deletes the recorded checks of the selected site (it stays monitored).
func (a *app) clearHistory(kind string) {
	u, ok := a.selectedURL(kind)
	if !ok {
		return
	}
	n, _ := a.store.Count(monitor.Query{URL: u})
	if n == 0 {
		a.errorBox(u + " has no recorded checks.")
		return
	}
	text := fmt.Sprintf("Delete the %s recorded check(s) of %s?\n\nThe site stays monitored and its statistics start again from zero. "+
		"This cannot be undone.", Thousands(n), u)
	if kind == monitor.KindReference {
		text += "\n\nThe past internet availability is worked out from the reference sites, so it is recalculated without this site."
	}
	if w.MessageBox(a.hwnd, text, "Clear history", w.MB_YESNO|w.MB_ICONQUESTION) != w.IDYES {
		return
	}
	a.deleteHistory([]string{u}, "the history of "+u)
}

// deleteHistory deletes the checks of urls in the background.
func (a *app) deleteHistory(urls []string, what string) {
	a.setStatus("Deleting " + what + "...")
	a.core.DeleteHistory(urls, what, func(err error) {
		if err != nil {
			a.postError("Could not delete " + what + ":\n\n" + err.Error())
		}
	})
}

// removedSitesHistory offers to delete the history of sites that are no longer monitored.
func (a *app) removedSitesHistory() {
	removed, total := a.core.RemovedSites()
	if len(removed) == 0 {
		w.MessageBox(a.hwnd, "There is no history of removed sites: every recorded check belongs to a monitored site.",
			"Removed sites", w.MB_ICONINFO)
		return
	}
	list := strings.Join(removed, "\n")
	if len(removed) > 15 {
		list = strings.Join(removed[:15], "\n") + fmt.Sprintf("\n... and %d more", len(removed)-15)
	}
	text := fmt.Sprintf("%d site(s) that are no longer monitored still have %s recorded check(s):\n\n%s\n\nDelete them? This cannot be undone.",
		len(removed), Thousands(total), list)
	if w.MessageBox(a.hwnd, text, "Removed sites", w.MB_YESNO|w.MB_ICONQUESTION) == w.IDYES {
		a.deleteHistory(removed, fmt.Sprintf("the history of %d removed site(s)", len(removed)))
	}
}
