package oauth

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// CallbackPath is the path of the address the provider sends its answer to
// (http://localhost:<port>/oauth/callback), the same in every imon app.
const CallbackPath = "/oauth/callback"

// testBrowser replaces the web browser in test builds (-tags imontest).
var testBrowser func(url string) error

// SignIn runs a whole sign-in from an application on this computer: it
// listens on a temporary local address, opens the provider's sign-in page
// with open (the web browser) and waits for the answer (until ctx ends).
func SignIn(ctx context.Context, p Provider, open func(url string) error) (*Token, error) {
	if !p.Configured() {
		_, _, err := Begin(p, "")
		return nil, err
	}
	host := p.LoopbackHost
	if host == "" {
		host = "127.0.0.1"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(p.FixedPort)))
	if err != nil {
		return nil, fmt.Errorf("cannot receive the sign-in answer on this computer: %w", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	redirect := "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + CallbackPath
	session, authURL, err := Begin(p, redirect)
	if err != nil {
		return nil, err
	}
	type result struct {
		tok *Token
		err error
	}
	done := make(chan result, 1)
	var mu sync.Mutex
	answered := false
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != CallbackPath || (r.URL.Query().Get("state") == "" && r.URL.Query().Get("error") == "") {
			http.NotFound(w, r) // e.g. /favicon.ico
			return
		}
		mu.Lock()
		again := answered
		answered = true
		mu.Unlock()
		if again {
			WriteResultPage(w, "imon", "This sign-in is already finished. You can close this tab.", false)
			return
		}
		code, err := session.Callback(r.URL.Query())
		var tok *Token
		if err == nil {
			tok, err = session.Exchange(ctx, code)
		}
		if err != nil {
			WriteResultPage(w, "imon: sign-in failed", err.Error(), true)
		} else {
			WriteResultPage(w, "imon: you are signed in", "You can close this tab and go back to imon.", false)
		}
		done <- result{tok, err}
	})
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln) //nolint:errcheck // ends with Close
	defer srv.Close()
	if host == "localhost" { // the browser may try the IPv6 address of localhost first
		if ln6, err := net.Listen("tcp", net.JoinHostPort("::1", strconv.Itoa(port))); err == nil {
			go srv.Serve(ln6) //nolint:errcheck // ends with Close
		}
	}
	if testBrowser != nil {
		open = func(u string) error { go testBrowser(u); return nil } //nolint:errcheck
	}
	if err := open(authURL); err != nil {
		return nil, fmt.Errorf("cannot open the web browser: %w", err)
	}
	select {
	case r := <-done:
		return r.tok, r.err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, errors.New("the sign-in was not finished in time (try again)")
		}
		return nil, errors.New("the sign-in was cancelled")
	}
}

// WriteResultPage answers the browser at the end of a sign-in.
func WriteResultPage(w http.ResponseWriter, title, text string, failed bool) {
	color := "#0a7d28"
	if failed {
		color = "#b00020"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title>
<meta name="viewport" content="width=device-width, initial-scale=1"></head>
<body style="font-family:system-ui,Segoe UI,sans-serif;margin:3em auto;max-width:34em;padding:0 1em">
<h1 style="color:%s;font-size:1.4em">%s</h1><p style="font-size:1.1em">%s</p></body></html>`,
		html.EscapeString(title), color, html.EscapeString(title), html.EscapeString(text))
}
