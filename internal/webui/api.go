package webui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/mailer"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	"github.com/kehsiaocuba-ux/imon/internal/speedtest"
	"github.com/kehsiaocuba-ux/imon/internal/version"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

// stateCache keeps the last computed state until something changes.
type stateCache struct {
	version uint64
	data    map[string]any
}

func intParam(r *http.Request, name string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(name)); err == nil {
		return v
	}
	return def
}

// state returns what the window shows outside the Reports tab. With
// ?v=<version> it waits (up to 25 seconds) until something changes, so the
// window stays up to date without asking again and again.
func (s *Server) state(r *http.Request) (any, error) {
	if v, err := strconv.ParseUint(r.URL.Query().Get("v"), 10, 64); err == nil {
		s.mu.Lock()
		current, wake := s.version, s.wake
		s.mu.Unlock()
		if v == current {
			select {
			case <-wake:
			case <-time.After(25 * time.Second):
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-s.Quit:
			}
		}
	}
	return s.snapshot(), nil
}

func (s *Server) snapshot() map[string]any {
	s.mu.Lock()
	ver, loaded, loadErr, cache := s.version, s.loaded, s.loadErr, s.cache
	s.mu.Unlock()
	if cache != nil && cache.version == ver {
		return cache.data
	}
	settings := s.core.Settings()
	out := map[string]any{
		"version":      ver,
		"loaded":       loaded,
		"loadError":    loadErr,
		"app":          map[string]any{"version": version.Version, "dataDir": s.core.DataDir, "chromeOS": s.ChromeOS},
		"status":       s.core.LastStatus(),
		"checking":     s.core.Checking(),
		"speedRunning": s.core.SpeedRunning(),
		"settings": map[string]any{"interval": settings.IntervalSeconds, "oneCore": settings.CPUCores == 1, "notifications": settings.Notifications,
			"minInterval": s.core.MinIntervalSeconds()},
		"intervalUnits": view.IntervalUnits,
		"periods":       periodChoices(),
		"results":       resultChoices(),
		"email": map[string]any{"configured": settings.Email.Configured(), "sender": mailer.DescribeSender(settings.Email),
			"to": strings.Join(settings.Email.To, ", ")},
	}
	s.mu.Lock()
	out["alerts"] = append([]alertItem{}, s.alerts...)
	s.mu.Unlock()
	if s.Autostart != nil {
		on, err := s.Autostart(nil)
		if err == nil {
			out["autostart"] = on
		}
	}
	if !loaded || loadErr != "" {
		return out
	}
	store := s.core.Store
	s.core.Prune()
	rep, err := monitor.BuildReport(store, "", "", nil)
	if err != nil {
		out["loadError"] = err.Error()
		return out
	}
	sites, _ := store.Sites("")
	banner := view.InternetBanner(rep, sites)
	out["banner"] = map[string]any{"tone": banner.Tone, "title": banner.Title, "detail": banner.Detail}
	raw, _ := store.LatestSpeedtest()
	out["speed"] = view.SpeedText(speedtest.Parse(raw))
	siteRows, siteURLs := view.SiteRows(rep, sites, monitor.KindUser)
	refRows, refURLs := view.SiteRows(rep, sites, monitor.KindReference)
	warn := ""
	if n := len(refURLs); n < monitor.MinReferenceSites {
		warn = fmt.Sprintf("Only %d reference site(s): keep at least %d so one site going down is not mistaken for an internet outage.",
			n, monitor.MinReferenceSites)
	}
	out["sites"] = map[string]any{"columns": view.WebsiteColumns, "rows": nonNil(siteRows), "urls": nonNilS(siteURLs)}
	out["refs"] = map[string]any{"columns": view.ReferenceColumns, "rows": nonNil(refRows), "urls": nonNilS(refURLs), "warn": warn}
	incidents := view.IncidentRows(rep)
	ongoing := 0
	for _, r := range incidents {
		if r[5].Text == "ongoing" {
			ongoing++
		}
	}
	out["incidents"] = map[string]any{"columns": view.IncidentColumns, "rows": nonNil(incidents),
		"text": fmt.Sprintf("%s incident(s) of your websites (%d ongoing), newest first. An incident ends at the next successful check.",
			view.Thousands(len(incidents)), ongoing)}
	s.mu.Lock()
	if s.version == ver {
		s.cache = &stateCache{ver, out}
	}
	s.mu.Unlock()
	return out
}

