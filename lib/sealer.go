package lib

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
)

const sealerKeySize = 32

// Sealer encrypts values for the database. It is the path of the key file, so that a copy of the database
// alone does not reveal them.
type Sealer string

// Seal encrypts a value of the user. The first call creates the key file.
func (s Sealer) Seal(plain []byte, userID int64) (string, error) {
	if err := s.createKey(); err != nil {
		return "", err
	}
	gcm, err := s.cipher()
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nil, nil, plain, owner(userID))), nil
}

// Open decrypts a value that was sealed for the same user.
func (s Sealer) Open(sealed string, userID int64) ([]byte, error) {
	gcm, err := s.cipher()
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nil, raw, owner(userID))
}

func owner(userID int64) []byte {
	return []byte(strconv.FormatInt(userID, 10))
}

func (s Sealer) createKey() error {
	key := make([]byte, sealerKeySize)
	_, _ = rand.Read(key)
	file, err := os.OpenFile(string(s), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	} else if err != nil {
		return err
	}
	_, err = file.Write(key)
	return errors.Join(err, file.Close())
}

func (s Sealer) cipher() (cipher.AEAD, error) {
	key, err := os.ReadFile(string(s))
	if err != nil {
		return nil, err
	}
	if len(key) != sealerKeySize {
		return nil, fmt.Errorf("%s has %d bytes instead of %d", string(s), len(key), sealerKeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
