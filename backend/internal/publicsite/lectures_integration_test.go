//go:build integration

package publicsite

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

func lectureTitles(rows []LectureRow) []string {
	names := []string{}
	for _, row := range rows {
		names = append(names, row.Title)
	}
	return names
}

// lectureSite has three types and علوم in use, one of each without a public item,
// and a lesson, which is never a lecture.
func lectureSite(t *testing.T) *site {
	s := newSite(t)
	s.category("فقه", 2)
	s.category("رقائق", 1)
	s.category("مسودة", 0)
	s.category("سلاسل-فقط", 3)
	s.exec(`INSERT INTO item_types (name, slug, sort_order) VALUES ('ندوة', 'panel', 0)`)
	s.lecture("قسوة القلب", "admonition", "رقائق", "2025-12-12")
	s.lecture("فضل العشر", "sermon", "فقه", "2025-12-05")
	s.lecture("الصبر", "admonition", "رقائق", "2025-11-20")
	s.lecture("ندوة مسودة", "panel", "مسودة", "2025-12-20")
	s.exec(`UPDATE items SET state = 'draft', published_at = NULL WHERE title = 'ندوة مسودة'`)
	s.lessons(s.series("سلسلة", "سلاسل-فقط", "ongoing", "2026-01-01"), 1, 2, "2026-01-01")
	return s
}

// US5 1, FR-010: by type and by علم, the newest first; a filter is offered only
// when it finds something.
func TestLecturesAreFilteredByTypeAndCategory(t *testing.T) {
	s := lectureSite(t)
	for query, want := range map[LecturesQuery][]string{
		{Page: 1}:                                        {"قسوة القلب", "فضل العشر", "الصبر"},
		{Page: 1, Type: "admonition"}:                    {"قسوة القلب", "الصبر"},
		{Page: 1, Category: "فقه"}:                       {"فضل العشر"},
		{Page: 1, Type: "admonition", Category: "فقه"}:   {},
		{Page: 1, Type: "panel"}:                         {},
		{Page: 1, Category: "مسودة"}:                     {},
		{Page: 1, Type: "sermon' OR 'a' = 'a"}:           {},
		{Page: 1, Type: "admonition", Category: "رقائق"}: {"قسوة القلب", "الصبر"},
	} {
		got, err := s.store.ListLectures(s.ctx, query)
		s.must(err)
		if titles := lectureTitles(got.Data); !reflect.DeepEqual(titles, want) || got.Total != len(want) {
			t.Errorf("%+v lists %v of %d, want %v", query, titles, got.Total, want)
		}
		if types := []Term{{"موعظة", "admonition"}, {"خطبة", "sermon"}}; !reflect.DeepEqual(got.Types, types) {
			t.Errorf("%+v offers the types %v, want %v", query, got.Types, types)
		}
		if categories := []Term{{"رقائق", "رقائق"}, {"فقه", "فقه"}}; !reflect.DeepEqual(got.Categories, categories) {
			t.Errorf("%+v offers the علوم %v, want %v", query, got.Categories, categories)
		}
	}

	first, err := s.store.ListLectures(s.ctx, LecturesQuery{Page: 1, Type: "sermon"})
	s.must(err)
	minute := 60
	want := LectureRow{ID: first.Data[0].ID, Slug: "فضل-العشر", Title: "فضل العشر", RecordedAt: "2025-12-05", DurationSec: &minute,
		HasVideo: true, Type: Term{"خطبة", "sermon"}, Category: Term{"فقه", "فقه"}}
	if !reflect.DeepEqual(first.Data[0], want) {
		t.Errorf("a row is %+v\nwant %+v", first.Data[0], want)
	}
}

func TestLecturesHavePages(t *testing.T) {
	s := newSite(t)
	s.category("رقائق", 1)
	for n := 1; n <= PageSize+1; n++ {
		s.lecture(fmt.Sprintf("موعظة %d", n), "admonition", "رقائق", "2026-01-01")
	}
	seen := map[string]bool{}
	for page, length := range map[int]int{1: PageSize, 2: 1} {
		got, err := s.store.ListLectures(s.ctx, LecturesQuery{Page: page})
		s.must(err)
		if len(got.Data) != length || got.Total != PageSize+1 {
			t.Errorf("page %d has %d of %d rows", page, len(got.Data), got.Total)
		}
		for _, row := range got.Data {
			seen[row.ID] = true
		}
	}
	if len(seen) != PageSize+1 {
		t.Errorf("the two pages show %d different rows", len(seen))
	}
	if _, err := s.store.ListLectures(s.ctx, LecturesQuery{Page: 3}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a page past the end answers %v", err)
	}
}

// US5 2: a standalone item opens by its own address name, and only while public.
func TestLecture(t *testing.T) {
	s := lectureSite(t)
	got, err := s.store.Lecture(s.ctx, "قسوة-القلب")
	s.must(err)
	if got.Title != "قسوة القلب" || got.Slug != "قسوة-القلب" || got.Type != (Term{"موعظة", "admonition"}) || got.Category != (Term{"رقائق", "رقائق"}) ||
		got.Video == nil || got.Audio != nil || got.RecordedAt != "2025-12-12" || len(got.Attachments) != 0 {
		t.Errorf("a lecture is %+v", got)
	}
	s.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE title = 'الصبر'`)
	for _, slug := range []string{"الصبر", "ندوة-مسودة", "لا-يوجد", ""} {
		if got, err := s.store.Lecture(s.ctx, slug); !errors.Is(err, ErrNotFound) {
			t.Errorf("the lecture %q answers %+v, %v", slug, got, err)
		}
	}
}

// US5 3, FR-011: a علم shows its series and its standalone items in two groups,
// and is not found while it has neither.
func TestCategoryHasSeriesAndLectures(t *testing.T) {
	s := lectureSite(t)
	s.lessons(s.series("متن", "فقه", "completed", "2026-01-01"), 1, 1, "2026-01-01")
	s.lessons(s.series("شرح", "فقه", "ongoing", "2026-01-01"), 1, 3, "2026-02-01")
	got, err := s.store.Category(s.ctx, "فقه")
	s.must(err)
	if got.CategoryCount != (CategoryCount{Term{"فقه", "فقه"}, 2, 1}) ||
		!reflect.DeepEqual(titles(got.Series), []string{"شرح", "متن"}) || !reflect.DeepEqual(lectureTitles(got.Lectures), []string{"فضل العشر"}) {
		t.Errorf("the علم is %+v", got)
	}
	alone, err := s.store.Category(s.ctx, "رقائق")
	s.must(err)
	if alone.Series == nil || len(alone.Series) != 0 || len(alone.Lectures) != 2 {
		t.Errorf("a علم without series is %+v", alone)
	}
	for _, slug := range []string{"مسودة", "لا-يوجد", ""} {
		if got, err := s.store.Category(s.ctx, slug); !errors.Is(err, ErrNotFound) {
			t.Errorf("the علم %q answers %+v, %v", slug, got, err)
		}
	}
}
