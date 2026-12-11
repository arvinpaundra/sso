// Package database opens PostgreSQL through GORM and runs the schema migrations.
package database

import (
	"errors"

	"gorm.io/gorm"
)

// Open connects to the database at url and checks the connection.
func Open(url string) (*gorm.DB, error) {
	return nil, errors.New("not implemented: FR1-T0")
}

// MigrateUp applies every migration in migrations.FS not applied yet. Nothing to apply is not an error.
func MigrateUp(url string) error {
	return errors.New("not implemented: FR1-T0")
}

// MigrateDown reverts every applied migration.
func MigrateDown(url string) error {
	return errors.New("not implemented: FR1-T0")
}
