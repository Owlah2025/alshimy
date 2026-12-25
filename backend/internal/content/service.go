package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/admin"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

// RestoreWindow is how long deleted content can be restored before the purge
// removes it (BR-G5, FR-009).
const RestoreWindow = 30 * 24 * time.Hour

var (
	// ErrNotFound is an unknown or deleted record.
	ErrNotFound = errors.New("content not found")
	// ErrEditConflict means someone else changed the record since it was read
	// (FR-010).
	ErrEditConflict = errors.New("content changed since it was read")
	// ErrNoPlayableMedia refuses publishing with neither video nor audio (BR-C3).
	ErrNoPlayableMedia = errors.New("content has no playable media")
	// ErrStateTransition is a state change data-model.md does not allow.
	ErrStateTransition = errors.New("content state change is not allowed")
	// ErrSeriesDeleted refuses restoring a lesson whose series is itself deleted.
	ErrSeriesDeleted = errors.New("the lesson's series is deleted")
)

// PlaylistImportedError refuses a second live series for one playlist (BR-Y1).
// SeriesID is the series that has it, when it is known.
type PlaylistImportedError struct{ SeriesID string }

func (*PlaylistImportedError) Error() string { return "the playlist is already a series" }

// InUseError refuses deleting a علم or type something still uses (FR-001,
// FR-002). Deleted content counts while it can still be restored.
type InUseError struct{ Count int }

func (e *InUseError) Error() string { return fmt.Sprintf("in use by %d records", e.Count) }

// Codes of a refused field. The browser owns the Arabic wording.
const (
	CodeRequired    = "REQUIRED"
	CodeInvalid     = "INVALID_VALUE"
	CodeTooLong     = "TOO_LONG"
	CodeSlugTaken   = "SLUG_TAKEN"
	CodeNumberTaken = "NUMBER_TAKEN"
	CodeUnknown     = "UNKNOWN_REFERENCE"
	CodeNotYouTube  = "NOT_A_YOUTUBE_VIDEO"
	CodeNotPlaylist = "NOT_A_PLAYLIST"
	// CodePersonalPlaylist is a mix or a list only its owner can open.
	CodePersonalPlaylist = "PERSONAL_PLAYLIST"
	CodeSourceLater      = "VIDEO_SOURCE_NOT_AVAILABLE"
	CodeFileNotReady     = "FILE_NOT_ATTACHABLE"
)

// FieldError is one refused field, named as the client sent it.
type FieldError struct{ Field, Code string }

func (e *FieldError) Error() string { return e.Field + ": " + e.Code }

// Optional is a field of a partial edit: absent, null, or a value.
type Optional[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// Some returns a set value, for callers in Go.
func Some[T any](value T) Optional[T] { return Optional[T]{Set: true, Value: value} }

// None returns an explicit null.
func None[T any]() Optional[T] { return Optional[T]{Set: true, Null: true} }

func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(data, &o.Value)
}

// Actor is who a change is recorded under. The HTTP boundary has already proved
// the role of an admin. A change the site makes itself names its loop in System
// and has no account.
type Actor struct {
	AccountID, CorrelationID string
	System                   string
	// reason says why System changed something. An admin's is always the same.
	reason string
}

// youTubeSync is the site keeping lessons in step with YouTube (spec 004).
var youTubeSync = Actor{System: "youtube-sync", reason: "Follows YouTube"}

// account is NULL for the site itself.
func (a Actor) account() *string {
	if a.System != "" {
		return nil
	}
	return &a.AccountID
}

// Service applies the content rules. Every write runs in one transaction with
// its audit event (BR-G6).
type Service struct {
	db        *pgxpool.Pool
	publicURL func(key string) string
	now       func() time.Time
	cairo     *time.Location
	// youtube is never nil. Without a key every question to it is refused.
	youtube      *youtube.Client
	syncInterval time.Duration
}

type Options struct {
	DB *pgxpool.Pool
	// PublicURL returns the address a public key is served from, or "".
	PublicURL func(key string) string
	// YouTube may be nil for a program that asks it nothing.
	YouTube *youtube.Client
	// SyncInterval is how often an ongoing series is compared with its playlist.
	SyncInterval time.Duration
}

const defaultSyncInterval = 30 * time.Minute

func NewService(options Options) (*Service, error) {
	if options.DB == nil {
		return nil, errors.New("content service requires a database")
	}
	if options.PublicURL == nil {
		options.PublicURL = func(string) string { return "" }
	}
	if options.YouTube == nil {
		options.YouTube = youtube.Unconnected()
	}
	if options.SyncInterval <= 0 {
		options.SyncInterval = defaultSyncInterval
	}
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		return nil, fmt.Errorf("content service: loading Cairo's time: %w", err)
	}
	return &Service{
		db: options.DB, publicURL: options.PublicURL, now: time.Now, cairo: cairo,
		youtube: options.YouTube, syncInterval: options.SyncInterval,
	}, nil
}

