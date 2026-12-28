package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

// SessionConfirmation is the password of somebody who is signed in, typed once
// more before something that cannot be undone.
type SessionConfirmation struct {
	SessionMutation
	Password config.Secret
}

// Confirm makes the session count as freshly signed in. It moves no end: a
// session gets no longer by it. A wrong password is ErrAuthenticationFailed.
func (r *SessionRepository) Confirm(ctx context.Context, request SessionConfirmation) error {
	record, err := readSessionRecord(ctx, r.pool, request.CredentialDigest)
	if err := confirmable(record, err, request, r); err != nil {
		return err
	}
	var hash string
	if err := r.pool.QueryRow(ctx, `SELECT password_hash FROM password_credentials WHERE account_id = $1::uuid`,
		record.session.AccountID).Scan(&hash); err != nil {
		return fmt.Errorf("reading the password to confirm: %w", err)
	}
	// The slow part holds no lock.
	started := false
	if err := r.passwordVerificationGate.Verify(ctx, func() error {
		started = true
		return verifyStoredCredential(ctx, request.Password, hash)
	}); err != nil {
		if !started || ctx.Err() != nil {
			return fmt.Errorf("waiting to check a password: %w", err)
		}
		return ErrAuthenticationFailed
	}

	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		locked, err := loadSessionRecord(ctx, tx, request.CredentialDigest)
		if err := confirmable(locked, err, request, r); err != nil {
			return err
		}
		// The password may have changed while the old one was checked.
		tag, err := tx.Exec(ctx, `
			UPDATE sessions SET reauthenticated_at = $2, updated_at = $2
			 WHERE id = $1::uuid
			   AND EXISTS (SELECT 1 FROM password_credentials WHERE account_id = $3::uuid AND password_hash = $4)`,
			locked.session.SessionID, r.now().UTC(), locked.session.AccountID, hash)
		if err != nil {
			return fmt.Errorf("confirming a session: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ErrAuthenticationFailed
		}
		return nil
	})
}

func confirmable(record sessionRecord, readErr error, request SessionConfirmation, r *SessionRepository) error {
	if errors.Is(readErr, pgx.ErrNoRows) {
		return ErrAuthenticationRequired
	}
	if readErr != nil {
		return fmt.Errorf("reading the session to confirm: %w", readErr)
	}
	if err := record.usable(r.now().UTC()); err != nil {
		return err
	}
	if !digestEqual(request.CSRFDigest, record.csrfDigest) {
		return ErrSessionCSRFFailed
	}
	return nil
}
