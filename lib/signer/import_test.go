package signer

import (
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"io/fs"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	valid   = "V\t290401194536Z\t\t0A\tunknown\t/CN=alice\n"
	revoked = "R\t290401194536Z\t260401194536Z\tB1\tunknown\t/CN=bob\n"
	removed = "R\t290401194536Z\t260401194536Z,keyCompromise\t0C\tunknown\t/CN=carol/removed=1\n"
)

func writeList(dir string, serials ...int64) {
	cert, key, err := loadCA(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "private/ca.key"))
	must(0, err)
	list := &x509.RevocationList{Number: big.NewInt(1), ThisUpdate: time.Now(), NextUpdate: time.Now().AddDate(0, 0, 180)}
	for _, serial := range serials {
		list.RevokedCertificateEntries = append(list.RevokedCertificateEntries, x509.RevocationListEntry{SerialNumber: big.NewInt(serial), RevocationTime: time.Now()})
	}
	der := must(x509.CreateRevocationList(rand.Reader, list, cert, key))
	must(0, os.WriteFile(filepath.Join(dir, "crl.pem"), pemOf("X509 CRL", der), 0o644))
}

// newPKI has the files of easyrsa: 0A is valid, B1 is revoked, 0C is removed, and the server is called gateway.
func newPKI(t *testing.T) string {
	dir, key := t.TempDir(), ecKey()
	writeCA(dir, key, pemOf("PRIVATE KEY", must(x509.MarshalPKCS8PrivateKey(key))))
	must(0, os.Remove(filepath.Join(dir, "ledger.jsonl")))
	must(0, os.MkdirAll(filepath.Join(dir, "private"), 0o700))
	must(0, os.MkdirAll(filepath.Join(dir, "issued"), 0o755))
	must(0, os.Rename(filepath.Join(dir, "ca.key"), filepath.Join(dir, "private/ca.key")))
	must(0, os.WriteFile(filepath.Join(dir, "index.txt"), []byte(valid+revoked+removed), 0o644))
	ca, _, err := loadCA(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "private/ca.key"))
	must(0, err)
	for name, usage := range map[string]x509.ExtKeyUsage{"gateway": x509.ExtKeyUsageServerAuth, "alice": x509.ExtKeyUsageClientAuth} {
		cert := &x509.Certificate{SerialNumber: big.NewInt(10), Subject: pkix.Name{CommonName: name}, NotAfter: time.Now().AddDate(1, 0, 0), ExtKeyUsage: []x509.ExtKeyUsage{usage}}
		der := must(x509.CreateCertificate(rand.Reader, cert, ca, key.Public(), key))
		must(0, os.WriteFile(filepath.Join(dir, "issued", name+".crt"), append([]byte("Certificate:\n    Data:\n"), pemOf("CERTIFICATE", der)...), 0o644))
	}
	writeList(dir, 0xB1, 0x0C)
	return dir
}

func contents(dir string) map[string]string {
	files := map[string]string{}
	must(0, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files[strings.TrimPrefix(path, dir)] = string(must(os.ReadFile(path)))
		}
		return err
	}))
	return files
}

func TestImport(t *testing.T) {
	pki, dir := newPKI(t), t.TempDir()
	before := contents(pki)
	report := must(Import(pki, dir))
	if report != (Report{Certificates: 1, Revoked: 2}) {
		t.Errorf("report %+v", report)
	}
	if !maps.Equal(before, contents(pki)) {
		t.Error("the source is changed")
	}
	if got := slices.Sorted(maps.Keys(contents(dir))); !slices.Equal(got, []string{"/ca.crt", "/ca.key", "/crl.pem", "/ledger.jsonl"}) {
		t.Errorf("files %v", got)
	}
	if info := must(os.Stat(filepath.Join(dir, "ca.key"))); info.Mode().Perm() != 0o600 {
		t.Errorf("mode of the key %v", info.Mode())
	}
	a := must(Open(dir, limits))
	if got := revokedOn(a, must(a.CRL())); !slices.Equal(got, []string{"0C", "B1"}) {
		t.Errorf("revoked %v", got)
	}
	if a.revoked[0].RevocationTime.Year() != 2026 || a.revoked[0].RevocationTime.Month() != time.April {
		t.Errorf("revoked at %v", a.revoked[0].RevocationTime)
	}
	if !a.isServer("gateway") || a.isServer("alice") {
		t.Errorf("servers %v", a.servers)
	}
	if !a.known["0A"] {
		t.Errorf("known %v", a.known)
	}
	if status := a.Status(); status.SignedToday != 0 {
		t.Errorf("%+v", status)
	}
}

