//go:build !production

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// V3 P8 fixtures (D-119 items 4 and 13).
//
// One dedicated Student owns Section 2 of the seeded CS101 Course and nothing
// else of it, the state a confirmed Section purchase leaves. The My Learning
// card must say "1 of 2 sections" for them. Nothing about CS101 itself changes:
// its price, its Sections and every other Student's access stay as seeded.
const (
	v3SectionOwnerID            = "08b80000-0000-0000-0000-000000000001"
	v3SectionOwnerEmail         = "v3-section-owner@example.test"
	v3SectionOwnerInvitationID  = "08b80000-0000-0000-0000-000000000002"
	v3SectionOwnerEntitlementID = "08b80000-0000-0000-0000-000000000003"
	v3SectionOwnerEnrollmentID  = "08b80000-0000-0000-0000-000000000004"

	cs101CourseID         = "c0000000-0000-0000-0000-000000000001"
	cs101SectionIdentity2 = "10000000-0000-0000-0000-000000000002"
)

func seedV3Fixtures(ctx context.Context, tx pgx.Tx, adminID, passwordHash string, now, accessEndsAt time.Time) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ($1::uuid, $2, $2, 'STUDENT', 'ACTIVE', 'V3 Section Owner', $3)`,
		v3SectionOwnerID, v3SectionOwnerEmail, now); err != nil {
		return fmt.Errorf("insert V3 section owner: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO password_credentials (account_id, password_hash, state)
		VALUES ($1::uuid, $2, 'ACTIVE')`, v3SectionOwnerID, passwordHash); err != nil {
		return fmt.Errorf("insert V3 section owner credentials: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO course_access_invitations (
			id, course_id, email, normalized_email, created_by_account_id,
			accepted_by_account_id, decided_by_account_id, state, created_at, accepted_at, decided_at
		) VALUES ($1::uuid, $2::uuid, $3, $3, $4::uuid, $5::uuid, $4::uuid, 'APPROVED', $6, $6, $6)`,
		v3SectionOwnerInvitationID, cs101CourseID, v3SectionOwnerEmail, adminID, v3SectionOwnerID, now); err != nil {
		return fmt.Errorf("insert V3 section owner invitation: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO entitlements (
			id, student_account_id, scope_kind, scope_id, course_id, grant_source,
			source_invitation_id, original_access_ends_at, access_ends_at, retirement_eligibility_at, state
		) VALUES ($1::uuid, $2::uuid, 'SECTION', $3::uuid, $4::uuid, 'MANUAL_INVITATION', $5::uuid, $6, $6, $6, 'ACTIVE')`,
		v3SectionOwnerEntitlementID, v3SectionOwnerID, cs101SectionIdentity2, cs101CourseID, v3SectionOwnerInvitationID, accessEndsAt); err != nil {
		return fmt.Errorf("insert V3 section entitlement: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO enrollments (id, student_account_id, course_id)
		VALUES ($1::uuid, $2::uuid, $3::uuid)`, v3SectionOwnerEnrollmentID, v3SectionOwnerID, cs101CourseID); err != nil {
		return fmt.Errorf("insert V3 section owner enrollment: %w", err)
	}
	return nil
}
