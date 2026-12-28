package lib

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const clientsConf = "server 10.0.70.0 255.255.255.0\nroute 10.0.71.0 255.255.255.0\nroute 192.168.178.0 255.255.255.0\n"

func staticClients(t *testing.T, conf string, files map[string]string) StaticClients {
	t.Helper()
	s := StaticClients{conf: conf, dir: t.TempDir()}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(s.dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s StaticClients) mustRead(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestNetworksLeaveOutNetworksBehindClients(t *testing.T) {
	s := staticClients(t, clientsConf, map[string]string{"site": "iroute 192.168.178.0 255.255.255.0\n"})
	networks, err := s.Networks()
	if err != nil || len(networks) != 2 || networks[0].String() != "10.0.70.0/24" || !networks[0].Server ||
		networks[1].String() != "10.0.71.0/24" || networks[1].Server {
		t.Errorf("got %v, error %v", networks, err)
	}
}

func TestNetworksNeedTopologySubnet(t *testing.T) {
	for conf, known := range map[string]bool{
		"":                                false,
		"port 1194\n":                     false,
		"topology net30\n" + clientsConf:  false,
		"topology p2p\n" + clientsConf:    false,
		"topology subnet\n" + clientsConf: true,
		clientsConf:                       true,
	} {
		_, err := staticClients(t, conf, nil).Networks()
		if known != (err == nil) || !known && !errors.Is(err, ErrNetworksUnknown) {
			t.Errorf("%q: error %v", conf, err)
		}
	}
}

func TestCheckAddress(t *testing.T) {
	s := staticClients(t, clientsConf, map[string]string{"alice": "ifconfig-push 10.0.70.7 255.255.255.0\n"})
	connected := map[string]string{"10.0.70.30": "carol", "10.0.70.31": "bob"}
	for address, want := range map[string]error{
		"":                    nil,
		"10.0.70.8":           nil,
		"10.0.70.31":          nil, // bob uses it now
		"10.0.71.200":         nil,
		"10.0.70.0":           ErrAddressReserved,
		"10.0.70.1":           ErrAddressReserved,
		"10.0.70.255":         ErrAddressReserved,
		"10.0.71.1":           ErrAddressReserved,
		"10.0.99.1":           ErrAddressOutside,
		"abc":                 ErrAddressInvalid,
		"2001:db8::1":         ErrAddressInvalid,
		"10.0.70.8\nup":       ErrAddressInvalid,
		"10.0.70.8; rm -rf /": ErrAddressInvalid,
		"10.0.70.7":           AddressTakenError{"alice"},
		"10.0.70.30":          AddressTakenError{"carol"},
	} {
		if err := s.Check("bob", address, connected); !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", address, err, want)
		}
	}
	if err := s.Check("alice", "10.0.70.7", nil); err != nil {
		t.Errorf("own address: %v", err)
	}
}

func TestSetKeepsOtherLines(t *testing.T) {
	s := staticClients(t, clientsConf, map[string]string{
		"site": "# site\r\nifconfig-push 10.0.71.5 255.255.255.0\r\npush \"route-gateway 10.0.71.1\"\r\n#ifconfig-push 1.2.3.4 255.0.0.0\r\niroute 192.168.1.0 255.255.255.0\r\n",
		"hand": "iroute 192.168.2.0 255.255.255.0",
	})
	for name, want := range map[string]string{
		"site": "# site\r\nifconfig-push 10.0.71.6 255.255.255.0\npush \"route-gateway 10.0.71.1\"\n#ifconfig-push 1.2.3.4 255.0.0.0\r\niroute 192.168.1.0 255.255.255.0\r\n",
		"hand": "ifconfig-push 10.0.70.9 255.255.255.0\niroute 192.168.2.0 255.255.255.0",
	} {
		address := map[string]string{"site": "10.0.71.6", "hand": "10.0.70.9"}[name]
		if _, err := s.Set(name, address, nil); err != nil {
			t.Fatal(err)
		}
		if got := s.mustRead(t, name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		if got := s.Addresses()[name]; got != address {
			t.Errorf("%s has the address %q", name, got)
		}
	}
	info, err := os.Stat(filepath.Join(s.dir, "site"))
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("OpenVPN reads the file as nobody: %v %v", info.Mode(), err)
	}
}

func TestSetDynamic(t *testing.T) {
	s := staticClients(t, "", map[string]string{ // also without known networks
		"only": "ifconfig-push 10.0.71.5 255.255.255.0\npush \"route-gateway 10.0.71.1\"\n",
		"site": "ifconfig-push 10.0.71.6 255.255.255.0\niroute 192.168.1.0 255.255.255.0\n",
	})
	for _, name := range []string{"only", "site", "missing"} {
		if _, err := s.Set(name, "", nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if files, _ := os.ReadDir(s.dir); len(files) != 1 || s.mustRead(t, "site") != "iroute 192.168.1.0 255.255.255.0\n" {
		t.Errorf("left: %v", files)
	}
	if _, err := s.Set("../evil", "", nil); err == nil {
		t.Error("a path is no name")
	}
}

func TestSetCanBeUndone(t *testing.T) {
	const before = "ifconfig-push 10.0.71.5 255.255.255.0\niroute 192.168.1.0 255.255.255.0\n"
	s := staticClients(t, clientsConf, map[string]string{"site": before})
	for _, name := range []string{"site", "new"} {
		undo, err := s.Set(name, "10.0.70.9", nil)
		if err != nil {
			t.Fatal(err)
		}
		undo()
	}
	if files, _ := os.ReadDir(s.dir); len(files) != 1 || s.mustRead(t, "site") != before {
		t.Errorf("left: %v", files)
	}
}

func TestSetTwiceAtTheSameTime(t *testing.T) {
	s := staticClients(t, clientsConf, nil)
	var wg sync.WaitGroup
	var succeeded atomic.Int32
	for i := range 20 {
		wg.Go(func() {
			if _, err := s.Set(fmt.Sprintf("client%d", i), "10.0.70.9", nil); err == nil {
				succeeded.Add(1)
			}
		})
	}
	wg.Wait()
	files, _ := os.ReadDir(s.dir)
	if succeeded.Load() != 1 || len(files) != 1 || !strings.HasPrefix(files[0].Name(), "client") {
		t.Errorf("%d succeeded, files %v", succeeded.Load(), files)
	}
}
