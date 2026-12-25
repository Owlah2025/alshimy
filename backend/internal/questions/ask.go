package questions

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// Channel is the way the asker wants the answer.
type Channel string

const (
	ByEmail    Channel = "email"
	ByTelegram Channel = "telegram"
)

const (
	minBody, maxBody = 15, 1500
	maxName          = 80
	maxEmail         = 254
	// NetworkDailyLimit is how many questions one network can send in a day. It is
	// not the 5 of BR-Q4's first draft: people on a mobile network share addresses
	// (Q5).
	NetworkDailyLimit = 20

	codeTries = 5
)

// CodeTooShort is the code of a question with too few characters.
const CodeTooShort = "TOO_SHORT"

// FieldErrors are all refused fields of a form. They name fields, never values.
type FieldErrors []content.FieldError

func (e FieldErrors) Error() string {
	names := make([]string, len(e))
	for i := range e {
		names[i] = e[i].Error()
	}
	return "questions: refused: " + strings.Join(names, ", ")
}

// ClosedError refuses a question while the intake is closed (BR-Q6). Message is
// the admins' own, empty when they wrote none.
type ClosedError struct{ Message string }

func (*ClosedError) Error() string { return "questions: the intake is closed" }

// What a day's limit counts.
const (
	LimitEmail   = "email"
	LimitNetwork = "network"
)

// LimitError refuses a question after the last one of the day.
type LimitError struct {
	Kind  string
	Limit int
}

func (e *LimitError) Error() string { return "questions: the day's limit for one " + e.Kind }

// ErrPressReused is the id of a stored question with other content.
var ErrPressReused = errors.New("questions: the request id belongs to another question")

// Submission is the form as it was sent.
type Submission struct {
	// RequestID is made by the page for one filled form, so that the same press
	// sent twice is one question (FR-004).
	RequestID  string
	Email      string
	Name       *string
	CategoryID *string
	Body       string
	Channel    Channel
	Network    netip.Addr
}

// Receipt is what the asker gets for a question.
type Receipt struct {
	Code      string
	Track     string
	LeftToday int
	// Repeated: the question was stored by an earlier press.
	Repeated bool
}

// cleaned is a submission that may be stored. email is as it was typed.
type cleaned struct {
	email, normalized, body string
	name                    *string
	category                *uuid.UUID
	channel                 Channel
}

// plainText takes out what nobody sees: control characters, direction marks and
// other marks without a width. Every kind of line end becomes "\n".
func plainText(value string) string {
	value = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n", "\t", " ").Replace(value)
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r != '\n' && unicode.Is(unicode.C, r) {
			return -1
		}
		return r
	}, value))
}

// hyphenated reads an id in its one usual spelling.
func hyphenated(value string) (uuid.UUID, bool) {
	id, err := uuid.Parse(value)
	return id, err == nil && len(value) == 36 && id != uuid.Nil
}

func (s Submission) press() (uuid.UUID, error) {
	id, ok := hyphenated(s.RequestID)
	if !ok {
		return id, FieldErrors{{Field: "request_id", Code: content.CodeInvalid}}
	}
	return id, nil
}

func (s Submission) clean() (cleaned, error) {
	var refused FieldErrors
	refuse := func(field, code string) { refused = append(refused, content.FieldError{Field: field, Code: code}) }
	kept := cleaned{email: identity.TrimEmail(s.Email), body: plainText(s.Body), channel: s.Channel}

	normalized, err := identity.NormalizeEmail(s.Email)
	switch {
	case kept.email == "":
		refuse("email", content.CodeRequired)
	case err != nil, len(kept.email) > maxEmail:
		refuse("email", content.CodeInvalid)
	}
	kept.normalized = normalized

	if s.Name != nil {
		if name := strings.ReplaceAll(plainText(*s.Name), "\n", " "); utf8.RuneCountInString(name) > maxName {
			refuse("name", content.CodeTooLong)
		} else if name != "" {
			kept.name = &name
		}
	}
	if s.CategoryID != nil {
		if id, ok := hyphenated(*s.CategoryID); ok {
			kept.category = &id
		} else {
			refuse("category_id", content.CodeUnknown)
		}
	}
	switch length := utf8.RuneCountInString(kept.body); {
	case length < minBody:
		refuse("body", CodeTooShort)
	case length > maxBody:
		refuse("body", content.CodeTooLong)
	}
	switch s.Channel {
	case ByEmail, ByTelegram:
	case "":
		refuse("channel", content.CodeRequired)
	default:
		refuse("channel", content.CodeInvalid)
	}
	if len(refused) > 0 {
		return cleaned{}, refused
	}
	return kept, nil
}

