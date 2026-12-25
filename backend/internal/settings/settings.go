// Package settings holds what an admin can change about the site itself: the
// sheikh's identity and channel links (BR-G7), and the list of admins (BR-A6).
package settings

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/admin"
	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// Service reads and writes the settings. Every write runs in one transaction
// with its audit event (BR-G6), and refuses with the content admin's errors, so
// both speak to the browser the same way.
type Service struct {
	db  *pgxpool.Pool
	now func() time.Time
}

func NewService(db *pgxpool.Pool) (*Service, error) {
	if db == nil {
		return nil, errors.New("settings service requires a database")
	}
	return &Service{db: db, now: time.Now}, nil
}

// Public is what any visitor may read: what the header, menu and footer show.
// A channel with no link is null and is hidden, and so is a mosque without a
// name.
type Public struct {
	SiteName        string  `json:"site_name"`
	SheikhName      string  `json:"sheikh_name"`
	SheikhShortName string  `json:"sheikh_short_name"`
	MosqueLine      string  `json:"mosque_line"`
	MosqueName      *string `json:"mosque_name"`
	YouTubeURL      *string `json:"youtube_url"`
	FacebookURL     *string `json:"facebook_url"`
	TelegramURL     *string `json:"telegram_url"`
	TelegramBotURL  *string `json:"telegram_bot_url"`
}

