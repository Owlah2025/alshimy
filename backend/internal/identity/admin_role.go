package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// SetRoleInTransaction moves an account between admin and student for the
// admins list, the only thing that may change a role (BR-A6); the database
// refuses any other change. Every session of the account ends with it: an admin
// session lives by the admin's shorter limits, so neither kind carries over.
func SetRoleInTransaction(ctx context.Context, tx pgx.Tx, accountID string, role Role, now time.Time) error {
	if !role.Valid() {
		return fmt.Errorf("unknown role %q", role)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('alshimy.admin_list_change', 'on', true)`); err != nil {
		return fmt.Errorf("opening the role change: %w", err)
	}
	tag, err := tx.Exec(ctx, `UPDATE accounts SET role = $2, revision = revision + 1, updated_at = $3 WHERE id = $1::uuid`,
		accountID, string(role), now)
	if err != nil {
		return fmt.Errorf("changing the account role: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrAccountNotFound
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('alshimy.admin_list_change', 'off', true)`); err != nil {
		return fmt.Errorf("closing the role change: %w", err)
	}
	if _, _, err := RevokeAllSessionsInTransaction(ctx, tx, accountID, RevokedByAdmin, now); err != nil {
		return err
	}
	return nil
}

// activatePendingAdmin makes the account an admin when its proven email is
// waiting on the admins list, and reports whether it did. An unverified address
// proves nothing, so it never matches.
func activatePendingAdmin(ctx context.Context, tx pgx.Tx, accountID, requestID string, now time.Time) (bool, error) {
	var entryID, email string
	err := tx.QueryRow(ctx, `
		UPDATE admin_entries e SET status = 'active', account_id = a.id, activated_at = $2
		  FROM accounts a
		 WHERE a.id = $1::uuid AND e.email = a.normalized_email AND e.status = 'pending'
		   AND a.status = 'ACTIVE' AND a.email_verified_at IS NOT NULL
		RETURNING e.id::text, e.email`, accountID, now).Scan(&entryID, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("activating a pending admin: %w", err)
	}
	if err := SetRoleInTransaction(ctx, tx, accountID, RoleAdmin, now); err != nil {
		return false, err
	}
	// The admin who listed the address is on the ADMIN_ADDED event; here the
	// address's owner arrived, and the system did the rest.
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_events
		  (actor_role, actor_descriptor, action, module, target_type, target_id, reason, metadata, correlation_id)
		VALUES ('SYSTEM', 'admins list', 'ADMIN_ACTIVATED', 'SETTINGS', 'ADMIN_ENTRY', $1,
		        'The owner of a listed email signed up or signed in',
		        jsonb_build_object('email', $2::text, 'account_id', $3::text), NULLIF($4, ''))`,
		entryID, email, accountID, requestID); err != nil {
		return false, fmt.Errorf("recording a pending admin's activation: %w", err)
	}
	return true, nil
}

// promoteOnLogin covers a listed address whose account was already there but
// could not be promoted then (suspended, or verified in the same instant). The
// password is already proven when it runs.
func (r *SessionRepository) promoteOnLogin(ctx context.Context, candidate loginCandidate, requestID string) (bool, error) {
	if candidate.role != RoleStudent {
		return false, nil
	}
	promoted := false
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var err error
		promoted, err = activatePendingAdmin(ctx, tx, candidate.accountID, requestID, r.now().UTC())
		return err
	})
	return promoted, err
}
