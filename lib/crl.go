package lib

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/OZON08/openvpn-ui/lib/signer"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/core/logs"
)

// pkiMu lets only one action at a time change the PKI. Otherwise a new CRL could miss a revocation of the same moment.
var pkiMu sync.Mutex

// CRL is the period of the certificate revocation list. After it, OpenVPN refuses every client.
type CRL struct {
	Issued, Expires time.Time
	revoked         []*big.Int
	signed          *x509.RevocationList
}

// ReadCRL reads the list that the server uses.
func ReadCRL() (*CRL, error) {
	content, err := os.ReadFile(filepath.Join(state.GlobalCfg.OVConfigPath, "pki", "crl.pem"))
	if err != nil {
		return nil, err
	}
	return parseCRL(content)
}

func parseCRL(content []byte) (*CRL, error) {
	block, _ := pem.Decode(content)
	if block == nil {
		return nil, errors.New("crl.pem holds no certificate revocation list")
	}
	list, err := x509.ParseRevocationList(block.Bytes)
	if err != nil {
		return nil, err
	}
	crl := &CRL{Issued: list.ThisUpdate, Expires: list.NextUpdate, signed: list}
	for _, entry := range list.RevokedCertificateEntries {
		crl.revoked = append(crl.revoked, entry.SerialNumber)
	}
	return crl, nil
}

func (c *CRL) leftOf(part int) bool {
	return time.Until(c.Expires) < c.Expires.Sub(c.Issued)/time.Duration(part)
}

// EndsSoon reports whether the renewal, which is due after half of the period, does not work.
func (c *CRL) EndsSoon() bool { return c.leftOf(3) }

func (c *CRL) Expired() bool { return time.Now().After(c.Expires) }

// KeepCRL renews the list in time, as long as the process runs.
func KeepCRL() {
	for ; ; time.Sleep(time.Hour) {
		if err := RenewCRL(); err != nil && !errors.Is(err, os.ErrNotExist) {
			logs.Error("The certificate revocation list is not renewed: %v", err)
		}
	}
}

// RenewCRL renews the list in time. No revocation gets lost.
func RenewCRL() error {
	pkiMu.Lock()
	defer pkiMu.Unlock()
	return CurrentAuthority().RenewCRL()
}

// RenewCRL starts easyrsa if less than half of the period is left.
func (EasyRSAAuthority) RenewCRL() error {
	former, err := ReadCRL()
	if err != nil || !former.leftOf(2) {
		return err
	}
	if err := keepRevocations(); err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(state.GlobalCfg.EasyRSAPath, "easyrsa"), "gen-crl")
	cmd.Dir = state.GlobalCfg.EasyRSAPath
	cmd.Env = append(os.Environ(), "EASYRSA_BATCH=1")
	if err := runPKI(cmd); err != nil {
		return err
	}
	crl, err := ReadCRL()
	if err != nil {
		return err
	}
	if !crl.Expires.After(former.Expires) {
		return errors.New("easyrsa wrote no new list")
	}
	logs.Info("The certificate revocation list is renewed, it ends on %s", crl.Expires.Format(time.DateOnly))
	return nil
}

// keepRevocations prepares the scripts that write a new list. They must not run after an error.
// The caller holds pkiMu.
func keepRevocations() error {
	crl, err := ReadCRL()
	if errors.Is(err, os.ErrNotExist) {
		return nil // a new PKI
	}
	if err == nil {
		var changed string
		if changed, err = completeIndex(crl); changed != "" {
			logs.Warn("index.txt gets back revocations that only the certificate revocation list knows:\n%s", changed)
		}
	}
	if err != nil {
		return fmt.Errorf("the revocations in crl.pem cannot be kept, no new list is written: %w", err)
	}
	return nil
}

// completeIndex makes index.txt call everything revoked that is on the list, because easyrsa builds
// a new list from this file alone. Earlier versions removed lines, and a backup can be older than the list.
func completeIndex(crl *CRL) (changes string, err error) {
	path := filepath.Join(state.GlobalCfg.EasyRSAPath, "pki", "index.txt")
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	missing := map[string]bool{}
	for _, serial := range crl.revoked {
		missing[signer.FormatSerial(serial)] = true
	}
	date := crl.Issued.UTC().Format("060102150405Z")
	var index, changed strings.Builder
	for line := range strings.Lines(string(content)) {
		line = strings.TrimSuffix(line, "\n") + "\n"
		if fields := strings.Split(line, "\t"); len(fields) > 3 && missing[fields[3]] {
			delete(missing, fields[3])
			if fields[0] != "R" {
				fields[0], fields[2] = "R", date
				line = strings.Join(fields, "\t")
				changed.WriteString(line)
			}
		}
		index.WriteString(line)
	}
	for _, serial := range slices.Sorted(maps.Keys(missing)) {
		line := fmt.Sprintf("R\t99991231235959Z\t%s\t%s\tunknown\t/CN=unknown/removed=1\n", date, serial)
		index.WriteString(line)
		changed.WriteString(line)
	}
	if changed.Len() == 0 {
		return "", nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	return changed.String(), replaceFile(path, index.String(), info.Mode().Perm())
}

// runPKI runs a command that works on the PKI. The caller holds pkiMu.
func runPKI(cmd *exec.Cmd) error {
	output, err := cmd.CombinedOutput()
	if err != nil {
		logs.Debug(string(output))
		logs.Error(err)
	}
	return err
}
