package identity

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"strings"
)

// Subject is the public, stable ID of an Account: "acc_" and 26 lower-case base32 characters.
type Subject string

const subjectPrefix = "acc_"

// subjectBytes is 128 random bits, which unpadded base32 encodes to exactly 26 characters.
const subjectBytes = 16

var subjectEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSubject returns a new Subject from crypto/rand.
func NewSubject() (Subject, error) {
	random := make([]byte, subjectBytes)

	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("random subject: %w", err)
	}

	encoded := strings.ToLower(subjectEncoding.EncodeToString(random))

	return Subject(subjectPrefix + encoded), nil
}

// ErrInvalidSubject means a text does not have the form of a Subject.
var ErrInvalidSubject = errors.New("invalid subject")

// ParseSubject returns the Subject in text, or ErrInvalidSubject when it does not have the form NewSubject gives.
func ParseSubject(_ string) (Subject, error) {
	return "", errors.New("not implemented: FR8-T1")
}
