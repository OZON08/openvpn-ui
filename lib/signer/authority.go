// Package signer keeps the key of the certificate authority away from the web process. It only signs
// certificates for clients and revocation lists, by rules that the web process cannot change.
package signer

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	crlDays = 180
	// backdate lets a VPN server use certificates and lists at once if its clock is behind.
	backdate = time.Hour
	protocol = 1
	// maxEvents limits the entries of a day about refused requests, and about revocations of unknown
	// certificates, so that nobody fills the disk. Known certificates can always be revoked.
	maxEvents = 1000
)

var (
	// ErrRefused is wrapped with the rule that a request breaks.
	ErrRefused = errors.New("refused")
	// ErrLimit is returned until 24 hours after the earlier requests.
	ErrLimit = errors.New("limit of a day reached")

	// NameRegex is the rule for names of clients.
	NameRegex = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

	serialRegex  = regexp.MustCompile(`^[0-9A-Fa-f]{1,40}$`) // 20 bytes, RFC 5280
	oidName      = asn1.ObjectIdentifier{2, 5, 4, 3}
	defaultNames = []string{"server"}
)

// Limits are settings of the signer.
type Limits struct{ MaxDays, MaxPerDay int }

// Status holds nothing secret.
type Status struct {
	CA          string    `json:"ca"` // SHA-256 of the certificate
	CRLEnds     time.Time `json:"crlEnds"`
	SignedToday int       `json:"signedToday"`
	MaxPerDay   int       `json:"maxPerDay"`
	Time        time.Time `json:"time"`
	Protocol    int       `json:"protocol"`
}

// Authority signs with the key in its directory and remembers all it did in the ledger beside it.
type Authority struct {
	mu      sync.Mutex
	dir     string
	limits  Limits
	now     func() time.Time
	cert    *x509.Certificate
	key     crypto.Signer
	revoked []x509.RevocationListEntry
	servers []string
	signed  []time.Time // of the last day
	refused []time.Time // of the last day
	unknown []time.Time // revocations of unknown certificates, of the last day
	known   map[string]bool
	crl     *x509.RevocationList
}

// Open loads key, certificate and ledger. It fails rather than forgetting a revocation.
func Open(dir string, limits Limits) (*Authority, error) {
	a := &Authority{dir: dir, limits: limits, now: time.Now, servers: defaultNames, known: map[string]bool{}}
	var err error
	if a.cert, a.key, err = loadCA(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "ca.key")); err != nil {
		return nil, err
	}
	entries, err := readLedger(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if err := a.remember(entry); err != nil {
			return nil, err
		}
	}
	if a.crl, err = readList(a.crlPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if a.crl != nil {
		for _, entry := range a.crl.RevokedCertificateEntries {
			if !a.isRevoked(entry.SerialNumber) {
				return nil, fmt.Errorf("the ledger lacks the revocation of %s", FormatSerial(entry.SerialNumber))
			}
		}
	}
	if err := a.issueCRL(); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *Authority) crlPath() string { return filepath.Join(a.dir, "crl.pem") }

func (a *Authority) remember(entry Entry) error {
	switch entry.Action {
	case ActionSign:
		a.signed = append(a.signed, entry.Time)
		a.known[entry.Serial] = true
	case ActionImport:
		a.known[entry.Serial] = true
	case ActionServer:
		a.servers = append(a.servers, entry.Name)
		a.known[entry.Serial] = true
	case ActionRevoke:
		serial, err := ParseSerial(entry.Serial)
		if err != nil {
			return err
		}
		a.revoked = append(a.revoked, x509.RevocationListEntry{SerialNumber: serial, RevocationTime: entry.Time})
		if !a.known[FormatSerial(serial)] {
			a.unknown = append(a.unknown, entry.Time)
		}
	case ActionRefuse:
		a.refused = append(a.refused, entry.Time)
	}
	return nil
}

// record writes an event before anybody learns about it.
func (a *Authority) record(entry Entry) error {
	entry.Time = a.now().UTC()
	if err := appendLedger(a.dir, entry); err != nil {
		return fmt.Errorf("the ledger cannot be written: %w", err)
	}
	return a.remember(entry)
}

func (a *Authority) refuse(name, reason string) error {
	if a.ofLastDay(&a.refused) < maxEvents {
		if err := a.record(Entry{Action: ActionRefuse, Name: name, Reason: reason}); err != nil {
			return err
		}
	}
	return fmt.Errorf("%w: %s", ErrRefused, reason)
}

