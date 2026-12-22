//go:build integration

package publicsite

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func found(search Search) (series, lessons []string) {
	series, lessons = []string{}, []string{}
	for _, one := range search.Series.Data {
		series = append(series, one.Title)
	}
	for _, one := range search.Lessons.Data {
		lessons = append(lessons, one.Title)
	}
	return series, lessons
}

// describe gives a record its description, by its title.
func (s *site) describe(table, title, description string) {
	s.Helper()
	s.exec(`UPDATE `+table+` SET description = $2 WHERE title = $1`, title, description)
}

// lesson stores one published lesson with a title of its own.
func (s *site) lesson(seriesID string, number int, title, day string) {
	s.Helper()
	s.exec(`INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, published_at)
		VALUES ($1::uuid, $2, $3, $4, 'youtube', 'abcdefghijk', 'published', now())`, seriesID, number, title, day)
}

// US6 1, FR-025, SC-005: every spelling of a text finds the same record.
func TestSearchForgivesSpelling(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	series := s.series("شرح متن أبي شجاع", "فقه", "ongoing", "2026-01-01")
	for number, title := range []string{
		"باب صفة الصَّلاة", "آداب الأكل", "الهدى والضلال", "إسلام عمر", "الدرس ٢٥ من ABC", "أحكام القرآن", "ٱلرَّحْمَـٰن", "الله أكبر",
	} {
		s.lesson(series, number+1, title, "2026-01-01")
	}
	for title, spellings := range map[string][]string{
		"باب صفة الصَّلاة": {"الصلاه", "صلاة", "الصَّلاة", "صفه الصلاة", "الصـــلاة", "  صلاه   باب ", "صِفَةُ", "الصّلاة، صفة!"},
		"آداب الأكل":       {"اداب", "أداب الاكل", "آداب الأكل", "الآكل"},
		"الهدى والضلال":    {"الهدي", "هدى", "الهُدَى", "والضلال"},
		"إسلام عمر":        {"اسلام", "أسلام", "الإسلام", "اسلام عُمَر"},
		"الدرس ٢٥ من ABC":  {"25", "٢٥", "۲۵", "abc", "Abc ٢٥", "الدرس 25"},
		"أحكام القرآن":     {"القران", "قرآن", "احكام القران", "أحكامُ القُرآنِ"},
		"ٱلرَّحْمَـٰن":     {"الرحمن", "رحمن"},
		"الله أكبر":        {"الله", "اللَّه", "اكبر الله"},
	} {
		for _, spelling := range spellings {
			search, err := s.store.Search(s.ctx, spelling)
			s.must(err)
			if _, lessons := found(search); !reflect.DeepEqual(lessons, []string{title}) || search.Lessons.Total != 1 {
				t.Errorf("%q finds %v (%d), want %q", spelling, lessons, search.Lessons.Total, title)
			}
		}
	}
}

// All the words must match, what has them in its title is first, and then the
// newest is.
func TestSearchOrderAndWords(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	series := s.series("المتن", "فقه", "ongoing", "2026-01-01")
	s.lesson(series, 1, "قصر الصلاة", "2026-01-01")
	s.lesson(series, 2, "قصر الصلاة", "2026-03-01")
	s.lesson(series, 3, "السفر", "2026-04-01")
	s.describe("items", "السفر", "وفيه قصر الصلاة للمسافر")
	s.lesson(series, 4, "الصلاة", "2026-05-01")
	s.lecture("خطبة قصر الصلاة", "sermon", "فقه", "2026-02-01")

	search, err := s.store.Search(s.ctx, "قصر الصلاة")
	s.must(err)
	numbers := []int{}
	for _, row := range search.Lessons.Data {
		if row.Kind == "lecture" {
			numbers = append(numbers, 0)
			if row.Type == nil || row.Type.Slug != "sermon" || row.Slug == nil || row.Series != nil {
				t.Errorf("a standalone result is %+v", row)
			}
			continue
		}
		numbers = append(numbers, *row.Number)
		if row.Series == nil || row.Series.Title != "المتن" {
			t.Errorf("a lesson does not say its series: %+v", row)
		}
	}
	// The three titles are equally similar to the words, so the days decide; the
	// newest record of all has them only in its description.
	if want := []int{2, 0, 1, 3}; !reflect.DeepEqual(numbers, want) || search.Lessons.Total != 4 {
		t.Errorf("found %v of %d, want %v", numbers, search.Lessons.Total, want)
	}
	if search.Query != "قصر الصلاة" {
		t.Errorf("the query comes back as %q", search.Query)
	}
}

