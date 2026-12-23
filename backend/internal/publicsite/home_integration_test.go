//go:build integration

package publicsite

import (
	"reflect"
	"testing"
)

// FR-012, FR-013, BR-L1 state 4.
func TestHome(t *testing.T) {
	s := newSite(t)
	home := func() Home {
		t.Helper()
		home, err := s.store.Home(s.ctx)
		s.must(err)
		return home
	}
	if got := home(); got.Hero != nil || len(got.Ongoing)+len(got.Latest)+len(got.Categories) != 0 || got.Ongoing == nil || got.Latest == nil || got.Categories == nil {
		t.Errorf("an empty site shows %+v", got)
	}

	s.category("فقه", 1)
	s.category("عقيدة", 2)
	s.series("بلا دروس", "عقيدة", "ongoing", "2026-06-01")
	s.lessons(s.series("مكتملة قديمة", "فقه", "completed", "2026-01-01"), 1, 1, "2026-03-01")
	s.lessons(s.series("مكتملة جديدة", "فقه", "completed", "2026-01-01"), 3, 4, "2026-05-01")
	if got := home(); got.Hero == nil || got.Hero.Title != "مكتملة جديدة" || *got.Hero.FirstNumber != 3 || len(got.Ongoing) != 0 {
		t.Errorf("without an ongoing series the hero is %+v, and %d are ongoing", got.Hero, len(got.Ongoing))
	}

	// Five ongoing series: the newest lesson decides, not the day of publication.
	for index, title := range []string{"أ", "ب", "ت", "ث", "ج"} {
		s.lessons(s.series(title, "فقه", "ongoing", "2026-0"+string(rune('9'-index))+"-01"), 1, 1, "2026-02-0"+string(rune('1'+index)))
	}
	s.exec(`INSERT INTO items (item_type_id, category_id, title, slug, recorded_at, duration_sec, video_source, youtube_video_id, state, published_at)
		SELECT t.id, c.id, 'خطبة', 'خطبة-1', '2026-04-01', 90, 'youtube', 'abcdefghijk', 'published', now()
		  FROM item_types t, categories c WHERE t.slug = 'sermon' AND c.slug = 'عقيدة'`)
	got := home()
	if got.Hero == nil || got.Hero.Title != "ج" {
		t.Errorf("the hero is %+v, want the ongoing series with the newest lesson", got.Hero)
	}
	if want := []string{"ج", "ث", "ت", "ب"}; !reflect.DeepEqual(titles(got.Ongoing), want) {
		t.Errorf("ongoing = %v, want %v", titles(got.Ongoing), want)
	}

	var latest []string
	for _, row := range got.Latest {
		latest = append(latest, row.Kind+" "+row.Title+" "+row.RecordedAt)
	}
	if want := []string{"lesson درس 4 2026-05-02", "lesson درس 3 2026-05-01", "lecture خطبة 2026-04-01", "lesson درس 1 2026-03-01", "lesson درس 1 2026-02-05"}; !reflect.DeepEqual(latest, want) {
		t.Errorf("latest = %v\nwant %v", latest, want)
	}
	if lesson := got.Latest[0]; *lesson.Number != 4 || *lesson.Series != (SeriesName{"مكتملة جديدة", "مكتملة-جديدة"}) || lesson.Slug != nil || lesson.Type != nil {
		t.Errorf("a lesson = %+v", lesson)
	}
	if lecture := got.Latest[2]; lecture.Series != nil || lecture.Number != nil || *lecture.Slug != "خطبة-1" || lecture.Type.Slug != "sermon" || lecture.Category.Slug != "عقيدة" {
		t.Errorf("a standalone item = %+v", lecture)
	}
	if want := []CategoryCount{{Term{"فقه", "فقه"}, 7, 0}, {Term{"عقيدة", "عقيدة"}, 0, 1}}; !reflect.DeepEqual(got.Categories, want) {
		t.Errorf("categories = %+v\nwant %+v", got.Categories, want)
	}
}
