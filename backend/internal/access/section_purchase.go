package access

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Owlah2025/gradex/backend/internal/catalogpublic"
	"github.com/Owlah2025/gradex/backend/internal/identity"
	"github.com/Owlah2025/gradex/backend/internal/outbox"
)

// QuoteValidity is how long a Section quote or an upgrade quote holds its
// price (D-119 item 5). A plain Course or Bundle request keeps its existing
// no-expiry behaviour.
const QuoteValidity = 7 * 24 * time.Hour

// MaxAmountReceivedNoteLength bounds the Admin's explanation of a received
// amount that differs from the quote.
const MaxAmountReceivedNoteLength = 500

// MaxAmountReceivedMinorUnits bounds a recorded amount at 10,000 KWD — the
// seven-digit fils ceiling of every price input — so a mistyped amount cannot
// become credit no price could ever absorb, nor overflow a credit sum.
const MaxAmountReceivedMinorUnits int64 = 10_000_000

const PurchaseTargetSection PurchaseTargetKind = "SECTION"

// purchaseRequestColumns is the one column list every purchase-request read
// scans, in purchaseRequestScanTargets order.
const purchaseRequestColumns = `id::text, reference_code, COALESCE(course_id::text, ''), email, normalized_email,
	price_minor_units, currency, state, invitation_id::text,
	requested_at, payment_confirmed_at, invitation_created_at,
	access_granted_at, cancelled_at, COALESCE(course_title_ar, ''), COALESCE(course_title_en, ''),
	access_ends_at_snapshot, payment_confirmed_by_account_id::text,
	regular_price_minor_units, target_kind, bundle_id::text, bundle_revision,
	bundle_title_ar, bundle_title_en, requester_account_id::text, contact_phone,
	section_identity_id::text, section_title_ar, section_title_en, credit_minor_units,
	gross_price_minor_units, quote_expires_at, amount_received_minor_units`

var (
	// ErrSectionNotPurchasable covers a Section that is not in the live
	// revision, not listed for sale, or has no price. All three answer the same:
	// the Student cannot tell an unlisted Section from a missing one.
	ErrSectionNotPurchasable = errors.New("section is not available for purchase requests")
	// ErrSectionAlreadyAccessible means the Student already holds ACTIVE access
	// to that Section.
	ErrSectionAlreadyAccessible = errors.New("section access is already active")
	// ErrPurchaseRequestConflict means another live request for the same Course
	// would conflict with this one: a full-course or upgrade request while a
	// Section request waits, or the reverse. Credit could otherwise be quoted
	// against a payment that is still pending.
	ErrPurchaseRequestConflict = errors.New("another purchase request for this course is pending")
	// ErrPurchaseQuoteExpired means a Section or upgrade quote is past its
	// expiry and can no longer be confirmed. It is cancelled and requested again.
	ErrPurchaseQuoteExpired = errors.New("purchase quote has expired")
	// ErrAmountReceivedInvalid is a negative amount.
	ErrAmountReceivedInvalid = errors.New("amount received is invalid")
	// ErrAmountReceivedNoteRequired means the amount received differs from the
	// quote and no explanation was given, or the explanation is too long.
	ErrAmountReceivedNoteRequired = errors.New("a note is required when the amount received differs from the quote")
	// ErrCreditAlreadyConsumed means a credit line on the upgrade quote was
	// spent by another confirmation. The quote is cancelled and requested again.
	ErrCreditAlreadyConsumed = errors.New("upgrade credit was already used")
)

// CreditLine is one confirmed Section payment an upgrade quote credits.
type CreditLine struct {
	SourcePurchaseRequestID string `json:"source_purchase_request_id"`
	AmountMinorUnits        int64  `json:"amount_minor_units"`
}

// CoursePurchaseQuote is what a Student would be asked to pay for the full
// Course right now, and what they already own. It is a read: nothing is
// reserved until a request is created.
type CoursePurchaseQuote struct {
	CourseID string `json:"course_id"`
	// OwnsCourse is true where an ACTIVE, unexpired Course record exists,
	// whatever produced it (purchase, bundle, invitation).
	OwnsCourse bool `json:"owns_course"`
	// Full-course price before credit; nil where the Course has no price.
	GrossMinorUnits   *int64 `json:"gross_minor_units"`
	RegularMinorUnits *int64 `json:"regular_minor_units,omitempty"`
	CreditMinorUnits  int64  `json:"credit_minor_units"`
	// DueMinorUnits is max(0, gross - credit); nil where there is no price.
	DueMinorUnits *int64               `json:"due_minor_units"`
	Sections      []SectionOwnership   `json:"sections"`
	Pending       []PendingPurchaseRef `json:"pending"`
}

