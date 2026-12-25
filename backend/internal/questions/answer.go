package questions

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/admin"
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// Who may read an answer (BR-N3).
const (
	ForAsker    = "private"
	Publishable = "publishable"
)

const (
	maxAnswer = 10000
	// ownerQuestion is who a recording belongs to, from the first draft on.
	ownerQuestion = "QUESTION"
)

var (
	// ErrAnswerEmpty is an answer without text, recording and lesson (BR-N2).
	ErrAnswerEmpty = errors.New("questions: the answer has no part")
	// ErrPrivateStays refuses to make an answer publishable that was sent to the
	// asker alone (BR-N4).
	ErrPrivateStays = errors.New("questions: a private answer stays private")
)

// Draft is an answer as the page has it.
type Draft struct {
	Text       string
	VoiceID    *string
	ItemID     *string
	ItemAtSec  *int
	Visibility string
}

// parts are what an answer is made of.
type parts struct {
	text        string
	voice, item *uuid.UUID
	at          *int
	visibility  string
}

func (p parts) empty() bool { return p.text == "" && p.voice == nil && p.item == nil }

func (p parts) equal(q parts) bool {
	return p.text == q.text && same(p.voice, q.voice) && same(p.item, q.item) && same(p.at, q.at) && p.visibility == q.visibility
}

func (d Draft) clean() (parts, error) {
	var refused FieldErrors
	refuse := func(field, code string) { refused = append(refused, content.FieldError{Field: field, Code: code}) }
	kept := parts{text: plainText(d.Text), at: d.ItemAtSec, visibility: d.Visibility}
	if utf8.RuneCountInString(kept.text) > maxAnswer {
		refuse("text", content.CodeTooLong)
	}
	for _, reference := range []struct {
		field, code string
		sent        *string
		kept        **uuid.UUID
	}{
		{"voice_id", content.CodeFileNotReady, d.VoiceID, &kept.voice},
		{"item_id", content.CodeUnknown, d.ItemID, &kept.item},
	} {
		if reference.sent == nil {
			continue
		}
		if id, ok := hyphenated(*reference.sent); ok {
			*reference.kept = &id
		} else {
			refuse(reference.field, reference.code)
		}
	}
	if d.ItemAtSec != nil && (d.ItemID == nil || *d.ItemAtSec < 0) {
		refuse("item_at_sec", content.CodeInvalid)
	}
	switch d.Visibility {
	case ForAsker, Publishable:
	case "":
		refuse("visibility", content.CodeRequired)
	default:
		refuse("visibility", content.CodeInvalid)
	}
	if len(refused) > 0 {
		return parts{}, refused
	}
	return kept, nil
}

// held is a question that one change has for itself.
type held struct {
	id           uuid.UUID
	code, status string
	version      int
	category     *uuid.UUID
	published    bool
	// reachable: the details of the asker are still there.
	reachable bool
	// answer is the draft or the sent answer, and nil without one.
	answer *parts
}

// hold locks the question. Every change of an answer begins here, so two admins
// who press in one moment come one after the other, and the second finds what the
// first left.
func hold(ctx context.Context, tx pgx.Tx, id string) (held, error) {
	key, known := hyphenated(id)
	if !known {
		return held{}, content.ErrNotFound
	}
	question := held{id: key}
	err := tx.QueryRow(ctx, `
		SELECT code, status, version, category_id, published_at IS NOT NULL, personal_deleted_at IS NULL
		  FROM questions WHERE id = $1 FOR UPDATE`, key).Scan(
		&question.code, &question.status, &question.version, &question.category, &question.published, &question.reachable)
	if errors.Is(err, pgx.ErrNoRows) {
		return held{}, content.ErrNotFound
	}
	if err != nil {
		return held{}, failed("holding a question", err)
	}
	var answer parts
	err = tx.QueryRow(ctx, `
		SELECT body, voice_version_id, item_id, item_at_sec, visibility FROM answers WHERE question_id = $1`, key).Scan(
		&answer.text, &answer.voice, &answer.item, &answer.at, &answer.visibility)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return held{}, failed("reading the answer", err)
	default:
		question.answer = &answer
	}
	return question, nil
}

// allows refuses a change in another state before it looks at the version, so
// that nobody is told to load the page again for something that is over.
func (h held) allows(version int, states ...string) error {
	if !slices.Contains(states, h.status) {
		return content.ErrStateTransition
	}
	if h.version != version {
		return content.ErrEditConflict
	}
	return nil
}

