package signer

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const pinPrefix = "sha256:"

// ErrNotAccepted means that the gate does not know the key of this side.
var ErrNotAccepted = errors.New("the gate does not accept the key of OpenVPN UI")

// Pin is the fingerprint of a public key. It is not secret.
type Pin [sha256.Size]byte

func (p Pin) String() string { return pinPrefix + hex.EncodeToString(p[:]) }

// ParsePins reads one fingerprint, or two during a change of the key.
func ParsePins(text string) ([]Pin, error) {
	var pins []Pin
	for part := range strings.SplitSeq(text, ",") {
		digits, found := strings.CutPrefix(strings.ToLower(strings.TrimSpace(part)), pinPrefix)
		bytes, err := hex.DecodeString(digits)
		if !found || err != nil || len(bytes) != sha256.Size {
			return nil, fmt.Errorf("%q is no fingerprint, it needs %s and 64 digits", strings.TrimSpace(part), pinPrefix)
		}
		pins = append(pins, Pin(bytes))
	}
	if len(pins) > 2 {
		return nil, errors.New("more than two fingerprints")
	}
	return pins, nil
}

// WrongPinError names the key of the other side, which is not the expected one.
type WrongPinError struct{ Seen Pin }

func (e *WrongPinError) Error() string {
	return "the other side has the unknown fingerprint " + e.Seen.String()
}

// Identity is the key of one side. The certificate around it only carries the public key.
type Identity struct {
	cert tls.Certificate
	Pin  Pin
}

// LoadIdentity creates the key if there is none, but never replaces a file.
func LoadIdentity(path string) (Identity, error) {
	text, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := createKey(path); err != nil {
			return Identity{}, err
		}
		text, err = os.ReadFile(path)
	}
	if err != nil {
		return Identity{}, err
	}
	key, err := parseKey(text)
	if err != nil {
		return Identity{}, fmt.Errorf("%s: %w", path, err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Unix(1<<32, 0)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return Identity{}, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return Identity{}, err
	}
	return Identity{tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, sha256.Sum256(cert.RawSubjectPublicKeyInfo)}, nil
}

// createKey appears with its whole content or not at all. A key that somebody else created meanwhile stays.
func createKey(path string) error {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".key-") // mode 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if err := errors.Join(pem.Encode(file, &pem.Block{Type: "PRIVATE KEY", Bytes: der}), file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := os.Link(file.Name(), path); !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

// tlsConfig is the same for both sides: only the pinned keys count, no name, no date and no authority.
func (i Identity) tlsConfig(pins []Pin) *tls.Config {
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{i.cert},
		ClientAuth:             tls.RequireAnyClientCert,
		SessionTicketsDisabled: true,
		InsecureSkipVerify:     true, // #nosec G402 -- VerifyConnection checks the key
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return errors.New("no certificate")
			}
			if seen := Pin(sha256.Sum256(state.PeerCertificates[0].RawSubjectPublicKeyInfo)); !slices.Contains(pins, seen) {
				return &WrongPinError{seen}
			}
			return nil
		},
	}
}
