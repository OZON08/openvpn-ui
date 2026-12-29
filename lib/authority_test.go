package lib

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OZON08/openvpn-ui/lib/signer"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/server/web"
)

type signerPKI struct {
	*testPKI
	SignerAuthority
	stop func()
	ca   string
}

// newSigner takes over the PKI of newPKI, in which 0A is revoked and 0B is valid.
func newSigner(t *testing.T) *signerPKI {
	p := newPKI(t)
	for _, dir := range []string{"private", "reqs", "issued"} {
		p.must(os.MkdirAll(filepath.Join(p.dir, "pki", dir), 0o755))
	}
	p.must(os.MkdirAll(filepath.Join(p.dir, "clients"), 0o755))
	p.must(os.Rename(filepath.Join(p.dir, "pki/ca.key"), filepath.Join(p.dir, "pki/private/ca.key")))
	s := &signerPKI{testPKI: p, ca: t.TempDir()}
	_, err := signer.Import(filepath.Join(p.dir, "pki"), s.ca)
	p.must(err)
	s.SignerAuthority = SignerAuthority{Client: signer.Client{Socket: filepath.Join(t.TempDir(), "s.sock")}}
	s.start(signer.Limits{MaxDays: 825, MaxPerDay: 50})
	t.Cleanup(func() { s.stop() })
	return s
}

func (s *signerPKI) start(limits signer.Limits) {
	a, err := signer.Open(s.ca, limits)
	s.must(err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- signer.Serve(ctx, a, s.Socket, filepath.Join(s.ca, "admin.sock")) }()
	s.stop = func() {
		if ctx.Err() == nil {
			cancel()
			<-done
		}
	}
	for range 100 {
		if _, err := s.Status(); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.t.Fatal("the signer does not start")
}

// script does what genclient.sh does before and after the signature.
func (s *signerPKI) script(steps *[]string, name string) func(string) error {
	return func(step string) error {
		*steps = append(*steps, step)
		if step == "request" {
			key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			s.must(err)
			der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{Country: []string{"DE"}, CommonName: name}}, key)
			s.must(err)
			s.write("pki/reqs/"+name+".req", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})))
			s.write("pki/private/"+name+".key", "key")
		}
		return nil
	}
}

func (s *signerPKI) serial(file string) string {
	cert, err := readCertificate(filepath.Join(s.dir, "pki", file))
	s.must(err)
	return signer.FormatSerial(cert.SerialNumber)
}

// onList reports whether the server refuses this serial.
func (s *signerPKI) onList(serial string) bool {
	return slices.Contains(strings.Fields(s.revoked()), strings.TrimLeft(serial, "0"))
}

func (s *signerPKI) exists(file string) bool {
	_, err := os.Stat(filepath.Join(s.dir, file))
	return err == nil
}

func (s *signerPKI) entry(serial string) *Cert {
	certs, err := ReadCerts(filepath.Join(s.dir, "pki/index.txt"))
	s.must(err)
	for _, cert := range certs {
		if cert.Serial == serial {
			return cert
		}
	}
	return nil
}

func TestSignerIssues(t *testing.T) {
	s := newSigner(t)
	var steps []string
	s.must(s.Issue("carol", "30", s.script(&steps, "carol")))
	if strings.Join(steps, " ") != "request profile" {
		t.Errorf("steps %v", steps)
	}
	cert := s.entry(s.serial("issued/carol.crt"))
	if cert == nil || cert.EntryType != "V" || cert.Details.CN != "carol" || cert.Details.Country != "DE" {
		t.Fatalf("index.txt:\n%s", s.read("pki/index.txt"))
	}
	if days := time.Until(cert.ExpirationT).Hours() / 24; days < 29 || days > 31 {
		t.Errorf("%v days", days)
	}
	if !strings.HasSuffix(s.read("pki/index.txt"), "\tunknown\t/C=DE/CN=carol\n") {
		t.Errorf("index.txt:\n%s", s.read("pki/index.txt"))
	}
}

func TestSignerIssuesNothingHalf(t *testing.T) {
	s := newSigner(t)
	index := s.read("pki/index.txt")
	check := func(name, days string, want error) {
		t.Helper()
		var steps []string
		if err := s.Issue(name, days, s.script(&steps, name)); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
		for _, file := range []string{"issued/" + name + ".crt", "reqs/" + name + ".req", "private/" + name + ".key"} {
			if s.exists("pki/" + file) {
				t.Errorf("left behind: %s", file)
			}
		}
		if strings.Join(steps, " ") != "request" || s.read("pki/index.txt") != index {
			t.Errorf("%s: steps %v, index\n%s", name, steps, s.read("pki/index.txt"))
		}
	}
	check("carol", "826", signer.ErrRefused)
	check("server", "30", signer.ErrRefused)
	s.stop()
	check("carol", "30", signer.ErrUnavailable)
	s.start(signer.Limits{MaxDays: 825, MaxPerDay: 1})
	var steps []string
	s.must(s.Issue("carol", "30", s.script(&steps, "carol")))
	index = s.read("pki/index.txt")
	check("dave", "30", signer.ErrLimit)
}

