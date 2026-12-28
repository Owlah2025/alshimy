package questions

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// recordingFile is a recorded answer for browsers, in the folder of its version.
const recordingFile = "answer.mp3"

// ErrNoQuestion is a link that opens nothing: a wrong one, half of one, or one of
// a question that was deleted. Nobody learns which.
var ErrNoQuestion = errors.New("questions: no question has this link")

// Recordings opens a file of the private storage, whole and with its length.
type Recordings interface {
	OpenObject(ctx context.Context, key string) (io.ReadCloser, int64, error)
}

// Storage has the recordings, and makes the copy of one that everybody hears.
type Storage interface {
	Recordings
	CopyAnswerToPublic(ctx context.Context, privateKey, publicKey string) error
}

// Tracked is a question as its asker sees it. It has neither the address nor the
// name: whoever got the link by mistake would read them (FR-010).
type Tracked struct {
	Code        string           `json:"code"`
	Status      string           `json:"status"`
	ReceivedAt  time.Time        `json:"received_at"`
	Question    string           `json:"question"`
	Category    *Term            `json:"category"`
	Channel     Channel          `json:"channel"`
	Telegram    *TelegramLink    `json:"telegram"`
	CloseReason *string          `json:"close_reason"`
	Answer      *TrackedAnswer   `json:"answer"`
	Delivery    *TrackedDelivery `json:"delivery"`
}

// TelegramLink says whether the asker pressed Start. URL opens the bot, and is
// there only while pressing it would still do something.
type TelegramLink struct {
	Linked bool    `json:"linked"`
	URL    *string `json:"url"`
}

// TrackedAnswer is a sent answer. A draft is none.
type TrackedAnswer struct {
	AnsweredAt time.Time     `json:"answered_at"`
	EditedAt   *time.Time    `json:"edited_at"`
	Text       *string       `json:"text"`
	Voice      *Voice        `json:"voice"`
	Lesson     *LinkedLesson `json:"lesson"`
	// LessonGone: a lesson was linked, and visitors cannot open it now.
	LessonGone bool `json:"lesson_gone"`
}

// Voice is a recorded answer. Its file is private, so it has no address.
type Voice struct {
	DurationSec int `json:"duration_sec"`
}

// LinkedLesson is a public lesson or lecture, from the second that was chosen.
type LinkedLesson struct {
	Title  string        `json:"title"`
	Series *LinkedSeries `json:"series"`
	Number *int          `json:"number"`
	Slug   *string       `json:"slug"`
	AtSec  *int          `json:"at_sec"`
}

// LinkedSeries is the series of a linked lesson.
type LinkedSeries struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
}

// How far an answer is on its way.
const (
	DeliveryWaiting = "waiting"
	DeliverySent    = "sent"
	DeliveryFailed  = "failed"
)

// TrackedDelivery is the last sending. Its channel can be email although Telegram
// was chosen.
type TrackedDelivery struct {
	Channel Channel `json:"channel"`
	State   string  `json:"state"`
}

