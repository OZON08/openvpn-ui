package lib

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OZON08/openvpn-ui/state"
)

// Works like the command of easyrsa: it lists what index.txt calls revoked.
const easyrsaScript = `#!/bin/sh
[ "$1" = gen-crl ] && [ "$EASYRSA_BATCH" = 1 ] || exit 2
echo run >> runs
openssl ca -batch -config openssl.cnf -gencrl -crldays 180 -out crl.new 2>openssl.log && cat crl.new > pki/crl.pem
`

const opensslConf = `[ca]
default_ca = own
[own]
database = pki/index.txt
crlnumber = pki/crlnumber
certificate = pki/ca.crt
private_key = pki/ca.key
default_md = sha256
`

type testPKI struct {
	t    *testing.T
	dir  string
	ca   *x509.Certificate
	key  *ecdsa.PrivateKey
	conf string
}

// newPKI builds an authority with one valid certificate and the revoked serial 0A.
func newPKI(t *testing.T) *testPKI {
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl is missing")
	}
	p := &testPKI{t: t, dir: t.TempDir()}
	former := state.GlobalCfg
	t.Cleanup(func() { state.GlobalCfg = former })
	state.GlobalCfg.EasyRSAPath, state.GlobalCfg.OVConfigPath = p.dir, p.dir

	var err error
	p.key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	p.must(err)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().AddDate(10, 0, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, SubjectKeyId: []byte{1}}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, p.key.Public(), p.key)
	p.must(err)
	p.ca, err = x509.ParseCertificate(der)
	p.must(err)
	key, err := x509.MarshalPKCS8PrivateKey(p.key)
	p.must(err)
	p.must(os.Mkdir(filepath.Join(p.dir, "pki"), 0o755))
	p.write("pki/ca.crt", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	p.write("pki/ca.key", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})))
	p.write("pki/crlnumber", "05\n")
	p.write("pki/index.txt", "V\t290401194536Z\t\t0B\tunknown\t/CN=alice/name=alice\nR\t290401194536Z\t260401194536Z\t0A\tunknown\t/CN=bob/name=bob\n")
	p.write("openssl.cnf", opensslConf)
	p.write("easyrsa", easyrsaScript)
	p.must(os.Chmod(filepath.Join(p.dir, "easyrsa"), 0o755))
	return p
}

func (p *testPKI) must(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

func (p *testPKI) write(name, content string) {
	p.must(os.WriteFile(filepath.Join(p.dir, name), []byte(content), 0o644))
}

func (p *testPKI) read(name string) string {
	content, _ := os.ReadFile(filepath.Join(p.dir, name))
	return string(content)
}

// issue writes a CRL of 180 days, of which the given number is left.
func (p *testPKI) issue(left int, serials ...int64) {
	list := &x509.RevocationList{Number: big.NewInt(4), ThisUpdate: time.Now().AddDate(0, 0, left-180), NextUpdate: time.Now().AddDate(0, 0, left)}
	for _, serial := range serials {
		list.RevokedCertificateEntries = append(list.RevokedCertificateEntries, x509.RevocationListEntry{SerialNumber: big.NewInt(serial), RevocationTime: time.Now().AddDate(0, -8, 0)})
	}
	der, err := x509.CreateRevocationList(rand.Reader, list, p.ca, p.key)
	p.must(err)
	p.write("pki/crl.pem", string(pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: der})))
}

func (p *testPKI) revoked() string {
	block, _ := pem.Decode([]byte(p.read("pki/crl.pem")))
	list, err := x509.ParseRevocationList(block.Bytes)
	p.must(err)
	p.must(list.CheckSignatureFrom(p.ca))
	var serials []string
	for _, entry := range list.RevokedCertificateEntries {
		serials = append(serials, fmt.Sprintf("%X", entry.SerialNumber))
	}
	slices.Sort(serials)
	return strings.Join(serials, " ")
}

func (p *testPKI) runs() int { return strings.Count(p.read("runs"), "run") }

func TestRenewCRL(t *testing.T) {
	for _, c := range []struct{ left, runs int }{{170, 0}, {95, 0}, {85, 1}, {3, 1}, {-20, 1}} {
		t.Run(fmt.Sprint(c.left, " days left"), func(t *testing.T) {
			p := newPKI(t)
			p.issue(c.left, 10)
			p.must(RenewCRL())
			crl, err := ReadCRL()
			p.must(err)
			if left := time.Until(crl.Expires); p.runs() != c.runs || c.runs == 1 && left < 179*24*time.Hour {
				t.Errorf("%d runs, %v left", p.runs(), left)
			}
			if p.revoked() != "A" {
				t.Errorf("revoked: %s", p.revoked())
			}
		})
	}
}

