package lib

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/beego/beego/v2/server/web"
)

// Mailer sends messages through the mail server of the configuration.
type Mailer struct {
	Host, Port, User, Password, From string
	TLS                              string // starttls, tls or none

	roots   *x509.CertPool // instead of those of the system, for tests
	timeout time.Duration
}

// NewMailer returns nil if no mail server is configured.
func NewMailer() *Mailer {
	setting := func(name string) string { return strings.TrimSpace(web.AppConfig.DefaultString(name, "")) }
	m := &Mailer{Host: setting("SmtpHost"), Port: setting("SmtpPort"), User: setting("SmtpUser"),
		Password: web.AppConfig.DefaultString("SmtpPassword", ""), From: setting("SmtpFrom"), TLS: strings.ToLower(setting("SmtpTLS"))}
	if m.Host == "" {
		return nil
	}
	return m
}

// Send delivers a text message to one address. It never sends the password without encryption.
func (m *Mailer) Send(to, subject, text string) error {
	mode := cmp.Or(m.TLS, "starttls")
	if mode != "starttls" && mode != "tls" && mode != "none" {
		return fmt.Errorf("SmtpTLS is %q instead of starttls, tls or none", m.TLS)
	}
	if mode == "none" && m.User != "" {
		return errors.New("SmtpUser needs SmtpTLS starttls or tls, the password would be readable")
	}
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return fmt.Errorf("SmtpFrom: %w", err)
	}
	recipient, err := mail.ParseAddress(to)
	if err != nil {
		return err
	}

	timeout := cmp.Or(m.timeout, 10*time.Second)
	port := cmp.Or(m.Port, map[string]string{"starttls": "587", "tls": "465", "none": "25"}[mode])
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(m.Host, port), timeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	config := &tls.Config{ServerName: m.Host, RootCAs: m.roots}
	if mode == "tls" {
		conn = tls.Client(conn, config)
	}
	client, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return err
	}
	if mode == "starttls" {
		if err := client.StartTLS(config); err != nil {
			return err
		}
	}
	if m.User != "" {
		if err := client.Auth(smtp.PlainAuth("", m.User, m.Password, m.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(recipient.Address); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(message(from, recipient, subject, text)); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	_ = client.Quit() // the server has accepted the message
	return nil
}

func message(from, to *mail.Address, subject, text string) []byte {
	var body bytes.Buffer
	_, domain, _ := strings.Cut(from.Address, "@")
	for _, header := range [][2]string{
		{"From", from.String()}, {"To", to.String()}, {"Subject", mime.QEncoding.Encode("utf-8", subject)},
		{"Date", time.Now().Format(time.RFC1123Z)}, {"Message-ID", "<" + rand.Text() + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"}, {"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"}, {"Content-Transfer-Encoding", "quoted-printable"},
	} {
		body.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	body.WriteString("\r\n")
	writer := quotedprintable.NewWriter(&body)
	_, _ = writer.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n")))
	_ = writer.Close()
	return body.Bytes()
}
