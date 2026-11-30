// Package oauthtest is a fake sign-in provider (authorization and token
// endpoints) for the tests of the sign-in and of sending with it.
package oauthtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/kehsiaocuba-ux/imon/internal/oauth"
)

// Provider is a running fake provider.
type Provider struct {
	*httptest.Server
	ID            string
	Email         string // the account that signs in
	Deny          bool   // the user refuses the permission
	RotateRefresh bool   // every refresh returns a new refresh token (like Microsoft)
	Revoked       bool   // refresh tokens are no longer valid

	mu        sync.Mutex
	codes     map[string]pending
	refreshes map[string]bool
	n         int
	Refreshed int    // number of refresh requests
	LastScope string // scope of the last sign-in
}

type pending struct{ challenge, redirect string }

// Start runs a fake provider for id ("google", "microsoft", "yahoo") and
// makes oauth.Lookup(id) use it with a test application ID.
func Start(t testing.TB, id, email string) *Provider {
	p := &Provider{ID: id, Email: email, codes: map[string]pending{}, refreshes: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/auth", p.auth)
	mux.HandleFunc("/token", p.token)
	p.Server = httptest.NewServer(mux)
	env := "IMON_" + strings.ToUpper(id) + "_"
	t.Setenv(env+"CLIENT_ID", "test-client-"+id)
	t.Setenv(env+"CLIENT_SECRET", "test-secret")
	oauth.OverrideEndpoints(id, p.URL+"/auth", p.URL+"/token")
	t.Cleanup(func() { oauth.OverrideEndpoints(id, "", ""); p.Close() })
	return p
}

func (p *Provider) auth(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirect := q.Get("redirect_uri")
	if q.Get("client_id") != "test-client-"+p.ID || q.Get("code_challenge_method") != "S256" || q.Get("response_type") != "code" || redirect == "" {
		http.Error(w, "bad authorization request: "+r.URL.RawQuery, http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	p.LastScope = q.Get("scope")
	p.mu.Unlock()
	if p.Deny {
		http.Redirect(w, r, redirect+"?error=access_denied&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
		return
	}
	p.mu.Lock()
	p.n++
	code := fmt.Sprintf("code-%d", p.n)
	p.codes[code] = pending{q.Get("code_challenge"), redirect}
	p.mu.Unlock()
	http.Redirect(w, r, redirect+"?code="+code+"&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	r.ParseForm() //nolint:errcheck
	fail := func(code int, e string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": e, "error_description": e}) //nolint:errcheck
	}
	if r.Form.Get("client_id") != "test-client-"+p.ID {
		fail(400, "invalid_client")
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.n++
	out := map[string]any{"access_token": fmt.Sprintf("access-%d", p.n), "expires_in": 3600, "token_type": "Bearer"}
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		c, ok := p.codes[r.Form.Get("code")]
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge || r.Form.Get("redirect_uri") != c.redirect {
			fail(400, "invalid_grant")
			return
		}
		delete(p.codes, r.Form.Get("code"))
		rt := fmt.Sprintf("refresh-%d", p.n)
		p.refreshes[rt] = true
		out["refresh_token"] = rt
		claims, _ := json.Marshal(map[string]string{"email": p.Email, "sub": "1"})
		out["id_token"] = "eyJhbGciOiJub25lIn0." + base64.RawURLEncoding.EncodeToString(claims) + ".sig"
	case "refresh_token":
		p.Refreshed++
		if p.Revoked || !p.refreshes[r.Form.Get("refresh_token")] {
			fail(400, "invalid_grant")
			return
		}
		if p.RotateRefresh {
			rt := fmt.Sprintf("refresh-%d", p.n)
			p.refreshes[rt] = true
			out["refresh_token"] = rt
		}
	default:
		fail(400, "unsupported_grant_type")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out) //nolint:errcheck
}

// Browser opens a sign-in address like a web browser where the user
// signs in and allows imon: it follows the redirects to imon's answer page.
func Browser(u string) error {
	resp, err := http.Get(u) //nolint:gosec,noctx // test helper
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("browser: %s", resp.Status)
	}
	return nil
}
