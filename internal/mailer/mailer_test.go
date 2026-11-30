package mailer

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/monitor"
)

// fakeSMTP is a minimal mail server: STARTTLS or implicit TLS, AUTH PLAIN/LOGIN.
type fakeSMTP struct {
	addr     string
	tls      *tls.Config
	implicit bool
	auth     string // mechanisms offered ("PLAIN", "LOGIN")
	refuse   string // answer to AUTH instead of "235 ok" (e.g. Yahoo's 535)
	mu       sync.Mutex
	user     string
	pass     string
	from     string
	rcpt     []string
	data     string
}

func selfSigned(t *testing.T) (*tls.Config, *x509.CertPool) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, pool
}

func startFake(t *testing.T, implicit bool, auth string) (*fakeSMTP, *x509.CertPool) {
	cfg, pool := selfSigned(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{addr: ln.Addr().String(), tls: cfg, implicit: implicit, auth: auth}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f, pool
}

func (f *fakeSMTP) serve(c net.Conn) {
	defer c.Close()
	secure := false
	if f.implicit {
		c = tls.Server(c, f.tls)
		secure = true
	}
	r, w := bufio.NewReader(c), bufio.NewWriter(c)
	say := func(s string) { w.WriteString(s + "\r\n"); w.Flush() }
	read := func() string { l, _ := r.ReadString('\n'); return strings.TrimRight(l, "\r\n") }
	say("220 fake ESMTP")
	for {
		line := read()
		cmd := strings.ToUpper(strings.Fields(line + " x")[0])
		switch cmd {
		case "EHLO", "HELO":
			w.WriteString("250-fake\r\n")
			if !secure {
				w.WriteString("250-STARTTLS\r\n")
			}
			say("250 AUTH " + f.auth)
		case "STARTTLS":
			say("220 go ahead")
			tc := tls.Server(c, f.tls)
			if tc.Handshake() != nil {
				return
			}
			c, secure = tc, true
			r, w = bufio.NewReader(c), bufio.NewWriter(c)
		case "AUTH":
			parts := strings.Fields(line)
			if parts[1] == "XOAUTH2" {
				raw, _ := base64.StdEncoding.DecodeString(parts[2])
				fields := strings.Split(string(raw), "\x01")
				f.mu.Lock()
				f.user, f.pass = strings.TrimPrefix(fields[0], "user="), strings.TrimPrefix(fields[1], "auth=Bearer ")
				f.mu.Unlock()
			} else if parts[1] == "PLAIN" {
				raw, _ := base64.StdEncoding.DecodeString(parts[2])
				fields := strings.Split(string(raw), "\x00")
				f.mu.Lock()
				f.user, f.pass = fields[1], fields[2]
				f.mu.Unlock()
			} else {
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
				u, _ := base64.StdEncoding.DecodeString(read())
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
				p, _ := base64.StdEncoding.DecodeString(read())
				f.mu.Lock()
				f.user, f.pass = string(u), string(p)
				f.mu.Unlock()
			}
			f.mu.Lock()
			refuse := f.refuse
			f.mu.Unlock()
			if refuse != "" {
				say(refuse)
				continue
			}
			say("235 ok")
		case "MAIL":
			f.mu.Lock()
			f.from = line
			f.mu.Unlock()
			say("250 ok")
		case "RCPT":
			f.mu.Lock()
			f.rcpt = append(f.rcpt, line)
			f.mu.Unlock()
			say("250 ok")
		case "DATA":
			say("354 end with .")
			var b strings.Builder
			for {
				l := read()
				if l == "." {
					break
				}
				b.WriteString(l + "\r\n")
			}
			f.mu.Lock()
			f.data = b.String()
			f.mu.Unlock()
			say("250 queued")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func config(f *fakeSMTP, pool *x509.CertPool, security string) Config {
	host, port, _ := net.SplitHostPort(f.addr)
	p := 0
	for _, ch := range port {
		p = p*10 + int(ch-'0')
	}
	return Config{Host: host, Port: p, Security: security, Username: "me@example.com", Password: "secret",
		From: "imon <me@example.com>", To: []string{"boss@example.com", "Ops Team <ops@example.com>"},
		TLSConfig: &tls.Config{RootCAs: pool, ServerName: host}, Timeout: 5 * time.Second}
}

func TestSendStartTLSAndImplicitTLS(t *testing.T) {
	for _, c := range []struct {
		implicit bool
		security string
		auth     string
	}{{false, StartTLS, "PLAIN LOGIN"}, {true, TLS, "LOGIN"}} {
		f, pool := startFake(t, c.implicit, c.auth)
		msg := Message{Subject: "Informe de disponibilidad ✓", Text: "Hola\nline two",
			Attachments: []Attachment{{Name: "report.pdf", ContentType: "application/pdf", Data: []byte("%PDF-1.4 data")}}}
		if err := Send(config(f, pool, c.security), msg); err != nil {
			t.Fatal(c.security, err)
		}
		f.mu.Lock()
		if f.user != "me@example.com" || f.pass != "secret" || !strings.Contains(f.from, "<me@example.com>") || len(f.rcpt) != 2 {
			t.Fatalf("%s: %+v", c.security, f)
		}
		data := f.data
		f.mu.Unlock()
		m, err := mail.ReadMessage(strings.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		subject, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
		if subject != "Informe de disponibilidad ✓" || !strings.Contains(m.Header.Get("To"), "ops@example.com") {
			t.Fatal(subject, m.Header)
		}
		_, params, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
		mr := multipart.NewReader(m.Body, params["boundary"])
		text, _ := mr.NextPart()
		body, _ := io.ReadAll(text)
		att, _ := mr.NextPart()
		payload, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, att))
		if !strings.Contains(string(body), "Hola") || att.FileName() != "report.pdf" || string(payload) != "%PDF-1.4 data" {
			t.Fatalf("%q %q %q", body, att.FileName(), payload)
		}
	}
}

func TestLocalRelayWithoutEncryption(t *testing.T) {
	f, pool := startFake(t, false, "LOGIN")
	c := config(f, pool, None)
	c.Host = "localhost" // a local relay may be unencrypted ...
	if err := Send(c, Message{Subject: "x", Text: "y"}); err != nil {
		t.Fatal(err)
	}
}

func TestValidate(t *testing.T) {
	ok := Config{Host: "smtp.example.com", Port: 587, Security: StartTLS, From: "a@example.com", To: []string{"b@example.com"}}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []func(c *Config){
		func(c *Config) { c.Host = "" }, func(c *Config) { c.Port = 0 }, func(c *Config) { c.Security = "x" },
		func(c *Config) { c.From = "nope" }, func(c *Config) { c.To = nil }, func(c *Config) { c.To = []string{"x"} },
		func(c *Config) { c.Username = "u" },
	}
	for i, change := range bad {
		c := ok
		change(&c)
		if c.Validate() == nil {
			t.Fatal("accepted bad config", i)
		}
	}
	if got := ParseRecipients(" a@x.com, b@y.com;c@z.com\n"); len(got) != 3 || got[2] != "c@z.com" {
		t.Fatal(got)
	}
}

func TestReportMessage(t *testing.T) {
	s, _ := monitor.OpenStore(":memory:")
	s.AddSite("http://ref", monitor.KindReference)
	s.AddSite("http://site", monitor.KindUser)
	s.Record([]monitor.Result{{URL: "http://ref", Status: 200, Available: true, CheckedAt: "2024-03-01T10:00:00+00:00"},
		{URL: "http://site", Status: 500, CheckedAt: "2024-03-01T10:00:00+00:00"}}, "c1")
	a, _ := monitor.BuildAvailability(s, "", "2024-03-01", "2024-03-02", nil, time.Time{})
	m := ReportMessage(a, "key figures")
	if !strings.HasPrefix(m.Subject, "imon report - 2024-03-01") || !strings.Contains(m.Text, "key figures") || len(m.Attachments) != 2 ||
		!strings.HasPrefix(string(m.Attachments[0].Data), "%PDF") || !strings.HasPrefix(string(m.Attachments[1].Data), "category,") {
		t.Fatalf("%+v", m.Subject)
	}
	empty, _ := monitor.BuildAvailability(s, "", "2020-01-01", "2020-01-02", nil, time.Time{})
	if !NothingRecorded(empty) || NothingRecorded(a) || !strings.HasSuffix(ReportSubject(empty), ": no checks were recorded") {
		t.Fatal(ReportSubject(empty))
	}
}

func TestRefusesPasswordWithoutEncryption(t *testing.T) {
	remote := &smtp.ServerInfo{Name: "smtp.example.com", TLS: false, Auth: []string{"LOGIN", "PLAIN"}}
	if _, _, err := (&loginAuth{user: "u", pass: "p"}).Start(remote); err == nil {
		t.Fatal("LOGIN over an unencrypted remote connection")
	}
	if _, _, err := smtp.PlainAuth("", "u", "p", "smtp.example.com").Start(remote); err == nil {
		t.Fatal("PLAIN over an unencrypted remote connection")
	}
	remote.TLS = true
	if _, _, err := (&loginAuth{user: "u", pass: "p"}).Start(remote); err != nil {
		t.Fatal(err)
	}
}

func TestDue(t *testing.T) {
	loc := time.FixedZone("UTC-5", -5*3600)
	wed9 := time.Date(2026, 11, 25, 9, 0, 0, 0, loc) // a Wednesday
	e := monitor.EmailSettings{Schedule: "daily", Hour: 8}
	s, due := Due(e, wed9)
	if !due || s.Key != "2026-11-25" || s.Slug != "daily-2026-11-24" || s.Since != "2026-11-24T05:00:00+00:00" || s.Until != "2026-11-25T05:00:00+00:00" {
		t.Fatal(s, due)
	}
	if _, due := Due(e, wed9.Add(-2*time.Hour)); due {
		t.Fatal("before the hour")
	}
	e.LastSent = "2026-11-25"
	if _, due := Due(e, wed9); due {
		t.Fatal("sent twice")
	}
	w := monitor.EmailSettings{Schedule: "weekly", Hour: 8}
	s, due = Due(w, wed9) // missed on Monday: sent on Wednesday
	if !due || s.Key != "2026-W48" || s.Slug != "weekly-2026-11-16" || s.Since != "2026-11-16T05:00:00+00:00" || s.Until != "2026-11-23T05:00:00+00:00" {
		t.Fatal(s, due)
	}
	if _, due := Due(w, time.Date(2026, 11, 23, 7, 0, 0, 0, loc)); due {
		t.Fatal("Monday before the hour")
	}
	if _, due := Due(monitor.EmailSettings{}, wed9); due {
		t.Fatal("no schedule")
	}
}

func TestConfigFromAndPassword(t *testing.T) {
	e := monitor.EmailSettings{Host: "smtp.example.com", Port: 587, Security: StartTLS, Username: "u", From: "a@example.com", To: []string{"b@example.com"}}
	if err := SetPassword(&e, "secret"); err != nil {
		t.Fatal(err)
	}
	c, err := ConfigFrom(e)
	if err != nil || c.Password != "secret" {
		t.Fatal(c.Password, err)
	}
	t.Setenv("IMON_SMTP_PASSWORD", "from-env")
	if c, _ := ConfigFrom(e); c.Password != "from-env" {
		t.Fatal(c.Password)
	}
	if _, err := ConfigFrom(monitor.EmailSettings{}); err == nil {
		t.Fatal("unconfigured email accepted")
	}
}
