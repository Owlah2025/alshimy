package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrSectionPriceRequired refuses listing a Section for sale before its current
// price is above zero: a Section with no price could be shown but never quoted,
// and a free one would be a paid-purchase flow that collects nothing.
var ErrSectionPriceRequired = errors.New("a section needs a price before it can be listed for sale")

// SetSectionListingRequest lists or unlists one stable Section identity for
// sale on its own (D-119 item 3). Only the Course owner does this.
type SetSectionListingRequest struct {
	CourseID            string
	SectionIdentityID   string
	InstructorAccountID string
	Listed              bool
}

// SectionListing is the Section's for-sale state after a change.
type SectionListing struct {
	CourseID      string     `json:"course_id"`
	SectionID     string     `json:"section_id"`
	ListedForSale bool       `json:"listed_for_sale"`
	UpdatedAt     *time.Time `json:"listing_updated_at,omitempty"`
}

// SetSectionListing applies the owner's listing decision under the same
// Course lock and Instructor authorization as a price change. It changes no
// pending quote, purchase or entitlement: a Section already requested keeps
// its quote, and unlisting only stops new requests.
func (r *Repository) SetSectionListing(ctx context.Context, req SetSectionListingRequest) (*SectionListing, error) {
	if req.CourseID == "" || req.SectionIdentityID == "" || req.InstructorAccountID == "" {
		return nil, ErrCourseNotFound
	}
	var listing SectionListing
	err := r.ExecTx(ctx, func(tx pgx.Tx) error {
		courseRow, err := r.LockCourse(ctx, tx, req.CourseID)
		if err != nil {
			return err
		}
		if err := authorizeInstructorPricing(ctx, tx, courseRow, req.InstructorAccountID); err != nil {
			return err
		}
		var previous, priced bool
		err = tx.QueryRow(ctx, `
			SELECT csi.listed_for_sale,
			       COALESCE((SELECT pc.new_value_minor_units > 0 FROM course_price_changes pc
			                  WHERE pc.course_id = csi.course_id AND pc.section_id = csi.id
			                  ORDER BY pc.changed_at DESC, pc.id DESC LIMIT 1), false)
			  FROM course_section_identities csi
			 WHERE csi.id = $1::uuid AND csi.course_id = $2::uuid
			 FOR UPDATE
		`, req.SectionIdentityID, courseRow.ID).Scan(&previous, &priced)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCourseNotFound
		}
		if err != nil {
			return fmt.Errorf("locking section listing: %w", err)
		}
		listing = SectionListing{CourseID: courseRow.ID, SectionID: req.SectionIdentityID, ListedForSale: previous}
		if previous == req.Listed {
			return nil
		}
		if req.Listed && !priced {
			return ErrSectionPriceRequired
		}
		var updatedAt time.Time
		if err := tx.QueryRow(ctx, `
			UPDATE course_section_identities SET listed_for_sale = $2, listing_updated_at = now()
			 WHERE id = $1::uuid RETURNING listing_updated_at
		`, req.SectionIdentityID, req.Listed).Scan(&updatedAt); err != nil {
			return fmt.Errorf("updating section listing: %w", err)
		}
		listing.ListedForSale = req.Listed
		listing.UpdatedAt = &updatedAt
		actor := req.InstructorAccountID
		reason := "Section listed for sale by the Course instructor"
		if !req.Listed {
			reason = "Section withdrawn from sale by the Course instructor"
		}
		return WriteAuditEvent(ctx, tx, AuditEvent{
			ActorAccountID:  &actor,
			ActorRole:       "INSTRUCTOR",
			ActorDescriptor: actor,
			Action:          "COURSE_SECTION_LISTING_CHANGED",
			TargetType:      "SECTION",
			TargetID:        req.SectionIdentityID,
			Reason:          reason,
			Metadata: map[string]any{
				"course_id": courseRow.ID, "section_id": req.SectionIdentityID,
				"listed_for_sale": req.Listed,
			},
		})
	})
	if err != nil {
		return nil, err
	}
	return &listing, nil
}
