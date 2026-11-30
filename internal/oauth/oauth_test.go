package oauth_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/oauth/oauthtest"
)

func TestSignInWithLoopbackAndRefresh(t *testing.T) {
	fake := oauthtest.Start(t, "google", "me@gmail.com")
	p, ok := oauth.Lookup("google")
	if !ok || !p.Configured() {
		t.Fatal("google not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var opened string
	tok, err := oauth.SignIn(ctx, p, func(u string) error { opened = u; return oauthtest.Browser(u) })
	if err != nil {
		t.Fatal(err)
	}
	if tok.Email != "me@gmail.com" || tok.RefreshToken == "" || tok.AccessToken == "" || time.Until(tok.Expiry) < 50*time.Minute {
		t.Fatalf("%+v", tok)
	}
	q, _ := url.Parse(opened)
	if r := q.Query().Get("redirect_uri"); !strings.HasPrefix(r, "http://127.0.0.1:") || !strings.HasSuffix(r, "/oauth/callback") {
		t.Fatal("redirect", r)
	}
	if !strings.Contains(fake.LastScope, "gmail.send") || q.Query().Get("access_type") != "offline" {
		t.Fatal(fake.LastScope, opened)
	}
	again, err := oauth.Refresh(ctx, p, tok.RefreshToken)
	if err != nil || again.AccessToken == tok.AccessToken || again.RefreshToken != tok.RefreshToken {
		t.Fatal(again, err)
	}
	fake.Revoked = true
	if _, err := oauth.Refresh(ctx, p, tok.RefreshToken); !errors.Is(err, oauth.ErrExpired) {
		t.Fatal("revoked:", err)
	}
}

func TestMicrosoftUsesLocalhostAndIPv6(t *testing.T) {
	oauthtest.Start(t, "microsoft", "me@outlook.com")
	p, _ := oauth.Lookup("microsoft")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tok, err := oauth.SignIn(ctx, p, func(u string) error {
		q, _ := url.Parse(u)
		if !strings.HasPrefix(q.Query().Get("redirect_uri"), "http://localhost:") {
			t.Error("redirect", q.Query().Get("redirect_uri"))
		}
		return oauthtest.Browser(u)
	})
	if err != nil || tok.Email != "me@outlook.com" {
		t.Fatal(tok, err)
	}
}

func TestDeniedAndForgedAnswers(t *testing.T) {
	fake := oauthtest.Start(t, "google", "me@gmail.com")
	fake.Deny = true
	p, _ := oauth.Lookup("google")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := oauth.SignIn(ctx, p, oauthtest.Browser); !errors.Is(err, oauth.ErrDenied) {
		t.Fatal("denied:", err)
	}
	s, _, err := oauth.Begin(p, "http://127.0.0.1:1/")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Callback(url.Values{"code": {"x"}, "state": {"forged"}}); err == nil {
		t.Fatal("forged state accepted")
	}
	if code, err := s.Callback(url.Values{"code": {"x"}, "state": {s.State}}); err != nil || code != "x" {
		t.Fatal(code, err)
	}
	short, cancel2 := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel2()
	if _, err := oauth.SignIn(short, p, func(string) error { return nil }); err == nil || !strings.Contains(err.Error(), "in time") {
		t.Fatal("timeout:", err)
	}
}

func TestClientConfiguration(t *testing.T) {
	t.Setenv("IMON_GOOGLE_CLIENT_ID", "")
	old := oauth.GoogleClientID
	defer func() { oauth.GoogleClientID = old }()
	oauth.GoogleClientID = ""
	dir := t.TempDir()
	if err := oauth.LoadClients(dir); err != nil { // no file: fine
		t.Fatal(err)
	}
	if p, _ := oauth.Lookup("google"); p.Configured() {
		t.Fatal("configured without an ID")
	}
	if _, _, err := oauth.Begin(mustLookup("google"), "http://127.0.0.1:1/"); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatal(err)
	}
	oauth.GoogleClientID = "built-in"
	if p, _ := oauth.Lookup("google"); p.ClientID != "built-in" {
		t.Fatal(p.ClientID)
	}
	os.WriteFile(filepath.Join(dir, "oauth-clients.json"), []byte(`{"google": {"client_id": "from-file", "client_secret": "s"}}`), 0o600)
	if err := oauth.LoadClients(dir); err != nil {
		t.Fatal(err)
	}
	if p, _ := oauth.Lookup("google"); p.ClientID != "from-file" || p.ClientSecret != "s" {
		t.Fatal(p.ClientID)
	}
	t.Setenv("IMON_GOOGLE_CLIENT_ID", "from-env")
	if p, _ := oauth.Lookup("google"); p.ClientID != "from-env" {
		t.Fatal(p.ClientID)
	}
	os.WriteFile(filepath.Join(dir, "oauth-clients.json"), []byte(`{}`), 0o600)
	oauth.LoadClients(dir)
	if _, ok := oauth.Lookup("nope"); ok {
		t.Fatal("unknown provider")
	}
}

func mustLookup(id string) oauth.Provider { p, _ := oauth.Lookup(id); return p }
