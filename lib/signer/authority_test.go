package signer

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var limits = Limits{MaxDays: 825, MaxPerDay: 50}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func pemOf(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}

func ecKey() *ecdsa.PrivateKey { return must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader)) }

// writeCA creates the files of an authority as easyrsa does.
func writeCA(dir string, key crypto.Signer, keyPEM []byte) {
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test CA"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().AddDate(10, 0, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	der := must(x509.CreateCertificate(rand.Reader, ca, ca, key.Public(), key))
	must(0, os.WriteFile(filepath.Join(dir, "ca.crt"), pemOf("CERTIFICATE", der), 0o644))
	must(0, os.WriteFile(filepath.Join(dir, "ca.key"), keyPEM, 0o600))
	must(0, os.WriteFile(filepath.Join(dir, "ledger.jsonl"), nil, 0o600))
}

func newAuthority(t *testing.T) (*Authority, string) {
	dir, key := t.TempDir(), ecKey()
	writeCA(dir, key, pemOf("PRIVATE KEY", must(x509.MarshalPKCS8PrivateKey(key))))
	return must(Open(dir, limits)), dir
}

func request(name string, key crypto.Signer, change func(*x509.CertificateRequest)) []byte {
	csr := &x509.CertificateRequest{Subject: pkix.Name{Country: []string{"DE"}, Organization: []string{"Home"}, CommonName: name}}
	if change != nil {
		change(csr)
	}
	return pemOf("CERTIFICATE REQUEST", must(x509.CreateCertificateRequest(rand.Reader, csr, key)))
}

func parseCert(text []byte) *x509.Certificate {
	block, _ := pem.Decode(text)
	return must(x509.ParseCertificate(block.Bytes))
}

func revokedOn(a *Authority, text []byte) []string {
	block, _ := pem.Decode(text)
	list := must(x509.ParseRevocationList(block.Bytes))
	must(0, list.CheckSignatureFrom(a.cert))
	var serials []string
	for _, entry := range list.RevokedCertificateEntries {
		serials = append(serials, FormatSerial(entry.SerialNumber))
	}
	slices.Sort(serials)
	return serials
}

func ledgerText(dir string) string {
	return string(must(os.ReadFile(filepath.Join(dir, "ledger.jsonl"))))
}

func TestSignIgnoresWishesOfTheRequest(t *testing.T) {
	a, dir := newAuthority(t)
	csr := request("alice", ecKey(), func(r *x509.CertificateRequest) {
		constraints := must(asn1.Marshal(struct{ IsCA bool }{true}))
		usage := must(asn1.Marshal([]asn1.ObjectIdentifier{{1, 3, 6, 1, 5, 5, 7, 3, 1}}))
		r.ExtraExtensions = []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 19}, Critical: true, Value: constraints}, {Id: asn1.ObjectIdentifier{2, 5, 29, 37}, Value: usage}}
		r.DNSNames = []string{"vpn.example.org"}
	})
	cert := parseCert(must(a.Sign(csr, 30)))
	must(0, cert.CheckSignatureFrom(a.cert))
	if cert.IsCA || !cert.BasicConstraintsValid || !slices.Equal(cert.ExtKeyUsage, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}) ||
		cert.KeyUsage != x509.KeyUsageDigitalSignature || len(cert.DNSNames) != 0 {
		t.Errorf("CA %v, usage %v %v, names %v", cert.IsCA, cert.KeyUsage, cert.ExtKeyUsage, cert.DNSNames)
	}
	if got := cert.Subject.String(); got != "CN=alice,O=Home,C=DE" {
		t.Errorf("subject %s", got)
	}
	if days := time.Until(cert.NotAfter).Hours() / 24; days < 29.9 || days > 30.1 {
		t.Errorf("%v days", days)
	}
	if text := ledgerText(dir); !strings.Contains(text, `"action":"sign"`) || !strings.Contains(text, FormatSerial(cert.SerialNumber)) || !strings.Contains(text, `"name":"alice"`) {
		t.Errorf("ledger: %s", text)
	}
	if other := parseCert(must(a.Sign(csr, 30))); other.SerialNumber.Cmp(cert.SerialNumber) == 0 {
		t.Error("the same serial twice")
	}
}

