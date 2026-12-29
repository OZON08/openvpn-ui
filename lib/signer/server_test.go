package signer

import (
	"bytes"
	"context"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// serve starts a signer and returns clients for the web process and for the administrator.
func serve(t *testing.T) (a *Authority, web, admin Client) {
	a, dir := newAuthority(t)
	web, admin = Client{Socket: filepath.Join(t.TempDir(), "s.sock")}, Client{Socket: filepath.Join(dir, "admin.sock")}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, a, web.Socket, admin.Socket) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Errorf("end: %v", err)
		}
	})
	for range 100 {
		if _, err := web.Status(); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return a, web, admin
}

func TestService(t *testing.T) {
	a, web, _ := serve(t)
	cert := parseCert(must(web.Sign(request("alice", ecKey(), nil), 30)))
	must(0, cert.CheckSignatureFrom(a.cert))
	serial := FormatSerial(cert.SerialNumber)
	if got := revokedOn(a, must(web.Revoke(serial))); !slices.Equal(got, []string{serial}) {
		t.Errorf("revoked %v", got)
	}
	if got := revokedOn(a, must(web.CRL())); !slices.Equal(got, []string{serial}) {
		t.Errorf("list %v", got)
	}
	if status := must(web.Status()); status.SignedToday != 1 || status.MaxPerDay != 50 || status.CRLEnds.IsZero() || status.CA != a.Status().CA {
		t.Errorf("%+v", status)
	}
}

func TestErrorsKeepTheirMeaning(t *testing.T) {
	a, web, _ := serve(t)
	if _, err := web.Sign(request("server", ecKey(), nil), 30); !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "belongs to the server") {
		t.Errorf("refused: %v", err)
	}
	if _, err := web.Revoke("xyz"); !errors.Is(err, ErrRefused) {
		t.Errorf("serial: %v", err)
	}
	a.mu.Lock()
	a.limits.MaxPerDay = 0
	a.mu.Unlock()
	if _, err := web.Sign(request("alice", ecKey(), nil), 30); !errors.Is(err, ErrLimit) {
		t.Errorf("limit: %v", err)
	}
	must(0, os.Remove(ledgerPath(a.dir)))
	must(0, os.Mkdir(ledgerPath(a.dir), 0o700))
	_, err := web.Revoke("0A")
	if err == nil || errors.Is(err, ErrRefused) || errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), a.dir) {
		t.Errorf("internal error: %v", err)
	}
}

func raw(web Client, method, path, body string) (int, string) {
	client := http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return net.Dial("unix", web.Socket) }}}
	answer := must(client.Do(must(http.NewRequest(method, "http://signer"+path, strings.NewReader(body)))))
	defer func() { _ = answer.Body.Close() }()
	return answer.StatusCode, string(must(io.ReadAll(answer.Body)))
}

func TestOnlyFourRequests(t *testing.T) {
	a, web, _ := serve(t)
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/", "", 404},
		{"GET", "/ca.key", "", 404},
		{"GET", "/../ca.key", "", 404},
		{"GET", "/sign", "", 405},
		{"DELETE", "/crl", "", 405},
		{"POST", "/sign-server", "{}", 404},
		{"POST", "/sign", "no json", 400},
		{"POST", "/sign", `{"csr":"x","days":30,"ca":true}`, 400},
		{"POST", "/revoke", `{"serial":"0A"}{"serial":"0B"}`, 400},
		{"POST", "/sign", `{"csr":"` + strings.Repeat("A", 70000) + `"}`, 413},
	} {
		status, body := raw(web, c.method, c.path, c.body)
		if c.path == "/../ca.key" && status == 307 {
			status = 404 // the path is cleaned
		}
		if status != c.status || strings.Contains(body, "PRIVATE") {
			t.Errorf("%s %s: %d %s", c.method, c.path, status, body)
		}
	}
	if len(a.revoked) != 0 {
		t.Error("a wrong request has an effect")
	}
}

// The health check asks every 30 seconds.
func TestLogShowsOnlyChangesAndErrors(t *testing.T) {
	var text bytes.Buffer
	log.SetOutput(&text)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	_, web, _ := serve(t)
	must(web.Status())
	must(web.CRL())
	if text.Len() != 0 {
		t.Errorf("log: %s", text.String())
	}
	must(web.Revoke("0A"))
	_, _ = web.Revoke("xyz")
	if got := text.String(); strings.Count(got, "\n") != 2 || !strings.Contains(got, "/revoke: done") || !strings.Contains(got, "refused") {
		t.Errorf("log: %s", got)
	}
}

func TestSockets(t *testing.T) {
	_, web, admin := serve(t)
	for path, mode := range map[string]os.FileMode{web.Socket: 0o660, admin.Socket: 0o600} {
		if info := must(os.Stat(path)); info.Mode().Perm() != mode {
			t.Errorf("%s: %v", path, info.Mode())
		}
	}
}

