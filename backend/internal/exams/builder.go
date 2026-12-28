package exams

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/admin"
	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// When the right answers appear (BR-E9).
const (
	RevealFinal = "final"
	RevealEach  = "each"
)

var (
	// ErrExamExists refuses a second exam of a series (BR-E1).
	ErrExamExists = errors.New("the series has an exam")
	// ErrHasAttempts refuses deleting an exam that somebody took.
	ErrHasAttempts = errors.New("the exam has attempts")
	// ErrChoosePublishing: only wording changed and there are attempts, so an admin says what it is (FR-019).
	ErrChoosePublishing = errors.New("a correction or a new version")
)

// IncompleteError names everything that is missing before publishing (FR-018).
type IncompleteError struct{ Missing []Gap }

func (e *IncompleteError) Error() string { return fmt.Sprintf("%d things are missing", len(e.Missing)) }

// Service applies the rules about exams. Every write of an admin runs in one
// transaction with its audit event (BR-G6).
type Service struct {
	db  *pgxpool.Pool
	now func() time.Time
	// cairo is for the times in the file of results.
	cairo *time.Location
}

func NewService(db *pgxpool.Pool) (*Service, error) {
	if db == nil {
		return nil, errors.New("exams: a database is required")
	}
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		return nil, fmt.Errorf("exams: no time zone for Cairo: %w", err)
	}
	return &Service{db: db, now: time.Now, cairo: cairo}, nil
}

// Settings are no part of a version. They hold from the next start on (BR-E10).
type Settings struct {
	// DurationMin and MaxAttempts are nil until an admin sets them: neither has a default (BR-E4).
	DurationMin *int   `json:"duration_min"`
	MaxAttempts *int   `json:"max_attempts"`
	PassPct     int    `json:"pass_pct"`
	Shuffle     bool   `json:"shuffle"`
	Reveal      string `json:"reveal"`
}

type SettingsInput struct {
	DurationMin content.Optional[int]    `json:"duration_min"`
	MaxAttempts content.Optional[int]    `json:"max_attempts"`
	PassPct     content.Optional[int]    `json:"pass_pct"`
	Shuffle     content.Optional[bool]   `json:"shuffle"`
	Reveal      content.Optional[string] `json:"reveal"`
}

// apply checks every field and names what changed for the audit log.
func (input SettingsInput) apply(settings Settings, published bool) (Settings, map[string]any, error) {
	changed := map[string]any{}
	number := func(field string, wanted content.Optional[int], target **int, least, most int, canBeEmpty bool) error {
		if !wanted.Set {
			return nil
		}
		if wanted.Null {
			if !canBeEmpty {
				return refused(field, content.CodeRequired)
			}
			if *target != nil {
				changed[field], *target = []any{**target, nil}, nil
			}
			return nil
		}
		if err := between(field, &wanted.Value, least, most); err != nil {
			return err
		}
		if before := *target; before == nil || *before != wanted.Value {
			var old any
			if before != nil {
				old = *before
			}
			changed[field], *target = []any{old, wanted.Value}, &wanted.Value
		}
		return nil
	}
	passPct := &settings.PassPct
	if err := errors.Join(
		number("duration_min", input.DurationMin, &settings.DurationMin, minDuration, maxDuration, !published),
		number("max_attempts", input.MaxAttempts, &settings.MaxAttempts, minAttempts, maxAttempts, !published),
		number("pass_pct", input.PassPct, &passPct, 1, 100, false),
	); err != nil {
		return Settings{}, nil, err
	}
	settings.PassPct = *passPct
	if input.Shuffle.Set {
		if input.Shuffle.Null {
			return Settings{}, nil, refused("shuffle", content.CodeRequired)
		}
		if settings.Shuffle != input.Shuffle.Value {
			changed["shuffle"], settings.Shuffle = []any{settings.Shuffle, input.Shuffle.Value}, input.Shuffle.Value
		}
	}
	if input.Reveal.Set {
		if input.Reveal.Value != RevealFinal && input.Reveal.Value != RevealEach {
			return Settings{}, nil, refused("reveal", content.CodeInvalid)
		}
		if settings.Reveal != input.Reveal.Value {
			changed["reveal"], settings.Reveal = []any{settings.Reveal, input.Reveal.Value}, input.Reveal.Value
		}
	}
	return settings, changed, nil
}

// SeriesRef is the series of an exam, as the panel shows it.
type SeriesRef struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	State  string `json:"state"`
	Award  string `json:"award_type"`
}

