package identity

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// DeletedName is what stands in the place of a name when its account is deleted.
const DeletedName = "حساب محذوف"

// DeleteOwn deletes the account of the student who is signed in (BR-D2). session
// has to be confirmed within fresh.
func (s *Students) DeleteOwn(ctx context.Context, own AdminAction) error {
	id := own.Principal.AccountID
	return s.delete(ctx, own, id, nil, func(tx pgx.Tx, revision int) error {
		return appendIdentitySecurityEvent(ctx, tx, securityEventAppend{
			eventType: "ACCOUNT_DELETED", accountID: id, revision: revision, requestID: own.RequestID, evidence: map[string]any{"by": "student"},
		})
	})
}

// DeleteByAdmin does the same for a student who asked an admin. An account of an
// admin is not found: it leaves the list of the admins first.
func (s *Students) DeleteByAdmin(ctx context.Context, by AdminAction, id string, version int) error {
	return s.delete(ctx, by, id, &version, func(tx pgx.Tx, revision int) error {
		if err := appendIdentitySecurityEvent(ctx, tx, securityEventAppend{
			eventType: "ACCOUNT_DELETED", accountID: id, revision: revision, requestID: by.RequestID, evidence: map[string]any{"by": "admin"},
		}); err != nil {
			return err
		}
		return s.auditStudent(ctx, tx, by, id, "STUDENT_DELETED", map[string]any{})
	})
}

// delete empties an account at once and for good (FR-012, FR-047, research R5). The
// row stays, because the logs that only grow refer to it, and says nothing about
// anybody. What was emailed to the address goes seven days after it was written.
func (s *Students) delete(ctx context.Context, by AdminAction, id string, version *int, record func(tx pgx.Tx, revision int) error) error {
	if err := CheckRecentAuthentication(by.Session, by.Fresh, s.now()); err != nil {
		return err
	}
	var refused error
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// The address first, then the account, then the rows, like everybody who
		// touches the forms of an address (lockKey): a form for a new password that is
		// asked for in this moment comes before all of it or after it.
		var address string
		err := tx.QueryRow(ctx, `SELECT a.normalized_email FROM accounts a WHERE a.id = $1::uuid AND `+aStudent, id).Scan(&address)
		if errors.Is(err, pgx.ErrNoRows) {
			refused = ErrAccountNotFound
			return refused
		}
		if err != nil {
			return err
		}
		key, err := s.codes.addressKey(address)
		if err != nil {
			return err
		}
		if err := lockKey(ctx, tx, key); err != nil {
			return err
		}
		var revision int
		err = tx.QueryRow(ctx, `SELECT a.revision FROM accounts a WHERE a.id = $1::uuid AND `+aStudent+` FOR UPDATE`, id).Scan(&revision)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			refused = ErrAccountNotFound
			return refused
		case err != nil:
			return err
		case version != nil && *version != revision:
			refused = ErrAccountChanged
			return refused
		}
		if err := makeDecoys(ctx, tx, `account_id = $1::uuid`, id); err != nil {
			return err
		}
		for _, statement := range []string{
			`DELETE FROM password_credentials WHERE account_id = $1::uuid`,
			`DELETE FROM sessions WHERE account_id = $1::uuid`,
			`DELETE FROM listening_progress WHERE account_id = $1::uuid`,
			// Answers and messages about results go with their attempt.
			`DELETE FROM exam_attempts WHERE account_id = $1::uuid`,
		} {
			if _, err := tx.Exec(ctx, statement, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE accounts
			   SET status = 'DELETED', normalized_email = 'deleted-' || id || '@account.invalid', email = 'deleted-' || id || '@account.invalid',
			       display_name = $2, email_verified_at = NULL, name_locked_at = NULL, telegram_chat_id = NULL, telegram_linked_at = NULL,
			       telegram_dropped_at = NULL, telegram_link_hash = NULL, telegram_link_expires_at = NULL,
			       session_epoch = session_epoch + 1, revision = revision + 1, updated_at = $3
			 WHERE id = $1::uuid`, id, DeletedName, s.now().UTC()); err != nil {
			return err
		}
		return record(tx, revision+1)
	})
	if refused != nil {
		return refused
	}
	if err != nil {
		return unnamed("deleting an account", err)
	}
	return nil
}
