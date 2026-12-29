package lib

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OZON08/openvpn-ui/lib/signer"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/server/web"
)

// ErrKeepsAuthority refuses actions that would need the key, or would replace an authority that the signer keeps.
var ErrKeepsAuthority = errors.New("the signer keeps the certificate authority, so this action is not possible here")

// ErrClock refuses a list or certificate that is not valid now. With such a list, the VPN server would refuse every client.
var ErrClock = errors.New("not valid by the clock of this server")

// Authority signs and revokes certificates of clients. The caller holds pkiMu.
type Authority interface {
	// Issue runs genclient.sh, which creates the key and the profile.
	Issue(name, days string, script func(step string) error) error
	Renew(name, localip, serial, tfaname string) error
	Revoke(name, serial, tfaname string) error
	RenewCRL() error
}

// EasyRSAAuthority uses the scripts, which read the key in the PKI.
type EasyRSAAuthority struct{}

// SignerAuthority asks the signer and leaves the files where easyrsa has them, so that there is a way back.
type SignerAuthority struct {
	signer.Client
	now func() time.Time // for tests, otherwise nil
}

func signerSocket() string {
	return strings.TrimSpace(web.AppConfig.DefaultString("SignerSocket", ""))
}

// UsesSigner reports whether the key is kept in a container of its own.
func UsesSigner() bool { return signerSocket() != "" }

// SignerState is what administrators see on the start page.
type SignerState struct {
	Down    bool
	KeyLeft bool // the UI can still read a copy of the key
}

// ReadSigner returns nil without a signer.
func ReadSigner() *SignerState {
	if !UsesSigner() {
		return nil
	}
	_, statusErr := signer.Client{Socket: signerSocket()}.Status()
	_, keyErr := os.Stat(pkiPath("private", "ca.key"))
	return &SignerState{Down: statusErr != nil, KeyLeft: !errors.Is(keyErr, fs.ErrNotExist)}
}

// CurrentAuthority follows the setting SIGNER_SOCKET.
func CurrentAuthority() Authority {
	if UsesSigner() {
		return SignerAuthority{Client: signer.Client{Socket: signerSocket()}}
	}
	return EasyRSAAuthority{}
}

func (EasyRSAAuthority) Issue(_, _ string, script func(string) error) error { return script("") }

func (EasyRSAAuthority) Renew(name, localip, serial, tfaname string) error {
	return runCertScript("renew.sh", name, tfaname, localip, serial)
}

func (EasyRSAAuthority) Revoke(name, serial, tfaname string) error {
	if err := keepRevocations(); err != nil {
		return err
	}
	return runCertScript("revoke.sh", name, tfaname, serial)
}

func runCertScript(script, name, tfaname string, args ...string) error {
	cmd := exec.Command("/bin/bash", append([]string{"/opt/scripts/" + script, name}, args...)...)
	cmd.Dir = state.GlobalCfg.OVConfigPath
	cmd.Env = buildOpenVPNEnv("KEY_NAME="+name, "TFA_NAME="+tfaname)
	return runPKI(cmd)
}

func pkiPath(parts ...string) string {
	return filepath.Join(append([]string{state.GlobalCfg.EasyRSAPath, "pki"}, parts...)...)
}

// validNow protects against a wrong clock on either side.
func (a SignerAuthority) validNow(begin, end time.Time) error {
	now := time.Now()
	if a.now != nil {
		now = a.now()
	}
	if now.Before(begin) || now.After(end) {
		return fmt.Errorf("%w: from %s to %s", ErrClock, begin.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339))
	}
	return nil
}

func (a SignerAuthority) Issue(name, days string, script func(string) error) error {
	if err := script("request"); err != nil {
		return err
	}
	cert, err := a.sign(name, days)
	if err == nil {
		err = a.store(name, cert, "")
	}
	if err != nil {
		// Without a certificate, the new key is of no use
		for _, path := range []string{pkiPath("issued", name+".crt"), pkiPath("reqs", name+".req"), pkiPath("private", name+".key")} {
			_ = os.Remove(path)
		}
		return err
	}
	return script("profile")
}

