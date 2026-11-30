// Package webui is the imon app for Chromebooks (and Linux computers). On a
// Chromebook, apps are shown by Chrome: imon runs in the Chromebook's Linux
// environment, does all the monitoring there, and shows its window in Chrome
// (it can be installed as an app window). Nothing leaves the computer: the
// window talks to imon on this computer only (localhost), protected by a
// key that only the person who started imon has.
//
// The screens mirror the Windows app: the same tabs, tables, reports,
// exports and email settings, computed by the same packages (view, service).
package webui

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/help"
	"github.com/kehsiaocuba-ux/imon/internal/icon"
	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	"github.com/kehsiaocuba-ux/imon/internal/version"
	"github.com/kehsiaocuba-ux/imon/internal/view"
)

//go:embed assets
var assets embed.FS

const cookieName = "imon_key"

// Server serves the app window and its data.
type Server struct {
	core  *service.Core
	key   string // the access key (a cookie in the browser)
	mux   *http.ServeMux
	hosts map[string]bool // accepted Host names (protection against DNS rebinding)

	// ChromeOS is true inside a Chromebook's Linux environment.
	ChromeOS bool
	// Port the window is served on (for sign-in answers).
	Port int
	// Quit is closed when the user stops imon from the window.
	Quit     chan struct{}
	quitOnce sync.Once
	// Autostart reports / changes "start imon when Linux starts" (nil: not offered).
	Autostart func(enable *bool) (bool, error)

	mu        sync.Mutex
	version   uint64
	wake      chan struct{} // closed at each change (wakes the waiting windows)
	loaded    bool
	loadErr   string
	cache     *stateCache
	signIns   map[string]*signIn // sign-ins waiting for the provider's answer, by state
	exporting bool
	alerts    []alertItem // the latest alerts (the window shows the new ones)
	alertSeq  int

	// OnAlert also receives the alerts (e.g. the system notifications of Linux).
	OnAlert func(service.Alert)
}

type alertItem struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Down  bool   `json:"down"`
	At    string `json:"at"`
}

func (s *Server) alert(a service.Alert) {
	s.mu.Lock()
	s.alertSeq++
	s.alerts = append(s.alerts, alertItem{s.alertSeq, a.Title, a.Text, a.Down, time.Now().Format("15:04")})
	if len(s.alerts) > 20 {
		s.alerts = s.alerts[len(s.alerts)-20:]
	}
	hook := s.OnAlert
	s.mu.Unlock()
	if hook != nil {
		hook(a)
	}
	s.Changed()
}

// New creates the server of core with the access key key ("" makes one).
func New(core *service.Core, key string) *Server {
	if key == "" {
		key = NewKey()
	}
	s := &Server{core: core, key: key, mux: http.NewServeMux(), Quit: make(chan struct{}), wake: make(chan struct{}),
		signIns: map[string]*signIn{},
		hosts:   map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true, "penguin.linux.test": true}}
	core.OnResults = s.Changed
	core.OnStatus = func(string) { s.Changed() }
	core.OnAlert = s.alert
	s.routes()
	return s
}

// NewKey returns a random access key.
func NewKey() string {
	b := make([]byte, 24)
	rand.Read(b) //nolint:errcheck // crypto/rand does not fail
	return hex.EncodeToString(b)
}

// AllowHost accepts another host name in requests (an address the server listens on).
func (s *Server) AllowHost(h string) { s.hosts[strings.ToLower(h)] = true }

// Key is the access key (part of the address the launcher opens).
func (s *Server) Key() string { return s.key }

// Loaded marks the history as loaded (err: it could not be loaded).
func (s *Server) Loaded(err error) {
	s.mu.Lock()
	s.loaded = true
	if err != nil {
		s.loadErr = err.Error()
	}
	s.mu.Unlock()
	s.Changed()
}

// Changed tells the open windows that something changed.
func (s *Server) Changed() {
	s.mu.Lock()
	s.version++
	close(s.wake)
	s.wake = make(chan struct{})
	s.cache = nil
	s.mu.Unlock()
}

func (s *Server) stop() { s.quitOnce.Do(func() { close(s.Quit) }) }

// ServeHTTP checks the host name, then serves.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	if !s.hosts[host] {
		http.Error(w, "imon only answers on this computer", http.StatusForbidden)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	s.mux.ServeHTTP(w, r)
}

// authorized checks the access key (cookie). Changes (POST) must also carry
// the X-Imon header, which web pages of other sites cannot send here.
func (s *Server) authorized(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.key)) != 1 {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-Imon") != "1" {
		return false
	}
	return true
}

