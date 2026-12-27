package lib

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/OZON08/openvpn-ui/models"
)

const recoveryCodes = 10

// SecondFactors checks the codes of the users.
type SecondFactors struct {
	sealer Sealer
	mails  *CodeStore
}

// NewSecondFactors encrypts the keys of the apps with the key file.
func NewSecondFactors(keyFile string) *SecondFactors {
	return &SecondFactors{sealer: Sealer(keyFile), mails: NewCodeStore()}
}

// Verify accepts each code once.
func (s *SecondFactors) Verify(f *models.SecondFactor, code string) (bool, error) {
	if f.Method == models.FactorMail {
		return s.mails.Verify(f.UserId, f.Secret, code), nil
	}
	key, err := s.sealer.Open(f.Secret, f.UserId)
	if err != nil {
		return false, fmt.Errorf("the key of the app cannot be read, is 2fa.key the file that belongs to this database? %w", err)
	}
	step := VerifyTOTP(key, code, time.Now(), f.LastStep)
	if step == 0 {
		return false, nil
	}
	return models.UseStep(f.UserId, step)
}

// NewApp returns the second factor for a key if the code proves that the app knows it, otherwise nil.
func (s *SecondFactors) NewApp(userID int64, key []byte, code string) (*models.SecondFactor, error) {
	step := VerifyTOTP(key, code, time.Now(), 0)
	if len(key) == 0 || step == 0 {
		return nil, nil
	}
	sealed, err := s.sealer.Seal(key, userID)
	if err != nil {
		return nil, err
	}
	return &models.SecondFactor{UserId: userID, Method: models.FactorApp, Secret: sealed, LastStep: step}, nil
}

// NewMail returns the second factor for an address if the code was sent there, otherwise nil.
func (s *SecondFactors) NewMail(userID int64, address, code string) *models.SecondFactor {
	if !s.mails.Verify(userID, address, code) {
		return nil
	}
	return &models.SecondFactor{UserId: userID, Method: models.FactorMail, Secret: address}
}

// SendCode sends a code to the address. It returns false if the last one was sent less than a minute ago.
func (s *SecondFactors) SendCode(mailer *Mailer, userID int64, address, subject, format string) (bool, error) {
	code := s.mails.New(userID, address)
	if code == "" {
		return false, nil
	}
	if err := mailer.Send(address, subject, fmt.Sprintf(format, code, CodeMinutes)); err != nil {
		s.mails.Discard(userID, address)
		return false, err
	}
	return true, nil
}

// NewRecoveryCodes returns random codes for the user and their hashes for the database.
func NewRecoveryCodes() (codes, hashes []string) {
	for range recoveryCodes {
		text := strings.ToLower(rand.Text()[:16]) // 80 bits, so a hash without salt is enough
		code := strings.Join([]string{text[:4], text[4:8], text[8:12], text[12:]}, "-")
		codes, hashes = append(codes, code), append(hashes, HashRecoveryCode(code))
	}
	return codes, hashes
}

// HashRecoveryCode ignores case, spaces and dashes.
func HashRecoveryCode(code string) string {
	sum := sha256.Sum256([]byte(strings.NewReplacer(" ", "", "-", "").Replace(strings.ToLower(strings.TrimSpace(code)))))
	return hex.EncodeToString(sum[:])
}
