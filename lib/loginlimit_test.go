package lib

import (
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestLimiter(max int, trusted string) (*LoginLimiter, *time.Time) {
	now := time.Unix(1000, 0)
	limiter := NewLoginLimiter(max, 15*time.Minute, trusted)
	limiter.now = func() time.Time { return now }
	return limiter, &now
}

func fail(l *LoginLimiter, address, login string, times int) {
	for range times {
		l.Begin(address, login)
	}
}

func TestLoginIsLockedAfterTooManyFailures(t *testing.T) {
	l, now := newTestLimiter(5, "")
	fail(l, "192.0.2.1", "admin", 4)
	if wait := l.Remaining("192.0.2.1", "admin"); wait != 0 {
		t.Fatalf("locked for %s after 4 failures", wait)
	}
	*now = now.Add(time.Minute)
	fail(l, "192.0.2.1", "admin", 1)
	if wait := l.Begin("192.0.2.1", "ADMIN "); wait != 15*time.Minute {
		t.Errorf("another spelling of the login: locked for %s, want 15m", wait)
	}
	for _, other := range [][2]string{{"192.0.2.2", "admin"}, {"192.0.2.1", "alice"}} {
		if wait := l.Remaining(other[0], other[1]); wait != 0 {
			t.Errorf("%s is locked as well", other)
		}
	}
	*now = now.Add(14 * time.Minute)
	if wait := l.Begin("192.0.2.1", "admin"); wait != time.Minute {
		t.Errorf("a refused attempt must not extend the lock, got %s", wait)
	}
	*now = now.Add(time.Minute)
	if wait := l.Begin("192.0.2.1", "admin"); wait != 0 {
		t.Errorf("still locked for %s after 15 minutes", wait)
	}
}

func TestOldFailuresAreForgotten(t *testing.T) {
	l, now := newTestLimiter(5, "")
	for range 30 {
		fail(l, "192.0.2.1", "admin", 1)
		*now = now.Add(5 * time.Minute)
	}
	if wait := l.Remaining("192.0.2.1", "admin"); wait != 0 {
		t.Errorf("locked for %s by failures of several hours", wait)
	}
	*now = now.Add(time.Hour)
	l.Begin("192.0.2.9", "admin")
	if len(l.attempts) != 2 {
		t.Errorf("%d entries are kept, want the 2 of the last attempt", len(l.attempts))
	}
}

func TestAddressIsLockedForAllLogins(t *testing.T) {
	l, _ := newTestLimiter(5, "")
	for i := range 20 {
		if wait := l.Begin("192.0.2.1", string(rune('a'+i))); wait != 0 {
			t.Fatalf("locked at attempt %d", i+1)
		}
	}
	if l.Begin("192.0.2.1", "admin") == 0 {
		t.Error("the address can try more than 20 logins")
	}
	if l.Begin("192.0.2.2", "admin") != 0 {
		t.Error("another address is locked as well")
	}
}

func TestSuccessfulLoginClearsOnlyItsOwnFailures(t *testing.T) {
	l, _ := newTestLimiter(5, "")
	for range 10 { // somebody with an account logs in between the guesses
		l.Begin("192.0.2.1", "alice")
		l.Succeed("192.0.2.1", "alice")
	}
	fail(l, "192.0.2.1", "admin", 4)
	l.Begin("192.0.2.1", "alice")
	l.Succeed("192.0.2.1", "alice")
	fail(l, "192.0.2.1", "admin", 1)
	if l.Remaining("192.0.2.1", "admin") == 0 {
		t.Error("the login of alice cleared the failures of admin")
	}
	if l.Remaining("192.0.2.1", "alice") != 0 {
		t.Error("successful logins count as failures")
	}
}

func TestParallelAttemptsCannotExceedTheLimit(t *testing.T) {
	l, _ := newTestLimiter(5, "")
	var allowed atomic.Int32
	var group sync.WaitGroup
	for range 100 {
		group.Add(1)
		go func() {
			defer group.Done()
			if l.Begin("192.0.2.1", "admin") == 0 {
				allowed.Add(1)
			}
		}()
	}
	group.Wait()
	if allowed.Load() != 5 {
		t.Errorf("%d attempts were allowed, want 5", allowed.Load())
	}
}

func TestLimitCanBeSwitchedOff(t *testing.T) {
	l, _ := newTestLimiter(0, "")
	fail(l, "192.0.2.1", "admin", 50)
	if l.Begin("192.0.2.1", "admin") != 0 {
		t.Error("0 must switch the limit off")
	}
}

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
		{"IPv6 counts by network", "", "[2001:db8:1:2:3:4:5:6]:999", nil, "2001:db8:1:2::/64"},
		{"IPv4 in IPv6", "10.0.0.2", "[::ffff:10.0.0.2]:999", []string{"::ffff:192.0.2.1"}, "192.0.2.1"},
	} {
		r := httptest.NewRequest("POST", "/login", nil)
		r.RemoteAddr = tc.peer
		for _, value := range tc.forwarded {
			r.Header.Add("X-Forwarded-For", value)
		}
		if got := NewLoginLimiter(5, time.Minute, tc.trusted).Address(r); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}
