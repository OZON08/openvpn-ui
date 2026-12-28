package monitor

import (
	"path/filepath"
	"testing"
	"time"
)

func testdata(name string) string {
	return filepath.Join("testdata", name)
}

// ---------------------------------------------------------------------------
// ParseStatusLog — error paths
// ---------------------------------------------------------------------------

func TestParseStatusLog_FileNotFound(t *testing.T) {
	clients, err := ParseStatusLog("/nonexistent/openvpn-status.log")
	if err == nil {
		t.Fatal("expected error for non-existent file, got nil")
	}
	if clients != nil {
		t.Errorf("expected nil slice on error, got %v", clients)
	}
}

func TestParseStatusLog_EmptyFile(t *testing.T) {
	clients, err := ParseStatusLog(testdata("empty.log"))
	if err != nil {
		t.Fatalf("expected no error for empty file, got: %v", err)
	}
	if clients == nil {
		t.Error("expected non-nil slice for empty file, got nil")
	}
	if len(clients) != 0 {
		t.Errorf("expected 0 clients, got %d", len(clients))
	}
}

// ---------------------------------------------------------------------------
// ParseStatusLog — v2 format
// ---------------------------------------------------------------------------

func TestParseStatusLog_V2(t *testing.T) {
	clients, err := ParseStatusLog(testdata("v2-basic.log"))
	if err != nil {
		t.Fatalf("ParseStatusLog: %v", err)
	}
	if len(clients) != 2 {
		t.Fatalf("expected 2 clients, got %d: %+v", len(clients), clients)
	}

	// Map iteration order is not guaranteed — look up by CommonName.
	byName := make(map[string]StatusClient, len(clients))
	for _, c := range clients {
		byName[c.CommonName] = c
	}

	alice, ok := byName["alice"]
	if !ok {
		t.Fatal("missing client 'alice'")
	}
	if alice.RealIP != "192.168.1.10" {
		t.Errorf("alice.RealIP: want %q, got %q", "192.168.1.10", alice.RealIP)
	}
	if alice.RealPort != "51234" {
		t.Errorf("alice.RealPort: want %q, got %q", "51234", alice.RealPort)
	}
	if alice.BytesReceived != 102400 {
		t.Errorf("alice.BytesReceived: want 102400, got %d", alice.BytesReceived)
	}
	if alice.BytesSent != 204800 {
		t.Errorf("alice.BytesSent: want 204800, got %d", alice.BytesSent)
	}
	if alice.VirtualIP != "10.8.0.2" {
		t.Errorf("alice.VirtualIP: want %q, got %q", "10.8.0.2", alice.VirtualIP)
	}
	wantAlice := time.Unix(1750416000, 0).UTC()
	if !alice.ConnectedAt.Equal(wantAlice) {
		t.Errorf("alice.ConnectedAt: want %v, got %v", wantAlice, alice.ConnectedAt)
	}

	bob, ok := byName["bob"]
	if !ok {
		t.Fatal("missing client 'bob'")
	}
	if bob.RealIP != "10.0.0.5" {
		t.Errorf("bob.RealIP: want %q, got %q", "10.0.0.5", bob.RealIP)
	}
	if bob.RealPort != "49123" {
		t.Errorf("bob.RealPort: want %q, got %q", "49123", bob.RealPort)
	}
	if bob.BytesReceived != 512 {
		t.Errorf("bob.BytesReceived: want 512, got %d", bob.BytesReceived)
	}
	if bob.BytesSent != 1024 {
		t.Errorf("bob.BytesSent: want 1024, got %d", bob.BytesSent)
	}
	if bob.VirtualIP != "10.8.0.3" {
		t.Errorf("bob.VirtualIP: want %q, got %q", "10.8.0.3", bob.VirtualIP)
	}
	wantBob := time.Unix(1750419600, 0).UTC()
	if !bob.ConnectedAt.Equal(wantBob) {
		t.Errorf("bob.ConnectedAt: want %v, got %v", wantBob, bob.ConnectedAt)
	}
}

// ---------------------------------------------------------------------------
// ParseStatusLog — v3 format
// ---------------------------------------------------------------------------