type SectionOwnership struct {
	SectionID    string     `json:"section_id"`
	Owned        bool       `json:"owned"`
	AccessEndsAt *time.Time `json:"access_ends_at,omitempty"`
	Pending      bool       `json:"pending"`
}

type PendingPurchaseRef struct {
	Reference      string             `json:"reference"`
	TargetKind     PurchaseTargetKind `json:"target_kind"`
	SectionID      *string            `json:"section_id,omitempty"`
	QuoteExpiresAt *time.Time         `json:"quote_expires_at,omitempty"`
}

// studentHasActiveSectionAccessTx reports an ACTIVE, unexpired SECTION record.
func studentHasActiveSectionAccessTx(
	ctx context.Context, tx pgx.Tx, studentAccountID, sectionIdentityID string, now time.Time,
) (bool, error) {
	var active bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM entitlements
		   WHERE student_account_id = $1::uuid AND scope_kind = 'SECTION' AND scope_id = $2::uuid
		     AND state = 'ACTIVE' AND revoked_at IS NULL AND access_ends_at > $3
		)
	`, studentAccountID, sectionIdentityID, now).Scan(&active); err != nil {
		return false, fmt.Errorf("checking existing Section access: %w", err)
	}
	return active, nil
}

// eligibleCreditTx lists the confirmed Section payments for this Course that
// no upgrade has consumed. Only an amount an Admin confirmed as received
// counts; a free, manual, invitation or bundle grant has no such amount.
func eligibleCreditTx(
	ctx context.Context, q interface {
		Query(context.Context, string, ...any) (pgx.Rows, error)
	}, studentAccountID, courseID string,
) ([]CreditLine, int64, error) {
	rows, err := q.Query(ctx, `
		SELECT pr.id::text, pr.amount_received_minor_units
		  FROM purchase_requests pr
		 WHERE pr.requester_account_id = $1::uuid AND pr.course_id = $2::uuid
		   AND pr.target_kind = 'SECTION' AND pr.state = 'ACCESS_GRANTED'
		   AND pr.amount_received_minor_units > 0
		   AND NOT EXISTS (
		       SELECT 1 FROM purchase_credit_consumptions pc
		        WHERE pc.source_purchase_request_id = pr.id)
		   -- A Section purchase whose own grant an Admin revoked no longer stands
		   -- as money held for the Student, so it is not credit. Expiry is not
		   -- revocation: an expired Section was paid for and still counts.
		   AND NOT EXISTS (
		       SELECT 1 FROM entitlements e
		        WHERE e.source_purchase_request_id = pr.id
		          AND (e.state = 'REVOKED' OR e.revoked_at IS NOT NULL))
		 ORDER BY pr.access_granted_at, pr.id
	`, studentAccountID, courseID)
	if err != nil {
		return nil, 0, fmt.Errorf("loading upgrade credit: %w", err)
	}
	defer rows.Close()
	lines := []CreditLine{}
	var total int64
	for rows.Next() {
		var line CreditLine
		if err := rows.Scan(&line.SourcePurchaseRequestID, &line.AmountMinorUnits); err != nil {
			return nil, 0, fmt.Errorf("scanning upgrade credit: %w", err)
		}
		lines = append(lines, line)
		total += line.AmountMinorUnits
	}
	return lines, total, rows.Err()
}

// expireStaleQuoteTx cancels a live request of this Student whose quote has
// expired, so a fresh request can take its place. It is the Student's own
// action and is audited as such.
func expireStaleQuoteTx(ctx context.Context, tx pgx.Tx, request PurchaseRequest, studentAccountID string, now time.Time) error {
	if _, err := tx.Exec(ctx, `
		UPDATE purchase_requests SET state = 'CANCELLED', cancelled_at = $2, updated_at = $2
		 WHERE id = $1::uuid AND state = 'WAITING_PAYMENT'
	`, request.ID, now); err != nil {
		return fmt.Errorf("expiring stale purchase quote: %w", err)
	}
	metadata, _ := json.Marshal(map[string]any{
		"reference": request.ReferenceCode, "course_id": request.CourseID, "expired_quote": true,
	})
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_events (
			actor_role, actor_account_id, actor_descriptor, action, module, target_type, target_id, reason, metadata
		) VALUES (
			'STUDENT', $1::uuid, 'AUTHENTICATED_STUDENT', 'PURCHASE_REQUEST_CANCELLED', 'IDENTITY_AND_ACCESS',
			'PURCHASE_REQUEST', $2::uuid, 'Expired purchase quote replaced by a new request', $3
		)
	`, studentAccountID, request.ID, metadata); err != nil {
		return fmt.Errorf("auditing stale purchase quote: %w", err)
	}
	return nil
}