// changeOne runs one change of a question in these states and gives the question
// as it is afterwards.
func (s *Service) changeOne(ctx context.Context, actor content.Actor, id string, version int, states []string,
	change func(tx pgx.Tx, question held) error,
) (Question, error) {
	var after Question
	if err := s.write(ctx, func(tx pgx.Tx) error {
		question, err := hold(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := question.allows(version, states...); err != nil {
			return err
		}
		if err := change(tx, question); err != nil {
			return err
		}
		after, err = readQuestion(ctx, tx, actor.AccountID, question.id)
		return err
	}); err != nil {
		return Question{}, err
	}
	return after, nil
}

var (
	notFinished  = []string{StatusReceived, StatusInProgress}
	onlyAnswered = []string{StatusAnswered}
)

// update counts a change of a question, and writes the columns that it changes.
// Their values are $3 and so on.
func (s *Service) update(ctx context.Context, tx pgx.Tx, question held, set string, args ...any) error {
	if set != "" {
		set = `, ` + set
	}
	if _, err := tx.Exec(ctx, `UPDATE questions SET version = version + 1, updated_at = $2`+set+` WHERE id = $1`,
		append([]any{question.id, s.now()}, args...)...); err != nil {
		return failed("changing a question", err)
	}
	return nil
}

// audit says who did what to which question. details never hold a word of the
// question, the answer or the asker: the audit log cannot be changed (FR-017).
func (s *Service) audit(ctx context.Context, tx pgx.Tx, actor content.Actor, action string, question held, details map[string]any) error {
	metadata := map[string]any{"code": question.code}
	for name, value := range details {
		metadata[name] = value
	}
	revision := question.version + 1
	event := admin.AuditEvent{
		ActorAccountID: &actor.AccountID, ActorRole: "ADMIN", ActorDescriptor: actor.AccountID,
		Action: action, Module: admin.AuditModuleQuestions, TargetType: "QUESTION", TargetID: question.id.String(),
		TargetRevision: &revision, Reason: "Changed in the admin area", Metadata: metadata,
	}
	if actor.CorrelationID != "" {
		event.CorrelationID = &actor.CorrelationID
	}
	if err := admin.WriteAuditEvent(ctx, tx, event); err != nil {
		return failed("writing the audit log", err)
	}
	return nil
}

// SaveDraft keeps an answer that is not sent yet (FR-013). An empty one throws the
// draft away. It is refused for every question that was answered or closed: the
// asker and the visitors read the same row.
func (s *Service) SaveDraft(ctx context.Context, actor content.Actor, id string, version int, draft Draft) (Question, error) {
	kept, err := draft.clean()
	if err != nil {
		return Question{}, err
	}
	return s.changeOne(ctx, actor, id, version, notFinished, func(tx pgx.Tx, question held) error {
		if kept.empty() {
			if question.answer == nil {
				return nil
			}
			if err := s.throwAway(ctx, tx, question); err != nil {
				return err
			}
			if err := s.update(ctx, tx, question, `status = 'received'`); err != nil {
				return err
			}
			return s.audit(ctx, tx, actor, "QUESTION_DRAFT_DISCARDED", question, nil)
		}
		if question.answer != nil && question.answer.equal(kept) {
			return nil
		}
		if err := s.storeUnsent(ctx, tx, actor, question, kept, linkedItem(question.answer)); err != nil {
			return err
		}
		if err := s.update(ctx, tx, question, `status = 'in_progress'`); err != nil {
			return err
		}
		// Only the beginning is written down. A draft is saved every two seconds
		// while somebody writes, and the audit log can only grow.
		if question.answer != nil {
			return nil
		}
		return s.audit(ctx, tx, actor, "QUESTION_DRAFT_STARTED", question, nil)
	})
}

// Send answers a question: the answer and its delivery are there together or not
// at all (FR-012, FR-014, FR-023).
func (s *Service) Send(ctx context.Context, actor content.Actor, id string, version int, draft Draft) (Question, error) {
	kept, err := draft.clean()
	if err != nil {
		return Question{}, err
	}
	return s.changeOne(ctx, actor, id, version, notFinished, func(tx pgx.Tx, question held) error {
		if kept.empty() {
			return ErrAnswerEmpty
		}
		// The lesson has to be public now, also when the draft had it before.
		if err := s.storeUnsent(ctx, tx, actor, question, kept, nil); err != nil {
			return err
		}
		now := s.now()
		if _, err := tx.Exec(ctx, `UPDATE answers SET sent_by = $2::uuid, sent_at = $3 WHERE question_id = $1 AND sent_at IS NULL`,
			question.id, actor.AccountID, now); err != nil {
			return failed("sending", err)
		}
		if err := s.update(ctx, tx, question, `status = 'answered', finished_at = $3`, now); err != nil {
			return err
		}
		way, err := s.deliver(ctx, tx, question)
		if err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "QUESTION_ANSWERED", question, map[string]any{"channel": way, "visibility": kept.visibility})
	})
}

