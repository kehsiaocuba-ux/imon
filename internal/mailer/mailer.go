// Package mailer sends imon's reports by email through an SMTP server
// (Gmail, Outlook, a company mail server...), with the standard library only.
package mailer

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

// Security is how the connection to the server is protected.
const (
	StartTLS = "starttls" // plain connection upgraded with STARTTLS (usually port 587)
	TLS      = "tls"      // TLS from the start, "SSL" (usually port 465)
	None     = "none"     // no encryption (only for a relay on this computer or network)
)

// Config is how to reach the mail server and who receives the mails.
type Config struct {
	Host     string
	Port     int
	Security string
	Username string
	Password string
	// OAuthToken signs in with XOAUTH2 (an access token of a signed-in
	// account) instead of the password.
	OAuthToken string
	From       string
	To         []string
	// TLSConfig overrides the TLS settings (tests); nil verifies the server normally.
	TLSConfig *tls.Config
	Timeout   time.Duration
}

// Attachment is a file attached to a mail.
type Attachment struct {
	Name        string
	ContentType string
	Data        []byte
}

// Message is a mail to send.
type Message struct {
	Subject     string
	Text        string
	Attachments []Attachment
}

// ParseRecipients splits "a@x.com, b@y.com; c@z.com" into addresses.
func ParseRecipients(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Validate checks the configuration and explains what is missing.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Host) == "" {
		return errors.New("enter the address of the mail (SMTP) server, e.g. smtp.gmail.com")
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("the port must be a number from 1 to 65535 (usually 587, or 465 for SSL/TLS)")
	}
	switch c.Security {
	case StartTLS, TLS, None:
	default:
		return fmt.Errorf("unknown security %q", c.Security)
	}
	if _, err := mail.ParseAddress(c.From); err != nil {
		return fmt.Errorf("the sender address %q is not valid", c.From)
	}
	if len(c.To) == 0 {
		return errors.New("enter at least one recipient address")
	}
	for _, to := range c.To {
		if _, err := mail.ParseAddress(to); err != nil {
			return fmt.Errorf("the recipient address %q is not valid", to)
		}
	}
	if c.Username != "" && c.Password == "" && c.OAuthToken == "" {
		return errors.New("enter the password of the mail account (for Gmail: an app password)")
	}
	return nil
}

