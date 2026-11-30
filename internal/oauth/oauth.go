// Package oauth signs the user in with an email provider (Google, Microsoft,
// Yahoo) so imon may send the reports from their account: the provider shows
// its own sign-in page and asks the user for permission; imon never sees the
// password. It implements the OAuth 2.0 authorization code flow for
// installed applications with PKCE (RFC 7636) and a loopback redirect
// (RFC 8252), with the standard library only.
//
// Each provider needs an application ID ("client ID") registered once by
// whoever publishes imon (see docs/email-sign-in.md). The IDs are built into
// the downloads (release tool, -ldflags -X) and can be overridden with
// environment variables or an oauth-clients.json file in the data folder.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Application IDs built into the downloads (go build -ldflags "-X ...").
// Desktop "client secrets" are not secret (RFC 8252 section 8.5): Google
// requires one for its desktop clients anyway.
var (
	GoogleClientID     string
	GoogleClientSecret string
	MicrosoftClientID  string
	YahooClientID      string
	YahooClientSecret  string
)

// Provider is an OAuth 2.0 sign-in service.
type Provider struct {
	ID           string // "google", "microsoft", "yahoo"
	Name         string // "Google"
	AuthURL      string
	TokenURL     string
	Scopes       []string
	ClientID     string
	ClientSecret string
	// LoopbackHost is the host name of the redirect address on this computer
	// ("127.0.0.1" for Google, "localhost" for Microsoft, as they document).
	LoopbackHost string
	// FixedPort is the port of the redirect address (0: any free port, which
	// Google and Microsoft allow for installed applications).
	FixedPort int
	// AuthParams are added to the sign-in address.
	AuthParams map[string]string
	// Permission explains in plain words what the user allows.
	Permission string
}

// Configured reports whether this copy of imon has an application ID for p.
func (p Provider) Configured() bool { return p.ClientID != "" }

var (
	mu      sync.Mutex
	clients = map[string]clientConfig{} // from oauth-clients.json
	// HTTPClient talks to the token endpoints (tests replace it).
	HTTPClient = &http.Client{Timeout: 30 * time.Second}
	// endpoints replaced in tests: provider ID -> [auth URL, token URL]
	testEndpoints = map[string][2]string{}
)

type clientConfig struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

// OverrideEndpoints points a provider at other addresses (tests).
func OverrideEndpoints(id, authURL, tokenURL string) {
	mu.Lock()
	defer mu.Unlock()
	if authURL == "" {
		delete(testEndpoints, id)
		return
	}
	testEndpoints[id] = [2]string{authURL, tokenURL}
}