// Change corrects a sent answer, and is the only way to do so (FR-015, BR-N7).
// What was published is taken back, because nobody has read the new words for
// everybody yet (Q9). It is sent again when the admin wants it, and when the old
// one was still on its way.
func (s *Service) Change(ctx context.Context, actor content.Actor, id string, version int, draft Draft, resend bool) (Question, error) {
	kept, err := draft.clean()
	if err != nil {
		return Question{}, err
	}
	return s.changeOne(ctx, actor, id, version, onlyAnswered, func(tx pgx.Tx, question held) error {
		before := question.answer
		switch {
		case before == nil:
			return failed("reading the answer", pgx.ErrNoRows)
		case kept.empty():
			return ErrAnswerEmpty
		case before.visibility == ForAsker && kept.visibility == Publishable:
			return ErrPrivateStays
		case resend && !question.reachable:
			return content.ErrStateTransition
		case before.equal(kept) && resend:
			return s.sendAgain(ctx, tx, actor, question)
		case before.equal(kept):
			return nil
		}
		if err := checkLesson(ctx, tx, kept, before.item); err != nil {
			return err
		}
		if err := s.swapRecording(ctx, tx, question, before.voice, kept.voice); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE answers SET body = $2, voice_version_id = $3, item_id = $4, item_at_sec = $5, visibility = $6,
			       edited_at = $7, revision = revision + 1
			 WHERE question_id = $1 AND sent_at IS NOT NULL`,
			question.id, kept.text, kept.voice, kept.item, kept.at, kept.visibility, s.now()); err != nil {
			return failed("changing an answer", err)
		}
		if err := s.takeBack(ctx, tx, question); err != nil {
			return err
		}
		if err := s.update(ctx, tx, question, unpublished); err != nil {
			return err
		}
		stopped, err := tx.Exec(ctx, `
			UPDATE answer_deliveries SET status = 'cancelled', claim = NULL, claimed_until = NULL
			 WHERE question_id = $1 AND status IN ('waiting', 'sending')`, question.id)
		if err != nil {
			return failed("stopping a sending", err)
		}
		details := map[string]any{"visibility": kept.visibility, "taken_back": question.published}
		if resend || stopped.RowsAffected() > 0 {
			way, err := s.deliver(ctx, tx, question)
			if err != nil {
				return err
			}
			details["channel"] = way
		}
		return s.audit(ctx, tx, actor, "QUESTION_ANSWER_CHANGED", question, details)
	})
}

// SendAgain delivers the current answer once more, by the way that is right now
// (FR-024).
func (s *Service) SendAgain(ctx context.Context, actor content.Actor, id string, version int) (Question, error) {
	return s.changeOne(ctx, actor, id, version, onlyAnswered, func(tx pgx.Tx, question held) error {
		return s.sendAgain(ctx, tx, actor, question)
	})
}

func (s *Service) sendAgain(ctx context.Context, tx pgx.Tx, actor content.Actor, question held) error {
	var running bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM answer_deliveries WHERE question_id = $1 AND status IN ('waiting', 'sending'))`,
		question.id).Scan(&running); err != nil {
		return failed("looking for a sending", err)
	}
	if running || !question.reachable {
		return content.ErrStateTransition
	}
	if err := s.update(ctx, tx, question, ""); err != nil {
		return err
	}
	way, err := s.deliver(ctx, tx, question)
	if err != nil {
		return err
	}
	return s.audit(ctx, tx, actor, "QUESTION_ANSWER_SENT_AGAIN", question, map[string]any{"channel": way})
}

// deliver writes a sending of the answer as it is now. The worker does the rest.
// Telegram is the way only when the asker chose it and pressed Start, and while
// there is a bot (BR-Q7).
func (s *Service) deliver(ctx context.Context, tx pgx.Tx, question held) (Channel, error) {
	var way Channel
	if err := tx.QueryRow(ctx, `
		INSERT INTO answer_deliveries (question_id, revision, channel, next_attempt_at, created_at)
		SELECT q.id, a.revision,
		       CASE WHEN q.channel = 'telegram' AND q.telegram_chat_id IS NOT NULL AND `+botName+` IS NOT NULL
		            THEN 'telegram' ELSE 'email' END, $2, $2
		  FROM questions q JOIN answers a ON a.question_id = q.id JOIN site_settings ON site_settings.id = 1
		 WHERE q.id = $1
		RETURNING channel`, question.id, s.now()).Scan(&way); err != nil {
		return "", failed("writing a sending", err)
	}
	return way, nil
}

// storeUnsent writes a draft. Every statement about it names sent_at as well: the
// lock says that nobody sent it meanwhile, and the row says so itself.
func (s *Service) storeUnsent(ctx context.Context, tx pgx.Tx, actor content.Actor, question held, kept parts, linked *uuid.UUID) error {
	if err := checkLesson(ctx, tx, kept, linked); err != nil {
		return err
	}
	var recording *uuid.UUID
	if question.answer != nil {
		recording = question.answer.voice
	}
	if err := s.swapRecording(ctx, tx, question, recording, kept.voice); err != nil {
		return err
	}
	stored, err := tx.Exec(ctx, `
		INSERT INTO answers AS a (question_id, body, voice_version_id, item_id, item_at_sec, visibility, drafted_by, drafted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7::uuid, $8)
		ON CONFLICT (question_id) DO UPDATE SET body = $2, voice_version_id = $3, item_id = $4, item_at_sec = $5, visibility = $6
		 WHERE a.sent_at IS NULL`,
		question.id, kept.text, kept.voice, kept.item, kept.at, kept.visibility, actor.AccountID, s.now())
	if err != nil {
		return failed("saving a draft", err)
	}
	if stored.RowsAffected() != 1 {
		return content.ErrStateTransition
	}
	return nil
}

// throwAway removes a draft with its recording.
func (s *Service) throwAway(ctx context.Context, tx pgx.Tx, question held) error {
	if question.answer == nil {
		return nil
	}
	if err := s.swapRecording(ctx, tx, question, question.answer.voice, nil); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM answers WHERE question_id = $1 AND sent_at IS NULL`, question.id); err != nil {
		return failed("throwing a draft away", err)
	}
	return nil
}

func linkedItem(answer *parts) *uuid.UUID {
	if answer == nil {
		return nil
	}
	return answer.item
}

// checkLesson lets an answer link only what a visitor can open (FR-012), and only
// a minute that the lesson has. A lesson that the answer had already may stay
// when it was hidden since: the page of the asker leaves it out by itself.
func checkLesson(ctx context.Context, tx pgx.Tx, kept parts, linked *uuid.UUID) error {
	if kept.item == nil {
		return nil
	}
	var public bool
	var length *int
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM public_items p WHERE p.id = i.id),
		       GREATEST(i.duration_sec, y.duration_sec, ((v.trusted_duration_ms + 500) / 1000)::int)
		  FROM items i
		  LEFT JOIN youtube_videos y ON y.youtube_video_id = i.youtube_video_id
		  LEFT JOIN media_asset_versions v ON v.id = i.video_asset_id
		 WHERE i.id = $1`, *kept.item).Scan(&public, &length)
	switch {
	case errors.Is(err, pgx.ErrNoRows), err == nil && !public && !same(kept.item, linked):
		return FieldErrors{{Field: "item_id", Code: content.CodeUnknown}}
	case err != nil:
		return failed("looking for a lesson", err)
	case kept.at != nil && length != nil && *kept.at > *length:
		return FieldErrors{{Field: "item_at_sec", Code: content.CodeInvalid}}
	}
	return nil
}