// US6 2: a series is found by its own words or by its lessons, and says how many
// of them match.
func TestSearchCountsMatchingLessons(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	abiShuja := s.series("شرح متن أبي شجاع", "فقه", "completed", "2026-01-01")
	s.lessons(abiShuja, 1, 3, "2026-01-01")
	for number := 4; number <= 6; number++ {
		s.lesson(abiShuja, number, fmt.Sprintf("كتاب الصلاة (%d)", number), "2026-02-01")
	}
	own := s.series("صفة الصلاة", "فقه", "ongoing", "2026-01-01")
	s.lessons(own, 1, 1, "2025-01-01")
	s.series("الصلاة بلا دروس", "فقه", "ongoing", "2026-01-01")
	s.lessons(s.series("سلسلة أخرى", "فقه", "ongoing", "2026-01-01"), 1, 1, "2026-01-01")

	search, err := s.store.Search(s.ctx, "الصلاه")
	s.must(err)
	series, _ := found(search)
	if want := []string{"صفة الصلاة", "شرح متن أبي شجاع"}; !reflect.DeepEqual(series, want) || search.Series.Total != 2 {
		t.Fatalf("found the series %v (%d), want %v", series, search.Series.Total, want)
	}
	if first, second := search.Series.Data[0], search.Series.Data[1]; first.MatchingLessons != 0 || second.MatchingLessons != 3 || second.LessonCount != 6 {
		t.Errorf("matching lessons: %d and %d of %d, want 0 and 3 of 6", first.MatchingLessons, second.MatchingLessons, second.LessonCount)
	}

	// US6 4: a lesson that becomes a draft is not found and not counted.
	s.exec(`UPDATE items SET state = 'draft', published_at = NULL WHERE title = 'كتاب الصلاة (4)'`)
	search, err = s.store.Search(s.ctx, "الصلاه")
	s.must(err)
	if search.Lessons.Total != 2 || search.Series.Data[1].MatchingLessons != 2 || search.Series.Data[1].LessonCount != 5 {
		t.Errorf("after a draft: %d lessons, and the series says %+v", search.Lessons.Total, search.Series.Data[1])
	}
}

// The groups are cut at 10 and 30, and their totals are not.
func TestSearchTotalsAreOfAllResults(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	for number := 1; number <= seriesResults+2; number++ {
		id := s.series(fmt.Sprintf("سلسلة الفقه %d", number), "فقه", "ongoing", "2026-01-01")
		s.exec(`INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, published_at)
			SELECT $1::uuid, n, 'مجلس ' || n, '2026-01-01', 'youtube', 'abcdefghijk', 'published', now() FROM generate_series(1, 3) n`, id)
	}
	search, err := s.store.Search(s.ctx, "الفقه")
	s.must(err)
	if len(search.Series.Data) != seriesResults || search.Series.Total != seriesResults+2 {
		t.Errorf("%d of %d series", len(search.Series.Data), search.Series.Total)
	}
	search, err = s.store.Search(s.ctx, "مجلس")
	s.must(err)
	if len(search.Lessons.Data) != lessonResults || search.Lessons.Total != 3*(seriesResults+2) {
		t.Errorf("%d of %d lessons", len(search.Lessons.Data), search.Lessons.Total)
	}
}

// What LIKE reads as a pattern only separates words here, so alone it finds
// nothing and not everything. A query of nothing finds nothing, and a long one
// is cut.
func TestSearchTakesAnyText(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	series := s.series("المتن", "فقه", "ongoing", "2026-01-01")
	s.lesson(series, 1, "زكاة 100% من المال", "2026-01-01")
	s.lesson(series, 2, "كتاب الطهارة", "2026-01-01")
	for query, want := range map[string][]string{
		"100%": {"زكاة 100% من المال"}, "زكاة%المال": {"زكاة 100% من المال"},
		"%": {}, "_": {}, `\`: {}, "%%%": {}, `كتاب\`: {"كتاب الطهارة"}, "' OR 1=1 --": {},
		"": {}, "   ": {}, "ك": {}, "ـــ": {}, "؟!": {}, "كت": {"كتاب الطهارة"},
		strings.Repeat("كتاب ", 400): {"كتاب الطهارة"}, strings.Repeat("ص", 5000): {},
	} {
		search, err := s.store.Search(s.ctx, query)
		s.must(err)
		if _, lessons := found(search); !reflect.DeepEqual(lessons, want) || search.Lessons.Total != len(want) {
			t.Errorf("%.40q finds %v (%d), want %v", query, lessons, search.Lessons.Total, want)
		}
		if search.Series.Data == nil || search.Lessons.Data == nil {
			t.Errorf("%.40q gives a group without a list", query)
		}
		if letters := len([]rune(search.Query)); letters > maxQueryLetters {
			t.Errorf("%.40q comes back with %d letters", query, letters)
		}
	}
}
