package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidPrice = errors.New("price must be non-negative")
)

type PriceChange struct {
	ID                      string    `json:"id"`
	CourseID                string    `json:"course_id"`
	SectionID               *string   `json:"section_id,omitempty"`
	OldValueMinorUnits      *int64    `json:"old_value_minor_units"`
	NewValueMinorUnits      int64     `json:"new_value_minor_units"`
	OldOfferPriceMinorUnits *int64    `json:"old_offer_price_minor_units"`
	OfferPriceMinorUnits    *int64    `json:"offer_price_minor_units"`
	ChangedByAccountID      string    `json:"changed_by_account_id"`
	Reason                  string    `json:"reason"`
	ChangedAt               time.Time `json:"changed_at"`
}

type SetCoursePriceRequest struct {
	CourseID       string
	AdminAccountID string
	// InstructorAccountID, set instead of AdminAccountID, is the Course owner
	// changing their own price (D-119). Ownership, owner eligibility and Admin
	// lifecycle are re-checked against the locked Course row; the Instructor
	// path never sets or clears an offer price.
	InstructorAccountID  string
	ActorDescriptor      string
	PriceMinorUnits      int64
	OfferPriceMinorUnits *int64
	OfferPriceSet        bool
	Reason               string
}

type SetSectionPriceRequest struct {
	CourseID            string
	SectionIdentityID   string
	AdminAccountID      string
	InstructorAccountID string
	ActorDescriptor     string
	PriceMinorUnits     int64
	Reason              string
}

// ErrOfferPriceAdminOwned refuses an Instructor price change that would set or
// clear a catalogue offer price. Offers remain an Admin promotion (D-104).
var ErrOfferPriceAdminOwned = errors.New("offer prices are set by Admins")

// defaultInstructorPriceReason fills the required reason column when an
// Instructor changes their own price without stating one.
const defaultInstructorPriceReason = "Price changed by the Course instructor"

// priceActor resolves who is changing a price. Exactly one of the Admin and
// Instructor identities must be present.
func priceActor(adminID, instructorID string) (actorID, role string, err error) {
	switch {
	case adminID != "" && instructorID != "":
		return "", "", errors.New("price change has both an Admin and an Instructor actor")
	case adminID != "":
		return adminID, "ADMIN", nil
	case instructorID != "":
		return instructorID, "INSTRUCTOR", nil
	default:
		return "", "", errors.New("admin account ID is required")
	}
}

// authorizeInstructorPricing applies the Instructor half of D-119 pricing to
// the locked Course row: the actor must own the Course and still be an active
// Instructor, and an archived or retired Course is not repriced by its
// Instructor. Admin-only states stay Admin-owned.
func authorizeInstructorPricing(ctx context.Context, tx pgx.Tx, course *CourseRow, instructorID string) error {
	if course.OwnerAccountID != instructorID {
		return ErrCourseNotFound
	}
	if err := lockEligibleOwner(ctx, tx, course.OwnerAccountID, course.ID); err != nil {
		return err
	}
	if CourseLifecycle(course.Lifecycle) == LifecycleArchived || course.RetiredAt != nil {
		return &LifecycleConflictError{
			CourseID: course.ID, Actual: course.Lifecycle,
			Expected: []string{string(LifecycleDraft), string(LifecyclePublished), string(LifecycleDelisted)},
		}
	}
	return nil
}

