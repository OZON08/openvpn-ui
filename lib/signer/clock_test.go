package signer

import (
	"testing"
	"time"
)

// The clock of the VPN server can be behind the one of the signer.
func TestCertificatesAndListsBeginEarlier(t *testing.T) {
	a, _ := newAuthority(t)
	now := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	a.now = func() time.Time { return now }
	cert := parseCert(must(a.Sign(request("alice", ecKey(), nil), 30)))
	if !cert.NotBefore.Equal(now.Add(-time.Hour)) || !cert.NotAfter.Equal(now.AddDate(0, 0, 30)) {
		t.Errorf("certificate from %v to %v, now is %v", cert.NotBefore, cert.NotAfter, now)
	}
	must(a.Revoke("0A"))
	if !a.crl.ThisUpdate.Equal(now.Add(-time.Hour)) || !a.crl.NextUpdate.Equal(now.AddDate(0, 0, crlDays)) {
		t.Errorf("list from %v to %v, now is %v", a.crl.ThisUpdate, a.crl.NextUpdate, now)
	}
	if status := a.Status(); !status.Time.Equal(now) || status.Protocol != 1 {
		t.Errorf("%+v", status)
	}
}
