// Package database opens PostgreSQL through GORM and runs the schema migrations.
package database

import (
	"errors"
	"fmt"
	neturl "net/url"

	"github.com/arvinpaundra/sso/migrations"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Open connects to the database at url and checks the connection. GORM logs through logger.
func Open(url string, logger *zap.Logger) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{Logger: NewLogger(logger)})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()

		return nil, fmt.Errorf("ping database: %w", err)
	}

	return db, nil
}

// MigrateUp applies every migration in migrations.FS not applied yet. Nothing to apply is not an error.
func MigrateUp(url string) error {
	m, err := newMigrate(url)
	if err != nil {
		return err
	}
	defer closeMigrate(m)

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate up: %w", err)
	}

	return nil
}

// MigrateDown reverts every applied migration.
func MigrateDown(url string) error {
	m, err := newMigrate(url)
	if err != nil {
		return err
	}
	defer closeMigrate(m)

	if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate down: %w", err)
	}

	return nil
}

// newMigrate reads the embedded migrations and connects them to the database at url.
func newMigrate(url string) (*migrate.Migrate, error) {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}

	pgxURL, err := toPGXURL(url)
	if err != nil {
		return nil, err
	}

	m, err := migrate.NewWithSourceInstance("iofs", source, pgxURL)
	if err != nil {
		return nil, fmt.Errorf("start migrations: %w", err)
	}

	return m, nil
}

// toPGXURL rewrites a postgres:// URL to the pgx5:// scheme that golang-migrate's pgx/v5 driver registers.
// The parse error is not wrapped: it would echo the URL, password included.
func toPGXURL(url string) (string, error) {
	u, err := neturl.Parse(url)
	if err != nil {
		return "", errors.New("parse database URL: not a valid URL")
	}

	u.Scheme = "pgx5"

	return u.String(), nil
}

func closeMigrate(m *migrate.Migrate) {
	_, _ = m.Close()
}
