package questions

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// The states of a question (data-model.md).
const (
	StatusReceived   = "received"
	StatusInProgress = "in_progress"
	StatusAnswered   = "answered"
	StatusClosed     = "closed"
)

const (
	// InboxPageSize is how many questions one page of the inbox has.
	InboxPageSize = 30

	maxInboxPage                      = 100000
	excerptLetters                    = 160
	minInboxLetters, maxInboxLetters  = 2, 100
	minCodeCharacters, codeCharacters = 3, 6
)

// Tab is a part of the inbox (D12).
type Tab string

const (
	TabNew       Tab = "new"
	TabDrafts    Tab = "drafts"
	TabAnswered  Tab = "answered"
	TabClosed    Tab = "closed"
	TabToPublish Tab = "to_publish"
	TabPublished Tab = "published"
)

// tabs says which questions q with their answers a are in a tab, and in which
// order: who waits longest comes first, of the rest what was done last.
var tabs = map[Tab]struct{ where, order string }{
	TabNew:    {`q.status = 'received'`, `q.created_at, q.id`},
	TabDrafts: {`q.status = 'in_progress'`, `q.created_at, q.id`},
	// First what did not arrive and can be sent again: the board leads here.
	TabAnswered:  {`q.status = 'answered'`, `(q.personal_deleted_at IS NULL AND d.status IS NOT DISTINCT FROM 'failed') DESC, q.finished_at DESC, q.id`},
	TabClosed:    {`q.status = 'closed'`, `q.finished_at DESC, q.id`},
	TabToPublish: {`q.status = 'answered' AND a.visibility = 'publishable' AND q.published_at IS NULL`, `q.finished_at DESC, q.id`},
	TabPublished: {`q.published_at IS NOT NULL`, `q.published_at DESC, q.id`},
}

func (t Tab) Valid() bool {
	_, known := tabs[t]
	return known
}

// Counts are the numbers beside the tabs.
type Counts struct {
	New       int `json:"new"`
	Drafts    int `json:"drafts"`
	Answered  int `json:"answered"`
	Closed    int `json:"closed"`
	ToPublish int `json:"to_publish"`
	Published int `json:"published"`
}

