// Package schedule holds the weekly lessons at the mosque: what an admin keeps
// (FR-028, FR-030) and what a visitor sees of it (FR-029, spec 003).
package schedule

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/admin"
	"github.com/Owlah2025/alshimy/backend/internal/content"
)

const (
	maxTime   = 40
	maxTitle  = 200
	maxNote   = 120
	maxNotice = 300
)

// Service reads and writes the schedule. Every write runs in one transaction
// with its audit event (BR-G6), and refuses with the content admin's errors, so
// both speak to the browser the same way.
type Service struct {
	db    *pgxpool.Pool
	now   func() time.Time
	cairo *time.Location
}

func NewService(db *pgxpool.Pool) (*Service, error) {
	if db == nil {
		return nil, errors.New("schedule service requires a database")
	}
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		return nil, fmt.Errorf("loading Cairo's clock: %w", err)
	}
	return &Service{db: db, now: time.Now, cairo: cairo}, nil
}

// today is the day it is in Cairo (BR-G4).
func (s *Service) today() string { return s.now().In(s.cairo).Format(time.DateOnly) }

// Lesson is one entry of the week, as a visitor sees it.
type Lesson struct {
	// Weekday is 1 for Saturday to 7 for Friday.
	Weekday  int    `json:"weekday"`
	TimeText string `json:"time_text"`
	Title    string `json:"title"`
	Note     string `json:"note"`
	// Series is null when the entry has none, or one that is not public now.
	Series *LessonSeries `json:"series"`
	// Notice and Cancelled say nothing after the notice's last day.
	Notice    *string `json:"notice"`
	Cancelled bool    `json:"cancelled"`
}

// LessonSeries is where an entry leads to, and the علم of it.
type LessonSeries struct {
	Slug     string   `json:"slug"`
	Category Category `json:"category"`
}

type Category struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// Week is the active entries from Saturday to Friday. The title is the one
// typed on the entry, never the series' own, so a series that is not public
// cannot be named here.
func (s *Service) Week(ctx context.Context) ([]Lesson, error) {
	rows, err := s.db.Query(ctx, `
		SELECT e.weekday, e.time_text, e.title, e.note, s.slug, c.name, c.slug,
		       CASE WHEN e.notice_until >= $1::date THEN e.notice END, e.cancelled AND e.notice_until >= $1::date
		  FROM schedule_entries e
		  LEFT JOIN public_series s ON s.id = e.series_id
		  LEFT JOIN categories c ON c.id = s.category_id
		 WHERE e.active ORDER BY `+weekOrder, s.today())
	if err != nil {
		return nil, fmt.Errorf("reading the week: %w", err)
	}
	week, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Lesson, error) {
		var lesson Lesson
		var slug, category, categorySlug *string
		err := row.Scan(&lesson.Weekday, &lesson.TimeText, &lesson.Title, &lesson.Note, &slug, &category, &categorySlug,
			&lesson.Notice, &lesson.Cancelled)
		if slug != nil && category != nil && categorySlug != nil {
			lesson.Series = &LessonSeries{Slug: *slug, Category: Category{Name: *category, Slug: *categorySlug}}
		}
		return lesson, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading the week: %w", err)
	}
	return week, nil
}

// Entry is a weekly lesson as an admin keeps it.
type Entry struct {
	ID       string       `json:"id"`
	Weekday  int          `json:"weekday"`
	TimeText string       `json:"time_text"`
	Title    string       `json:"title"`
	Series   *EntrySeries `json:"series"`
	Note     string       `json:"note"`
	Active   bool         `json:"active"`
	Notice   *string      `json:"notice"`
	// NoticeUntil is the last day, in Cairo, on which the notice shows.
	NoticeUntil *string `json:"notice_until"`
	// NoticeEnded is true once that day is over: the site no longer shows it.
	NoticeEnded bool `json:"notice_ended"`
	Cancelled   bool `json:"cancelled"`
	Version     int  `json:"version"`
}

// EntrySeries is the series of an entry, and whether its page is public now.
type EntrySeries struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Public bool   `json:"public"`
}

