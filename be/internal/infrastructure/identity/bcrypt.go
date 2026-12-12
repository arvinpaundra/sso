package identity

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// bcryptCost is the work factor of every hash this package writes.
const bcryptCost = 12

// maxPasswordBytes is the longest password bcrypt reads. Anything past it is ignored by bcrypt,
// so longer passwords are refused rather than silently truncated.
const maxPasswordBytes = 72

// errPasswordTooLong means the password is longer than bcrypt can check.
var errPasswordTooLong = errors.New("password is longer than 72 bytes")

// BcryptHasher implements identity.PasswordHasher. Hashes are bcrypt strings at bcryptCost,
// each with its own random salt.
type BcryptHasher struct{}

func NewBcryptHasher() *BcryptHasher {
	return &BcryptHasher{}
}

func (h *BcryptHasher) Hash(password string) (string, error) {
	if len(password) > maxPasswordBytes {
		return "", errPasswordTooLong
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("bcrypt hash: %w", err)
	}

	return string(hash), nil
}

// Verify reports whether password matches hash. A wrong password is (false, nil); a password
// longer than 72 bytes is false without checking, and a malformed hash is an error.
func (h *BcryptHasher) Verify(hash, password string) (bool, error) {
	if len(password) > maxPasswordBytes {
		return false, nil
	}

	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("bcrypt verify: %w", err)
	}

	return true, nil
}
