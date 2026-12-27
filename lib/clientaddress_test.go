package lib

import (
	"net/http/httptest"
	"testing"
)

func TestClientAddress(t *testing.T) {
	for _, tc := range []struct {
		name, trusted, peer string
		forwarded           []string
		want                string
	}{
		{"direct", "", "192.0.2.1:999", nil, "192.0.2.1"},
		{"forged header", "", "192.0.2.1:999", []string{"10.0.0.1"}, "192.0.2.1"},
		{"forged header, other proxy trusted", "10.0.0.1", "192.0.2.1:999", []string{"10.0.0.1"}, "192.0.2.1"},
		{"trusted proxy", "10.0.0.0/8", "10.0.0.2:999", []string{"192.0.2.1"}, "192.0.2.1"},
		{"client adds an entry", "10.0.0.2", "10.0.0.2:999", []string{"203.0.113.7, 192.0.2.1"}, "192.0.2.1"},
		{"client adds a header", "10.0.0.2", "10.0.0.2:999", []string{"203.0.113.7", "192.0.2.1"}, "192.0.2.1"},
		{"two trusted proxies", "10.0.0.2, 10.0.0.3", "10.0.0.2:999", []string{"192.0.2.1, 10.0.0.3"}, "192.0.2.1"},
		{"entry with a port", "10.0.0.2", "10.0.0.2:999", []string{"192.0.2.1:4711"}, "192.0.2.1"},
		{"broken entry", "10.0.0.2", "10.0.0.2:999", []string{"192.0.2.1, x"}, "10.0.0.2"},
		{"trusted proxy without header", "10.0.0.2", "10.0.0.2:999", nil, "10.0.0.2"},
		{"broken setting trusts nobody", "x, 10.0.0.0/99", "10.0.0.2:999", []string{"192.0.2.1"}, "10.0.0.2"},
		{"IPv6", "", "[2001:db8:1:2:3:4:5:6]:999", nil, "2001:db8:1:2:3:4:5:6"},
		{"IPv4 in IPv6", "10.0.0.2", "[::ffff:10.0.0.2]:999", []string{"::ffff:192.0.2.1"}, "192.0.2.1"},
	} {
		r := httptest.NewRequest("POST", "/login", nil)
		r.RemoteAddr = tc.peer
		for _, value := range tc.forwarded {
			r.Header.Add("X-Forwarded-For", value)
		}
		if got := ParseTrustedProxies(tc.trusted).ClientAddress(r); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}
