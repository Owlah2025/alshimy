package identity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrAccountChanged refuses a change to an account that is another one than the
// page of the admin shows.
var ErrAccountChanged = errors.New("the account changed since it was read")

// SuspensionReasons are the reasons that an admin chooses from. Nobody types one:
// it would be words about a person in a log (FR-045).
var SuspensionReasons = []string{"abuse", "request", "other"}

// ErrUnknownReason refuses a reason that is not on the list.
var ErrUnknownReason = errors.New("unknown reason")

// The states of a student's account as the panel has them.
const (
	StudentActive    = "active"
	StudentSuspended = "suspended"
)

// StudentLine is a student in the list of the admins (spec 007, FR-043).
type StudentLine struct {
	ID        string    `json:"id"`
	Version   int       `json:"version"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"created_at"`
	Attempts  int       `json:"attempts"`
}

// StudentLines is one page of them.
type StudentLines struct {
	Data     []StudentLine `json:"data"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
}

// StudentAccount is one student for the admins.
type StudentAccount struct {
	StudentLine
	NameLocked bool `json:"name_locked"`
	// Telegram says whether results go to a chat. Nobody sees which.
	Telegram bool `json:"telegram"`
}

// AdminAction is who changes the account of a student, and with which session: an
// admin, or for deleting also the student.
type AdminAction struct {
	Principal Principal
	Session   Session
	// Fresh is how long ago the password may have been typed.
	Fresh     time.Duration
	RequestID string
}

const (
	studentsOnPage    = 50
	maxStudentPage    = 100_000
	maxStudentLetters = 100

	studentLine = `a.id::text, a.revision, a.display_name, a.email, lower(a.status::text), a.created_at, (SELECT count(*) FROM exam_attempts t WHERE t.account_id = a.id)`
	// An admin is no student here, and a deleted account is nobody.
	aStudent = `a.role = 'STUDENT' AND a.status IN ('ACTIVE', 'SUSPENDED')`
)

func (l *StudentLine) targets() []any {
	return []any{&l.ID, &l.Version, &l.Name, &l.Email, &l.State, &l.CreatedAt, &l.Attempts}
}

// Search finds students by the words of a name in every spelling, or by a part of
// an address. Without words it is the newest accounts. state is "" for all.
func (s *Students) Search(ctx context.Context, typed, state string, page int) (StudentLines, error) {
	if letters := []rune(typed); len(letters) > maxStudentLetters {
		typed = string(letters[:maxStudentLetters])
	}
	// PostgreSQL takes neither in a text.
	typed = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(typed, ""), "\x00", ""))
	var name string
	if err := s.db.QueryRow(ctx, `SELECT arabic_normalize($1)`, typed).Scan(&name); err != nil {
		return StudentLines{}, unnamed("reading a search for students", err)
	}
	const found = ` FROM accounts a WHERE ` + aStudent + ` AND ($1 = '' OR a.status::text = upper($1))
		AND ($2 = '' OR strpos(a.normalized_email, $2) > 0
		     OR cardinality($3::text[]) > 0 AND NOT EXISTS (SELECT 1 FROM unnest($3::text[]) word WHERE strpos(arabic_normalize(a.display_name), word) = 0))`
	args := []any{state, strings.ToLower(typed), append([]string{}, strings.Fields(name)...)}
	list := StudentLines{Page: min(max(page, 1), maxStudentPage), PageSize: studentsOnPage}
	if err := s.db.QueryRow(ctx, `SELECT count(*)`+found, args...).Scan(&list.Total); err != nil {
		return StudentLines{}, unnamed("counting students", err)
	}
	rows, err := s.db.Query(ctx, `SELECT `+studentLine+found+` ORDER BY a.created_at DESC, a.id LIMIT $4 OFFSET $5`,
		append(args, studentsOnPage, (list.Page-1)*studentsOnPage)...)
	if err != nil {
		return StudentLines{}, unnamed("listing students", err)
	}
	list.Data, err = pgx.AppendRows([]StudentLine{}, rows, func(row pgx.CollectableRow) (line StudentLine, err error) {
		return line, row.Scan(line.targets()...)
	})
	if err != nil {
		return StudentLines{}, unnamed("listing students", err)
	}
	return list, nil
}

// Account is one student for an admin. The id of an admin is not found.
func (s *Students) Account(ctx context.Context, id string) (StudentAccount, error) {
	var account StudentAccount
	err := s.db.QueryRow(ctx, `SELECT `+studentLine+`, a.name_locked_at IS NOT NULL, a.telegram_chat_id IS NOT NULL
		FROM accounts a WHERE a.id = $1::uuid AND `+aStudent, id).Scan(append(account.targets(), &account.NameLocked, &account.Telegram)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return StudentAccount{}, ErrAccountNotFound
	}
	if err != nil {
		return StudentAccount{}, unnamed("reading a student", err)
	}
	return account, nil
}

// heldStudent is an account that an admin changes, under its lock.
type heldStudent struct {
	name     string
	locked   bool
	revision int
}

// administer runs one change of an admin under the lock of the account, and only on
// the version that the page shows.
func (s *Students) administer(ctx context.Context, by AdminAction, id string, version int,
	do func(tx pgx.Tx, student heldStudent) error) (StudentAccount, error) {
	var refused error
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var student heldStudent
		err := tx.QueryRow(ctx, `SELECT a.display_name, a.name_locked_at IS NOT NULL, a.revision FROM accounts a WHERE a.id = $1::uuid AND `+aStudent+` FOR UPDATE`,
			id).Scan(&student.name, &student.locked, &student.revision)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			refused = ErrAccountNotFound
			return refused
		case err != nil:
			return err
		case student.revision != version:
			refused = ErrAccountChanged
			return refused
		}
		return do(tx, student)
	})
	if refused != nil {
		return StudentAccount{}, refused
	}
	if err != nil {
		if errors.Is(err, ErrRecentAuthRequired) || errors.Is(err, ErrUnauthorized) {
			return StudentAccount{}, err
		}
		return StudentAccount{}, unnamed("changing a student", err)
	}
	return s.Account(ctx, id)
}

// auditStudent says who did what to which account. No name and no address is in it:
// the entry stays when the account is deleted (FR-045, FR-047).
func (s *Students) auditStudent(ctx context.Context, tx pgx.Tx, by AdminAction, id, action string, details map[string]any) error {
	encoded, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO audit_events (actor_account_id, actor_role, actor_descriptor, action, module, target_type, target_id, reason, metadata, correlation_id)
		VALUES ($1::uuid, 'ADMIN', $1::text, $2, 'STUDENTS', 'ACCOUNT', $3, 'Changed in the admin area', $4, NULLIF($5, ''))`,
		by.Principal.AccountID, action, id, encoded, by.RequestID)
	return err
}