func TestParseStatusLog_V3(t *testing.T) {
	clients, err := ParseStatusLog(testdata("v3-basic.log"))
	if err != nil {
		t.Fatalf("ParseStatusLog: %v", err)
	}
	if len(clients) != 1 {
		t.Fatalf("expected 1 client, got %d: %+v", len(clients), clients)
	}
	c := clients[0]
	if c.CommonName != "carol" {
		t.Errorf("CommonName: want %q, got %q", "carol", c.CommonName)
	}
	if c.RealIP != "172.16.0.1" {
		t.Errorf("RealIP: want %q, got %q", "172.16.0.1", c.RealIP)
	}
	if c.RealPort != "60000" {
		t.Errorf("RealPort: want %q, got %q", "60000", c.RealPort)
	}
	if c.BytesReceived != 307200 {
		t.Errorf("BytesReceived: want 307200, got %d", c.BytesReceived)
	}
	if c.BytesSent != 614400 {
		t.Errorf("BytesSent: want 614400, got %d", c.BytesSent)
	}
	// VirtualIP comes from the ROUTING_TABLE line (CLIENT_LIST field[3] is empty).
	if c.VirtualIP != "10.8.0.4" {
		t.Errorf("VirtualIP: want %q, got %q", "10.8.0.4", c.VirtualIP)
	}
	want := time.Unix(1750412400, 0).UTC()
	if !c.ConnectedAt.Equal(want) {
		t.Errorf("ConnectedAt: want %v, got %v", want, c.ConnectedAt)
	}
}

// status-version 3 separates the columns by tabs, so a name can contain a comma.
func TestParseStatusLog_V3Tabs(t *testing.T) {
	clients, err := ParseStatusLog(testdata("v3-tabs.log"))
	if err != nil {
		t.Fatalf("ParseStatusLog: %v", err)
	}
	if len(clients) != 2 {
		t.Fatalf("expected 2 clients, got %d: %+v", len(clients), clients)
	}
	got := map[string]StatusClient{}
	for _, c := range clients {
		got[c.CommonName] = c
	}
	since := time.Unix(1781946000, 0).UTC()
	for _, want := range []StatusClient{
		{CommonName: "erin", RealIP: "203.0.113.10", RealPort: "50001", BytesReceived: 100, BytesSent: 200, ConnectedAt: since, VirtualIP: "10.8.0.2"},
		{CommonName: "frank, laptop", RealIP: "203.0.113.11", RealPort: "50002", BytesReceived: 300, BytesSent: 400, ConnectedAt: since, VirtualIP: "10.8.0.3"},
	} {
		if got[want.CommonName] != want {
			t.Errorf("want %+v, got %+v", want, got[want.CommonName])
		}
	}
}

// ---------------------------------------------------------------------------
// ParseStatusLog — IPv6 real address
// ---------------------------------------------------------------------------

func TestParseStatusLog_IPv6Real(t *testing.T) {
	clients, err := ParseStatusLog(testdata("v2-ipv6.log"))
	if err != nil {
		t.Fatalf("ParseStatusLog: %v", err)
	}
	if len(clients) != 1 {
		t.Fatalf("expected 1 client, got %d: %+v", len(clients), clients)
	}
	c := clients[0]
	if c.CommonName != "dave" {
		t.Errorf("CommonName: want %q, got %q", "dave", c.CommonName)
	}
	if c.RealIP != "::1" {
		t.Errorf("RealIP: want %q, got %q", "::1", c.RealIP)
	}
	if c.RealPort != "54321" {
		t.Errorf("RealPort: want %q, got %q", "54321", c.RealPort)
	}
	if c.VirtualIP != "10.8.0.5" {
		t.Errorf("VirtualIP: want %q, got %q", "10.8.0.5", c.VirtualIP)
	}
}

// ---------------------------------------------------------------------------
// parseConnectedSince — table test
// ---------------------------------------------------------------------------

func TestParseConnectedSince(t *testing.T) {
	cases := []struct {
		input    string
		wantZero bool
	}{
		// All layouts the function recognises
		{"2026-12-28 09:00:00", false},                // time.DateTime, as OpenVPN 2.7 writes it
		{"Thu Jun 20 10:00:00 2026", false},           // time.ANSIC
		{"Thu Jun  5 10:00:00 2026", false},            // double-space day variant
		{"Mon Jan 2 10:00:00 2026", false},            // single-space day variant
		{"Thu, 20 Jun 2026 10:00:00 UTC", false},       // time.RFC1123
		{"2026-06-20T10:00:00Z", false},                // time.RFC3339
		// Fallback cases
		{"", true},              // empty → zero time
		{"not a timestamp", true}, // garbage → zero time
	}
	for _, tc := range cases {
		got := parseConnectedSince(tc.input)
		if tc.wantZero && !got.IsZero() {
			t.Errorf("parseConnectedSince(%q): want zero time, got %v", tc.input, got)
		}
		if !tc.wantZero && got.IsZero() {
			t.Errorf("parseConnectedSince(%q): want non-zero time, got zero", tc.input)
		}
	}
}

