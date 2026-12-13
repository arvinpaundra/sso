package test

import (
	"errors"
	"strings"
	"testing"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

func TestParseSubject(t *testing.T) {
	created, err := identity.NewSubject()
	if err != nil {
		t.Fatal(err)
	}

	got, err := identity.ParseSubject(string(created))
	if err != nil || got != created {
		t.Fatalf("ParseSubject(%q) = %q, %v, want the same Subject", created, got, err)
	}
}

func TestParseSubjectRefuses(t *testing.T) {
	valid := "acc_" + strings.Repeat("a", 26)

	for _, text := range []string{
		"",
		"acc_",
		strings.Repeat("a", 30),
		valid + "a",
		valid[:29],
		strings.ToUpper(valid),
		" " + valid,
		valid + "\n",
		valid[:29] + "1",
		valid[:29] + "\x00",
	} {
		t.Run(text, func(t *testing.T) {
			got, err := identity.ParseSubject(text)
			if !errors.Is(err, identity.ErrInvalidSubject) {
				t.Fatalf("ParseSubject(%q) = %q, %v, want ErrInvalidSubject", text, got, err)
			}
		})
	}
}
