package lib

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const networkConf = `port 1194
server 10.0.70.0 255.255.255.0           # Trusted VPN subnet
route 10.0.71.0 255.255.255.0            # Route to Guest VPN subnet
route 10.8.0.0 255.255.240.0 vpn_gateway 5
# route 10.9.0.0 255.255.255.0
route 192.0.2.7
route example.org 255.255.255.0
push "route 10.0.60.0 255.255.255.0"
`

func TestAddressConfig(t *testing.T) {
	for ip, want := range map[string]string{
		"10.0.70.7":  "ifconfig-push 10.0.70.7 255.255.255.0\n",
		"10.0.71.33": "ifconfig-push 10.0.71.33 255.255.255.0\npush \"route-gateway 10.0.71.1\"\n",
		"10.0.71.1":  "ifconfig-push 10.0.71.1 255.255.255.0\npush \"route-gateway 10.0.71.2\"\n",
		"10.8.3.4":   "ifconfig-push 10.8.3.4 255.255.240.0\npush \"route-gateway 10.8.0.1\"\n",
		"10.0.60.5":  "ifconfig-push 10.0.60.5 255.255.255.0\n", // no network of the server
		"192.0.2.7":  "ifconfig-push 192.0.2.7 255.255.255.0\n", // a single host is no network for clients
	} {
		if got := AddressConfig(networkConf, ip); got != want {
			t.Errorf("%s: got %q, want %q", ip, got, want)
		}
	}
	if got := AddressConfig("server 10.0.70.0 255.255.254.0\n", "10.0.71.5"); got != "ifconfig-push 10.0.71.5 255.255.254.0\n" {
		t.Errorf("wide server network: %q", got)
	}
}

func TestClientsWithoutGateway(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"trusted": "ifconfig-push 10.0.70.7 255.255.255.0\n",
		"guest":   "ifconfig-push 10.0.71.5 255.255.255.0\r\niroute 192.168.1.0 255.255.255.0\r\n",
		"fixed":   "ifconfig-push 10.0.71.6 255.255.255.0\npush \"route-gateway 10.0.71.1\"\n",
		"wide":    "ifconfig-push 10.0.71.7 255.255.254.0\n",
		"broken":  "ifconfig-push\n",
		"site":    "iroute 10.0.71.0 255.255.255.0\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	want := []GatewayFix{{Name: "guest", Line: `push "route-gateway 10.0.71.1"`}}
	if got := ClientsWithoutGateway(networkConf, dir); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := ClientsWithoutGateway("", dir); len(got) != 0 {
		t.Errorf("without a server network: %+v", got)
	}
}