// api wraps a JSON handler: key check, JSON answer, errors as {"error": ...}.
func (s *Server) api(method string, fn func(r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !s.authorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "locked",
				"message": "Open imon from the app launcher (the imon icon in the Linux apps)."})
			return
		}
		out, err := fn(r)
		if err != nil {
			var ue userError
			var ce confirmError
			code := http.StatusInternalServerError
			switch {
			case errors.As(err, &ce):
				writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "confirm": true})
				return
			case errors.As(err, &ue):
				code = http.StatusBadRequest
			}
			writeJSON(w, code, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// userError is a mistake in what the user entered (HTTP 400).
type userError struct{ msg string }

func (e userError) Error() string { return e.msg }

func userErr(msg string) error { return userError{msg} }

// confirmError: the user must confirm (HTTP 409); the window asks and sends again.
type confirmError struct{ msg string }

func (e confirmError) Error() string { return e.msg }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v) //nolint:errcheck
}

// decode reads a JSON request body into v.
func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		return userErr("invalid request: " + err.Error())
	}
	return nil
}

func (s *Server) routes() {
	m := s.mux
	// the window
	m.HandleFunc("/", s.index)
	static, _ := fs.Sub(assets, "assets")
	files := http.FileServer(http.FS(static))
	for _, name := range []string{"/app.js", "/app.css", "/sw.js"} {
		m.Handle(name, noCache(files))
	}
	m.HandleFunc("/manifest.webmanifest", s.manifest)
	for _, size := range []int{32, 192, 512} {
		var once sync.Once
		var png []byte
		m.HandleFunc(iconPath(size), func(w http.ResponseWriter, r *http.Request) {
			once.Do(func() { png = icon.PNG(size, icon.Windows) }) // drawn when first asked for
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "max-age=86400")
			w.Write(png) //nolint:errcheck
		})
	}
	// no key needed: tells the launcher that imon runs here
	m.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"app": "imon", "version": version.Version})
	})
	m.HandleFunc("/api/state", s.api(http.MethodGet, s.state))
	m.HandleFunc("/api/recent", s.api(http.MethodGet, s.recent))
	m.HandleFunc("/api/report", s.api(http.MethodGet, s.report))
	m.HandleFunc("/api/details", s.api(http.MethodGet, s.details))
	m.HandleFunc("/api/sites/add", s.api(http.MethodPost, s.addSite))
	m.HandleFunc("/api/sites/change", s.api(http.MethodPost, s.changeSite))
	m.HandleFunc("/api/sites/remove", s.api(http.MethodPost, s.removeSite))
	m.HandleFunc("/api/sites/clear", s.api(http.MethodPost, s.clearSite))
	m.HandleFunc("/api/check", s.api(http.MethodPost, s.check))
	m.HandleFunc("/api/speedtest", s.api(http.MethodPost, s.speedTest))
	m.HandleFunc("/api/settings", s.api(http.MethodPost, s.changeSettings))
	m.HandleFunc("/api/sites/interval", s.api(http.MethodPost, s.siteInterval))
	m.HandleFunc("/api/history", s.api(http.MethodGet, s.historyInfo))
	m.HandleFunc("/api/history/keep", s.api(http.MethodPost, s.keepHistory))
	m.HandleFunc("/api/schedules", s.api(http.MethodGet, s.schedules))
	m.HandleFunc("/api/schedules/new", s.api(http.MethodGet, s.newSchedule))
	m.HandleFunc("/api/schedules/save", s.api(http.MethodPost, s.saveSchedule))
	m.HandleFunc("/api/schedules/action", s.api(http.MethodPost, s.scheduleAction))
	m.HandleFunc("/api/removed", s.api(http.MethodGet, s.removedSites))
	m.HandleFunc("/api/removed/delete", s.api(http.MethodPost, s.deleteRemoved))
	m.HandleFunc("/api/quit", s.api(http.MethodPost, func(*http.Request) (any, error) {
		go func() { time.Sleep(200 * time.Millisecond); s.stop() }()
		return map[string]bool{"ok": true}, nil
	}))
	m.HandleFunc("/api/help", s.api(http.MethodGet, func(*http.Request) (any, error) {
		return map[string]any{"topics": help.Topics(help.Current())}, nil
	}))
	m.HandleFunc("/api/email", s.api(http.MethodGet, s.emailInfo))
	m.HandleFunc("/api/email/signin", s.api(http.MethodPost, s.signInStart))
	m.HandleFunc("/api/email/signin/result", s.api(http.MethodGet, s.signInResult))
	m.HandleFunc("/api/email/test", s.api(http.MethodPost, s.emailTest))
	m.HandleFunc("/api/email/save", s.api(http.MethodPost, s.emailSave))
	m.HandleFunc("/api/email/send", s.api(http.MethodPost, s.emailSend))
	m.HandleFunc(oauth.CallbackPath, s.signInCallback) // checked with the sign-in's state
	m.HandleFunc("/export/", s.export)
	m.HandleFunc("/video.mp4", func(w http.ResponseWriter, r *http.Request) { // the command line examples, installed with imon
		for _, p := range videoPaths() {
			if f, err := os.Open(p); err == nil {
				defer f.Close()
				if st, err := f.Stat(); err == nil {
					w.Header().Set("Content-Type", "video/mp4")
					http.ServeContent(w, r, "imon-cli-examples.mp4", st.ModTime(), f)
					return
				}
			}
		}
		http.NotFound(w, r)
	})
	m.HandleFunc("/guide.pdf", func(w http.ResponseWriter, r *http.Request) { // the guide (documentation, no data)
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `inline; filename="imon-guide.pdf"`)
		w.Write(help.PDF(help.Current())) //nolint:errcheck
	})
}

