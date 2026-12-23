//go:build integration

package publicsite

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// SC-007: with 600 lessons and 200 standalone items every page is ready within
// 300 ms on the server. A page makes at most three of these reads.
const readLimit = 100 * time.Millisecond

func TestEveryPublicReadIsFast(t *testing.T) {
	s := newSite(t)
	s.category("عقيدة", 1)
	s.category("فقه", 2)
	long := s.series("شرح كتاب طويل", "فقه", "ongoing", "2026-01-01")
	s.lessons(long, 1, 500, "2024-01-01")
	for n := range 10 {
		s.lessons(s.series(fmt.Sprintf("شرح كتاب التوحيد %d", n), "عقيدة", "completed", "2026-01-01"), 1, 10, "2025-06-01")
	}
	s.exec(`INSERT INTO item_types (name, slug) VALUES ('خطبة الاختبار', 'test-sermon')`)
	for n := range 200 {
		s.lecture(fmt.Sprintf("خطبة الصلاة %d", n), "test-sermon", "عقيدة", "2026-01-01")
	}
	audio, _ := s.file("AUDIO", "audio/mpeg", "mp3", 4000)
	s.exec(`UPDATE items SET audio_asset_id = $1::uuid WHERE series_id = $2::uuid AND number = 300`, audio, long)
	s.exec(`UPDATE items SET description = repeat('شرح باب من أبواب الكتاب مع ذكر الأدلة والمسائل. ', 20)`)
	s.exec(`ANALYZE`)
	var records, remembered string
	s.scan(&records, `SELECT count(series_id) || ' ' || count(*) FILTER (WHERE series_id IS NULL) FROM items`)
	if records != "600 200" {
		t.Fatalf("the test has %q lessons and items, want 600 and 200", records)
	}
	s.scan(&remembered, `SELECT id::text FROM items WHERE audio_asset_id IS NOT NULL`)

	number := 300
	for name, read := range map[string]func() error{
		"home":       func() error { _, err := s.store.Home(s.ctx); return err },
		"categories": func() error { _, err := s.store.Categories(s.ctx); return err },
		"a category": func() error { _, err := s.store.Category(s.ctx, "عقيدة"); return err },
		"lectures":   func() error { _, err := s.store.ListLectures(s.ctx, LecturesQuery{Page: 4}); return err },
		"a lecture":  func() error { _, err := s.store.Lecture(s.ctx, "خطبة-الصلاة-7"); return err },
		"series":     func() error { _, err := s.store.ListSeries(s.ctx, SeriesQuery{Page: 1}); return err },
		"a series":   func() error { _, err := s.store.Series(s.ctx, "شرح-كتاب-طويل"); return err },
		"its last page": func() error {
			_, err := s.store.Lessons(s.ctx, "شرح-كتاب-طويل", LessonsQuery{Page: 10})
			return err
		},
		"around a lesson": func() error {
			_, err := s.store.Lessons(s.ctx, "شرح-كتاب-طويل", LessonsQuery{Around: &number})
			return err
		},
		"its index":    func() error { _, err := s.store.Index(s.ctx, "شرح-كتاب-طويل"); return err },
		"a lesson":     func() error { _, err := s.store.Lesson(s.ctx, "شرح-كتاب-طويل", number); return err },
		"playback":     func() error { _, err := s.store.Playback(s.ctx, remembered); return err },
		"search, many": func() error { _, err := s.store.Search(s.ctx, "شرح باب"); return err },
		"search, none": func() error { _, err := s.store.Search(s.ctx, "زلزال"); return err },
		"the site map": func() error { _, err := s.store.Sitemap(s.ctx); return err },
	} {
		// The middle of five, so that one pause of a busy test machine decides nothing.
		times := make([]time.Duration, 5)
		for run := range times {
			start := time.Now()
			if err := read(); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			times[run] = time.Since(start)
		}
		slices.Sort(times)
		t.Logf("%-16s %v", name, times[2].Round(100*time.Microsecond))
		if times[2] > readLimit {
			t.Errorf("%s takes %v, want at most %v", name, times[2], readLimit)
		}
	}
}
