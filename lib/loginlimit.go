package lib

import (
	"net/netip"
	"strings"
	"sync"
	"time"
)

// An address may fail this many times more often than a single login from it, because users can share an address.
const addressFactor = 4

// LoginLimiter locks a login for an address after too many failures. Other addresses are not affected, so
// nobody can lock out an administrator from elsewhere. A restart clears all locks.
type LoginLimiter struct {
	max      int
	lock     time.Duration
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

// NewLoginLimiter allows max failures of a login, 0 switches the limit off.
func NewLoginLimiter(max int, lock time.Duration) *LoginLimiter {
	return &LoginLimiter{max: max, lock: lock, now: time.Now, attempts: map[loginKey]*loginAttempts{}}
}

// keys returns the counters of an attempt with their limits. An IPv6 client has many addresses, so its /64 network counts.
func (l *LoginLimiter) keys(address, login string) map[loginKey]int {
	if addr, err := netip.ParseAddr(address); err == nil && addr.Is6() {
		address = netip.PrefixFrom(addr, 64).Masked().String()
	}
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

// Refund takes back an attempt that was no failure. Earlier failures still count.
func (l *LoginLimiter) Refund(address, login string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key := range l.keys(address, login) {
		if attempts := l.attempts[key]; attempts != nil {
			if attempts.count--; attempts.count == 0 {
				delete(l.attempts, key)
			}
		}
	}
}

// Clear forgets the failures of the login. The address keeps the failures of its other logins.
func (l *LoginLimiter) Clear(address, login string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key := range l.keys(address, login) {
		if !key.anyLogin {
			delete(l.attempts, key)
		}
	}
}

// Succeed ends an attempt that completed the login.
func (l *LoginLimiter) Succeed(address, login string) {
	l.Refund(address, login)
	l.Clear(address, login)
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
