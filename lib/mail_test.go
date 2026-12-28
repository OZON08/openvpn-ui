package lib

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// smtpServer accepts one connection and returns what the client sent.
func smtpServer(t *testing.T, mode string) (port string, pool *x509.CertPool, received chan string) {
	t.Helper()
	web := httptest.NewTLSServer(nil) // only for its certificate
	t.Cleanup(web.Close)
	pool = x509.NewCertPool()
	pool.AddCert(web.Certificate())
	config := &tls.Config{Certificates: web.TLS.Certificates}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	received = make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		if mode == "silent" {
			_, _ = io.Copy(io.Discard, conn)
			return
		}
		if mode == "tls" {
			conn = tls.Server(conn, config)
		}
		var all strings.Builder
		defer func() { received <- all.String() }()
		reader, data := bufio.NewReader(conn), false
		reply := func(text string) { _, _ = io.WriteString(conn, text+"\r\n") }
		reply("220 test")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			all.WriteString(line)
			switch command := strings.ToUpper(strings.TrimSpace(line)); {
			case data:
				if command == "." {
					data = false
					reply("250 ok")
				}
			case strings.HasPrefix(command, "EHLO"):
				if mode == "starttls" {
					reply("250-test\r\n250-STARTTLS\r\n250 AUTH PLAIN")
				} else {
					reply("250-test\r\n250 AUTH PLAIN")
				}
			case command == "STARTTLS" && mode == "starttls":
				reply("220 go")
				conn = tls.Server(conn, config)
				reader = bufio.NewReader(conn)
				all.WriteString("(encrypted)\n")
			case strings.HasPrefix(command, "AUTH"):
				reply("235 ok")
			case command == "DATA":
				data = true
				reply("354 go")
			case command == "QUIT":
				reply("221 bye")
				return
			default:
				reply("250 ok")
			}
		}
	}()
	_, port, _ = net.SplitHostPort(listener.Addr().String())
	return port, pool, received
}

func TestMailIsSentEncrypted(t *testing.T) {
	for _, mode := range []string{"starttls", "tls"} {
		port, pool, received := smtpServer(t, mode)
		m := &Mailer{Host: "127.0.0.1", Port: port, User: "user", Password: "pass", From: "OpenVPN UI <ui@example.org>", TLS: mode, roots: pool}
		if err := m.Send("alice@example.org", "Prüfung", "Ihr Code für die Anmeldung: 123456"); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		text := <-received
		if mode == "starttls" && strings.Index(text, "(encrypted)") > strings.Index(text, "AUTH PLAIN") {
			t.Errorf("the password was sent before the encryption:\n%s", text)
		}
		if !strings.Contains(text, "MAIL FROM:<ui@example.org>") || !strings.Contains(text, "RCPT TO:<alice@example.org>") {
			t.Errorf("%s: wrong envelope:\n%s", mode, text)
		}
		message, err := mail.ReadMessage(strings.NewReader(text[strings.Index(text, "DATA\r\n")+6:]))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(quotedprintable.NewReader(message.Body))
		if !strings.Contains(string(body), "Ihr Code für die Anmeldung: 123456") || message.Header.Get("Message-Id") == "" {
			t.Errorf("%s: header %v, body %q", mode, message.Header, body)
		}
		if _, err := message.Header.Date(); err != nil {
			t.Error(err)
		}
	}
}

func TestMailRefusesUnsafeSettings(t *testing.T) {
	port, _, _ := smtpServer(t, "starttls")
	if err := (&Mailer{Host: "127.0.0.1", Port: port, From: "ui@example.org", TLS: "starttls"}).Send("a@example.org", "s", "b"); err == nil {
		t.Error("an unknown certificate is accepted")
	}
	port, pool, _ := smtpServer(t, "none")
	if err := (&Mailer{Host: "127.0.0.1", Port: port, From: "ui@example.org", TLS: "starttls", roots: pool}).Send("a@example.org", "s", "b"); err == nil {
		t.Error("the mail is sent although the server has no STARTTLS")
	}
	for _, m := range []*Mailer{
		{Host: "127.0.0.1", Port: port, User: "user", Password: "pass", From: "ui@example.org", TLS: "none"},
		{Host: "127.0.0.1", Port: port, From: "ui@example.org", TLS: "startls"},
	} {
		if err := m.Send("a@example.org", "s", "b"); err == nil {
			t.Errorf("accepted: %+v", m)
		}
	}
	m := &Mailer{Host: "127.0.0.1", Port: port, From: "ui@example.org", TLS: "none"}
	for _, to := range []string{"", "alice", "a@example.org\r\nBcc: b@example.org", "a@example.org, b@example.org"} {
		if err := m.Send(to, "s", "b"); err == nil {
			t.Errorf("address %q is accepted", to)
		}
	}
}

func TestMailWithoutAnswerEnds(t *testing.T) {
	port, _, _ := smtpServer(t, "silent")
	m := &Mailer{Host: "127.0.0.1", Port: port, From: "ui@example.org", TLS: "none", timeout: 100 * time.Millisecond}
	start := time.Now()
	if err := m.Send("a@example.org", "s", "b"); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("error %v after %s", err, time.Since(start))
	}
}