func TestServeReplacesOnlySockets(t *testing.T) {
	a, dir := newAuthority(t)
	left := filepath.Join(t.TempDir(), "s.sock")
	listener := must(net.Listen("unix", left))
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	must(0, listener.Close())
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if err := Serve(ctx, a, left, filepath.Join(dir, "admin.sock")); err != nil {
		t.Errorf("a socket of the former start: %v", err)
	}
	if err := Serve(ctx, a, filepath.Join(dir, "ca.crt"), filepath.Join(dir, "admin.sock")); err == nil {
		t.Error("a file is replaced")
	}
	must(os.Stat(filepath.Join(dir, "ca.crt")))
}

func TestUnavailable(t *testing.T) {
	silent := filepath.Join(t.TempDir(), "s.sock")
	listener := must(net.Listen("unix", silent))
	defer func() { _ = listener.Close() }()
	for name, client := range map[string]Client{"stopped": {Socket: "/nowhere/s.sock"}, "silent": {Socket: silent}} {
		start := time.Now()
		if _, err := client.CRL(); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: %v", name, err)
		}
		if time.Since(start) > 6*time.Second {
			t.Errorf("%s: waits %v", name, time.Since(start))
		}
	}
}

func TestServerCertificate(t *testing.T) {
	a, web, admin := serve(t)
	csr := request("gateway", ecKey(), func(r *x509.CertificateRequest) { r.Subject = pkix.Name{CommonName: "gateway"} })
	if _, err := web.SignServer(csr); err == nil {
		t.Fatal("the web process gets a certificate for a server")
	}
	cert := parseCert(must(admin.SignServer(csr)))
	if !slices.Equal(cert.ExtKeyUsage, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}) || cert.IsCA ||
		cert.KeyUsage != x509.KeyUsageDigitalSignature|x509.KeyUsageKeyEncipherment {
		t.Errorf("usage %v %v", cert.ExtKeyUsage, cert.KeyUsage)
	}
	if days := time.Until(cert.NotAfter).Hours() / 24; days < 824 || days > 826 {
		t.Errorf("%v days", days)
	}
	if _, err := web.Sign(csr, 30); !errors.Is(err, ErrRefused) {
		t.Errorf("a client gets the name of the server: %v", err)
	}
	if a.Status().SignedToday != 0 {
		t.Error("counts as a client")
	}
	if !must(Open(a.dir, limits)).isServer("gateway") {
		t.Error("the name is forgotten after a new start")
	}
	// The administrator is not stopped by requests of the web process
	a.mu.Lock()
	a.limits.MaxPerDay = 0
	a.mu.Unlock()
	must(admin.SignServer(csr))
}

func TestCommand(t *testing.T) {
	run := func(env map[string]string, input string, args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := Main(args, func(name string) string { return env[name] }, strings.NewReader(input), &out, &errs)
		return code, out.String(), errs.String()
	}
	pki, dir := newPKI(t), t.TempDir()
	env := map[string]string{"SIGNER_DIR": dir, "SIGNER_SOCKET": filepath.Join(t.TempDir(), "s.sock")}
	if code, _, errs := run(env, ""); code == 0 || !strings.Contains(errs, "import") {
		t.Errorf("start without authority: %d %s", code, errs)
	}
	code, out, errs := run(env, "", "import", pki)
	if code != 0 || !strings.Contains(out, "2 revoked") || !strings.Contains(out, "ca.key") {
		t.Errorf("import: %d %s %s", code, out, errs)
	}
	if code, _, _ := run(env, "", "import", pki); code == 0 {
		t.Error("second import")
	}
	for _, args := range [][]string{{"import"}, {"export"}, {"status", "x"}} {
		if code, _, errs := run(env, "", args...); code != 2 || !strings.Contains(errs, "sign-server") {
			t.Errorf("%v: %d %s", args, code, errs)
		}
	}
	for _, value := range []string{"many", "0", "-1", "99999999"} {
		if code, _, errs := run(map[string]string{"SIGNER_DIR": dir, "SIGNER_MAX_DAYS": value}, ""); code == 0 || !strings.Contains(errs, "SIGNER_MAX_DAYS") {
			t.Errorf("limit %s: %d %s", value, code, errs)
		}
	}
	if code, _, _ := run(env, "", "status"); code == 0 {
		t.Error("status without a signer")
	}

	unlock := must(lock(dir))
	defer unlock()
	a := must(Open(dir, limits))
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, a, env["SIGNER_SOCKET"], filepath.Join(dir, "admin.sock")) }()
	for range 100 {
		if code, _, _ = run(env, "", "status"); code == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if code != 0 {
		t.Error("status fails")
	}
	if code, _, errs := run(env, ""); code == 0 || !strings.Contains(errs, "runs already") {
		t.Errorf("second signer: %d %s", code, errs)
	}
	if code, out, _ := run(env, string(request("gateway", ecKey(), nil)), "sign-server"); code != 0 || !strings.HasPrefix(out, "-----BEGIN CERTIFICATE") {
		t.Errorf("sign-server: %d %s", code, out)
	}
	if code, out, _ := run(env, "nonsense", "sign-server"); code == 0 || out != "" {
		t.Errorf("sign-server without request: %d %s", code, out)
	}
	stop()
	must(0, <-done)
}
