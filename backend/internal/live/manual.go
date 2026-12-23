package live

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Owlah2025/alshimy/backend/internal/admin"
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
)

const (
	// manualLasts ends a stream that nobody stopped (BR-L3).
	manualLasts = 6 * time.Hour
	maxLink     = 500
	maxTitle    = 200

	// CodeWrongPlatform refuses a link that is not one of the chosen platform.
	CodeWrongPlatform = "WRONG_PLATFORM"
)

// AlreadyOnError refuses a second manual stream (FR-030).
type AlreadyOnError struct{ On Manual }

func (*AlreadyOnError) Error() string { return "a manual stream is on already" }

// ManualInput is what an admin types. ShowAs may be left out: the player is then
// used where there is one.
type ManualInput struct {
	Platform string `json:"platform"`
	URL      string `json:"url"`
	Title    string `json:"title"`
	ShowAs   string `json:"show_as"`
}

// Manual is a manual stream as the admins see it.
type Manual struct {
	ID        string    `json:"id"`
	Platform  string    `json:"platform"`
	URL       string    `json:"url"`
	EmbedURL  *string   `json:"embed_url"`
	ShowAs    string    `json:"show_as"`
	Title     *string   `json:"title"`
	StartedBy string    `json:"started_by"`
	StartedAt time.Time `json:"started_at"`
	EndsAt    time.Time `json:"ends_at"`
}

// Preview is what a start would show, before anyone sees it.
type Preview struct {
	EmbedURL *string `json:"embed_url"`
	ShowAs   string  `json:"show_as"`
}

// chosen is a checked ManualInput.
type chosen struct {
	platform, url, showAs string
	videoID, title        *string
}

var (
	facebookHosts = []string{"facebook.com", "www.facebook.com", "m.facebook.com", "web.facebook.com"}
	// A short link always becomes a card: whether the player takes it is not
	// documented, and the server opens no link that a person pasted (research R11).
	facebookShortHost = "fb.watch"
	telegramHosts     = []string{"t.me", "telegram.me"}
)

// hasPlayer is whether the platform's own player can show the address.
func hasPlayer(platform, address string) bool {
	return platform == YouTube || embedURL(platform, address) != nil
}

// embedURL is the address of Facebook's player for a video, nil for everything
// else. The browser never builds one.
func embedURL(platform, address string) *string {
	parsed, err := url.Parse(address)
	if err != nil || platform != Facebook || !slices.Contains(facebookHosts, parsed.Hostname()) {
		return nil
	}
	parsed.Host = "www.facebook.com"
	embed := "https://www.facebook.com/plugins/video.php?" + url.Values{"href": {parsed.String()}, "show_text": {"false"}}.Encode()
	return &embed
}

func (input ManualInput) check() (chosen, error) {
	title := strings.TrimSpace(input.Title)
	if utf8.RuneCountInString(title) > maxTitle {
		return chosen{}, &content.FieldError{Field: "title", Code: content.CodeTooLong}
	}
	if strings.ContainsRune(title, 0) {
		return chosen{}, &content.FieldError{Field: "title", Code: content.CodeInvalid}
	}
	checked := chosen{platform: input.Platform, showAs: input.ShowAs}
	if title != "" {
		checked.title = &title
	}
	if err := checked.address(strings.TrimSpace(input.URL)); err != nil {
		return chosen{}, err
	}
	player := hasPlayer(checked.platform, checked.url)
	switch {
	case input.ShowAs == "" && player:
		checked.showAs = Player
	case input.ShowAs == "":
		checked.showAs = Card
	case input.ShowAs == Card, input.ShowAs == Player && player:
	default:
		return chosen{}, &content.FieldError{Field: "show_as", Code: content.CodeInvalid}
	}
	return checked, nil
}

// address checks the link against the platform (FR-029).
func (c *chosen) address(link string) error {
	refuse := func(code string) error { return &content.FieldError{Field: "url", Code: code} }
	if !slices.Contains([]string{YouTube, Facebook, Telegram, Other}, c.platform) {
		return &content.FieldError{Field: "platform", Code: content.CodeInvalid}
	}
	if link == "" {
		return refuse(content.CodeRequired)
	}
	if c.platform == YouTube {
		id, err := content.ParseYouTubeID(link)
		if err != nil {
			return refuse(CodeWrongPlatform)
		}
		c.videoID, c.url = &id, content.YouTubeURL(id)
		return nil
	}
	if utf8.RuneCountInString(link) > maxLink {
		return refuse(content.CodeTooLong)
	}
	parsed, err := url.Parse(link)
	if err != nil || !settings.IsHTTPSLink(link) {
		return refuse(settings.CodeNotHTTPS)
	}
	// A name is compared as a browser reads it. One with a port is another server.
	parsed.Host = strings.ToLower(parsed.Host)
	host := parsed.Host
	if host != parsed.Hostname() {
		return refuse(content.CodeInvalid)
	}
	if (c.platform == Facebook && host != facebookShortHost && !slices.Contains(facebookHosts, host)) ||
		(c.platform == Telegram && !slices.Contains(telegramHosts, host)) {
		return refuse(CodeWrongPlatform)
	}
	if c.url = parsed.String(); utf8.RuneCountInString(c.url) > maxLink {
		return refuse(content.CodeTooLong)
	}
	return nil
}

