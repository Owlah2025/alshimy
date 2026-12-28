//go:build !production

package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/exams"
)

// The exams of spec 007. A question is «سؤال تجريبي {n}» and an option «اختيار
// {n}»: no page before the start of an attempt may say either (FR-023), and a
// test looks for both. The right option of question n is (n mod 4) + 1; of true
// and false it is "true".

// seededExam is one exam of a data set.
type seededExam struct {
	series, kinds string
	// state is published, closed or draft.
	state                      string
	minutes, attempts, passPct int
	shuffle                    bool
	reveal                     string
	// secret marks every text, and the ids, as those of a record that no visitor may see.
	secret bool
}

// kinds of the questions, one letter each.
const (
	choiceKind    = 'c'
	trueFalseKind = 't'
	essayKind     = 'e'
)

func seededExams(set string) []seededExam {
	if set != publicSeed {
		return []seededExam{{series: tawhidSeriesID, kinds: "ccctcee", state: "published", minutes: 20, attempts: 3, passPct: 60, shuffle: true, reveal: exams.RevealFinal}}
	}
	return []seededExam{
		// As drawn: seven questions, two of them essays.
		{series: nawawiSeriesID, kinds: "ccctcee", state: "published", minutes: 20, attempts: 3, passPct: 60, shuffle: true, reveal: exams.RevealFinal},
		// Graded at once, one attempt after which the answers appear, in one order.
		{series: abiShujaSeriesID, kinds: "ctct", state: "published", minutes: 10, attempts: 2, passPct: 70, reveal: exams.RevealEach},
		// The series goes on, so nobody can begin.
		{series: riyadSeriesID, kinds: "cc", state: "published", minutes: 5, attempts: 1, passPct: 60, shuffle: true, reveal: exams.RevealFinal},
		// Nothing of these two is public, though their series is.
		{series: tawhidSeriesID, kinds: "ce", state: "draft", minutes: 15, attempts: 1, passPct: 60, reveal: exams.RevealFinal, secret: true},
		{series: juzAmmaSeriesID, kinds: "ce", state: "closed", minutes: 15, attempts: 1, passPct: 60, reveal: exams.RevealFinal, secret: true},
	}
}

func seedExams(ctx context.Context, tx pgx.Tx, set string) error {
	list := seededExams(set)
	if set == publicSeed {
		rows, err := tx.Query(ctx, `SELECT id::text FROM series WHERE slug LIKE 'SECRET-%' ORDER BY slug`)
		if err != nil {
			return err
		}
		hidden, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, series := range hidden {
			list = append(list, seededExam{series: series, kinds: "cte", state: "published", minutes: 15, attempts: 1, passPct: 60, reveal: exams.RevealFinal, secret: true})
		}
	}
	for number, exam := range list {
		if err := exam.store(ctx, tx, number+1); err != nil {
			return fmt.Errorf("exam %d: %w", number+1, err)
		}
	}
	return nil
}

// examID is a fixed id: of the exam itself, of its version, of question n, of its option.
func (e seededExam) examID(exam int, part string, question, option int) string {
	prefix := "e7a000"
	if e.secret {
		prefix = secretIDPrefix
	}
	return fmt.Sprintf("%s%s-0000-0000-%04d-%06d%06d", prefix, part, exam, question, option)
}

func (e seededExam) store(ctx context.Context, tx pgx.Tx, number int) error {
	text := func(format string, args ...any) string {
		if e.secret {
			format = "SECRET-" + format
		}
		return fmt.Sprintf(format, args...)
	}
	optional := func(value string) *string { return &value }
	var document exams.Content
	essays, points, essayPoints := 0, 0, 0
	for i, kind := range e.kinds {
		n := i + 1
		question := exams.Question{ID: e.examID(number, "01", n, 0), Text: text("سؤال تجريبي %d", n)}
		switch kind {
		case choiceKind:
			question.Kind = exams.KindChoice
			for option := 1; option <= 4; option++ {
				question.Options = append(question.Options, exams.Option{ID: e.examID(number, "02", n, option), Text: text("اختيار %d", option)})
			}
			question.Right = &question.Options[n%4].ID
			question.Explanation = optional(text("توضيح تجريبي %d", n))
		case trueFalseKind:
			question.Kind, question.Right = exams.KindTrueFalse, optional("true")
		case essayKind:
			worth, longest := 5, 1500
			question.Kind, question.Points, question.MaxLength = exams.KindEssay, &worth, &longest
			question.Notes = optional(text("[نقاط الإجابة النموذجية]"))
			essays, essayPoints, points = essays+1, essayPoints+worth, points+worth-1
		}
		points++
		document.Questions = append(document.Questions, question)
	}
	content, err := json.Marshal(document)
	if err != nil {
		return err
	}
	exam, version := e.examID(number, "00", 0, 0), e.examID(number, "00", 0, 1)
	if _, err := tx.Exec(ctx, `
		INSERT INTO exams (id, series_id, duration_min, max_attempts, pass_pct, shuffle, reveal, draft, created_by, updated_by)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8::jsonb, $9::uuid, $9::uuid)`,
		exam, e.series, e.minutes, e.attempts, e.passPct, e.shuffle, e.reveal, content, seededAdminID); err != nil {
		return err
	}
	if e.state == "draft" {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO exam_versions (id, exam_id, number, series_title, content, questions, essays, points, essay_points, created_by)
		SELECT $1::uuid, $2::uuid, 1, title, $3::jsonb, $4, $5, $6, $7, $8::uuid FROM series WHERE id = $9::uuid`,
		version, exam, content, len(e.kinds), essays, points, essayPoints, seededAdminID, e.series); err != nil {
		return err
	}
	// The first of them is the newest, as in the list of the pages.
	_, err = tx.Exec(ctx, `
		UPDATE exams SET draft = NULL, published_version_id = $2::uuid,
		       published_at = CASE WHEN $3 = 'published' THEN timestamptz '2026-12-01T12:00:00Z' - $4 * interval '1 day' END,
		       published_by = CASE WHEN $3 = 'published' THEN $5::uuid END
		 WHERE id = $1::uuid`, exam, version, e.state, number, seededAdminID)
	return err
}
