package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ownSessionsLimit bounds the list. Four admins sign in on a few devices each,
// so nobody reaches it.
const ownSessionsLimit = 50

// OwnSession is one place an account is signed in, as its owner sees it. ID
// names the row and opens nothing.
type OwnSession struct {
	ID         string
	SignedInAt time.Time
	LastUsedAt time.Time
	EndsAt     time.Time
}

// ListOwn returns the sessions of one account that still work, newest first.
// The conditions are those of sessionRecord.usable, so the list never shows a
// session that the next request would refuse.
func (r *SessionRepository) ListOwn(ctx context.Context, accountID string) ([]OwnSession, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.id::text, s.authenticated_at, s.last_activity_at,
		       LEAST(s.idle_expires_at, s.absolute_expires_at)
		  FROM sessions s
		  JOIN accounts a ON a.id = s.account_id
		 WHERE s.account_id = $1::uuid
		   AND a.status = 'ACTIVE'
		   AND s.state = 'ACTIVE'
		   AND s.admitted_epoch = a.session_epoch
		   AND s.idle_expires_at > $2
		   AND s.absolute_expires_at > $2
		 ORDER BY s.authenticated_at DESC, s.id
		 LIMIT $3`, accountID, r.now().UTC(), ownSessionsLimit)
	if err != nil {
		return nil, fmt.Errorf("listing an account's sessions: %w", err)
	}
	sessions, err := pgx.CollectRows(rows, pgx.RowToStructByPos[OwnSession])
	if err != nil {
		return nil, fmt.Errorf("reading an account's sessions: %w", err)
	}
	return sessions, nil
}

// noteUse writes down that a session was used. For activity it also moves the end
// for lack of use to one idle window from now, and never past the absolute end.
// Once a minute is precise enough, and a failure must not refuse the request.
func (r *SessionRepository) noteUse(ctx context.Context, record sessionRecord, now time.Time, activity bool) {
	idleEnd := record.session.IdleExpiresAt
	if activity {
		if moved := minTime(now.Add(r.window(record.session.Role).IdleExpiry()), record.session.AbsoluteExpiresAt); moved.After(idleEnd) {
			idleEnd = moved
		}
	}
	noted := now.Sub(record.lastActivityAt) < time.Minute
	if noted && idleEnd.Sub(record.session.IdleExpiresAt) < time.Minute {
		return
	}
	// The conditions repeat those of usable: a session that ended meanwhile stays ended.
	_, _ = r.pool.Exec(ctx, `
		UPDATE sessions
		   SET last_activity_at = GREATEST(last_activity_at, $2),
		       idle_expires_at = GREATEST(idle_expires_at, $3)
		 WHERE id = $1::uuid AND state = 'ACTIVE' AND idle_expires_at > $2 AND absolute_expires_at > $2`,
		record.session.SessionID, now, idleEnd)
}

// LogoutAll ends every session of the caller's account, the caller's own too,
// and records it once in the audit log. It accepts exactly what Logout accepts.
func (r *SessionRepository) LogoutAll(ctx context.Context, request SessionMutation) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("beginning the end of all sessions: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	record, err := loadSessionRecord(ctx, tx, request.CredentialDigest)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAuthenticationRequired
	}
	if err != nil {
		return fmt.Errorf("loading the session that ends all: %w", err)
	}
	if record.credentialRowState == "SUPERSEDED" {
		semanticErr := r.recordSupersededUse(ctx, tx, &record, UseStateChanging, request.RequestID)
		return commitSemantic(ctx, tx, semanticErr)
	}
	now := r.now().UTC()
	if err := record.usable(now); err != nil {
		return err
	}
	if !digestEqual(request.CSRFDigest, record.csrfDigest) {
		return ErrSessionCSRFFailed
	}
	_, ended, err := RevokeAllSessionsInTransaction(ctx, tx, record.session.AccountID, RevokedByLogoutAll, now)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_events
		  (actor_account_id, actor_role, actor_descriptor, action, module, target_type, target_id,
		   reason, metadata, correlation_id)
		VALUES ($1::uuid, $2, $1::text, 'SESSIONS_REVOKED_BY_OWNER', 'IDENTITY_AND_ACCESS', 'ACCOUNT', $1::text,
		        'The account signed out on every device',
		        jsonb_build_object('sessions_ended', $3::integer), NULLIF($4, ''))`,
		record.session.AccountID, string(record.session.Role), ended, request.RequestID); err != nil {
		return fmt.Errorf("recording the end of all sessions: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing the end of all sessions: %w", err)
	}
	return nil
}
