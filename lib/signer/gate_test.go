package signer

import (
	"bytes"
	"context"
	"errors"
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

// serveGate starts a gate in front of a socket and returns the client of the UI.
func serveGate(t *testing.T, socket string) (ui Client, stop func()) {
	gate, own := newIdentity(t), newIdentity(t)
	listener := must(net.Listen("tcp", "127.0.0.1:0"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- ServeGate(ctx, listener, socket, gate, []Pin{own.Pin}) }()
	stop = func() {
		if ctx.Err() == nil {
			cancel()
			if err := <-done; err != nil {
				t.Errorf("end: %v", err)
			}
		}
	}
	t.Cleanup(stop)
	return Client{Address: listener.Addr().String(), Own: own, Pins: []Pin{gate.Pin}}, stop
}

func TestGatePassesRequestsOn(t *testing.T) {
	a, web, _ := serve(t)
	ui, _ := serveGate(t, web.Socket)
	cert := parseCert(must(ui.Sign(request("alice", ecKey(), nil), 30)))
	must(0, cert.CheckSignatureFrom(a.cert))
	serial := FormatSerial(cert.SerialNumber)
	if got := revokedOn(a, must(ui.Revoke(serial))); !slices.Equal(got, []string{serial}) {
		t.Errorf("revoked %v", got)
	}
	if !bytes.Equal(must(ui.CRL()), must(web.CRL())) {
		t.Error("another list than over the socket")
	}
	if status := must(ui.Status()); status.CA != a.Status().CA || status.SignedToday != 1 {
		t.Errorf("%+v", status)
	}
	if _, err := ui.Sign(request("server", ecKey(), nil), 30); !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "belongs to the server") {
		t.Errorf("refused: %v", err)
	}
	a.mu.Lock()
	a.limits.MaxPerDay = 0
	a.mu.Unlock()
	if _, err := ui.Sign(request("bob", ecKey(), nil), 30); !errors.Is(err, ErrLimit) {
		t.Errorf("limit: %v", err)
	}
	if _, err := ui.SignServer(request("gateway", ecKey(), nil)); err == nil {
		t.Error("a certificate for a server")
	}
}

func TestGateForwardsOnlyFourRequests(t *testing.T) {
	socket, reached := filepath.Join(t.TempDir(), "s.sock"), make(chan string, 100)
	listener := must(net.Listen("unix", socket))
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached <- r.URL.Path + r.Header.Get("X-Test")
		answer(w, http.StatusOK, message{})
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	ui, _ := serveGate(t, socket)
	send := func(method, path, body string) int {
		_, transport := ui.transport()
		ask := must(http.NewRequest(method, "https://signer"+path, strings.NewReader(body)))
		ask.Header.Set("X-Test", "header")
		result := must((&http.Client{Transport: transport}).Do(ask))
		_ = result.Body.Close()
		return result.StatusCode
	}
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/sign-server", "{}", 404},
		{"GET", "/", "", 404},
		{"GET", "/crl/x", "", 404},
		{"DELETE", "/crl", "", 405},
		{"POST", "/sign", strings.Repeat("A", maxBody+1), 413},
	} {
		if status := send(c.method, c.path, c.body); status != c.status || len(reached) != 0 {
			t.Errorf("%s %s: %d, reached the signer: %d", c.method, c.path, status, len(reached))
		}
	}
	if status := send("GET", "/status?x=1", ""); status != 200 || <-reached != "/status" {
		t.Errorf("status %d, or more than the path is passed on", status)
	}
}

func TestGateWithoutSigner(t *testing.T) {
	ui, _ := serveGate(t, "/nowhere/s.sock")
	if _, err := ui.CRL(); !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrNotAccepted) || err.Error() != "the signer does not answer behind the gate" {
		t.Errorf("%v", err)
	}
}

func TestGateSurvivesSilentConnections(t *testing.T) {
	_, web, _ := serve(t)
	ui, _ := serveGate(t, web.Socket)
	var silent []net.Conn
	for range 2 * maxConnections {
		silent = append(silent, must(net.Dial("tcp", ui.Address)))
	}
	start := time.Now()
	for _, conn := range silent {
		must(0, conn.SetReadDeadline(start.Add(20*time.Second)))
		if _, err := conn.Read(make([]byte, 1)); errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatal("a silent connection stays open")
		}
	}
	if _, err := ui.Status(); err != nil {
		t.Errorf("after %v: %v", time.Since(start), err)
	}
}

