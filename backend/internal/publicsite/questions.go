package publicsite

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

const (
	// QuestionsPageSize is how many answers one page of «سؤال وجواب» has.
	QuestionsPageSize = 20

	questionsOnHome   = 3
	questionResults   = 10
	foundQuestions    = 30
	relatedQuestions  = 4
	leastRelatedTitle = 0.1
)

// The parts that an answer can have, as a line names them.
const (
	partText   = "text"
	partVoice  = "voice"
	partLesson = "lesson"
)

// QuestionLine is a published question as a line with a link to its page.
type QuestionLine struct {
	Number   int64    `json:"number"`
	Slug     string   `json:"slug"`
	Title    string   `json:"title"`
	Category *Term    `json:"category"`
	Parts    []string `json:"parts"`
}

// Question is a published question with its answer. The view it is read from has
// nothing of who asked, and neither have the words: an admin wrote them (FR-033).
type Question struct {
	QuestionLine
	Body       string    `json:"body"`
	AnsweredAt time.Time `json:"answered_at"`
	Answer     Answer    `json:"answer"`
}

// QuestionPage is a question on a page of its own.
type QuestionPage struct {
	Question
	Related []QuestionLine `json:"related"`
}

// Answer has at least one part.
type Answer struct {
	Text   *string       `json:"text"`
	Voice  *Voice        `json:"voice"`
	Lesson *LinkedLesson `json:"lesson"`
}

// Voice is a recorded answer, by the address of its public copy.
type Voice struct {
	URL         string `json:"url"`
	DurationSec int    `json:"duration_sec"`
}

// LinkedLesson is a public lesson or lecture, from the second that was chosen.
type LinkedLesson struct {
	Title  string      `json:"title"`
	Series *SeriesName `json:"series"`
	Number *int        `json:"number"`
	Slug   *string     `json:"slug"`
	AtSec  *int        `json:"at_sec"`
}

// QuestionCount is a علم with how many published answers it has.
type QuestionCount struct {
	Term
	Count int `json:"count"`
}

// Questions is one page of the published answers, and the علوم that have some.
type Questions struct {
	List[Question]
	Categories []QuestionCount `json:"categories"`
}

const (
	lineColumns = `q.number, q.title, c.name, c.slug, q.answer_text <> '', q.voice_key IS NOT NULL, q.item_id IS NOT NULL`
	lineTables  = ` FROM public_questions q LEFT JOIN categories c ON c.id = q.category_id`

	questionColumns = lineColumns + `, q.body, q.answered_at, NULLIF(q.answer_text, ''), q.voice_key, q.voice_sec,
		i.title, s.title, s.slug, i.number, i.slug, q.item_at_sec`
	questionTables = lineTables + `
		  LEFT JOIN public_items i ON i.id = q.item_id
		  LEFT JOIN public_series s ON s.id = i.series_id`

	newestQuestion = `q.published_at DESC, q.number DESC`
	inQuestions    = `($1 = '' OR c.slug = $1)`
)

// scanLine reads the lineColumns, and into more what a query adds to them.
func scanLine(more ...any) func(pgx.CollectableRow) (QuestionLine, error) {
	return func(row pgx.CollectableRow) (QuestionLine, error) {
		line := QuestionLine{Parts: []string{}}
		var category, categorySlug *string
		var text, voice, lesson bool
		if err := row.Scan(append([]any{&line.Number, &line.Title, &category, &categorySlug, &text, &voice, &lesson}, more...)...); err != nil {
			return line, err
		}
		line.Slug, line.Category = content.Slugify(line.Title), term(category, categorySlug)
		for _, part := range []struct {
			name  string
			there bool
		}{{partText, text}, {partVoice, voice}, {partLesson, lesson}} {
			if part.there {
				line.Parts = append(line.Parts, part.name)
			}
		}
		return line, nil
	}
}

// scanQuestion reads the questionColumns, and into more what a query adds.
func (s *Store) scanQuestion(more ...any) func(pgx.CollectableRow) (Question, error) {
	return func(row pgx.CollectableRow) (Question, error) {
		var question Question
		var voice, title, series, seriesSlug *string
		var seconds *int
		var lesson LinkedLesson
		line, err := scanLine(append([]any{&question.Body, &question.AnsweredAt, &question.Answer.Text, &voice, &seconds,
			&title, &series, &seriesSlug, &lesson.Number, &lesson.Slug, &lesson.AtSec}, more...)...)(row)
		if err != nil {
			return question, err
		}
		question.QuestionLine = line
		if voice != nil && seconds != nil {
			question.Answer.Voice = &Voice{URL: s.publicURL(*voice), DurationSec: *seconds}
		}
		if title != nil {
			lesson.Title = *title
			if series != nil && seriesSlug != nil {
				lesson.Series = &SeriesName{Title: *series, Slug: *seriesSlug}
			}
			question.Answer.Lesson = &lesson
		}
		return question, nil
	}
}

// ListQuestions is one page of the published answers, the newest first, of all
// علوم or of one (FR-035).
func (s *Store) ListQuestions(ctx context.Context, category string, page int) (Questions, error) {
	questions := Questions{List: List[Question]{Page: page, PageSize: QuestionsPageSize}}
	category = address(category)
	if err := s.db.QueryRow(ctx, `SELECT count(*)`+lineTables+` WHERE `+inQuestions, category).Scan(&questions.Total); err != nil {
		return questions, one(err, "the number of replies")
	}
	offset, err := offsetIn(page, questions.Total, QuestionsPageSize)
	if err != nil {
		return questions, err
	}
	if questions.Data, err = collect(ctx, s.db, "the replies", s.scanQuestion(),
		`SELECT `+questionColumns+questionTables+` WHERE `+inQuestions+` ORDER BY `+newestQuestion+` LIMIT $2 OFFSET $3`,
		category, QuestionsPageSize, offset); err != nil {
		return questions, err
	}
	questions.Categories, err = collect(ctx, s.db, "the categories of replies", func(row pgx.CollectableRow) (QuestionCount, error) {
		var count QuestionCount
		err := row.Scan(&count.Name, &count.Slug, &count.Count)
		return count, err
	}, `
		SELECT c.name, c.slug, count(*)::int FROM public_questions q JOIN categories c ON c.id = q.category_id
		 GROUP BY c.id ORDER BY c.sort_order, c.name, c.id`)
	return questions, err
}