// Summary is an exam in the list. Questions, Essays and Points are of the draft
// when there is one.
type Summary struct {
	ID        string `json:"id"`
	Version   int    `json:"version"`
	Published bool   `json:"published"`
	Draft     bool   `json:"draft"`
	Questions int    `json:"questions"`
	Essays    int    `json:"essays"`
	Points    int    `json:"points"`
	Waiting   int    `json:"waiting"`
	Attempts  int    `json:"attempts"`
}

// Exam is an exam as the editor shows it, with the right answers and the notes.
type Exam struct {
	Summary
	Series   SeriesRef `json:"series"`
	Settings Settings  `json:"settings"`
	// Questions takes the place of the summary's number.
	Questions []Question `json:"questions"`
	// PublishedQuestions is how many there are in what students get.
	PublishedQuestions *int `json:"published_questions"`
	// Running is how many students are inside now.
	Running int `json:"running"`
	// AnyRevealed: a student who may enter again has seen the right answers.
	AnyRevealed bool    `json:"any_revealed"`
	Changed     *Change `json:"changed"`
}

type Listed struct {
	Series SeriesRef `json:"series"`
	Exam   *Summary  `json:"exam"`
}

type List struct {
	Data    []Listed `json:"data"`
	Waiting int      `json:"waiting"`
}

const seriesColumns = `s.id::text, s.title, s.status, s.state, s.award_type`

func (r *SeriesRef) targets() []any { return []any{&r.ID, &r.Title, &r.Status, &r.State, &r.Award} }

