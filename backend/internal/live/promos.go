package live

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
)

const (
	ownerPromoImage = "promo_image"

	maxPromoTitle    = 120
	maxPromoSubtitle = 300
	maxPromoButton   = 30

	// CodeUnsafeLink refuses a link that is neither a page of this site nor an
	// https address.
	CodeUnsafeLink = "NOT_A_PAGE_OR_HTTPS"
	// CodeBeforeStart refuses a last day that comes before the first.
	CodeBeforeStart = "BEFORE_START"
)

// Promos keeps the announcements that open the front page while nobody is live
// (US6, BR-L7).
type Promos struct {
	db    *pgxpool.Pool
	files *content.Service
	now   func() time.Time
	cairo *time.Location
}

// NewPromos needs the content service for the pictures: they are files like any
// other.
func NewPromos(db *pgxpool.Pool, files *content.Service) (*Promos, error) {
	if db == nil || files == nil {
		return nil, errors.New("announcements require a database and the content service")
	}
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		return nil, fmt.Errorf("loading Cairo's clock: %w", err)
	}
	return &Promos{db: db, files: files, now: time.Now, cairo: cairo}, nil
}

// today is the day it is in Cairo (BR-G4).
func (s *Promos) today() string { return s.now().In(s.cairo).Format(time.DateOnly) }

// PublicPromo is an announcement as a visitor sees it. It does not say from when
// to when.
type PublicPromo struct {
	Title    string  `json:"title"`
	Subtitle string  `json:"subtitle"`
	ImageURL *string `json:"image_url"`
	Link     string  `json:"link"`
	// ButtonLabel is empty when no admin typed one.
	ButtonLabel string `json:"button_label"`
}

const (
	// Of two at the same time the one that started later is shown (BR-L1).
	latestStart = ` ORDER BY starts_on DESC, created_at DESC, id`
	todayIsIn   = `starts_on <= $1::date AND ends_on >= $1::date`
)

// Current is the announcement of today, or nil.
func (s *Promos) Current(ctx context.Context) (*PublicPromo, error) {
	var promo PublicPromo
	var image *string
	err := s.db.QueryRow(ctx, `
		SELECT title, subtitle, link, button_label, image_asset_id::text FROM public_promos WHERE `+todayIsIn+latestStart+` LIMIT 1`,
		s.today()).Scan(&promo.Title, &promo.Subtitle, &promo.Link, &promo.ButtonLabel, &image)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading today's announcement: %w", err)
	}
	files, err := s.files.Files(ctx, image)
	if err != nil {
		return nil, err
	}
	if image != nil {
		promo.ImageURL = files[*image].URL
	}
	return &promo, nil
}

// Promo is an announcement as an admin keeps it.
type Promo struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Subtitle    string        `json:"subtitle"`
	Image       *content.File `json:"image"`
	Link        string        `json:"link"`
	ButtonLabel string        `json:"button_label"`
	// Both days are in Cairo and included.
	StartsOn string `json:"starts_on"`
	EndsOn   string `json:"ends_on"`
	// When is "now", "later" or "over".
	When string `json:"when"`
	// Shown is true for the one that the site shows today: of two that are "now"
	// only one is.
	Shown   bool `json:"shown"`
	Version int  `json:"version"`

	imageID *string
}

// PromoInput is the fields of an announcement that a request changes. A new one
// needs a title, a link and two days.
type PromoInput struct {
	Title        content.Optional[string] `json:"title"`
	Subtitle     content.Optional[string] `json:"subtitle"`
	ImageAssetID content.Optional[string] `json:"image_asset_id"`
	Link         content.Optional[string] `json:"link"`
	ButtonLabel  content.Optional[string] `json:"button_label"`
	StartsOn     content.Optional[string] `json:"starts_on"`
	EndsOn       content.Optional[string] `json:"ends_on"`
}