// Input is the fields of an entry that a request changes. A new entry needs a
// day, a time and a title.
type Input struct {
	Weekday     content.Optional[int]    `json:"weekday"`
	TimeText    content.Optional[string] `json:"time_text"`
	Title       content.Optional[string] `json:"title"`
	SeriesID    content.Optional[string] `json:"series_id"`
	Note        content.Optional[string] `json:"note"`
	Active      content.Optional[bool]   `json:"active"`
	Notice      content.Optional[string] `json:"notice"`
	NoticeUntil content.Optional[string] `json:"notice_until"`
	Cancelled   content.Optional[bool]   `json:"cancelled"`
}

const (
	weekOrder = `e.weekday, e.sort_order, e.created_at, e.id`
	entrySQL  = `
		SELECT e.id::text, e.weekday, e.time_text, e.title, s.id::text, s.title,
		       EXISTS (SELECT 1 FROM public_series p WHERE p.id = e.series_id), e.note, e.active,
		       e.notice, to_char(e.notice_until, 'YYYY-MM-DD'), COALESCE(e.notice_until < $1::date, false), e.cancelled, e.version
		  FROM schedule_entries e LEFT JOIN series s ON s.id = e.series_id `
)

func scanEntry(row pgx.CollectableRow) (Entry, error) {
	var entry Entry
	var seriesID, seriesTitle *string
	var public bool
	err := row.Scan(&entry.ID, &entry.Weekday, &entry.TimeText, &entry.Title, &seriesID, &seriesTitle, &public, &entry.Note, &entry.Active,
		&entry.Notice, &entry.NoticeUntil, &entry.NoticeEnded, &entry.Cancelled, &entry.Version)
	if seriesID != nil && seriesTitle != nil {
		entry.Series = &EntrySeries{ID: *seriesID, Title: *seriesTitle, Public: public}
	}
	return entry, err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (s *Service) entries(ctx context.Context, db querier, rest string, args ...any) ([]Entry, error) {
	rows, err := db.Query(ctx, entrySQL+rest, append([]any{s.today()}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("reading the schedule: %w", err)
	}
	entries, err := pgx.CollectRows(rows, scanEntry)
	if err != nil {
		return nil, fmt.Errorf("reading the schedule: %w", err)
	}
	return entries, nil
}

func (s *Service) entry(ctx context.Context, tx pgx.Tx, id, lock string) (Entry, error) {
	entries, err := s.entries(ctx, tx, `WHERE e.id = $2::uuid `+lock, id)
	if err != nil {
		return Entry{}, err
	}
	if len(entries) == 0 {
		return Entry{}, content.ErrNotFound
	}
	return entries[0], nil
}

// locked reads an entry for a change and refuses a stale version.
func (s *Service) locked(ctx context.Context, tx pgx.Tx, id string, version int) (Entry, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Entry{}, content.ErrNotFound
	}
	entry, err := s.entry(ctx, tx, id, `FOR UPDATE OF e`)
	if err == nil && entry.Version != version {
		err = content.ErrEditConflict
	}
	return entry, err
}

// List is every entry, active or not, in the order of the week.
func (s *Service) List(ctx context.Context) ([]Entry, error) {
	return s.entries(ctx, s.db, `ORDER BY `+weekOrder)
}

// Create adds an entry at the end of its day.
func (s *Service) Create(ctx context.Context, actor content.Actor, input Input) (Entry, error) {
	var created Entry
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		next, err := input.apply(ctx, tx, Entry{Active: true})
		if err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `
			INSERT INTO schedule_entries (weekday, time_text, title, series_id, note, active, notice, notice_until, cancelled,
			       sort_order, created_by, updated_by)
			SELECT $1, $2, $3, $4::uuid, $5, $6, $7, $8::date, $9, COALESCE(max(sort_order), 0) + 1, $10::uuid, $10::uuid
			  FROM schedule_entries RETURNING id::text`,
			next.Weekday, next.TimeText, next.Title, next.seriesID(), next.Note, next.Active, next.Notice, next.NoticeUntil, next.Cancelled,
			actor.AccountID).Scan(&id); err != nil {
			return fmt.Errorf("creating a schedule entry: %w", err)
		}
		if created, err = s.entry(ctx, tx, id, ""); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "SCHEDULE_ENTRY_CREATED", id, &created.Version, created.facts())
	})
	return created, err
}

