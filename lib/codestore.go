package lib

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"sync"
	"time"
)

const (
	// CodeMinutes is how long a code sent by email works.
	CodeMinutes = 10
	codePause   = time.Minute
)

// CodeStore holds the codes that were sent by email. A restart makes them invalid.
type CodeStore struct {
	now   func() time.Time
	mu    sync.Mutex
	codes map[codeKey]sentCode
}

type codeKey struct {
	userID  int64
	address string
}

type sentCode struct {
	code string
	sent time.Time
}

func NewCodeStore() *CodeStore {
	return &CodeStore{now: time.Now, codes: map[codeKey]sentCode{}}
}

// New returns a code for the address, which replaces the former one. It returns nothing within a minute
// after the last code, which still works then.
func (s *CodeStore) New(userID int64, address string) string {
	number, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for key, sent := range s.codes {
		if now.Sub(sent.sent) >= CodeMinutes*time.Minute {
			delete(s.codes, key)
		}
	}
	key := codeKey{userID, address}
	if last, ok := s.codes[key]; ok && now.Sub(last.sent) < codePause {
		return ""
	}
	code := fmt.Sprintf("%06d", number)
	s.codes[key] = sentCode{code, now}
	return code
}

// Verify accepts each code once.
func (s *CodeStore) Verify(userID int64, address, code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := codeKey{userID, address}
	sent, ok := s.codes[key]
	if !ok || s.now().Sub(sent.sent) >= CodeMinutes*time.Minute || subtle.ConstantTimeCompare([]byte(sent.code), []byte(code)) != 1 {
		return false
	}
	delete(s.codes, key)
	return true
}

// Discard forgets a code that could not be sent.
func (s *CodeStore) Discard(userID int64, address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.codes, codeKey{userID, address})
}