const promoSQL = `
	SELECT id::text, title, subtitle, image_asset_id::text, link, button_label,
	       to_char(starts_on, 'YYYY-MM-DD'), to_char(ends_on, 'YYYY-MM-DD'),
	       CASE WHEN starts_on > $1::date THEN 'later' WHEN ends_on < $1::date THEN 'over' ELSE 'now' END,
	       id = (SELECT id FROM promos WHERE ` + todayIsIn + latestStart + ` LIMIT 1), version
	  FROM promos `

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (s *Promos) read(ctx context.Context, db querier, rest string, args ...any) ([]Promo, error) {
	rows, err := db.Query(ctx, promoSQL+rest, append([]any{s.today()}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("reading the announcements: %w", err)
	}
	promos, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Promo, error) {
		var promo Promo
		var shown *bool
		err := row.Scan(&promo.ID, &promo.Title, &promo.Subtitle, &promo.imageID, &promo.Link, &promo.ButtonLabel,
			&promo.StartsOn, &promo.EndsOn, &promo.When, &shown, &promo.Version)
		promo.Shown = shown != nil && *shown
		return promo, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading the announcements: %w", err)
	}
	return promos, nil
}

// withImages adds the files of the pictures.
func (s *Promos) withImages(ctx context.Context, promos []Promo) ([]Promo, error) {
	ids := make([]*string, len(promos))
	for index, promo := range promos {
		ids[index] = promo.imageID
	}
	files, err := s.files.Files(ctx, ids...)
	if err != nil {
		return nil, err
	}
	for index, id := range ids {
		if id == nil {
			continue
		}
		if file, found := files[*id]; found {
			promos[index].Image = &file
		}
	}
	return promos, nil
}

// List is every announcement, the one that starts last first.
func (s *Promos) List(ctx context.Context) ([]Promo, error) {
	promos, err := s.read(ctx, s.db, latestStart)
	if err != nil {
		return nil, err
	}
	return s.withImages(ctx, promos)
}

func (s *Promos) one(ctx context.Context, id string) (Promo, error) {
	promos, err := s.read(ctx, s.db, `WHERE id = $2::uuid`, id)
	if err != nil {
		return Promo{}, err
	}
	if len(promos) == 0 {
		// Another admin deleted it a moment ago.
		return Promo{}, content.ErrNotFound
	}
	promos, err = s.withImages(ctx, promos)
	if err != nil {
		return Promo{}, err
	}
	return promos[0], nil
}

// locked reads an announcement for a change and refuses a stale version.
func (s *Promos) locked(ctx context.Context, tx pgx.Tx, id string, version int) (Promo, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Promo{}, content.ErrNotFound
	}
	promos, err := s.read(ctx, tx, `WHERE id = $2::uuid FOR UPDATE`, id)
	switch {
	case err != nil:
		return Promo{}, err
	case len(promos) == 0:
		return Promo{}, content.ErrNotFound
	case promos[0].Version != version:
		return Promo{}, content.ErrEditConflict
	}
	return promos[0], nil
}

func (s *Promos) Create(ctx context.Context, actor content.Actor, input PromoInput) (Promo, error) {
	next, err := input.over(Promo{})
	if err != nil {
		return Promo{}, err
	}
	id := uuid.NewString()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if next.imageID, err = s.swapImage(ctx, tx, actor, id, nil, input.ImageAssetID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO promos (id, title, subtitle, image_asset_id, link, button_label, starts_on, ends_on, created_by, updated_by)
			VALUES ($1::uuid, $2, $3, $4::uuid, $5, $6, $7::date, $8::date, $9::uuid, $9::uuid)`,
			id, next.Title, next.Subtitle, next.imageID, next.Link, next.ButtonLabel, next.StartsOn, next.EndsOn, actor.AccountID); err != nil {
			return fmt.Errorf("creating an announcement: %w", err)
		}
		first := 1
		return audit(ctx, tx, actor, "PROMO_CREATED", promoTarget, id, &first, next.facts())
	})
	if err != nil {
		return Promo{}, err
	}
	return s.one(ctx, id)
}

// Update changes the fields that the input names of the announcement that the
// admin loaded as `version`.
func (s *Promos) Update(ctx context.Context, actor content.Actor, id string, version int, input PromoInput) (Promo, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		before, err := s.locked(ctx, tx, id, version)
		if err != nil {
			return err
		}
		next, err := input.over(before)
		if err != nil {
			return err
		}
		if next.imageID, err = s.swapImage(ctx, tx, actor, id, before.imageID, input.ImageAssetID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE promos SET title = $2, subtitle = $3, image_asset_id = $4::uuid, link = $5, button_label = $6, starts_on = $7::date,
			       ends_on = $8::date, version = version + 1, updated_by = $9::uuid, updated_at = now()
			 WHERE id = $1::uuid`,
			id, next.Title, next.Subtitle, next.imageID, next.Link, next.ButtonLabel, next.StartsOn, next.EndsOn, actor.AccountID); err != nil {
			return fmt.Errorf("updating an announcement: %w", err)
		}
		changes, old := map[string]any{}, before.facts()
		for field, value := range next.facts() {
			if old[field] != value {
				changes[field] = []any{old[field], value}
			}
		}
		after := version + 1
		return audit(ctx, tx, actor, "PROMO_UPDATED", promoTarget, id, &after, map[string]any{"changes": changes})
	})
	if err != nil {
		return Promo{}, err
	}
	return s.one(ctx, id)
}

