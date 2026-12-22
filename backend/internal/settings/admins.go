package settings

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// MaxAdmins is how many entries the list holds, active and pending together
// (BR-A6).
const MaxAdmins = 4

// CodeAlreadyListed is the code of an email that is already on the list.
const CodeAlreadyListed = "ALREADY_LISTED"

var (
	ErrAdminLimit       = errors.New("the admins list is full")
	ErrCannotRemoveSelf = errors.New("an admin cannot remove themselves")
	ErrLastAdmin        = errors.New("the last active admin cannot be removed")
	// ErrNotAdmin refuses a caller who left the list while the request waited.
	ErrNotAdmin = errors.New("the caller is no longer an admin")
)

// Admin is one entry of the list. A pending one waits for its owner to have an
// account and then to set a new password from the emailed link; no invitation is
// sent (BR-T1). NeedsNewPassword says that only the second step is left.
type Admin struct {
	Email   string    `json:"email"`
	Status  string    `json:"status"`
	Name    *string   `json:"name"`
	Self    bool      `json:"self"`
	AddedAt time.Time `json:"added_at"`

	NeedsNewPassword bool `json:"needs_new_password"`
}

const adminSQL = `
	SELECT e.email, e.status, a.display_name, COALESCE(e.account_id = $1::uuid, false), e.added_at,
	       e.status = 'pending' AND EXISTS (SELECT 1 FROM accounts p
	         WHERE p.normalized_email = e.email AND p.status = 'ACTIVE' AND p.email_verified_at IS NOT NULL)
	  FROM admin_entries e LEFT JOIN accounts a ON a.id = e.account_id `

func scanAdmin(row pgx.CollectableRow) (Admin, error) {
	var entry Admin
	err := row.Scan(&entry.Email, &entry.Status, &entry.Name, &entry.Self, &entry.AddedAt, &entry.NeedsNewPassword)
	return entry, err
}

func (s *Service) ListAdmins(ctx context.Context, actor content.Actor) ([]Admin, error) {
	rows, err := s.db.Query(ctx, adminSQL+`ORDER BY e.added_at, e.email`, actor.AccountID)
	if err != nil {
		return nil, fmt.Errorf("listing admins: %w", err)
	}
	list, err := pgx.CollectRows(rows, scanAdmin)
	if err != nil {
		return nil, fmt.Errorf("listing admins: %w", err)
	}
	return list, nil
}

// changeAdmins runs one change of the list alone: the lock makes every other
// change wait, so the limit and the last admin are judged on the real list.
func (s *Service) changeAdmins(ctx context.Context, actor content.Actor, change func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM site_settings WHERE id = 1 FOR UPDATE`); err != nil {
			return fmt.Errorf("locking the admins list: %w", err)
		}
		var listed bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM admin_entries WHERE account_id = $1::uuid AND status = 'active')`,
			actor.AccountID).Scan(&listed); err != nil {
			return fmt.Errorf("checking the caller: %w", err)
		}
		if !listed {
			return ErrNotAdmin
		}
		return change(tx)
	})
}

// AddAdmin lists an email. It promotes nobody, not even a verified account with
// that email: its password may be somebody else's. The rights come with the new
// password the owner sets from the emailed link (US5, scenario 3).
func (s *Service) AddAdmin(ctx context.Context, actor content.Actor, email string) (Admin, error) {
	normalized, err := identity.NormalizeEmail(email)
	if err != nil {
		return Admin{}, &content.FieldError{Field: "email", Code: content.CodeInvalid}
	}
	var added Admin
	err = s.changeAdmins(ctx, actor, func(tx pgx.Tx) error {
		var total int
		var listed bool
		if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(bool_or(email = $1), false) FROM admin_entries`, normalized).Scan(&total, &listed); err != nil {
			return fmt.Errorf("counting admins: %w", err)
		}
		if listed {
			return &content.FieldError{Field: "email", Code: CodeAlreadyListed}
		}
		if total >= MaxAdmins {
			return ErrAdminLimit
		}

		var entryID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO admin_entries (email, status, added_by, added_at)
			VALUES ($1, 'pending', $2::uuid, $3) RETURNING id::text`,
			normalized, actor.AccountID, s.now().UTC()).Scan(&entryID); err != nil {
			return fmt.Errorf("adding an admin: %w", err)
		}
		rows, err := tx.Query(ctx, adminSQL+`WHERE e.id = $2::uuid`, actor.AccountID, entryID)
		if err != nil {
			return fmt.Errorf("reading the new admin: %w", err)
		}
		if added, err = pgx.CollectExactlyOneRow(rows, scanAdmin); err != nil {
			return fmt.Errorf("reading the new admin: %w", err)
		}
		return audit(ctx, tx, actor, "ADMIN_ADDED", "ADMIN_ENTRY", entryID, nil,
			map[string]any{"email": normalized, "status": added.Status})
	})
	return added, err
}

// RemoveAdmin takes an entry off the list. An active admin becomes a student
// and is signed out, so their next admin request is refused (US5, scenario 5).
func (s *Service) RemoveAdmin(ctx context.Context, actor content.Actor, email string) error {
	normalized, err := identity.NormalizeEmail(email)
	if err != nil {
		return content.ErrNotFound
	}
	return s.changeAdmins(ctx, actor, func(tx pgx.Tx) error {
		var entryID, status string
		var accountID *string
		err := tx.QueryRow(ctx, `SELECT id::text, status, account_id::text FROM admin_entries WHERE email = $1 FOR UPDATE`,
			normalized).Scan(&entryID, &status, &accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			return content.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("finding the admin: %w", err)
		}
		if accountID != nil && *accountID == actor.AccountID {
			return ErrCannotRemoveSelf
		}
		if accountID != nil {
			var active int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM admin_entries WHERE status = 'active'`).Scan(&active); err != nil {
				return fmt.Errorf("counting active admins: %w", err)
			}
			if active <= 1 {
				return ErrLastAdmin
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM admin_entries WHERE id = $1::uuid`, entryID); err != nil {
			return fmt.Errorf("removing an admin: %w", err)
		}
		if accountID != nil {
			if err := identity.SetRoleInTransaction(ctx, tx, *accountID, identity.RoleStudent, s.now().UTC()); err != nil {
				return err
			}
		}
		return audit(ctx, tx, actor, "ADMIN_REMOVED", "ADMIN_ENTRY", entryID, nil,
			map[string]any{"email": normalized, "status": status})
	})
}