// A full disk, for example, after the signature
func TestSignerCleansUpWhenNothingCanBeStored(t *testing.T) {
	s := newSigner(t)
	var steps []string
	s.must(s.Issue("carol", "30", s.script(&steps, "carol")))
	former := s.serial("issued/carol.crt")
	s.must(os.Remove(filepath.Join(s.dir, "pki/index.txt")))
	if err := s.Issue("dave", "30", s.script(&steps, "dave")); err == nil {
		t.Error("no error")
	}
	for _, file := range []string{"issued/dave.crt", "reqs/dave.req", "private/dave.key"} {
		if s.exists("pki/" + file) {
			t.Errorf("left behind: %s", file)
		}
	}
	if err := s.Renew("carol", "", former, "none"); err == nil || s.serial("issued/carol.crt") != former || s.exists("pki/renewed/issued/carol.crt") {
		t.Errorf("the former certificate is not back: %v", err)
	}
}

func TestSignerRenews(t *testing.T) {
	s := newSigner(t)
	var steps []string
	s.must(s.Issue("carol", "30", s.script(&steps, "carol")))
	former := s.serial("issued/carol.crt")
	s.write("pki/vars", "set_var EASYRSA_CA_EXPIRE 3650\nset_var EASYRSA_CERT_EXPIRE \"90\"\n")
	s.stop()
	if err := s.Renew("carol", "10.0.70.5", former, "none"); !errors.Is(err, signer.ErrUnavailable) || s.serial("issued/carol.crt") != former || s.exists("pki/renewed/issued/carol.crt") {
		t.Errorf("without the signer: %v", err)
	}
	s.start(signer.Limits{MaxDays: 825, MaxPerDay: 50})
	s.must(s.Renew("carol", "10.0.70.5", former, "none"))
	current := s.serial("issued/carol.crt")
	if current == former || s.serial("renewed/issued/carol.crt") != former {
		t.Error("the files are not where easyrsa has them")
	}
	cert := s.entry(current)
	if cert == nil || cert.Details.Name != "carol" || cert.Details.LocalIP != "10.0.70.5" || s.entry(former).EntryType != "V" {
		t.Fatalf("index.txt:\n%s", s.read("pki/index.txt"))
	}
	if days := time.Until(cert.ExpirationT).Hours() / 24; days < 89 || days > 91 {
		t.Errorf("%v days", days)
	}
	if err := s.Renew("carol", "", current, "none"); err == nil || s.serial("issued/carol.crt") != current {
		t.Errorf("a second renewal would lose the first certificate: %v", err)
	}
}

func TestSignerRevokes(t *testing.T) {
	s := newSigner(t)
	var steps []string
	s.must(s.Issue("carol", "30", s.script(&steps, "carol")))
	former := s.serial("issued/carol.crt")
	s.must(s.Renew("carol", "", former, "none"))
	current := s.serial("issued/carol.crt")
	s.write("clients/carol.ovpn", "profile")

	s.stop()
	if err := s.Revoke("carol", former, "none"); !errors.Is(err, signer.ErrUnavailable) || s.entry(former).EntryType != "V" {
		t.Errorf("without the signer: %v", err)
	}
	s.start(signer.Limits{MaxDays: 825, MaxPerDay: 50})
	if err := s.Revoke("carol", "0B", "none"); err == nil {
		t.Error("the certificate of somebody else is revoked")
	}

	// The former certificate of a renewal: the current one stays valid
	s.must(s.Revoke("carol", former, "none"))
	if !s.onList(former) || s.onList(current) || s.entry(former).EntryType != "R" || s.entry(current).EntryType != "V" {
		t.Errorf("revoked %s, index.txt:\n%s", s.revoked(), s.read("pki/index.txt"))
	}
	if !s.exists("pki/revoked/certs_by_serial/"+former+".crt") || !s.exists("pki/private/carol.key") {
		t.Error("the files are not where easyrsa has them")
	}
	s.must(s.Revoke("carol", current, "none"))
	if list := strings.Fields(s.revoked()); len(list) != 3 || !s.onList("A") || !s.onList(current) {
		t.Errorf("revoked %s", s.revoked())
	}
	for file, want := range map[string]bool{"clients/carol.ovpn": false, "pki/issued/carol.crt": false, "pki/private/carol.key": false, "pki/reqs/carol.req": false,
		"pki/revoked/certs_by_serial/" + current + ".crt": true, "pki/revoked/private_by_serial/" + current + ".key": true, "pki/revoked/reqs_by_serial/" + current + ".req": true} {
		if s.exists(file) != want {
			t.Errorf("%s: %v", file, !want)
		}
	}
	if info, err := os.Stat(filepath.Join(s.dir, "pki/crl.pem")); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("the server cannot read the list: %v", err)
	}
}