// Update changes the fields that the input names of the entry that the admin
// loaded as `version`.
func (s *Service) Update(ctx context.Context, actor content.Actor, id string, version int, input Input) (Entry, error) {
	var updated Entry
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		before, err := s.locked(ctx, tx, id, version)
		if err != nil {
			return err
		}
		next, err := input.apply(ctx, tx, before)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE schedule_entries SET weekday = $2, time_text = $3, title = $4, series_id = $5::uuid, note = $6, active = $7,
			       notice = $8, notice_until = $9::date, cancelled = $10, version = version + 1, updated_by = $11::uuid, updated_at = now()
			 WHERE id = $1::uuid`,
			id, next.Weekday, next.TimeText, next.Title, next.seriesID(), next.Note, next.Active,
			next.Notice, next.NoticeUntil, next.Cancelled, actor.AccountID); err != nil {
			return fmt.Errorf("updating a schedule entry: %w", err)
		}
		if updated, err = s.entry(ctx, tx, id, ""); err != nil {
			return err
		}
		changes, old := map[string]any{}, before.facts()
		for field, value := range updated.facts() {
			if old[field] != value {
				changes[field] = []any{old[field], value}
			}
		}
		return audit(ctx, tx, actor, "SCHEDULE_ENTRY_UPDATED", id, &updated.Version, map[string]any{"changes": changes})
	})
	return updated, err
}

// Order sets the whole order. The list must name every entry exactly once, so
// an order made before someone added or removed one is refused.
func (s *Service) Order(ctx context.Context, actor content.Actor, ids []string) ([]Entry, error) {
	var ordered []Entry
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text FROM schedule_entries ORDER BY id FOR UPDATE`)
		if err != nil {
			return fmt.Errorf("reading the schedule: %w", err)
		}
		current, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("reading the schedule: %w", err)
		}
		if !slices.Equal(slices.Sorted(slices.Values(current)), slices.Sorted(slices.Values(ids))) {
			return content.ErrEditConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE schedule_entries e SET sort_order = o.position, updated_by = $2::uuid, updated_at = now()
			FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, position) WHERE e.id = o.id`, ids, actor.AccountID); err != nil {
			return fmt.Errorf("ordering the schedule: %w", err)
		}
		if ordered, err = s.entries(ctx, tx, `ORDER BY `+weekOrder); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "SCHEDULE_REORDERED", "all", nil, map[string]any{"order": ids})
	})
	return ordered, err
}

// Delete removes an entry for good: it is one line of text (research R11).
func (s *Service) Delete(ctx context.Context, actor content.Actor, id string, version int) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		entry, err := s.locked(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM schedule_entries WHERE id = $1::uuid`, id); err != nil {
			return fmt.Errorf("deleting a schedule entry: %w", err)
		}
		return audit(ctx, tx, actor, "SCHEDULE_ENTRY_DELETED", id, &version, entry.facts())
	})
}

func (e Entry) seriesID() *string {
	if e.Series == nil {
		return nil
	}
	return &e.Series.ID
}