// Settings adds what only the admin area, the schedule and the about page show.
// The about text is the sheikh's own and stays out of the public answer, so that
// no other page downloads it.
type Settings struct {
	Public
	MosqueAddress  *string `json:"mosque_address"`
	MosqueMapURL   *string `json:"mosque_map_url"`
	SheikhRoleLine *string `json:"sheikh_role_line"`
	AboutText      string  `json:"about_text"`
	Questions
	// What the live check knows of the channel in youtube_url (spec 004, FR-021).
	// Both are null until it has looked at a new link. They are not written here.
	YouTubeChannel        *Channel `json:"youtube_channel"`
	YouTubeChannelProblem *string  `json:"youtube_channel_problem"`
	// The bot that brings answers, or null while there is none (spec 006, D13). It
	// is not written here either.
	TelegramBot *TelegramBot `json:"telegram_bot"`
	Version     int          `json:"version"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

// Questions is what an admin sets for «اسأل الشيخ» (spec 006, FR-002, FR-006,
// FR-043). The introduction is the sheikh's own, so nothing stands in its place
// while it is empty. What a visitor may know of it is in GET /ask.
type Questions struct {
	IntakeOpen        bool   `json:"question_intake_open"`
	ClosedMessage     string `json:"question_closed_message"`
	DailyLimit        int    `json:"question_daily_limit"`
	Intro             string `json:"question_intro"`
	AnswersByTelegram bool   `json:"answers_by_telegram"`
}

type Channel struct {
	Title string `json:"title"`
}

// TelegramBot says whether the bot answered when the site looked last.
type TelegramBot struct {
	Works bool `json:"works"`
}

// Why there is no channel. The first two follow from the link alone.
const (
	NoLink            = "no_link"
	LinkNotUnderstood = "link_not_understood"
	ChannelNotFound   = "channel_not_found"
)

// Mosque is the public mosque card. A part that no admin has filled is null, and
// its label or button does not show.
type Mosque struct {
	Name    *string `json:"name"`
	Address *string `json:"address"`
	MapURL  *string `json:"map_url"`
}

// Mosque gives the schedule and the about page the same card, or null when there
// is nothing to show (FR-040).
func (v Settings) Mosque() *Mosque {
	if v.MosqueName == nil && v.MosqueAddress == nil && v.MosqueMapURL == nil {
		return nil
	}
	return &Mosque{Name: v.MosqueName, Address: v.MosqueAddress, MapURL: v.MosqueMapURL}
}

// Input is a whole new set of settings. A text left out is refused rather than
// read as empty; a link that is null, left out or blank is removed. The mosque's
// details, the role line and the texts for the questions may be empty, so a blank
// one is emptied. One of these, or another setting for the questions, that is
// null or left out keeps what is stored.
type Input struct {
	SiteName        *string `json:"site_name"`
	SheikhName      *string `json:"sheikh_name"`
	SheikhShortName *string `json:"sheikh_short_name"`
	MosqueLine      *string `json:"mosque_line"`
	AboutText       *string `json:"about_text"`
	YouTubeURL      *string `json:"youtube_url"`
	FacebookURL     *string `json:"facebook_url"`
	TelegramURL     *string `json:"telegram_url"`
	TelegramBotURL  *string `json:"telegram_bot_url"`
	MosqueName      *string `json:"mosque_name"`
	MosqueAddress   *string `json:"mosque_address"`
	MosqueMapURL    *string `json:"mosque_map_url"`
	SheikhRoleLine  *string `json:"sheikh_role_line"`

	QuestionIntakeOpen    *bool   `json:"question_intake_open"`
	QuestionClosedMessage *string `json:"question_closed_message"`
	QuestionDailyLimit    *int    `json:"question_daily_limit"`
	QuestionIntro         *string `json:"question_intro"`
	AnswersByTelegram     *bool   `json:"answers_by_telegram"`
}

const (
	// CodeNotHTTPS is the code of a refused link.
	CodeNotHTTPS = "NOT_AN_HTTPS_LINK"
	maxAboutText = 20000
	maxLink      = 500

	maxClosedMessage = 300
	maxQuestionIntro = 2000
	maxDailyLimit    = 10
)

// linkProblem says at once what no question to YouTube is needed for.
func linkProblem(link *string) string {
	if link == nil {
		return NoLink
	}
	if _, err := content.ParseChannel(*link); err != nil {
		return LinkNotUnderstood
	}
	return ""
}

func (s *Service) Get(ctx context.Context) (Settings, error) { return read(ctx, s.db, "") }

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func read(ctx context.Context, db queryer, lock string) (Settings, error) {
	var v Settings
	var channel *string
	var botWorks *bool
	err := db.QueryRow(ctx, `
		SELECT site_name, sheikh_name, sheikh_short_name, mosque_line, about_text,
		       youtube_url, facebook_url, telegram_url, telegram_bot_url,
		       NULLIF(mosque_name, ''), NULLIF(mosque_address, ''), mosque_map_url, NULLIF(sheikh_role_line, ''),
		       question_intake_open, question_closed_message, question_daily_limit, question_intro, answers_by_telegram,
		       version, updated_at, l.channel_title, l.channel_problem,
		       (SELECT ok FROM service_checks WHERE name = 'telegram' AND detail->>'username' <> '')
		  FROM site_settings g LEFT JOIN youtube_live l ON l.channel_link = g.youtube_url
		 WHERE g.id = 1 `+lock).Scan(
		&v.SiteName, &v.SheikhName, &v.SheikhShortName, &v.MosqueLine, &v.AboutText,
		&v.YouTubeURL, &v.FacebookURL, &v.TelegramURL, &v.TelegramBotURL,
		&v.MosqueName, &v.MosqueAddress, &v.MosqueMapURL, &v.SheikhRoleLine,
		&v.IntakeOpen, &v.ClosedMessage, &v.DailyLimit, &v.Intro, &v.AnswersByTelegram,
		&v.Version, &v.UpdatedAt, &channel, &v.YouTubeChannelProblem, &botWorks)
	if err != nil {
		return Settings{}, fmt.Errorf("reading site settings: %w", err)
	}
	if channel != nil {
		v.YouTubeChannel = &Channel{Title: *channel}
	}
	if botWorks != nil {
		v.TelegramBot = &TelegramBot{Works: *botWorks}
	}
	if problem := linkProblem(v.YouTubeURL); problem != "" {
		v.YouTubeChannel, v.YouTubeChannelProblem = nil, &problem
	}
	return v, nil
}

// Update replaces the settings the admin loaded as `version`.
func (s *Service) Update(ctx context.Context, actor content.Actor, version int, input Input) (Settings, error) {
	next, err := input.validate()
	if err != nil {
		return Settings{}, err
	}
	var saved Settings
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		before, err := read(ctx, tx, "FOR UPDATE OF g")
		if err != nil {
			return err
		}
		if before.Version != version {
			return content.ErrEditConflict
		}
		input.keepUnsent(before, &next)
		diff := changesBetween(before, next)
		if len(diff) == 0 {
			saved = before
			return nil
		}
		if _, err := tx.Exec(ctx, `
			UPDATE site_settings SET site_name = $1, sheikh_name = $2, sheikh_short_name = $3, mosque_line = $4,
			       about_text = $5, youtube_url = $6, facebook_url = $7, telegram_url = $8, telegram_bot_url = $9,
			       mosque_name = $10, mosque_address = $11, mosque_map_url = $12, sheikh_role_line = $13,
			       question_intake_open = $16, question_closed_message = $17, question_daily_limit = $18,
			       question_intro = $19, answers_by_telegram = $20,
			       version = version + 1, updated_by = $14::uuid, updated_at = $15
			 WHERE id = 1`,
			next.SiteName, next.SheikhName, next.SheikhShortName, next.MosqueLine, next.AboutText,
			next.YouTubeURL, next.FacebookURL, next.TelegramURL, next.TelegramBotURL,
			deref(next.MosqueName), deref(next.MosqueAddress), next.MosqueMapURL, deref(next.SheikhRoleLine),
			actor.AccountID, s.now().UTC(),
			next.IntakeOpen, next.ClosedMessage, next.DailyLimit, next.Intro, next.AnswersByTelegram,
		); err != nil {
			return fmt.Errorf("saving site settings: %w", err)
		}
		if saved, err = read(ctx, tx, ""); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "SETTINGS_UPDATED", "SITE_SETTINGS", "1", &saved.Version, diff)
	})
	return saved, err
}

// Intake is the switch of «اسأل الشيخ» as the inbox shows it.
type Intake struct {
	Open    bool   `json:"open"`
	Message string `json:"message"`
}

// SetIntake opens or closes the intake for everybody at once (FR-006). It asks for
// no version, because closing it must not wait for a page to be loaded again; an
// open form of the settings learns of it as of any other change.
func (s *Service) SetIntake(ctx context.Context, actor content.Actor, wanted Intake) (Intake, error) {
	wanted.Message = strings.TrimSpace(wanted.Message)
	if len([]rune(wanted.Message)) > maxClosedMessage {
		return Intake{}, &content.FieldError{Field: "message", Code: content.CodeTooLong}
	}
	return wanted, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		before, err := read(ctx, tx, "FOR UPDATE OF g")
		if err != nil {
			return err
		}
		after := before
		after.IntakeOpen, after.ClosedMessage = wanted.Open, wanted.Message
		diff := changesBetween(before, after)
		if len(diff) == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			UPDATE site_settings SET question_intake_open = $1, question_closed_message = $2,
			       version = version + 1, updated_by = $3::uuid, updated_at = $4
			 WHERE id = 1`, wanted.Open, wanted.Message, actor.AccountID, s.now().UTC()); err != nil {
			return fmt.Errorf("saving the intake: %w", err)
		}
		version := before.Version + 1
		return audit(ctx, tx, actor, "SETTINGS_UPDATED", "SITE_SETTINGS", "1", &version, diff)
	})
}

