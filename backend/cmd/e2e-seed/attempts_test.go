//go:build !production

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/exams"
)

// The attempts of spec 007 that a browser journey finds: one student for each
// way in which an exam can stand (contracts/ui-routes.md). One that runs is not
// among them: it would end by itself. Journeys begin those, as students who have
// none yet.

type seededMark struct {
	// points is nil while nobody graded the essay.
	points  *int
	comment string
	empty   bool
}

type seededTry struct {
	student string
	// exam is the place in seededExams of the set, from 0. A set without it has no such attempt.
	exam int
	day  int
	// right of the questions that are graded by themselves, from the first one on; the last wrong one is left empty.
	right    int
	marks    []seededMark
	state    string
	by       string
	reopened bool
}

const (
	gradedStudent   = "a7000000-0000-0000-0000-000000000005"
	waitingStudent  = "a7000000-0000-0000-0000-000000000006"
	reopenedStudent = "a7000000-0000-0000-0000-000000000007"
	failedStudent   = "a7000000-0000-0000-0000-000000000008"
)

func seededTries() []seededTry {
	mark := func(points int, comment string) seededMark { return seededMark{points: &points, comment: comment} }
	remark := "[تعليق المصحح]"
	return []seededTry{
		// As drawn: 3 of 5 and 9 of 10, after one that was not passed.
		{student: gradedStudent, exam: 0, day: 1, right: 2, marks: []seededMark{mark(4, ""), mark(0, "")}, state: "graded", by: "student"},
		{student: gradedStudent, exam: 0, day: 3, right: 3, marks: []seededMark{mark(5, ""), mark(4, remark)}, state: "graded", by: "student"},
		// The answers of this exam open after each attempt, and one is left.
		{student: gradedStudent, exam: 1, day: 4, right: 2, state: "graded", by: "deadline"},
		{student: waitingStudent, exam: 0, day: 5, right: 4, marks: []seededMark{{}, {empty: true}}, state: "pending_grading", by: "deadline"},
		// Nothing is left.
		{student: waitingStudent, exam: 1, day: 5, right: 1, state: "graded", by: "student"},
		{student: waitingStudent, exam: 1, day: 6, right: 2, state: "graded", by: "student"},
		{student: reopenedStudent, exam: 0, day: 2, right: 5, marks: []seededMark{mark(3, remark), mark(3, "")}, state: "pending_grading", by: "student", reopened: true},
		// Not passed, with attempts left: the right answers stay closed, the marks of the essays do not.
		{student: failedStudent, exam: 0, day: 6, right: 2, marks: []seededMark{mark(4, remark), {empty: true, points: new(int)}}, state: "graded", by: "student"},
	}
}

func seedTries(ctx context.Context, tx pgx.Tx, set string) error {
	list := seededExams(set)
	for i, try := range seededTries() {
		if try.exam >= len(list) {
			continue
		}
		if err := try.store(ctx, tx, i+1, try.exam+1, list[try.exam]); err != nil {
			return fmt.Errorf("attempt %d: %w", i+1, err)
		}
	}
	return nil
}

func (t seededTry) store(ctx context.Context, tx pgx.Tx, number, examNumber int, exam seededExam) error {
	id := fmt.Sprintf("a77e3000-0000-0000-0000-%012d", number)
	started := time.Date(2026, 12, 1+t.day, 17, 0, 0, 0, time.UTC)
	deadline := started.Add(time.Duration(exam.minutes) * time.Minute)
	submitted := deadline
	if t.by == "student" {
		submitted = started.Add(6 * time.Minute)
	}

	var order []map[string]any
	var answers [][]any
	auto, essays, essayPoints, worth := 0, 0, 0, 0
	for i, kind := range exam.kinds {
		n := i + 1
		question := exam.examID(examNumber, "01", n, 0)
		placed := map[string]any{"id": question}
		if kind == essayKind {
			mark := t.marks[essays]
			essays, worth = essays+1, worth+5
			text := fmt.Sprintf("إجابة تجريبية %d", essays)
			answer := []any{id, question, nil, &text, mark.points, nil}
			if mark.empty {
				none := 0
				answer[3], answer[4] = nil, &none
			}
			if mark.comment != "" {
				answer[5] = mark.comment
			}
			if points := answer[4].(*int); points != nil {
				essayPoints += *points
			}
			order, answers = append(order, placed), append(answers, answer)
			continue
		}
		worth++
		right, wrong := "true", "false"
		if kind == choiceKind {
			placed["options"] = []string{exam.examID(examNumber, "02", n, 1), exam.examID(examNumber, "02", n, 2), exam.examID(examNumber, "02", n, 3), exam.examID(examNumber, "02", n, 4)}
			right, wrong = exam.examID(examNumber, "02", n, n%4+1), exam.examID(examNumber, "02", n, (n+1)%4+1)
		}
		order = append(order, placed)
		switch {
		case auto < t.right:
			auto++
			answers = append(answers, []any{id, question, right, nil, nil, nil})
		case i+1 < strings.LastIndexAny(exam.kinds, "ct")+1:
			answers = append(answers, []any{id, question, wrong, nil, nil, nil})
		}
	}

	graded := t.state == "graded"
	var points *int
	var passed *bool
	if graded {
		verdict := exams.Passes(auto+essayPoints, worth, exam.passPct)
		points, passed = &essayPoints, &verdict
	}
	placed, err := json.Marshal(order)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO exam_attempts (id, exam_id, version_id, account_id, status, started_at, deadline_at, pass_pct, question_order, holder, saved_seq, saved_at,
		                           submitted_at, submitted_by, auto_points, essay_points, passed, graded_by, graded_at, release, reopened_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9::jsonb, $1::uuid, 9, $10, $10, $11, $12, $13, $14,
		        CASE WHEN $15 THEN $16::uuid END, CASE WHEN $15 THEN $10::timestamptz + interval '3 hours' END, CASE WHEN $15 OR $17 THEN 1 ELSE 0 END,
		        CASE WHEN $17 THEN $10::timestamptz + interval '1 day' END)`,
		id, exam.examID(examNumber, "00", 0, 0), exam.examID(examNumber, "00", 0, 1), t.student, t.state, started, deadline, exam.passPct, placed, submitted, t.by,
		auto, points, passed, graded && essays > 0, seededAdminID, t.reopened); err != nil {
		return err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"attempt_answers"}, []string{"attempt_id", "question_id", "choice", "essay", "points", "comment"}, pgx.CopyFromRows(answers))
	return err
}

// ageAttempt makes a running attempt older, so that a journey reaches its last
// minute and its end without waiting for them. The worker and the API end it as
// they end every other.
func ageAttempt(ctx context.Context, databaseURL, attempt string, by time.Duration) error {
	if by <= 0 || by > 4*time.Hour {
		return fmt.Errorf("an attempt gets up to four hours older, not %s", by)
	}
	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer connection.Close(ctx)
	moved, err := connection.Exec(ctx, `
		UPDATE exam_attempts SET started_at = started_at - $2::interval, deadline_at = deadline_at - $2::interval
		 WHERE id = $1::uuid AND status = 'in_progress'`, attempt, by)
	if err != nil {
		return err
	}
	if moved.RowsAffected() != 1 {
		return fmt.Errorf("no attempt with this id runs")
	}
	return nil
}
