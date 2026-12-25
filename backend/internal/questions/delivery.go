package questions

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// lease is how long a sending belongs to the worker that took it.
	lease = 5 * time.Minute
	// callLimit is for one call to a service. A worker that is told to stop ends
	// it first.
	callLimit = 20 * time.Second
	// slowAtMost is how long a service may ask us to slow down before that counts
	// as a failed try.
	slowAtMost = 24 * time.Hour
)

// pauses are the times between a failed try and the next one. After the fourth
// failed try nothing more happens by itself (BR-N6).
var pauses = [...]time.Duration{5 * time.Minute, 30 * time.Minute, 3 * time.Hour}

// Why a sending did not end well: the list of contracts/delivery.md, which the
// database knows too. No text of a service is ever stored.
const (
	reasonNetwork      = "network"
	reasonTimeout      = "timeout"
	reasonService      = "service"
	reasonEmailRefused = "email_refused"
	reasonEmailKey     = "email_key"
	reasonDailyLimit   = "daily_limit"
	reasonSlowDown     = "slow_down"
	reasonChatGone     = "chat_gone"
	reasonVoiceRefused = "voice_refused"
	reasonBotRefused   = "bot_refused"
	reasonUnclear      = "unclear"
)

// Courier brings sent answers to their askers, one at a time (FR-023). Several
// may work side by side: a sending belongs to who holds its claim.
type Courier struct {
	db    *pgxpool.Pool
	links *Links
	post  *Post
	chats *Chats
	// between is the pause between two parts of one answer.
	between time.Duration
	// clock is PostgreSQL's, which all workers share.
	clock func(ctx context.Context) (time.Time, error)
}

// NewCourier needs a way to bring something. Without emails post is nil, and
// without a bot chats is.
func NewCourier(db *pgxpool.Pool, links *Links, post *Post, chats *Chats) (*Courier, error) {
	if db == nil || links == nil {
		return nil, errors.New("questions: a courier needs a database and the key of the links")
	}
	if (post == nil && chats == nil) || (post != nil && (post.Sender == nil || post.Renderer == nil || post.DailyLimit < 0)) ||
		(chats != nil && (chats.Bot == nil || chats.Recordings == nil || chats.PublicOrigin == "")) {
		return nil, errors.New("questions: a courier needs a way to send")
	}
	return &Courier{db: db, links: links, post: post, chats: chats, between: betweenParts, clock: func(ctx context.Context) (time.Time, error) {
		var now time.Time
		if err := db.QueryRow(ctx, "SELECT now()").Scan(&now); err != nil {
			return time.Time{}, failed("asking for the time", err)
		}
		return now, nil
	}}, nil
}

// sending is a row of answer_deliveries that this worker holds.
type sending struct {
	id, question, claim uuid.UUID
	revision, tries     int
	way                 Channel
	createdAt           time.Time
	// done is how many parts are in the chat. begun: another one was on its way and
	// nobody knows its end. repeated: one was sent again already.
	done            int
	begun, repeated bool
}

const sendingColumns = `id, question_id, claim, revision, attempts, channel, created_at, parts_done, part_begun_at IS NOT NULL, repeated`

func (s *sending) fields() []any {
	return []any{&s.id, &s.question, &s.claim, &s.revision, &s.tries, &s.way, &s.createdAt, &s.done, &s.begun, &s.repeated}
}

// outcome is how one try ended.
type outcome struct {
	kind   kind
	reason string
	// after is when the service wants to be asked again.
	after time.Duration
}

type kind int

const (
	delivered kind = iota
	// stopped: there is nothing to bring any more.
	stopped
	// tryFailed: another try may do better.
	tryFailed
	// refusedForGood: another try would be refused as well.
	refusedForGood
	// slowedDown and dayOver are no failures. The answer only waits (FR-026).
	slowedDown
	dayOver
	// unclear: nobody knows whether the last part is in the chat.
	unclear
	// leftOff: the worker stops between two parts, and the next one goes on.
	leftOff
	// takenAway: the sending belongs to somebody else, or is over.
	takenAway
)

