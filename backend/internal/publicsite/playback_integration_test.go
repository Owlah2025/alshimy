//go:build integration

package publicsite

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

// FR-005: a remembered lesson is found while it is public, under the title and on
// the page it has now. One that has no sound for now is not taken for a hidden one.
func TestPlaybackOfARememberedLesson(t *testing.T) {
	s := newSite(t)
	s.category("عقيدة", 1)
	series := s.series("شرح كتاب التوحيد", "عقيدة", "ongoing", "2026-01-01")
	s.lessons(series, 1, 2, "2026-01-01")
	audio, url := s.file("AUDIO", "audio/mpeg", "mp3", 4000)
	s.exec(`UPDATE items SET audio_asset_id = $1::uuid WHERE number = 1`, audio)
	s.exec(`INSERT INTO item_types (name, slug) VALUES ('خطبة الاختبار', 'test-sermon')`)
	s.exec(`INSERT INTO items (item_type_id, category_id, title, slug, recorded_at, audio_asset_id, state, published_at)
		SELECT t.id, c.id, 'فضل العشر', 'فضل-العشر', '2026-01-01', $1::uuid, 'published', now() FROM item_types t, categories c WHERE t.slug = 'test-sermon'`, audio)
	id := func(where string) string {
		var id string
		s.scan(&id, `SELECT id::text FROM items WHERE `+where)
		return id
	}
	lesson, silent, sermon := id(`number = 1`), id(`number = 2`), id(`series_id IS NULL`)

	minute, one := 60, 1
	seriesSlug, sermonSlug := "شرح-كتاب-التوحيد", "فضل-العشر"
	two := 2
	file := &File{URL: url, ContentType: "audio/mpeg", SizeBytes: 4000}
	for _, want := range []Playback{
		{ID: lesson, SeriesID: &series, Title: "درس 1", Subtitle: "شرح كتاب التوحيد", Page: Page{SeriesSlug: &seriesSlug, Number: &one}, Audio: file, DurationSec: &minute},
		{ID: silent, SeriesID: &series, Title: "درس 2", Subtitle: "شرح كتاب التوحيد", Page: Page{SeriesSlug: &seriesSlug, Number: &two}, DurationSec: &minute},
		{ID: sermon, Title: "فضل العشر", Subtitle: "خطبة الاختبار", Page: Page{Slug: &sermonSlug}, Audio: file},
	} {
		got, err := s.store.Playback(s.ctx, want.ID)
		s.must(err)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("playback = %+v\nwant %+v", got, want)
		}
	}

	s.exec(`UPDATE series SET state = 'hidden', hidden_reason = 'manual'`)
	for name, id := range map[string]string{"in a hidden series": lesson, "in a hidden series, without a sound": silent, "unknown": uuid.NewString(), "not an id": "1", "empty": ""} {
		if got, err := s.store.Playback(s.ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("a lesson %s answers %+v, %v", name, got, err)
		}
	}
}
