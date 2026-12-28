package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/telegram"
)

// ErrNameLocked refuses a new name after the first request for an award (BR-A3).
// Only an admin can change it then.
var ErrNameLocked = errors.New("the name is locked")

// Students is what a student sees and changes of the own account (spec 007, US3).
// The account comes from the session and never from a request.
type Students struct {
	db *pgxpool.Pool
	// codes knows the lock and the forms of an address, for deleting an account.
	codes *EmailCodes
	now   func() time.Time
}

func NewStudents(db *pgxpool.Pool, codes *EmailCodes) (*Students, error) {
	if db == nil || codes == nil {
		return nil, errors.New("the students need a database and the codes by email")
	}
	return &Students{db: db, codes: codes, now: time.Now}, nil
}

// StudentProfile is the account as its owner sees it.
type StudentProfile struct {
	Name string `json:"name"`
	// NameComplete: the name fits BR-A2. An account of before may have a short
	// one, which is completed before the first exam.
	NameComplete bool   `json:"name_complete"`
	NameLocked   bool   `json:"name_locked"`
	Email        string `json:"email"`
	// Telegram is absent while the site has no bot.
	Telegram *StudentTelegram `json:"telegram"`
}

// StudentTelegram says whether results go to a chat. Dropped: Telegram refused
// the last message, so the connection ended.
type StudentTelegram struct {
	Linked  bool `json:"linked"`
	Dropped bool `json:"dropped"`
}

// Profile reads the account of one student.
func (s *Students) Profile(ctx context.Context, accountID string) (StudentProfile, error) {
	var profile StudentProfile
	var bot bool
	var chat StudentTelegram
	err := s.db.QueryRow(ctx, `
		SELECT display_name, email, name_locked_at IS NOT NULL, telegram_chat_id IS NOT NULL, telegram_dropped_at IS NOT NULL,
		       (SELECT `+telegram.BotName+` IS NOT NULL FROM site_settings WHERE site_settings.id = 1)
		  FROM accounts WHERE id = $1::uuid AND role = 'STUDENT' AND status = 'ACTIVE'`, accountID,
	).Scan(&profile.Name, &profile.Email, &profile.NameLocked, &chat.Linked, &chat.Dropped, &bot)
	if errors.Is(err, pgx.ErrNoRows) {
		return StudentProfile{}, ErrAccountNotFound
	}
	if err != nil {
		return StudentProfile{}, unnamed("reading a student's profile", err)
	}
	profile.NameComplete = CompleteName(profile.Name)
	if bot {
		profile.Telegram = &chat
	}
	return profile, nil
}

// CompleteName says whether a stored name is one that BR-A2 asks for.
func CompleteName(name string) bool {
	full, err := FullName(name)
	return err == nil && full == name
}

// Rename changes the student's own name while it is not locked. What is written
// down about it has neither the old name nor the new one (FR-047).
func (s *Students) Rename(ctx context.Context, accountID, typed, requestID string) (StudentProfile, error) {
	name, err := FullName(typed)
	if err != nil {
		return StudentProfile{}, err
	}
	var refused error
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var current string
		var locked bool
		var revision int
		err := tx.QueryRow(ctx, `
			SELECT display_name, name_locked_at IS NOT NULL, revision
			  FROM accounts WHERE id = $1::uuid AND role = 'STUDENT' AND status = 'ACTIVE' FOR UPDATE`, accountID,
		).Scan(&current, &locked, &revision)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			refused = ErrAccountNotFound
			return refused
		case err != nil:
			return err
		case locked:
			refused = ErrNameLocked
			return refused
		case current == name:
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET display_name = $2, revision = revision + 1, updated_at = $3 WHERE id = $1::uuid`,
			accountID, name, s.now().UTC()); err != nil {
			return err
		}
		return appendIdentitySecurityEvent(ctx, tx, securityEventAppend{
			eventType: "STUDENT_NAME_CHANGED", accountID: accountID, revision: revision + 1, requestID: requestID,
			evidence: map[string]any{"by": "student"},
		})
	})
	if refused != nil {
		return StudentProfile{}, refused
	}
	if err != nil {
		return StudentProfile{}, unnamed("changing a student's name", err)
	}
	return s.Profile(ctx, accountID)
}

// unnamed replaces an error of the database. PostgreSQL describes a refused row
// with its values, and pgx repeats a value that it cannot send: here a name, an
// address or a hash. What is left says which rule refused, or that the time was
// up.
func unnamed(doing string, err error) error {
	var refusal *pgconn.PgError
	switch {
	case errors.As(err, &refusal):
		return fmt.Errorf("%s: PostgreSQL %s %s", doing, refusal.Code, refusal.ConstraintName)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("%s: %w", doing, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%s: %w", doing, context.DeadlineExceeded)
	default:
		return fmt.Errorf("%s: %T", doing, err)
	}
}
