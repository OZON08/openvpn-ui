package signer

import (
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newIdentity(t *testing.T) Identity {
	return must(LoadIdentity(filepath.Join(t.TempDir(), "tls.key")))
}

func TestIdentityStaysTheSame(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tls.key")
	first := must(LoadIdentity(path))
	if info := must(os.Stat(path)); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	if again := must(LoadIdentity(path)); again.Pin != first.Pin {
		t.Error("another key after a new start")
	}
	if newIdentity(t).Pin == first.Pin {
		t.Error("everybody has the same key")
	}
	for name, text := range map[string]string{"empty": "", "damaged": "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"} {
		must(0, os.WriteFile(path, []byte(text), 0o600))
		if _, err := LoadIdentity(path); err == nil || string(must(os.ReadFile(path))) != text {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := LoadIdentity(filepath.Join(t.TempDir(), "missing", "tls.key")); err == nil {
		t.Error("no directory")
	}
}

func TestParsePins(t *testing.T) {
	a, b := newIdentity(t).Pin, newIdentity(t).Pin
	if pins := must(ParsePins(a.String())); len(pins) != 1 || pins[0] != a {
		t.Errorf("one: %v", pins)
	}
	if pins := must(ParsePins(" " + strings.ToUpper(a.String()) + " ,\t" + b.String() + "\n")); len(pins) != 2 || pins[0] != a || pins[1] != b {
		t.Errorf("two: %v", pins)
	}
	for _, text := range []string{"", " ", ",", a.String() + ",", a.String()[:70], a.String() + "0", a.String()[7:], "sha256:" + strings.Repeat("g", 64),
		"sha1:" + strings.Repeat("0", 64), strings.Join([]string{a.String(), a.String(), b.String()}, ",")} {
		if pins, err := ParsePins(text); err == nil {
			t.Errorf("%q: %v", text, pins)
		}
	}
}

// pinnedServer counts the requests that reach it.
func pinnedServer(t *testing.T, own Identity, pins ...Pin) (address string, calls *atomic.Int32) {
	calls = new(atomic.Int32)
	listener := must(net.Listen("tcp", "127.0.0.1:0"))
	server := &http.Server{ErrorLog: log.New(io.Discard, "", 0), Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		answer(w, http.StatusOK, Status{MaxPerDay: 7})
	})}
	go func() { _ = server.Serve(tls.NewListener(listener, own.tlsConfig(pins))) }()
	t.Cleanup(func() { _ = server.Close() })
	return listener.Addr().String(), calls
}

func TestOnlyPinnedKeysConnect(t *testing.T) {
	gate, ui, other := newIdentity(t), newIdentity(t), newIdentity(t)
	address, calls := pinnedServer(t, gate, ui.Pin, other.Pin)
	for name, own := range map[string]Identity{"first pin": ui, "second pin": other} {
		if status, err := (Client{Address: address, Own: own, Pins: []Pin{gate.Pin}}).Status(); err != nil || status.MaxPerDay != 7 {
			t.Errorf("%s: %+v %v", name, status, err)
		}
	}
	if _, err := (Client{Address: address, Own: ui, Pins: []Pin{other.Pin, gate.Pin}}).Status(); err != nil {
		t.Errorf("two pins of the client: %v", err)
	}
	calls.Store(0)

	_, err := Client{Address: address, Own: ui, Pins: []Pin{other.Pin}}.Status()
	var wrong *WrongPinError
	if !errors.As(err, &wrong) || wrong.Seen != gate.Pin {
		t.Errorf("foreign gate: %v", err)
	}
	if _, err := (Client{Address: address, Own: ui}).Status(); !errors.As(err, &wrong) {
		t.Errorf("without a pin: %v", err)
	}
	if _, err := (Client{Address: address, Own: newIdentity(t), Pins: []Pin{gate.Pin}}).Status(); !errors.Is(err, ErrUnavailable) || !errors.Is(err, ErrNotAccepted) {
		t.Errorf("foreign client: %v", err)
	}
	for name, config := range map[string]*tls.Config{
		"no certificate": {InsecureSkipVerify: true},
		"TLS 1.2":        {InsecureSkipVerify: true, Certificates: []tls.Certificate{ui.cert}, MaxVersion: tls.VersionTLS12},
	} {
		client := http.Client{Timeout: time.Second, Transport: &http.Transport{TLSClientConfig: config}}
		if answer, err := client.Get("https://" + address); err == nil {
			_ = answer.Body.Close()
			t.Errorf("%s connects", name)
		}
	}
	if calls.Load() != 0 {
		t.Errorf("%d requests reached the server", calls.Load())
	}
}

func TestAServerWithoutPinsAcceptsNobody(t *testing.T) {
	gate, ui := newIdentity(t), newIdentity(t)
	address, calls := pinnedServer(t, gate)
	if _, err := (Client{Address: address, Own: ui, Pins: []Pin{gate.Pin}}).Status(); err == nil || calls.Load() != 0 {
		t.Errorf("connected: %v", err)
	}
}