// activeCourseRequestTx loads the Student's live COURSE request for a Course.
func activeCourseRequestTx(ctx context.Context, tx pgx.Tx, studentAccountID, courseID string) (*PurchaseRequest, error) {
	request, err := scanPurchaseRequest(tx.QueryRow(ctx, `
		SELECT `+purchaseRequestColumns+`
		  FROM purchase_requests
		 WHERE requester_account_id = $1::uuid AND course_id = $2::uuid AND target_kind = 'COURSE'
		   AND state IN ('WAITING_PAYMENT', 'INVITATION_CREATED')
		 FOR UPDATE
	`, studentAccountID, courseID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &request, nil
}

func waitingSectionRequestsExistTx(ctx context.Context, tx pgx.Tx, studentAccountID, courseID string, now time.Time) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM purchase_requests
		   WHERE requester_account_id = $1::uuid AND course_id = $2::uuid
		     AND target_kind = 'SECTION' AND state = 'WAITING_PAYMENT' AND quote_expires_at > $3)
	`, studentAccountID, courseID, now).Scan(&exists); err != nil {
		return false, fmt.Errorf("checking pending Section requests: %w", err)
	}
	return exists, nil
}

// createStudentUpgradeRequestTx writes a credit-bearing COURSE quote.
//
// The caller holds the Student's account lock, has refused active Course
// access and pending Section requests, and has found no live COURSE request,
// so the credit it reads cannot change before the quote is written.
func createStudentUpgradeRequestTx(
	ctx context.Context, tx pgx.Tx, courseID, studentAccountID, email, normalizedEmail, contact string,
	lines []CreditLine, credit int64, now time.Time,
) (PurchaseRequest, error) {
	request, err := scanPurchaseRequest(tx.QueryRow(ctx, `
		INSERT INTO purchase_requests (
			id, reference_code, course_id, email, normalized_email, requester_account_id,
			course_title_ar, course_title_en, price_minor_units, regular_price_minor_units,
			gross_price_minor_units, credit_minor_units, quote_expires_at, currency, state,
			requested_at, created_at, updated_at, contact_phone
		)
		SELECT
			$1::uuid,
			'GRX-' || upper(substr(replace(gen_random_uuid()::text, '-', ''), 1, 16)),
			c.id, $2, $3, $6::uuid,
			cr.title_ar, cr.title_en,
			GREATEST(0, COALESCE(price.offer_price_minor_units, price.new_value_minor_units) - $8),
			price.new_value_minor_units,
			COALESCE(price.offer_price_minor_units, price.new_value_minor_units), $8, $9,
			'KWD', 'WAITING_PAYMENT', $4, $4, $4, $7
		  FROM courses c
		  JOIN course_revisions cr ON cr.id = c.live_revision_id
		  JOIN LATERAL (
			SELECT new_value_minor_units, offer_price_minor_units
			  FROM course_price_changes
			 WHERE course_id = c.id AND section_id IS NULL
			 ORDER BY changed_at DESC, id DESC
			 LIMIT 1
		  ) price ON TRUE
		 WHERE c.id = $5::uuid AND `+catalogpublic.PublishedOnly("c", "cr")+`
		RETURNING `+purchaseRequestColumns+`
	`, uuid.NewString(), email, normalizedEmail, now, courseID, studentAccountID, contact, credit, now.Add(QuoteValidity)))
	if errors.Is(err, pgx.ErrNoRows) {
		return PurchaseRequest{}, ErrCourseNotPurchasable
	}
	if err != nil {
		return PurchaseRequest{}, fmt.Errorf("creating upgrade purchase request: %w", err)
	}
	for _, line := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_request_credit_lines (purchase_request_id, source_purchase_request_id, amount_minor_units)
			VALUES ($1::uuid, $2::uuid, $3)
		`, request.ID, line.SourcePurchaseRequestID, line.AmountMinorUnits); err != nil {
			return PurchaseRequest{}, fmt.Errorf("recording upgrade credit line: %w", err)
		}
	}
	request.CreditLines = lines
	return request, nil
}