// periodChoices are the choices of the Period lists; the "Last ..." ones
// have the unit of the number typed by the user and its largest value.
func periodChoices() []map[string]any {
	var out []map[string]any
	for _, p := range view.ReportPeriods {
		c := map[string]any{"label": p.Label, "key": p.Key}
		if _, name, max, ok := view.LastUnit(p.Key); ok {
			c["unit"], c["max"] = name, max
		}
		out = append(out, c)
	}
	return out
}

func resultChoices() []map[string]string {
	var out []map[string]string
	for _, r := range view.RecentResults {
		out = append(out, map[string]string{"label": r.Label, "value": r.Value})
	}
	return out
}

func nonNil(rows []view.Row) []view.Row {
	if rows == nil {
		return []view.Row{}
	}
	return rows
}

func nonNilS(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func (s *Server) ready() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded {
		return userErr("imon is still loading your history, one moment...")
	}
	if s.loadErr != "" {
		return userErr("imon could not open its data folder: " + s.loadErr)
	}
	return nil
}

// recentFilter reads the filters of the recent checks: the period (see
// period), url, result and error.
func recentFilter(r *http.Request) (view.RecentFilter, error) {
	sel, err := periodSelection(r, view.PeriodAll)
	if err != nil {
		return view.RecentFilter{}, err
	}
	q := r.URL.Query()
	f := view.RecentFilter{Period: sel, URL: q.Get("url"), Error: q.Get("error")}
	if !view.ValidRecentResult(q.Get("result")) {
		return view.RecentFilter{}, userErr("unknown result filter")
	}
	f.Result = view.JoinResults(view.RecentResults, view.SplitResults(q.Get("result")))
	return f, nil
}

// recent returns one page of the checks and of the periods imon could not
// monitor, newest first, filtered, with the choices of the filters.
func (s *Server) recent(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	f, err := recentFilter(r)
	if err != nil {
		return nil, err
	}
	q, w, err := f.Query(time.Time{})
	if err != nil {
		return nil, userErr(err.Error())
	}
	store := s.core.Store
	per := perPage(r)
	page := intParam(r, "page", 0)
	entries, total, err := store.Recent(q, per, page*per)
	if err == nil && len(entries) == 0 && total > 0 { // past the end: the last page
		page, _, _, _ = view.Page(total, page, per)
		entries, total, err = store.Recent(q, per, page*per)
	}
	if err != nil {
		return nil, userErr(err.Error())
	}
	urls := view.AddressChoices(store)
	errs, _ := store.ErrorTexts(monitor.Query{Since: q.Since, Until: q.Until, URL: q.URL})
	if f.Error != "" && !slices.Contains(errs, f.Error) {
		errs = append(errs, f.Error)
	}
	if f.URL != "" && !slices.Contains(urls, f.URL) {
		urls = append(urls, f.URL)
	}
	text := fmt.Sprintf("%s: %s row(s), newest first. CSV: every row, for spreadsheets and programs. PDF: the newest 5,000.",
		f.Describe(w), view.Thousands(total))
	return map[string]any{"columns": view.RecentColumns, "rows": nonNil(view.RecentRows(entries)), "total": total, "page": page,
		"text": text, "filter": f.Describe(w), "urls": nonNilS(urls), "errors": nonNilS(errs)}, nil
}

func perPage(r *http.Request) int {
	per := intParam(r, "per", view.PageSizes[0])
	for _, p := range view.PageSizes {
		if p == per {
			return per
		}
	}
	return view.PageSizes[0]
}

// periodSelection reads the period of a request: period=<key>, n=<number>
// for the "Last ..." choices (hours=<n> also works), from / to =
// "2006-01-02T15:04" (local time) for a custom period.
func periodSelection(r *http.Request, def string) (view.PeriodSelection, error) {
	q := r.URL.Query()
	sel := view.PeriodSelection{Key: q.Get("period"), N: intParam(r, "n", intParam(r, "hours", 0))}
	if sel.Key == "" {
		sel.Key = def
	}
	for _, x := range []struct {
		name string
		to   *time.Time
	}{{"from", &sel.From}, {"to", &sel.To}} {
		if v := q.Get(x.name); v != "" {
			t, err := time.ParseInLocation("2006-01-02T15:04", v, time.Local)
			if err != nil {
				return sel, userErr("choose a valid date and time")
			}
			*x.to = t
		}
	}
	return sel, nil
}

