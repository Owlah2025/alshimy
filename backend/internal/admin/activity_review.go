package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/gradex/backend/internal/identity"
)

// Admin review of activity (D-119). The audit event stays the immutable record
// of what happened; the review is a separate, mutable fact about it. Nothing in
// this file can edit, hide, or undo an audit event, and nothing here is ever a
// precondition for an Instructor action.

const (
	ActivityReviewNeedsAttention = "NEEDS_ATTENTION"
	ActivityReviewReviewed       = "REVIEWED"
	ActivityReviewIntervened     = "INTERVENED"
	// ActivityReviewFilterNone selects events nobody needs to look at and nobody
	// has reviewed. It is a filter value, never a stored state.
	ActivityReviewFilterNone = "NONE"

	activityReviewNoteMax = 2000
)

var (
	ErrActivityEventNotFound  = errors.New("audit event was not found")
	ErrActivityReviewConflict = errors.New("activity review changed since it was read")
)

// activityNeedsAttentionSQL is the read-side rule for which events ask for an
// Admin's eye by default: things an Instructor did without anyone's prior
// approval that put something new in front of Students or into the shared
// catalogue. It is evaluated on read, so changing the rule never rewrites
// stored state.
const activityNeedsAttentionSQL = `(ae.actor_role = 'INSTRUCTOR' AND (
		(ae.action IN ('COURSE_PUBLISHED', 'COURSE_REVISION_PUBLISHED')
			AND ae.metadata->>'first_publication' = 'true')
		OR ae.action IN ('ACADEMIC_INSTITUTION_CREATED', 'ACADEMIC_SUBJECT_CREATED')
	))`

// activityEffectiveStateSQL is the review state an event presents: the Admin's
// stored decision, else NEEDS_ATTENTION when the default rule matches, else
// NULL. It requires the admin_activity_reviews join aliased rv.
const activityEffectiveStateSQL = `COALESCE(rv.state, CASE WHEN ` + activityNeedsAttentionSQL + ` THEN 'NEEDS_ATTENTION' END)`

// ActivityReview is how one audit event presents to the Activity Center.
type ActivityReview struct {
	// State is NEEDS_ATTENTION, REVIEWED, INTERVENED, or empty.
	State string `json:"state,omitempty"`
	// Explicit reports whether an Admin stored the state, as opposed to the
	// default rule deriving it.
	Explicit             bool       `json:"explicit"`
	UpdatedAt            *time.Time `json:"updated_at,omitempty"`
	UpdatedByAccountID   *string    `json:"updated_by_account_id,omitempty"`
	UpdatedByDisplayName *string    `json:"updated_by_display_name,omitempty"`
	// Revision is the optimistic-concurrency token for the next change; 0 when
	// no review is stored yet.
	Revision  int64 `json:"revision"`
	NoteCount int   `json:"note_count"`
}

type ActivityReviewNote struct {
	ID                string    `json:"id"`
	AuditEventID      string    `json:"audit_event_id"`
	AuthorAccountID   string    `json:"author_account_id"`
	AuthorDisplayName string    `json:"author_display_name"`
	Body              string    `json:"body"`
	CreatedAt         time.Time `json:"created_at"`
}

type SetActivityReviewRequest struct {
	Principal    identity.Principal
	AuditEventID string
	State        string
	// ExpectedRevision is required and must equal the stored review's revision
	// (0 when none is stored), so two Admins never silently overwrite each other.
	ExpectedRevision *int64
}

type AddActivityReviewNoteRequest struct {
	Principal    identity.Principal
	AuditEventID string
	Body         string
}

type ActivityReviewNotesRequest struct {
	Principal    identity.Principal
	AuditEventID string
}

func knownActivityReviewFilter(value string) bool {
	switch value {
	case ActivityReviewNeedsAttention, ActivityReviewReviewed, ActivityReviewIntervened, ActivityReviewFilterNone:
		return true
	default:
		return false
	}
}

func validStoredActivityReview(value string) bool {
	return value == ActivityReviewNeedsAttention || value == ActivityReviewReviewed || value == ActivityReviewIntervened
}

func validUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
}

// authorizeActivityReview: reviewing activity is an Admin operation.
func authorizeActivityReview(principal identity.Principal) error {
	decision := identity.Authorize(principal, identity.CapAdminOperations)
	if !decision.Allowed {
		return fmt.Errorf("%w: %s", ErrUnauthorized, decision.Reason)
	}
	return nil
}

