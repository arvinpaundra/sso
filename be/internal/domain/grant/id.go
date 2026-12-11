package grant

import (
	"crypto/rand"
	"fmt"
	"regexp"
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// NewID returns a random version 4 UUID for an Auth Request or a token.
func NewID() string {
	var b [16]byte

	// crypto/rand.Read does not fail on the platforms this service runs on.
	_, _ = rand.Read(b[:])

	// The version and variant bits of RFC 4122.
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// IsID reports whether id has the shape of an ID that NewID returns.
// A malformed id is never looked up, so a request cannot reach the database with a value it cannot match.
func IsID(id string) bool {
	return idPattern.MatchString(id)
}