// write runs one change in a transaction and turns the database's own refusals
// (two admins racing for one number or address name) into field errors.
func (s *Service) write(ctx context.Context, change func(tx pgx.Tx) error) error {
	return refusal(pgx.BeginFunc(ctx, s.db, change))
}

func refusal(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.ConstraintName {
	case "items_lesson_number_unique":
		return &FieldError{"number", CodeNumberTaken}
	case "series_slug_live", "items_standalone_slug_live", "categories_slug_unique", "item_types_slug_unique":
		return &FieldError{"slug", CodeSlugTaken}
	case "series_category_id_fkey", "items_category_id_fkey":
		return &FieldError{"category_id", CodeUnknown}
	case "items_item_type_id_fkey":
		return &FieldError{"item_type_id", CodeUnknown}
	case "items_publish_needs_media":
		return ErrNoPlayableMedia
	case "series_playlist_live":
		return &PlaylistImportedError{}
	}
	return err
}

func (s *Service) audit(ctx context.Context, tx pgx.Tx, actor Actor, action, targetType, targetID string, revision int, metadata map[string]any) error {
	event := admin.AuditEvent{
		ActorAccountID: actor.account(), ActorRole: "ADMIN", ActorDescriptor: actor.AccountID,
		Action: action, Module: admin.AuditModuleContent, TargetType: targetType, TargetID: targetID,
		Reason: "Changed in the admin area", Metadata: metadata,
	}
	if actor.System != "" {
		event.ActorRole, event.ActorDescriptor, event.Reason = "SYSTEM", actor.System, actor.reason
	}
	if revision > 0 {
		event.TargetRevision = &revision
	}
	if actor.CorrelationID != "" {
		event.CorrelationID = &actor.CorrelationID
	}
	return admin.WriteAuditEvent(ctx, tx, event)
}

// changes collects old and new values for the audit log. Long text is only
// named, not copied into the log.
type changes map[string]any

func (c changes) add(field string, before, after any) {
	if before != after {
		c[field] = []any{before, after}
	}
}

func (c changes) text(field, before, after string) {
	if before != after {
		c[field] = "changed"
	}
}

func requiredText(field string, value string, limit int) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", &FieldError{field, CodeRequired}
	}
	if len([]rune(value)) > limit {
		return "", &FieldError{field, CodeTooLong}
	}
	return value, nil
}

const (
	maxTitle       = 200
	maxName        = 120
	maxDescription = 5000
)

func description(value string) (string, error) {
	value = strings.TrimSpace(value)
	if len([]rune(value)) > maxDescription {
		return "", &FieldError{"description", CodeTooLong}
	}
	return value, nil
}

func validID(field, value string) error {
	if value == "" {
		return &FieldError{field, CodeRequired}
	}
	if _, err := uuid.Parse(value); err != nil {
		return &FieldError{field, CodeInvalid}
	}
	return nil
}

func knownID(id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return ErrNotFound
	}
	return nil
}

// chooseSlug resolves the address name of a new or edited record. A name the
// admin typed must be free; one made from the title gets a suffix instead.
// `taken` reads which of the candidates another live record uses.
func chooseSlug(typed Optional[string], title, fallback string, taken func(string) (bool, error)) (string, error) {
	if typed.Set && !typed.Null && strings.TrimSpace(typed.Value) != "" {
		slug := Slugify(typed.Value)
		if slug == "" {
			return "", &FieldError{"slug", CodeInvalid}
		}
		used, err := taken(slug)
		if err != nil {
			return "", err
		}
		if used {
			return "", &FieldError{"slug", CodeSlugTaken}
		}
		return slug, nil
	}
	base := Slugify(title)
	if base == "" {
		base = fallback
	}
	var failure error
	slug := UniqueSlug(base, func(candidate string) bool {
		used, err := taken(candidate)
		if err != nil {
			failure = err
			return false
		}
		return used
	})
	return slug, failure
}

func exists(ctx context.Context, db querier, query string, args ...any) (bool, error) {
	return one(ctx, db, pgx.RowTo[bool], "SELECT EXISTS ("+query+")", args...)
}

// State is the publication state of a series, lesson or item (BR-C11).
type State string

const (
	StateDraft     State = "draft"
	StatePublished State = "published"
	StateHidden    State = "hidden"
)

// HiddenManual is the reason an admin's own hide records (BR-C11). The other one
// is HiddenRemoved.
const HiddenManual = "manual"

// checkTransition holds data-model.md: draft → published, published ↔ hidden,
// hidden → draft.
func checkTransition(from, to State) error {
	switch {
	case from == StateDraft && to == StatePublished,
		from == StatePublished && to == StateHidden,
		from == StateHidden && to == StatePublished,
		from == StateHidden && to == StateDraft:
		return nil
	case to != StateDraft && to != StatePublished && to != StateHidden:
		return &FieldError{"state", CodeInvalid}
	}
	return ErrStateTransition
}

var stateActions = map[State]string{StateDraft: "UNPUBLISHED", StatePublished: "PUBLISHED", StateHidden: "HIDDEN"}