func TestImportKeepsEveryRevocation(t *testing.T) {
	cases := map[string]struct {
		index string
		list  []int64
	}{
		"only in the index":           {valid + revoked + removed, nil},
		"only on the list":            {valid, []int64{0xB1, 0x0C}},
		"index calls it valid":        {valid + strings.Replace(revoked, "R\t", "V\t", 1), []int64{0xB1, 0x0C}},
		"one in each":                 {valid + revoked, []int64{0x0C}},
		"twice in the index":          {valid + revoked + revoked + removed, []int64{0xB1}},
		"no line break after the end": {valid + revoked + strings.TrimSuffix(removed, "\n"), nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			pki, dir := newPKI(t), t.TempDir()
			must(0, os.WriteFile(filepath.Join(pki, "index.txt"), []byte(c.index), 0o644))
			writeList(pki, c.list...)
			if report := must(Import(pki, dir)); report.Revoked != 2 || report.Certificates != 1 {
				t.Errorf("report %+v", report)
			}
			a := must(Open(dir, limits))
			if got := revokedOn(a, must(a.CRL())); !slices.Equal(got, []string{"0C", "B1"}) {
				t.Errorf("revoked %v", got)
			}
		})
	}
}

func TestImportWithoutList(t *testing.T) {
	pki, dir := newPKI(t), t.TempDir()
	must(0, os.Remove(filepath.Join(pki, "crl.pem")))
	if report := must(Import(pki, dir)); report.Revoked != 2 {
		t.Errorf("report %+v", report)
	}
}

func TestImportRefuses(t *testing.T) {
	write := func(name, text string) func(pki, dir string) {
		return func(pki, _ string) { must(0, os.WriteFile(filepath.Join(pki, name), []byte(text), 0o600)) }
	}
	cases := map[string]func(pki, dir string){
		"key of another authority": write("private/ca.key", string(pemOf("PRIVATE KEY", must(x509.MarshalPKCS8PrivateKey(ecKey()))))),
		"no key":                   func(pki, _ string) { must(0, os.Remove(filepath.Join(pki, "private/ca.key"))) },
		"no index":                 func(pki, _ string) { must(0, os.Remove(filepath.Join(pki, "index.txt"))) },
		"damaged index":            write("index.txt", valid+"R\t29040"),
		"unknown state":            write("index.txt", strings.Replace(revoked, "R\t", "X\t", 1)),
		"damaged serial":           write("index.txt", strings.Replace(revoked, "B1", "B1 ", 1)),
		"damaged date":             write("index.txt", strings.Replace(revoked, "260401194536Z", "yesterday", 1)),
		"damaged list":             write("crl.pem", "damaged"),
		"list of another authority": func(pki, _ string) {
			text := must(os.ReadFile(filepath.Join(newPKI(t), "crl.pem")))
			must(0, os.WriteFile(filepath.Join(pki, "crl.pem"), text, 0o644))
		},
		"second import": func(pki, dir string) { must(Import(pki, dir)) },
		"former ledger": func(_, dir string) { must(0, os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte("x"), 0o600)) },
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			pki, dir := newPKI(t), t.TempDir()
			prepare(pki, dir)
			before := contents(dir)
			if _, err := Import(pki, dir); err == nil {
				t.Error("no error")
			}
			if !maps.Equal(before, contents(dir)) {
				t.Errorf("left behind: %v", slices.Sorted(maps.Keys(contents(dir))))
			}
			if entries := must(os.ReadDir(dir)); len(entries) != len(before) {
				t.Errorf("left behind: %v", entries)
			}
		})
	}
}

// easyrsa creates files that only their owner reads. The start of OpenVPN UI opens them for the group.
func TestImportStopsAtUnreadableFiles(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	for _, name := range []string{"index.txt", "crl.pem", "private/ca.key", "issued", "issued/gateway.crt"} {
		pki, dir := newPKI(t), t.TempDir()
		path := filepath.Join(pki, name)
		must(0, os.Chmod(path, 0))
		var out, errs strings.Builder
		code := Main([]string{"import", pki}, func(string) string { return dir }, strings.NewReader(""), &out, &errs)
		must(0, os.Chmod(path, 0o700))
		if code != 1 || !strings.Contains(errs.String(), "Restart the container of OpenVPN UI") || len(contents(dir)) != 0 {
			t.Errorf("%s: code %d, %s%s", name, code, &out, &errs)
		}
	}
}