// List has the exams of all series, the last changed first, then the finished
// series without one (D22). Waiting counts what is to be graded in every exam,
// also in one whose series is gone.
func (s *Service) List(ctx context.Context) (List, error) {
	list := List{Data: []Listed{}}
	rows, err := s.db.Query(ctx, `
		SELECT `+seriesColumns+`, e.id::text, e.version, e.published_at IS NOT NULL, e.draft, COALESCE(v.questions, 0),
		       COALESCE(v.essays, 0), COALESCE(v.points, 0), a.waiting, a.total
		  FROM series s
		  LEFT JOIN exams e ON e.series_id = s.id
		  LEFT JOIN exam_versions v ON v.id = e.published_version_id
		 CROSS JOIN LATERAL (SELECT count(*)::int AS total, count(*) FILTER (WHERE status = 'pending_grading')::int AS waiting
		                       FROM exam_attempts WHERE exam_id = e.id) a
		 WHERE s.deleted_at IS NULL AND (e.id IS NOT NULL OR s.status = 'completed')
		 ORDER BY e.id IS NULL, e.updated_at DESC, s.updated_at DESC, s.id`)
	if err != nil {
		return List{}, failed("listing exams", err)
	}
	list.Data, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Listed, error) {
		var one Listed
		var exam Summary
		var id *string
		var version *int
		var draft *Content
		if err := row.Scan(append(one.Series.targets(), &id, &version, &exam.Published, &draft, &exam.Questions, &exam.Essays, &exam.Points,
			&exam.Waiting, &exam.Attempts)...); err != nil || id == nil {
			return one, err
		}
		exam.ID, exam.Version = *id, *version
		if draft != nil {
			exam.count(*draft)
			exam.Draft = true
		}
		one.Exam = &exam
		return one, nil
	})
	if err != nil {
		return List{}, failed("listing exams", err)
	}
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM exam_attempts WHERE status = 'pending_grading'`).Scan(&list.Waiting); err != nil {
		return List{}, failed("counting what waits", err)
	}
	return list, nil
}

func (s *Summary) count(document Content) {
	all := document.totals()
	s.Questions, s.Essays, s.Points = all.Questions, all.Essays, all.Points
}

// Series is a live series, for the editor of an exam that is not there yet.
func (s *Service) Series(ctx context.Context, id string) (SeriesRef, error) {
	var series SeriesRef
	if !known(id) {
		return series, content.ErrNotFound
	}
	err := s.db.QueryRow(ctx, `SELECT `+seriesColumns+` FROM series s WHERE s.id = $1::uuid AND s.deleted_at IS NULL`, id).Scan(series.targets()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return series, content.ErrNotFound
	}
	if err != nil {
		return series, failed("reading a series", err)
	}
	return series, nil
}

// OfSeries is the exam of a live series.
func (s *Service) OfSeries(ctx context.Context, seriesID string) (Exam, error) {
	if !known(seriesID) {
		return Exam{}, content.ErrNotFound
	}
	return s.read(ctx, s.db, `e.series_id = $1::uuid AND s.deleted_at IS NULL`, seriesID)
}

func (s *Service) Get(ctx context.Context, id string) (Exam, error) {
	if !known(id) {
		return Exam{}, content.ErrNotFound
	}
	return s.read(ctx, s.db, `e.id = $1::uuid`, id)
}

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Service) read(ctx context.Context, db queryer, where, id string) (Exam, error) {
	exam := Exam{Questions: []Question{}}
	var published, draft *Content
	settings := &exam.Settings
	err := db.QueryRow(ctx, `
		SELECT COALESCE(s.id::text, ''), COALESCE(s.title, ''), COALESCE(s.status, ''), COALESCE(s.state, ''), COALESCE(s.award_type, ''),
		       e.id::text, e.version, e.published_at IS NOT NULL, e.duration_min, e.max_attempts, e.pass_pct, e.shuffle, e.reveal,
		       e.draft, v.content, a.total, a.waiting, a.running,
		       EXISTS (SELECT 1 FROM exam_attempts t WHERE t.exam_id = e.id GROUP BY t.account_id
		               HAVING bool_or(t.status = 'graded') AND NOT COALESCE(bool_or(t.passed), false)
		                  AND (e.reveal = 'each' OR (count(*) >= e.max_attempts AND NOT bool_or(t.status = 'in_progress'))))
		  FROM exams e
		  LEFT JOIN series s ON s.id = e.series_id
		  LEFT JOIN exam_versions v ON v.id = e.published_version_id
		 CROSS JOIN LATERAL (
			SELECT count(*)::int AS total, count(*) FILTER (WHERE status = 'pending_grading')::int AS waiting,
			       count(*) FILTER (WHERE status = 'in_progress' AND deadline_at > $2)::int AS running
			  FROM exam_attempts WHERE exam_id = e.id) a
		 WHERE `+where, id, s.now()).Scan(append(exam.Series.targets(), &exam.ID, &exam.Version, &exam.Published,
		&settings.DurationMin, &settings.MaxAttempts, &settings.PassPct, &settings.Shuffle, &settings.Reveal,
		&draft, &published, &exam.Attempts, &exam.Waiting, &exam.Running, &exam.AnyRevealed)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return Exam{}, content.ErrNotFound
	}
	if err != nil {
		return Exam{}, failed("reading an exam", err)
	}
	shown := published
	if draft != nil {
		shown, exam.Draft = draft, true
	}
	exam.count(*shown)
	exam.Questions = append(exam.Questions, shown.Questions...)
	if published != nil {
		number := len(published.Questions)
		exam.PublishedQuestions = &number
		if draft != nil {
			if change := Compare(*published, *draft); change != None {
				exam.Changed = &change
			}
		}
	}
	return exam, nil
}

// Create begins the exam of a series, as an empty draft.
func (s *Service) Create(ctx context.Context, actor content.Actor, seriesID string) (Exam, error) {
	if !known(seriesID) {
		return Exam{}, content.ErrNotFound
	}
	var id string
	err := s.write(ctx, func(tx pgx.Tx) error {
		var deleted bool
		err := tx.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM series WHERE id = $1::uuid FOR SHARE`, seriesID).Scan(&deleted)
		if errors.Is(err, pgx.ErrNoRows) {
			return content.ErrNotFound
		}
		if err != nil {
			return failed("reading a series", err)
		}
		if deleted {
			return content.ErrSeriesDeleted
		}
		err = tx.QueryRow(ctx, `INSERT INTO exams (series_id, pass_pct, draft, created_by, updated_by, created_at, updated_at)
			VALUES ($1::uuid, $2, '{"questions": []}', $3::uuid, $3::uuid, $4, $4)
			ON CONFLICT (series_id) DO NOTHING RETURNING id::text`, seriesID, DefaultPassPct, actor.AccountID, s.now()).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrExamExists
		}
		if err != nil {
			return failed("creating an exam", err)
		}
		return s.audit(ctx, tx, actor, "EXAM_CREATED", id, 1, map[string]any{"series": seriesID})
	})
	if err != nil {
		return Exam{}, err
	}
	return s.Get(ctx, id)
}

// held is an exam under its lock.
type held struct {
	id          string
	version     int
	settings    Settings
	published   bool
	seriesTitle string
	draft       *Content
	// versionID and current are what is published, or was before it was closed.
	versionID *string
	current   *Content
}

// questions are what the admin has before them: the draft, or else what is published.
func (h held) questions() []Question {
	if h.draft != nil {
		return slices.Clone(h.draft.Questions)
	}
	return slices.Clone(h.current.Questions)
}

