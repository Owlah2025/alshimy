//go:build integration

package questions

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// publish stores an answered question with a public title. The lines after it can
// take a part of that away again. Whoever wrote and answered it does not matter
// here, so no accounts are made.
func (f *fixture) publish(asked, title string, afterwards ...string) {
	f.Helper()
	input := from(uuid.NewString() + "@example.com")
	input.Body = asked
	f.change(f.ask(input).Code, append([]string{
		`INSERT INTO answers (question_id, drafted_by, body, visibility, sent_by, sent_at)
			SELECT id, id, '[نص رد الشيخ]', 'publishable', id, now() FROM questions WHERE code = $code`,
		`UPDATE questions SET status = 'answered', finished_at = now(), public_title = '` + title + `', published_at = now(), published_by = id,
			public_number = nextval('question_public_numbers') WHERE code = $code`,
	}, afterwards...)...)
}

// change runs statements about one question in one transaction. Nothing checks who
// did it or where a file came from, so neither accounts nor uploads are made.
func (f *fixture) change(code string, statements ...string) {
	f.Helper()
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		f.Fatal(err)
	}
	defer func() { _ = tx.Rollback(f.ctx) }()
	for _, statement := range append([]string{"SET LOCAL session_replication_role = replica"}, statements...) {
		if _, err := tx.Exec(f.ctx, strings.ReplaceAll(statement, "$code", "'"+code+"'")); err != nil {
			f.Fatalf("%s: %v", statement, err)
		}
	}
	if err := tx.Commit(f.ctx); err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) similar(typed string) []Similar {
	f.Helper()
	found, err := f.service.Similar(f.ctx, typed)
	if err != nil {
		f.Fatalf("looking for %q: %v", typed, err)
	}
	return found
}

func titles(found []Similar) []string {
	list := []string{}
	for _, question := range found {
		list = append(list, question.Title)
	}
	return list
}

func TestSimilarQuestions(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO categories (name, slug) VALUES ('علم تجريبي', 'علم-تجريبي')`)
	f.publish("سؤال تجريبي بكلام خاص عن المظلة الزرقاء", "هل يجوز المسح على الجورب",
		`UPDATE questions SET category_id = (SELECT id FROM categories WHERE slug = 'علم-تجريبي') WHERE code = $code`)
	f.publish("سؤال تجريبي عن شيء آخر تمامًا", "متى يبدأ وقت صلاة الضحى")

	const typed = "هل ينفع أمسح على الشراب والجورب في الوضوء"
	found := f.similar(typed)
	if len(found) != 1 {
		t.Fatalf("found %v", titles(found))
	}
	if got := found[0]; got.Number != 1 || got.Slug != "هل-يجوز-المسح-على-الجورب" || got.Title != "هل يجوز المسح على الجورب" ||
		got.Category == nil || *got.Category != (Term{Name: "علم تجريبي", Slug: "علم-تجريبي"}) {
		t.Errorf("found %+v", got)
	}
	if found := f.similar("متى يكون وقت الضحى بالضبط"); len(found) != 1 || found[0].Category != nil {
		t.Errorf("found %+v", found)
	}
	// The other spelling of the same words, with marks and other letters.
	if found := f.similar("هَلْ يَجوزُ المَسحُ على الجَورَبِ؟"); !slices.Equal(titles(found), []string{"هل يجوز المسح على الجورب"}) {
		t.Errorf("found %v", titles(found))
	}
	if found := f.similar("كلام بعيد لا يشبه أي عنوان"); found == nil || len(found) != 0 {
		t.Errorf("found %+v, want an empty list", found)
	}
	// What the asker of a published question wrote is not public, only its title.
	if found := f.similar("كلام خاص عن المظلة الزرقاء"); len(found) != 0 {
		t.Errorf("the asker's own words found %v", titles(found))
	}
	if got := f.count("SELECT count(*) FROM questions"); got != 2 {
		t.Errorf("%d questions after looking, want 2", got)
	}
}

// FR-005, FR-036: only what is public at this moment.
func TestSimilarQuestionsArePublicOnes(t *testing.T) {
	f := newFixture(t)
	const title = "هل يجوز المسح على الجورب"
	for name, change := range map[string]string{
		"taken back":        `UPDATE questions SET published_at = NULL, published_by = NULL WHERE code = $code`,
		"a private answer":  `UPDATE answers SET visibility = 'private' WHERE question_id = (SELECT id FROM questions WHERE code = $code)`,
		"an answer not out": `UPDATE answers SET sent_at = NULL, sent_by = NULL WHERE question_id = (SELECT id FROM questions WHERE code = $code)`,
		"an empty answer":   `UPDATE answers SET body = '' WHERE question_id = (SELECT id FROM questions WHERE code = $code)`,
	} {
		f.exec("DELETE FROM questions")
		f.exec("DELETE FROM question_counters")
		f.publish("سؤال تجريبي عن شيء ما", title, change)
		if found := f.similar(title); len(found) != 0 {
			t.Errorf("%s: found %v", name, titles(found))
		}
	}
	// A question that nobody has answered, in the words that are typed.
	f.exec("DELETE FROM questions")
	f.exec("DELETE FROM question_counters")
	input := from("asker@example.com")
	input.Body = title
	f.ask(input)
	if found := f.similar(title); len(found) != 0 {
		t.Errorf("a waiting question: found %v", titles(found))
	}
}

func TestAtMostFiveSimilarQuestions(t *testing.T) {
	f := newFixture(t)
	for _, last := range []string{"الأول", "الثاني", "الثالث", "الرابع", "الخامس", "السادس"} {
		f.publish("سؤال تجريبي عن شيء ما", "حكم صيام اليوم "+last)
	}
	found := f.similar("ما حكم صيام اليوم الثالث من الشهر")
	if len(found) != 5 || found[0].Title != "حكم صيام اليوم الثالث" {
		t.Errorf("found %v", titles(found))
	}
}

func TestATextThatIsTooShortOrTooLongFindsNothing(t *testing.T) {
	f := newFixture(t)
	for typed, code := range map[string]string{
		"":                        CodeTooShort,
		"تسعة أحرف":               CodeTooShort,
		"  \u200f سؤال\u200f    ": CodeTooShort,
		strings.Repeat("س", 301):  content.CodeTooLong,
	} {
		_, err := f.service.Similar(f.ctx, typed)
		var refused FieldErrors
		if !errors.As(err, &refused) || len(refused) != 1 || refused[0].Field != "text" || refused[0].Code != code {
			t.Errorf("%q: %v, want %s", typed, err, code)
		}
	}
	for _, length := range []int{10, 300} {
		f.similar(strings.Repeat("س", length))
	}
}
