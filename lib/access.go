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
	content, err := os.ReadFile(f.wanted())
	if err != nil {
		return !errors.Is(err, os.ErrNotExist) // the UI can read its own files
	}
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
	return replaceFile(f.wanted(), text, serverReads)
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

// AccessHints names what does not work as expected with the restricted ranges.
type AccessHints struct {
	HomeDNS, InternetDNS []string // pushed DNS servers that clients with these rights do not reach
	IPv6                 bool     // the rights do not cover it
	Behind               []string // clients with networks behind them, which the rights do not cover
}

// AccessHints compares the rights with server.conf and the files of the clients.
func (s StaticClients) AccessHints(ranges []models.IPRange, access ServerAccess) AccessHints {
	var hints AccessHints
	restricted := slices.DeleteFunc(slices.Clone(ranges), func(r models.IPRange) bool { return r.Access == "" })
	if !access.Supported || len(restricted) == 0 {
		return hints
	}
	has := func(right string) bool {
		return slices.ContainsFunc(restricted, func(r models.IPRange) bool { return r.Access == right })
	}
	var gateways []netip.Addr
	for _, n := range parseNetworks(s.conf) {
		gateways = append(gateways, n.Addr().Next())
	}
	for _, unit := range parseConf(s.conf) {
		hints.IPv6 = hints.IPv6 || unit.name == "server-ipv6"
		fields := strings.Fields(strings.NewReplacer(`"`, " ", "'", " ").Replace(unit.key))
		if len(fields) < 4 || fields[0] != "push" || fields[1] != "dhcp-option" || fields[2] != "DNS" {
			continue
		}
		ip, err := netip.ParseAddr(fields[3])
		if err != nil || !ip.Is4() || slices.Contains(gateways, ip) {
			continue
		}
		inHome := slices.ContainsFunc(access.Home, func(n netip.Prefix) bool { return n.Contains(ip) })
		if has(models.AccessHome) && !inHome {
			hints.HomeDNS = append(hints.HomeDNS, fields[3])
		}
		if has(models.AccessInternet) && (inHome || ip.IsPrivate()) {
			hints.InternetDNS = append(hints.InternetDNS, fields[3])
		}
	}
	addresses := s.Addresses()
	for name, content := range s.files() {
		ip, err := netip.ParseAddr(addresses[name])
		if err != nil || !slices.ContainsFunc(parseConf(content), func(u confUnit) bool { return u.name == "iroute" }) {
			continue
		}
		if slices.ContainsFunc(restricted, func(r models.IPRange) bool {
			own, _, err := parseSpan(r.First, r.Last)
			return err == nil && own.overlaps(span{ip, ip})
		}) {
			hints.Behind = append(hints.Behind, name)
		}
	}
	slices.Sort(hints.Behind)
	return hints
}