func TestSignRefuses(t *testing.T) {
	a, dir := newAuthority(t)
	good := request("bob", ecKey(), nil)
	block, _ := pem.Decode(good)
	damaged := slices.Clone(block.Bytes)
	damaged[len(damaged)-1] ^= 1
	cases := map[string]struct {
		csr  []byte
		days int
	}{
		"no request":         {[]byte("hello"), 30},
		"certificate":        {must(os.ReadFile(filepath.Join(dir, "ca.crt"))), 30},
		"damaged signature":  {pemOf("CERTIFICATE REQUEST", damaged), 30},
		"weak key":           {request("bob", must(rsa.GenerateKey(rand.Reader, 1024)), nil), 30},
		"no name":            {request("", ecKey(), nil), 30},
		"strange name":       {request("bob/name=root", ecKey(), nil), 30},
		"line in the name":   {request("bob\nroot", ecKey(), nil), 30},
		"server":             {request("server", ecKey(), nil), 30},
		"server, other case": {request("Server", ecKey(), nil), 30},
		"two names": {request("", ecKey(), func(r *x509.CertificateRequest) {
			oid := asn1.ObjectIdentifier{2, 5, 4, 3}
			r.Subject = pkix.Name{ExtraNames: []pkix.AttributeTypeAndValue{{Type: oid, Value: "bob"}, {Type: oid, Value: "carol"}}}
		}), 30},
		"no days":       {good, 0},
		"negative days": {good, -1},
		"too many days": {good, 826},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			before := strings.Count(ledgerText(dir), `"action":"refuse"`)
			cert, err := a.Sign(c.csr, c.days)
			if !errors.Is(err, ErrRefused) || cert != nil {
				t.Errorf("error %v", err)
			}
			if strings.Count(ledgerText(dir), `"action":"refuse"`) != before+1 {
				t.Error("the ledger does not mention it")
			}
		})
	}
	if strings.Contains(ledgerText(dir), `"action":"sign"`) {
		t.Error("something is signed")
	}
}

func TestServerNameOfTheInstallation(t *testing.T) {
	dir, key := t.TempDir(), ecKey()
	writeCA(dir, key, pemOf("PRIVATE KEY", must(x509.MarshalPKCS8PrivateKey(key))))
	must(0, appendLedger(dir, Entry{Action: ActionServer, Name: "OpenVPNServer"}))
	a := must(Open(dir, limits))
	if _, err := a.Sign(request("openvpnserver", ecKey(), nil), 30); !errors.Is(err, ErrRefused) {
		t.Errorf("error %v", err)
	}
}

func TestLimitOfADay(t *testing.T) {
	a, dir := newAuthority(t)
	a.limits.MaxPerDay = 3
	csr := request("alice", ecKey(), nil)
	for range 3 {
		must(a.Sign(csr, 30))
	}
	if _, err := a.Sign(csr, 30); !errors.Is(err, ErrLimit) {
		t.Errorf("error %v", err)
	}
	// A new start does not reset it, but a new day does
	a = must(Open(dir, Limits{825, 3}))
	if _, err := a.Sign(csr, 30); !errors.Is(err, ErrLimit) {
		t.Errorf("after a new start: %v", err)
	}
	a.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	must(a.Sign(csr, 30))
}

func TestRevoke(t *testing.T) {
	a, dir := newAuthority(t)
	serial := FormatSerial(parseCert(must(a.Sign(request("alice", ecKey(), nil), 30))).SerialNumber)
	if got := revokedOn(a, must(a.CRL())); len(got) != 0 {
		t.Errorf("revoked at the start: %v", got)
	}
	// 0A is from before the signer
	for _, s := range []string{serial, "0A", "0a", serial} {
		must(a.Revoke(s))
	}
	want := []string{"0A", serial}
	slices.Sort(want)
	for name, authority := range map[string]*Authority{"now": a, "after a new start": must(Open(dir, limits))} {
		if got := revokedOn(authority, must(authority.CRL())); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	if strings.Count(ledgerText(dir), `"action":"revoke"`) != 2 {
		t.Errorf("ledger:\n%s", ledgerText(dir))
	}
	for _, bad := range []string{"", "xyz", "-1", "0", strings.Repeat("A", 60), "0A\n"} {
		if _, err := a.Revoke(bad); !errors.Is(err, ErrRefused) {
			t.Errorf("serial %q: %v", bad, err)
		}
	}
}

func TestCRLIsRenewedAfterHalfOfItsTime(t *testing.T) {
	a, _ := newAuthority(t)
	must(a.Revoke("0A"))
	first := string(must(a.CRL()))
	a.now = func() time.Time { return time.Now().AddDate(0, 0, 85) }
	if string(must(a.CRL())) != first {
		t.Error("renewed too early")
	}
	a.now = func() time.Time { return time.Now().AddDate(0, 0, 95) }
	second := must(a.CRL())
	block, _ := pem.Decode(second)
	if list := must(x509.ParseRevocationList(block.Bytes)); string(second) == first || time.Until(list.NextUpdate) < 270*24*time.Hour {
		t.Errorf("not renewed, ends %v", list.NextUpdate)
	}
	if got := revokedOn(a, second); !slices.Equal(got, []string{"0A"}) {
		t.Errorf("revoked: %v", got)
	}
	if end := a.Status().CRLEnds; time.Until(end) < 270*24*time.Hour {
		t.Errorf("status names %v", end)
	}
}

func TestNumbersOfTheListsGrow(t *testing.T) {
	a, dir := newAuthority(t)
	number := func(a *Authority) *big.Int {
		block, _ := pem.Decode(must(a.CRL()))
		return must(x509.ParseRevocationList(block.Bytes)).Number
	}
	first := number(a)
	must(a.Revoke("0A"))
	second := number(a)
	must(a.Revoke("0B"))
	if third := number(must(Open(dir, limits))); second.Cmp(first) <= 0 || third.Cmp(second) <= 0 {
		t.Errorf("%v, %v, %v", first, second, third)
	}
}

func TestLedgerComesFirst(t *testing.T) {
	a, dir := newAuthority(t)
	must(a.CRL())
	path := filepath.Join(dir, "ledger.jsonl")
	must(0, os.Remove(path))
	must(0, os.Mkdir(path, 0o755)) // nothing can be written, also not by root
	if cert, err := a.Sign(request("alice", ecKey(), nil), 30); err == nil || cert != nil {
		t.Error("a certificate leaves the signer that the ledger does not know")
	}
	if list, err := a.Revoke("0A"); err == nil || list != nil {
		t.Error("a revocation is confirmed that is lost after a new start")
	}
}

func TestOpenStops(t *testing.T) {
	cases := map[string]func(dir string){
		"damaged ledger": func(dir string) {
			must(0, os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte("{\"action\":\"revoke\",\"serial\":\"0A\"}\n{\"action\":\"rev"), 0o600))
		},
		"unknown action": func(dir string) {
			must(0, os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte("{\"action\":\"unrevoke\",\"serial\":\"0A\"}\n"), 0o600))
		},
		"key of another authority": func(dir string) {
			must(0, os.WriteFile(filepath.Join(dir, "ca.key"), pemOf("PRIVATE KEY", must(x509.MarshalPKCS8PrivateKey(ecKey()))), 0o600))
		},
		"no ledger": func(dir string) { must(0, os.Remove(filepath.Join(dir, "ledger.jsonl"))) },
		"list knows more than the ledger": func(dir string) {
			must(must(Open(dir, limits)).Revoke("0A"))
			must(0, os.WriteFile(filepath.Join(dir, "ledger.jsonl"), nil, 0o600))
		},
		"no key": func(dir string) { must(0, os.Remove(filepath.Join(dir, "ca.key"))) },
	}
	for name, damage := range cases {
		t.Run(name, func(t *testing.T) {
			_, dir := newAuthority(t)
			damage(dir)
			if a, err := Open(dir, limits); err == nil || a != nil {
				t.Error("starts anyway")
			}
		})
	}
}

