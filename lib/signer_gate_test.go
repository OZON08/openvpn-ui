package lib

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OZON08/openvpn-ui/lib/signer"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/server/web"
)

func identity(t *testing.T) signer.Identity {
	own, err := signer.LoadIdentity(filepath.Join(t.TempDir(), "tls.key"))
	if err != nil {
		t.Fatal(err)
	}
	return own
}

// useGate connects s over TLS to a gate in front of socket.
func (s *signerPKI) useGate(socket string) {
	gate, own := identity(s.t), identity(s.t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	s.must(err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- signer.ServeGate(ctx, listener, socket, gate, []signer.Pin{own.Pin}) }()
	s.t.Cleanup(func() { cancel(); <-done })
	s.Client = signer.Client{Address: listener.Addr().String(), Own: own, Pins: []signer.Pin{gate.Pin}}
}

// files lists the PKI after a certificate was created, renewed and revoked. Serials are left out.
func filesOfALife(s *signerPKI) []string {
	var steps []string
	s.must(s.Issue("carol", "30", s.script(&steps, "carol")))
	former := s.serial("issued/carol.crt")
	s.must(s.Renew("carol", "10.0.70.5", former, "none"))
	current := s.serial("issued/carol.crt")
	s.must(s.Revoke("carol", former, "none"))
	s.must(s.Issue("dave", "30", s.script(&steps, "dave")))
	if !s.onList(former) || s.onList(current) {
		s.t.Errorf("revoked %s", s.revoked())
	}
	names := map[string]bool{}
	s.must(filepath.WalkDir(filepath.Join(s.dir, "pki"), func(path string, entry fs.DirEntry, err error) error {
		names[strings.NewReplacer(s.dir, "", former, "FORMER").Replace(path)] = true
		return err
	}))
	return slices.Sorted(maps.Keys(names))
}

func TestBothWaysLeaveTheSameFiles(t *testing.T) {
	socket := filesOfALife(newSigner(t))
	s := newSigner(t)
	s.useGate(s.Socket)
	if gate := filesOfALife(s); !slices.Equal(socket, gate) {
		t.Errorf("socket %v\ngate %v", socket, gate)
	}
}

// loseAnswers does what is asked, but the answer to path never arrives.
func (s *signerPKI) loseAnswers(path string) {
	real, lossy := s.Socket, filepath.Join(s.t.TempDir(), "s.sock")
	listener, err := net.Listen("unix", lossy)
	s.must(err)
	to := &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return net.Dial("unix", real) }}}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ask, _ := http.NewRequest(r.Method, "http://signer"+r.URL.Path, r.Body)
		answer, err := to.Do(ask)
		if err != nil || r.URL.Path == path {
			panic(http.ErrAbortHandler)
		}
		defer func() { _ = answer.Body.Close() }()
		w.WriteHeader(answer.StatusCode)
		_, _ = io.Copy(w, answer.Body)
	})}
	go func() { _ = server.Serve(listener) }()
	s.t.Cleanup(func() { _ = server.Close() })
	s.useGate(lossy)
}

func TestLostAnswers(t *testing.T) {
	s := newSigner(t)
	socket, index := s.Client, s.read("pki/index.txt")
	var steps []string
	s.loseAnswers("/sign")
	if err := s.Issue("carol", "30", s.script(&steps, "carol")); !errors.Is(err, signer.ErrUnavailable) {
		t.Errorf("sign: %v", err)
	}
	if status, err := socket.Status(); err != nil || status.SignedToday != 1 {
		t.Fatalf("the signer has not signed: %+v %v", status, err)
	}
	if s.exists("pki/private/carol.key") || s.exists("pki/issued/carol.crt") || s.read("pki/index.txt") != index {
		t.Error("something is left behind")
	}
	s.Client = socket
	s.must(s.Issue("carol", "30", s.script(&steps, "carol")))

	serial := s.serial("issued/carol.crt")
	s.loseAnswers("/revoke")
	if err := s.Revoke("carol", serial, "none"); !errors.Is(err, signer.ErrUnavailable) || !s.exists("pki/issued/carol.crt") {
		t.Errorf("revoke: %v", err)
	}
	s.Client = socket
	s.must(s.Revoke("carol", serial, "none"))
	if !s.onList(serial) {
		t.Errorf("revoked %s", s.revoked())
	}
}

// signerSettings sets what is given and empties the others.
func signerSettings(t *testing.T, values map[string]string) {
	for _, name := range []string{"SignerSocket", "SignerAddress", "SignerPin"} {
		former := web.AppConfig.DefaultString(name, "")
		t.Cleanup(func() { _ = web.AppConfig.Set(name, former) })
		_ = web.AppConfig.Set(name, values[name])
	}
	dbPath := web.AppConfig.DefaultString("dbPath", "")
	t.Cleanup(func() { _ = web.AppConfig.Set("dbPath", dbPath) })
	_ = web.AppConfig.Set("dbPath", filepath.Join(t.TempDir(), "data.db"))
}