// Inbox is one page of questions.
type Inbox struct {
	Data     []Row  `json:"data"`
	Total    int    `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
	Counts   Counts `json:"counts"`
}

// Row is a question as a line of the inbox. It says nothing of who asked: the
// address is in no answer of the panel (Q6), and the name only beside the whole
// question.
type Row struct {
	ID             string       `json:"id"`
	Version        int          `json:"version"`
	Code           string       `json:"code"`
	Excerpt        string       `json:"excerpt"`
	Category       *Category    `json:"category"`
	ReceivedAt     time.Time    `json:"received_at"`
	Status         string       `json:"status"`
	Channel        Channel      `json:"channel"`
	TelegramLinked bool         `json:"telegram_linked"`
	Drafting       *Drafting    `json:"drafting"`
	Voice          bool         `json:"voice"`
	Visibility     *string      `json:"visibility"`
	Published      bool         `json:"published"`
	Delivery       *RowDelivery `json:"delivery"`
	CloseReason    *string      `json:"close_reason"`

	body string
}

// Drafting is who began the answer that is not sent yet. Self: it was the admin
// who reads this.
type Drafting struct {
	Name  string    `json:"name"`
	Since time.Time `json:"since"`
	Self  bool      `json:"self"`
}

// RowDelivery is the last sending of an answer.
type RowDelivery struct {
	Channel Channel `json:"channel"`
	Status  string  `json:"status"`
	Reason  *string `json:"reason"`
}

// rowColumns belong to inboxFrom.
const rowColumns = `
	q.id::text, q.version, q.code, q.body, c.id::text, c.name, q.created_at, q.status, q.channel,
	q.telegram_linked_at IS NOT NULL, writer.id::text, writer.display_name, a.drafted_at,
	a.voice_version_id IS NOT NULL, a.visibility, q.published_at IS NOT NULL, d.channel, d.status, d.reason, q.close_reason`

const inboxFrom = `
	  FROM questions q
	  LEFT JOIN categories c ON c.id = q.category_id
	  LEFT JOIN answers a ON a.question_id = q.id
	  LEFT JOIN accounts writer ON writer.id = a.drafted_by AND q.status = 'in_progress'
	  LEFT JOIN LATERAL (
	       SELECT channel, status, reason FROM answer_deliveries
	        WHERE question_id = q.id AND status <> 'cancelled'
	        ORDER BY created_at DESC, id DESC LIMIT 1) d ON true`

// scanRow reads rowColumns, and further what a query selects behind them. viewer is
// the admin who reads.
func scanRow(row pgx.CollectableRow, viewer string, further ...any) (Row, error) {
	var (
		question                Row
		categoryID, category    *string
		writerID, writer        *string
		since                   *time.Time
		channel, status, reason *string
	)
	err := row.Scan(append([]any{
		&question.ID, &question.Version, &question.Code, &question.body, &categoryID, &category, &question.ReceivedAt,
		&question.Status, &question.Channel, &question.TelegramLinked, &writerID, &writer, &since,
		&question.Voice, &question.Visibility, &question.Published, &channel, &status, &reason, &question.CloseReason,
	}, further...)...)
	if err != nil {
		return Row{}, err
	}
	question.Excerpt = excerpt(question.body)
	if categoryID != nil && category != nil {
		question.Category = &Category{ID: *categoryID, Name: *category}
	}
	if writerID != nil && writer != nil && since != nil {
		question.Drafting = &Drafting{Name: *writer, Since: *since, Self: *writerID == viewer}
	}
	if channel != nil && status != nil {
		question.Delivery = &RowDelivery{Channel: Channel(*channel), Status: *status, Reason: reason}
	}
	return question, nil
}

// excerpt is the beginning of a question on one line, cut between two words.
func excerpt(body string) string {
	line := strings.Join(strings.Fields(body), " ")
	letters := []rune(line)
	if len(letters) <= excerptLetters {
		return line
	}
	cut := string(letters[:excerptLetters])
	if space := strings.LastIndex(cut, " "); space > len(cut)/2 {
		cut = cut[:space]
	}
	return cut + "…"
}

// List is one page of a tab (FR-011).
func (s *Service) List(ctx context.Context, viewer string, tab Tab, category string, page int) (Inbox, error) {
	part, known := tabs[tab]
	if !known {
		return Inbox{}, FieldErrors{{Field: "tab", Code: content.CodeInvalid}}
	}
	return s.inbox(ctx, viewer, page, part.where, part.order, category)
}

// Search finds questions of all tabs by their code, or by the words of question,
// title and answer. Every word must be there. An address finds nothing, and
// neither does a name that is not in the text (FR-011).
func (s *Service) Search(ctx context.Context, viewer, query, category string, page int) (Inbox, error) {
	if letters := []rune(query); len(letters) > maxInboxLetters {
		query = string(letters[:maxInboxLetters])
	}
	var normalized string
	if err := s.db.QueryRow(ctx, `SELECT arabic_normalize($1)`, query).Scan(&normalized); err != nil {
		return Inbox{}, failed("reading a search", err)
	}
	words := content.SearchWords(normalized)
	where := `false`
	args := []any{category}
	if utf8.RuneCountInString(strings.Join(words, "")) >= minInboxLetters {
		found := make([]string, len(words))
		for i, word := range words {
			found[i] = `arabic_normalize(q.body) || ' ' || q.public_search || ' ' || COALESCE(a.search_text, '') LIKE $` + strconv.Itoa(len(args)+1)
			args = append(args, "%"+word+"%")
		}
		where = `(` + strings.Join(found, ` AND `) + `)`
	}
	if code := strings.ToUpper(strings.ReplaceAll(normalized, " ", "")); len(code) >= minCodeCharacters && len(code) <= codeCharacters {
		where = `(` + where + ` OR replace(q.code, '-', '') LIKE $` + strconv.Itoa(len(args)+1) + `)`
		args = append(args, "%"+code+"%")
	}
	return s.inbox(ctx, viewer, page, where, `q.created_at DESC, q.id`, args...)
}

// inbox is one page of the questions that a condition finds. args are the category
// and then what the condition names, from $2 on.
func (s *Service) inbox(ctx context.Context, viewer string, page int, where, order string, args ...any) (Inbox, error) {
	inbox := Inbox{Page: min(max(page, 1), maxInboxPage), PageSize: InboxPageSize}
	numbers := make([]string, 0, len(tabs)+1)
	for _, tab := range []Tab{TabNew, TabDrafts, TabAnswered, TabClosed, TabToPublish, TabPublished} {
		numbers = append(numbers, tabs[tab].where)
	}
	const inCategory = `($1 = '' OR q.category_id::text = $1)`
	if err := s.db.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE `+strings.Join(append(numbers, where), `), count(*) FILTER (WHERE `)+`)
		  FROM questions q LEFT JOIN answers a ON a.question_id = q.id
		 WHERE `+inCategory, args...).Scan(
		&inbox.Counts.New, &inbox.Counts.Drafts, &inbox.Counts.Answered, &inbox.Counts.Closed,
		&inbox.Counts.ToPublish, &inbox.Counts.Published, &inbox.Total); err != nil {
		return Inbox{}, failed("counting", err)
	}
	rows, err := s.db.Query(ctx, `
		SELECT `+rowColumns+inboxFrom+`
		 WHERE `+inCategory+` AND `+where+`
		 ORDER BY `+order+`
		 LIMIT `+strconv.Itoa(InboxPageSize)+` OFFSET `+strconv.Itoa((inbox.Page-1)*InboxPageSize), args...)
	if err != nil {
		return Inbox{}, failed("listing", err)
	}
	if inbox.Data, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Row, error) { return scanRow(row, viewer) }); err != nil {
		return Inbox{}, failed("listing", err)
	}
	return inbox, nil
}

