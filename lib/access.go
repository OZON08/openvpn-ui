package lib

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/OZON08/openvpn-ui/models"
	"github.com/OZON08/openvpn-ui/state"
)

// accessHeader marks a file of the UI. Only such a file is replaced.
const accessHeader = "# Written by openvpn-ui, change the rights on its page \"IP ranges\"\n"

// ErrAccessByHand protects restrictions that somebody else wrote into the file.
var ErrAccessByHand = errors.New("config/access.conf was not written by openvpn-ui")

var accessMu sync.Mutex

// AccessFiles hands the access rights of the ranges over to openvpn-server, which builds its firewall
// rules from config/access.conf and confirms them in run/access.state.
type AccessFiles struct{ dir string }

func OpenAccessFiles() AccessFiles { return AccessFiles{state.GlobalCfg.OVConfigPath} }

// ServerAccess is what the server told about its firewall.
type ServerAccess struct {
	Supported          bool // since openvpn-server 0.7.0
	ByHand             bool // the wanted rights are not from the UI
	Trust, Guest, Home []netip.Prefix
	File, Error        string // checksum of the rights that apply, and what is wrong with newer ones
}

// Active reports whether the server applies the rights of these ranges.
func (a ServerAccess) Active(ranges []models.IPRange) bool {
	return a.Supported && a.File == fmt.Sprintf("%x", sha256.Sum256([]byte(accessOf(ranges))))
}

// accessOf returns the file for the server. Ranges with full access need no line.
func accessOf(ranges []models.IPRange) string {
	type line struct {
		span
		access string
	}
	var lines []line
	for _, r := range ranges {
		own, _, err := parseSpan(r.First, r.Last)
		if err == nil && (r.Access == models.AccessHome || r.Access == models.AccessInternet) {
			lines = append(lines, line{own, r.Access})
		}
	}
	slices.SortFunc(lines, func(a, b line) int {
		return cmp.Or(a.first.Compare(b.first), a.last.Compare(b.last), cmp.Compare(a.access, b.access))
	})
	text := accessHeader
	for _, l := range lines {
		text += fmt.Sprintf("%s %s %s\n", l.first, l.last, l.access)
	}
	return text
}

func (f AccessFiles) wanted() string { return filepath.Join(f.dir, "config", "access.conf") }

func (f AccessFiles) byHand() bool {
	content, _ := os.ReadFile(f.wanted())
	text := string(content)
	return strings.TrimSpace(text) != "" && !strings.HasPrefix(text, accessHeader)
}

// Write tells the server the rights of all ranges.
func (f AccessFiles) Write(ranges []models.IPRange) error {
	if f.byHand() {
		return ErrAccessByHand
	}
	text := accessOf(ranges)
	if content, err := os.ReadFile(f.wanted()); err == nil && string(content) == text {
		return nil
	}
	return replaceFile(f.wanted(), text)
}

// Read returns the answer of the server. After going back to an older server its last answer is
// still there, but does not count.
func (f AccessFiles) Read() ServerAccess {
	access := ServerAccess{ByHand: f.byHand()}
	content, err := os.ReadFile(filepath.Join(f.dir, "run", "access.state"))
	if err != nil {
		return access
	}
	values := map[string]string{}
	for line := range strings.Lines(string(content)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		values[key] = value
	}
	if version := ServerVersion(f.dir); version == "" || version != values["version"] {
		return access
	}
	access.Supported, access.File, access.Error = true, values["file"], values["error"]
	access.Trust, access.Guest, access.Home = ParseSubnets(values["trust"]), ParseSubnets(values["guest"]), ParseSubnets(values["home"])
	return access
}

// Wait returns whether the server confirms the rights within the limit. It looks for them every 2 seconds.
func (f AccessFiles) Wait(ranges []models.IPRange, limit time.Duration) bool {
	for end := time.Now().Add(limit); ; time.Sleep(100 * time.Millisecond) {
		access := f.Read()
		if active := access.Active(ranges); active || !access.Supported || !time.Now().Before(end) {
			return active
		}
	}
}

// SyncAccess writes the rights of the stored ranges.
func SyncAccess() error {
	accessMu.Lock()
	defer accessMu.Unlock()
	ranges, err := models.IPRanges()
	if err != nil {
		return err
	}
	return OpenAccessFiles().Write(ranges)
}

// ParseSubnets reads the subnets of a setting such as HOME_SUB, separated by commas.
func ParseSubnets(list string) []netip.Prefix {
	var subnets []netip.Prefix
	for text := range strings.SplitSeq(list, ",") {
		if subnet, err := netip.ParsePrefix(strings.TrimSpace(text)); err == nil {
			subnets = append(subnets, subnet.Masked())
		}
	}
	return subnets
}
