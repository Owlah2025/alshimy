package questions

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/email"
)

// Post is how answers go out by email.
type Post struct {
	Sender   email.Sender
	Renderer *email.Renderer
	// DailyLimit is how many emails the provider takes on one day, and 0 without a
	// limit.
	DailyLimit int64
}

// The names of Resend's errors that mean something of their own here.
const (
	codeDayOver    = "daily_quota_exceeded"
	codeMonthOver  = "monthly_quota_exceeded"
	codeKeyIsKnown = "invalid_idempotent_request"
)

// byEmail sends an answer. The key is that of the sending and the same at each
// try, so that the provider recognises an email that went out already (FR-025).
func (c *Courier) byEmail(ctx context.Context, next sending, answer bringing) outcome {
	letter := email.Answer{
		Recipient: answer.email, Code: answer.code, Text: answer.text, VoiceSec: answer.voiceSec, Page: trackPage(answer.track),
	}
	if answer.lesson != nil {
		letter.Lesson = &email.LinkedLesson{Title: answer.lesson.Title, Page: pageOf(*answer.lesson)}
		if answer.lesson.AtSec != nil {
			letter.Lesson.AtSec = *answer.lesson.AtSec
		}
	}
	message, err := c.post.Renderer.RenderAnswer(letter)
	if err != nil {
		return outcome{kind: refusedForGood, reason: reasonEmailRefused}
	}
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	_, err = c.post.Sender.Send(ctx, message, "alshimy-answer/"+next.id.String())
	return emailOutcome(err)
}

// emailOutcome reads the names and numbers of contracts/delivery.md out of an
// answer of the provider.
func emailOutcome(err error) outcome {
	if err == nil {
		return outcome{kind: delivered}
	}
	failure, known := email.AsSendFailure(err)
	switch {
	case !known:
		return outcome{kind: tryFailed, reason: reasonService}
	case failure.Code == codeKeyIsKnown:
		// The provider has sent this answer, and the email looks different now, for
		// example because the lesson has another title. A new key would send it twice.
		return outcome{kind: delivered}
	case failure.Code == codeDayOver, failure.Code == codeMonthOver:
		return outcome{kind: dayOver, reason: reasonDailyLimit}
	case failure.Status == http.StatusTooManyRequests:
		return outcome{kind: slowedDown, reason: reasonSlowDown, after: failure.RetryAfter}
	case failure.Status == http.StatusUnauthorized, failure.Status == http.StatusForbidden:
		return outcome{kind: tryFailed, reason: reasonEmailKey}
	case failure.Class == "network", failure.Class == "smtp_delivery":
		return outcome{kind: tryFailed, reason: reasonNetwork}
	case failure.Class == "timeout":
		return outcome{kind: tryFailed, reason: reasonTimeout}
	// The last two are answers that say nothing about the message.
	case failure.Transient(), failure.Class == "malformed_response", failure.Class == "redirect_refused":
		return outcome{kind: tryFailed, reason: reasonService}
	default:
		return outcome{kind: refusedForGood, reason: reasonEmailRefused}
	}
}

// pageOf is the path of a public lesson or lecture.
func pageOf(lesson LinkedLesson) string {
	switch {
	case lesson.Series != nil && lesson.Number != nil:
		return "/series/" + url.PathEscape(lesson.Series.Slug) + "/" + strconv.Itoa(*lesson.Number)
	case lesson.Slug != nil:
		return "/lectures/" + url.PathEscape(*lesson.Slug)
	default:
		return "/"
	}
}

// dayOfEmails is when the provider's day began: at midnight UTC.
func dayOfEmails(now time.Time) time.Time { return now.UTC().Truncate(24 * time.Hour) }

// nextDayOfEmails is a little after the provider's next midnight, so that a clock
// that is not quite right does not ask too early.
func nextDayOfEmails(now time.Time) time.Time {
	return dayOfEmails(now).Add(24*time.Hour + 5*time.Minute)
}

