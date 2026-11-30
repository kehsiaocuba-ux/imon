package mailer

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

func TestRefusedPasswordIsExplained(t *testing.T) {
	f, _ := startFake(t, true, "PLAIN LOGIN")
	f.refuse = `535 5.7.0 (#AUTH005) Too many bad auth attempts.`
	host, port, _ := net.SplitHostPort(f.addr)
	for i := range Presets {
		if Presets[i].ID == "yahoo" {
			old := Presets[i]
			defer func() { Presets[i] = old }()
			Presets[i].Host, Presets[i].Port = host, atoi(port) // a local test server: its certificate is not checked
		}
	}
	e := monitor.EmailSettings{Provider: "yahoo", Host: host, Port: atoi(port), Security: TLS, Username: "me@yahoo.com",
		Password: "abcdefghijklmnop", From: "me@yahoo.com", To: []string{"me@yahoo.com"}}
	err := Deliver(e, Message{Subject: "s", Text: "t"}, nil)
	var ae *AuthError
	if !errors.As(err, &ae) || !strings.Contains(err.Error(), "error AUTH005") || !strings.Contains(err.Error(), "wait about an hour") ||
		!strings.Contains(err.Error(), `"Open Yahoo app passwords"`) || !strings.Contains(err.Error(), "Too many bad auth attempts") {
		t.Fatal(err)
	}
	gmail := monitor.EmailSettings{Provider: "gmail"}
	for answer, want := range map[string]string{
		"534-5.7.9 Application-specific password required": "Gmail needs an app password",
		"535-5.7.8 Username and Password not accepted":     "Gmail did not accept this password",
	} {
		if got := Explain(gmail, &AuthError{Host: "smtp.gmail.com", Err: errors.New(answer)}); !strings.Contains(got.Error(), want) || !strings.Contains(got.Error(), answer) {
			t.Fatal(got)
		}
	}
	outlook := monitor.EmailSettings{Provider: "outlook"}
	if got := Explain(outlook, &AuthError{Err: errors.New("535 5.7.139 Authentication unsuccessful, basic authentication is disabled")}); !strings.Contains(got.Error(), "Sign in with Microsoft") {
		t.Fatal(got)
	}
	if got := Explain(monitor.EmailSettings{}, &AuthError{Host: "mail.example.com", Err: errors.New("535 no")}); !strings.Contains(got.Error(), "mail.example.com refused") {
		t.Fatal(got)
	}
	other := errors.New("connection refused")
	if Explain(gmail, other) != other {
		t.Fatal("other errors are changed")
	}
}

func TestAppPasswordFormat(t *testing.T) {
	g, _ := PresetByID("gmail")
	if CheckAppPassword(g, "abcdefghijklmnop") != nil {
		t.Fatal("a real app password refused")
	}
	for _, bad := range []string{"MySecret123!", "abcdefghijklmno", "abcdefghijklmnopq", "abcd-efgh-ijkl-mnop"} {
		var pf *PasswordFormatError
		if err := CheckAppPassword(g, bad); !errors.As(err, &pf) || !strings.Contains(err.Error(), "16 letters") {
			t.Fatal(bad, err)
		}
	}
	icloud, _ := PresetByID("icloud")
	if CheckAppPassword(icloud, "abcd-efgh-ijkl-mnop") != nil {
		t.Fatal("iCloud has no fixed format here")
	}
}