func TestRevokingBothCertificates(t *testing.T) {
	s := newSigner(t)
	var steps []string
	s.must(s.Issue("carol", "30", s.script(&steps, "carol")))
	former := s.serial("issued/carol.crt")
	s.must(s.Renew("carol", "", former, "none"))
	current := s.serial("issued/carol.crt")
	s.must(s.Revoke("carol", current, "none"))
	if !s.onList(former) || !s.onList(current) {
		t.Errorf("the former certificate still works: %s", s.revoked())
	}
}

// Somebody can revoke with easyrsa after the import and before the UI uses the signer.
func TestSignerLearnsLaterRevocations(t *testing.T) {
	s := newSigner(t)
	s.issue(180, 10, 0xAB12)
	s.must(s.RenewCRL())
	if s.revoked() != "A AB12" {
		t.Errorf("revoked: %s", s.revoked())
	}
	s.stop()
	s.start(signer.Limits{MaxDays: 825, MaxPerDay: 50})
	s.must(os.Remove(filepath.Join(s.dir, "pki/crl.pem")))
	s.must(s.RenewCRL())
	if s.revoked() != "A AB12" {
		t.Errorf("the signer forgets: %s", s.revoked())
	}
}

func TestOnlyListsOfTheAuthority(t *testing.T) {
	s := newSigner(t)
	s.write("pki/crl.pem", "damaged") // it could hold revocations that the signer does not know
	if err := s.RenewCRL(); err == nil || s.read("pki/crl.pem") != "damaged" {
		t.Errorf("a damaged list is replaced: %v", err)
	}
	s.issue(100, 10)
	before := s.read("pki/crl.pem")
	s.write("pki/ca.crt", newPKI(t).read("pki/ca.crt"))
	state.GlobalCfg.EasyRSAPath, state.GlobalCfg.OVConfigPath = s.dir, s.dir
	if err := s.RenewCRL(); err == nil || s.read("pki/crl.pem") != before {
		t.Errorf("a foreign list is used: %v", err)
	}
}

// The VPN server refuses every client with a list that begins in the future or that has ended.
func TestOnlyListsThatAreValidNow(t *testing.T) {
	s := newSigner(t)
	s.must(s.RenewCRL())
	before := s.read("pki/crl.pem")
	var steps []string
	for name, offset := range map[string]time.Duration{"clock ahead": -2 * time.Hour, "ended": 181 * 24 * time.Hour} {
		s.SignerAuthority.now = func() time.Time { return time.Now().Add(offset) }
		if err := s.RenewCRL(); !errors.Is(err, ErrClock) || s.read("pki/crl.pem") != before {
			t.Errorf("%s: %v", name, err)
		}
	}
	s.SignerAuthority.now = func() time.Time { return time.Now().Add(-2 * time.Hour) }
	if err := s.Issue("carol", "30", s.script(&steps, "carol")); !errors.Is(err, ErrClock) || s.exists("pki/private/carol.key") {
		t.Errorf("the client could not connect with this certificate: %v", err)
	}
	s.SignerAuthority.now = func() time.Time { return time.Now().Add(-10 * time.Minute) }
	s.must(os.Remove(filepath.Join(s.dir, "pki/crl.pem")))
	s.must(s.RenewCRL())
	s.must(s.Issue("carol", "30", s.script(&steps, "carol")))
}

func TestOnlyTheRequestedCertificate(t *testing.T) {
	s := newSigner(t)
	var steps []string
	for _, name := range []string{"carol", "dave"} {
		s.must(s.script(&steps, name)("request"))
	}
	carol, err := s.Sign([]byte(s.read("pki/reqs/carol.req")), 30)
	s.must(err)
	s.must(s.script(&steps, "carol")("request")) // carol has another key now
	wrong := filepath.Join(t.TempDir(), "s.sock")
	listener, err := net.Listen("unix", wrong)
	s.must(err)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"certificate": string(carol)})
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	a := SignerAuthority{Client: signer.Client{Socket: wrong}}
	for _, name := range []string{"carol", "dave"} {
		if cert, err := a.sign(name, "30"); err == nil || cert != nil {
			t.Errorf("%s gets the certificate of somebody else", name)
		}
	}
}

func TestCurrentAuthority(t *testing.T) {
	former := web.AppConfig.DefaultString("SignerSocket", "")
	t.Cleanup(func() { _ = web.AppConfig.Set("SignerSocket", former) })
	_ = web.AppConfig.Set("SignerSocket", "")
	if _, ok := CurrentAuthority().(EasyRSAAuthority); !ok || UsesSigner() {
		t.Error("easyrsa is the default")
	}
	_ = web.AppConfig.Set("SignerSocket", "/run/signer/signer.sock")
	if a, ok := CurrentAuthority().(SignerAuthority); !ok || !UsesSigner() || a.Socket != "/run/signer/signer.sock" {
		t.Error("the setting is ignored")
	}
	for _, name := range []string{"init-pki", "build_ca", "gen_req", "init_all"} {
		if err := InitPKI(name); !errors.Is(err, ErrKeepsAuthority) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"remove_pki", "remove_all"} {
		if err := DeletePKI(name); !errors.Is(err, ErrKeepsAuthority) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