// createStudentSectionRequestTx creates or reuses the Student's live request
// for one Section. The caller holds the Student's account lock.
func createStudentSectionRequestTx(
	ctx context.Context, tx pgx.Tx, courseID, sectionIdentityID, studentAccountID, email, normalizedEmail, contact string,
	now time.Time,
) (PurchaseRequest, bool, error) {
	existing, err := scanPurchaseRequest(tx.QueryRow(ctx, `
		SELECT `+purchaseRequestColumns+`
		  FROM purchase_requests
		 WHERE requester_account_id = $1::uuid AND section_identity_id = $2::uuid
		   AND target_kind = 'SECTION' AND state = 'WAITING_PAYMENT'
		 FOR UPDATE
	`, studentAccountID, sectionIdentityID))
	switch {
	case err == nil:
		if existing.CourseID != courseID {
			return PurchaseRequest{}, false, ErrSectionNotPurchasable
		}
		if existing.QuoteExpiresAt != nil && now.Before(*existing.QuoteExpiresAt) {
			if existing.ContactWhatsAppNumber == nil {
				if _, err := tx.Exec(ctx, `UPDATE purchase_requests SET contact_phone = $2 WHERE id = $1::uuid`,
					existing.ID, contact); err != nil {
					return PurchaseRequest{}, false, fmt.Errorf("filling purchase contact snapshot: %w", err)
				}
				existing.ContactWhatsAppNumber = &contact
			}
			return existing, false, nil
		}
		if err := expireStaleQuoteTx(ctx, tx, existing, studentAccountID, now); err != nil {
			return PurchaseRequest{}, false, err
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return PurchaseRequest{}, false, err
	}

	request, err := scanPurchaseRequest(tx.QueryRow(ctx, `
		INSERT INTO purchase_requests (
			id, reference_code, target_kind, course_id, section_identity_id, email, normalized_email,
			requester_account_id, course_title_ar, course_title_en, section_title_ar, section_title_en,
			price_minor_units, regular_price_minor_units, quote_expires_at, currency, state,
			requested_at, created_at, updated_at, contact_phone
		)
		SELECT
			$1::uuid,
			'GRX-' || upper(substr(replace(gen_random_uuid()::text, '-', ''), 1, 16)),
			'SECTION', c.id, csi.id, $2, $3, $6::uuid,
			cr.title_ar, cr.title_en, cs.title_ar, cs.title_en,
			COALESCE(price.offer_price_minor_units, price.new_value_minor_units),
			price.new_value_minor_units, $9, 'KWD', 'WAITING_PAYMENT', $4, $4, $4, $7
		  FROM courses c
		  JOIN course_revisions cr ON cr.id = c.live_revision_id
		  JOIN course_sections cs ON cs.revision_id = cr.id AND cs.section_identity_id = $8::uuid
		  JOIN course_section_identities csi ON csi.id = cs.section_identity_id AND csi.course_id = c.id
		  JOIN LATERAL (
			SELECT new_value_minor_units, offer_price_minor_units
			  FROM course_price_changes
			 WHERE course_id = c.id AND section_id = csi.id
			 ORDER BY changed_at DESC, id DESC
			 LIMIT 1
		  ) price ON TRUE
		 WHERE c.id = $5::uuid AND csi.listed_for_sale AND price.new_value_minor_units > 0
		   AND `+liveSectionHasOpenLessonSQL+`
		   AND `+catalogpublic.PublishedOnly("c", "cr")+`
		RETURNING `+purchaseRequestColumns+`
	`, uuid.NewString(), email, normalizedEmail, now, courseID, studentAccountID, contact, sectionIdentityID,
		now.Add(QuoteValidity)))
	if errors.Is(err, pgx.ErrNoRows) {
		return PurchaseRequest{}, false, ErrSectionNotPurchasable
	}
	if err != nil {
		return PurchaseRequest{}, false, fmt.Errorf("creating Section purchase request: %w", err)
	}
	return request, true, nil
}

// createStudentCourseOrUpgradeTx is the full-course branch of a Student
// purchase. It answers with an upgrade quote where the Student has unspent
// Section credit for this Course, and otherwise with the existing plain COURSE
// request behaviour. The caller holds the Student's account lock.
func createStudentCourseOrUpgradeTx(
	ctx context.Context, tx pgx.Tx, courseID, studentAccountID string, requester purchaseRequester, contact string,
	now time.Time,
) (PurchaseRequest, bool, error) {
	pendingSections, err := waitingSectionRequestsExistTx(ctx, tx, studentAccountID, courseID, now)
	if err != nil {
		return PurchaseRequest{}, false, err
	}
	if pendingSections {
		return PurchaseRequest{}, false, ErrPurchaseRequestConflict
	}
	active, err := activeCourseRequestTx(ctx, tx, studentAccountID, courseID)
	if err != nil {
		return PurchaseRequest{}, false, err
	}
	if active != nil {
		if active.QuoteExpiresAt == nil || now.Before(*active.QuoteExpiresAt) {
			// Reuse, exactly as a plain COURSE request is reused today.
			return createOrReuseStudentPurchaseRequestTx(
				ctx, tx, courseID, studentAccountID, requester.email, requester.normalizedEmail, contact, now,
			)
		}
		if err := expireStaleQuoteTx(ctx, tx, *active, studentAccountID, now); err != nil {
			return PurchaseRequest{}, false, err
		}
	}
	lines, credit, err := eligibleCreditTx(ctx, tx, studentAccountID, courseID)
	if err != nil {
		return PurchaseRequest{}, false, err
	}
	if credit == 0 {
		return createOrReuseStudentPurchaseRequestTx(
			ctx, tx, courseID, studentAccountID, requester.email, requester.normalizedEmail, contact, now,
		)
	}
	request, err := createStudentUpgradeRequestTx(
		ctx, tx, courseID, studentAccountID, requester.email, requester.normalizedEmail, contact, lines, credit, now,
	)
	if err != nil {
		return PurchaseRequest{}, false, err
	}
	return request, true, nil
}

// QuoteStudentCoursePurchase answers what the full Course would cost this
// Student now and which Sections they hold. Nothing is reserved.
func (r *Repository) QuoteStudentCoursePurchase(
	ctx context.Context, studentAccountID, courseID string, now time.Time,
) (CoursePurchaseQuote, error) {
	if r == nil || r.pool == nil {
		return CoursePurchaseQuote{}, errors.New("repository is not initialized")
	}
	if _, err := uuid.Parse(strings.TrimSpace(courseID)); err != nil {
		return CoursePurchaseQuote{}, ErrCourseNotPurchasable
	}
	if _, err := uuid.Parse(strings.TrimSpace(studentAccountID)); err != nil {
		return CoursePurchaseQuote{}, ErrPurchaseRequesterNotEligible
	}
	if now.IsZero() {
		now = time.Now()
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return CoursePurchaseQuote{}, fmt.Errorf("beginning purchase quote: %w", err)
	}
	defer tx.Rollback(ctx)

	quote := CoursePurchaseQuote{CourseID: courseID, Sections: []SectionOwnership{}, Pending: []PendingPurchaseRef{}}
	var gross, regular *int64
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(price.offer_price_minor_units, price.new_value_minor_units), price.new_value_minor_units
		  FROM courses c
		  JOIN course_revisions cr ON cr.id = c.live_revision_id
		  LEFT JOIN LATERAL (
			SELECT new_value_minor_units, offer_price_minor_units
			  FROM course_price_changes
			 WHERE course_id = c.id AND section_id IS NULL
			 ORDER BY changed_at DESC, id DESC
			 LIMIT 1
		  ) price ON TRUE
		 WHERE c.id = $1::uuid AND `+catalogpublic.PublishedOnly("c", "cr")+`
	`, courseID).Scan(&gross, &regular)
	if errors.Is(err, pgx.ErrNoRows) {
		return CoursePurchaseQuote{}, ErrCourseNotPurchasable
	}
	if err != nil {
		return CoursePurchaseQuote{}, fmt.Errorf("loading Course price for quote: %w", err)
	}
	quote.GrossMinorUnits, quote.RegularMinorUnits = gross, regular

	if quote.OwnsCourse, err = studentHasActiveAccessTx(ctx, tx, studentAccountID, courseID, now); err != nil {
		return CoursePurchaseQuote{}, err
	}
	if _, quote.CreditMinorUnits, err = eligibleCreditTx(ctx, tx, studentAccountID, courseID); err != nil {
		return CoursePurchaseQuote{}, err
	}
	if gross != nil {
		due := *gross - quote.CreditMinorUnits
		if due < 0 {
			due = 0
		}
		quote.DueMinorUnits = &due
	}

	rows, err := tx.Query(ctx, `
		SELECT cs.section_identity_id::text,
		       (SELECT max(e.access_ends_at) FROM entitlements e
		         WHERE e.student_account_id = $2::uuid AND e.scope_kind = 'SECTION'
		           AND e.scope_id = cs.section_identity_id AND e.state = 'ACTIVE'
		           AND e.revoked_at IS NULL AND e.access_ends_at > $3),
		       EXISTS (SELECT 1 FROM purchase_requests pr
		         WHERE pr.requester_account_id = $2::uuid AND pr.target_kind = 'SECTION'
		           AND pr.section_identity_id = cs.section_identity_id
		           AND pr.state = 'WAITING_PAYMENT' AND pr.quote_expires_at > $3)
		  FROM courses c
		  JOIN course_sections cs ON cs.revision_id = c.live_revision_id
		 WHERE c.id = $1::uuid
		 ORDER BY cs.position
	`, courseID, studentAccountID, now)
	if err != nil {
		return CoursePurchaseQuote{}, fmt.Errorf("loading Section ownership: %w", err)
	}
	for rows.Next() {
		var section SectionOwnership
		if err := rows.Scan(&section.SectionID, &section.AccessEndsAt, &section.Pending); err != nil {
			rows.Close()
			return CoursePurchaseQuote{}, fmt.Errorf("scanning Section ownership: %w", err)
		}
		section.Owned = section.AccessEndsAt != nil
		quote.Sections = append(quote.Sections, section)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return CoursePurchaseQuote{}, err
	}

	pending, err := tx.Query(ctx, `
		SELECT reference_code, target_kind, section_identity_id::text, quote_expires_at
		  FROM purchase_requests
		 WHERE requester_account_id = $1::uuid AND course_id = $2::uuid
		   AND state IN ('WAITING_PAYMENT', 'INVITATION_CREATED')
		   AND (quote_expires_at IS NULL OR quote_expires_at > $3)
		 ORDER BY requested_at
	`, studentAccountID, courseID, now)
	if err != nil {
		return CoursePurchaseQuote{}, fmt.Errorf("loading pending purchase requests: %w", err)
	}
	defer pending.Close()
	for pending.Next() {
		var ref PendingPurchaseRef
		if err := pending.Scan(&ref.Reference, &ref.TargetKind, &ref.SectionID, &ref.QuoteExpiresAt); err != nil {
			return CoursePurchaseQuote{}, fmt.Errorf("scanning pending purchase request: %w", err)
		}
		quote.Pending = append(quote.Pending, ref)
	}
	return quote, pending.Err()
}

// resolveAmountReceived applies the confirmation rule: no amount means the
// quoted price was received; a different amount needs a reason.
func resolveAmountReceived(request PurchaseRequest, amount *int64, note string) (int64, *string, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) > MaxAmountReceivedNoteLength {
		return 0, nil, ErrAmountReceivedNoteRequired
	}
	received := request.PriceMinorUnits
	if amount != nil {
		received = *amount
	}
	if received < 0 || received > MaxAmountReceivedMinorUnits {
		return 0, nil, ErrAmountReceivedInvalid
	}
	if received != request.PriceMinorUnits && note == "" {
		return 0, nil, ErrAmountReceivedNoteRequired
	}
	if note == "" {
		return received, nil, nil
	}
	return received, &note, nil
}

func recordAmountReceivedTx(ctx context.Context, tx pgx.Tx, request *PurchaseRequest, amount int64, note *string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE purchase_requests SET amount_received_minor_units = $2, amount_received_note = $3
		 WHERE id = $1::uuid
	`, request.ID, amount, note); err != nil {
		return fmt.Errorf("recording amount received: %w", err)
	}
	request.AmountReceivedMinorUnits = &amount
	return nil
}