// Earlier versions deleted the lines of removed certificates. A new CRL without them would let these clients in again.
func TestRenewCRLKeepsLostRevocations(t *testing.T) {
	p := newPKI(t)
	p.issue(10, 10, 0xAB12, 12)
	p.must(RenewCRL())
	if p.revoked() != "A AB12 C" {
		t.Errorf("revoked: %s\n%s", p.revoked(), p.read("openssl.log"))
	}
	certs, err := ReadCerts(filepath.Join(p.dir, "pki/index.txt"))
	if err != nil || len(certs) != 2 {
		t.Errorf("the list of certificates shows %d entries, error %v", len(certs), err)
	}
	p.issue(10, 10, 0xAB12, 12)
	index := p.read("pki/index.txt")
	p.must(RenewCRL())
	if p.read("pki/index.txt") != index {
		t.Errorf("entries are added twice:\n%s", p.read("pki/index.txt"))
	}
}

// An index.txt from a backup can call a certificate valid that was revoked later. The list decides.
func TestNoActionLiftsARevocation(t *testing.T) {
	for name, action := range map[string]func() error{"renewal": RenewCRL, "scripts": keepRevocations} {
		t.Run(name, func(t *testing.T) {
			p := newPKI(t)
			p.issue(10, 11, 10, 0xAB12)
			p.must(os.Chmod(filepath.Join(p.dir, "pki/index.txt"), 0o640))
			p.must(action())
			index := p.read("pki/index.txt")
			for _, want := range []string{"R\t290401194536Z\t", "\t0B\tunknown\t/CN=alice/name=alice\n", "R\t290401194536Z\t260401194536Z\t0A\t", "\tAB12\t"} {
				if !strings.Contains(index, want) {
					t.Errorf("index.txt has no %q:\n%s", want, index)
				}
			}
			if strings.Contains(index, "V\t") || strings.Count(index, "\n") != 3 {
				t.Errorf("wrong index.txt:\n%s", index)
			}
			if info, _ := os.Stat(filepath.Join(p.dir, "pki/index.txt")); info.Mode().Perm() != 0o640 {
				t.Errorf("mode %v", info.Mode())
			}
			p.issue(10, 11, 10, 0xAB12)
			p.must(RenewCRL())
			if p.revoked() != "A AB12 B" {
				t.Errorf("revoked: %s\n%s", p.revoked(), p.read("openssl.log"))
			}
		})
	}
}

// Without knowing the earlier revocations, no action may write a new list.
func TestActionsStopWithoutTheEarlierRevocations(t *testing.T) {
	p := newPKI(t)
	p.write("pki/crl.pem", "damaged")
	if err := keepRevocations(); err == nil {
		t.Error("a damaged list is ignored")
	}
	for name, err := range map[string]error{"gen_crl": InitPKI("gen_crl"), "revoke": RevokeCertificate("alice", "0B", "none")} {
		if err == nil || !strings.Contains(err.Error(), "crl.pem") {
			t.Errorf("%s: the message does not name the list: %v", name, err)
		}
	}
	p.issue(100, 12)
	p.must(os.Remove(filepath.Join(p.dir, "pki/index.txt")))
	if err := keepRevocations(); err == nil {
		t.Error("a missing index.txt is ignored")
	}
	p.must(os.Remove(filepath.Join(p.dir, "pki/crl.pem")))
	p.must(keepRevocations()) // a new PKI has no list yet
}

func TestRenewCRLReportsFailures(t *testing.T) {
	p := newPKI(t)
	p.issue(10, 10)
	former := p.read("pki/crl.pem")
	p.must(os.Remove(filepath.Join(p.dir, "pki/ca.key")))
	if err := RenewCRL(); err == nil || p.read("pki/crl.pem") != former {
		t.Errorf("error %v, or the CRL is damaged", err)
	}
	p.write("easyrsa", "#!/bin/sh\nexit 0\n")
	if err := RenewCRL(); err == nil {
		t.Error("an unchanged CRL counts as renewed")
	}
	p.write("pki/crl.pem", "")
	if err := RenewCRL(); err == nil {
		t.Error("an unreadable CRL is replaced, although nobody knows what it revoked")
	}
	p.must(os.Remove(filepath.Join(p.dir, "pki/crl.pem")))
	if err := RenewCRL(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without a PKI: %v", err)
	}
}

func TestCRLWarning(t *testing.T) {
	now := time.Now()
	for left, want := range map[int]bool{170: false, 80: false, 50: true, -1: true} {
		crl := CRL{Issued: now.AddDate(0, 0, left-180), Expires: now.AddDate(0, 0, left)}
		if crl.EndsSoon() != want || crl.Expired() != (left < 0) {
			t.Errorf("%d days left: ends soon %v, expired %v", left, crl.EndsSoon(), crl.Expired())
		}
	}
}
