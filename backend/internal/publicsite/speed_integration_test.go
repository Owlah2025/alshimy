//go:build integration

package publicsite

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
)

// SC-007 of spec 003 and SC-011 of 006: with 600 lessons, 200 standalone items and
// 5,000 published answers every page is ready within 300 ms on the server. A page
// makes at most three of these reads. Two of them read every answer there is, and
// each is the only one that its page waits for.
const (
	pageLimit = 300 * time.Millisecond
	readLimit = pageLimit / 3
)

var alone = map[string]bool{"many answers": true, "similar questions": true}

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
	// More answers than some years bring (spec 006).
	number := s.answer("سؤال عن باب من أبواب الصلاة", "فقه", "2026-01-01")
	s.exec(`SET session_replication_role = replica;
		INSERT INTO questions (request_id, code, track_hash, email, body, category_id, channel, status, finished_at, public_title, public_body, public_number, published_at, published_by)
		SELECT gen_random_uuid(), 'Q-' || translate(lpad(to_hex(n), 5, 'Z'), '01abcdef', 'GHABCDEF'), sha256(n::text::bytea), 'asker@example.test', q.body, q.category_id,
			'email', 'answered', q.finished_at, 'سؤال عن مسألة رقم ' || n, repeat('كلام عن شرح باب من أبواب الفقه. ', 10), nextval('question_public_numbers'), q.published_at, q.published_by
		  FROM questions q, generate_series(100, 5098) n;
		INSERT INTO answers (question_id, body, visibility, drafted_by, sent_by, sent_at)
		SELECT id, repeat('[نص رد الشيخ] شرح باب من أبواب الكتاب مع ذكر المسائل. ', 20), 'publishable', id, id, now() FROM questions WHERE public_number > 1;
		SET session_replication_role = DEFAULT`)
	s.exec(`ANALYZE`)
	var records, remembered string
	s.scan(&records, `SELECT count(series_id) || ' ' || count(*) FILTER (WHERE series_id IS NULL) FROM items`)
	if records != "600 200" {
		t.Fatalf("the test has %q lessons and items, want 600 and 200", records)
	}
	s.scan(&remembered, `SELECT id::text FROM items WHERE audio_asset_id IS NOT NULL`)
	var answers int
	s.scan(&answers, `SELECT count(*) FROM public_questions`)
	if answers != 5000 {
		t.Fatalf("the test has %d published answers, want 5000", answers)
	}
	links, err := questions.NewLinks(config.NewSecret(strings.Repeat("ab", 32)))
	s.must(err)
	// Looking for a title needs no recording.
	asked, err := questions.NewService(s.pool, links, struct{ questions.Storage }{})
	s.must(err)

	lesson := 300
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
			_, err := s.store.Lessons(s.ctx, "شرح-كتاب-طويل", LessonsQuery{Around: &lesson})
			return err
		},
		"its index":    func() error { _, err := s.store.Index(s.ctx, "شرح-كتاب-طويل"); return err },
		"a lesson":     func() error { _, err := s.store.Lesson(s.ctx, "شرح-كتاب-طويل", lesson); return err },
		"playback":     func() error { _, err := s.store.Playback(s.ctx, remembered); return err },
		"search, many": func() error { _, err := s.store.Search(s.ctx, "شرح باب"); return err },
		"search, none": func() error { _, err := s.store.Search(s.ctx, "زلزال"); return err },
		"the site map": func() error { _, err := s.store.Sitemap(s.ctx); return err },
		"answers":      func() error { _, err := s.store.ListQuestions(s.ctx, "فقه", 7); return err },
		"an answer":    func() error { _, err := s.store.Question(s.ctx, number); return err },
		"many answers": func() error { _, err := s.store.FindQuestions(s.ctx, "شرح باب", "فقه"); return err },
		"their map":    func() error { _, err := s.store.QuestionAddresses(s.ctx); return err },
		"similar questions": func() error {
			_, err := asked.Similar(s.ctx, "عندي سؤال عن مسألة في باب من أبواب الصلاة لو السفر قصير")
			return err
		},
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
		limit := readLimit
		if alone[name] {
			limit = pageLimit
		}
		t.Logf("%-17s %v", name, times[2].Round(100*time.Microsecond))
		if times[2] > limit {
			t.Errorf("%s takes %v, want at most %v", name, times[2], limit)
		}
	}
}
