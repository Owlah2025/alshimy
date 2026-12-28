//go:build integration

package publicsite

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func numbersOf[L any](lines []L, number func(L) int64) []int64 {
	list := []int64{}
	for _, line := range lines {
		list = append(list, number(line))
	}
	return list
}

func lineNumbers(lines []QuestionLine) []int64 {
	return numbersOf(lines, func(line QuestionLine) int64 { return line.Number })
}

func wholeNumbers(questions []Question) []int64 {
	return numbersOf(questions, func(question Question) int64 { return question.Number })
}

// FR-035: the newest first, twenty on a page, all or one علم. The علوم come with
// how many answers they have.
func TestTheListOfAnswers(t *testing.T) {
	s := newSite(t)
	list := func(category string, page int) Questions {
		t.Helper()
		questions, err := s.store.ListQuestions(s.ctx, category, page)
		s.must(err)
		return questions
	}
	if empty := list("", 1); empty.Data == nil || empty.Categories == nil || empty.Total != 0 || len(empty.Data)+len(empty.Categories) != 0 {
		t.Errorf("without an answer the list is %+v", empty)
	}
	s.category("فقه", 2)
	s.category("عقيدة", 1)
	s.category("تفسير", 3)
	first := s.answer("سؤال عن الوضوء", "فقه", "2026-01-01")
	for day := range 19 {
		s.answer(fmt.Sprintf("سؤال عن الصلاة %d", day), "فقه", fmt.Sprintf("2026-02-%02d", day+1))
	}
	bare, newest := s.answer("سؤال بلا علم", "", "2026-03-01"), s.answer("سؤال عن الإيمان", "عقيدة", "2026-04-01")

	got := list("", 1)
	if got.Total != 22 || got.PageSize != 20 || len(got.Data) != 20 || got.Data[0].Number != newest || got.Data[1].Number != bare || got.Data[1].Category != nil {
		t.Errorf("the first page has %d of %d, %v", len(got.Data), got.Total, wholeNumbers(got.Data))
	}
	if want := []QuestionCount{{Term{"عقيدة", "عقيدة"}, 1}, {Term{"فقه", "فقه"}, 20}}; !slices.Equal(got.Categories, want) {
		t.Errorf("the علوم are %+v, want %+v", got.Categories, want)
	}
	if got = list("", 2); len(got.Data) != 2 || got.Data[1].Number != first {
		t.Errorf("the second page has %v", wholeNumbers(got.Data))
	}
	if got = list("عقيدة", 1); got.Total != 1 || !slices.Equal(wholeNumbers(got.Data), []int64{newest}) || len(got.Categories) != 2 {
		t.Errorf("one علم has %v and names %+v", wholeNumbers(got.Data), got.Categories)
	}
	if got = list("لا يوجد", 1); got.Total != 0 || got.Data == nil {
		t.Errorf("an unknown علم has %+v", got.Data)
	}
	for _, page := range []int{0, 3} {
		if _, err := s.store.ListQuestions(s.ctx, "", page); !errors.Is(err, ErrNotFound) {
			t.Errorf("page %d: %v", page, err)
		}
	}
}

