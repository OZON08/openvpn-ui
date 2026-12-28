package lib

import (
	"cmp"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/core/logs"
)

var (
	ErrNetworksUnknown = errors.New("server.conf has no usable network for static addresses")
	ErrAddressInvalid  = errors.New("not an IPv4 address")
	ErrAddressOutside  = errors.New("the address is in no network of the server")
	ErrAddressReserved = errors.New("the address belongs to the network or its gateway")
	errClientName      = errors.New("invalid name: only alphanumeric characters, dots, underscores and hyphens allowed")
)

// AddressTakenError names the client that has the address.
type AddressTakenError struct{ Name string }

func (e AddressTakenError) Error() string {
	return fmt.Sprintf("the address is taken by %q", e.Name)
}

// staticClientsMu covers the check and the write, so nobody else takes the address in between.
var staticClientsMu sync.Mutex

const staticClientTemp = ".address-"

// StaticClients holds the static addresses of the clients. The files in its directory are the only
// truth for the addresses, and server.conf is the only truth for the networks.
type StaticClients struct{ conf, dir string }

// OpenStaticClients uses the current server.conf. If it cannot be read, only dynamic addresses are possible.
func OpenStaticClients() StaticClients {
	conf, _ := os.ReadFile(filepath.Join(state.GlobalCfg.OVConfigPath, "server.conf"))
	return StaticClients{conf: string(conf), dir: filepath.Join(state.GlobalCfg.OVConfigPath, "staticclients")}
}

// ShowIn puts the current addresses into the list of certificates. The index only knows the first one.
func (s StaticClients) ShowIn(certs []*Cert) {
	addresses := s.Addresses()
	for _, cert := range certs {
		cert.Details.LocalIP = cmp.Or(addresses[cert.Details.Name], dynamicPool)
	}
}

// WithoutGateway returns the clients that need another line in their file.
func (s StaticClients) WithoutGateway() []GatewayFix {
	return ClientsWithoutGateway(s.conf, s.dir)
}

// files returns the content of each file by the name of its client.
func (s StaticClients) files() map[string]string {
	entries, _ := os.ReadDir(s.dir)
	files := make(map[string]string, len(entries))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), staticClientTemp) {
			continue
		}
		if content, err := os.ReadFile(filepath.Join(s.dir, entry.Name())); err == nil {
			files[entry.Name()] = string(content)
		}
	}
	return files
}

// HasDefault reports a file that OpenVPN only uses for clients without an own file.
func (s StaticClients) HasDefault() bool {
	_, err := os.Stat(filepath.Join(s.dir, "DEFAULT"))
	return err == nil
}

// Networks returns the networks of the server for clients. A route can also lead to a network behind a client,
// which has an iroute in the file of this client.
func (s StaticClients) Networks() ([]Network, error) {
	for _, unit := range parseConf(s.conf) {
		if unit.name == "topology" && unit.key != "topology subnet" {
			return nil, ErrNetworksUnknown // the second value of ifconfig-push is no mask there
		}
	}
	var behind []netip.Prefix
	for _, content := range s.files() {
		for _, unit := range parseConf(content) {
			if fields := strings.Fields(unit.key); unit.name == "iroute" && len(fields) > 2 {
				if prefix, ok := parseNetwork(fields[1], fields[2]); ok {
					behind = append(behind, prefix)
				}
			}
		}
	}
	networks := slices.DeleteFunc(parseNetworks(s.conf), func(n Network) bool {
		return !n.Server && slices.ContainsFunc(behind, n.Overlaps)
	})
	if len(networks) == 0 {
		return nil, ErrNetworksUnknown
	}
	return networks, nil
}

// Addresses returns the static address of each client that has one.
func (s StaticClients) Addresses() map[string]string {
	addresses := map[string]string{}
	for name, content := range s.files() {
		for _, unit := range parseConf(content) {
			if fields := strings.Fields(unit.key); unit.name == "ifconfig-push" && len(fields) > 1 {
				addresses[name] = fields[1]
			}
		}
	}
	return addresses
}

// Check reports why a client cannot get an address. An empty address is a dynamic one.
// connected maps the addresses in use to their clients.
func (s StaticClients) Check(name, address string, connected map[string]string) error {
	if address == "" {
		return nil
	}
	ip, err := netip.ParseAddr(address)
	if err != nil || !ip.Is4() {
		return ErrAddressInvalid
	}
	networks, err := s.Networks()
	if err != nil {
		return err
	}
	n, ok := networkOf(networks, ip)
	if !ok {
		return ErrAddressOutside
	}
	if n.reserved(ip) {
		return ErrAddressReserved
	}
	for other, taken := range s.Addresses() {
		if taken == address && other != name {
			return AddressTakenError{other}
		}
	}
	if other, ok := connected[address]; ok && other != name {
		return AddressTakenError{other}
	}
	return nil
}

// Set gives a client a static address, or a dynamic one if it is empty. Other settings in its file stay.
// The returned function restores the former file.
func (s StaticClients) Set(name, address string, connected map[string]string) (undo func(), err error) {
	if !SafeNameRegex.MatchString(name) || strings.Trim(name, ".") == "" {
		return nil, errClientName
	}
	staticClientsMu.Lock()
	defer staticClientsMu.Unlock()
	if err := s.Check(name, address, connected); err != nil {
		return nil, err
	}
	before, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	lines := ""
	if address != "" {
		lines = AddressConfig(s.conf, address)
	}
	if err := s.write(name, replaceAddress(string(before), lines)); err != nil {
		return nil, err
	}
	return func() {
		staticClientsMu.Lock()
		defer staticClientsMu.Unlock()
		if err := s.write(name, string(before)); err != nil {
			logs.Error("the former address of %s could not be restored: %v", name, err)
		}
	}, nil
}

// write replaces the file at once, so OpenVPN never reads a part of it. An empty file is removed.
func (s StaticClients) write(name, content string) error {
	path := filepath.Join(s.dir, name)
	if strings.TrimSpace(content) == "" {
		if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return replaceFile(path, content, serverReads)
}

// serverReads is for files without secrets, which OpenVPN reads as nobody.
const serverReads = 0o644

// replaceFile writes a file for the server at once, so nobody reads a part of it.
func replaceFile(path, content string, mode os.FileMode) error {
	file, err := os.CreateTemp(filepath.Dir(path), staticClientTemp)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.WriteString(content)
	if err = errors.Join(err, file.Chmod(mode), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// replaceAddress puts the lines in the place of the former address, or at the top.
func replaceAddress(content, lines string) string {
	var kept strings.Builder
	place := 0
	for line := range strings.Lines(content) {
		if !isAddressLine(line) {
			kept.WriteString(line)
		} else if place == 0 {
			place = kept.Len()
		}
	}
	rest := kept.String()
	return rest[:place] + lines + rest[place:]
}

// isAddressLine finds the lines of AddressConfig.
func isAddressLine(line string) bool {
	fields := strings.Fields(line)
	return len(fields) > 0 && fields[0] == "ifconfig-push" ||
		len(fields) > 1 && fields[0] == "push" && strings.Trim(fields[1], `"'`) == "route-gateway"
}