// consumeUpgradeCreditTx spends every credit line on the quote, once. The
// primary key on the source request refuses a line another confirmation
// already spent.
func consumeUpgradeCreditTx(ctx context.Context, tx pgx.Tx, request PurchaseRequest, now time.Time) error {
	if request.CreditMinorUnits == 0 {
		return nil
	}
	var lines, total int64
	if err := tx.QueryRow(ctx, `
		SELECT count(*), COALESCE(sum(amount_minor_units), 0)
		  FROM purchase_request_credit_lines WHERE purchase_request_id = $1::uuid
	`, request.ID).Scan(&lines, &total); err != nil {
		return fmt.Errorf("loading upgrade credit lines: %w", err)
	}
	if lines == 0 || total != request.CreditMinorUnits {
		return ErrCreditAlreadyConsumed
	}
	// The quote fixed its credit, but a source an Admin revoked after quoting
	// is no longer money held for the Student: the confirmation is refused and
	// the Student requests a fresh quote.
	var revoked bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM purchase_request_credit_lines l
			  JOIN entitlements e ON e.source_purchase_request_id = l.source_purchase_request_id
			 WHERE l.purchase_request_id = $1::uuid
			   AND (e.state = 'REVOKED' OR e.revoked_at IS NOT NULL))
	`, request.ID).Scan(&revoked); err != nil {
		return fmt.Errorf("checking upgrade credit sources: %w", err)
	}
	if revoked {
		return ErrCreditAlreadyConsumed
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO purchase_credit_consumptions (
			source_purchase_request_id, consumed_by_purchase_request_id, amount_minor_units, consumed_at
		)
		SELECT source_purchase_request_id, purchase_request_id, amount_minor_units, $2
		  FROM purchase_request_credit_lines WHERE purchase_request_id = $1::uuid
	`, request.ID, now)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrCreditAlreadyConsumed
	}
	if err != nil {
		return fmt.Errorf("consuming upgrade credit: %w", err)
	}
	return nil
}