// swapRecording makes a recording the question's own, and lets go of the one
// before. A draft takes it at once: the job for files without an owner deletes
// what nobody took for 30 days (data-model.md).
func (s *Service) swapRecording(ctx context.Context, tx pgx.Tx, question held, before, after *uuid.UUID) error {
	if same(before, after) {
		return nil
	}
	if after != nil {
		if _, err := media.AttachTx(ctx, tx, after.String(), media.KindVoice, ownerQuestion, question.id.String()); errors.Is(err, media.ErrNotAttachable) {
			return FieldErrors{{Field: "voice_id", Code: content.CodeFileNotReady}}
		} else if err != nil {
			return failed("taking a recording", err)
		}
	}
	if before != nil {
		if err := media.RetireTx(ctx, tx, s.now(), before.String()); err != nil {
			return failed("letting a recording go", err)
		}
	}
	return nil
}

// unpublished are the columns of a question that visitors do not see. Its number
// and its wording stay for the next time.
const unpublished = `published_at = NULL, published_by = NULL, featured_at = NULL, public_voice_key = NULL`

// takeBack releases the public copy of a published recording. The worker deletes
// the file, and keeps its key until that is confirmed (FR-034). The columns of the
// question are the caller's, in the same transaction.
func (s *Service) takeBack(ctx context.Context, tx pgx.Tx, question held) error {
	if !question.published {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE public_voice_copies SET released_at = $2
		 WHERE released_at IS NULL AND key = (SELECT public_voice_key FROM questions WHERE id = $1)`,
		question.id, s.now()); err != nil {
		return failed("releasing a public recording", err)
	}
	return nil
}
