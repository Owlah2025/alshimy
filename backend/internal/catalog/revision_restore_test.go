package catalog

import "testing"

func restoreLessonFixture(id, title string, video string) Lesson {
	v := video
	return Lesson{LessonIdentityID: id, TitleAr: title, TitleEn: title, VideoAssetVersionID: &v}
}

func restoreRevisionFixture(id string, sections ...Section) *CourseRevision {
	return &CourseRevision{ID: id, RevisionNumber: 1, TitleAr: id, TitleEn: id, Sections: sections}
}

func restoreSectionFixture(id string, lessons ...Lesson) Section {
	return Section{SectionIdentityID: id, TitleAr: id, TitleEn: id, Lessons: lessons}
}

type plannedLesson struct{ section, lesson, title, video string }

func flattenPlan(plan []restoreSection) []plannedLesson {
	var out []plannedLesson
	for _, section := range plan {
		for _, lesson := range section.lessons {
			out = append(out, plannedLesson{section.identityID, lesson.identityID, lesson.titleEn, *lesson.video})
		}
	}
	return out
}

// The source decides structure; FULL_CONTENT takes its content too; every
// published Lesson the source lacks is kept, in its live Section.
func TestRestorePlanKeepsEveryPublishedLesson(t *testing.T) {
	source := restoreRevisionFixture("source",
		restoreSectionFixture("S1", restoreLessonFixture("L2", "old L2", "v2-old"), restoreLessonFixture("L1", "old L1", "v1-old")),
		restoreSectionFixture("S2", restoreLessonFixture("L3", "old L3", "v3-old")),
	)
	live := restoreRevisionFixture("live",
		restoreSectionFixture("S1", restoreLessonFixture("L1", "L1", "v1"), restoreLessonFixture("L2", "L2", "v2")),
		restoreSectionFixture("S3", restoreLessonFixture("L3", "L3", "v3"), restoreLessonFixture("L4", "L4", "v4"), restoreLessonFixture("L5", "L5", "v5")),
	)
	draft := restoreRevisionFixture("draft",
		restoreSectionFixture("S1", restoreLessonFixture("L1", "new L1", "v1-new"), restoreLessonFixture("L2", "L2", "v2")),
		restoreSectionFixture("S3", restoreLessonFixture("L3", "L3", "v3"), restoreLessonFixture("L4", "draft L4", "v4-new"), restoreLessonFixture("L5", "L5", "v5")),
	)

	full := restorePlan(source, draft, live, RestoreFullContent)
	want := []plannedLesson{
		{"S1", "L2", "old L2", "v2-old"}, {"S1", "L1", "old L1", "v1-old"},
		{"S2", "L3", "old L3", "v3-old"},
		{"S3", "L4", "draft L4", "v4-new"}, {"S3", "L5", "L5", "v5"},
	}
	if got := flattenPlan(full); !equalPlanned(got, want) {
		t.Fatalf("full plan = %+v, want %+v", got, want)
	}
	summary := summarizeRestore(full, source, draft, live, RestoreFullContent)
	if summary.Sections != 3 || summary.Lessons != 5 || summary.KeptLessons != 2 || summary.MovedLessons != 1 || !summary.ReplacesDraftChanges {
		t.Fatalf("full summary = %+v", summary)
	}

	structure := restorePlan(source, draft, live, RestoreStructureOnly)
	want = []plannedLesson{
		{"S1", "L2", "old L2", "v2"}, {"S1", "L1", "old L1", "v1-new"},
		{"S2", "L3", "old L3", "v3"},
		{"S3", "L4", "draft L4", "v4-new"}, {"S3", "L5", "L5", "v5"},
	}
	if got := flattenPlan(structure); !equalPlanned(got, want) {
		t.Fatalf("structure plan = %+v, want %+v", got, want)
	}
	if summary := summarizeRestore(structure, source, live, live, RestoreStructureOnly); summary.ReplacesDraftChanges {
		t.Fatal("a draft equal to the live revision reported unpublished changes")
	}
}

func equalPlanned(got, want []plannedLesson) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}