func TestSignerSettings(t *testing.T) {
	pin := identity(t).Pin.String()
	signerSettings(t, map[string]string{"SignerAddress": " 10.0.50.10:8443 ", "SignerPin": pin})
	a, ok := CurrentAuthority().(SignerAuthority)
	if !ok || !UsesSigner() || a.Address != "10.0.50.10:8443" || a.Socket != "" || len(a.Pins) != 1 || a.Pins[0].String() != pin {
		t.Fatalf("%+v", CurrentAuthority())
	}
	if again := CurrentAuthority().(SignerAuthority); again.Own.Pin != a.Own.Pin || a.Own.Pin == (signer.Pin{}) {
		t.Error("the UI has no key of its own, or a new one each time")
	}

	s := newSigner(t) // easyrsa could work here
	state.GlobalCfg.EasyRSAPath, state.GlobalCfg.OVConfigPath = s.dir, s.dir
	for name, values := range map[string]map[string]string{
		"both ways":       {"SignerSocket": "/run/s.sock", "SignerAddress": "gate:8443", "SignerPin": pin},
		"no pin":          {"SignerAddress": "gate:8443"},
		"damaged pin":     {"SignerAddress": "gate:8443", "SignerPin": pin[:60]},
		"no port":         {"SignerAddress": "gate", "SignerPin": pin},
		"no host":         {"SignerAddress": ":8443", "SignerPin": pin},
		"only pin":        {"SignerPin": pin},
		"socket with pin": {"SignerSocket": "/run/s.sock", "SignerPin": pin},
	} {
		signerSettings(t, values)
		a, script := CurrentAuthority(), func(string) error { t.Errorf("%s: a script runs", name); return nil }
		for action, err := range map[string]error{"issue": a.Issue("carol", "30", script), "renew": a.Renew("bob", "", "0B", "none"),
			"revoke": a.Revoke("bob", "0B", "none"), "list": a.RenewCRL(), "build": InitPKI("build_ca"), "remove": DeletePKI("remove_pki")} {
			if !errors.Is(err, ErrSignerSetting) && !errors.Is(err, ErrKeepsAuthority) {
				t.Errorf("%s, %s: %v", name, action, err)
			}
		}
		if state := ReadSigner(); !UsesSigner() || state == nil || state.Setting == "" || state.Down {
			t.Errorf("%s: %+v", name, state)
		}
	}
}

func TestSignerState(t *testing.T) {
	s := newSigner(t)
	s.useGate(s.Socket)
	gate := s.Pins[0]
	settings := map[string]string{"SignerAddress": s.Address, "SignerPin": gate.String()}
	signerSettings(t, settings)
	state := ReadSigner() // the gate does not know this UI yet
	if !state.Remote || !state.NotAccepted || state.Down || state.SeenPin != "" || !strings.HasPrefix(state.OwnPin, "sha256:") {
		t.Errorf("unknown UI: %+v", state)
	}
	settings["SignerPin"] = identity(t).Pin.String()
	signerSettings(t, settings)
	if state := ReadSigner(); state.SeenPin != gate.String() || state.Down || state.NotAccepted {
		t.Errorf("foreign gate: %+v", state)
	}
	settings["SignerAddress"] = "127.0.0.1:1"
	signerSettings(t, settings)
	if state := ReadSigner(); !state.Down || !state.Remote {
		t.Errorf("stopped: %+v", state)
	}
	signerSettings(t, map[string]string{"SignerSocket": filepath.Join(filepath.Dir(s.ca), "none.sock")})
	if state := ReadSigner(); !state.Down || state.Remote || state.OwnPin != "" {
		t.Errorf("socket: %+v", state)
	}
}

func TestClockOff(t *testing.T) {
	now := time.Now()
	for offset, want := range map[time.Duration]int{0: 0, 50 * time.Second: 0, 61 * time.Second: 1, -3 * time.Hour: 180} {
		if got := clockOff(now.Add(offset), now); got != want {
			t.Errorf("%v: %d", offset, got)
		}
	}
	if clockOff(time.Time{}, now) != 0 {
		t.Error("a signer of 0.13 does not tell its time")
	}
}

// Before the signer on the other machine works, its administrator may still need the key in the PKI.
func TestKeyMayStayUntilTheOtherMachineSigns(t *testing.T) {
	s := newSigner(t)
	state.GlobalCfg.EasyRSAPath = s.dir
	s.write("pki/private/ca.key", "key")
	signerSettings(t, map[string]string{"SignerAddress": "127.0.0.1:1"})
	if state := ReadSigner(); state.KeyLeft {
		t.Error("too early: settings")
	}
	s.must(web.AppConfig.Set("SignerPin", identity(t).Pin.String()))
	if state := ReadSigner(); state.KeyLeft {
		t.Error("too early: no answer")
	}
	own, err := signerIdentity()
	s.must(err)
	gate := identity(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	s.must(err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- signer.ServeGate(ctx, listener, s.Socket, gate, []signer.Pin{own.Pin}) }()
	t.Cleanup(func() { cancel(); <-done })
	s.must(web.AppConfig.Set("SignerAddress", listener.Addr().String()))
	s.must(web.AppConfig.Set("SignerPin", gate.Pin.String()))
	if state := ReadSigner(); !state.KeyLeft || state.Down || state.NotAccepted {
		t.Errorf("no warning: %+v", state)
	}
}