// RenameByAdmin corrects the name of a student, also a locked one (BR-A3).
func (s *Students) RenameByAdmin(ctx context.Context, by AdminAction, id string, version int, typed string) (StudentAccount, error) {
	name, err := FullName(typed)
	if err != nil {
		return StudentAccount{}, err
	}
	return s.administer(ctx, by, id, version, func(tx pgx.Tx, student heldStudent) error {
		if student.name == name {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET display_name = $2, revision = revision + 1, updated_at = $3 WHERE id = $1::uuid`, id, name, s.now().UTC()); err != nil {
			return err
		}
		if err := appendIdentitySecurityEvent(ctx, tx, securityEventAppend{
			eventType: "STUDENT_NAME_CHANGED", accountID: id, revision: student.revision + 1, requestID: by.RequestID, evidence: map[string]any{"by": "admin"},
		}); err != nil {
			return err
		}
		return s.auditStudent(ctx, tx, by, id, "STUDENT_RENAMED", map[string]any{"locked": student.locked})
	})
}

// Suspend stops an account: every session of it ends at once, and nobody signs in.
func (s *Students) Suspend(ctx context.Context, by AdminAction, id string, version int, reason string) (StudentAccount, error) {
	known := false
	for _, one := range SuspensionReasons {
		known = known || one == reason
	}
	if !known {
		return StudentAccount{}, ErrUnknownReason
	}
	if err := CheckRecentAuthentication(by.Session, by.Fresh, s.now()); err != nil {
		return StudentAccount{}, err
	}
	return s.administer(ctx, by, id, version, func(tx pgx.Tx, _ heldStudent) error {
		done, err := SuspendAccount(ctx, tx, SuspendAccountRequest{
			ActorPrincipal: by.Principal, ActorSession: by.Session, RecentAuthWindow: by.Fresh,
			SubjectAccountID: id, Reason: reason, Now: s.now().UTC(), RequestID: by.RequestID,
		})
		if err != nil || done.AlreadySuspended {
			return err
		}
		return s.auditStudent(ctx, tx, by, id, "STUDENT_SUSPENDED", map[string]any{"reason": reason})
	})
}

// Reinstate opens a stopped account again. Its student signs in anew.
func (s *Students) Reinstate(ctx context.Context, by AdminAction, id string, version int) (StudentAccount, error) {
	if err := CheckRecentAuthentication(by.Session, by.Fresh, s.now()); err != nil {
		return StudentAccount{}, err
	}
	return s.administer(ctx, by, id, version, func(tx pgx.Tx, _ heldStudent) error {
		done, err := ReinstateAccount(ctx, tx, ReinstateAccountRequest{
			ActorPrincipal: by.Principal, ActorSession: by.Session, RecentAuthWindow: by.Fresh,
			SubjectAccountID: id, Reason: "opened by an admin", Now: s.now().UTC(), RequestID: by.RequestID,
		})
		if err != nil || done.AlreadyActive {
			return err
		}
		return s.auditStudent(ctx, tx, by, id, "STUDENT_REINSTATED", map[string]any{})
	})
}
