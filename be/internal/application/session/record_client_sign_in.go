package session

import (
	"context"
	"errors"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/session"
)

// RecordClientSignIn extends a live SSO Session's idle limit when a Client signs the Person in (ADR 12).
type RecordClientSignIn struct {
	reader session.SessionReader
	writer session.SessionWriter
	now    func() time.Time
}

func NewRecordClientSignIn(reader session.SessionReader, writer session.SessionWriter, now func() time.Time) *RecordClientSignIn {
	return &RecordClientSignIn{
		reader: reader,
		writer: writer,
		now:    now,
	}
}

func (u *RecordClientSignIn) Execute(ctx context.Context, sessionID int64) error {
	return errors.New("not implemented: FR1-T2")
}
