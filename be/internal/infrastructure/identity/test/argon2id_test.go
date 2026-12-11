package test

import (
	"testing"

	infraidentity "github.com/arvinpaundra/sso/internal/infrastructure/identity"
)

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	hasher := infraidentity.NewArgon2idHasher()

	tests := []struct {
		name string
		hash string
	}{
		{"other algorithm", "$bcrypt$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA"},
		{"bad salt encoding", "$argon2id$v=19$m=64,t=1,p=1$!!$aGFzaA"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, err := hasher.Verify(tt.hash, rightPassword)

			if err == nil {
				t.Fatalf("Verify(%q) error = nil, want an error", tt.hash)
			}
			if ok {
				t.Errorf("Verify(%q) = true, want false", tt.hash)
			}
		})
	}
}
