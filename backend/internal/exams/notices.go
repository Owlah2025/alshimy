package exams

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/telegram"
)

// lease is how long a message belongs to the worker that sends it. The call itself
// ends after 20 seconds.
const lease = 5 * time.Minute

// again are the pauses between a try that Telegram did not take and the next one.
// After the last of them nothing more happens: the result is in «حسابي».
var again = [...]time.Duration{time.Minute, 10 * time.Minute, time.Hour}

// Why a message was not sent. The database knows the same list, and no text of
// Telegram is ever stored.
const (
	reasonRefused        = "refused"
	reasonUnclear        = "unclear"
	reasonNoChat         = "no_chat"
	reasonNoBot          = "bot_refused"
	reasonAccountStopped = "account_stopped"
	reasonReopened       = "reopened"
)

const openAccount = "افتح حسابي"

// Messenger is the bot, as far as results need it.
type Messenger interface {
	SendMessage(ctx context.Context, chat int64, text string, button *telegram.Button) error
}

// Notices brings released results to the chats of their students (FR-041): one
// message for each release, and never a second one, also when nobody knows whether
// the first arrived. Nothing of it ever goes by email (BR-T1).
type Notices struct {
	db     *pgxpool.Pool
	bot    Messenger
	origin string
	now    func() time.Time
}

// NewNotices needs no bot: without one nothing is sent.
func NewNotices(db *pgxpool.Pool, bot Messenger, publicOrigin string) (*Notices, error) {
	if db == nil || publicOrigin == "" {
		return nil, errors.New("exams: the messages need a database and the address of the site")
	}
	return &Notices{db: db, bot: bot, origin: strings.TrimSuffix(publicOrigin, "/"), now: time.Now}, nil
}