// The three parts of an answer, each alone and all together. A lesson is there
// while visitors can see it.
func TestThePartsOfAnAnswer(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	s.exec(`INSERT INTO item_types (name, slug) VALUES ('خطبة الاختبار', 'test-sermon')`)
	s.lecture("خطبة عن الوضوء", "test-sermon", "فقه", "2026-01-01")
	s.lessons(s.series("شرح كتاب الطهارة", "فقه", "ongoing", "2026-01-01"), 3, 3, "2026-01-01")
	number := s.answer("سؤال عن الوضوء", "فقه", "2026-01-01")
	question := func() Question {
		t.Helper()
		page, err := s.store.Question(s.ctx, number)
		s.must(err)
		return page.Question
	}

	if got := question(); got.Title != "سؤال عن الوضوء" || got.Slug != "سؤال-عن-الوضوء" || got.Body != "" || *got.Category != (Term{"فقه", "فقه"}) ||
		*got.Answer.Text != "[نص رد الشيخ]" || got.Answer.Voice != nil || got.Answer.Lesson != nil || !slices.Equal(got.Parts, []string{"text"}) ||
		got.AnsweredAt.UTC().Format(time.DateOnly) != "2026-01-01" {
		t.Errorf("a written answer = %+v", got)
	}

	const key = "answers/0123456789abcdef0123456789abcdef/answer.mp3"
	const version = "0f0f0f0f-0000-4000-8000-000000000001"
	s.exec(`INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ($1::uuid, 'VOICE', $2::uuid, 'PRIVATE')`, version, s.account)
	s.exec(`INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version, content_type, size_bytes, duration_sec, voice_folder)
		VALUES ($1::uuid, $1::uuid, 'VOICE', 'READY', 'source/x', 'v1', 'audio/webm', 1000, 154, 'voice/' || $1 || '/0123456789abcdef01234567/')`, version)
	s.exec(`INSERT INTO public_voice_copies (key) VALUES ($1)`, key)
	s.change(number, `answers: body = '', voice_version_id = '`+version+`', item_id = (SELECT id FROM items WHERE number = 3), item_at_sec = 754`,
		`questions: public_voice_key = '`+key+`', public_body = 'صيغة أطول'`)
	got := question()
	if got.Answer.Text != nil || *got.Answer.Voice != (Voice{URL: mediaURL + key, DurationSec: 154}) || got.Body != "صيغة أطول" || !slices.Equal(got.Parts, []string{"voice", "lesson"}) {
		t.Errorf("a spoken answer = %+v, %+v", got, got.Answer)
	}
	lesson := got.Answer.Lesson
	if lesson == nil || lesson.Title != "درس 3" || *lesson.Series != (SeriesName{"شرح كتاب الطهارة", "شرح-كتاب-الطهارة"}) || *lesson.Number != 3 || lesson.Slug != nil || *lesson.AtSec != 754 {
		t.Errorf("the lesson = %+v", lesson)
	}

	s.change(number, `answers: item_id = (SELECT id FROM items WHERE slug = 'خطبة-عن-الوضوء'), item_at_sec = NULL`)
	if lesson = question().Answer.Lesson; lesson == nil || lesson.Series != nil || lesson.Number != nil || *lesson.Slug != "خطبة-عن-الوضوء" || lesson.AtSec != nil {
		t.Errorf("a lecture = %+v", lesson)
	}
	s.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE slug = 'خطبة-عن-الوضوء'`)
	if got = question(); got.Answer.Lesson != nil || !slices.Equal(got.Parts, []string{"voice"}) {
		t.Errorf("a hidden lecture is there: %+v", got.Answer)
	}
	s.change(number, `questions: public_voice_key = NULL`)
	if _, err := s.store.Question(s.ctx, number); !errors.Is(err, ErrNotFound) {
		t.Errorf("an answer of which nothing can be seen: %v", err)
	}
	if _, err := s.store.Question(s.ctx, number+1); !errors.Is(err, ErrNotFound) {
		t.Errorf("a number that is none: %v", err)
	}
}

// Four others: those of the same علم first, then those with a title like it.
func TestRelatedQuestions(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	s.category("عقيدة", 2)
	asked := s.answer("حكم المسح على الجورب", "فقه", "2026-01-01")
	near := s.answer("حكم المسح على الخف", "فقه", "2026-01-02")
	far := s.answer("متى يبدأ وقت الضحى", "فقه", "2026-01-03")
	other := s.answer("المسح على الجورب في السفر", "عقيدة", "2026-01-04")
	s.answer("أركان الإيمان", "عقيدة", "2026-01-05")

	related := func(number int64) []int64 {
		t.Helper()
		page, err := s.store.Question(s.ctx, number)
		s.must(err)
		if page.Related == nil {
			t.Error("no list")
		}
		return lineNumbers(page.Related)
	}
	if got, want := related(asked), []int64{near, far, other}; !slices.Equal(got, want) {
		t.Errorf("related = %v, want %v", got, want)
	}
	for day := range 3 {
		s.answer(fmt.Sprintf("حكم المسح على الجورب المخروق %d", day), "فقه", "2026-02-01")
	}
	if got := related(asked); len(got) != 4 || slices.Contains(got, far) || slices.Contains(got, asked) {
		t.Errorf("related = %v, want the four nearest", got)
	}
	bare := s.answer("كلام بعيد لا يشبه", "", "2026-01-01")
	if got := related(bare); len(got) != 0 {
		t.Errorf("a question without a علم and without a like one has %v", got)
	}
}

// FR-036: found by the words of title, wording and answer, in every spelling, and
// never by what the asker wrote.
func TestFindingQuestions(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	s.category("عقيدة", 2)
	inAnswer := s.answer("سؤال قديم", "عقيدة", "2026-03-01")
	inBody := s.answer("سؤال آخر", "فقه", "2026-02-01")
	inTitle := s.answer("هَلْ يَجوزُ المَسحُ على الجَورَبِ", "فقه", "2026-01-01")
	s.change(inAnswer, `answers: body = '[نص رد الشيخ] المسح على الجورب'`)
	s.change(inBody, `questions: public_body = 'المسح على الجورب في الشتاء'`)
	s.answer("سؤال بعيد", "فقه", "2026-04-01")

	find := func(query, category string) Results[Question] {
		t.Helper()
		found, err := s.store.FindQuestions(s.ctx, query, category)
		s.must(err)
		if found.Data == nil {
			t.Errorf("%q: no list", query)
		}
		return found
	}
	for _, query := range []string{"المسح على الجورب", "الجورب المسح", "ٱلمسح علي الجورب", "الجورب؟"} {
		if found := find(query, ""); found.Total != 3 || !slices.Equal(wholeNumbers(found.Data), []int64{inTitle, inAnswer, inBody}) {
			t.Errorf("%q finds %v", query, wholeNumbers(found.Data))
		}
	}
	if found := find("الجورب", "فقه"); found.Total != 2 || !slices.Equal(wholeNumbers(found.Data), []int64{inTitle, inBody}) {
		t.Errorf("in one علم: %v", wholeNumbers(found.Data))
	}
	for _, query := range []string{"كلام السائل", "ا", "", "؟!", "زلزال", "%", "asker"} {
		if found := find(query, ""); found.Total != 0 || len(found.Data) != 0 {
			t.Errorf("%q finds %v", query, wholeNumbers(found.Data))
		}
	}
	find(strings.Repeat("س ", 5000), "")

	search, err := s.store.Search(s.ctx, "الجورب")
	s.must(err)
	if search.Questions.Total != 3 || !slices.Equal(lineNumbers(search.Questions.Data), []int64{inTitle, inAnswer, inBody}) {
		t.Errorf("the search of the site finds %v", lineNumbers(search.Questions.Data))
	}
	if search, err = s.store.Search(s.ctx, "ا"); err != nil || search.Questions.Data == nil || search.Questions.Total != 0 {
		t.Errorf("a letter: %+v, %v", search.Questions, err)
	}

	// The lists are short, and the numbers are of all.
	for index := range 40 {
		s.answer(fmt.Sprintf("مسألة %d", index), "فقه", "2026-01-01")
	}
	if found := find("مسألة", ""); found.Total != 40 || len(found.Data) != 30 {
		t.Errorf("%d of %d", len(found.Data), found.Total)
	}
	if search, err = s.store.Search(s.ctx, "مسألة"); err != nil || search.Questions.Total != 40 || len(search.Questions.Data) != 10 {
		t.Errorf("%d of %d, %v", len(search.Questions.Data), search.Questions.Total, err)
	}
}

// FR-032, FR-036: three on the front page, first what an admin put first.
func TestQuestionsOnTheFrontPageAndInTheSiteMap(t *testing.T) {
	s := newSite(t)
	home := func() []QuestionLine {
		t.Helper()
		home, err := s.store.Home(s.ctx)
		s.must(err)
		return home.Questions
	}
	if got := home(); got == nil || len(got) != 0 {
		t.Errorf("without an answer: %+v", got)
	}
	var stored []int64
	for day := range 4 {
		stored = append(stored, s.answer(fmt.Sprintf("سؤال رقم %d", day), "", fmt.Sprintf("2026-01-0%d", day+1)))
	}
	if got := lineNumbers(home()); !slices.Equal(got, []int64{stored[3], stored[2], stored[1]}) {
		t.Errorf("the newest three are %v", got)
	}
	s.change(stored[0], `questions: featured_at = '2026-02-01'`)
	s.change(stored[1], `questions: featured_at = '2026-02-02'`)
	if got := lineNumbers(home()); !slices.Equal(got, []int64{stored[1], stored[0], stored[3]}) {
		t.Errorf("with two put first: %v", got)
	}

	s.change(stored[2], `answers: edited_at = '2026-05-01T12:00:00Z'`)
	addresses, err := s.store.QuestionAddresses(s.ctx)
	s.must(err)
	var said []string
	for _, one := range addresses {
		said = append(said, fmt.Sprintf("%d %s %s", one.Number, one.Slug, one.UpdatedAt.UTC().Format(time.DateOnly)))
	}
	if want := []string{"1 سؤال-رقم-0 2026-01-01", "2 سؤال-رقم-1 2026-01-02", "3 سؤال-رقم-2 2026-05-01", "4 سؤال-رقم-3 2026-01-04"}; !slices.Equal(said, want) {
		t.Errorf("addresses = %q\nwant %q", said, want)
	}
}