// liveSectionHasOpenLessonSQL is true when the live Section row aliased cs
// holds at least one Lesson that is not archived. A Section whose every Lesson
// is archived has nothing a new buyer could open, so it is not sold.
const liveSectionHasOpenLessonSQL = `EXISTS (
		SELECT 1 FROM course_lessons open_cl
		  JOIN course_lesson_identities open_cli ON open_cli.id = open_cl.lesson_identity_id
		 WHERE open_cl.section_id = cs.id AND open_cli.retired_at IS NULL)`

// grantPurchaseSectionTx is the Section twin of grantPurchaseCourseTx: one
// transaction carries the confirmation, the Enrollment, the SECTION
// Entitlement, the terminal state, the audit trail and the notification.
func (r *Repository) grantPurchaseSectionTx(
	ctx context.Context, tx pgx.Tx, request *PurchaseRequest, adminAccountID string, expiry, now time.Time,
) (*CourseGrant, error) {
	if request.RequesterAccountID == nil || request.SectionID == nil {
		return nil, ErrPurchaseRequestTransition
	}
	studentAccountID := *request.RequesterAccountID
	var role, status string
	var verifiedAt *time.Time
	var locale identity.Locale
	err := tx.QueryRow(ctx, `
		SELECT role::text, status::text, email_verified_at, locale
		  FROM accounts WHERE id = $1::uuid FOR UPDATE
	`, studentAccountID).Scan(&role, &status, &verifiedAt, &locale)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPurchaseRequesterNotEligible
	}
	if err != nil {
		return nil, fmt.Errorf("locking Section grant recipient: %w", err)
	}
	if role != "STUDENT" || status != "ACTIVE" || verifiedAt == nil {
		return nil, ErrPurchaseRequesterNotEligible
	}
	if !locale.Valid() {
		locale = identity.LocaleArabic
	}

	// The Section must still be part of the live Course and still hold a Lesson
	// that is not archived. A Section removed since the quote, or one whose
	// every Lesson was archived (D-119: a buyer after the archive never gets an
	// archived Lesson), grants nothing a Student could open, so the request is
	// refused and an Admin cancels it.
	var live bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM courses c
		    JOIN course_sections cs ON cs.revision_id = c.live_revision_id
		   WHERE c.id = $1::uuid AND cs.section_identity_id = $2::uuid
		     AND `+liveSectionHasOpenLessonSQL+`)
	`, request.CourseID, *request.SectionID).Scan(&live); err != nil {
		return nil, fmt.Errorf("checking Section is live: %w", err)
	}
	if !live {
		return nil, ErrSectionNotPurchasable
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO enrollments (id, student_account_id, course_id, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4)
		ON CONFLICT (student_account_id, course_id) DO UPDATE SET created_at = enrollments.created_at
	`, uuid.NewString(), studentAccountID, request.CourseID, now); err != nil {
		return nil, fmt.Errorf("creating Section purchase enrollment: %w", err)
	}

	entitlementID := uuid.NewString()
	tag, err := tx.Exec(ctx, `
		INSERT INTO entitlements (
			id, student_account_id, scope_kind, scope_id, course_id, grant_source,
			source_invitation_id, source_purchase_request_id, original_access_ends_at,
			access_ends_at, retirement_eligibility_at, state, revision, created_at, updated_at
		) VALUES (
			$1::uuid, $2::uuid, 'SECTION', $3::uuid, $4::uuid, 'PURCHASE_REQUEST',
			NULL, $5::uuid, $6, $6, $7, 'ACTIVE', 1, $7, $7
		)
		ON CONFLICT (student_account_id, scope_id)
			WHERE state = 'ACTIVE' AND scope_kind = 'SECTION' DO NOTHING
	`, entitlementID, studentAccountID, *request.SectionID, request.CourseID, request.ID, expiry, now)
	if err != nil {
		return nil, fmt.Errorf("creating Section purchase entitlement: %w", err)
	}
	disposition := "GRANTED"
	resulting := expiry
	if tag.RowsAffected() == 0 {
		if err := tx.QueryRow(ctx, `
			SELECT id::text, access_ends_at FROM entitlements
			 WHERE student_account_id = $1::uuid AND scope_kind = 'SECTION' AND scope_id = $2::uuid
			   AND state = 'ACTIVE' FOR UPDATE
		`, studentAccountID, *request.SectionID).Scan(&entitlementID, &resulting); err != nil {
			return nil, fmt.Errorf("loading concurrent Section entitlement: %w", err)
		}
		disposition = "PRESERVED"
	}

	if _, err := tx.Exec(ctx, `
		UPDATE purchase_requests
		   SET state = 'ACCESS_GRANTED', payment_confirmed_by_account_id = $1::uuid,
		       payment_confirmed_at = $2, access_ends_at_snapshot = $3,
		       access_granted_at = $2, updated_at = $2
		 WHERE id = $4::uuid
	`, adminAccountID, now, expiry, request.ID); err != nil {
		return nil, fmt.Errorf("completing Section purchase request: %w", err)
	}
	request.State = PurchaseRequestAccessGranted
	request.PaymentConfirmedByAccountID = &adminAccountID
	request.PaymentConfirmedAt = &now
	request.AccessEndsAtSnapshot = &expiry
	request.AccessGrantedAt = &now

	fields := map[string]any{
		"reference": request.ReferenceCode, "course_id": request.CourseID, "section_id": *request.SectionID,
		"scope_kind": "SECTION", "entitlement_id": entitlementID, "disposition": disposition,
		"price_minor_units": request.PriceMinorUnits, "amount_received_minor_units": request.AmountReceivedMinorUnits,
	}
	if request.amountReceivedNote != nil {
		fields["amount_received_note"] = *request.amountReceivedNote
	}
	metadata, _ := json.Marshal(fields)
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_events (
			actor_account_id, actor_role, actor_descriptor, action, module, target_type, target_id, reason, metadata
		) VALUES
		($1::uuid, 'ADMIN', $1, 'PURCHASE_REQUEST_PAYMENT_CONFIRMED', 'IDENTITY_AND_ACCESS',
		 'PURCHASE_REQUEST', $2::uuid, 'External/manual payment confirmed and Section access granted', $3),
		($1::uuid, 'ADMIN', $1, 'ENTITLEMENT_GRANTED', 'IDENTITY_AND_ACCESS',
		 'ENTITLEMENT', $4::uuid, 'Section access granted on external payment confirmation', $3)
	`, adminAccountID, request.ID, metadata, entitlementID); err != nil {
		return nil, fmt.Errorf("auditing Section purchase grant: %w", err)
	}

	courseTitle, sectionTitle := request.CourseTitleEn, ""
	if request.SectionTitleEn != nil {
		sectionTitle = *request.SectionTitleEn
	}
	if locale == identity.LocaleArabic {
		if request.CourseTitleAr != "" {
			courseTitle = request.CourseTitleAr
		}
		if request.SectionTitleAr != nil {
			sectionTitle = *request.SectionTitleAr
		}
	}
	event := outbox.Event{
		ID: uuid.NewString(), Type: "access.granted", SchemaVersion: 1,
		SourceModule: "IDENTITY_AND_ACCESS", AggregateType: "ENTITLEMENT",
		AggregateID: entitlementID, AggregateRevision: 1, CorrelationID: uuid.NewString(),
		SafePayload: map[string]any{
			"entitlement_id": entitlementID, "student_account_id": studentAccountID,
			"course_id": request.CourseID, "course_title": courseTitle + " — " + sectionTitle,
			"section_id": *request.SectionID, "purchase_request_id": request.ID,
			"access_ends_at": resulting.UTC().Format(time.RFC3339),
			"locale":         string(locale), "template_contract": "course-access-granted-v1",
			"purchase_backed": true,
		},
	}
	if _, err := r.outboxWriter.Append(ctx, tx, event, outbox.NoticeDelivery{
		Destination: request.NormalizedEmail, Locale: string(locale), TemplateContract: "course-access-granted-v1",
	}); err != nil {
		return nil, fmt.Errorf("writing Section grant notification: %w", err)
	}
	return &CourseGrant{
		CourseID: request.CourseID, SectionID: request.SectionID, EntitlementID: entitlementID,
		Disposition: disposition, ResultingAccessEndsAt: resulting,
	}, nil
}