// Renew signs the stored request again, so the client keeps its key.
func (a SignerAuthority) Renew(name, localip, _, tfaname string) error {
	issued, renewed := pkiPath("issued", name+".crt"), pkiPath("renewed", "issued", name+".crt")
	if _, err := os.Stat(renewed); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s is renewed already, revoke its former certificate first", name)
	}
	if _, err := os.Stat(issued); err != nil {
		return err
	}
	cert, err := a.sign(name, "")
	if err != nil {
		return err
	}
	if err := moveFile(issued, renewed); err != nil {
		return err
	}
	if tfaname == "" {
		tfaname = "none"
	}
	if err := a.store(name, cert, "/name="+name+"/LocalIP="+localip+"/2FAName="+tfaname); err != nil {
		return errors.Join(err, moveFile(renewed, issued))
	}
	return nil
}

// sign asks for a certificate and checks that it is the right one.
func (a SignerAuthority) sign(name, days string) (*x509.Certificate, error) {
	number, err := certDays(days)
	if err != nil {
		return nil, err
	}
	text, err := os.ReadFile(pkiPath("reqs", name+".req"))
	if err != nil {
		return nil, err
	}
	answer, err := a.Sign(text, number)
	if err != nil {
		return nil, err
	}
	ca, err := readCertificate(pkiPath("ca.crt"))
	if err != nil {
		return nil, err
	}
	cert, err := parseCertificate(answer)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(text)
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(csr.RawSubjectPublicKeyInfo, cert.RawSubjectPublicKeyInfo) || cert.Subject.CommonName != name {
		return nil, errors.New("the signer returned the certificate of somebody else")
	}
	if err := cert.CheckSignatureFrom(ca); err != nil {
		return nil, err
	}
	return cert, a.validNow(cert.NotBefore, cert.NotAfter)
}

var certDaysRegex = regexp.MustCompile(`(?m)^\s*set_var\s+EASYRSA_CERT_EXPIRE\s+"?(\d+)"?`)

// certDays uses the setting of easyrsa if the form has no value, as easyrsa does.
func certDays(days string) (int, error) {
	if days == "" {
		days = "825"
		if vars, err := os.ReadFile(pkiPath("vars")); err == nil {
			if setting := certDaysRegex.FindSubmatch(vars); setting != nil {
				days = string(setting[1])
			}
		}
	}
	return strconv.Atoi(days)
}

// store adds a certificate to the PKI. The scripts add the details to its line in index.txt.
func (a SignerAuthority) store(name string, cert *x509.Certificate, details string) error {
	text := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
	if err := replaceFile(pkiPath("issued", name+".crt"), string(text), serverReads); err != nil {
		return err
	}
	index, err := os.ReadFile(pkiPath("index.txt"))
	if err != nil {
		return err
	}
	info, err := os.Stat(pkiPath("index.txt"))
	if err != nil {
		return err
	}
	if len(index) > 0 && index[len(index)-1] != '\n' {
		index = append(index, '\n')
	}
	line := fmt.Sprintf("V\t%s\t\t%s\tunknown\t%s%s\n", indexTime(cert.NotAfter), signer.FormatSerial(cert.SerialNumber), indexSubject(cert), details)
	return replaceFile(pkiPath("index.txt"), string(index)+line, info.Mode().Perm())
}

// indexTime writes a date as openssl does.
func indexTime(t time.Time) string {
	if t.UTC().Year() >= 2050 {
		return t.UTC().Format("20060102150405Z")
	}
	return t.UTC().Format("060102150405Z")
}

var subjectNames = map[string]string{"2.5.4.3": "CN", "2.5.4.6": "C", "2.5.4.7": "L", "2.5.4.8": "ST", "2.5.4.10": "O", "2.5.4.11": "OU",
	"2.5.4.5": "serialNumber", "1.2.840.113549.1.9.1": "emailAddress"}

// indexSubject writes a subject as openssl does.
func indexSubject(cert *x509.Certificate) string {
	var text strings.Builder
	for _, attribute := range cert.Subject.Names {
		name := attribute.Type.String()
		if short, ok := subjectNames[name]; ok {
			name = short
		}
		text.WriteString("/" + name + "=")
		for _, char := range []byte(fmt.Sprint(attribute.Value)) {
			if char < ' ' || char > '~' {
				fmt.Fprintf(&text, `\x%02X`, char)
			} else {
				text.WriteByte(char)
			}
		}
	}
	return text.String()
}

