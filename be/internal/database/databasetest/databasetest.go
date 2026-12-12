// Package databasetest gives tests a fresh, migrated PostgreSQL database.
package databasetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	neturl "net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/database"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	image = "docker.io/library/postgres:17-alpine"

	// container names the one PostgreSQL every test binary on this machine uses, whichever worktree it
	// runs from: one container each would not fit in the memory of a small Podman machine. It is
	// reused as it is, so a new image or new settings need a new name.
	container = "sso-test-postgres-17"

	readyLimit = time.Minute
	readyPoll  = 200 * time.Millisecond
)

// shared is this test binary's use of the container, which the first test that needs it looks up or starts.
var shared struct {
	once     sync.Once
	adminURL string
	err      error

	mu        sync.Mutex
	databases []string
}

// NewURL returns the URL of a new, empty database with every migration applied.
// Each call gets its own database, which Main drops.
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

	shared.mu.Lock()
	shared.databases = append(shared.databases, name)
	shared.mu.Unlock()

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

// Main runs the tests of a package and then drops their databases: call it from TestMain. The container
// stays for the other test binaries and the next run.
//
// ponytail: a killed test binary leaves its databases behind, about 8 MB each; removing the container
// clears them.
func Main(m *testing.M) int {
	code := m.Run()

	if err := dropDatabases(); err != nil {
		fmt.Fprintf(os.Stderr, "drop test databases: %v\n", err)
	}

	return code
}

// serverURL looks up or starts the container on first use and returns the URL of its default database.
func serverURL(t *testing.T) string {
	t.Helper()

	shared.once.Do(func() {
		ctx := context.Background()

		// Ryuk would remove the container when one run ends, under the tests of another.
		if shared.err = os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true"); shared.err != nil {
			return
		}

		server, err := postgres.Run(
			ctx,
			image,
			testcontainers.WithReuseByName(container),
			testcontainers.WithCmdArgs(
				"-c", "max_connections=300",
				"-c", "shared_buffers=16MB",
			),
			postgres.WithDatabase("sso"),
			postgres.WithUsername("sso"),
			postgres.WithPassword("sso"),
		)
		if err != nil {
			shared.err = err

			return
		}

		shared.adminURL, shared.err = server.ConnectionString(ctx, "sslmode=disable")
		if shared.err != nil {
			return
		}

		shared.err = waitReady(shared.adminURL)
	})

	if shared.err != nil {
		t.Fatalf("start PostgreSQL container: %v", shared.err)
	}

	return shared.adminURL
}

// waitReady connects until PostgreSQL answers. The wait strategies of testcontainers run a shell in the
// container on every poll, and those of many test binaries at once use up the memory of the machine.
func waitReady(url string) error {
	deadline := time.Now().Add(readyLimit)

	for {
		db, err := database.Open(url, zap.NewNop())
		if err == nil {
			closeDB(db)

			return nil
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("not ready after %s: %w", readyLimit, err)
		}

		time.Sleep(readyPoll)
	}
}

// dropDatabases drops every database NewURL made.
func dropDatabases() error {
	if len(shared.databases) == 0 {
		return nil
	}

	admin, err := database.Open(shared.adminURL, zap.NewNop())
	if err != nil {
		return err
	}
	defer closeDB(admin)

	for _, name := range shared.databases {
		// FORCE closes the connections a test left open.
		if err := admin.Exec(fmt.Sprintf(`DROP DATABASE "%s" WITH (FORCE)`, name)).Error; err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}

	return nil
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