// Question is a whole question for an admin.
type Question struct {
	Row
	Question string `json:"question"`
	// Name is what the asker wrote as theirs, and all that the panel says of them.
	Name            *string      `json:"name"`
	PersonalDeleted bool         `json:"personal_deleted"`
	Answer          *Answer      `json:"answer"`
	Publication     *Publication `json:"publication"`
	Deliveries      []Delivery   `json:"deliveries"`
}

// Answer is a draft while SentAt is null.
type Answer struct {
	Text       string        `json:"text"`
	Voice      *AnswerVoice  `json:"voice"`
	Lesson     *AnswerLesson `json:"lesson"`
	Visibility string        `json:"visibility"`
	SentAt     *time.Time    `json:"sent_at"`
	SentBy     *string       `json:"sent_by"`
	EditedAt   *time.Time    `json:"edited_at"`
}

// AnswerVoice is the recording of an answer, by the id of its upload.
type AnswerVoice struct {
	ID          string `json:"id"`
	DurationSec int    `json:"duration_sec"`
}

// AnswerLesson is a linked lesson. When it is not Public, the asker does not see it.
type AnswerLesson struct {
	LinkedLesson
	ItemID string `json:"item_id"`
	Public bool   `json:"public"`
}

// Publication is the wording for everybody, which stays when a question is taken
// back.
type Publication struct {
	Number      *int64     `json:"number"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	PublishedAt *time.Time `json:"published_at"`
	PublishedBy *string    `json:"published_by"`
	Featured    bool       `json:"featured"`
}

// Delivery is one sending of an answer.
type Delivery struct {
	Channel       Channel    `json:"channel"`
	Status        string     `json:"status"`
	Reason        *string    `json:"reason"`
	CreatedAt     time.Time  `json:"created_at"`
	SentAt        *time.Time `json:"sent_at"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
}

