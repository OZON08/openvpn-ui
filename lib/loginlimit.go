package lib

import (
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/beego/beego/v2/core/logs"
)

// An address may fail this many times more often than a single login from it, because users can share an address.
const addressFactor = 4

// LoginLimiter locks a login for an address after too many failures. Other addresses are not affected, so
// nobody can lock out an administrator from elsewhere. A restart clears all locks.
type LoginLimiter struct {
	max      int
	lock     time.Duration
	trusted  []netip.Prefix
	now      func() time.Time
	mu       sync.Mutex
	attempts map[loginKey]*loginAttempts
}

type loginKey struct {
	address, login string
	anyLogin       bool // counts all logins of the address
}

type loginAttempts struct {
	count int
	until time.Time // end of the lock, or when the failures are forgotten
}

// NewLoginLimiter allows max failures of a login, 0 switches the limit off. trustedProxies is a list of
// addresses and networks, separated by commas, whose X-Forwarded-For header is used.
func NewLoginLimiter(max int, lock time.Duration, trustedProxies string) *LoginLimiter {
	l := &LoginLimiter{max: max, lock: lock, now: time.Now, attempts: map[loginKey]*loginAttempts{}}
	for _, entry := range strings.Split(trustedProxies, ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(entry)
		if addr, addrErr := netip.ParseAddr(entry); addrErr == nil {
			prefix, err = netip.PrefixFrom(addr, addr.BitLen()), nil
		}
		if err != nil {
			logs.Error("Trusted proxy ignored: %v", err)
			continue
		}
		l.trusted = append(l.trusted, prefix)
	}
	return l
}

// Address returns the address of the client, or its /64 network for IPv6, where a client has many addresses.
// Anyone can send X-Forwarded-For, so only the entries added by trusted proxies count.
func (l *LoginLimiter) Address(r *http.Request) string {
	addr, ok := parseAddress(r.RemoteAddr)
	if !ok {
		return r.RemoteAddr
	}
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(forwarded) - 1; i >= 0 && l.trusts(addr); i-- {
		next, ok := parseAddress(strings.TrimSpace(forwarded[i]))
		if !ok {
			break
		}
		addr = next
	}
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

func (l *LoginLimiter) trusts(addr netip.Addr) bool {
	for _, prefix := range l.trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func parseAddress(text string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(text)
	if err != nil {
		var withPort netip.AddrPort
		withPort, err = netip.ParseAddrPort(text)
		addr = withPort.Addr()
	}
	return addr.Unmap().WithZone(""), err == nil
}

// keys returns the counters of an attempt with their limits.
func (l *LoginLimiter) keys(address, login string) map[loginKey]int {
	login = strings.ToLower(strings.TrimSpace(login))
	login = login[:min(len(login), 64)] // a long name must not fill the memory
	return map[loginKey]int{{address: address, login: login}: l.max, {address: address, anyLogin: true}: l.max * addressFactor}
}

// Begin counts an attempt before the password is checked, so that parallel requests cannot exceed the limit.
// If the login is locked, it returns the remaining time, and the password must not be checked.
func (l *LoginLimiter) Begin(address, login string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for key, attempts := range l.attempts {
		if !attempts.until.After(now) {
			delete(l.attempts, key)
		}
	}
	if wait := l.remaining(address, login); wait > 0 || l.max <= 0 {
		return wait
	}
	for key, limit := range l.keys(address, login) {
		if l.attempts[key] == nil {
			l.attempts[key] = &loginAttempts{until: now.Add(l.lock)}
		}
		if l.attempts[key].count++; l.attempts[key].count == limit {
			l.attempts[key].until = now.Add(l.lock)
		}
	}
	return 0
}

// Succeed clears the failures of the login. The address keeps the failures of its other logins.
func (l *LoginLimiter) Succeed(address, login string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key := range l.keys(address, login) {
		if attempts := l.attempts[key]; attempts != nil {
			if attempts.count--; attempts.count == 0 || !key.anyLogin {
				delete(l.attempts, key)
			}
		}
	}
}

// Remaining returns how long the login stays locked for the address.
func (l *LoginLimiter) Remaining(address, login string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.remaining(address, login)
}

func (l *LoginLimiter) remaining(address, login string) (wait time.Duration) {
	for key, limit := range l.keys(address, login) {
		if attempts := l.attempts[key]; attempts != nil && attempts.count >= limit {
			wait = max(wait, attempts.until.Sub(l.now()))
		}
	}
	return wait
}
