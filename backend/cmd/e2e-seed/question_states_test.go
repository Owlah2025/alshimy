package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// The recorded answer of the public set. Its file is private.
const (
	seededVoiceID     = "f11e000f-0000-4000-8000-000000000001"
	seededVoiceFolder = "voice/" + seededVoiceID + "/0123456789abcdef01234567/"
	seededVoiceLength = 108 // «1:48», as the Track artboard draws it
)

const theQuestion = `(SELECT id FROM questions WHERE code = $1)`

// questionStates are what an admin, the worker and the bot do to a question, for
// a spec that looks at the asker's page meanwhile. Each goes on from the one
// before it, and each goes through the rules of the database.
var questionStates = []struct {
	name    string
	changes []string
}{
	{"drafted", []string{
		`INSERT INTO answers (question_id, body, visibility, drafted_by) VALUES (` + theQuestion + `, '[مسودة الرد]', 'private', '` + seededAdminID + `')`,
		`UPDATE questions SET status = 'in_progress' WHERE code = $1`,
	}},
	// The same by the other admin.
	{"begun", []string{
		`INSERT INTO answers (question_id, body, visibility, drafted_by) VALUES (` + theQuestion + `, '[مسودة المشرف الأول]', 'private', '` + seededBootstrapAdminID + `')`,
		`UPDATE questions SET status = 'in_progress', version = version + 1 WHERE code = $1`,
	}},
	{"linked", []string{`UPDATE questions SET telegram_chat_id = 100000001, telegram_linked_at = now() WHERE code = $1`}},
	{"answered", []string{
		`UPDATE answers SET body = '[نص رد الشيخ]', voice_version_id = '` + seededVoiceID + `', item_id = '` + nawawiSeriesLesson + `', item_at_sec = 760,
			sent_by = drafted_by, sent_at = now() WHERE question_id = ` + theQuestion,
		`UPDATE questions SET status = 'answered', finished_at = now() WHERE code = $1`,
		`INSERT INTO answer_deliveries (question_id, revision, channel, status, sent_at) VALUES (` + theQuestion + `, 1, 'telegram', 'sent', now())`,
	}},
	{"corrected", []string{
		`UPDATE answers SET body = '[نص رد الشيخ بعد التعديل]', voice_version_id = NULL, edited_at = now(), revision = 2 WHERE question_id = ` + theQuestion,
		`INSERT INTO answer_deliveries (question_id, revision, channel, status, reason) VALUES (` + theQuestion + `, 2, 'email', 'failed', 'email_refused')`,
	}},
	// Wherever the worker is with the newest one.
	{"undelivered", []string{`UPDATE answer_deliveries SET status = 'failed', reason = 'email_refused', sent_at = NULL, claim = NULL, claimed_until = NULL
			WHERE id = (SELECT id FROM answer_deliveries WHERE status <> 'cancelled' AND question_id = ` + theQuestion + ` ORDER BY created_at DESC, id LIMIT 1)`}},
	{"closed", []string{`UPDATE questions SET status = 'closed', finished_at = now(), close_reason = 'unclear' WHERE code = $1`}},
	{"deleted", []string{`DELETE FROM questions WHERE code = $1`}},
}

// moveQuestion does one of them, all or nothing.
func moveQuestion(ctx context.Context, databaseURL, code, state string) error {
	at := slices.IndexFunc(questionStates, func(known struct {
		name    string
		changes []string
	}) bool {
		return known.name == state
	})
	if at < 0 {
		return fmt.Errorf("%q is no state of a question", state)
	}
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		for _, change := range questionStates[at].changes {
			done, err := tx.Exec(ctx, change, code)
			if err != nil {
				return err
			}
			if done.RowsAffected() != 1 {
				return fmt.Errorf("%s: %d rows instead of one", state, done.RowsAffected())
			}
		}
		return nil
	})
}

func TestEveryStateNamesItsQuestion(t *testing.T) {
	for _, state := range questionStates {
		for _, change := range state.changes {
			if !strings.Contains(change, "$1") {
				t.Errorf("%s changes more than its question: %s", state.name, change)
			}
		}
	}
	if err := moveQuestion(t.Context(), "", "Q-7K3M9", "published"); err == nil {
		t.Error("an unknown state is taken")
	}
}
