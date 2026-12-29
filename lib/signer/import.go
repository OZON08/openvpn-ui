package signer

import (
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Report counts what an import took over.
type Report struct{ Certificates, Revoked int }

// Import copies the authority of easyrsa to dir and changes nothing in pki. Index and list can both
// know revocations that the other one lacks, so both count.
func Import(pki, dir string) (Report, error) {
	var report Report
	for _, name := range []string{"ca.key", "ca.crt", "ledger.jsonl", "crl.pem"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			return report, fmt.Errorf("%s holds an authority already: %s", dir, name)
		}
	}
	certPath, keyPath := filepath.Join(pki, "ca.crt"), filepath.Join(pki, "private", "ca.key")
	cert, _, err := loadCA(certPath, keyPath)
	if err != nil {
		return report, err
	}
	validSerials, revocations, err := readIndex(filepath.Join(pki, "index.txt"))
	if err != nil {
		return report, err
	}
	list, err := readList(filepath.Join(pki, "crl.pem"))
	if err != nil && !errors.Is(err, os.ErrNotExist) { // a new PKI has no list
		return report, fmt.Errorf("crl.pem: %w", err)
	}
	if list != nil {
		if err := list.CheckSignatureFrom(cert); err != nil {
			return report, fmt.Errorf("crl.pem is not from this authority: %w", err)
		}
		for _, entry := range list.RevokedCertificateEntries {
			revocations = append(revocations, Entry{Time: entry.RevocationTime, Action: ActionRevoke, Serial: FormatSerial(entry.SerialNumber)})
		}
	}
	entries, err := serverEntries(filepath.Join(pki, "issued"))
	if err != nil {
		return report, err
	}
	known := map[string]bool{}
	for _, entry := range revocations {
		if !known[entry.Serial] {
			known[entry.Serial] = true
			entries = append(entries, entry)
		}
	}
	for _, serial := range validSerials {
		if !known[serial] {
			report.Certificates++
			entries = append(entries, Entry{Time: time.Now().UTC(), Action: ActionImport, Serial: serial})
		}
	}
	report.Revoked = len(known)
	return report, install(dir, certPath, keyPath, entries, known)
}

// install prepares everything beside the final place and checks the new list before it moves the files.
func install(dir, certPath, keyPath string, entries []Entry, revoked map[string]bool) error {
	temporary, err := os.MkdirTemp(dir, ".import-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temporary) }()
	for name, source := range map[string]string{"ca.crt": certPath, "ca.key": keyPath} {
		text, err := os.ReadFile(source)
		if err == nil {
			err = os.WriteFile(filepath.Join(temporary, name), text, 0o600)
		}
		if err != nil {
			return err
		}
	}
	if err := os.WriteFile(ledgerPath(temporary), nil, 0o600); err != nil {
		return err
	}
	for _, entry := range entries {
		if err := appendLedger(temporary, entry); err != nil {
			return err
		}
	}
	a, err := Open(temporary, Limits{})
	if err != nil {
		return err
	}
	found := 0
	for _, entry := range a.crl.RevokedCertificateEntries {
		if revoked[FormatSerial(entry.SerialNumber)] {
			found++
		}
	}
	if found != len(revoked) {
		return fmt.Errorf("the new list has %d of %d revocations", found, len(revoked))
	}
	// Without its key an authority does not start, so the key comes last
	for _, name := range []string{"ledger.jsonl", "crl.pem", "ca.crt", "ca.key"} {
		if err := os.Rename(filepath.Join(temporary, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// readIndex stops at everything it does not understand, because a lost line could be a revocation.
func readIndex(path string) (valid []string, revocations []Entry, err error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	number := 0
	for line := range strings.Lines(string(text)) {
		number++
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		if len(fields) != 6 {
			return nil, nil, fmt.Errorf("line %d of index.txt has %d fields instead of 6", number, len(fields))
		}
		serial, err := ParseSerial(fields[3])
		if err != nil {
			return nil, nil, fmt.Errorf("line %d of index.txt: %w", number, err)
		}
		switch fields[0] {
		case "V":
			valid = append(valid, FormatSerial(serial))
		case "E":
		case "R":
			date, _, _ := strings.Cut(fields[2], ",") // the reason follows
			at, err := time.Parse("060102150405Z", date)
			if err != nil {
				return nil, nil, fmt.Errorf("line %d of index.txt: %w", number, err)
			}
			revocations = append(revocations, Entry{Time: at, Action: ActionRevoke, Serial: FormatSerial(serial)})
		default:
			return nil, nil, fmt.Errorf("line %d of index.txt has the unknown state %q", number, fields[0])
		}
	}
	return valid, revocations, nil
}

// serverEntries finds the names that no client may get, because clients trust them as the server.
func serverEntries(issued string) ([]Entry, error) {
	files, err := os.ReadDir(issued) // unlike Glob, this reports a directory that it cannot read
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, file := range files {
		if filepath.Ext(file.Name()) != ".crt" {
			continue
		}
		text, err := os.ReadFile(filepath.Join(issued, file.Name()))
		if err != nil {
			return nil, err
		}
		cert, err := parseCertificate(text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file.Name(), err)
		}
		if slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageServerAuth) {
			entries = append(entries, Entry{Time: time.Now().UTC(), Action: ActionServer, Name: cert.Subject.CommonName})
		}
	}
	return entries, nil
}
