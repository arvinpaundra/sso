// Package databasetest gives tests a fresh, migrated PostgreSQL database.
package databasetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	neturl "net/url"
	"sync"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/database"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	image          = "docker.io/library/postgres:17-alpine"
	terminateLimit = time.Minute
)

// shared is the one PostgreSQL container of the test binary, started by the first test that needs it.
var shared struct {
	once      sync.Once
	container *postgres.PostgresContainer
	adminURL  string
	err       error
}

// NewURL returns the URL of a new, empty database with every migration applied.
// Each call gets its own database; the PostgreSQL container is shared by the test binary.
func NewURL(t *testing.T) string {
	t.Helper()

	adminURL := serverURL(t)
	name := newDatabaseName(t)

	admin, err := database.Open(adminURL, zap.NewNop())
	if err != nil {
		t.Fatalf("connect to PostgreSQL: %v", err)
	}
	defer closeDB(admin)

	if err := admin.Exec(fmt.Sprintf(`CREATE DATABASE "%s"`, name)).Error; err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}

	testURL, err := withDatabase(adminURL, name)
	if err != nil {
		t.Fatalf("build test database URL: %v", err)
	}

	if err := database.MigrateUp(testURL); err != nil {
		t.Fatalf("migrate database %s: %v", name, err)
	}

	return testURL
}

// New returns a connection to a database from NewURL.
func New(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := database.Open(NewURL(t), zap.NewNop())
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}

	t.Cleanup(func() {
		closeDB(db)
	})

	return db
}

// Main runs the tests of a package and then terminates the shared container.
// Ryuk is disabled on Podman, so the test binary must clean up itself: call Main from TestMain.
func Main(m *testing.M) int {
	code := m.Run()

	terminate()

	return code
}

// serverURL starts the shared container on first use and returns the URL of its default database.
func serverURL(t *testing.T) string {
	t.Helper()

	shared.once.Do(func() {
		ctx := context.Background()

		shared.container, shared.err = postgres.Run(
			ctx,
			image,
			postgres.WithDatabase("sso"),
			postgres.WithUsername("sso"),
			postgres.WithPassword("sso"),
			postgres.BasicWaitStrategies(),
		)
		if shared.err != nil {
			return
		}

		shared.adminURL, shared.err = shared.container.ConnectionString(ctx, "sslmode=disable")
	})

	if shared.err != nil {
		t.Fatalf("start PostgreSQL container: %v", shared.err)
	}

	return shared.adminURL
}

func terminate() {
	if shared.container == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), terminateLimit)
	defer cancel()

	_ = shared.container.Terminate(ctx)
}

// newDatabaseName returns a random name, so parallel tests never share a database.
func newDatabaseName(t *testing.T) string {
	t.Helper()

	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		t.Fatalf("random database name: %v", err)
	}

	return "test_" + hex.EncodeToString(random)
}

// withDatabase returns adminURL with its database replaced by name.
func withDatabase(adminURL, name string) (string, error) {
	u, err := neturl.Parse(adminURL)
	if err != nil {
		return "", err
	}

	u.Path = "/" + name

	return u.String(), nil
}

func closeDB(db *gorm.DB) {
	sqlDB, err := db.DB()
	if err != nil {
		return
	}

	_ = sqlDB.Close()
}