// FindQuestions are the published answers that have every word, in one علم or in
// all.
func (s *Store) FindQuestions(ctx context.Context, query, category string) (Results[Question], error) {
	found := Results[Question]{Data: []Question{}}
	words, err := s.searchWords(ctx, query)
	if err != nil || len(words) == 0 {
		return found, err
	}
	found.Data, err = collect(ctx, s.db, "the found replies", s.scanQuestion(&found.Total),
		`SELECT `+questionColumns+`, (count(*) OVER ())::int`+questionTables+foundBy(words)+`
		    AND ($`+strconv.Itoa(len(words)+2)+` = '' OR c.slug = $`+strconv.Itoa(len(words)+2)+`)`+bestFirst(words)+` LIMIT `+strconv.Itoa(foundQuestions),
		append(patterns(words), address(category))...)
	return found, err
}

// foundLines is the group «سؤال وجواب» of the search of the site (FR-036).
func (s *Store) foundLines(ctx context.Context, words []string) (Results[QuestionLine], error) {
	found := Results[QuestionLine]{Data: []QuestionLine{}}
	var err error
	found.Data, err = collect(ctx, s.db, "the found replies", scanLine(&found.Total),
		`SELECT `+lineColumns+`, (count(*) OVER ())::int`+lineTables+foundBy(words)+bestFirst(words)+` LIMIT `+strconv.Itoa(questionResults), patterns(words)...)
	return found, err
}

func foundBy(words []string) string { return ` WHERE ` + allWords(`q.search_text`, words) }

func bestFirst(words []string) string {
	return ` ORDER BY ` + allWords(`q.search_title`, words) + ` DESC, word_similarity($1, q.search_title) DESC, ` + newestQuestion
}

// Question is one published question by its number, with others like it: those of
// its علم first, then those with the most similar title.
func (s *Store) Question(ctx context.Context, number int64) (QuestionPage, error) {
	var page QuestionPage
	found, err := collect(ctx, s.db, "a reply", s.scanQuestion(), `SELECT `+questionColumns+questionTables+` WHERE q.number = $1`, number)
	if err != nil {
		return page, err
	}
	if len(found) == 0 {
		return page, ErrNotFound
	}
	page.Question = found[0]
	page.Related, err = collect(ctx, s.db, "related replies", scanLine(), `
		SELECT `+lineColumns+lineTables+`
		 CROSS JOIN (SELECT category_id, search_title FROM public_questions WHERE number = $1) this
		 WHERE q.number <> $1 AND (q.category_id = this.category_id OR similarity(q.search_title, this.search_title) >= $2)
		 ORDER BY (q.category_id = this.category_id) IS TRUE DESC, similarity(q.search_title, this.search_title) DESC, `+newestQuestion+`
		 LIMIT $3`, number, leastRelatedTitle, relatedQuestions)
	return page, err
}

// questionsForHome are the published questions of the card «اسأل الشيخ»: first those
// that an admin put first.
func (s *Store) questionsForHome(ctx context.Context) ([]QuestionLine, error) {
	return collect(ctx, s.db, "the replies of the front page", scanLine(),
		`SELECT `+lineColumns+lineTables+` ORDER BY q.featured_at DESC NULLS LAST, `+newestQuestion+` LIMIT $1`, questionsOnHome)
}

// AnsweredQuestion is an address for search engines.
type AnsweredQuestion struct {
	Number    int64
	Slug      string
	UpdatedAt time.Time
}

// QuestionAddresses are the addresses of all published questions, and when what
// they show changed last.
func (s *Store) QuestionAddresses(ctx context.Context) ([]AnsweredQuestion, error) {
	return collect(ctx, s.db, "the addresses of replies", func(row pgx.CollectableRow) (AnsweredQuestion, error) {
		var question AnsweredQuestion
		var title string
		err := row.Scan(&question.Number, &title, &question.UpdatedAt)
		question.Slug = content.Slugify(title)
		return question, err
	}, `SELECT number, title, GREATEST(published_at, answered_at) FROM public_questions ORDER BY number`)
}

// searchWords are the words of what somebody looks for, as the search has them, and
// none when they are too few letters.
func (s *Store) searchWords(ctx context.Context, query string) ([]string, error) {
	var normalized string
	if err := s.db.QueryRow(ctx, `SELECT arabic_normalize($1)`, shortened(query)).Scan(&normalized); err != nil {
		return nil, one(err, "a search text")
	}
	words := content.SearchWords(normalized)
	if utf8.RuneCountInString(strings.Join(words, "")) < minQueryLetters {
		return nil, nil
	}
	return words, nil
}

func shortened(query string) string {
	query = strings.TrimSpace(query)
	if letters := []rune(query); len(letters) > maxQueryLetters {
		query = strings.TrimSpace(string(letters[:maxQueryLetters]))
	}
	return query
}

// patterns are the words together for $1, and each as a pattern from $2 on.
func patterns(words []string) []any {
	args := []any{strings.Join(words, " ")}
	for _, word := range words {
		args = append(args, "%"+word+"%")
	}
	return args
}
