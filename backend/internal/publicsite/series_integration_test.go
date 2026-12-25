//go:build integration

package publicsite

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func sequence(from, to int) []int {
	list := []int{}
	for step := 1; ; {
		if from > to {
			step = -1
		}
		list = append(list, from)
		if from == to {
			return list
		}
		from += step
	}
}

// FR-007: the listed series, their filters, their order and their pages.
func TestSeriesList(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	s.category("حديث", 2)
	older := s.series("ب الثانية", "فقه", "completed", "2026-01-01")
	newer := s.series("أ الأولى", "حديث", "ongoing", "2026-01-01")
	same := s.series("ت الثالثة", "فقه", "ongoing", "2026-02-01")
	s.series("بلا دروس", "فقه", "ongoing", "2026-03-01")
	s.lessons(older, 1, 1, "2026-05-01")
	s.lessons(newer, 1, 2, "2026-06-01")
	s.lessons(same, 1, 1, "2026-05-01")
	// A draft of the first series is newer and longer than all others.
	s.exec(`INSERT INTO items (series_id, number, title, recorded_at, duration_sec) VALUES ($1::uuid, 2, 'مسودة', '2026-12-01', 9000)`, older)

	list := func(query SeriesQuery) List[SeriesCard] {
		t.Helper()
		if query.Page == 0 {
			query.Page = 1
		}
		got, err := s.store.ListSeries(s.ctx, query)
		s.must(err)
		return got
	}
	for name, test := range map[string]struct {
		query SeriesQuery
		want  []string
	}{
		"latest lesson first, then latest published": {SeriesQuery{}, []string{"أ الأولى", "ت الثالثة", "ب الثانية"}},
		"an unknown sort is the default":             {SeriesQuery{Sort: "x"}, []string{"أ الأولى", "ت الثالثة", "ب الثانية"}},
		"by title":                                   {SeriesQuery{Sort: "title"}, []string{"أ الأولى", "ب الثانية", "ت الثالثة"}},
		"one علم":                                    {SeriesQuery{Category: "فقه"}, []string{"ت الثالثة", "ب الثانية"}},
		"a status":                                   {SeriesQuery{Status: "completed"}, []string{"ب الثانية"}},
		"both filters":                               {SeriesQuery{Category: "حديث", Status: "completed"}, []string{}},
		"an unknown علم":                             {SeriesQuery{Category: "لا يوجد"}, []string{}},
		"an unknown status":                          {SeriesQuery{Status: "draft"}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			got := list(test.query)
			if !reflect.DeepEqual(titles(got.Data), test.want) || got.Total != len(test.want) {
				t.Errorf("got %v of %d, want %v", titles(got.Data), got.Total, test.want)
			}
		})
	}

	card := list(SeriesQuery{Status: "completed"}).Data[0]
	if card.LessonCount != 1 || card.TotalDurationSec == nil || *card.TotalDurationSec != 60 || *card.LastLessonOn != "2026-05-01" {
		t.Errorf("the draft lesson is counted: %+v", card)
	}
	for _, page := range []int{0, -1, 2} {
		if _, err := s.store.ListSeries(s.ctx, SeriesQuery{Page: page}); !errors.Is(err, ErrNotFound) {
			t.Errorf("page %d: %v, want ErrNotFound", page, err)
		}
	}
}

