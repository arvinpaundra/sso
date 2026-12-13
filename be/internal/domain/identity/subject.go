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

// subjectLength is the length of the base32 part of a Subject.
const subjectLength = 26

// ParseSubject returns the Subject in text, or ErrInvalidSubject when it does not have the form NewSubject gives.
func ParseSubject(text string) (Subject, error) {
	encoded, found := strings.CutPrefix(text, subjectPrefix)
	if !found || len(encoded) != subjectLength {
		return "", ErrInvalidSubject
	}

	for i := 0; i < len(encoded); i++ {
		if !isSubjectDigit(encoded[i]) {
			return "", ErrInvalidSubject
		}
	}

	return Subject(text), nil
}

// isSubjectDigit reports whether c is one of the lower-case base32 characters a Subject uses.
func isSubjectDigit(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '2' && c <= '7')
}