// facts is an entry in the audit log.
func (e Entry) facts() map[string]any {
	return map[string]any{
		"weekday": e.Weekday, "time_text": e.TimeText, "title": e.Title, "series_id": deref(e.seriesID()), "note": e.Note,
		"active": e.Active, "notice": deref(e.Notice), "notice_until": deref(e.NoticeUntil), "cancelled": e.Cancelled,
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// apply puts the input over an entry and checks the result as a whole.
func (in Input) apply(ctx context.Context, tx pgx.Tx, entry Entry) (Entry, error) {
	if in.Weekday.Set {
		entry.Weekday = in.Weekday.Value
	}
	if entry.Weekday == 0 {
		return entry, &content.FieldError{Field: "weekday", Code: content.CodeRequired}
	}
	if entry.Weekday < 1 || entry.Weekday > 7 {
		return entry, &content.FieldError{Field: "weekday", Code: content.CodeInvalid}
	}
	notice, noticeUntil := deref(entry.Notice), deref(entry.NoticeUntil)
	for _, text := range []struct {
		field string
		input content.Optional[string]
		limit int
		value *string
	}{
		{"time_text", in.TimeText, maxTime, &entry.TimeText},
		{"title", in.Title, maxTitle, &entry.Title},
		{"note", in.Note, maxNote, &entry.Note},
		{"notice", in.Notice, maxNotice, &notice},
	} {
		if text.input.Set {
			*text.value = strings.TrimSpace(text.input.Value)
		}
		if *text.value == "" && (text.field == "time_text" || text.field == "title") {
			return entry, &content.FieldError{Field: text.field, Code: content.CodeRequired}
		}
		if len([]rune(*text.value)) > text.limit {
			return entry, &content.FieldError{Field: text.field, Code: content.CodeTooLong}
		}
	}
	if in.Active.Set {
		entry.Active = in.Active.Value
	}
	if in.Cancelled.Set {
		entry.Cancelled = in.Cancelled.Value
	}
	if in.NoticeUntil.Set {
		noticeUntil = strings.TrimSpace(in.NoticeUntil.Value)
	}

	// A notice says something until a day; a cancelled lesson says why.
	entry.Notice, entry.NoticeUntil = nil, nil
	switch {
	case notice == "" && entry.Cancelled:
		return entry, &content.FieldError{Field: "notice", Code: content.CodeRequired}
	case notice == "" && noticeUntil != "" && in.NoticeUntil.Set:
		return entry, &content.FieldError{Field: "notice", Code: content.CodeRequired}
	case notice != "" && noticeUntil == "":
		return entry, &content.FieldError{Field: "notice_until", Code: content.CodeRequired}
	case notice != "":
		if day, err := time.Parse(time.DateOnly, noticeUntil); err != nil || day.Year() < 2000 {
			return entry, &content.FieldError{Field: "notice_until", Code: content.CodeInvalid}
		}
		entry.Notice, entry.NoticeUntil = &notice, &noticeUntil
	}
	return entry, in.chooseSeries(ctx, tx, &entry)
}

// chooseSeries takes a public series. The one an entry already has stays with
// it, whatever became of that series since.
func (in Input) chooseSeries(ctx context.Context, tx pgx.Tx, entry *Entry) error {
	id := strings.TrimSpace(in.SeriesID.Value)
	if !in.SeriesID.Set || id == deref(entry.seriesID()) {
		return nil
	}
	if id == "" {
		entry.Series = nil
		return nil
	}
	if _, err := uuid.Parse(id); err != nil {
		return &content.FieldError{Field: "series_id", Code: content.CodeInvalid}
	}
	chosen := EntrySeries{Public: true}
	err := tx.QueryRow(ctx, `SELECT id::text, title FROM public_series WHERE id = $1::uuid`, id).Scan(&chosen.ID, &chosen.Title)
	if errors.Is(err, pgx.ErrNoRows) {
		return &content.FieldError{Field: "series_id", Code: content.CodeUnknown}
	}
	if err != nil {
		return fmt.Errorf("reading the series of an entry: %w", err)
	}
	entry.Series = &chosen
	return nil
}

func audit(ctx context.Context, tx pgx.Tx, actor content.Actor, action, targetID string, revision *int, metadata map[string]any) error {
	event := admin.AuditEvent{
		ActorAccountID: &actor.AccountID, ActorRole: "ADMIN", ActorDescriptor: actor.AccountID,
		Action: action, Module: admin.AuditModuleSettings, TargetType: "SCHEDULE_ENTRY", TargetID: targetID,
		TargetRevision: revision, Reason: "Changed in the admin area", Metadata: metadata,
	}
	if actor.CorrelationID != "" {
		event.CorrelationID = &actor.CorrelationID
	}
	return admin.WriteAuditEvent(ctx, tx, event)
}