// period reads the report period of a request (see periodSelection).
func period(r *http.Request) (key, since, until string, err error) {
	sel, err := periodSelection(r, monitor.DefaultPeriod)
	if err != nil {
		return "", "", "", err
	}
	key, since, until, err = sel.Resolve()
	if err != nil {
		return "", "", "", userErr(err.Error())
	}
	return key, since, until, nil
}

// report is the Reports tab: the key figures and one row per category.
func (s *Server) report(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	key, since, until, err := period(r)
	if err != nil {
		return nil, err
	}
	avail, err := monitor.BuildAvailability(s.core.Store, key, since, until, nil, time.Time{})
	if err != nil {
		return nil, userErr(err.Error())
	}
	rows, cats := view.ReportRows(avail)
	return map[string]any{"window": view.WindowText(avail.Window), "summary": strings.Split(view.ReportSummary(avail), "\r\n"),
		"columns": view.ReportColumns, "rows": rows, "categories": cats}, nil
}

// details lists every check of one category of the report.
func (s *Server) details(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	key, since, until, err := period(r)
	if err != nil {
		return nil, err
	}
	q := r.URL.Query()
	cat := q.Get("cat")
	if cat == "" {
		return nil, userErr("choose a row of the report")
	}
	result := view.MapResultFilter(q.Get("result"), q.Get("kind"))
	per := perPage(r)
	page := intParam(r, "page", 0)
	d, err := monitor.BuildDetails(s.core.Store, cat, key, since, until, per, page*per, result, time.Time{})
	if err == nil && d.RowCount() == 0 && d.Total > 0 { // past the end: the last page
		page, _, _, _ = view.Page(d.Total, page, per)
		d, err = monitor.BuildDetails(s.core.Store, cat, key, since, until, per, page*per, result, time.Time{})
	}
	if err != nil {
		return nil, userErr(err.Error())
	}
	labels, values := view.ResultFilters(d)
	return map[string]any{"label": view.DetailsLabel(d), "shares": view.DetailsShares(d), "columns": view.DetailColumns(d), "rows": nonNil(view.DetailRows(d)), "total": d.Total,
		"page": d.Offset / per, "result": d.Result, "filters": map[string]any{"labels": labels, "values": values}}, nil
}

// --- sites ------------------------------------------------------------------------------

type siteRequest struct {
	URL           string `json:"url"`
	New           string `json:"new"`
	Kind          string `json:"kind"`
	DeleteHistory bool   `json:"deleteHistory"`
	What          string `json:"what"` // check: "all", "references" or "site"
}

func normalizeURL(u string) string {
	u = strings.TrimSpace(u)
	if u != "" && !strings.Contains(u, "://") { // "example.com" -> "https://example.com"
		u = "https://" + u
	}
	return u
}

func (s *Server) addSite(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var req siteRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	u := normalizeURL(req.URL)
	if u == "" {
		return nil, userErr("type the address of the website")
	}
	kind := monitor.KindUser
	if req.Kind == monitor.KindReference {
		kind = monitor.KindReference
	}
	added, err := s.core.Store.AddSite(u, kind)
	if err != nil {
		return nil, userErr(u + ": " + err.Error())
	}
	if !added {
		return nil, userErr(u + " is already monitored.")
	}
	s.core.RunCheck([]string{u}, true)
	s.Changed()
	return map[string]string{"message": "Added " + u + " - checking it now..."}, nil
}

func (s *Server) changeSite(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var req siteRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	nu := normalizeURL(req.New)
	if nu == "" || nu == req.URL {
		return map[string]string{"message": ""}, nil
	}
	if _, err := s.core.Store.ReplaceSite(req.URL, nu); err != nil {
		return nil, userErr(nu + ": " + err.Error())
	}
	s.core.RunCheck([]string{nu}, true)
	s.Changed()
	return map[string]string{"message": fmt.Sprintf("Replaced %s with %s - checking it now...", req.URL, nu)}, nil
}

func (s *Server) removeSite(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var req siteRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	if req.Kind == monitor.KindReference {
		if refs, _ := s.core.Store.SiteURLs(monitor.KindReference); len(refs) <= 1 {
			return nil, userErr("This is the last reference site. Add a replacement first, then remove this one.")
		}
	}
	if _, err := s.core.Store.RemoveSite(req.URL); err != nil {
		return nil, userErr(err.Error())
	}
	msg := "Removed " + req.URL
	if req.DeleteHistory {
		s.core.DeleteHistory([]string{req.URL}, "the history of "+req.URL, nil)
		msg += " - deleting its history..."
	}
	s.Changed()
	return map[string]string{"message": msg}, nil
}

