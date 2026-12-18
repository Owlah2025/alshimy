//go:build integration

package catalog

import (
	"context"
	"testing"
)

// A published Course with no draft open is listed with its live revision, so the Instructor's
// course list can name it. It used to carry no revision at all and rendered as "Untitled course".
func TestOwnedListCarriesTheLiveRevisionOfAPublishedCourseWithNoDraft(t *testing.T) {
	repo, _, instID, courseID := setupPricingIntegrationTest(t)
	ctx := context.Background()
	p, _ := pool(t)
	if _, err := p.Exec(ctx, `
		WITH published AS (
			UPDATE course_revisions SET state = 'APPROVED' WHERE course_id = $1::uuid RETURNING id
		)
		UPDATE courses SET live_revision_id = (SELECT id FROM published), lifecycle = 'PUBLISHED'
		WHERE id = $1::uuid`, courseID); err != nil {
		t.Fatalf("publishing the course: %v", err)
	}

	listed, err := repo.ListOwnedCourses(ctx, instID)
	if err != nil {
		t.Fatalf("listing owned courses: %v", err)
	}
	if len(listed) != 1 {
		t.Fatalf("listed %d courses, want 1", len(listed))
	}
	course := listed[0]
	if course.EditableRevision != nil {
		t.Fatalf("editable revision = %+v, want none once the only revision is live", course.EditableRevision)
	}
	if course.LiveRevision == nil || course.LiveRevision.TitleEn != "Pricing Test Course" || course.LiveRevision.TitleAr != "دورة اختبار التسعير" {
		t.Fatalf("live revision = %+v, want the published titles", course.LiveRevision)
	}
	if course.LiveRevisionID == nil || *course.LiveRevisionID != course.LiveRevision.ID {
		t.Fatalf("live revision id %v does not match the listed live revision %s", course.LiveRevisionID, course.LiveRevision.ID)
	}
}
