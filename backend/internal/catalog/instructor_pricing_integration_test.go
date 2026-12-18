//go:build integration

package catalog

import (
	"context"
	"errors"
	"testing"
)

// setupInstructorPricing returns the pricing fixture plus one Section identity
// of the fixture Course.
func setupInstructorPricing(t *testing.T) (repo *Repository, courseID, sectionID, instID string) {
	t.Helper()
	repo, _, instID, courseID = setupPricingIntegrationTest(t)
	course, err := repo.GetOwnedCourse(context.Background(), courseID, instID)
	if err != nil {
		t.Fatalf("getting owned course: %v", err)
	}
	section, err := repo.AddSection(context.Background(), AddSectionRequest{
		CourseID: courseID, RevisionID: course.EditableRevision.ID, OwnerAccountID: instID,
		TitleAr: "قسم", TitleEn: "Section",
	}, instID)
	if err != nil {
		t.Fatalf("adding section: %v", err)
	}
	return repo, courseID, section.SectionIdentityID, instID
}

// D-119: the Course owner sets the full-Course and Section prices themselves.

func TestInstructorSetsOwnCourseAndSectionPrice(t *testing.T) {
	repo, courseID, sectionID, instID := setupInstructorPricing(t)
	p, ctx := pool(t)

	change, err := repo.SetCoursePrice(ctx, SetCoursePriceRequest{
		CourseID: courseID, InstructorAccountID: instID, ActorDescriptor: instID, PriceMinorUnits: 30_000,
	})
	if err != nil {
		t.Fatalf("Instructor SetCoursePrice: %v", err)
	}
	if change.NewValueMinorUnits != 30_000 || change.ChangedByAccountID != instID || change.Reason != defaultInstructorPriceReason {
		t.Fatalf("course price change = %+v, want 30000 by the Instructor with the default reason", change)
	}
	if _, err := repo.SetSectionPrice(ctx, SetSectionPriceRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: instID,
		ActorDescriptor: instID, PriceMinorUnits: 8_000, Reason: "Early-bird section price",
	}); err != nil {
		t.Fatalf("Instructor SetSectionPrice: %v", err)
	}

	rows, err := p.Query(ctx, `
		SELECT actor_role, target_type, actor_account_id::text FROM audit_events
		WHERE action = 'COURSE_PRICE_CHANGED' ORDER BY occurred_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var seen []string
	for rows.Next() {
		var role, target, actor string
		if err := rows.Scan(&role, &target, &actor); err != nil {
			t.Fatal(err)
		}
		if role != "INSTRUCTOR" || actor != instID {
			t.Fatalf("price audit actor = %s/%s, want INSTRUCTOR/%s", role, actor, instID)
		}
		seen = append(seen, target)
	}
	if len(seen) != 2 || seen[0] != "COURSE" || seen[1] != "SECTION" {
		t.Fatalf("price audit targets = %v, want [COURSE SECTION]", seen)
	}

	history, err := repo.GetCoursePriceHistory(ctx, courseID)
	if err != nil || len(history) != 2 {
		t.Fatalf("price history = %d rows (err %v), want 2", len(history), err)
	}
}

func TestInstructorCannotPriceAnotherInstructorsCourse(t *testing.T) {
	repo, courseID, sectionID, _ := setupInstructorPricing(t)
	p, ctx := pool(t)
	other := "10000000-0000-0000-0000-000000000099"
	if _, err := p.Exec(ctx, `INSERT INTO accounts (id, role, status, email, normalized_email, display_name)
		VALUES ($1::uuid, 'INSTRUCTOR', 'ACTIVE', 'other@example.com', 'other@example.com', 'Other')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetCoursePrice(ctx, SetCoursePriceRequest{
		CourseID: courseID, InstructorAccountID: other, ActorDescriptor: other, PriceMinorUnits: 1,
	}); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("foreign SetCoursePrice = %v, want ErrCourseNotFound", err)
	}
	if _, err := repo.SetSectionPrice(ctx, SetSectionPriceRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: other, ActorDescriptor: other, PriceMinorUnits: 1,
	}); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("foreign SetSectionPrice = %v, want ErrCourseNotFound", err)
	}
	var rows int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM course_price_changes`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("price rows after refused foreign changes = %d (err %v), want 0", rows, err)
	}
}

func TestInstructorPricingLeavesOffersAndAdminLifecycleToAdmins(t *testing.T) {
	repo, courseID, _, instID := setupInstructorPricing(t)
	p, ctx := pool(t)
	adminID := "10000000-0000-0000-0000-000000000001"

	offer := int64(20_000)
	if _, err := repo.SetCoursePrice(ctx, SetCoursePriceRequest{
		CourseID: courseID, AdminAccountID: adminID, ActorDescriptor: adminID, PriceMinorUnits: 30_000,
		OfferPriceMinorUnits: &offer, OfferPriceSet: true, Reason: "Launch offer",
	}); err != nil {
		t.Fatalf("Admin SetCoursePrice with offer: %v", err)
	}
	// The Instructor cannot set or clear an offer.
	if _, err := repo.SetCoursePrice(ctx, SetCoursePriceRequest{
		CourseID: courseID, InstructorAccountID: instID, ActorDescriptor: instID, PriceMinorUnits: 30_000, OfferPriceSet: true,
	}); !errors.Is(err, ErrOfferPriceAdminOwned) {
		t.Fatalf("Instructor offer change = %v, want ErrOfferPriceAdminOwned", err)
	}
	// A regular price at or below the Admin's live offer is refused; the offer is kept.
	if _, err := repo.SetCoursePrice(ctx, SetCoursePriceRequest{
		CourseID: courseID, InstructorAccountID: instID, ActorDescriptor: instID, PriceMinorUnits: 20_000,
	}); !errors.Is(err, ErrInvalidOfferPrice) {
		t.Fatalf("Instructor price at the offer = %v, want ErrInvalidOfferPrice", err)
	}
	change, err := repo.SetCoursePrice(ctx, SetCoursePriceRequest{
		CourseID: courseID, InstructorAccountID: instID, ActorDescriptor: instID, PriceMinorUnits: 35_000,
	})
	if err != nil || change.OfferPriceMinorUnits == nil || *change.OfferPriceMinorUnits != offer {
		t.Fatalf("Instructor price above the offer = %+v (err %v), want the Admin offer kept", change, err)
	}

	// Both actors at once is a programming error, not a choice.
	if _, err := repo.SetCoursePrice(ctx, SetCoursePriceRequest{
		CourseID: courseID, AdminAccountID: adminID, InstructorAccountID: instID, PriceMinorUnits: 1, Reason: "x",
	}); err == nil {
		t.Fatal("price change with both actors succeeded")
	}

	// An archived Course is not repriced by its Instructor.
	if _, err := p.Exec(ctx, `UPDATE courses SET lifecycle = 'ARCHIVED' WHERE id = $1::uuid`, courseID); err != nil {
		t.Fatal(err)
	}
	var conflict *LifecycleConflictError
	if _, err := repo.SetCoursePrice(ctx, SetCoursePriceRequest{
		CourseID: courseID, InstructorAccountID: instID, ActorDescriptor: instID, PriceMinorUnits: 40_000,
	}); !errors.As(err, &conflict) {
		t.Fatalf("Instructor price on archived course = %v, want lifecycle conflict", err)
	}

	// A suspended Instructor account cannot price.
	if _, err := p.Exec(ctx, `UPDATE courses SET lifecycle = 'DRAFT' WHERE id = $1::uuid`, courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, instID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetCoursePrice(ctx, SetCoursePriceRequest{
		CourseID: courseID, InstructorAccountID: instID, ActorDescriptor: instID, PriceMinorUnits: 40_000,
	}); err == nil {
		t.Fatal("suspended Instructor changed a price")
	}
}