// Deliver brings the oldest answer that is due, and says whether there was one.
func (c *Courier) Deliver(ctx context.Context) (bool, error) {
	now, err := c.clock(ctx)
	if err != nil {
		return false, err
	}
	if err := c.releaseLate(ctx, now); err != nil {
		return false, err
	}
	ways, err := c.openWays(ctx, now)
	if err != nil || len(ways) == 0 {
		return false, err
	}
	next, found, err := c.take(ctx, now, ways)
	if err != nil || !found {
		return false, err
	}
	// A worker that stops does not cut the call: nobody would know whether the
	// answer went out.
	stopping := ctx.Done()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lease)
	defer cancel()
	end, err := c.bring(ctx, stopping, next)
	if err != nil || end.kind == takenAway {
		return true, err
	}
	if now, err = c.clock(ctx); err != nil {
		return true, err
	}
	return true, c.close(ctx, next, end, now)
}

// releaseLate ends what a worker held for too long: it was killed, or it is still
// waiting. That is a failed try, and when the worker comes back it changes nothing.
func (c *Courier) releaseLate(ctx context.Context, now time.Time) error {
	rows, err := c.db.Query(ctx, `SELECT `+sendingColumns+` FROM answer_deliveries WHERE status = 'sending' AND claimed_until <= $1`, now)
	if err != nil {
		return failed("looking for late sendings", err)
	}
	late, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sending, error) {
		var one sending
		return one, row.Scan(one.fields()...)
	})
	if err != nil {
		return failed("looking for late sendings", err)
	}
	for _, one := range late {
		end := outcome{kind: tryFailed, reason: reasonTimeout}
		if one.begun {
			end = outcome{kind: unclear, reason: reasonUnclear}
		}
		if err := c.close(ctx, one, end, now); err != nil {
			return err
		}
	}
	return nil
}

// openWays are the ways by which something can go out now.
func (c *Courier) openWays(ctx context.Context, now time.Time) ([]string, error) {
	var ways []string
	bot, err := c.botOpen(ctx, now)
	if err != nil {
		return nil, err
	}
	if bot {
		ways = append(ways, string(ByTelegram))
	}
	if c.post == nil {
		return ways, nil
	}
	email, err := c.emailsOpen(ctx, now)
	if err != nil {
		return nil, err
	}
	if email {
		ways = append(ways, string(ByEmail))
	}
	return ways, nil
}

