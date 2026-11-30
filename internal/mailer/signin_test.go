package mailer

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/oauth"
	"github.com/kehsiaocuba-ux/imon/internal/oauth/oauthtest"
)

// fakeAPI records the mails sent through the Gmail API or Microsoft Graph.
type fakeAPI struct {
	*httptest.Server
	mu     sync.Mutex
	bearer []string
	mails  []string
	reject int // answer 401 to the next n requests
}

func startAPI(t *testing.T, graph bool) *fakeAPI {
	f := &fakeAPI{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.bearer = append(f.bearer, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if f.reject > 0 {
			f.reject--
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var mime []byte
		if graph {
			if r.Header.Get("Content-Type") != "text/plain" {
				http.Error(w, "content type", 400)
				return
			}
			mime, _ = base64.StdEncoding.DecodeString(string(body))
			w.WriteHeader(http.StatusAccepted)
		} else {
			var m struct{ Raw string }
			json.Unmarshal(body, &m)
			mime, _ = base64.RawURLEncoding.DecodeString(m.Raw)
			w.Write([]byte(`{"id":"1"}`))
		}
		f.mails = append(f.mails, string(mime))
	}))
	t.Cleanup(f.Close)
	return f
}

func signIn(t *testing.T, provider string) *oauth.Token {
	p, _ := oauth.Lookup(provider)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tok, err := oauth.SignIn(ctx, p, oauthtest.Browser)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestDeliverWithGmailSignIn(t *testing.T) {
	oauthtest.Start(t, "google", "me@gmail.com")
	api := startAPI(t, false)
	defer func(old string) { GmailSendURL = old }(GmailSendURL)
	GmailSendURL = api.URL
	tok := signIn(t, "google")
	var e monitor.EmailSettings
	if err := SetSignIn(&e, "gmail", tok.Email, tok.RefreshToken); err != nil {
		t.Fatal(err)
	}
	e.To = []string{"boss@example.com"}
	if !e.Configured() || !e.OAuth() || e.Host != "" {
		t.Fatalf("%+v", e)
	}
	if err := Deliver(e, Message{Subject: "report", Text: "hello"}, nil); err != nil {
		t.Fatal(err)
	}
	if len(api.mails) != 1 || !strings.Contains(api.mails[0], "From: \"imon\" <me@gmail.com>") || !strings.Contains(api.mails[0], "To: <boss@example.com>") {
		t.Fatalf("%q", api.mails)
	}
	if !strings.HasPrefix(api.bearer[0], "access-") {
		t.Fatal(api.bearer)
	}
	if !strings.Contains(DescribeSender(e), "Gmail, signed in as me@gmail.com") {
		t.Fatal(DescribeSender(e))
	}
}

func TestDeliverWithMicrosoftSignInRenewsAndRotates(t *testing.T) {
	fake := oauthtest.Start(t, "microsoft", "me@outlook.com")
	fake.RotateRefresh = true
	api := startAPI(t, true)
	defer func(old string) { GraphSendURL = old }(GraphSendURL)
	GraphSendURL = api.URL
	tok := signIn(t, "microsoft")
	var e monitor.EmailSettings
	SetSignIn(&e, "outlook", tok.Email, tok.RefreshToken)
	e.To = []string{"boss@example.com"}
	var saved []string
	save := func(rt string) { saved = append(saved, rt) }
	api.reject = 1 // the first access token is refused: imon renews it once
	if err := Deliver(e, Message{Subject: "report", Text: "hello"}, save); err != nil {
		t.Fatal(err)
	}
	if len(api.mails) != 1 || len(saved) == 0 || saved[len(saved)-1] == tok.RefreshToken {
		t.Fatal(len(api.mails), saved)
	}
	// a withdrawn sign-in is explained
	fake.Revoked = true
	api.reject = 1
	SetRefreshToken(&e, saved[len(saved)-1])
	if err := Deliver(e, Message{Subject: "x", Text: "y"}, save); !errors.Is(err, oauth.ErrExpired) {
		t.Fatal(err)
	}
}

func TestDeliverWithYahooXOAUTH2(t *testing.T) {
	oauthtest.Start(t, "yahoo", "me@yahoo.com")
	f, _ := startFake(t, true, "PLAIN XOAUTH2")
	host, port, _ := net.SplitHostPort(f.addr)
	for i := range Presets {
		if Presets[i].ID == "yahoo" {
			old := Presets[i]
			defer func() { Presets[i] = old }()
			Presets[i].Host = host
			Presets[i].Port = atoi(port)
		}
	}
	tok := signIn(t, "yahoo")
	var e monitor.EmailSettings
	SetSignIn(&e, "yahoo", tok.Email, tok.RefreshToken)
	e.To = []string{"boss@example.com"}
	if err := Deliver(e, Message{Subject: "report", Text: "hello"}, nil); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.user != "me@yahoo.com" || !strings.HasPrefix(f.pass, "access-") || !strings.Contains(f.data, "Subject: report") {
		t.Fatal(f.user, f.pass)
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func TestPresets(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Presets {
		if seen[p.ID] || p.Name == "" || p.Host == "" || p.Port == 0 || (p.Security != StartTLS && p.Security != TLS) || len(p.Steps) == 0 {
			t.Fatalf("bad preset %+v", p)
		}
		seen[p.ID] = true
		for _, s := range p.StepsText() {
			if strings.Contains(s, "{open}") || (strings.Contains(s, "\"\"")) {
				t.Fatalf("%s: %q", p.ID, s)
			}
		}
		if strings.Contains(strings.Join(p.Steps, " "), "{open}") && p.OpenLabel() == "" {
			t.Fatalf("%s refers to a page it does not have", p.ID)
		}
	}
	for addr, want := range map[string]string{"Me@Hotmail.com": "outlook", "x@gmail.com": "gmail", "a@yahoo.com.mx": "yahoo", "a@me.com": "icloud", "a@pm.me": "proton"} {
		if p, ok := PresetForAddress(addr); !ok || p.ID != want {
			t.Fatal(addr, p.ID)
		}
	}
	if _, ok := PresetForAddress("a@example.com"); ok {
		t.Fatal("unknown domain recognised")
	}
	gmx, _ := PresetByID("gmx")
	if gmx.ServerFor("a@gmx.de") != "mail.gmx.net" || gmx.ServerFor("a@gmx.com") != "mail.gmx.com" {
		t.Fatal("gmx servers")
	}
	g, _ := PresetByID("gmail")
	if g.Label() != "Use Gmail" || !strings.Contains(g.StepsText()[1], `"Open Google app passwords"`) || SignInName(g) != "Sign in with Google" {
		t.Fatal(g.Label(), g.StepsText())
	}
}

func TestLocalBridgeSkipsCertificateCheck(t *testing.T) {
	f, _ := startFake(t, false, "PLAIN")
	c := config(f, nil, StartTLS)
	c.TLSConfig = nil // like Proton Mail Bridge: a self-signed certificate on 127.0.0.1
	if err := Send(c, Message{Subject: "s", Text: "t"}); err != nil {
		t.Fatal(err)
	}
}
