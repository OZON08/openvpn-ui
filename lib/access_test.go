package lib

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OZON08/openvpn-ui/models"
)

const accessText = accessHeader + "10.0.70.50 10.0.70.99 home\n10.0.71.2 10.0.71.254 internet\n"

func accessRanges() []models.IPRange {
	guests, devices := ipRange(1, "Guests", "10.0.71.2", "10.0.71.254"), ipRange(2, "Devices", "10.0.70.50", "10.0.70.99")
	guests.Access, devices.Access = models.AccessInternet, models.AccessHome
	return []models.IPRange{guests, devices, ipRange(3, "Family", "10.0.70.10", "10.0.70.49")}
}

// accessServer is a directory like /etc/openvpn. State lines without the version, "" is a server before 0.7.0.
func accessServer(t *testing.T, version, state string) AccessFiles {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"run/version": version + "\n", "run/access.state": state} {
		if content == "" {
			continue
		}
		if err := errors.Join(os.MkdirAll(filepath.Join(dir, "run"), 0o755), os.MkdirAll(filepath.Join(dir, "config"), 0o755),
			os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	return AccessFiles{dir}
}

func stateOf(content string) string {
	return fmt.Sprintf("version 0.7.0\ntrust 10.0.70.0/24\nguest 10.0.71.0/24\nhome 192.168.0.0/24,192.168.9.0/24\nfile %x\n", sha256.Sum256([]byte(content)))
}

func TestAccessText(t *testing.T) {
	ranges := accessRanges()
	if got := accessOf(ranges); got != accessText {
		t.Errorf("got\n%s", got)
	}
	slices.Reverse(ranges)
	broken := ipRange(4, "Broken", "10.0.70.300", "x")
	broken.Access = models.AccessHome
	unknown := ipRange(5, "Unknown", "10.0.70.5", "10.0.70.6")
	unknown.Access = "all; id"
	if got := accessOf(append(ranges, broken, unknown)); got != accessText {
		t.Errorf("other order and broken ranges: got\n%s", got)
	}
	if got := accessOf(nil); got != accessHeader {
		t.Errorf("no ranges: got\n%s", got)
	}
}

func TestWriteAccess(t *testing.T) {
	files := accessServer(t, "0.7.0", stateOf(""))
	path := filepath.Join(files.dir, "config", "access.conf")
	if err := files.Write(accessRanges()); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(path)
	info, err := os.Stat(path)
	if err != nil || string(content) != accessText || info.Mode().Perm() != 0o644 {
		t.Fatalf("error %v, content\n%s", err, content)
	}
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(path, old, old)
	if err := files.Write(accessRanges()); err != nil {
		t.Error(err)
	}
	if info, _ := os.Stat(path); time.Since(info.ModTime()) < time.Minute {
		t.Error("the same rights are written again")
	}
	if err := files.Write(nil); err != nil {
		t.Error(err)
	}
	if content, _ := os.ReadFile(path); string(content) != accessHeader {
		t.Errorf("after the removal:\n%s", content)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("files are left: %v", entries)
	}
	if err := (AccessFiles{filepath.Join(files.dir, "missing")}).Write(nil); err == nil {
		t.Error("no error without the directory")
	}
}

// The README of openvpn-server describes the file for use by hand. Its restrictions must not vanish with an update of the UI.
func TestWriteAccessKeepsAFileWrittenByHand(t *testing.T) {
	files := accessServer(t, "0.7.0", stateOf(""))
	path := filepath.Join(files.dir, "config", "access.conf")
	const own = "10.0.70.50 10.0.70.99 home\n"
	for content, want := range map[string]error{own: ErrAccessByHand, "# note\n" + own: ErrAccessByHand, "": nil, "\n": nil} {
		_ = os.WriteFile(path, []byte(content), 0o644)
		if err := files.Write(accessRanges()); !errors.Is(err, want) {
			t.Errorf("%q: error %v", content, err)
		}
		if got, _ := os.ReadFile(path); (string(got) == content) != (want != nil) {
			t.Errorf("%q became\n%s", content, got)
		}
		if got := files.Read().ByHand; got != (want != nil) {
			t.Errorf("%q: by hand %v", content, got)
		}
	}
}

func TestReadAccess(t *testing.T) {
	got := accessServer(t, "0.7.0", stateOf(accessText)+"error line 3\nnew thing\n").Read()
	if !got.Supported || got.Error != "line 3" || fmt.Sprint(got.Trust, got.Guest, got.Home) != "[10.0.70.0/24] [10.0.71.0/24] [192.168.0.0/24 192.168.9.0/24]" {
		t.Errorf("got %+v", got)
	}
	for name, files := range map[string]AccessFiles{
		"no server":        {t.TempDir()},
		"older server":     accessServer(t, "0.6.5", ""),
		"after going back": accessServer(t, "0.6.5", stateOf(accessText)),
	} {
		if got := files.Read(); got.Supported || got.Active(accessRanges()) || len(got.Trust) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := accessServer(t, "0.7.0", strings.ReplaceAll(stateOf(""), "10.0.70.0/24", "<b>")).Read(); !got.Supported || len(got.Trust) != 0 || len(got.Guest) != 1 {
		t.Errorf("broken network: %+v", got)
	}
}

func TestAccessIsActive(t *testing.T) {
	files, ranges := accessServer(t, "0.7.0", stateOf(accessText)), accessRanges()
	if !files.Read().Active(ranges) {
		t.Error("the confirmed rights are not active")
	}
	ranges[0].Access = models.AccessHome
	if files.Read().Active(ranges) {
		t.Error("changed rights are active before the server confirms them")
	}
}

func TestWaitForAccess(t *testing.T) {
	files := accessServer(t, "0.7.0", stateOf(""))
	if start := time.Now(); files.Wait(accessRanges(), 300*time.Millisecond) || time.Since(start) < 300*time.Millisecond {
		t.Error("does not wait for the server")
	}
	time.AfterFunc(100*time.Millisecond, func() {
		_ = replaceFile(filepath.Join(files.dir, "run", "access.state"), stateOf(accessText), serverReads) // at once, as the server does
	})
	if start := time.Now(); !files.Wait(accessRanges(), 5*time.Second) || time.Since(start) > 2*time.Second {
		t.Error("does not notice the confirmation")
	}
	if start := time.Now(); accessServer(t, "0.6.5", "").Wait(accessRanges(), 5*time.Second) || time.Since(start) > time.Second {
		t.Error("waits for a server without access rights")
	}
}

func TestAccessHints(t *testing.T) {
	home := []netip.Prefix{netip.MustParsePrefix("192.168.0.0/24")}
	server := ServerAccess{Supported: true, Home: home}
	const dns = "push \"dhcp-option DNS 8.8.8.8\"\npush 'dhcp-option DNS 192.168.0.9'\npush \"dhcp-option DNS 10.0.70.1\"\n# push \"dhcp-option DNS 9.9.9.9\"\n"
	files := map[string]string{
		"camera": "ifconfig-push 10.0.70.55 255.255.255.0\niroute 192.168.50.0 255.255.255.0\n",
		"router": "ifconfig-push 10.0.70.12 255.255.255.0\niroute 192.168.51.0 255.255.255.0\n",
		"guest":  "ifconfig-push 10.0.71.9 255.255.255.0\n",
	}
	ranges := accessRanges()
	s := staticClients(t, clientsConf+dns+"server-ipv6 fd00::/64\n", files)
	got := s.AccessHints(ranges, server)
	if fmt.Sprint(got.HomeDNS, got.InternetDNS, got.IPv6, got.Behind) != "[8.8.8.8] [192.168.0.9] true [camera]" {
		t.Errorf("got %+v", got)
	}
	if got := s.AccessHints(ranges[2:], server); got.HomeDNS != nil || got.InternetDNS != nil || got.IPv6 || got.Behind != nil {
		t.Errorf("hints without a restricted range: %+v", got)
	}
	if got := s.AccessHints(ranges[:1], server); got.HomeDNS != nil || got.InternetDNS == nil || got.Behind != nil {
		t.Errorf("only guests: %+v", got)
	}
	if got := s.AccessHints(ranges, ServerAccess{}); got.HomeDNS != nil || got.IPv6 {
		t.Errorf("hints although no rights apply: %+v", got)
	}
	if got := staticClients(t, clientsConf, nil).AccessHints(ranges, server); got.HomeDNS != nil || got.InternetDNS != nil || got.IPv6 {
		t.Errorf("hints without a reason: %+v", got)
	}
}

// A file of root is not readable for the UI, but the UI could still replace it.
func TestAccessKeepsUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read every file")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config", "access.conf")
	const own = "10.0.70.50 10.0.70.99 home\n"
	for _, err := range []error{os.Mkdir(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(own), 0o600), os.Chmod(path, 0)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	files := AccessFiles{dir}
	if err := files.Write(accessRanges()); !errors.Is(err, ErrAccessByHand) {
		t.Errorf("got error %v", err)
	}
	if !files.Read().ByHand {
		t.Error("the page does not learn about the file")
	}
	_ = os.Chmod(path, 0o600)
	if content, _ := os.ReadFile(path); string(content) != own {
		t.Errorf("the file is replaced: %q", content)
	}
}
