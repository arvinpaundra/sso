package database

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// quietLogger is GORM's logger when only failed queries are of interest.
type quietLogger struct {
	logger *zap.Logger
}

// NewLogger logs only GORM's failed queries, through zap, and never their values: a query carries
// hashes of tokens and secrets. A record not found is an answer, not a failure, so it is not logged.
func NewLogger(logger *zap.Logger) gormlogger.Interface {
	return quietLogger{logger: logger}
}

// LogMode returns the same logger: the level never makes it talk more.
func (l quietLogger) LogMode(_ gormlogger.LogLevel) gormlogger.Interface {
	return l
}

// Info logs nothing.
func (l quietLogger) Info(_ context.Context, _ string, _ ...any) {}

// Warn logs nothing, including the slow query warnings, whose text carries the query.
func (l quietLogger) Warn(_ context.Context, _ string, _ ...any) {}

// Error logs nothing: a failed query is logged by Trace, which does not format the query's values.
func (l quietLogger) Error(_ context.Context, _ string, _ ...any) {}

// Trace logs a failed query with its error. The query itself is never read, so its values cannot
// reach the log.
func (l quietLogger) Trace(_ context.Context, _ time.Time, _ func() (string, int64), err error) {
	if err == nil || errors.Is(err, gorm.ErrRecordNotFound) {
		return
	}

	l.logger.Error("query failed", zap.Error(err))
}