// LoadClients reads the optional oauth-clients.json of the data folder:
//
//	{"google": {"client_id": "...", "client_secret": "..."}, "microsoft": {"client_id": "..."}}
//
// It lets testers use their own application IDs without rebuilding imon.
func LoadClients(dataDir string) error {
	b, err := os.ReadFile(filepath.Join(dataDir, "oauth-clients.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var m map[string]clientConfig
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("oauth-clients.json: %w", err)
	}
	mu.Lock()
	clients = m
	mu.Unlock()
	return nil
}

// Lookup returns the provider with its application ID: from the environment
// (IMON_GOOGLE_CLIENT_ID, IMON_GOOGLE_CLIENT_SECRET, ...), oauth-clients.json
// or the one built in, in that order.
func Lookup(id string) (Provider, bool) {
	var p Provider
	switch id {
	case "google":
		p = Provider{ID: id, Name: "Google",
			AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL: "https://oauth2.googleapis.com/token",
			// gmail.send: send email only (imon cannot read the mailbox);
			// openid email: the address of the account.
			Scopes:       []string{"openid", "email", "https://www.googleapis.com/auth/gmail.send"},
			ClientID:     GoogleClientID,
			ClientSecret: GoogleClientSecret,
			LoopbackHost: "127.0.0.1",
			AuthParams:   map[string]string{"access_type": "offline", "prompt": "consent"},
			Permission:   "Google asks whether imon may send email for you. imon can only send email: it cannot read, change or delete your mail.",
		}
	case "microsoft":
		p = Provider{ID: id, Name: "Microsoft",
			// "common": personal accounts (Outlook.com, Hotmail, Live) and work or school accounts
			AuthURL:      "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
			TokenURL:     "https://login.microsoftonline.com/common/oauth2/v2.0/token",
			Scopes:       []string{"openid", "email", "offline_access", "https://graph.microsoft.com/Mail.Send"},
			ClientID:     MicrosoftClientID,
			LoopbackHost: "localhost",
			AuthParams:   map[string]string{"prompt": "select_account"},
			Permission:   "Microsoft asks whether imon may send mail as you. imon can only send email: it cannot read, change or delete your mail.",
		}
	case "yahoo":
		p = Provider{ID: id, Name: "Yahoo",
			AuthURL:      "https://api.login.yahoo.com/oauth2/request_auth",
			TokenURL:     "https://api.login.yahoo.com/oauth2/get_token",
			Scopes:       []string{"openid", "mail-w"},
			ClientID:     YahooClientID,
			ClientSecret: YahooClientSecret,
			LoopbackHost: "localhost",
			FixedPort:    8976, // Yahoo only accepts the exact address registered for the app
			Permission:   "Yahoo asks whether imon may send email for you.",
		}
	default:
		return Provider{}, false
	}
	env := "IMON_" + strings.ToUpper(id) + "_"
	mu.Lock()
	if c, ok := clients[id]; ok && c.ClientID != "" {
		p.ClientID, p.ClientSecret = c.ClientID, c.ClientSecret
	}
	if e, ok := testEndpoints[id]; ok {
		p.AuthURL, p.TokenURL = e[0], e[1]
	}
	mu.Unlock()
	if v := os.Getenv(env + "CLIENT_ID"); v != "" {
		p.ClientID, p.ClientSecret = v, os.Getenv(env+"CLIENT_SECRET")
	}
	return p, true
}

// Token is what a sign-in gives: an access token (valid about an hour), a
// refresh token (to get new access tokens; kept in settings.json) and the
// address of the account.
type Token struct {
	AccessToken  string
	RefreshToken string
	Expiry       time.Time
	Email        string
}

// Session is one sign-in waiting for the provider's answer.
type Session struct {
	Provider    Provider
	State       string // protects against forged answers
	Verifier    string // PKCE
	RedirectURI string
}

func randomString(n int) string {
	b := make([]byte, n)
	rand.Read(b) //nolint:errcheck // crypto/rand does not fail
	return base64.RawURLEncoding.EncodeToString(b)
}

// Begin prepares a sign-in whose answer arrives at redirectURI and returns
// the address of the provider's sign-in page.
func Begin(p Provider, redirectURI string) (*Session, string, error) {
	if !p.Configured() {
		return nil, "", fmt.Errorf("sign-in with %s is not available in this copy of imon (no %s application ID is configured)", p.Name, p.Name)
	}
	s := &Session{Provider: p, State: randomString(24), Verifier: randomString(48), RedirectURI: redirectURI}
	sum := sha256.Sum256([]byte(s.Verifier))
	q := url.Values{
		"client_id":             {p.ClientID},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
		"scope":                 {strings.Join(p.Scopes, " ")},
		"state":                 {s.State},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	for k, v := range p.AuthParams {
		q.Set(k, v)
	}
	sep := "?"
	if strings.Contains(p.AuthURL, "?") {
		sep = "&"
	}
	return s, p.AuthURL + sep + q.Encode(), nil
}

// ErrDenied: the user did not give imon the permission.
var ErrDenied = errors.New("you did not allow imon to send email (the permission was refused or the sign-in cancelled)")

// ErrExpired: the saved sign-in is no longer valid (password changed, access
// removed in the account settings, or unused for months).
var ErrExpired = errors.New("the sign-in has expired or was withdrawn: open the email settings and sign in again")

// Callback checks the provider's answer (the query of the redirect address)
// and returns the authorization code.
func (s *Session) Callback(q url.Values) (string, error) {
	if e := q.Get("error"); e != "" {
		if e == "access_denied" || e == "consent_required" {
			return "", ErrDenied
		}
		desc := q.Get("error_description")
		if desc == "" {
			desc = e
		}
		return "", fmt.Errorf("%s refused the sign-in: %s", s.Provider.Name, desc)
	}
	if q.Get("state") != s.State {
		return "", errors.New("the sign-in answer does not belong to this sign-in (try again)")
	}
	code := q.Get("code")
	if code == "" {
		return "", errors.New("the sign-in answer has no authorization code (try again)")
	}
	return code, nil
}

// Exchange trades the authorization code for tokens.
func (s *Session) Exchange(ctx context.Context, code string) (*Token, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {s.RedirectURI},
		"code_verifier": {s.Verifier},
	}
	t, err := tokenRequest(ctx, s.Provider, form)
	if err != nil {
		return nil, err
	}
	if t.RefreshToken == "" {
		return nil, fmt.Errorf("%s did not allow imon to stay signed in (no refresh token): try again", s.Provider.Name)
	}
	return t, nil
}

// Refresh gets a new access token with a saved refresh token. Providers may
// return a new refresh token (Microsoft does): keep the returned one.
func Refresh(ctx context.Context, p Provider, refreshToken string) (*Token, error) {
	if !p.Configured() {
		return nil, fmt.Errorf("sign-in with %s is not available in this copy of imon (no application ID)", p.Name)
	}
	t, err := tokenRequest(ctx, p, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
	if err != nil {
		return nil, err
	}
	if t.RefreshToken == "" {
		t.RefreshToken = refreshToken
	}
	return t, nil
}

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        int64  `json:"expires_in"`
	IDToken          string `json:"id_token"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func tokenRequest(ctx context.Context, p Provider, form url.Values) (*Token, error) {
	form.Set("client_id", p.ClientID)
	if p.ClientSecret != "" {
		form.Set("client_secret", p.ClientSecret)
	}
	if p.ID == "microsoft" { // requested again on refresh, as Microsoft expects
		form.Set("scope", strings.Join(p.Scopes, " "))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach %s: %w", p.Name, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil && resp.StatusCode == http.StatusOK {
		return nil, fmt.Errorf("unexpected answer from %s: %w", p.Name, err)
	}
	if resp.StatusCode != http.StatusOK || tr.AccessToken == "" {
		if tr.Error == "invalid_grant" {
			return nil, ErrExpired
		}
		msg := tr.ErrorDescription
		if msg == "" {
			msg = tr.Error
		}
		if msg == "" {
			msg = resp.Status
		}
		return nil, fmt.Errorf("%s refused the sign-in: %s", p.Name, firstLine(msg))
	}
	t := &Token{AccessToken: tr.AccessToken, RefreshToken: tr.RefreshToken}
	if tr.ExpiresIn > 0 {
		t.Expiry = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	} else {
		t.Expiry = time.Now().Add(30 * time.Minute)
	}
	t.Email = emailFromIDToken(tr.IDToken)
	return t, nil
}

func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return s[:i]
	}
	return s
}

// emailFromIDToken reads the address from an OpenID Connect ID token. The
// token comes straight from the provider over HTTPS, so its signature does
// not need to be checked (OpenID Connect Core 3.1.3.7).
func emailFromIDToken(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}
	var claims struct {
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
		UPN               string `json:"upn"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	for _, v := range []string{claims.Email, claims.PreferredUsername, claims.UPN} {
		if strings.Contains(v, "@") {
			return v
		}
	}
	return ""
}