func TestGateFinishesItsRequest(t *testing.T) {
	socket, begun := filepath.Join(t.TempDir(), "s.sock"), make(chan struct{})
	listener := must(net.Listen("unix", socket))
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(begun)
		time.Sleep(300 * time.Millisecond)
		answer(w, http.StatusOK, message{CRL: "list"})
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	ui, stop := serveGate(t, socket)
	result := make(chan string, 1)
	go func() {
		crl, err := ui.CRL()
		if err != nil {
			crl = []byte(err.Error())
		}
		result <- string(crl)
	}()
	<-begun
	stop()
	if got := <-result; got != "list" {
		t.Error(got)
	}
}

// Anybody who reaches the port can cause these lines.
func TestGateLogStaysSmall(t *testing.T) {
	var text bytes.Buffer
	log.SetOutput(&text)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	ui, stop := serveGate(t, "/nowhere/s.sock")
	foreign := Client{Address: ui.Address, Own: newIdentity(t), Pins: ui.Pins}
	for range 3 * maxLines {
		_, _ = foreign.Status()
	}
	stop()
	if lines := strings.Count(text.String(), "\n"); lines > maxLines+1 || !strings.Contains(text.String(), foreign.Own.Pin.String()) {
		t.Errorf("%d lines:\n%s", lines, text.String())
	}
}

func TestGateCommand(t *testing.T) {
	run := func(env map[string]string, args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := Main(args, func(name string) string { return env[name] }, strings.NewReader(""), &out, &errs)
		return code, out.String(), errs.String()
	}
	env := map[string]string{"GATE_DIR": t.TempDir(), "SIGNER_SOCKET": "/nowhere/s.sock", "GATE_LISTEN": "127.0.0.1:0"}
	code, out, errs := run(env, "gate", "fingerprint")
	pins, err := ParsePins(out)
	if code != 0 || err != nil || errs != "" {
		t.Fatalf("fingerprint: %d %q %q", code, out, errs)
	}
	for _, value := range []string{"", "sha256:12"} {
		env["GATE_CLIENT_PIN"] = value
		if code, _, errs := run(env, "gate"); code != 1 || !strings.Contains(errs, "GATE_CLIENT_PIN") || !strings.Contains(errs, pins[0].String()) {
			t.Errorf("pin %q: %d %s", value, code, errs)
		}
	}
	env["GATE_CLIENT_PIN"], env["GATE_LISTEN"] = pins[0].String(), "nowhere"
	if code, _, errs := run(env, "gate"); code != 1 || !strings.Contains(errs, "GATE_LISTEN") {
		t.Errorf("address: %d %s", code, errs)
	}
	for _, args := range [][]string{{"gate", "x"}, {"gate", "status", "x"}} {
		if code, _, _ := run(env, args...); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}

	// The health check goes through the port to the signer
	_, web, _ := serve(t)
	own := must(LoadIdentity(filepath.Join(env["GATE_DIR"], "tls.key")))
	for socket, want := range map[string]int{web.Socket: 0, "/nowhere/s.sock": 1} {
		listener := must(net.Listen("tcp", "127.0.0.1:0"))
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			done <- ServeGate(ctx, listener, socket, own, []Pin{newIdentity(t).Pin})
		}()
		env["GATE_LISTEN"] = listener.Addr().String()
		if code, _, errs := run(env, "gate", "status"); code != want {
			t.Errorf("health with %s: %d %s", socket, code, errs)
		}
		stop()
		must(0, <-done)
		if code, _, _ := run(env, "gate", "status"); code == 0 {
			t.Error("healthy without a gate")
		}
	}
}

// The start page waits for the state, so a machine that takes connections but stays silent must not hold it up.
func TestStatusDoesNotWaitLong(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "s.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	begin := time.Now()
	_, err = Client{Socket: socket}.Status()
	if waited := time.Since(begin); !errors.Is(err, ErrUnavailable) || waited > 3*time.Second {
		t.Errorf("%v after %v", err, waited)
	}
}
