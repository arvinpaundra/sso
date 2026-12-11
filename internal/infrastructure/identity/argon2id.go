package identity

import (
	"errors"

	"golang.org/x/crypto/argon2"
)

// Argon2idHasher implements identity.PasswordHasher (ADR 16).
type Argon2idHasher struct{}

func NewArgon2idHasher() *Argon2idHasher {
	return &Argon2idHasher{}
}

func (h *Argon2idHasher) Hash(password string) (string, error) {
	_ = argon2.IDKey

	return "", errors.New("not implemented: FR1-T1")
}

func (h *Argon2idHasher) Verify(hash, password string) (bool, error) {
	return false, errors.New("not implemented: FR1-T1")
}