// ofLastDay forgets older times and counts the others.
func (a *Authority) ofLastDay(times *[]time.Time) int {
	start := a.now().Add(-24 * time.Hour)
	recent := (*times)[:0]
	for _, t := range *times {
		if t.After(start) {
			recent = append(recent, t)
		}
	}
	*times = recent
	return len(recent)
}

// Sign issues a certificate for a client. Of the request, only name and public key count.
func (a *Authority) Sign(csrPEM []byte, days int) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	csr, name, reason := checkRequest(csrPEM)
	switch {
	case reason != "":
	case a.isServer(name):
		reason = "this name belongs to the server"
	case days < 1 || days > a.limits.MaxDays:
		reason = "the certificate would be valid for more days than SIGNER_MAX_DAYS allows"
	}
	if reason != "" {
		return nil, a.refuse(name, reason)
	}
	if a.ofLastDay(&a.signed) >= a.limits.MaxPerDay {
		return nil, fmt.Errorf("%w: %d certificates", ErrLimit, a.limits.MaxPerDay)
	}
	return a.issue(csr, name, days, x509.ExtKeyUsageClientAuth, x509.KeyUsageDigitalSignature)
}

// SignServer issues a certificate for a server. Only the administrator can reach it.
func (a *Authority) SignServer(csrPEM []byte) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	csr, name, reason := checkRequest(csrPEM)
	if reason != "" {
		return nil, fmt.Errorf("%w: %s", ErrRefused, reason)
	}
	return a.issue(csr, name, a.limits.MaxDays, x509.ExtKeyUsageServerAuth, x509.KeyUsageDigitalSignature|x509.KeyUsageKeyEncipherment)
}

func (a *Authority) isServer(name string) bool {
	return slices.ContainsFunc(a.servers, func(server string) bool { return strings.EqualFold(server, name) })
}

func (a *Authority) isRevoked(serial *big.Int) bool {
	return slices.ContainsFunc(a.revoked, func(r x509.RevocationListEntry) bool { return r.SerialNumber.Cmp(serial) == 0 })
}

func (a *Authority) issue(csr *x509.CertificateRequest, name string, days int, purpose x509.ExtKeyUsage, usage x509.KeyUsage) ([]byte, error) {
	public, err := x509.MarshalPKIXPublicKey(csr.PublicKey)
	if err != nil {
		return nil, err
	}
	id := sha256.Sum256(public)
	now := a.now()
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		RawSubject:            csr.RawSubject,
		NotBefore:             now.Add(-backdate),
		NotAfter:              now.AddDate(0, 0, days),
		BasicConstraintsValid: true,
		KeyUsage:              usage,
		ExtKeyUsage:           []x509.ExtKeyUsage{purpose},
		SubjectKeyId:          id[:20],
	}, a.cert, csr.PublicKey, a.key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	action := ActionSign
	if purpose == x509.ExtKeyUsageServerAuth {
		action = ActionServer
	}
	if err := a.record(Entry{Action: action, Serial: FormatSerial(cert.SerialNumber), Name: name, Expires: &cert.NotAfter}); err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// checkRequest returns the only name of the request, or why it is refused.
func checkRequest(text []byte) (csr *x509.CertificateRequest, name, reason string) {
	block, _ := pem.Decode(text)
	if block == nil || block.Type != "CERTIFICATE REQUEST" && block.Type != "NEW CERTIFICATE REQUEST" {
		return nil, "", "this is no certificate request"
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, "", "the certificate request cannot be read"
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, "", "the signature of the request is wrong"
	}
	names := 0
	for _, attribute := range csr.Subject.Names {
		if attribute.Type.Equal(oidName) {
			names++
			name, _ = attribute.Value.(string)
		}
	}
	switch {
	case names != 1 || len(name) > 64 || !NameRegex.MatchString(name):
		return nil, "", "the request needs exactly one name, of letters, digits, dot, hyphen and underscore"
	case len(csr.RawSubject) > 1024:
		return nil, name, "the subject of the request is too long"
	}
	switch key := csr.PublicKey.(type) {
	case *rsa.PublicKey:
		if key.N.BitLen() < 2048 || key.N.BitLen() > 8192 {
			return nil, name, "RSA keys need 2048 to 8192 bits"
		}
	case *ecdsa.PublicKey, ed25519.PublicKey:
	default:
		return nil, name, "this kind of key is not supported"
	}
	return csr, name, ""
}