// Get is one question with its answer, its wording and its sendings.
func (s *Service) Get(ctx context.Context, viewer, id string) (Question, error) {
	key, known := hyphenated(id)
	if !known {
		return Question{}, content.ErrNotFound
	}
	return readQuestion(ctx, s.db, viewer, key)
}

func readQuestion(ctx context.Context, db reader, viewer string, id uuid.UUID) (Question, error) {
	var (
		question                             Question
		answer                               Answer
		answered                             bool
		voice, item                          *string
		voiceSec                             *int
		lesson                               AnswerLesson
		lessonTitle, seriesTitle, seriesSlug *string
		publication                          Publication
		title                                *string
	)
	rows, err := db.Query(ctx, `
		SELECT `+rowColumns+`,
		       q.name, q.personal_deleted_at IS NOT NULL,
		       a.question_id IS NOT NULL, COALESCE(a.body, ''), COALESCE(a.visibility, ''), a.sent_at, sender.display_name, a.edited_at,
		       v.id::text, v.duration_sec,
		       i.id::text, i.title, sr.title, sr.slug, i.number, i.slug, a.item_at_sec,
		       EXISTS (SELECT 1 FROM public_items p WHERE p.id = i.id),
		       q.public_number, q.public_title, q.public_body, q.published_at, publisher.display_name, q.featured_at IS NOT NULL`+inboxFrom+`
		  LEFT JOIN accounts sender ON sender.id = a.sent_by
		  LEFT JOIN media_asset_versions v ON v.id = a.voice_version_id
		  LEFT JOIN items i ON i.id = a.item_id
		  LEFT JOIN series sr ON sr.id = i.series_id
		  LEFT JOIN accounts publisher ON publisher.id = q.published_by
		 WHERE q.id = $1`, id)
	if err != nil {
		return Question{}, failed("reading a question", err)
	}
	question.Row, err = pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (Row, error) {
		return scanRow(row, viewer,
			&question.Name, &question.PersonalDeleted,
			&answered, &answer.Text, &answer.Visibility, &answer.SentAt, &answer.SentBy, &answer.EditedAt,
			&voice, &voiceSec,
			&item, &lessonTitle, &seriesTitle, &seriesSlug, &lesson.Number, &lesson.Slug, &lesson.AtSec, &lesson.Public,
			&publication.Number, &title, &publication.Body, &publication.PublishedAt, &publication.PublishedBy, &publication.Featured)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Question{}, content.ErrNotFound
	}
	if err != nil {
		return Question{}, failed("reading a question", err)
	}
	question.Question = question.body
	if answered {
		if voice != nil && voiceSec != nil {
			answer.Voice = &AnswerVoice{ID: *voice, DurationSec: *voiceSec}
		}
		if item != nil && lessonTitle != nil {
			lesson.ItemID, lesson.Title = *item, *lessonTitle
			if seriesTitle != nil && seriesSlug != nil {
				lesson.Series = &LinkedSeries{Title: *seriesTitle, Slug: *seriesSlug}
			}
			answer.Lesson = &lesson
		}
		question.Answer = &answer
	}
	if title != nil {
		publication.Title = *title
		question.Publication = &publication
	}
	if rows, err = db.Query(ctx, `
		SELECT channel, status, reason, created_at, sent_at, CASE WHEN status = 'waiting' THEN next_attempt_at END
		  FROM answer_deliveries WHERE question_id = $1 ORDER BY created_at DESC, id DESC`, id); err != nil {
		return Question{}, failed("reading the sendings", err)
	}
	if question.Deliveries, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Delivery]); err != nil {
		return Question{}, failed("reading the sendings", err)
	}
	return question, nil
}
