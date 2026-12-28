package lib

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/core/logs"
)

// pkiMu lets only one action at a time change the PKI. Otherwise a new CRL could miss a revocation of the same moment.
var pkiMu sync.Mutex

// CRL is the period of the certificate revocation list. After it, OpenVPN refuses every client.
type CRL struct {
	Issued, Expires time.Time
	revoked         []*big.Int
}

// ReadCRL reads the list that the server uses.
func ReadCRL() (*CRL, error) {
	content, err := os.ReadFile(filepath.Join(state.GlobalCfg.OVConfigPath, "pki", "crl.pem"))
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(content)
	if block == nil {
		return nil, errors.New("crl.pem holds no certificate revocation list")
	}
	list, err := x509.ParseRevocationList(block.Bytes)
	if err != nil {
		return nil, err
	}
	crl := &CRL{Issued: list.ThisUpdate, Expires: list.NextUpdate}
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

// RenewCRL renews the list if less than half of its period is left. No revocation gets lost.
func RenewCRL() error {
	pkiMu.Lock()
	defer pkiMu.Unlock()
	former, err := ReadCRL()
	if err != nil || !former.leftOf(2) {
		return err
	}
	if err := completeIndex(former); err != nil {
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

// keepRevocations prepares the scripts that write a new list. The caller holds pkiMu.
func keepRevocations() {
	crl, err := ReadCRL()
	if err == nil {
		err = completeIndex(crl)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logs.Warn("The new certificate revocation list may miss earlier revocations: %v", err)
	}
}

// completeIndex adds revocations that only the list knows, because earlier versions removed their
// lines from index.txt. easyrsa builds a new list from this file alone.
func completeIndex(crl *CRL) error {
	path := filepath.Join(state.GlobalCfg.EasyRSAPath, "pki", "index.txt")
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	status := map[string]string{}
	for line := range strings.Lines(string(content)) {
		if fields := strings.Split(line, "\t"); len(fields) > 3 {
			if serial, ok := new(big.Int).SetString(fields[3], 16); ok {
				status[serial.String()] = fields[0]
			}
		}
	}
	lost := ""
	for _, serial := range crl.revoked {
		switch status[serial.String()] {
		case "R":
		case "":
			lost += fmt.Sprintf("R\t99991231235959Z\t%s\t%s\tunknown\t/CN=unknown/removed=1\n", crl.Issued.UTC().Format("060102150405Z"), indexSerial(serial))
		default:
			return fmt.Errorf("index.txt calls the revoked certificate %s valid", indexSerial(serial))
		}
	}
	if lost == "" {
		return nil
	}
	logs.Warn("index.txt gets back revocations that only the certificate revocation list knows:\n%s", lost)
	if len(content) > 0 && content[len(content)-1] != '\n' {
		lost = "\n" + lost
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = file.WriteString(lost)
	return errors.Join(err, file.Close())
}

// indexSerial writes a serial as openssl does, with whole bytes.
func indexSerial(serial *big.Int) string {
	text := fmt.Sprintf("%X", serial)
	return strings.Repeat("0", len(text)%2) + text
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
