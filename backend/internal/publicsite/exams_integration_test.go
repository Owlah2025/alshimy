//go:build integration

package publicsite

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

// exam stores a published exam of seven questions, two of them essays, with
// changes that are not published yet.
func (s *site) exam(series, publishedAt string) {
	s.Helper()
	var exam, version string
	s.scan(&exam, `INSERT INTO exams (series_id, duration_min, max_attempts, pass_pct, draft, created_by, updated_by)
		VALUES ($1::uuid, 20, 3, 60, '{"questions":[]}', $2::uuid, $2::uuid) RETURNING id::text`, series, s.account)
	s.scan(&version, `INSERT INTO exam_versions (exam_id, number, series_title, content, questions, essays, points, essay_points, created_by)
		VALUES ($1::uuid, 1, 'اسم قديم', '{"questions":[]}', 7, 2, 15, 10, $2::uuid) RETURNING id::text`, exam, s.account)
	s.exec(`UPDATE exams SET published_version_id = $2::uuid, published_at = $3::timestamptz, published_by = $4::uuid WHERE id = $1::uuid`,
		exam, version, publishedAt, s.account)
}

// FR-022, FR-023: numbers and the series, wherever a visitor meets the exam.
func TestAnExamIsNumbersBesideItsSeries(t *testing.T) {
	s := newSite(t)
	s.category("عقيدة", 1)
	finished := s.series("شرح كتاب التوحيد", "عقيدة", "completed", "2026-01-01")
	goesOn := s.series("شرح رياض الصالحين", "عقيدة", "ongoing", "2026-01-01")
	older := s.series("شرح الأصول", "عقيدة", "completed", "2026-01-01")
	without := s.series("شرح العمدة", "عقيدة", "completed", "2026-01-01")
	s.exec(`UPDATE series SET award_type = 'ijazah' WHERE id = $1::uuid`, finished)
	s.lessons(finished, 1, 1, "2026-01-01")
	s.lessons(without, 1, 1, "2026-01-01")
	cover, coverURL := s.file("IMAGE", "image/png", "png", 200_000)
	large, _ := s.file("IMAGE", "image/png", "png", 700_000)
	s.exec(`UPDATE series SET cover_asset_id = $2::uuid WHERE id = $1::uuid`, finished, cover)
	// A shared link cannot show a picture of this size (003).
	s.exec(`UPDATE series SET cover_asset_id = $2::uuid WHERE id = $1::uuid`, older, large)
	s.exam(older, "2026-02-01Z")
	s.exam(finished, "2026-03-01Z")
	s.exam(goesOn, "2026-04-01Z")

	want := Exam{
		Series: ExamSeries{Title: "شرح كتاب التوحيد", Slug: "شرح-كتاب-التوحيد", Image: &coverURL, Award: "ijazah"},
		Open:   true, Questions: 7, Essays: 2, Points: 15, DurationMin: 20, MaxAttempts: 3, PassPct: 60,
	}
	list, err := s.store.Exams(s.ctx)
	s.must(err)
	if len(list) != 2 || !reflect.DeepEqual(list[0], want) || list[1].Series.Slug != "شرح-الأصول" || list[1].Series.Image != nil {
		t.Fatalf("the open ones, the newest first = %+v", list)
	}
	one, err := s.store.Exam(s.ctx, want.Series.Slug)
	if s.must(err); !reflect.DeepEqual(one, want) {
		t.Errorf("the exam = %+v", one)
	}
	series, err := s.store.Series(s.ctx, want.Series.Slug)
	if s.must(err); series.Exam == nil || !reflect.DeepEqual(*series.Exam, want) {
		t.Errorf("the series has %+v", series.Exam)
	}
	lesson, err := s.store.Lesson(s.ctx, want.Series.Slug, 1)
	if s.must(err); lesson.Exam == nil || !reflect.DeepEqual(*lesson.Exam, want) {
		t.Errorf("its lesson has %+v", lesson.Exam)
	}

	waits, err := s.store.Exam(s.ctx, "شرح-رياض-الصالحين")
	if s.must(err); waits.Open || waits.Questions != 7 {
		t.Errorf("while the series goes on = %+v", waits)
	}
	bare, err := s.store.Lesson(s.ctx, "شرح-العمدة", 1)
	if s.must(err); bare.Exam != nil {
		t.Errorf("a series without an exam has %+v", bare.Exam)
	}
	for _, slug := range []string{"شرح-العمدة", "لا-يوجد", ""} {
		if _, err := s.store.Exam(s.ctx, slug); !errors.Is(err, ErrNotFound) {
			t.Errorf("the exam of %q: %v", slug, err)
		}
	}
}

// The state of today decides, on every reading (FR-004, FR-024).
func TestAnExamLeavesWithItsSeries(t *testing.T) {
	s := newSite(t)
	s.category("عقيدة", 1)
	series := s.series("شرح كتاب التوحيد", "عقيدة", "completed", "2026-01-01")
	s.exam(series, "2026-03-01Z")
	s.exec(`UPDATE series SET updated_at = '2026-02-01Z'`)
	const slug = "شرح-كتاب-التوحيد"
	mapped := func() string {
		pages, err := s.store.Sitemap(s.ctx)
		s.must(err)
		said := ""
		for _, page := range pages {
			if page.Exam != nil {
				said += *page.Exam + " " + page.UpdatedAt.UTC().Format(time.DateOnly)
			}
		}
		return said
	}
	for _, step := range []struct {
		change, mapped string
		listed         int
		known          bool
	}{
		{`SELECT 1`, slug + " 2026-03-01", 1, true},
		{`UPDATE series SET updated_at = '2026-05-01Z'`, slug + " 2026-05-01", 1, true},
		{`UPDATE series SET status = 'ongoing'`, "", 0, true},
		{`UPDATE series SET status = 'completed'`, slug + " 2026-05-01", 1, true},
		{`UPDATE series SET state = 'hidden', hidden_reason = 'manual'`, "", 0, false},
		{`UPDATE series SET state = 'published', hidden_reason = NULL`, slug + " 2026-05-01", 1, true},
		{`UPDATE exams SET published_at = NULL, published_by = NULL`, "", 0, false},
	} {
		s.exec(step.change)
		list, err := s.store.Exams(s.ctx)
		s.must(err)
		_, err = s.store.Exam(s.ctx, slug)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if got := mapped(); len(list) != step.listed || (err == nil) != step.known || got != step.mapped {
			t.Errorf("after %s: %d listed, known %v, in the site map %q", step.change, len(list), err == nil, got)
		}
	}
}