// announce writes down that a result which is released in this transaction goes to
// the student's chat, if there is one and a bot that can write to it.
func announce(ctx context.Context, tx pgx.Tx, a *attempt, release int, now time.Time) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO exam_notices (attempt_id, release, next_attempt_at, created_at)
		SELECT $1::uuid, $2, $3, $3 FROM accounts, site_settings
		 WHERE accounts.id = $4::uuid AND telegram_chat_id IS NOT NULL AND accounts.status = 'ACTIVE' AND role = 'STUDENT'
		   AND site_settings.id = 1 AND `+telegram.BotName+` IS NOT NULL`, a.id, release, now, a.accountID); err != nil {
		return failed("announcing a result", err)
	}
	return nil
}

// withdraw stops the messages about an attempt that wait. One that is on its way
// arrives.
func withdraw(ctx context.Context, tx pgx.Tx, attemptID string) error {
	if _, err := tx.Exec(ctx, `UPDATE exam_notices SET status = 'cancelled', reason = $2 WHERE attempt_id = $1::uuid AND status = 'waiting'`,
		attemptID, reasonReopened); err != nil {
		return failed("withdrawing a message", err)
	}
	return nil
}

// notice is a message that this worker holds.
type notice struct {
	attemptID, accountID string
	release, tries       int
	claim                uuid.UUID
	chat                 int64
	text                 string
}

// Send sends the oldest message that is due, and says whether there was one.
func (n *Notices) Send(ctx context.Context) (bool, error) {
	if err := n.settle(ctx); err != nil {
		return false, err
	}
	if n.bot == nil {
		return false, nil
	}
	held, found, err := n.take(ctx)
	if err != nil || held == nil {
		return found, err
	}
	// A worker that stops does not cut the call: nobody would know whether the
	// message went out.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lease)
	defer cancel()
	return true, n.close(ctx, held, n.bot.SendMessage(ctx, held.chat, held.text, &telegram.Button{Text: openAccount, URL: n.origin + "/me"}))
}

// settle ends what cannot be sent any more: a message whose worker was killed may
// have arrived, and what waits while there is no bot, or while the admins switched
// it off, would come as old news.
func (n *Notices) settle(ctx context.Context) error {
	if _, err := n.db.Exec(ctx, `
		UPDATE exam_notices SET status = 'unclear', reason = $2, claim = NULL, claimed_until = NULL
		 WHERE status = 'sending' AND claimed_until <= $1`, n.now(), reasonUnclear); err != nil {
		return failed("looking for lost messages", err)
	}
	if _, err := n.db.Exec(ctx, `
		UPDATE exam_notices SET status = 'cancelled', reason = $1
		 WHERE status = 'waiting' AND NOT EXISTS (SELECT 1 FROM site_settings WHERE id = 1 AND `+telegram.BotName+` IS NOT NULL)`, reasonNoBot); err != nil {
		return failed("looking for the bot", err)
	}
	return nil
}

// take gives this worker the message that waits longest. In the same transaction
// it is written down as begun, so from then on nobody sends it again. It gives nil
// when there is none, or when the one that was due is cancelled.
func (n *Notices) take(ctx context.Context) (held *notice, found bool, err error) {
	var refusal error
	err = pgx.BeginFunc(ctx, n.db, func(tx pgx.Tx) error {
		held, found, refusal = n.begin(ctx, tx)
		return refusal
	})
	if refusal == nil && err != nil {
		refusal = failed("beginning or ending", err)
	}
	if refusal != nil {
		return nil, false, refusal
	}
	return held, found, nil
}

func (n *Notices) begin(ctx context.Context, tx pgx.Tx) (*notice, bool, error) {
	var (
		next                   notice
		active, stands, passed bool
		series                 string
		points, total          int
	)
	err := tx.QueryRow(ctx, `
		SELECT n.attempt_id::text, n.release, n.tries, u.id::text, u.status = 'ACTIVE' AND u.role = 'STUDENT', COALESCE(u.telegram_chat_id, 0),
		       a.status = 'graded' AND a.release = n.release, COALESCE(s.title, v.series_title),
		       COALESCE(a.auto_points + a.essay_points, 0), v.points, COALESCE(a.passed, false)
		  FROM exam_notices n JOIN exam_attempts a ON a.id = n.attempt_id JOIN exam_versions v ON v.id = a.version_id
		  JOIN exams e ON e.id = a.exam_id JOIN accounts u ON u.id = a.account_id LEFT JOIN series s ON s.id = e.series_id
		 WHERE n.status = 'waiting' AND n.next_attempt_at <= $1
		 ORDER BY n.next_attempt_at, n.created_at, n.attempt_id LIMIT 1 FOR UPDATE OF n SKIP LOCKED`, n.now()).Scan(
		&next.attemptID, &next.release, &next.tries, &next.accountID, &active, &next.chat, &stands, &series, &points, &total, &passed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, failed("reading a message", err)
	}
	reason := ""
	switch {
	case !stands:
		reason = reasonReopened
	case !active:
		reason = reasonAccountStopped
	case next.chat == 0:
		reason = reasonNoChat
	}
	if reason != "" {
		if _, err := tx.Exec(ctx, `UPDATE exam_notices SET status = 'cancelled', reason = $3 WHERE attempt_id = $1::uuid AND release = $2`,
			next.attemptID, next.release, reason); err != nil {
			return nil, false, failed("cancelling a message", err)
		}
		return nil, true, nil
	}
	if err := tx.QueryRow(ctx, `
		UPDATE exam_notices SET status = 'sending', reason = NULL, claim = gen_random_uuid(), claimed_until = $3, begun_at = $4
		 WHERE attempt_id = $1::uuid AND release = $2 RETURNING claim`,
		next.attemptID, next.release, n.now().Add(lease), n.now()).Scan(&next.claim); err != nil {
		return nil, false, failed("taking a message", err)
	}
	next.text = resultText(series, points, total, passed)
	return &next, true, nil
}

// resultText is what a student reads (contracts/attempts.md, "The message").
func resultText(series string, points, total int, passed bool) string {
	verdict := "لم تنجح هذه المرة"
	if passed {
		verdict = "ناجح"
	}
	return fmt.Sprintf("نتيجة اختبار «%s»\n%d من %d (%d%%) · %s", series, points, total, Percent(points, total), verdict)
}

// close writes down how a try ended (research R14).
func (n *Notices) close(ctx context.Context, held *notice, sending error) error {
	now := n.now()
	status, reason, tries, next := "sent", "", held.tries, now
	if sending != nil {
		why := telegram.ReasonOf(sending)
		switch why {
		case telegram.Network, telegram.SlowDown, telegram.BotRefused:
			// Telegram did not take it.
			status, reason, tries = "failed", string(why), tries+1
			if held.tries < len(again) {
				status, next = "waiting", now.Add(max(again[held.tries], telegram.RetryAfter(sending)))
			}
		case telegram.Unclear:
			status, reason = "unclear", reasonUnclear
		case telegram.ChatGone:
			status, reason = "failed", string(why)
		default:
			status, reason = "failed", reasonRefused
		}
	}
	err := pgx.BeginFunc(ctx, n.db, func(tx pgx.Tx) error {
		if reason == string(telegram.ChatGone) {
			// The student first and the message after it, like everywhere.
			if err := identity.DropChat(ctx, tx, held.accountID, held.chat, now); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `
			UPDATE exam_notices
			   SET status = $4, reason = NULLIF($5, ''), tries = $6, next_attempt_at = $7, claim = NULL, claimed_until = NULL,
			       begun_at = CASE WHEN $4 = 'waiting' THEN NULL ELSE begun_at END, sent_at = CASE WHEN $4 = 'sent' THEN $8::timestamptz END
			 WHERE attempt_id = $1::uuid AND release = $2 AND claim = $3`,
			held.attemptID, held.release, held.claim, status, reason, tries, next, now)
		return err
	})
	if err != nil {
		return failed("writing down a message", err)
	}
	return nil
}
