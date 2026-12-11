package database_test

import (
	"os"
	"testing"

	"github.com/arvinpaundra/sso/internal/database/databasetest"
)

func TestMain(m *testing.M) {
	os.Exit(databasetest.Main(m))
}