// Track is the question of a private link.
func (s *Service) Track(ctx context.Context, token string) (Tracked, error) {
	if !ValidTrack(token) {
		return Tracked{}, ErrNoQuestion
	}
	var (
		question                             Tracked
		id                                   uuid.UUID
		start                                []byte
		linked, lessonLinked                 bool
		category, categorySlug               *string
		answeredAt                           *time.Time
		answer                               TrackedAnswer
		text                                 *string
		voiceSec                             *int
		lesson                               LinkedLesson
		lessonTitle, seriesTitle, seriesSlug *string
		deliveryChannel, deliveryStatus, bot *string
	)
	err := s.db.QueryRow(ctx, `
		SELECT q.id, q.code, q.status, q.created_at, q.body, c.name, c.slug, q.channel,
		       q.start_hash, q.telegram_linked_at IS NOT NULL, `+botName+`, q.close_reason,
		       a.sent_at, a.edited_at, NULLIF(a.body, ''), v.duration_sec,
		       -- A lesson that is deleted for good leaves nothing but its minute, or an
		       -- answer without any part, which nobody can send.
		       a.question_id IS NOT NULL AND (a.item_id IS NOT NULL OR a.item_at_sec IS NOT NULL
		           OR (a.body = '' AND a.voice_version_id IS NULL)),
		       i.title, sr.title, sr.slug, i.number, i.slug, a.item_at_sec,
		       d.channel, d.status
		  FROM questions q
		  JOIN site_settings ON site_settings.id = 1
		  LEFT JOIN categories c ON c.id = q.category_id AND `+publicCategory+`
		  LEFT JOIN answers a ON a.question_id = q.id AND q.status = 'answered' AND a.sent_at IS NOT NULL
		  LEFT JOIN media_asset_versions v ON v.id = a.voice_version_id
		  LEFT JOIN public_items i ON i.id = a.item_id
		  LEFT JOIN public_series sr ON sr.id = i.series_id
		  LEFT JOIN LATERAL (
		       SELECT channel, status FROM answer_deliveries
		        WHERE question_id = q.id AND status <> 'cancelled'
		        ORDER BY created_at DESC, id DESC LIMIT 1) d ON true
		 WHERE q.track_hash = $1`, Digest(token)).Scan(
		&id, &question.Code, &question.Status, &question.ReceivedAt, &question.Question, &category, &categorySlug, &question.Channel,
		&start, &linked, &bot, &question.CloseReason,
		&answeredAt, &answer.EditedAt, &text, &voiceSec, &lessonLinked,
		&lessonTitle, &seriesTitle, &seriesSlug, &lesson.Number, &lesson.Slug, &lesson.AtSec,
		&deliveryChannel, &deliveryStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tracked{}, ErrNoQuestion
	}
	if err != nil {
		return Tracked{}, failed("opening a link", err)
	}

	if category != nil && categorySlug != nil {
		question.Category = &Term{Name: *category, Slug: *categorySlug}
	}
	if question.Channel == ByTelegram && bot != nil {
		question.Telegram = &TelegramLink{Linked: linked}
		// After a change of the key the computed word is not the stored one, and the
		// bot would not know it (research R4).
		if word := s.links.Start(id); !linked && bytes.Equal(Digest(word), start) {
			address := "https://t.me/" + url.PathEscape(*bot) + "?start=" + word
			question.Telegram.URL = &address
		}
	}
	if answeredAt != nil {
		answer.AnsweredAt, answer.Text = *answeredAt, text
		if voiceSec != nil {
			answer.Voice = &Voice{DurationSec: *voiceSec}
		}
		if lessonTitle != nil {
			lesson.Title = *lessonTitle
			if seriesTitle != nil && seriesSlug != nil {
				lesson.Series = &LinkedSeries{Title: *seriesTitle, Slug: *seriesSlug}
			}
			answer.Lesson = &lesson
		}
		answer.LessonGone = lessonLinked && answer.Lesson == nil
		question.Answer = &answer
	}
	if deliveryChannel != nil && deliveryStatus != nil {
		state := *deliveryStatus
		if state != DeliverySent && state != DeliveryFailed {
			state = DeliveryWaiting
		}
		question.Delivery = &TrackedDelivery{Channel: Channel(*deliveryChannel), State: state}
	}
	return question, nil
}

// Recording opens the recorded answer of a private link, and says how long its
// file is.
func (s *Service) Recording(ctx context.Context, token string) (io.ReadCloser, int64, error) {
	if !ValidTrack(token) {
		return nil, 0, ErrNoQuestion
	}
	return s.play(ctx, ErrNoQuestion, `q.track_hash = $1 AND q.status = 'answered' AND a.sent_at IS NOT NULL`, Digest(token))
}

// VoiceOf opens the recording of a question for the panel, sent or not.
func (s *Service) VoiceOf(ctx context.Context, id string) (io.ReadCloser, int64, error) {
	key, err := uuid.Parse(id)
	if err != nil {
		return nil, 0, content.ErrNotFound
	}
	return s.play(ctx, content.ErrNotFound, `q.id = $1`, key)
}

// play opens the file for browsers of the one recording that a condition finds,
// and says how long the file is.
func (s *Service) play(ctx context.Context, nothing error, which string, value any) (io.ReadCloser, int64, error) {
	var folder string
	err := s.db.QueryRow(ctx, `
		SELECT v.voice_folder
		  FROM questions q
		  JOIN answers a ON a.question_id = q.id
		  JOIN media_asset_versions v ON v.id = a.voice_version_id
		 WHERE v.voice_folder IS NOT NULL AND `+which, value).Scan(&folder)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nothing
	}
	if err != nil {
		return nil, 0, failed("looking for a recording", err)
	}
	file, size, err := s.recordings.OpenObject(ctx, folder+recordingFile)
	if err != nil {
		return nil, 0, failed("opening a recording", err)
	}
	return file, size, nil
}