func lockAuditEventForReview(ctx context.Context, tx pgx.Tx, eventID string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM audit_events WHERE id = $1::uuid)`, eventID).Scan(&exists); err != nil {
		return fmt.Errorf("reading audit event: %w", err)
	}
	if !exists {
		return ErrActivityEventNotFound
	}
	return nil
}

// SetActivityReview stores an Admin's review state for one audit event.
func (r *Repository) SetActivityReview(ctx context.Context, req SetActivityReviewRequest) (ActivityReview, error) {
	if err := authorizeActivityReview(req.Principal); err != nil {
		return ActivityReview{}, err
	}
	if !validUUID(req.AuditEventID) {
		return ActivityReview{}, ErrActivityEventNotFound
	}
	if !validStoredActivityReview(req.State) || req.ExpectedRevision == nil || *req.ExpectedRevision < 0 {
		return ActivityReview{}, ErrInvalidInput
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ActivityReview{}, fmt.Errorf("beginning activity review: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockAuditEventForReview(ctx, tx, req.AuditEventID); err != nil {
		return ActivityReview{}, err
	}
	// Serialize reviews of this one event. A row lock cannot do it when no review
	// is stored yet: two Admins would both read revision 0 and the second upsert
	// would silently overwrite the first.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('gradex.activity-review:' || $1))`, req.AuditEventID); err != nil {
		return ActivityReview{}, fmt.Errorf("serializing activity review: %w", err)
	}

	var current *int64
	if err := tx.QueryRow(ctx, `SELECT revision FROM admin_activity_reviews WHERE audit_event_id = $1::uuid FOR UPDATE`, req.AuditEventID).Scan(&current); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return ActivityReview{}, fmt.Errorf("locking activity review: %w", err)
	}
	have := int64(0)
	if current != nil {
		have = *current
	}
	if have != *req.ExpectedRevision {
		return ActivityReview{}, ErrActivityReviewConflict
	}

	var review ActivityReview
	var state string
	err = tx.QueryRow(ctx, `
		INSERT INTO admin_activity_reviews (audit_event_id, state, updated_by_account_id)
		VALUES ($1::uuid, $2, $3::uuid)
		ON CONFLICT (audit_event_id) DO UPDATE
		   SET state = EXCLUDED.state,
		       updated_by_account_id = EXCLUDED.updated_by_account_id,
		       updated_at = now(),
		       revision = admin_activity_reviews.revision + 1
		RETURNING state, updated_at, updated_by_account_id::text, revision,
		          (SELECT display_name FROM accounts WHERE id = $3::uuid),
		          (SELECT count(*) FROM admin_activity_review_notes WHERE audit_event_id = $1::uuid)
	`, req.AuditEventID, req.State, req.Principal.AccountID).Scan(
		&state, &review.UpdatedAt, &review.UpdatedByAccountID, &review.Revision,
		&review.UpdatedByDisplayName, &review.NoteCount)
	if err != nil {
		return ActivityReview{}, fmt.Errorf("storing activity review: %w", err)
	}
	review.State, review.Explicit = state, true
	if err := tx.Commit(ctx); err != nil {
		return ActivityReview{}, fmt.Errorf("committing activity review: %w", err)
	}
	return review, nil
}

// AddActivityReviewNote appends an Admin note to one audit event.
func (r *Repository) AddActivityReviewNote(ctx context.Context, req AddActivityReviewNoteRequest) (ActivityReviewNote, error) {
	if err := authorizeActivityReview(req.Principal); err != nil {
		return ActivityReviewNote{}, err
	}
	if !validUUID(req.AuditEventID) {
		return ActivityReviewNote{}, ErrActivityEventNotFound
	}
	body := strings.TrimSpace(req.Body)
	if body == "" || len([]rune(body)) > activityReviewNoteMax {
		return ActivityReviewNote{}, ErrInvalidInput
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ActivityReviewNote{}, fmt.Errorf("beginning activity review note: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockAuditEventForReview(ctx, tx, req.AuditEventID); err != nil {
		return ActivityReviewNote{}, err
	}
	var note ActivityReviewNote
	err = tx.QueryRow(ctx, `
		INSERT INTO admin_activity_review_notes (audit_event_id, author_account_id, body)
		VALUES ($1::uuid, $2::uuid, $3)
		RETURNING id::text, audit_event_id::text, author_account_id::text,
		          COALESCE((SELECT display_name FROM accounts WHERE id = $2::uuid), ''), body, created_at
	`, req.AuditEventID, req.Principal.AccountID, body).Scan(
		&note.ID, &note.AuditEventID, &note.AuthorAccountID, &note.AuthorDisplayName, &note.Body, &note.CreatedAt)
	if err != nil {
		return ActivityReviewNote{}, fmt.Errorf("storing activity review note: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ActivityReviewNote{}, fmt.Errorf("committing activity review note: %w", err)
	}
	return note, nil
}

// ListActivityReviewNotes returns one event's notes, oldest first.
func (r *Repository) ListActivityReviewNotes(ctx context.Context, req ActivityReviewNotesRequest) ([]ActivityReviewNote, error) {
	if err := validateIdentityRead(req.Principal); err != nil {
		return nil, err
	}
	if !validUUID(req.AuditEventID) {
		return nil, ErrActivityEventNotFound
	}
	rows, err := r.pool.Query(ctx, `
		SELECT n.id::text, n.audit_event_id::text, n.author_account_id::text,
		       COALESCE(a.display_name, ''), n.body, n.created_at
		FROM admin_activity_review_notes n
		LEFT JOIN accounts a ON a.id = n.author_account_id
		WHERE n.audit_event_id = $1::uuid
		ORDER BY n.created_at, n.id
	`, req.AuditEventID)
	if err != nil {
		return nil, fmt.Errorf("querying activity review notes: %w", err)
	}
	defer rows.Close()
	notes := make([]ActivityReviewNote, 0)
	for rows.Next() {
		var note ActivityReviewNote
		if err := rows.Scan(&note.ID, &note.AuditEventID, &note.AuthorAccountID, &note.AuthorDisplayName, &note.Body, &note.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning activity review note: %w", err)
		}
		notes = append(notes, note)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating activity review notes: %w", err)
	}
	return notes, nil
}