// ---------------------------------------------------------------------------
// splitHostPort — table test
// ---------------------------------------------------------------------------

func TestSplitHostPort(t *testing.T) {
	cases := []struct {
		input, wantHost, wantPort string
	}{
		{"192.168.1.1:51234", "192.168.1.1", "51234"}, // IPv4 with port
		{"[::1]:54321", "::1", "54321"},                // IPv6 bracketed with port
		{"hostname", "hostname", ""},                   // bare host, no port
		{"", "", ""},                                   // empty string
	}
	for _, tc := range cases {
		host, port := splitHostPort(tc.input)
		if host != tc.wantHost || port != tc.wantPort {
			t.Errorf("splitHostPort(%q): want (%q, %q), got (%q, %q)",
				tc.input, tc.wantHost, tc.wantPort, host, port)
		}
	}
}

// ---------------------------------------------------------------------------
// FormatAddr — table test
// ---------------------------------------------------------------------------

func TestFormatAddr(t *testing.T) {
	cases := []struct {
		host, port, want string
	}{
		{"192.168.1.1", "51234", "192.168.1.1:51234"}, // host + port
		{"192.168.1.1", "", "192.168.1.1"},             // host only
		{"", "", ""},                                   // both empty
	}
	for _, tc := range cases {
		got := FormatAddr(tc.host, tc.port)
		if got != tc.want {
			t.Errorf("FormatAddr(%q, %q): want %q, got %q", tc.host, tc.port, tc.want, got)
		}
	}
}

// With duplicate-cn, several connections share one common name.
func TestParseStatusLog_DuplicateCN(t *testing.T) {
	for _, name := range []string{"v2-duplicate-cn.log", "v3-duplicate-cn.log"} {
		clients, err := ParseStatusLog(testdata(name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(clients) != 2 {
			t.Fatalf("%s: expected 2 clients, got %d: %+v", name, len(clients), clients)
		}
		got := map[string]StatusClient{}
		for _, c := range clients {
			got[c.RealIP] = c
		}
		first, second := got["203.0.113.10"], got["203.0.113.11"]
		if first.VirtualIP != "10.0.70.2" || first.BytesReceived != 100 {
			t.Errorf("%s: first client: %+v", name, first)
		}
		if second.VirtualIP != "10.0.70.3" || second.BytesReceived != 300 {
			t.Errorf("%s: second client: %+v", name, second)
		}
	}
}

// OpenVPN 2.6 and later put the protocol in front of the address.
func TestSplitHostPort_ProtocolPrefix(t *testing.T) {
	for in, want := range map[string][2]string{
		"udp4:172.18.0.5:51929":      {"172.18.0.5", "51929"},
		"tcp4-server:203.0.113.1:80": {"203.0.113.1", "80"},
		"udp6:[2001:db8::1]:1194":    {"2001:db8::1", "1194"},
		"udp:203.0.113.2:1":          {"203.0.113.2", "1"},
	} {
		host, port := splitHostPort(in)
		if host != want[0] || port != want[1] {
			t.Errorf("%q: got %q %q, want %q", in, host, port, want)
		}
	}
}

// The IPv6 address of the client line counts if there is no IPv4 address, even
// without a route or with a client network in front of it.
func TestParseStatusLog_IPv6Virtual(t *testing.T) {
	clients, err := ParseStatusLog(testdata("v3-ipv6.log"))
	if err != nil {
		t.Fatalf("ParseStatusLog: %v", err)
	}
	got := map[string]string{}
	for _, c := range clients {
		got[c.CommonName] = c.VirtualIP
	}
	for name, want := range map[string]string{
		"no-route":      "2001:db8:42::7",
		"network-first": "2001:db8:42::8",
		"dual-stack":    "10.0.70.2",
	} {
		if got[name] != want {
			t.Errorf("%s: want %q, got %q", name, want, got[name])
		}
	}
}

// OpenVPN lists the networks behind a client in random order with its own address.
func TestParseStatusLog_NetworksBehindClients(t *testing.T) {
	clients, err := ParseStatusLog(testdata("v2-iroute.log"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"site": "10.0.70.7", "dual": "10.0.70.8", "six": "2001:db8:42::10"}
	if len(clients) != len(want) {
		t.Fatalf("got %d clients", len(clients))
	}
	for _, c := range clients {
		if c.VirtualIP != want[c.CommonName] {
			t.Errorf("%s has the address %q, want %q", c.CommonName, c.VirtualIP, want[c.CommonName])
		}
	}
}