func (in Input) validate() (Settings, error) {
	var v Settings
	for _, text := range []struct {
		field string
		value *string
		limit int
		into  *string
	}{
		{"site_name", in.SiteName, 200, &v.SiteName},
		{"sheikh_name", in.SheikhName, 200, &v.SheikhName},
		{"sheikh_short_name", in.SheikhShortName, 120, &v.SheikhShortName},
		{"mosque_line", in.MosqueLine, 200, &v.MosqueLine},
		{"about_text", in.AboutText, maxAboutText, &v.AboutText},
	} {
		if text.value == nil {
			return Settings{}, &content.FieldError{Field: text.field, Code: content.CodeRequired}
		}
		value := strings.TrimSpace(*text.value)
		if value == "" && text.field != "about_text" {
			return Settings{}, &content.FieldError{Field: text.field, Code: content.CodeRequired}
		}
		if len([]rune(value)) > text.limit {
			return Settings{}, &content.FieldError{Field: text.field, Code: content.CodeTooLong}
		}
		*text.into = value
	}
	for _, text := range []struct {
		field string
		value *string
		limit int
		into  **string
	}{
		{"mosque_name", in.MosqueName, 200, &v.MosqueName},
		{"mosque_address", in.MosqueAddress, 300, &v.MosqueAddress},
		{"sheikh_role_line", in.SheikhRoleLine, 200, &v.SheikhRoleLine},
	} {
		if text.value == nil || strings.TrimSpace(*text.value) == "" {
			continue
		}
		value := strings.TrimSpace(*text.value)
		if len([]rune(value)) > text.limit {
			return Settings{}, &content.FieldError{Field: text.field, Code: content.CodeTooLong}
		}
		*text.into = &value
	}
	for _, text := range []struct {
		field string
		value *string
		limit int
		into  *string
	}{
		{"question_closed_message", in.QuestionClosedMessage, maxClosedMessage, &v.ClosedMessage},
		{"question_intro", in.QuestionIntro, maxQuestionIntro, &v.Intro},
	} {
		value := strings.TrimSpace(deref(text.value))
		if len([]rune(value)) > text.limit {
			return Settings{}, &content.FieldError{Field: text.field, Code: content.CodeTooLong}
		}
		*text.into = value
	}
	if limit := in.QuestionDailyLimit; limit != nil && (*limit < 1 || *limit > maxDailyLimit) {
		return Settings{}, &content.FieldError{Field: "question_daily_limit", Code: content.CodeInvalid}
	}
	for _, link := range []struct {
		field string
		value *string
		into  **string
	}{
		{"youtube_url", in.YouTubeURL, &v.YouTubeURL},
		{"facebook_url", in.FacebookURL, &v.FacebookURL},
		{"telegram_url", in.TelegramURL, &v.TelegramURL},
		{"telegram_bot_url", in.TelegramBotURL, &v.TelegramBotURL},
		{"mosque_map_url", in.MosqueMapURL, &v.MosqueMapURL},
	} {
		if link.value == nil || strings.TrimSpace(*link.value) == "" {
			continue
		}
		value := strings.TrimSpace(*link.value)
		if !IsHTTPSLink(value) {
			return Settings{}, &content.FieldError{Field: link.field, Code: CodeNotHTTPS}
		}
		*link.into = &value
	}
	return v, nil
}

