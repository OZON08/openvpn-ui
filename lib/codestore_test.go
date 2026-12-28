package lib

import (
	"regexp"
	"testing"
	"time"
)

func TestCodeStore(t *testing.T) {
	now := time.Unix(1000, 0)
	s := NewCodeStore()
	s.now = func() time.Time { return now }
	first := s.New(1, "a@example.org")
	if !regexp.MustCompile(`^\d{6}$`).MatchString(first) {
		t.Fatalf("code %q", first)
	}
	if s.New(1, "a@example.org") != "" {
		t.Error("a second code within a minute")
	}
	for name, ok := range map[string]bool{
		"other user":    s.Verify(2, "a@example.org", first),
		"other address": s.Verify(1, "b@example.org", first),
		"empty code":    s.Verify(1, "a@example.org", ""),
	} {
		if ok {
			t.Errorf("%s: accepted", name)
		}
	}
	if !s.Verify(1, "a@example.org", first) {
		t.Error("the code is refused")
	}
	if s.Verify(1, "a@example.org", first) {
		t.Error("the code works twice")
	}

	old := s.New(1, "a@example.org")
	now = now.Add(time.Minute)
	second := s.New(1, "a@example.org")
	if second == "" || (old != second && s.Verify(1, "a@example.org", old)) {
		t.Error("a new code must replace the old one")
	}
	now = now.Add(10 * time.Minute)
	if s.Verify(1, "a@example.org", second) {
		t.Error("the code works after 10 minutes")
	}
	s.New(2, "c@example.org")
	if len(s.codes) != 1 {
		t.Errorf("%d codes are kept, want 1", len(s.codes))
	}
	s.Discard(2, "c@example.org")
	if s.New(2, "c@example.org") == "" {
		t.Error("no new code after an email that was not sent")
	}
}