func (s *Server) clearSite(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var req siteRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	s.core.DeleteHistory([]string{req.URL}, "the history of "+req.URL, nil)
	return map[string]string{"message": "Deleting the history of " + req.URL + "..."}, nil
}

func (s *Server) check(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var req siteRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	var ok bool
	msg := ""
	switch req.What {
	case "all":
		ok, msg = s.core.RunCheck(nil, false), "Checking all sites..."
	case "references":
		ok, msg = s.core.RunCheck([]string{}, true), "Checking the reference sites..."
	default:
		ok, msg = s.core.RunCheck([]string{req.URL}, true), "Checking "+req.URL+"..."
	}
	if !ok {
		return nil, userErr("A check is already running...")
	}
	s.Changed()
	return map[string]string{"message": msg}, nil
}

func (s *Server) speedTest(*http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if !s.core.SpeedTest(nil) {
		return nil, userErr("A speed test is already running.")
	}
	s.Changed()
	return map[string]string{"message": "Measuring download, upload and ping (up to about 30 seconds)..."}, nil
}

// changeSettings changes the check interval and the options.
func (s *Server) changeSettings(r *http.Request) (any, error) {
	var req struct {
		Interval      *int  `json:"interval"`
		OneCore       *bool `json:"oneCore"`
		Autostart     *bool `json:"autostart"`
		Notifications *bool `json:"notifications"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	msg := ""
	if req.Interval != nil {
		if err := s.core.SetInterval(*req.Interval); err != nil {
			return nil, userErr(err.Error())
		}
		msg = "imon now checks every " + view.IntervalLabel(*req.Interval) + "."
	}
	if req.OneCore != nil {
		cores := 0
		msg = "imon now uses every processor core (faster start with a long history, more load)."
		if *req.OneCore {
			cores, msg = 1, "imon now uses one processor core, so your computer stays responsive."
		}
		if err := s.core.SetCPUCores(cores); err != nil {
			return nil, err
		}
	}
	if req.Notifications != nil {
		if err := s.core.SetNotifications(*req.Notifications); err != nil {
			return nil, err
		}
		msg = "Notifications are off."
		if *req.Notifications {
			msg = "imon tells you when the internet or one of your websites goes down or comes back."
		}
	}
	if req.Autostart != nil && s.Autostart != nil {
		on, err := s.Autostart(req.Autostart)
		if err != nil {
			return nil, userErr("could not change the automatic start: " + err.Error())
		}
		msg = "imon no longer starts by itself."
		if on {
			msg = "imon now starts by itself when Linux starts."
		}
	}
	s.Changed()
	return map[string]string{"message": msg}, nil
}

func (s *Server) removedSites(*http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	urls, total := s.core.RemovedSites()
	return map[string]any{"urls": nonNilS(urls), "total": total}, nil
}

func (s *Server) deleteRemoved(*http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	urls, _ := s.core.RemovedSites()
	if len(urls) == 0 {
		return map[string]string{"message": "There is no history of removed sites."}, nil
	}
	what := fmt.Sprintf("the history of %d removed site(s)", len(urls))
	s.core.DeleteHistory(urls, what, nil)
	return map[string]string{"message": "Deleting " + what + "..."}, nil
}

// --- email --------------------------------------------------------------------------------

type presetInfo struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Label        string   `json:"label"`
	Detail       string   `json:"detail"`
	SignIn       string   `json:"signIn"`        // "Sign in with Google" when available here
	SignInMissed string   `json:"signInMissing"` // the same when this copy has no application ID
	Permission   string   `json:"permission"`    // what the user allows
	PasswordName string   `json:"passwordName"`  // "app password"...
	OpenLabel    string   `json:"openLabel"`     // "Open Google app passwords"
	PasswordURL  string   `json:"passwordURL"`   //
	Steps        []string `json:"steps"`         // numbered
	Note         string   `json:"note"`          //
	Example      string   `json:"exampleDomain"` // gmail.com
	Server       string   `json:"server"`        // smtp.gmail.com:587
}

func (s *Server) emailInfo(*http.Request) (any, error) {
	e := s.core.Settings().Email
	var presets []presetInfo
	for _, p := range mailer.Presets {
		info := presetInfo{ID: p.ID, Name: p.Name, Label: p.Label(), Detail: p.Detail, PasswordName: p.PasswordName,
			OpenLabel: p.OpenLabel(), PasswordURL: p.PasswordURL, Steps: p.StepsText(), Note: p.Note,
			Server: fmt.Sprintf("%s:%d", p.Host, p.Port)}
		if len(p.Domains) > 0 {
			info.Example = p.Domains[0]
		}
		if op, ok := p.SignIn(); ok {
			info.SignIn, info.Permission = mailer.SignInName(p), op.Permission
		} else if p.OAuth != "" {
			info.SignInMissed = mailer.SignInName(p)
		}
		presets = append(presets, info)
	}
	mode := ""
	switch {
	case e.OAuth():
		mode = service.ModeSignIn
	case e.Provider != "":
		mode = service.ModePassword
	case e.Host != "":
		mode = service.ModeAdvanced
	}
	return map[string]any{
		"settings": map[string]any{
			"mode": mode, "preset": e.Provider, "account": e.Account, "host": e.Host, "port": e.Port, "security": e.Security,
			"username": e.Username, "from": e.From, "to": strings.Join(e.To, ", "), "schedule": e.Schedule, "hour": e.Hour,
			"passwordSaved": e.PasswordProtected != "" || e.Password != "", "configured": e.Configured(),
			"sender": mailer.DescribeSender(e),
		},
		"presets":    presets,
		"schedules":  view.ScheduleChoices,
		"securities": view.SecurityChoices,
	}, nil
}

// signInStart begins "Sign in with Google / Microsoft": the window opens the
// returned address; the provider sends the answer to /oauth/callback here.
func (s *Server) signInStart(r *http.Request) (any, error) {
	var req struct {
		Preset string `json:"preset"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	p, ok := mailer.PresetByID(req.Preset)
	if !ok {
		return nil, userErr("unknown email service")
	}
	provider, ok := p.SignIn()
	if !ok {
		return nil, userErr(mailer.SignInName(p) + " is not available in this copy of imon: use " + article(p.PasswordName) + ".")
	}
	host := provider.LoopbackHost
	if host == "" {
		host = "localhost"
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	session, authURL, err := oauth.Begin(provider, fmt.Sprintf("http://%s:%d%s", host, s.Port, oauth.CallbackPath))
	if err != nil {
		return nil, userErr(err.Error())
	}
	s.mu.Lock()
	for k, si := range s.signIns { // forget abandoned sign-ins
		if time.Since(si.started) > 30*time.Minute {
			delete(s.signIns, k)
		}
	}
	s.signIns[session.State] = &signIn{session: session, preset: p.ID, started: time.Now()}
	s.mu.Unlock()
	return map[string]string{"url": authURL, "state": session.State}, nil
}

// signInCallback receives the provider's answer (in the browser tab of the sign-in).
func (s *Server) signInCallback(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	si := s.signIns[r.URL.Query().Get("state")]
	s.mu.Unlock()
	if si == nil {
		oauth.WriteResultPage(w, "imon: sign-in not found", "This sign-in has expired. Go back to imon and click the sign-in button again.", true)
		return
	}
	code, err := si.session.Callback(r.URL.Query())
	var tok *oauth.Token
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		tok, err = si.session.Exchange(ctx, code)
		cancel()
	}
	if err == nil && tok.Email == "" {
		err = fmt.Errorf("%s did not tell which account you signed in with: try again", si.session.Provider.Name)
	}
	s.mu.Lock()
	si.done = true
	if err != nil {
		si.err = err.Error()
	} else {
		si.token = tok
		mailer.RememberToken(tok)
	}
	s.mu.Unlock()
	if err != nil {
		oauth.WriteResultPage(w, "imon: sign-in failed", err.Error(), true)
		return
	}
	oauth.WriteResultPage(w, "imon: you are signed in", "Signed in as "+tok.Email+". You can close this tab and go back to imon.", false)
	s.Changed()
}

func (s *Server) signInResult(r *http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	si := s.signIns[r.URL.Query().Get("state")]
	switch {
	case si == nil:
		return map[string]string{"status": "error", "error": "This sign-in has expired: click the sign-in button again."}, nil
	case !si.done:
		return map[string]string{"status": "waiting"}, nil
	case si.err != "":
		return map[string]string{"status": "error", "error": si.err}, nil
	}
	return map[string]string{"status": "done", "account": si.token.Email}, nil
}

// emailRequest is the email settings form of the window.
type emailRequest struct {
	service.EmailForm
	State string `json:"state"` // the sign-in to use (sign-in mode)
}

func (s *Server) emailSettingsFrom(r *http.Request) (monitor.EmailSettings, error) {
	var req emailRequest
	if err := decode(r, &req); err != nil {
		return monitor.EmailSettings{}, err
	}
	f := req.EmailForm
	if f.Mode == service.ModeSignIn && req.State != "" {
		s.mu.Lock()
		si := s.signIns[req.State]
		if si != nil && si.token != nil && si.preset == f.Preset {
			f.Account, f.Refresh = si.token.Email, si.token.RefreshToken
		}
		s.mu.Unlock()
	}
	e, err := service.BuildEmail(s.core.Settings().Email, f)
	var pf *mailer.PasswordFormatError
	if errors.As(err, &pf) {
		return e, confirmError{sentence(err.Error())} // the window asks "use it anyway?" and sends force
	}
	if err != nil {
		return e, userErr(sentence(err.Error()))
	}
	return e, nil
}

func sentence(s string) string {
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

func article(s string) string {
	if s != "" && strings.ContainsRune("aeiou", rune(s[0])) {
		return "an " + s
	}
	return "a " + s
}

func (s *Server) emailTest(r *http.Request) (any, error) {
	e, err := s.emailSettingsFrom(r)
	if err != nil {
		return nil, err
	}
	if err := s.core.SendTest(e); err != nil {
		return nil, userErr("The test email could not be sent: " + err.Error())
	}
	return map[string]string{"message": "The test email was sent to " + strings.Join(e.To, ", ") + ". Check the inbox (and the spam folder)."}, nil
}

func (s *Server) emailSave(r *http.Request) (any, error) {
	e, err := s.emailSettingsFrom(r)
	if err != nil {
		return nil, err
	}
	if err := s.core.UpdateSettings(func(st *monitor.Settings) { e.LastSent = st.Email.LastSent; st.Email = e }); err != nil {
		return nil, err
	}
	msg := "Email settings saved: " + mailer.DescribeSender(e) + "."
	if e.Schedule != "" {
		msg += fmt.Sprintf(" The automatic report is sent %s at %02d:00.", map[string]string{"daily": "every day", "weekly": "every Monday"}[e.Schedule], e.Hour)
	}
	s.Changed()
	return map[string]string{"message": msg}, nil
}

// emailSend sends a mail now: what = "report" (the selected period),
// "details" (one report row with its filter), "incidents" or "checks", to
// the given recipients (the usual ones when empty). The period, cat, kind
// and result come in the query, like the other report requests.
func (s *Server) emailSend(r *http.Request) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var req struct {
		What string `json:"what"`
		To   string `json:"to"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	e := s.core.Settings().Email
	if !e.Configured() {
		return nil, userErr("Set up email first (Menu > Email settings).")
	}
	to := mailer.ParseRecipients(req.To)
	for _, addr := range to {
		if _, err := mail.ParseAddress(addr); err != nil {
			return nil, userErr(fmt.Sprintf("%q is not a valid email address.", addr))
		}
	}
	if len(to) > 0 {
		e.To = to
	}
	q := r.URL.Query()
	var err error
	what := ""
	switch req.What {
	case "report":
		key, since, until, perr := period(r)
		if perr != nil {
			return nil, perr
		}
		what, err = "the report", s.core.SendReport(e, key, since, until, "", "")
	case "details":
		key, since, until, perr := period(r)
		if perr != nil {
			return nil, perr
		}
		what = "the checks of " + q.Get("cat")
		err = s.core.SendDetails(e, nil, q.Get("cat"), key, since, until, view.MapResultFilter(q.Get("result"), q.Get("kind")))
	case "incidents":
		what, err = "the incidents", s.core.SendIncidents(e, nil)
	case "checks":
		f, ferr := recentFilter(r)
		if ferr != nil {
			return nil, ferr
		}
		what, err = "the checks", s.core.SendChecks(e, nil, f)
	default:
		return nil, userErr("unknown mail")
	}
	if err != nil {
		return nil, userErr("Could not send " + what + ": " + err.Error())
	}
	return map[string]string{"message": "Sent " + what + " to " + strings.Join(e.To, ", ") + "."}, nil
}
