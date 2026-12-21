// Package settings holds what an admin can change about the site itself: the
// sheikh's identity and channel links (BR-G7), and the list of admins (BR-A6).
package settings

import (
	"context"
	"errors"
	"fmt"
	"net/url"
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
// A channel with no link is null and is hidden.
type Public struct {
	SiteName        string  `json:"site_name"`
	SheikhName      string  `json:"sheikh_name"`
	SheikhShortName string  `json:"sheikh_short_name"`
	MosqueLine      string  `json:"mosque_line"`
	YouTubeURL      *string `json:"youtube_url"`
	FacebookURL     *string `json:"facebook_url"`
	TelegramURL     *string `json:"telegram_url"`
	TelegramBotURL  *string `json:"telegram_bot_url"`
}

// Settings adds what only the admin area shows. The about text is the sheikh's
// own and stays out of the public answer until spec 003 shows it.
type Settings struct {
	Public
	AboutText string    `json:"about_text"`
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Input is a whole new set of settings. A text left out is refused rather than
// read as empty; a link that is null, left out or blank is removed.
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
}

const (
	// CodeNotHTTPS is the code of a refused link.
	CodeNotHTTPS = "NOT_AN_HTTPS_LINK"
	maxAboutText = 20000
	maxLink      = 500
)

func (s *Service) Get(ctx context.Context) (Settings, error) { return read(ctx, s.db, "") }

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func read(ctx context.Context, db queryer, lock string) (Settings, error) {
	var v Settings
	err := db.QueryRow(ctx, `
		SELECT site_name, sheikh_name, sheikh_short_name, mosque_line, about_text,
		       youtube_url, facebook_url, telegram_url, telegram_bot_url, version, updated_at
		  FROM site_settings WHERE id = 1 `+lock).Scan(
		&v.SiteName, &v.SheikhName, &v.SheikhShortName, &v.MosqueLine, &v.AboutText,
		&v.YouTubeURL, &v.FacebookURL, &v.TelegramURL, &v.TelegramBotURL, &v.Version, &v.UpdatedAt)
	if err != nil {
		return Settings{}, fmt.Errorf("reading site settings: %w", err)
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
		before, err := read(ctx, tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		if before.Version != version {
			return content.ErrEditConflict
		}
		diff := changesBetween(before, next)
		if len(diff) == 0 {
			saved = before
			return nil
		}
		if _, err := tx.Exec(ctx, `
			UPDATE site_settings SET site_name = $1, sheikh_name = $2, sheikh_short_name = $3, mosque_line = $4,
			       about_text = $5, youtube_url = $6, facebook_url = $7, telegram_url = $8, telegram_bot_url = $9,
			       version = version + 1, updated_by = $10::uuid, updated_at = $11
			 WHERE id = 1`,
			next.SiteName, next.SheikhName, next.SheikhShortName, next.MosqueLine, next.AboutText,
			next.YouTubeURL, next.FacebookURL, next.TelegramURL, next.TelegramBotURL, actor.AccountID, s.now().UTC(),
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
	for _, link := range []struct {
		field string
		value *string
		into  **string
	}{
		{"youtube_url", in.YouTubeURL, &v.YouTubeURL},
		{"facebook_url", in.FacebookURL, &v.FacebookURL},
		{"telegram_url", in.TelegramURL, &v.TelegramURL},
		{"telegram_bot_url", in.TelegramBotURL, &v.TelegramBotURL},
	} {
		if link.value == nil || strings.TrimSpace(*link.value) == "" {
			continue
		}
		value := strings.TrimSpace(*link.value)
		if !isHTTPSLink(value) {
			return Settings{}, &content.FieldError{Field: link.field, Code: CodeNotHTTPS}
		}
		*link.into = &value
	}
	return v, nil
}

// isHTTPSLink accepts an absolute https address of a named host. These links
// are printed on every page, so nothing else may get in.
func isHTTPSLink(value string) bool {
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
	} {
		if text.before != text.after {
			diff[text.field] = []any{text.before, text.after}
		}
	}
	// Long text is only named, as in the content log.
	if before.AboutText != after.AboutText {
		diff["about_text"] = "changed"
	}
	return diff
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