// take gives this worker the sending that waits longest.
func (c *Courier) take(ctx context.Context, now time.Time, ways []string) (sending, bool, error) {
	var next sending
	err := c.db.QueryRow(ctx, `
		UPDATE answer_deliveries SET status = 'sending', claim = gen_random_uuid(), claimed_until = $2
		 WHERE id = (SELECT id FROM answer_deliveries
		              WHERE status = 'waiting' AND next_attempt_at <= $1 AND channel = ANY($3)
		              ORDER BY created_at, id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+sendingColumns, now, now.Add(lease), ways).Scan(next.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return sending{}, false, nil
	}
	if err != nil {
		return sending{}, false, failed("taking a sending", err)
	}
	return next, true, nil
}

// bringing is what a sending brings, as it is now.
type bringing struct {
	code, email, text string
	voiceSec          int
	lesson            *LinkedLesson
	// track is the token of the private page.
	track string
	// chat is 0 without one.
	chat        int64
	voiceFolder string
}

// bring sends one answer. Its error is one of the database, and then the sending
// stays this worker's until its time is over.
func (c *Courier) bring(ctx context.Context, stopping <-chan struct{}, next sending) (outcome, error) {
	answer, found, err := c.read(ctx, next)
	if err != nil {
		return outcome{}, err
	}
	if !found {
		return outcome{kind: stopped}, nil
	}
	if next.way == ByTelegram {
		return c.byTelegram(ctx, stopping, next, answer)
	}
	return c.byEmail(ctx, next, answer), nil
}

// read finds nothing when the details of the asker were deleted, or the answer was
// changed: then another sending brings it.
func (c *Courier) read(ctx context.Context, next sending) (bringing, bool, error) {
	var (
		answer                               bringing
		stored                               []byte
		lesson                               LinkedLesson
		lessonTitle, seriesTitle, seriesSlug *string
	)
	err := c.db.QueryRow(ctx, `
		SELECT q.code, q.email, q.track_hash, COALESCE(q.telegram_chat_id, 0), a.body, COALESCE(v.duration_sec, 0), COALESCE(v.voice_folder, ''),
		       i.title, sr.title, sr.slug, i.number, i.slug, a.item_at_sec
		  FROM questions q
		  JOIN answers a ON a.question_id = q.id
		  LEFT JOIN media_asset_versions v ON v.id = a.voice_version_id
		  LEFT JOIN public_items i ON i.id = a.item_id
		  LEFT JOIN public_series sr ON sr.id = i.series_id
		 WHERE q.id = $1 AND q.status = 'answered' AND q.personal_deleted_at IS NULL
		   AND a.sent_at IS NOT NULL AND a.revision = $2`, next.question, next.revision).Scan(
		&answer.code, &answer.email, &stored, &answer.chat, &answer.text, &answer.voiceSec, &answer.voiceFolder,
		&lessonTitle, &seriesTitle, &seriesSlug, &lesson.Number, &lesson.Slug, &lesson.AtSec)
	if errors.Is(err, pgx.ErrNoRows) {
		return bringing{}, false, nil
	}
	if err != nil {
		return bringing{}, false, failed("reading an answer", err)
	}
	if lessonTitle != nil {
		lesson.Title = *lessonTitle
		if seriesTitle != nil && seriesSlug != nil {
			lesson.Series = &LinkedSeries{Title: *seriesTitle, Slug: *seriesSlug}
		}
		answer.lesson = &lesson
	}
	if answer.track, err = openingLink(ctx, c.db, c.links, next.question, stored); err != nil {
		return bringing{}, false, err
	}
	return answer, true, nil
}

// close stores how a try ended. It does nothing when the claim is not ours any
// more: another worker has the sending, or the answer was changed.
func (c *Courier) close(ctx context.Context, held sending, end outcome, now time.Time) error {
	var (
		status = DeliveryWaiting
		next   = now
		tries  int
		sentAt *time.Time
		// Of Telegram: the parts that arrived with this end, and one that has to be
		// sent again.
		parts    int
		repeated bool
	)
	if end.kind == slowedDown && now.Sub(held.createdAt) >= slowAtMost {
		end.kind = tryFailed
	}
	switch end.kind {
	case delivered:
		status, sentAt = DeliverySent, &now
		if held.way == ByTelegram {
			parts = 1
		}
	case stopped:
		status = "cancelled"
	case refusedForGood:
		status, tries = DeliveryFailed, 1
	case tryFailed:
		tries = 1
		if held.tries < len(pauses) {
			next = now.Add(pauses[held.tries])
		} else {
			status = DeliveryFailed
		}
	case slowedDown:
		next = now.Add(max(end.after, time.Second))
	case dayOver:
		next = nextDayOfEmails(now)
		if err := c.pauseEmails(ctx, now, next); err != nil {
			return err
		}
	case unclear:
		// Once more, and never twice more: then an admin decides.
		if held.repeated {
			status = DeliveryFailed
		} else {
			repeated, next = true, now.Add(againAfter)
		}
	}
	err := pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) error {
		ended, err := tx.Exec(ctx, `
			UPDATE answer_deliveries
			   SET status = $3, reason = NULLIF($4, ''), attempts = attempts + $5, next_attempt_at = $6, sent_at = $7,
			       claim = NULL, claimed_until = NULL, part_begun_at = NULL, parts_done = parts_done + $8, repeated = repeated OR $9
			 WHERE id = $1 AND claim = $2`, held.id, held.claim, status, end.reason, tries, next, sentAt, parts, repeated)
		if err != nil || ended.RowsAffected() == 0 || held.way != ByTelegram || status != DeliveryFailed || end.kind == unclear {
			return err
		}
		// What Telegram did not take goes by email (FR-024).
		_, err = tx.Exec(ctx, `
			INSERT INTO answer_deliveries (question_id, revision, channel, next_attempt_at, created_at) VALUES ($1, $2, 'email', $3, $3)`,
			held.question, held.revision, now)
		return err
	})
	if err != nil {
		return failed("storing how a sending ended", err)
	}
	if end.kind == delivered && held.way == ByEmail {
		return c.emailsWork(ctx, now)
	}
	return nil
}