// Revoke puts a certificate on the list, also one from before the signer. There is no way back.
func (a *Authority) Revoke(serial string) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	number, err := ParseSerial(serial)
	if err != nil {
		return nil, a.refuse("", err.Error())
	}
	if a.isRevoked(number) {
		return a.currentCRL()
	}
	if !a.known[FormatSerial(number)] && a.ofLastDay(&a.unknown) >= maxEvents {
		return nil, fmt.Errorf("%w: %d revocations of unknown certificates", ErrLimit, maxEvents)
	}
	if err := a.record(Entry{Action: ActionRevoke, Serial: FormatSerial(number)}); err != nil {
		return nil, err
	}
	if err := a.issueCRL(); err != nil {
		return nil, err
	}
	return a.currentCRL()
}

// CRL returns the list and renews it after half of its time.
func (a *Authority) CRL() ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.currentCRL()
}

func (a *Authority) currentCRL() ([]byte, error) {
	// A failed renewal after a revocation is made up for here
	if len(a.crl.RevokedCertificateEntries) != len(a.revoked) || a.now().After(a.crl.ThisUpdate.AddDate(0, 0, crlDays/2)) {
		if err := a.issueCRL(); err != nil {
			return nil, err
		}
	}
	return pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: a.crl.Raw}), nil
}

func (a *Authority) issueCRL() error {
	now := a.now()
	number := big.NewInt(now.Unix())
	if a.crl != nil && a.crl.Number != nil && a.crl.Number.Cmp(number) >= 0 {
		number.Add(a.crl.Number, big.NewInt(1))
	}
	der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: number, ThisUpdate: now.Add(-backdate),
		NextUpdate: now.AddDate(0, 0, crlDays), RevokedCertificateEntries: a.revoked}, a.cert, a.key)
	if err != nil {
		return err
	}
	list, err := x509.ParseRevocationList(der)
	if err != nil {
		return err
	}
	if err := replace(a.crlPath(), pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: der})); err != nil {
		return err
	}
	a.crl = list
	return nil
}

// Status tells how the authority is doing.
func (a *Authority) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Status{CA: fmt.Sprintf("%x", sha256.Sum256(a.cert.Raw)), CRLEnds: a.crl.NextUpdate, SignedToday: a.ofLastDay(&a.signed),
		MaxPerDay: a.limits.MaxPerDay, Time: a.now(), Protocol: protocol}
}

// FormatSerial writes a serial as openssl does in index.txt, with whole bytes.
func FormatSerial(serial *big.Int) string {
	text := fmt.Sprintf("%X", serial)
	return strings.Repeat("0", len(text)%2) + text
}

// ParseSerial reads a serial of index.txt.
func ParseSerial(text string) (*big.Int, error) {
	serial, ok := new(big.Int).SetString(text, 16)
	if !serialRegex.MatchString(text) || !ok || serial.Sign() <= 0 {
		return nil, errors.New("this is no serial of a certificate")
	}
	return serial, nil
}

func loadCA(certPath, keyPath string) (*x509.Certificate, crypto.Signer, error) {
	text, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, err
	}
	cert, err := parseCertificate(text)
	if err != nil {
		return nil, nil, fmt.Errorf("ca.crt: %w", err)
	}
	if text, err = os.ReadFile(keyPath); err != nil {
		return nil, nil, err
	}
	key, err := parseKey(text)
	if err != nil {
		return nil, nil, err
	}
	if public, ok := cert.PublicKey.(interface{ Equal(crypto.PublicKey) bool }); !ok || !public.Equal(key.Public()) {
		return nil, nil, errors.New("ca.key does not belong to ca.crt")
	}
	return cert, key, nil
}

func parseCertificate(text []byte) (*x509.Certificate, error) {
	block := findBlock(text, "CERTIFICATE")
	if block == nil {
		return nil, errors.New("this file holds no certificate")
	}
	return x509.ParseCertificate(block.Bytes)
}

func parseKey(text []byte) (crypto.Signer, error) {
	if block := findBlock(text, "RSA PRIVATE KEY"); block != nil {
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	}
	if block := findBlock(text, "EC PRIVATE KEY"); block != nil {
		return x509.ParseECPrivateKey(block.Bytes)
	}
	block := findBlock(text, "PRIVATE KEY")
	if block == nil {
		return nil, errors.New("ca.key holds no key without a password")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, errors.New("ca.key cannot sign")
	}
	return signer, nil
}

func findBlock(text []byte, kind string) *pem.Block {
	for block, rest := pem.Decode(text); block != nil; block, rest = pem.Decode(rest) {
		if block.Type == kind {
			return block
		}
	}
	return nil
}

func readList(path string) (*x509.RevocationList, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block := findBlock(text, "X509 CRL")
	if block == nil {
		return nil, errors.New("crl.pem holds no revocation list")
	}
	return x509.ParseRevocationList(block.Bytes)
}

// replace writes a file at once.
func replace(path string, content []byte) error {
	temporary := path + ".new"
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