// keepUnsent gives the fields of 003 and 006 that the form did not send their
// stored value, so an older form cannot change what it does not know.
func (in Input) keepUnsent(stored Settings, next *Settings) {
	if in.MosqueName == nil {
		next.MosqueName = stored.MosqueName
	}
	if in.MosqueAddress == nil {
		next.MosqueAddress = stored.MosqueAddress
	}
	if in.MosqueMapURL == nil {
		next.MosqueMapURL = stored.MosqueMapURL
	}
	if in.SheikhRoleLine == nil {
		next.SheikhRoleLine = stored.SheikhRoleLine
	}
	next.IntakeOpen = sent(in.QuestionIntakeOpen, stored.IntakeOpen)
	next.DailyLimit = sent(in.QuestionDailyLimit, stored.DailyLimit)
	next.AnswersByTelegram = sent(in.AnswersByTelegram, stored.AnswersByTelegram)
	if in.QuestionClosedMessage == nil {
		next.ClosedMessage = stored.ClosedMessage
	}
	if in.QuestionIntro == nil {
		next.Intro = stored.Intro
	}
}

func sent[T any](value *T, stored T) T {
	if value == nil {
		return stored
	}
	return *value
}

// IsHTTPSLink accepts an absolute https address of a named host. These links
// are printed on every page, so nothing else may get in.
func IsHTTPSLink(value string) bool {
	if len(value) > maxLink || strings.ContainsAny(value, " \t\r\n\"<>\\") {
		return false
	}
	parsed, err := url.Parse(value)
	return err == nil && strings.HasPrefix(value, "https://") && parsed.User == nil &&
		strings.Contains(strings.Trim(parsed.Hostname(), "."), ".")
}

func changesBetween(before, after Settings) map[string]any {
	diff := map[string]any{}
	for _, text := range []struct{ field, before, after string }{
		{"site_name", before.SiteName, after.SiteName},
		{"sheikh_name", before.SheikhName, after.SheikhName},
		{"sheikh_short_name", before.SheikhShortName, after.SheikhShortName},
		{"mosque_line", before.MosqueLine, after.MosqueLine},
		{"youtube_url", deref(before.YouTubeURL), deref(after.YouTubeURL)},
		{"facebook_url", deref(before.FacebookURL), deref(after.FacebookURL)},
		{"telegram_url", deref(before.TelegramURL), deref(after.TelegramURL)},
		{"telegram_bot_url", deref(before.TelegramBotURL), deref(after.TelegramBotURL)},
		{"mosque_name", deref(before.MosqueName), deref(after.MosqueName)},
		{"mosque_address", deref(before.MosqueAddress), deref(after.MosqueAddress)},
		{"mosque_map_url", deref(before.MosqueMapURL), deref(after.MosqueMapURL)},
		{"sheikh_role_line", deref(before.SheikhRoleLine), deref(after.SheikhRoleLine)},
		{"question_intake_open", yesNo(before.IntakeOpen), yesNo(after.IntakeOpen)},
		{"question_closed_message", before.ClosedMessage, after.ClosedMessage},
		{"question_daily_limit", strconv.Itoa(before.DailyLimit), strconv.Itoa(after.DailyLimit)},
		{"answers_by_telegram", yesNo(before.AnswersByTelegram), yesNo(after.AnswersByTelegram)},
	} {
		if text.before != text.after {
			diff[text.field] = []any{text.before, text.after}
		}
	}
	// Long text is only named, as in the content log.
	if before.AboutText != after.AboutText {
		diff["about_text"] = "changed"
	}
	if before.Intro != after.Intro {
		diff["question_intro"] = "changed"
	}
	return diff
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func audit(ctx context.Context, tx pgx.Tx, actor content.Actor, action, targetType, targetID string, revision *int, metadata map[string]any) error {
	event := admin.AuditEvent{
		ActorAccountID: &actor.AccountID, ActorRole: "ADMIN", ActorDescriptor: actor.AccountID,
		Action: action, Module: admin.AuditModuleSettings, TargetType: targetType, TargetID: targetID,
		TargetRevision: revision, Reason: "Changed in the admin area", Metadata: metadata,
	}
	if actor.CorrelationID != "" {
		event.CorrelationID = &actor.CorrelationID
	}
	return admin.WriteAuditEvent(ctx, tx, event)
}
