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
		{"empty", ""},
		{"not a PHC string", "plain text"},
		{"other algorithm", "$bcrypt$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA"},
		{"missing parameters", "$argon2id$v=19$$c2FsdA$aGFzaA"},
		{"zero threads", "$argon2id$v=19$m=64,t=1,p=0$c2FsdA$aGFzaA"},
		{"bad salt encoding", "$argon2id$v=19$m=64,t=1,p=1$!!$aGFzaA"},
		{"empty key", "$argon2id$v=19$m=64,t=1,p=1$c2FsdA$"},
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
