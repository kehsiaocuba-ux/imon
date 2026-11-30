package mailer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/secret"
)

// Where signed-in accounts send from (tests replace them).
var (
	GmailSendURL = "https://gmail.googleapis.com/gmail/v1/users/me/messages/send"
	GraphSendURL = "https://graph.microsoft.com/v1.0/me/sendMail"
	apiClient    = &http.Client{Timeout: 60 * time.Second}
)

// Deliver sends m with the saved email settings: through the signed-in
// account (Gmail API, Microsoft Graph, or SMTP with XOAUTH2), or through the
// mail server with a password. When the provider renews the sign-in,
// saveRefresh receives the new refresh token to keep (may be nil).
func Deliver(e monitor.EmailSettings, m Message, saveRefresh func(token string)) error {
	if !e.OAuth() {
		cfg, err := ConfigFrom(e)
		if err != nil {
			return err
		}
		return Explain(e, Send(cfg, m))
	}
	if !e.Configured() {
		return errors.New("email is not set up yet: open the email settings, sign in and enter the recipients")
	}
	preset, ok := PresetByID(e.Provider)
	if !ok || preset.OAuth == "" {
		return fmt.Errorf("unknown email service %q: open the email settings and choose your email again", e.Provider)
	}
	provider, _ := oauth.Lookup(preset.OAuth)
	refresh, err := RefreshTokenOf(e)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	access, err := accessToken(ctx, provider, refresh, saveRefresh, false)
	if err != nil {
		return err
	}
	from := e.From
	if from == "" {
		from = (&mail.Address{Name: "imon", Address: e.Account}).String()
	}
	cfg := Config{From: from, To: e.To}
	if _, err := mail.ParseAddress(cfg.From); err != nil {
		return fmt.Errorf("the sender address %q is not valid", cfg.From)
	}
	if len(cfg.To) == 0 {
		return errors.New("enter at least one recipient address")
	}
	for _, to := range cfg.To {
		if _, err := mail.ParseAddress(to); err != nil {
			return fmt.Errorf("the recipient address %q is not valid", to)
		}
	}
	send := func(access string) error {
		switch provider.ID {
		case "google":
			return gmailSend(ctx, access, cfg, m)
		case "microsoft":
			return graphSend(ctx, access, cfg, m)
		default: // Yahoo: its SMTP server with the XOAUTH2 sign-in
			c := cfg
			c.Host, c.Port, c.Security = preset.ServerFor(e.Account), preset.Port, preset.Security
			c.Username, c.OAuthToken = e.Account, access
			return Send(c, m)
		}
	}
	err = send(access)
	if errors.Is(err, errUnauthorized) { // the access token was withdrawn: renew it once
		if access, err = accessToken(ctx, provider, refresh, saveRefresh, true); err == nil {
			err = send(access)
		}
	}
	if errors.Is(err, errUnauthorized) {
		return oauth.ErrExpired
	}
	return err
}

var errUnauthorized = errors.New("the provider refused the sign-in")

// access tokens are kept in memory while valid (one per refresh token)
var tokens = struct {
	sync.Mutex
	m map[string]*oauth.Token
}{m: map[string]*oauth.Token{}}

func accessToken(ctx context.Context, p oauth.Provider, refresh string, saveRefresh func(string), renew bool) (string, error) {
	tokens.Lock()
	t := tokens.m[refresh]
	tokens.Unlock()
	if t != nil && !renew && time.Until(t.Expiry) > 2*time.Minute {
		return t.AccessToken, nil
	}
	t, err := oauth.Refresh(ctx, p, refresh)
	if err != nil {
		return "", err
	}
	tokens.Lock()
	tokens.m[refresh] = t
	if t.RefreshToken != refresh {
		tokens.m[t.RefreshToken] = t
	}
	tokens.Unlock()
	if t.RefreshToken != refresh && saveRefresh != nil {
		saveRefresh(t.RefreshToken)
	}
	return t.AccessToken, nil
}

// RememberToken keeps the access token of a fresh sign-in, so the first
// mail does not need to renew it.
func RememberToken(t *oauth.Token) {
	if t == nil || t.RefreshToken == "" {
		return
	}
	tokens.Lock()
	tokens.m[t.RefreshToken] = t
	tokens.Unlock()
}

