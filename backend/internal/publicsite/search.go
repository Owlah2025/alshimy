package publicsite

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	maxQueryLetters = 100
	minQueryLetters = 2
	seriesResults   = 10
	lessonResults   = 30
)

// Results is one group of a search: how many there are, and the first of them.
type Results[T any] struct {
	Total int `json:"total"`
	Data  []T `json:"data"`
}

// SeriesResult is a series that a search found, by its own words or by those of
// its lessons.
type SeriesResult struct {
	SeriesCard
	MatchingLessons int `json:"matching_lessons"`
}

// Search is what a visitor finds. Standalone items are among the lessons, as the
// Search artboard has them.
type Search struct {
	Query   string                `json:"query"`
	Series  Results[SeriesResult] `json:"series"`
	Lessons Results[LatestRow]    `json:"lessons"`
}

// searchWords splits a text that arabic_normalize has written. A leading «ال» is
// dropped while three letters stay, so «صلاة» and «الصلاة» find the same.
func searchWords(normalized string) []string {
	words := strings.Fields(normalized)
	for i, word := range words {
		if rest, found := strings.CutPrefix(word, "ال"); found && utf8.RuneCountInString(rest) >= 3 {
			words[i] = rest
		}
	}
	return words
}

// allWords is the condition that a column holds every word. The words are $2,
// $3 and so on, each a pattern of its own so that the trigram index is used.
func allWords(column string, words []string) string {
	conditions := make([]string, len(words))
	for i := range words {
		conditions[i] = column + ` LIKE $` + strconv.Itoa(i+2)
	}
	return `(` + strings.Join(conditions, ` AND `) + `)`
}

// Search finds public series, lessons and standalone items by the words of their
// titles and descriptions (FR-025, research R6). Every word must be there. What
// has them all in its title comes first, then the most similar title, then the
// newest. A series is also found by its lessons, and says how many match.
func (s *Store) Search(ctx context.Context, query string) (Search, error) {
	query = strings.TrimSpace(query)
	if letters := []rune(query); len(letters) > maxQueryLetters {
		query = strings.TrimSpace(string(letters[:maxQueryLetters]))
	}
	search := Search{Query: query, Series: Results[SeriesResult]{Data: []SeriesResult{}}, Lessons: Results[LatestRow]{Data: []LatestRow{}}}
	var normalized string
	if err := s.db.QueryRow(ctx, `SELECT arabic_normalize($1)`, query).Scan(&normalized); err != nil {
		return search, one(err, "a search text")
	}
	words := searchWords(normalized)
	if utf8.RuneCountInString(strings.Join(words, "")) < minQueryLetters {
		return search, nil
	}
	// Normalised text is letters, digits and spaces, so no word can hold a
	// character that LIKE reads as a pattern.
	args := []any{strings.Join(words, " ")}
	for _, word := range words {
		args = append(args, "%"+word+"%")
	}

	var err error
	search.Series.Data, err = collect(ctx, s.db, "the found cards", func(row pgx.CollectableRow) (SeriesResult, error) {
		var result SeriesResult
		err := row.Scan(append(result.fields(), &result.MatchingLessons, &search.Series.Total)...)
		return result, err
	}, `
		WITH found AS (
		     SELECT i.series_id, count(*)::int AS lessons FROM public_items i
		      WHERE i.series_id IS NOT NULL AND `+allWords(`i.search_text`, words)+` GROUP BY i.series_id)
		SELECT `+cardColumns+`, COALESCE(found.lessons, 0), (count(*) OVER ())::int`+cardTables+`
		  LEFT JOIN found ON found.series_id = s.id
		 WHERE l.lesson_count > 0 AND (found.lessons > 0 OR `+allWords(`s.search_text`, words)+`)
		 ORDER BY `+allWords(`s.search_title`, words)+` DESC, word_similarity($1, s.search_title) DESC, `+latestUpdate+`
		 LIMIT `+strconv.Itoa(seriesResults), args...)
	if err != nil {
		return search, err
	}
	search.Lessons.Data, err = collect(ctx, s.db, "the found lessons", scanLatest(&search.Lessons.Total),
		`SELECT `+latestColumns+`, (count(*) OVER ())::int`+latestTables+`
		  WHERE `+allWords(`i.search_text`, words)+`
		  ORDER BY `+allWords(`i.search_title`, words)+` DESC, word_similarity($1, i.search_title) DESC, `+newestRecording+`
		  LIMIT `+strconv.Itoa(lessonResults), args...)
	return search, err
}