// hold locks an exam for a change. The lock comes first and the reading after it:
// what waited for another admin has to see what that one did.
func hold(ctx context.Context, tx pgx.Tx, id string, version int) (held, error) {
	if !known(id) {
		return held{}, content.ErrNotFound
	}
	exam := held{id: id}
	var deleted bool
	err := tx.QueryRow(ctx, `SELECT version FROM exams WHERE id = $1::uuid FOR UPDATE`, id).Scan(&exam.version)
	if err == nil {
		settings := &exam.settings
		err = tx.QueryRow(ctx, `
			SELECT e.published_at IS NOT NULL, e.duration_min, e.max_attempts, e.pass_pct, e.shuffle, e.reveal, e.draft,
			       v.id::text, v.content, COALESCE(s.title, ''), s.id IS NULL OR s.deleted_at IS NOT NULL
			  FROM exams e LEFT JOIN exam_versions v ON v.id = e.published_version_id LEFT JOIN series s ON s.id = e.series_id
			 WHERE e.id = $1::uuid`, id).Scan(&exam.published, &settings.DurationMin, &settings.MaxAttempts, &settings.PassPct,
			&settings.Shuffle, &settings.Reveal, &exam.draft, &exam.versionID, &exam.current, &exam.seriesTitle, &deleted)
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return held{}, content.ErrNotFound
	case err != nil:
		return held{}, failed("reading an exam", err)
	case deleted:
		return held{}, content.ErrSeriesDeleted
	case exam.version != version:
		return held{}, content.ErrEditConflict
	}
	return exam, nil
}

// change runs one change under the lock of the exam and answers with the exam
// after it.
func (s *Service) change(ctx context.Context, id string, version int, do func(tx pgx.Tx, exam held) error) (Exam, error) {
	if err := s.write(ctx, func(tx pgx.Tx) error {
		exam, err := hold(ctx, tx, id, version)
		if err != nil {
			return err
		}
		return do(tx, exam)
	}); err != nil {
		return Exam{}, err
	}
	return s.Get(ctx, id)
}

// update writes columns of the exam and raises its version. The first two
// arguments of `set` are the id and the admin, the third is the time.
func (s *Service) update(ctx context.Context, tx pgx.Tx, actor content.Actor, exam held, set string, args ...any) error {
	if _, err := tx.Exec(ctx, `UPDATE exams SET `+set+`, updated_by = $2::uuid, updated_at = $3, version = version + 1 WHERE id = $1::uuid`,
		append([]any{exam.id, actor.AccountID, s.now()}, args...)...); err != nil {
		return failed("changing an exam", err)
	}
	return nil
}

func (s *Service) ChangeSettings(ctx context.Context, actor content.Actor, id string, version int, input SettingsInput) (Exam, error) {
	return s.change(ctx, id, version, func(tx pgx.Tx, exam held) error {
		next, changed, err := input.apply(exam.settings, exam.published)
		if err != nil || len(changed) == 0 {
			return err
		}
		if err := s.update(ctx, tx, actor, exam, `duration_min = $4, max_attempts = $5, pass_pct = $6, shuffle = $7, reveal = $8`,
			next.DurationMin, next.MaxAttempts, next.PassPct, next.Shuffle, next.Reveal); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "EXAM_SETTINGS_CHANGED", id, version+1, map[string]any{"changes": changed})
	})
}

// keep stores the questions as the draft. A draft that says what is published
// already is none.
func (s *Service) keep(ctx context.Context, tx pgx.Tx, actor content.Actor, exam held, questions []Question, change string, details map[string]any) error {
	next := Content{Questions: questions}
	if Compare(Content{Questions: exam.questions()}, next) == None {
		return nil
	}
	var draft []byte
	if exam.current == nil || Compare(*exam.current, next) != None {
		var err error
		if draft, err = json.Marshal(next); err != nil {
			return failed("writing a draft", err)
		}
	}
	if err := s.update(ctx, tx, actor, exam, `draft = $4`, draft); err != nil {
		return err
	}
	return s.audit(ctx, tx, actor, change, exam.id, exam.version+1, details)
}

func place(questions []Question, id string) int {
	return slices.IndexFunc(questions, func(question Question) bool { return question.ID == id })
}

