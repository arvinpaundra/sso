package test

import (
	"slices"
	"testing"

	"github.com/arvinpaundra/sso/internal/database"
	"github.com/arvinpaundra/sso/internal/database/databasetest"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var schemaTables = []string{
	"accounts",
	"auth_requests",
	"authorization_codes",
	"clients",
	"connections",
	"email_confirmations",
	"identities",
	"logout_deliveries",
	"password_resets",
	"session_clients",
	"sessions",
	"sign_in_failures",
	"sign_out_requests",
}

func tables(t *testing.T, db *gorm.DB) []string {
	t.Helper()

	var names []string
	err := db.
		Raw(`SELECT table_name FROM information_schema.tables
		     WHERE table_schema = 'public' AND table_name <> 'schema_migrations'
		     ORDER BY table_name`).
		Scan(&names).
		Error
	if err != nil {
		t.Fatal(err)
	}

	return names
}

func open(t *testing.T, url string) *gorm.DB {
	t.Helper()

	db, err := database.Open(url, zap.NewNop())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	return db
}

func TestNewIsMigrated(t *testing.T) {
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}

	db := databasetest.New(t)

	if got := tables(t, db); !slices.Equal(got, schemaTables) {
		t.Fatalf("tables = %v, want %v", got, schemaTables)
	}
}

func TestNewIsIsolated(t *testing.T) {
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}

	first := databasetest.New(t)
	second := databasetest.New(t)

	err := first.
		Exec(`INSERT INTO clients (client_id, name, secret_hash, redirect_uris)
		      VALUES ('app', 'App', 'hash', '{https://app.example.com/callback}')`).
		Error
	if err != nil {
		t.Fatal(err)
	}

	var count int64
	if err := second.Raw(`SELECT count(*) FROM clients`).Scan(&count).Error; err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatalf("second database has %d clients, want 0", count)
	}
}

func TestMigrateDownAndUp(t *testing.T) {
	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}

	url := databasetest.NewURL(t)
	db := open(t, url)

	if err := database.MigrateDown(url); err != nil {
		t.Fatalf("MigrateDown() error = %v", err)
	}

	if got := tables(t, db); len(got) != 0 {
		t.Fatalf("tables after MigrateDown = %v, want none", got)
	}

	if err := database.MigrateUp(url); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}

	if err := database.MigrateUp(url); err != nil {
		t.Fatalf("second MigrateUp() error = %v, want nil when nothing is left to apply", err)
	}

	if got := tables(t, db); !slices.Equal(got, schemaTables) {
		t.Fatalf("tables after MigrateUp = %v, want %v", got, schemaTables)
	}
}