// gmailSend sends through the Gmail API (permission "send email only").
func gmailSend(ctx context.Context, access string, cfg Config, m Message) error {
	data, err := Build(cfg, m, time.Now())
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]string{"raw": base64.RawURLEncoding.EncodeToString(data)})
	return apiPost(ctx, "Gmail", GmailSendURL, access, "application/json", body)
}

// graphSend sends through Microsoft Graph (permission Mail.Send), which
// accepts the whole MIME message in base64.
func graphSend(ctx context.Context, access string, cfg Config, m Message) error {
	data, err := Build(cfg, m, time.Now())
	if err != nil {
		return err
	}
	return apiPost(ctx, "Microsoft", GraphSendURL, access, "text/plain", []byte(base64.StdEncoding.EncodeToString(data)))
}

func apiPost(ctx context.Context, service, url, access, contentType string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", contentType)
	resp, err := apiClient.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach %s: %w", service, err)
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode == http.StatusUnauthorized {
		return errUnauthorized
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error struct {
				Message string `json:"message"`
				Code    any    `json:"code"`
			} `json:"error"`
		}
		msg := resp.Status
		if json.Unmarshal(answer, &e) == nil && e.Error.Message != "" {
			msg = e.Error.Message
		}
		if resp.StatusCode == http.StatusForbidden {
			return fmt.Errorf("%s refused to send the mail: %s (sign in again and allow imon to send email)", service, msg)
		}
		return fmt.Errorf("%s could not send the mail: %s", service, msg)
	}
	return nil
}

// RefreshTokenOf returns the saved sign-in of e.
func RefreshTokenOf(e monitor.EmailSettings) (string, error) {
	if e.RefreshTokenProtected != "" {
		t, err := secret.Unprotect(e.RefreshTokenProtected)
		if err != nil {
			return "", fmt.Errorf("the saved sign-in cannot be read (sign in again in the email settings): %w", err)
		}
		return t, nil
	}
	if e.RefreshToken == "" {
		return "", oauth.ErrExpired
	}
	return e.RefreshToken, nil
}

// SetSignIn stores a signed-in account in e (the refresh token protected
// when the system allows it) and clears any saved password.
func SetSignIn(e *monitor.EmailSettings, presetID, account, refreshToken string) error {
	e.Provider, e.Auth, e.Account = presetID, "oauth", account
	e.PasswordProtected, e.Password = "", ""
	e.Host, e.Username = "", ""
	return SetRefreshToken(e, refreshToken)
}

// SetRefreshToken replaces the saved sign-in of e.
func SetRefreshToken(e *monitor.EmailSettings, token string) error {
	e.RefreshTokenProtected, e.RefreshToken = "", ""
	if token == "" {
		return nil
	}
	if secret.Supported() {
		p, err := secret.Protect(token)
		if err != nil {
			return err
		}
		e.RefreshTokenProtected = p
		return nil
	}
	e.RefreshToken = token
	return nil
}

// ClearSignIn removes a sign-in (when the user switches to a password).
func ClearSignIn(e *monitor.EmailSettings) {
	e.Auth, e.Account, e.RefreshTokenProtected, e.RefreshToken = "", "", "", ""
}

// SignInName is "Sign in with Google" for the preset (or "").
func SignInName(p Preset) string {
	if op, ok := oauth.Lookup(p.OAuth); ok {
		return "Sign in with " + op.Name
	}
	return ""
}

// DescribeSender says how mail is sent, for the settings and the status line.
func DescribeSender(e monitor.EmailSettings) string {
	name := "your mail server"
	if p, ok := PresetByID(e.Provider); ok {
		name = p.Name
	}
	switch {
	case !e.Configured():
		return "not set up"
	case e.OAuth():
		return fmt.Sprintf("%s, signed in as %s", name, e.Account)
	case e.Username != "":
		return fmt.Sprintf("%s (%s), as %s", name, e.Host, e.Username)
	default:
		return fmt.Sprintf("%s (%s)", name, strings.TrimSpace(e.Host))
	}
}
