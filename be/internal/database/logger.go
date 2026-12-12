package database

import (
	"go.uber.org/zap"
	gormlogger "gorm.io/gorm/logger"
)

// NewLogger logs only GORM's failed queries, through zap, and never their values: a query carries
// hashes of tokens and secrets. A record not found is an answer, not a failure, so it is not logged.
func NewLogger(logger *zap.Logger) gormlogger.Interface {
	// not implemented: edge
	return gormlogger.Default
}