// Send delivers m to every recipient of c.
func Send(c Config, m Message) error {
	if err := c.Validate(); err != nil {
		return err
	}
	data, err := Build(c, m, time.Now())
	if err != nil {
		return err
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	tlsConfig := c.TLSConfig
	if tlsConfig == nil {
		tlsConfig = &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}
		if isLocal(c.Host) {
			// a program on this computer (Proton Mail Bridge) with its own
			// certificate: the connection never leaves the computer
			tlsConfig.InsecureSkipVerify = true //nolint:gosec
		}
	}
	dialer := &net.Dialer{Timeout: timeout}
	var conn net.Conn
	if c.Security == TLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("cannot connect to %s: %w", addr, err)
	}
	conn.SetDeadline(time.Now().Add(2 * timeout)) //nolint:errcheck // best effort
	client, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("the mail server did not answer properly: %w", err)
	}
	defer client.Close()
	if c.Security == StartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS: choose SSL/TLS (port 465) or check the port")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("secure connection (STARTTLS) failed: %w", err)
		}
	}
	if c.Username != "" {
		ok, mechanisms := client.Extension("AUTH")
		if !ok {
			return errors.New("the mail server does not accept a user name and password on this connection")
		}
		var auth smtp.Auth
		switch {
		case c.OAuthToken != "":
			if !strings.Contains(strings.ToUpper(mechanisms), "XOAUTH2") {
				return errors.New("the mail server does not accept a signed-in account (XOAUTH2): use an app password")
			}
			auth = &xoauth2Auth{user: c.Username, token: c.OAuthToken, host: c.Host}
		case strings.Contains(strings.ToUpper(mechanisms), "PLAIN"):
			auth = smtp.PlainAuth("", c.Username, c.Password, c.Host)
		case strings.Contains(strings.ToUpper(mechanisms), "LOGIN"):
			auth = &loginAuth{user: c.Username, pass: c.Password, host: c.Host}
		default:
			return fmt.Errorf("the mail server only offers %s sign-in, which imon does not support", mechanisms)
		}
		if err := client.Auth(auth); err != nil {
			return &AuthError{Host: c.Host, User: c.Username, OAuth: c.OAuthToken != "", Err: err}
		}
	}
	from, _ := mail.ParseAddress(c.From)
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("the server refused the sender %s: %w", from.Address, err)
	}
	for _, to := range c.To {
		a, _ := mail.ParseAddress(to)
		if err := client.Rcpt(a.Address); err != nil {
			return fmt.Errorf("the server refused the recipient %s: %w", a.Address, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("the server did not accept the mail: %w", err)
	}
	return client.Quit()
}

// AuthError: the mail server refused the user name and password (or the
// signed-in account). Sending again with the same password does not help and
// can get the account blocked for a while (Yahoo: "too many bad auth
// attempts"), so imon does not retry it automatically.
type AuthError struct {
	Host, User string
	OAuth      bool
	Err        error // the server's answer
}

func (e *AuthError) Unwrap() error { return e.Err }

func (e *AuthError) Error() string {
	if e.OAuth {
		return fmt.Sprintf("the mail server refused the signed-in account: sign in again (%v)", e.Err)
	}
	return fmt.Sprintf("the mail server refused the email address or the password: most email services need an app password, "+
		"not your normal password (%v)", e.Err)
}

// xoauth2Auth signs in with an access token (Google, Microsoft and Yahoo SMTP).
type xoauth2Auth struct{ user, token, host string }

func (a *xoauth2Auth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS && !isLocal(server.Name) {
		return "", nil, errors.New("refusing to send the sign-in over an unencrypted connection")
	}
	return "XOAUTH2", []byte("user=" + a.user + "\x01auth=Bearer " + a.token + "\x01\x01"), nil
}

func (a *xoauth2Auth) Next(fromServer []byte, more bool) ([]byte, error) {
	if more { // the server explains the refusal: answer empty to get the final error
		return []byte{}, nil
	}
	return nil, nil
}

// loginAuth is the LOGIN mechanism (Outlook / Microsoft 365 and others).
type loginAuth struct {
	user, pass, host string
	step             int
}

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS && !isLocal(server.Name) {
		return "", nil, errors.New("refusing to send the password over an unencrypted connection")
	}
	a.step = 0
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	a.step++
	prompt := strings.ToLower(strings.TrimSpace(string(fromServer)))
	switch {
	case strings.HasPrefix(prompt, "user"):
		return []byte(a.user), nil
	case strings.HasPrefix(prompt, "pass"):
		return []byte(a.pass), nil
	case a.step == 1:
		return []byte(a.user), nil
	case a.step == 2:
		return []byte(a.pass), nil
	}
	return nil, fmt.Errorf("unexpected sign-in question %q", prompt)
}

func isLocal(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Build renders the MIME message (text body + attachments).
func Build(c Config, m Message, now time.Time) ([]byte, error) {
	var buf bytes.Buffer
	header := func(k, v string) { fmt.Fprintf(&buf, "%s: %s\r\n", k, v) }
	from, err := mail.ParseAddress(c.From)
	if err != nil {
		return nil, err
	}
	var to []string
	for _, t := range c.To {
		a, err := mail.ParseAddress(t)
		if err != nil {
			return nil, err
		}
		to = append(to, a.String())
	}
	id := make([]byte, 12)
	rand.Read(id) //nolint:errcheck // crypto/rand does not fail
	domain := "imon.local"
	if at := strings.LastIndex(from.Address, "@"); at >= 0 {
		domain = from.Address[at+1:]
	}
	header("From", from.String())
	header("To", strings.Join(to, ", "))
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", "<"+hex.EncodeToString(id)+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("X-Mailer", "imon")
	mw := multipart.NewWriter(&buf)
	header("Content-Type", `multipart/mixed; boundary="`+mw.Boundary()+`"`)
	buf.WriteString("\r\n")

	part, err := mw.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/plain; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return nil, err
	}
	qp := quotedprintable.NewWriter(part)
	qp.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(m.Text, "\r\n", "\n"), "\n", "\r\n"))) //nolint:errcheck
	qp.Close()

	for _, a := range m.Attachments {
		name := mime.QEncoding.Encode("utf-8", a.Name)
		part, err := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {fmt.Sprintf("%s; name=%q", a.ContentType, name)},
			"Content-Disposition":       {fmt.Sprintf("attachment; filename=%q", name)},
			"Content-Transfer-Encoding": {"base64"},
		})
		if err != nil {
			return nil, err
		}
		enc := base64.StdEncoding.EncodeToString(a.Data)
		for len(enc) > 76 {
			part.Write([]byte(enc[:76] + "\r\n")) //nolint:errcheck
			enc = enc[76:]
		}
		part.Write([]byte(enc + "\r\n")) //nolint:errcheck
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
