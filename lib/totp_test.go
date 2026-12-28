package lib

import (
	"net/url"
	"testing"
	"time"
)

// Values of RFC 6238, appendix B, shortened to 6 digits.
func TestTOTPMatchesTheRFC(t *testing.T) {
	key := []byte("12345678901234567890")
	for seconds, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got := TOTPCode(key, seconds/30); got != want {
			t.Errorf("at %d: got %s, want %s", seconds, got, want)
		}
	}
}

func TestVerifyTOTP(t *testing.T) {
	key, now := NewTOTPKey(), time.Unix(1_000_000_000, 0)
	step := now.Unix() / 30
	for name, tc := range map[string]struct {
		code string
		last int64
		want int64
	}{
		"current code":               {TOTPCode(key, step), 0, step},
		"clock 30 seconds behind":    {TOTPCode(key, step-1), 0, step - 1},
		"clock 30 seconds ahead":     {TOTPCode(key, step+1), 0, step + 1},
		"clock 60 seconds behind":    {TOTPCode(key, step-2), 0, 0},
		"code was used":              {TOTPCode(key, step), step, 0},
		"older than the used code":   {TOTPCode(key, step-1), step, 0},
		"next code after a used one": {TOTPCode(key, step+1), step, step + 1},
		"empty":                      {"", 0, 0},
		"too long":                   {TOTPCode(key, step) + "0", 0, 0},
	} {
		if got := VerifyTOTP(key, tc.code, now, tc.last); got != tc.want {
			t.Errorf("%s: got step %d, want %d", name, got, tc.want)
		}
	}
	if len(key) != 20 || string(key) == string(NewTOTPKey()) {
		t.Error("keys must be random and have 20 bytes")
	}
}

func TestTOTPURL(t *testing.T) {
	u, err := url.Parse(TOTPURL([]byte("12345678901234567890"), "a:b c@vpn.example.org"))
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "otpauth" || u.Host != "totp" || u.Path != "/OpenVPN UI:ab c@vpn.example.org" {
		t.Errorf("url %s", u)
	}
	if q := u.Query(); q.Get("secret") != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" || q.Get("issuer") != "OpenVPN UI" {
		t.Errorf("query %v", q)
	}
}