// PutQuestion saves one question in the draft. An unknown id is a new question at
// the end.
func (s *Service) PutQuestion(ctx context.Context, actor content.Actor, id string, version int, question Question) (Exam, error) {
	question, err := question.checked()
	if err != nil {
		return Exam{}, err
	}
	return s.change(ctx, id, version, func(tx pgx.Tx, exam held) error {
		questions, change := exam.questions(), "EXAM_QUESTION_CHANGED"
		at := place(questions, question.ID)
		if at < 0 {
			if len(questions) == MaxQuestions {
				return refused("questions", content.CodeTooLong)
			}
			at, change = len(questions), "EXAM_QUESTION_ADDED"
			questions = append(questions, question)
		}
		questions[at] = question
		return s.keep(ctx, tx, actor, exam, questions, change, map[string]any{"question": question.ID, "number": at + 1, "kind": question.Kind})
	})
}

func (s *Service) RemoveQuestion(ctx context.Context, actor content.Actor, id string, version int, questionID string) (Exam, error) {
	return s.change(ctx, id, version, func(tx pgx.Tx, exam held) error {
		questions := exam.questions()
		at := place(questions, questionID)
		if at < 0 {
			return content.ErrNotFound
		}
		return s.keep(ctx, tx, actor, exam, slices.Delete(questions, at, at+1), "EXAM_QUESTION_REMOVED",
			map[string]any{"question": questionID, "number": at + 1})
	})
}

// Reorder sets the whole order. The list names every question once, so an order
// that was made before one was added or removed is refused.
func (s *Service) Reorder(ctx context.Context, actor content.Actor, id string, version int, order []string) (Exam, error) {
	return s.change(ctx, id, version, func(tx pgx.Tx, exam held) error {
		questions := exam.questions()
		ordered := make([]Question, 0, len(questions))
		for _, wanted := range order {
			at := place(questions, wanted)
			if at < 0 || place(ordered, wanted) >= 0 {
				return content.ErrEditConflict
			}
			ordered = append(ordered, questions[at])
		}
		if len(ordered) != len(questions) {
			return content.ErrEditConflict
		}
		return s.keep(ctx, tx, actor, exam, ordered, "EXAM_REORDERED", nil)
	})
}

// Delete removes an exam that nobody took.
func (s *Service) Delete(ctx context.Context, actor content.Actor, id string, version int) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		if _, err := hold(ctx, tx, id, version); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM exams e WHERE e.id = $1::uuid AND NOT EXISTS (SELECT 1 FROM exam_attempts a WHERE a.exam_id = e.id)`, id)
		if err != nil {
			return failed("deleting an exam", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrHasAttempts
		}
		return s.audit(ctx, tx, actor, "EXAM_DELETED", id, version, nil)
	})
}

// audit says who did what to which exam. details never hold a word of a question,
// an answer or a student: the audit log cannot be changed (FR-045).
func (s *Service) audit(ctx context.Context, tx pgx.Tx, actor content.Actor, action, examID string, revision int, details map[string]any) error {
	return s.record(ctx, tx, actor, admin.AuditEvent{Action: action, TargetType: "EXAM", TargetID: examID, TargetRevision: &revision, Metadata: details})
}

// record writes an entry with its admin.
func (s *Service) record(ctx context.Context, tx pgx.Tx, actor content.Actor, event admin.AuditEvent) error {
	event.ActorAccountID, event.ActorRole, event.ActorDescriptor = &actor.AccountID, "ADMIN", actor.AccountID
	event.Module, event.Reason = admin.AuditModuleExams, "Changed in the admin area"
	if actor.CorrelationID != "" {
		event.CorrelationID = &actor.CorrelationID
	}
	if err := admin.WriteAuditEvent(ctx, tx, event); err != nil {
		return failed("writing the audit log", err)
	}
	return nil
}

// known says whether this can be an id of ours. There is one way to write each: the
// limits count what a caller names, and other spellings would be other names.
func known(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

// write runs one change in a transaction. What refuses it comes back as it is.
func (s *Service) write(ctx context.Context, change func(tx pgx.Tx) error) error {
	var refusal error
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		refusal = change(tx)
		return refusal
	})
	if refusal != nil {
		return refusal
	}
	if err != nil {
		return failed("beginning or ending", err)
	}
	return nil
}

// failed replaces an error of the database. PostgreSQL describes a refused row
// with its values, which here are questions and answers, and pgx repeats a value
// that it cannot send. What is left says which rule refused, or that the time was
// up.
func failed(doing string, err error) error {
	var refusal *pgconn.PgError
	switch {
	case errors.As(err, &refusal):
		return fmt.Errorf("exams: %s: PostgreSQL %s %s", doing, refusal.Code, refusal.ConstraintName)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("exams: %s: %w", doing, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("exams: %s: %w", doing, context.DeadlineExceeded)
	default:
		return fmt.Errorf("exams: %s: %T", doing, err)
	}
}