func TestNobodyFillsTheDisk(t *testing.T) {
	a, dir := newAuthority(t)
	for range maxEvents + 5 {
		if _, err := a.Revoke("xyz"); !errors.Is(err, ErrRefused) {
			t.Fatalf("error %v", err)
		}
	}
	if got := strings.Count(ledgerText(dir), "\n"); got != maxEvents {
		t.Errorf("%d entries", got)
	}
	must(a.Revoke("0A"))
	for range maxEvents {
		a.unknown = append(a.unknown, time.Now())
	}
	if _, err := a.Revoke("0B"); !errors.Is(err, ErrLimit) {
		t.Errorf("error %v", err)
	}
}

// Whoever controls the web process must not be able to keep a certificate from being revoked.
func TestKnownCertificatesCanAlwaysBeRevoked(t *testing.T) {
	a, dir := newAuthority(t)
	must(0, appendLedger(dir, Entry{Time: time.Now(), Action: ActionImport, Serial: "0C"}))
	issued := FormatSerial(parseCert(must(a.Sign(request("alice", ecKey(), nil), 30))).SerialNumber)
	a = must(Open(dir, limits))
	for range maxEvents {
		a.refused = append(a.refused, time.Now())
		a.unknown = append(a.unknown, time.Now())
		a.signed = append(a.signed, time.Now())
	}
	for _, serial := range []string{issued, "0C"} {
		if got := revokedOn(a, must(a.Revoke(serial))); !slices.Contains(got, serial) {
			t.Errorf("%s is not on the list: %v", serial, got)
		}
	}
	if len(a.unknown) != maxEvents {
		t.Error("known certificates count as unknown")
	}
}

func TestKeyFormats(t *testing.T) {
	rsaKey, ec := must(rsa.GenerateKey(rand.Reader, 2048)), ecKey()
	for name, c := range map[string]struct {
		key  crypto.Signer
		text []byte
	}{
		"PKCS#1": {rsaKey, pemOf("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(rsaKey))},
		"PKCS#8": {rsaKey, pemOf("PRIVATE KEY", must(x509.MarshalPKCS8PrivateKey(rsaKey)))},
		"SEC 1":  {ec, append(pemOf("EC PARAMETERS", []byte{6, 8, 42, 134, 72, 206, 61, 3, 1, 7}), pemOf("EC PRIVATE KEY", must(x509.MarshalECPrivateKey(ec)))...)},
	} {
		dir := t.TempDir()
		writeCA(dir, c.key, c.text)
		a, err := Open(dir, limits)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		must(0, parseCert(must(a.Sign(request("alice", rsaKey, nil), 30))).CheckSignatureFrom(a.cert))
	}
}

func TestStatusHasNoSecrets(t *testing.T) {
	a, _ := newAuthority(t)
	must(a.Sign(request("alice", ecKey(), nil), 30))
	status := a.Status()
	if status.SignedToday != 1 || status.MaxPerDay != 50 || len(status.CA) != 64 || strings.Contains(fmt.Sprintf("%+v", status), "alice") {
		t.Errorf("%+v", status)
	}
}
