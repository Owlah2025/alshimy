//go:build integration

package publicsite

import (
	"reflect"
	"testing"
)

// FR-007, FR-012: a علم counts what a visitor can open, and is left out while
// there is nothing.
func TestCategoriesCountPublicContent(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 2)
	s.category("عقيدة", 1)
	s.category("فارغ", 0)
	s.category("بلا-دروس", 0)
	s.category("مسودة", 0)
	s.lessons(s.series("أ", "فقه", "ongoing", "2026-01-01"), 1, 3, "2026-01-01")
	s.lessons(s.series("ب", "فقه", "completed", "2026-01-01"), 1, 1, "2026-01-01")
	s.lessons(s.series("ت", "عقيدة", "ongoing", "2026-01-01"), 1, 1, "2026-01-01")
	s.series("ث", "بلا-دروس", "ongoing", "2026-01-01")
	s.exec(`INSERT INTO item_types (name, slug) VALUES ('درس عام', 'general')`)
	for state, category := range map[string]string{"published": "فقه", "draft": "مسودة"} {
		s.exec(`INSERT INTO items (item_type_id, category_id, title, slug, recorded_at, video_source, youtube_video_id, state, published_at)
			SELECT t.id, c.id, $1, $1, '2026-01-01', 'youtube', 'abcdefghijk', $1, CASE WHEN $1 = 'published' THEN now() END
			  FROM item_types t, categories c WHERE t.slug = 'general' AND c.slug = $2`, state, category)
	}

	got, err := s.store.Categories(s.ctx)
	s.must(err)
	want := []CategoryCount{{Term{"عقيدة", "عقيدة"}, 1, 0}, {Term{"فقه", "فقه"}, 2, 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("categories = %+v\nwant %+v", got, want)
	}
}