// FR-008, BR-C9: 120 lessons in pages of 50, in both orders, with gaps.
func TestLessonPages(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	long := s.series("طويلة", "فقه", "ongoing", "2026-01-01")
	s.lessons(long, 0, 119, "2026-01-01")

	pages := map[string]struct {
		query LessonsQuery
		page  int
		want  []int
	}{
		"the first page starts at lesson 0": {LessonsQuery{Page: 1}, 1, sequence(0, 49)},
		"the last page":                     {LessonsQuery{Page: 3}, 3, sequence(100, 119)},
		"newest first":                      {LessonsQuery{Order: "newest", Page: 1}, 1, sequence(119, 70)},
		"newest first, the last page":       {LessonsQuery{Order: "newest", Page: 3}, 3, sequence(19, 0)},
		"an unknown order is by number":     {LessonsQuery{Order: "x", Page: 2}, 2, sequence(50, 99)},
		"around the last of a page":         {LessonsQuery{Around: pointer(49)}, 1, sequence(0, 49)},
		"around the first of a page":        {LessonsQuery{Around: pointer(50)}, 2, sequence(50, 99)},
		"around, newest first":              {LessonsQuery{Order: "newest", Around: pointer(69)}, 2, sequence(69, 20)},
	}
	for name, test := range pages {
		t.Run(name, func(t *testing.T) {
			got, err := s.store.Lessons(s.ctx, "طويلة", test.query)
			if err != nil {
				t.Fatal(err)
			}
			if got.Page != test.page || got.Total != 120 || got.PageSize != 50 || !reflect.DeepEqual(numbers(got.Data), test.want) {
				t.Errorf("page %d of %d = %v\nwant page %d = %v", got.Page, got.Total, numbers(got.Data), test.page, test.want)
			}
		})
	}
	for name, query := range map[string]LessonsQuery{
		"page 0": {}, "a page past the end": {Page: 4}, "around no lesson": {Around: pointer(500)},
	} {
		if _, err := s.store.Lessons(s.ctx, "طويلة", query); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v, want ErrNotFound", name, err)
		}
	}

	// Hidden and deleted lessons leave a gap: they are not counted, not listed
	// and not beside another lesson.
	s.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE series_id = $1::uuid AND number IN (1, 119)`, long)
	s.exec(`UPDATE items SET deleted_at = now(), deleted_by = $2::uuid WHERE series_id = $1::uuid AND number = 2`, long, s.account)
	first, err := s.store.Lessons(s.ctx, "طويلة", LessonsQuery{Page: 1})
	s.must(err)
	if first.Total != 117 || !reflect.DeepEqual(numbers(first.Data)[:3], []int{0, 3, 4}) || len(first.Data) != 50 {
		t.Errorf("after hiding: %d lessons, %v", first.Total, numbers(first.Data))
	}
	index, err := s.store.Index(s.ctx, "طويلة")
	s.must(err)
	if len(index) != 117 || index[1].Number != 3 || index[1].ID != first.Data[1].ID {
		t.Errorf("the index has %d lessons, the second is %+v", len(index), index[1])
	}
	for number, beside := range map[int][2]*int{0: {nil, pointer(3)}, 3: {pointer(0), pointer(4)}, 118: {pointer(117), nil}} {
		lesson, err := s.store.Lesson(s.ctx, "طويلة", number)
		s.must(err)
		for i, neighbour := range []*LessonRow{lesson.Previous, lesson.Next} {
			if (neighbour == nil) != (beside[i] == nil) || (neighbour != nil && neighbour.Number != *beside[i]) {
				t.Errorf("beside lesson %d: %+v and %+v", number, lesson.Previous, lesson.Next)
			}
		}
	}
	if _, err := s.store.Lesson(s.ctx, "طويلة", 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("a hidden lesson: %v, want ErrNotFound", err)
	}
}

func pointer[T any](value T) *T { return &value }

// Q13: the hours are never a wrong number.
func TestSeriesHoursNeedEveryDuration(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	id := s.series("شرح", "فقه", "ongoing", "2026-01-01")
	s.lessons(id, 1, 3, "2026-01-01")
	hours := func() *int64 {
		t.Helper()
		header, err := s.store.Series(s.ctx, "شرح")
		s.must(err)
		return header.TotalDurationSec
	}
	if total := hours(); total == nil || *total != 180 {
		t.Errorf("total = %v, want 180", total)
	}
	s.exec(`UPDATE items SET duration_sec = NULL WHERE number = 2`)
	if total := hours(); total != nil {
		t.Errorf("total = %d while a lesson has no duration, want null", *total)
	}
	s.exec(`UPDATE items SET state = 'draft' WHERE number = 2`)
	if total := hours(); total == nil || *total != 120 {
		t.Errorf("total = %v once that lesson is not public, want 120", total)
	}
}

// A series without public lessons is not listed, but its address opens.
func TestSeriesWithoutLessons(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	s.series("جديدة", "فقه", "ongoing", "2026-01-01")
	header, err := s.store.Series(s.ctx, "جديدة")
	s.must(err)
	if header.LessonCount != 0 || header.TotalDurationSec != nil || header.LastLessonOn != nil || header.FirstNumber != nil {
		t.Errorf("an empty series has numbers: %+v", header)
	}
	lessons, err := s.store.Lessons(s.ctx, "جديدة", LessonsQuery{Page: 1})
	s.must(err)
	if lessons.Data == nil || len(lessons.Data) != 0 {
		t.Errorf("lessons = %#v, want an empty list", lessons.Data)
	}
	index, err := s.store.Index(s.ctx, "جديدة")
	s.must(err)
	if written, _ := json.Marshal(index); string(written) != "[]" {
		t.Errorf("index = %s, want []", written)
	}
}

// FR-009, FR-023, FR-033: the files of a series and of a lesson, and what is
// left out when there is none.
func TestSeriesAndLessonFiles(t *testing.T) {
	s := newSite(t)
	s.category("حديث", 1)
	id := s.series("الأربعون", "حديث", "completed", "2026-01-01")
	s.lessons(id, 1, 2, "2026-03-12")
	matn, matnURL := s.file("DOCUMENT", "application/pdf", "pdf", 1_258_291)
	cover, coverURL := s.file("IMAGE", "image/jpeg", "jpg", 600*1024)
	audio, audioURL := s.file("AUDIO", "audio/mpeg", "mp3", 40_000_000)
	first, firstURL := s.file("DOCUMENT", "application/pdf", "pdf", 1000)
	second, _ := s.file("DOCUMENT", "application/pdf", "pdf", 2000)
	s.exec(`UPDATE series SET description = 'وصف', award_type = 'ijazah', matn_asset_id = $2::uuid, cover_asset_id = $3::uuid WHERE id = $1::uuid`, id, matn, cover)
	s.exec(`UPDATE items SET audio_asset_id = $1::uuid, video_source = 'none', youtube_video_id = NULL WHERE number = 1`, audio)
	s.exec(`INSERT INTO item_attachments (item_id, asset_id, title, sort_order)
		SELECT id, f.asset::uuid, f.title, f.position FROM items, (VALUES ($1, 'الثاني', 2), ($2, 'الأول', 1)) f(asset, title, position) WHERE number = 1`, second, first)

	header, err := s.store.Series(s.ctx, "الأربعون")
	s.must(err)
	if want := (File{URL: matnURL, ContentType: "application/pdf", SizeBytes: 1_258_291}); header.Matn == nil || *header.Matn != want {
		t.Errorf("matn = %+v, want %+v", header.Matn, want)
	}
	if header.Description != "وصف" || header.AwardType != "ijazah" || header.Category != (Term{"حديث", "حديث"}) || *header.FirstNumber != 1 {
		t.Errorf("header = %+v", header)
	}
	if header.ShareImageURL == nil || *header.ShareImageURL != coverURL {
		t.Errorf("a cover of 600 KB is not the share picture: %v", header.ShareImageURL)
	}

	lesson, err := s.store.Lesson(s.ctx, "الأربعون", 1)
	s.must(err)
	if lesson.Audio == nil || lesson.Audio.URL != audioURL || lesson.Video != nil || lesson.RecordedAt != "2026-03-12" {
		t.Errorf("an audio lesson = %+v", lesson.Item)
	}
	if len(lesson.Attachments) != 2 || lesson.Attachments[0].Title != "الأول" || lesson.Attachments[0].URL != firstURL {
		t.Errorf("attachments = %+v", lesson.Attachments)
	}
	if lesson.ShareImageURL == nil || *lesson.ShareImageURL != coverURL || lesson.Series.Title != "الأربعون" {
		t.Errorf("the lesson does not share its series' cover: %+v", lesson)
	}
	if lesson.Next == nil || !lesson.Next.HasVideo || lesson.Next.HasAudio {
		t.Errorf("next = %+v, want a video lesson without audio", lesson.Next)
	}
	next, err := s.store.Lesson(s.ctx, "الأربعون", 2)
	s.must(err)
	if next.Video == nil || *next.Video != (Video{"youtube", "abcdefghijk"}) || next.Audio != nil || next.Attachments == nil || len(next.Attachments) != 0 {
		t.Errorf("a video lesson = %+v", next.Item)
	}
	if next.Previous == nil || next.Previous.HasVideo || !next.Previous.HasAudio {
		t.Errorf("previous = %+v, want an audio lesson", next.Previous)
	}

	// WhatsApp drops a large picture, so the site's own is used instead.
	large, _ := s.file("IMAGE", "image/jpeg", "jpg", 600*1024+1)
	s.exec(`UPDATE series SET cover_asset_id = $2::uuid WHERE id = $1::uuid`, id, large)
	header, err = s.store.Series(s.ctx, "الأربعون")
	s.must(err)
	if header.ShareImageURL != nil {
		t.Errorf("a cover over 600 KB is shared: %s", *header.ShareImageURL)
	}
	// A film of ours is not offered before the page has a player for it.
	s.exec(`UPDATE items SET video_source = 'r2', youtube_video_id = NULL, video_asset_id = $1::uuid WHERE number = 2`, s.film())
	next, err = s.store.Lesson(s.ctx, "الأربعون", 2)
	s.must(err)
	if next.Video != nil {
		t.Errorf("an R2 video is offered: %+v", next.Video)
	}
}
