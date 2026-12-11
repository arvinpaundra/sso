package session

import (
	"context"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/session"
)

// RecordClientSignIn extends a live SSO Session's idle limit when a Client signs the Person in.
type RecordClientSignIn struct {
	reader session.SessionReader
	writer session.SessionWriter
	clock  clock.Clock
}

func NewRecordClientSignIn(reader session.SessionReader, writer session.SessionWriter, clock clock.Clock) *RecordClientSignIn {
	return &RecordClientSignIn{
		reader: reader,
		writer: writer,
		clock:  clock,
	}
}

func (u *RecordClientSignIn) Execute(ctx context.Context, sessionID int64) error {
	now := u.clock.Now()

	found, err := u.reader.FindByID(ctx, sessionID)
	if err != nil {
		return err
	}

	if !found.LiveAt(now) {
		return session.ErrSessionNotFound
	}

	return u.writer.Touch(ctx, sessionID, now)
}
