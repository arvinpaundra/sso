package test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/database"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// query is what GORM hands the logger: the SQL with its values filled in.
func query() (string, int64) {
	return `SELECT * FROM sessions WHERE id_hash = 'secret-value'`, 0
}

func newLogger() (gormlogger.Interface, *observer.ObservedLogs) {
	core, logs := observer.New(zapcore.DebugLevel)

	return database.NewLogger(zap.New(core)), logs
}

func TestLoggerLogsAFailedQueryWithoutItsValues(t *testing.T) {
	logger, logs := newLogger()

	logger.Trace(context.Background(), time.Now(), query, errors.New("connection reset"))

	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}

	entry := entries[0]
	if entry.Level != zapcore.ErrorLevel {
		t.Errorf("level = %s, want error", entry.Level)
	}

	text := entry.Message
	for key, value := range entry.ContextMap() {
		text += fmt.Sprintf(" %s=%v", key, value)
	}

	if !strings.Contains(text, "connection reset") {
		t.Errorf("entry %q does not carry the error", text)
	}
	if strings.Contains(text, "secret-value") {
		t.Errorf("entry %q carries a query value", text)
	}
}

func TestLoggerIsQuiet(t *testing.T) {
	tests := []struct {
		name string
		log  func(gormlogger.Interface)
	}{
		{"a successful query", func(l gormlogger.Interface) {
			l.Trace(context.Background(), time.Now(), query, nil)
		}},
		{"a record not found", func(l gormlogger.Interface) {
			l.Trace(context.Background(), time.Now(), query, gorm.ErrRecordNotFound)
		}},
		{"a slow query warning", func(l gormlogger.Interface) {
			l.Warn(context.Background(), "slow sql %s", "SELECT 'secret-value'")
		}},
		{"an info message", func(l gormlogger.Interface) {
			l.Info(context.Background(), "info %s", "secret-value")
		}},
		{"after LogMode(Info)", func(l gormlogger.Interface) {
			l.LogMode(gormlogger.Info).Trace(context.Background(), time.Now(), query, nil)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger, logs := newLogger()

			tt.log(logger)

			if logs.Len() != 0 {
				t.Fatalf("entries = %v, want none", logs.All())
			}
		})
	}
}
