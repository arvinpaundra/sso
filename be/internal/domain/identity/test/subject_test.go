package test

import (
	"regexp"
	"testing"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

var subjectPattern = regexp.MustCompile(`^acc_[a-z2-7]{26}$`)

func TestNewSubjectFormat(t *testing.T) {
	for range 100 {
		subject, err := identity.NewSubject()
		if err != nil {
			t.Fatalf("NewSubject() error = %v", err)
		}

		if !subjectPattern.MatchString(string(subject)) {
			t.Fatalf("NewSubject() = %q, want acc_ and 26 lower-case base32 characters", subject)
		}
	}
}

func TestNewSubjectIsRandom(t *testing.T) {
	seen := make(map[identity.Subject]bool)

	for range 100 {
		subject, err := identity.NewSubject()
		if err != nil {
			t.Fatalf("NewSubject() error = %v", err)
		}

		if seen[subject] {
			t.Fatalf("NewSubject() repeated %q", subject)
		}

		seen[subject] = true
	}
}
