package questions

import (
	"context"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

const (
	minSimilarText, maxSimilarText = 10, 300
	similarQuestions               = 5
	// leastSimilar was tried with 5,000 titles (research R11).
	leastSimilar = 0.3
)

// Term is a علم by its name and the name in its address.
type Term struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// Similar is a published question as a line with a link.
type Similar struct {
	Number   int64  `json:"number"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Category *Term  `json:"category"`
}

// Similar finds published questions whose title is in what somebody is typing,
// the most similar first (FR-005). It reads the public view, so words of a
// private question find nothing, and it keeps nothing of the text.
func (s *Service) Similar(ctx context.Context, typed string) ([]Similar, error) {
	typed = plainText(typed)
	switch length := utf8.RuneCountInString(typed); {
	case length < minSimilarText:
		return nil, FieldErrors{{Field: "text", Code: CodeTooShort}}
	case length > maxSimilarText:
		return nil, FieldErrors{{Field: "text", Code: content.CodeTooLong}}
	}
	rows, err := s.db.Query(ctx, `
		SELECT q.number, q.title, c.name, c.slug
		  FROM (SELECT number, title, category_id, word_similarity(search_title, arabic_normalize($1)) AS similarity
		          FROM public_questions) q
		  LEFT JOIN categories c ON c.id = q.category_id
		 WHERE q.similarity >= $2
		 ORDER BY q.similarity DESC, q.number DESC
		 LIMIT $3`, typed, leastSimilar, similarQuestions)
	if err != nil {
		return nil, failed("looking for similar questions", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Similar, error) {
		var question Similar
		var name, slug *string
		err := row.Scan(&question.Number, &question.Title, &name, &slug)
		if name != nil && slug != nil {
			question.Category = &Term{Name: *name, Slug: *slug}
		}
		question.Slug = content.Slugify(question.Title)
		return question, err
	})
	if err != nil {
		return nil, failed("reading similar questions", err)
	}
	return found, nil
}