// Preview says how a stream would be shown. It stores nothing.
func (s *Service) Preview(input ManualInput) (Preview, error) {
	checked, err := input.check()
	if err != nil {
		return Preview{}, err
	}
	return Preview{EmbedURL: embedURL(checked.platform, checked.url), ShowAs: checked.showAs}, nil
}

// Start puts a stream on the site. Two admins who start at the same moment get
// one stream: a unique index decides.
func (s *Service) Start(ctx context.Context, actor content.Actor, input ManualInput) (Manual, error) {
	checked, err := input.check()
	if err != nil {
		return Manual{}, err
	}
	now := s.now()
	var id string
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// One that is over by its time is closed here, so no job has to do it.
		if _, err := tx.Exec(ctx, `UPDATE live_overrides SET stopped_at = ends_at WHERE stopped_at IS NULL AND ends_at <= $1`, now); err != nil {
			return fmt.Errorf("closing an old manual stream: %w", err)
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO live_overrides (platform, url, youtube_video_id, show_as, title, started_by, started_at, ends_at)
			VALUES ($1, $2, $3, $4, $5, $6::uuid, $7, $8) RETURNING id::text`,
			checked.platform, checked.url, checked.videoID, checked.showAs, checked.title, actor.AccountID, now, now.Add(manualLasts)).Scan(&id); err != nil {
			return fmt.Errorf("starting a manual stream: %w", err)
		}
		return audit(ctx, tx, actor, "LIVE_STARTED", overrideTarget, id, nil, map[string]any{"platform": checked.platform, "url": checked.url, "show_as": checked.showAs})
	})
	var refused *pgconn.PgError
	if errors.As(err, &refused) && refused.ConstraintName == "live_overrides_one_on" {
		on, readErr := s.manualOn(ctx)
		if readErr != nil {
			return Manual{}, readErr
		}
		if on == nil {
			// It was stopped in the meantime, so there is room now.
			return s.Start(ctx, actor, input)
		}
		return Manual{}, &AlreadyOnError{On: *on}
	}
	if err != nil {
		return Manual{}, err
	}
	return s.manual(ctx, `o.id = $1::uuid`, id)
}

// Stop ends a manual stream. One that is over already stays as it is.
func (s *Service) Stop(ctx context.Context, actor content.Actor, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return content.ErrNotFound
	}
	now := s.now()
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var on bool
		err := tx.QueryRow(ctx, `SELECT stopped_at IS NULL AND ends_at > $2 FROM live_overrides WHERE id = $1::uuid FOR UPDATE`, id, now).Scan(&on)
		if errors.Is(err, pgx.ErrNoRows) {
			return content.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("reading a manual stream: %w", err)
		}
		if !on {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE live_overrides SET stopped_at = $2, stopped_by = $3::uuid WHERE id = $1::uuid`, id, now, actor.AccountID); err != nil {
			return fmt.Errorf("stopping a manual stream: %w", err)
		}
		return audit(ctx, tx, actor, "LIVE_STOPPED", overrideTarget, id, nil, map[string]any{})
	})
}

func (s *Service) manualOn(ctx context.Context) (*Manual, error) {
	on, err := s.manual(ctx, `o.stopped_at IS NULL AND o.ends_at > $1`, s.now())
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &on, err
}

func (s *Service) manual(ctx context.Context, where string, argument any) (Manual, error) {
	var manual Manual
	err := s.db.QueryRow(ctx, `
		SELECT o.id::text, o.platform, o.url, o.show_as, o.title, a.display_name, o.started_at, o.ends_at
		  FROM live_overrides o JOIN accounts a ON a.id = o.started_by WHERE `+where, argument).Scan(
		&manual.ID, &manual.Platform, &manual.URL, &manual.ShowAs, &manual.Title, &manual.StartedBy, &manual.StartedAt, &manual.EndsAt)
	if err != nil {
		return manual, fmt.Errorf("reading the manual stream: %w", err)
	}
	if manual.ShowAs == Player {
		manual.EmbedURL = embedURL(manual.Platform, manual.URL)
	}
	return manual, nil
}

// What an audit event is about.
const (
	overrideTarget = "LIVE_OVERRIDE"
	promoTarget    = "PROMO"
)

func audit(ctx context.Context, tx pgx.Tx, actor content.Actor, action, targetType, targetID string, revision *int, metadata map[string]any) error {
	event := admin.AuditEvent{
		ActorAccountID: &actor.AccountID, ActorRole: "ADMIN", ActorDescriptor: actor.AccountID,
		Action: action, Module: admin.AuditModuleContent, TargetType: targetType, TargetID: targetID,
		TargetRevision: revision, Reason: "Changed in the admin area", Metadata: metadata,
	}
	if actor.CorrelationID != "" {
		event.CorrelationID = &actor.CorrelationID
	}
	return admin.WriteAuditEvent(ctx, tx, event)
}