// SetCoursePrice appends a course price change record atomically with audit logging inside a transaction.
func (r *Repository) SetCoursePrice(ctx context.Context, req SetCoursePriceRequest) (*PriceChange, error) {
	if req.CourseID == "" {
		return nil, ErrCourseNotFound
	}
	actorID, actorRole, err := priceActor(req.AdminAccountID, req.InstructorAccountID)
	if err != nil {
		return nil, err
	}
	if actorRole == "INSTRUCTOR" {
		if req.OfferPriceSet {
			return nil, ErrOfferPriceAdminOwned
		}
		if strings.TrimSpace(req.Reason) == "" {
			req.Reason = defaultInstructorPriceReason
		}
	}
	if req.PriceMinorUnits < 0 {
		return nil, ErrInvalidPrice
	}
	if req.OfferPriceSet && req.OfferPriceMinorUnits != nil &&
		(*req.OfferPriceMinorUnits <= 0 || *req.OfferPriceMinorUnits >= req.PriceMinorUnits) {
		return nil, ErrInvalidOfferPrice
	}
	if strings.TrimSpace(req.Reason) == "" {
		return nil, ErrReasonRequired
	}

	var pc PriceChange
	err = r.ExecTx(ctx, func(tx pgx.Tx) error {
		courseRow, err := r.LockCourse(ctx, tx, req.CourseID)
		if err != nil {
			return err
		}
		if actorRole == "INSTRUCTOR" {
			if err := authorizeInstructorPricing(ctx, tx, courseRow, actorID); err != nil {
				return err
			}
		}

		var oldVal, oldOffer *int64
		err = tx.QueryRow(ctx, `
			SELECT new_value_minor_units, offer_price_minor_units
			FROM course_price_changes
			WHERE course_id = $1::uuid AND section_id IS NULL
			ORDER BY changed_at DESC, id DESC
			LIMIT 1
		`, courseRow.ID).Scan(&oldVal, &oldOffer)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("querying latest course price: %w", err)
		}

		offer := oldOffer
		if req.OfferPriceSet {
			offer = req.OfferPriceMinorUnits
		}
		if _, err := NewCatalogPrice(req.PriceMinorUnits, offer); err != nil {
			return err
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO course_price_changes (
				course_id, section_id, old_value_minor_units, new_value_minor_units,
				old_offer_price_minor_units, offer_price_minor_units,
				changed_by_account_id, reason, changed_at
			) VALUES (
				$1::uuid, NULL, $2, $3,
				$4, $5, $6::uuid, $7,
				GREATEST(
					clock_timestamp(),
					COALESCE(
						(SELECT MAX(changed_at) + interval '1 microsecond'
						 FROM course_price_changes
						 WHERE course_id = $1::uuid AND section_id IS NULL),
						clock_timestamp()
					)
				)
			)
			RETURNING id, course_id, section_id, old_value_minor_units, new_value_minor_units,
			          old_offer_price_minor_units, offer_price_minor_units,
			          changed_by_account_id, reason, changed_at
		`, courseRow.ID, oldVal, req.PriceMinorUnits, oldOffer, offer, actorID, req.Reason).Scan(
			&pc.ID, &pc.CourseID, &pc.SectionID, &pc.OldValueMinorUnits, &pc.NewValueMinorUnits,
			&pc.OldOfferPriceMinorUnits, &pc.OfferPriceMinorUnits,
			&pc.ChangedByAccountID, &pc.Reason, &pc.ChangedAt,
		)
		if err != nil {
			return fmt.Errorf("inserting course price change: %w", err)
		}

		if err := WriteAuditEvent(ctx, tx, AuditEvent{
			ActorAccountID:  &actorID,
			ActorRole:       actorRole,
			ActorDescriptor: req.ActorDescriptor,
			Action:          "COURSE_PRICE_CHANGED",
			TargetType:      "COURSE",
			TargetID:        courseRow.ID,
			Reason:          req.Reason,
			Metadata: map[string]any{
				"old_value_minor_units":       oldVal,
				"new_value_minor_units":       req.PriceMinorUnits,
				"old_offer_price_minor_units": oldOffer,
				"offer_price_minor_units":     offer,
			},
		}); err != nil {
			return fmt.Errorf("writing price change audit event: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &pc, nil
}

// courseHasLaunchPrice reports whether an Admin has set a Course-level catalog
// price. The current price is the newest `course_price_changes` row with a NULL
// section_id, exactly as the public read model resolves it, so the existence of
// any such row is the existence of a price. A Section price is never a
// substitute: Section is not an acquirable scope and its price is not displayed
// (D-045 resolved question 2).
//
// Amount is deliberately not constrained beyond the authoritative rule that a
// price is a non-negative integer amount in fils (ErrInvalidPrice, BR-019). No
// repository authority establishes a positive minimum, so zero is a price.
//
// The caller must already hold the course row lock. SetCoursePrice takes the
// same lock before appending, so price writes and approval serialize.
func courseHasLaunchPrice(ctx context.Context, tx pgx.Tx, courseID string) (bool, error) {
	var priced bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM course_price_changes
			WHERE course_id = $1::uuid AND section_id IS NULL
		)
	`, courseID).Scan(&priced)
	if err != nil {
		return false, fmt.Errorf("checking course launch price: %w", err)
	}
	return priced, nil
}

// SetSectionPrice appends a stable section price change record atomically with audit logging inside a transaction.
func (r *Repository) SetSectionPrice(ctx context.Context, req SetSectionPriceRequest) (*PriceChange, error) {
	if req.CourseID == "" || req.SectionIdentityID == "" {
		return nil, ErrCourseNotFound
	}
	actorID, actorRole, err := priceActor(req.AdminAccountID, req.InstructorAccountID)
	if err != nil {
		return nil, err
	}
	if actorRole == "INSTRUCTOR" && strings.TrimSpace(req.Reason) == "" {
		req.Reason = defaultInstructorPriceReason
	}
	if req.PriceMinorUnits < 0 {
		return nil, ErrInvalidPrice
	}
	if strings.TrimSpace(req.Reason) == "" {
		return nil, ErrReasonRequired
	}

	var pc PriceChange
	err = r.ExecTx(ctx, func(tx pgx.Tx) error {
		courseRow, err := r.LockCourse(ctx, tx, req.CourseID)
		if err != nil {
			return err
		}
		if actorRole == "INSTRUCTOR" {
			if err := authorizeInstructorPricing(ctx, tx, courseRow, actorID); err != nil {
				return err
			}
		}

		var sectionExists bool
		err = tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM course_section_identities
				WHERE id = $1::uuid AND course_id = $2::uuid
			)
		`, req.SectionIdentityID, courseRow.ID).Scan(&sectionExists)
		if err != nil {
			return fmt.Errorf("verifying section membership: %w", err)
		}
		if !sectionExists {
			return ErrCourseNotFound
		}

		var oldVal *int64
		err = tx.QueryRow(ctx, `
			SELECT new_value_minor_units
			FROM course_price_changes
			WHERE course_id = $1::uuid AND section_id = $2::uuid
			ORDER BY changed_at DESC, id DESC
			LIMIT 1
		`, courseRow.ID, req.SectionIdentityID).Scan(&oldVal)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("querying latest section price: %w", err)
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO course_price_changes (
				course_id, section_id, old_value_minor_units, new_value_minor_units,
				old_offer_price_minor_units, offer_price_minor_units,
				changed_by_account_id, reason, changed_at
			) VALUES (
				$1::uuid, $2::uuid, $3, $4, NULL, NULL,
				$5::uuid, $6,
				GREATEST(
					clock_timestamp(),
					COALESCE(
						(SELECT MAX(changed_at) + interval '1 microsecond'
						 FROM course_price_changes
						 WHERE course_id = $1::uuid AND section_id = $2::uuid),
						clock_timestamp()
					)
				)
			)
			RETURNING id, course_id, section_id, old_value_minor_units, new_value_minor_units,
			          old_offer_price_minor_units, offer_price_minor_units,
			          changed_by_account_id, reason, changed_at
		`, courseRow.ID, req.SectionIdentityID, oldVal, req.PriceMinorUnits, actorID, req.Reason).Scan(
			&pc.ID, &pc.CourseID, &pc.SectionID, &pc.OldValueMinorUnits, &pc.NewValueMinorUnits,
			&pc.OldOfferPriceMinorUnits, &pc.OfferPriceMinorUnits,
			&pc.ChangedByAccountID, &pc.Reason, &pc.ChangedAt,
		)
		if err != nil {
			return fmt.Errorf("inserting section price change: %w", err)
		}

		if err := WriteAuditEvent(ctx, tx, AuditEvent{
			ActorAccountID:  &actorID,
			ActorRole:       actorRole,
			ActorDescriptor: req.ActorDescriptor,
			Action:          "COURSE_PRICE_CHANGED",
			TargetType:      "SECTION",
			TargetID:        req.SectionIdentityID,
			Reason:          req.Reason,
			Metadata: map[string]any{
				"course_id":             courseRow.ID,
				"section_id":            req.SectionIdentityID,
				"old_value_minor_units": oldVal,
				"new_value_minor_units": req.PriceMinorUnits,
			},
		}); err != nil {
			return fmt.Errorf("writing section price change audit event: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &pc, nil
}

// GetCoursePriceHistory returns append-only price history for a course and its sections.
func (r *Repository) GetCoursePriceHistory(ctx context.Context, courseID string) ([]PriceChange, error) {
	if courseID == "" {
		return nil, ErrCourseNotFound
	}

	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM courses WHERE id = $1::uuid)`, courseID).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("checking course existence: %w", err)
	}
	if !exists {
		return nil, ErrCourseNotFound
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, course_id, section_id, old_value_minor_units, new_value_minor_units,
		       old_offer_price_minor_units, offer_price_minor_units,
		       changed_by_account_id, reason, changed_at
		FROM course_price_changes
		WHERE course_id = $1::uuid
		ORDER BY changed_at DESC, id DESC
	`, courseID)
	if err != nil {
		return nil, fmt.Errorf("querying price history: %w", err)
	}
	defer rows.Close()

	var history []PriceChange
	for rows.Next() {
		var pc PriceChange
		if err := rows.Scan(
			&pc.ID, &pc.CourseID, &pc.SectionID, &pc.OldValueMinorUnits, &pc.NewValueMinorUnits,
			&pc.OldOfferPriceMinorUnits, &pc.OfferPriceMinorUnits,
			&pc.ChangedByAccountID, &pc.Reason, &pc.ChangedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning price change: %w", err)
		}
		history = append(history, pc)
	}
	if history == nil {
		history = []PriceChange{}
	}
	return history, rows.Err()
}
