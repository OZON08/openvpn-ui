package lib

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	totpIssuer  = "OpenVPN UI"
	totpSeconds = 30
)

// NewTOTPKey returns a random key of the length that RFC 4226 recommends.
func NewTOTPKey() []byte {
	key := make([]byte, sha1.Size)
	_, _ = rand.Read(key) // never fails, it ends the program instead
	return key
}

// TOTPCode returns the code of RFC 6238 with 6 digits. All common apps support SHA-1, and only some of them more.
func TOTPCode(key []byte, step int64) string {
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[offset:])&0x7fffffff)%1_000_000)
}

// VerifyTOTP returns the time step of the code, or 0 if the code is wrong. One step before and after the
// current one is accepted, because clocks differ, but only steps after lastStep, so that a code works once.
func VerifyTOTP(key []byte, code string, now time.Time, lastStep int64) int64 {
	current := now.Unix() / totpSeconds
	for step := max(current-1, lastStep+1); step <= current+1; step++ {
		if subtle.ConstantTimeCompare([]byte(TOTPCode(key, step)), []byte(code)) == 1 {
			return step
		}
	}
	return 0
}

// TOTPKeyText returns the key as people type it into an app.
func TOTPKeyText(key []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(key)
}

// TOTPURL returns the content of the QR code. A colon separates the issuer from the account.
func TOTPURL(key []byte, account string) string {
	label := url.PathEscape(totpIssuer + ":" + strings.ReplaceAll(account, ":", ""))
	return "otpauth://totp/" + label + "?secret=" + TOTPKeyText(key) + "&issuer=" + url.PathEscape(totpIssuer)
}