// sentSince counts the emails that the provider took since a time, which is this
// parameter of the statement: codes and answers together.
func sentSince(parameter string) string {
	return `(SELECT count(*) FROM transactional_email_deliveries WHERE accepted_at >= ` + parameter + `)
		     + (SELECT count(*) FROM answer_deliveries WHERE channel = 'email' AND sent_at >= ` + parameter + `)`
}

// EmailsOfADay is how much of the provider's day is used up.
type EmailsOfADay struct {
	// Sent are codes and answers.
	Sent int
	// Waiting are answers that this day has no room for.
	Waiting int
}

// EmailsToday counts for the board of the panel.
func EmailsToday(ctx context.Context, db *pgxpool.Pool, now time.Time) (EmailsOfADay, error) {
	var today EmailsOfADay
	if err := db.QueryRow(ctx, `
		SELECT `+sentSince("$1")+`,
		       (SELECT count(*) FROM answer_deliveries WHERE status = 'waiting' AND channel = 'email' AND reason = $2)`,
		dayOfEmails(now), reasonDailyLimit).Scan(&today.Sent, &today.Waiting); err != nil {
		return today, failed("counting the emails of today", err)
	}
	return today, nil
}

// emailsOpen says whether an answer may go out by email now. Codes come first, and
// the last emails of a day are kept for them (FR-026).
func (c *Courier) emailsOpen(ctx context.Context, now time.Time) (bool, error) {
	const due = `status = 'waiting' AND channel = 'email' AND next_attempt_at <= $1`
	var waiting bool
	if err := c.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM answer_deliveries WHERE `+due+`)`, now).Scan(&waiting); err != nil {
		return false, failed("looking for an answer", err)
	}
	if !waiting {
		return false, nil
	}
	var codeDue, paused bool
	var used int64
	if err := c.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM transactional_email_deliveries
		                WHERE provider = $2 AND status IN ('QUEUED', 'SENDING') AND next_attempt_at <= $1),
		       EXISTS (SELECT 1 FROM service_checks WHERE name = 'email' AND (detail->>'paused_until')::timestamptz > $1),
		       `+sentSince("$3"),
		now, c.post.Sender.Provider(), dayOfEmails(now)).Scan(&codeDue, &paused, &used); err != nil {
		return false, failed("counting the emails of today", err)
	}
	if limit := c.post.DailyLimit; paused || (limit > 0 && used >= limit-config.EmailsKeptForCodes) {
		// The panel says why they wait.
		if _, err := c.db.Exec(ctx, `UPDATE answer_deliveries SET reason = $2 WHERE `+due+` AND reason IS DISTINCT FROM $2`, now, reasonDailyLimit); err != nil {
			return false, failed("saying that the day is over", err)
		}
		return false, nil
	}
	return !codeDue, nil
}

// pauseEmails keeps every answer from asking the provider again today.
func (c *Courier) pauseEmails(ctx context.Context, now, until time.Time) error {
	if _, err := c.db.Exec(ctx, `
		INSERT INTO service_checks (name, ok, detail, checked_at) VALUES ('email', false, jsonb_build_object('paused_until', $2::text), $1)
		ON CONFLICT (name) DO UPDATE SET ok = false, detail = EXCLUDED.detail, checked_at = EXCLUDED.checked_at`,
		now, until.UTC().Format(time.RFC3339)); err != nil {
		return failed("pausing the emails", err)
	}
	return nil
}

// emailsWork ends a pause that is over, once an email went out again.
func (c *Courier) emailsWork(ctx context.Context, now time.Time) error {
	if _, err := c.db.Exec(ctx, `
		UPDATE service_checks SET ok = true, detail = '{}', checked_at = $1
		 WHERE name = 'email' AND NOT ok AND (detail->>'paused_until')::timestamptz <= $1`, now); err != nil {
		return failed("ending the pause of the emails", err)
	}
	return nil
}