// Intake is what a visitor may know before asking. An empty text is null, so the
// page shows nothing in its place.
type Intake struct {
	Open       bool    `json:"open"`
	Message    *string `json:"message"`
	Intro      *string `json:"intro"`
	DailyLimit int     `json:"daily_limit"`
	Telegram   bool    `json:"telegram"`
	BotName    *string `json:"bot_name"`
	// Categories are the علوم that a visitor can already see on the site, in the
	// admins' order. A name that is only prepared is not public.
	Categories []Category `json:"categories"`
}

// Category is a علم that a question can be put in.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// publicCategory is a علم c that a visitor can already see on the site.
const publicCategory = `(
	EXISTS (SELECT 1 FROM public_series s JOIN public_items i ON i.series_id = s.id WHERE s.category_id = c.id)
	OR EXISTS (SELECT 1 FROM public_items i WHERE i.series_id IS NULL AND i.category_id = c.id))`

// botName is the bot's name in links, of a row of site_settings. There is one only
// when the admins allow Telegram and the worker, which alone has the bot's token,
// got the name from Telegram (FR-030).
const botName = `CASE WHEN answers_by_telegram THEN
	(SELECT NULLIF(detail->>'username', '') FROM service_checks WHERE name = 'telegram') END`

// Intake is what the page of the form needs.
func (s *Service) Intake(ctx context.Context) (Intake, error) {
	intake, err := readIntake(ctx, s.db)
	if err != nil {
		return Intake{}, err
	}
	rows, err := s.db.Query(ctx, `
		SELECT c.id::text, c.name FROM categories c
		 WHERE `+publicCategory+`
		 ORDER BY c.sort_order, c.name, c.id`)
	if err != nil {
		return Intake{}, failed("reading the categories", err)
	}
	if intake.Categories, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Category]); err != nil {
		return Intake{}, failed("reading the categories", err)
	}
	return intake, nil
}

func readIntake(ctx context.Context, db queryer) (Intake, error) {
	var intake Intake
	err := db.QueryRow(ctx, `
		SELECT question_intake_open,
		       CASE WHEN NOT question_intake_open THEN NULLIF(question_closed_message, '') END,
		       NULLIF(question_intro, ''), question_daily_limit,
		       `+botName+`
		  FROM site_settings WHERE id = 1`).Scan(&intake.Open, &intake.Message, &intake.Intro, &intake.DailyLimit, &intake.BotName)
	if err != nil {
		return Intake{}, failed("reading the intake", err)
	}
	intake.Telegram = intake.BotName != nil
	return intake, nil
}

// Ask stores a question and gives its private link (FR-001 to FR-004, FR-008).
func (s *Service) Ask(ctx context.Context, input Submission) (Receipt, error) {
	press, err := input.press()
	if err != nil {
		return Receipt{}, err
	}
	var receipt Receipt
	var refusal error
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		receipt, refusal = s.askIn(ctx, tx, press, input)
		return refusal
	})
	switch {
	case refusal != nil:
		return Receipt{}, refusal
	case err != nil:
		return Receipt{}, failed("beginning or ending", err)
	}
	return receipt, nil
}