// videoPaths are where the video of the command line examples is installed:
// next to the program (the archives, macOS: Resources) or with the docs.
func videoPaths() []string {
	var out []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		out = append(out, filepath.Join(dir, "imon-cli-examples.mp4"), filepath.Join(dir, "..", "Resources", "imon-cli-examples.mp4"))
	}
	return append(out, "/usr/share/doc/imon/imon-cli-examples.mp4")
}

func iconPath(size int) string { return "/icon-" + itoa(size) + ".png" }

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

// index serves the window; "/?key=..." (the address the launcher opens)
// keeps the key in a cookie and shows the clean address.
func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	if k := r.URL.Query().Get("key"); k != "" {
		if subtle.ConstantTimeCompare([]byte(k), []byte(s.key)) == 1 {
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.key, Path: "/", HttpOnly: true,
				SameSite: http.SameSiteStrictMode, MaxAge: 10 * 365 * 24 * 3600})
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	page, err := assets.ReadFile("assets/index.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
	w.Write(page) //nolint:errcheck
}

func (s *Server) manifest(w http.ResponseWriter, r *http.Request) {
	m := map[string]any{
		"name":             "imon - Internet & website monitor",
		"short_name":       "imon",
		"description":      "Monitors your internet connection and your websites",
		"start_url":        "/",
		"scope":            "/",
		"display":          "standalone",
		"background_color": "#ffffff",
		"theme_color":      "#1f6feb",
		"icons": []map[string]string{
			{"src": iconPath(192), "sizes": "192x192", "type": "image/png", "purpose": "any"},
			{"src": iconPath(512), "sizes": "512x512", "type": "image/png", "purpose": "any"},
		},
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	json.NewEncoder(w).Encode(m) //nolint:errcheck
}

// signIn is a sign-in started from the window, waiting for the provider.
type signIn struct {
	session *oauth.Session
	preset  string
	started time.Time
	done    bool
	token   *oauth.Token
	err     string
}

func logf(format string, args ...any) { log.Printf("imon: "+format, args...) }

// Wait returns when the version moves past v (something changed) or after
// timeout, with the current version.
func (s *Server) Wait(v uint64, timeout time.Duration) uint64 {
	s.mu.Lock()
	current, wake := s.version, s.wake
	s.mu.Unlock()
	if current != v {
		return current
	}
	select {
	case <-wake:
	case <-time.After(timeout):
	case <-s.Quit:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version
}

// Summary is the state in a few words, for the menu bar icon: its status
// (the colour of the dot), a line for the menu and a tooltip.
func (s *Server) Summary() (status icon.Status, line, tooltip string) {
	st := s.snapshot()
	banner, _ := st["banner"].(map[string]any)
	if banner == nil {
		return icon.StatusUnknown, "imon - loading your history...", "imon"
	}
	title, _ := banner["title"].(string)
	tone, _ := banner["tone"].(view.Tone)
	down, total := 0, 0
	if sites, ok := st["sites"].(map[string]any); ok {
		rows, _ := sites["rows"].([]view.Row)
		total = len(rows)
		for _, r := range rows {
			if len(r) > 0 && r[0].Text == "DOWN" {
				down++
			}
		}
	}
	switch {
	case tone == view.ToneBad:
		status = icon.StatusDown
	case tone != view.ToneGood:
		status = icon.StatusUnknown
	case down > 0:
		status = icon.StatusWarning
	default:
		status = icon.StatusOK
	}
	line = title
	if total > 0 {
		line += fmt.Sprintf(" · %d of %d website(s) up", total-down, total)
	}
	return status, line, "imon - " + line
}