// Revoke follows revoke.sh: the current certificate goes together with the former one of a renewal.
func (a SignerAuthority) Revoke(name, serial, _ string) error {
	issued, renewed := pkiPath("issued", name+".crt"), pkiPath("renewed", "issued", name+".crt")
	current, former := serialOf(issued), serialOf(renewed)
	var serials []string
	switch {
	case serial != "" && serial == former:
		serials = []string{former}
	case serial != "" && serial == current:
		serials = slices.DeleteFunc([]string{current, former}, func(s string) bool { return s == "" })
	default:
		return fmt.Errorf("no valid certificate of %s has the serial %s", name, serial)
	}
	for _, s := range serials {
		if _, err := a.Client.Revoke(s); err != nil {
			return err
		}
	}
	if err := a.RenewCRL(); err != nil {
		return err
	}
	// From here on nobody can connect with them. The rest is order.
	var errs []error
	for _, s := range serials {
		if s == former {
			errs = append(errs, moveFile(renewed, pkiPath("revoked", "certs_by_serial", s+".crt")))
			continue
		}
		errs = append(errs, moveFile(issued, pkiPath("revoked", "certs_by_serial", s+".crt")),
			moveFile(pkiPath("private", name+".key"), pkiPath("revoked", "private_by_serial", s+".key")),
			moveFile(pkiPath("reqs", name+".req"), pkiPath("revoked", "reqs_by_serial", s+".req")))
	}
	profile := filepath.Join(state.GlobalCfg.OVConfigPath, "clients", name+".ovpn")
	if err := os.Remove(profile); !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// RenewCRL takes the list of the signer. Revocations that only the former list knows are handed over
// first: they were made with easyrsa after the import.
func (a SignerAuthority) RenewCRL() error {
	former, err := ReadCRL()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the revocations in crl.pem cannot be kept, no new list is written: %w", err)
	}
	ca, err := readCertificate(pkiPath("ca.crt"))
	if err != nil {
		return err
	}
	text, list, err := a.fetchCRL(ca)
	if err != nil {
		return err
	}
	if former != nil {
		known := map[string]bool{}
		for _, serial := range list.revoked {
			known[signer.FormatSerial(serial)] = true
		}
		handedOver := false
		for _, serial := range former.revoked {
			if s := signer.FormatSerial(serial); !known[s] {
				if _, err := a.Client.Revoke(s); err != nil {
					return err
				}
				handedOver = true
			}
		}
		if handedOver {
			if text, list, err = a.fetchCRL(ca); err != nil {
				return err
			}
		}
	}
	path := filepath.Join(state.GlobalCfg.OVConfigPath, "pki", "crl.pem")
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, text) {
		if err := replaceFile(path, string(text), serverReads); err != nil {
			return err
		}
	}
	_, err = completeIndex(list)
	return err
}

// fetchCRL only accepts a list that the server accepts too.
func (a SignerAuthority) fetchCRL(ca *x509.Certificate) ([]byte, *CRL, error) {
	text, err := a.CRL()
	if err != nil {
		return nil, nil, err
	}
	list, err := parseCRL(text)
	if err != nil {
		return nil, nil, err
	}
	if err := list.signed.CheckSignatureFrom(ca); err != nil {
		return nil, nil, fmt.Errorf("the signer has another certificate authority: %w", err)
	}
	return text, list, a.validNow(list.Issued, list.Expires)
}

func parseCertificate(text []byte) (*x509.Certificate, error) {
	for block, rest := pem.Decode(text); block != nil; block, rest = pem.Decode(rest) {
		if block.Type == "CERTIFICATE" {
			return x509.ParseCertificate(block.Bytes)
		}
	}
	return nil, errors.New("this file holds no certificate")
}

func readCertificate(path string) (*x509.Certificate, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseCertificate(text)
}

func serialOf(path string) string {
	cert, err := readCertificate(path)
	if err != nil {
		return ""
	}
	return signer.FormatSerial(cert.SerialNumber)
}

// moveFile ignores a missing source, as easyrsa does for keys and requests.
func moveFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}
	if err := os.Rename(from, to); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