// askIn does everything in one transaction. Presses with one id wait for each
// other in it, so the second finds the question of the first before it meets any
// rule, and a refusal takes its counts with it.
func (s *Service) askIn(ctx context.Context, tx pgx.Tx, press uuid.UUID, input Submission) (Receipt, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('question:' || $1::text, 0))`, press.String()); err != nil {
		return Receipt{}, failed("waiting for the same press", err)
	}
	now := s.now()
	intake, err := readIntake(ctx, tx)
	if err != nil {
		return Receipt{}, err
	}
	stored, found, err := findPress(ctx, tx, press)
	if err != nil {
		return Receipt{}, err
	}
	kept, refused := input.clean()
	if found {
		if refused != nil || stored.differs(kept) {
			return Receipt{}, ErrPressReused
		}
		left, err := s.leftToday(ctx, tx, kept, now, intake.DailyLimit)
		return Receipt{Code: stored.code, Track: s.links.Track(stored.id), LeftToday: left, Repeated: true}, err
	}
	if !intake.Open {
		closed := &ClosedError{}
		if intake.Message != nil {
			closed.Message = *intake.Message
		}
		return Receipt{}, closed
	}
	if refused != nil {
		return Receipt{}, refused
	}
	if err := checkReferences(ctx, tx, kept, intake); err != nil {
		return Receipt{}, err
	}
	// Always in this order, so that two questions cannot wait for each other.
	used, err := s.count(ctx, tx, LimitEmail, s.links.EmailCount(kept.normalized), now, intake.DailyLimit)
	if err != nil {
		return Receipt{}, err
	}
	if _, err := s.count(ctx, tx, LimitNetwork, s.links.NetworkCount(input.Network), now, NetworkDailyLimit); err != nil {
		return Receipt{}, err
	}
	receipt, err := s.store(ctx, tx, press, kept, now)
	receipt.LeftToday = intake.DailyLimit - used
	return receipt, err
}

// pressed is the question that a press has stored.
type pressed struct {
	id          uuid.UUID
	code, body  string
	channel     Channel
	email, name *string
	category    *uuid.UUID
	version     int
}

func findPress(ctx context.Context, tx pgx.Tx, press uuid.UUID) (pressed, bool, error) {
	var stored pressed
	err := tx.QueryRow(ctx, `
		SELECT id, code, body, channel, email, name, category_id, version FROM questions WHERE request_id = $1`, press).Scan(
		&stored.id, &stored.code, &stored.body, &stored.channel, &stored.email, &stored.name, &stored.category, &stored.version)
	if errors.Is(err, pgx.ErrNoRows) {
		return stored, false, nil
	}
	if err != nil {
		return stored, false, failed("looking for the same press", err)
	}
	return stored, true, nil
}

// differs compares what was sent with what is stored. The علم counts only until
// an admin has touched the question, who may have set another one, and the details
// of the asker only while they are there.
func (p pressed) differs(sent cleaned) bool {
	return sent.body != p.body || sent.channel != p.channel ||
		(p.version == 1 && !same(sent.category, p.category)) ||
		(p.email != nil && (*p.email != sent.email || !same(sent.name, p.name)))
}

func same[T comparable](a, b *T) bool { return a == b || (a != nil && b != nil && *a == *b) }

// leftToday does not count: the press was counted when it was stored.
func (s *Service) leftToday(ctx context.Context, tx pgx.Tx, kept cleaned, now time.Time, limit int) (int, error) {
	var used int
	err := tx.QueryRow(ctx, `SELECT used FROM question_counters WHERE day = $1::date AND kind = $2 AND key = $3`,
		dayIn(s.cairo, now), LimitEmail, s.links.EmailCount(kept.normalized)).Scan(&used)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, failed("reading the day's count", err)
	}
	return max(0, limit-used), nil
}

// checkReferences is what only the database knows of a submission.
func checkReferences(ctx context.Context, tx pgx.Tx, kept cleaned, intake Intake) error {
	var refused FieldErrors
	if kept.category != nil {
		// Held, so that nobody deletes it before the question names it.
		held, err := tx.Exec(ctx, `SELECT 1 FROM categories WHERE id = $1 FOR KEY SHARE`, *kept.category)
		if err != nil {
			return failed("looking for the category", err)
		}
		if held.RowsAffected() == 0 {
			refused = append(refused, content.FieldError{Field: "category_id", Code: content.CodeUnknown})
		}
	}
	if kept.channel == ByTelegram && !intake.Telegram {
		refused = append(refused, content.FieldError{Field: "channel", Code: content.CodeInvalid})
	}
	if len(refused) > 0 {
		return refused
	}
	return nil
}

// count takes one of the day's questions, or says that none is left. It is exact
// also when several come in one moment (research R2).
func (s *Service) count(ctx context.Context, tx pgx.Tx, kind string, key []byte, now time.Time, limit int) (int, error) {
	var used int
	err := tx.QueryRow(ctx, `
		INSERT INTO question_counters AS c (day, kind, key, used) VALUES ($1::date, $2, $3, 1)
		ON CONFLICT (day, kind, key) DO UPDATE SET used = c.used + 1 WHERE c.used < $4
		RETURNING used`, dayIn(s.cairo, now), kind, key, limit).Scan(&used)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, &LimitError{Kind: kind, Limit: limit}
	}
	if err != nil {
		return 0, failed("counting", err)
	}
	return used, nil
}

func (s *Service) store(ctx context.Context, tx pgx.Tx, press uuid.UUID, kept cleaned, now time.Time) (Receipt, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return Receipt{}, errors.New("questions: no random number for an id")
	}
	track := s.links.Track(id)
	var start []byte
	if kept.channel == ByTelegram {
		start = Digest(s.links.Start(id))
	}
	for range codeTries {
		code, err := s.code()
		if err != nil {
			return Receipt{}, err
		}
		stored, err := tx.Exec(ctx, `
			INSERT INTO questions (id, request_id, code, track_hash, start_hash, email, name, body, category_id, channel, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
			ON CONFLICT ON CONSTRAINT questions_code_unique DO NOTHING`,
			id, press, code, Digest(track), start, kept.email, kept.name, kept.body, kept.category, string(kept.channel), now)
		if err != nil {
			return Receipt{}, failed("storing", err)
		}
		if stored.RowsAffected() == 1 {
			return Receipt{Code: code, Track: track}, nil
		}
	}
	return Receipt{}, errors.New("questions: storing: every code was taken")
}
