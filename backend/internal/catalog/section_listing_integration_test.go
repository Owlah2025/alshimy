//go:build integration

package catalog

import (
	"errors"
	"testing"
)

// D-119 item 3: the Course owner lists a priced Section for sale on its own,
// and withdraws it; nobody else can, and an unpriced Section cannot be listed.
func TestInstructorListsPricedSectionForSale(t *testing.T) {
	repo, courseID, sectionID, instID := setupInstructorPricing(t)
	p, ctx := pool(t)

	if _, err := repo.SetSectionListing(ctx, SetSectionListingRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: instID, Listed: true,
	}); !errors.Is(err, ErrSectionPriceRequired) {
		t.Fatalf("listing an unpriced section error = %v, want ErrSectionPriceRequired", err)
	}
	// A free Section is not sellable on its own either.
	if _, err := repo.SetSectionPrice(ctx, SetSectionPriceRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: instID,
		ActorDescriptor: instID, PriceMinorUnits: 0,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetSectionListing(ctx, SetSectionListingRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: instID, Listed: true,
	}); !errors.Is(err, ErrSectionPriceRequired) {
		t.Fatalf("listing a zero-priced section error = %v, want ErrSectionPriceRequired", err)
	}
	if _, err := repo.SetSectionPrice(ctx, SetSectionPriceRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: instID,
		ActorDescriptor: instID, PriceMinorUnits: 8_000,
	}); err != nil {
		t.Fatal(err)
	}

	var otherInstructor string
	if err := p.QueryRow(ctx, `
		INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('other-lister@example.com', 'other-lister@example.com', 'INSTRUCTOR', 'ACTIVE', 'Other', now())
		RETURNING id::text`).Scan(&otherInstructor); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetSectionListing(ctx, SetSectionListingRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: otherInstructor, Listed: true,
	}); !errors.Is(err, ErrCourseNotFound) {
		t.Fatalf("non-owner listing error = %v, want ErrCourseNotFound", err)
	}

	listing, err := repo.SetSectionListing(ctx, SetSectionListingRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: instID, Listed: true,
	})
	if err != nil || !listing.ListedForSale || listing.UpdatedAt == nil {
		t.Fatalf("listing = %+v, %v", listing, err)
	}
	// Repeating the same decision changes and audits nothing.
	if _, err := repo.SetSectionListing(ctx, SetSectionListingRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: instID, Listed: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SetSectionListing(ctx, SetSectionListingRequest{
		CourseID: courseID, SectionIdentityID: sectionID, InstructorAccountID: instID, Listed: false,
	}); err != nil {
		t.Fatal(err)
	}

	rows, err := p.Query(ctx, `
		SELECT actor_role, actor_account_id::text, (metadata->>'listed_for_sale')::boolean FROM audit_events
		 WHERE action = 'COURSE_SECTION_LISTING_CHANGED' AND target_id = $1 ORDER BY occurred_at, id`, sectionID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var listed []bool
	for rows.Next() {
		var role, actor string
		var value bool
		if err := rows.Scan(&role, &actor, &value); err != nil {
			t.Fatal(err)
		}
		if role != "INSTRUCTOR" || actor != instID {
			t.Fatalf("listing audit actor = %s %s", role, actor)
		}
		listed = append(listed, value)
	}
	if len(listed) != 2 || !listed[0] || listed[1] {
		t.Fatalf("listing audits = %v, want [true false]", listed)
	}

	course, err := repo.GetOwnedCourse(ctx, courseID, instID)
	if err != nil {
		t.Fatal(err)
	}
	if section := course.EditableRevision.Sections[0]; section.ListedForSale {
		t.Fatalf("authoring section after withdrawal = %+v", section)
	}
}