// Delete removes an announcement for good (research R13). Its picture goes the
// way of every file that is no longer used.
func (s *Promos) Delete(ctx context.Context, actor content.Actor, id string, version int) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		promo, err := s.locked(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM promos WHERE id = $1::uuid`, id); err != nil {
			return fmt.Errorf("deleting an announcement: %w", err)
		}
		if _, err := s.swapImage(ctx, tx, actor, id, promo.imageID, content.None[string]()); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "PROMO_DELETED", promoTarget, id, &version, promo.facts())
	})
}

func (s *Promos) swapImage(ctx context.Context, tx pgx.Tx, actor content.Actor, id string, current *string, wanted content.Optional[string]) (*string, error) {
	return s.files.SwapFile(ctx, tx, actor, "image_asset_id", current, wanted, media.KindImage, ownerPromoImage, id)
}

// facts is an announcement in the audit log.
func (p Promo) facts() map[string]any {
	image := ""
	if p.imageID != nil {
		image = *p.imageID
	}
	return map[string]any{
		"title": p.Title, "subtitle": p.Subtitle, "image_asset_id": image, "link": p.Link, "button_label": p.ButtonLabel,
		"starts_on": p.StartsOn, "ends_on": p.EndsOn,
	}
}

// over puts the input over an announcement and checks the result as a whole. The
// picture is left to swapImage.
func (in PromoInput) over(promo Promo) (Promo, error) {
	refuse := func(field, code string) (Promo, error) {
		return Promo{}, &content.FieldError{Field: field, Code: code}
	}
	for _, text := range []struct {
		field    string
		input    content.Optional[string]
		limit    int
		required bool
		value    *string
	}{
		{"title", in.Title, maxPromoTitle, true, &promo.Title},
		{"subtitle", in.Subtitle, maxPromoSubtitle, false, &promo.Subtitle},
		{"button_label", in.ButtonLabel, maxPromoButton, false, &promo.ButtonLabel},
		{"link", in.Link, maxLink, true, &promo.Link},
		{"starts_on", in.StartsOn, len(time.DateOnly), true, &promo.StartsOn},
		{"ends_on", in.EndsOn, len(time.DateOnly), true, &promo.EndsOn},
	} {
		if text.input.Set {
			*text.value = strings.TrimSpace(text.input.Value)
		}
		switch {
		case text.required && *text.value == "":
			return refuse(text.field, content.CodeRequired)
		case utf8.RuneCountInString(*text.value) > text.limit:
			return refuse(text.field, content.CodeTooLong)
		case strings.ContainsRune(*text.value, 0):
			return refuse(text.field, content.CodeInvalid)
		}
	}
	if !safeLink(promo.Link) {
		return refuse("link", CodeUnsafeLink)
	}
	for _, day := range []struct{ field, value string }{{"starts_on", promo.StartsOn}, {"ends_on", promo.EndsOn}} {
		if date, err := time.Parse(time.DateOnly, day.value); err != nil || date.Year() < 2000 {
			return refuse(day.field, content.CodeInvalid)
		}
	}
	if promo.EndsOn < promo.StartsOn {
		return refuse("ends_on", CodeBeforeStart)
	}
	return promo, nil
}

// safeLink accepts a path of this site or an https address. A browser reads
// //host and /\host as another site, and drops a tab or a new line inside an
// address before it reads it.
func safeLink(link string) bool {
	if strings.ContainsFunc(link, func(r rune) bool { return r == '\\' || unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	if strings.HasPrefix(link, "/") {
		return !strings.HasPrefix(link, "//")
	}
	return settings.IsHTTPSLink(link)
}
