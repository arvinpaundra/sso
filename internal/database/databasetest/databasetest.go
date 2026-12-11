// Package databasetest gives tests a fresh, migrated PostgreSQL database.
package databasetest

import (
	"testing"

	"gorm.io/gorm"
)

// NewURL returns the URL of a new, empty database with every migration applied.
// Each call gets its own database; the PostgreSQL container is shared by the test binary.
func NewURL(t *testing.T) string {
	t.Helper()
	t.Fatal("not implemented: FR1-T0")

	return ""
}

// New returns a connection to a database from NewURL.
func New(t *testing.T) *gorm.DB {
	t.Helper()
	t.Fatal("not implemented: FR1-T0")

	return nil
}
