//go:build integration

package exams

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/media"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_exams_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"
)

type fixture struct {
	*testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	service *Service
	now     time.Time
	// first and second are two admins.
	first, second content.Actor
	category      string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	server, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	for _, statement := range []string{
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + dbName + "'",
		"DROP DATABASE IF EXISTS " + dbName, "CREATE DATABASE " + dbName,
	} {
		if _, err := server.Exec(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	_, file, _, _ := runtime.Caller(0)
	m, err := migrate.New("file://"+filepath.ToSlash(filepath.Join(filepath.Dir(file), "../db/migrations")), testDSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Up(); err != nil {
		t.Fatal(err)
	}
	_, _ = m.Close()
	settings, err := pgxpool.ParseConfig(testDSN)
	if err != nil {
		t.Fatal(err)
	}
	settings.MaxConns = 40
	pool, err := pgxpool.NewWithConfig(ctx, settings)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	service, err := NewService(pool)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{T: t, ctx: ctx, pool: pool, service: service, now: time.Now().UTC().Truncate(time.Second)}
	service.now = func() time.Time { return f.now }
	f.first, f.second = content.Actor{AccountID: f.account("ADMIN", "admin.one")}, content.Actor{AccountID: f.account("ADMIN", "admin.two")}
	f.category = f.text(`INSERT INTO categories (name, slug) VALUES ('حديث', 'حديث') RETURNING id::text`)
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		f.Fatalf("%s: %v", sql, err)
	}
}

func (f *fixture) text(sql string, args ...any) (text string) {
	f.Helper()
	if err := f.pool.QueryRow(f.ctx, sql, args...).Scan(&text); err != nil {
		f.Fatalf("%s: %v", sql, err)
	}
	return text
}

func (f *fixture) count(sql string, args ...any) (n int) {
	f.Helper()
	if err := f.pool.QueryRow(f.ctx, sql, args...).Scan(&n); err != nil {
		f.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (f *fixture) account(role, name string) string {
	f.Helper()
	return f.text(`INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ($1, $1, $2, 'ACTIVE', 'محمد أحمد السيد', now()) RETURNING id::text`, name+"@example.com", role)
}

func (f *fixture) student(name string) string { return f.account("STUDENT", name) }

// series is a public, finished series.
func (f *fixture) series(slug string) string {
	f.Helper()
	return f.text(`INSERT INTO series (title, slug, category_id, status, state, published_at, created_by, updated_by)
		VALUES ('سلسلة تجريبية', $1, $2::uuid, 'completed', 'published', now(), $3::uuid, $3::uuid) RETURNING id::text`,
		slug, f.category, f.first.AccountID)
}

// must is for the steps that a test only needs.
func (f *fixture) must(exam Exam, err error) Exam {
	f.Helper()
	if err != nil {
		f.Fatalf("refused: %v", err)
	}
	return exam
}

func (f *fixture) settings(exam Exam) Exam {
	f.Helper()
	return f.must(f.service.ChangeSettings(f.ctx, f.first, exam.ID, exam.Version, SettingsInput{
		DurationMin: content.Some(20), MaxAttempts: content.Some(3),
	}))
}

func (f *fixture) put(exam Exam, questions ...Question) Exam {
	f.Helper()
	for _, question := range questions {
		exam = f.must(f.service.PutQuestion(f.ctx, f.first, exam.ID, exam.Version, question))
	}
	return exam
}

// published is an exam with a question of each kind, 7 points in all.
func (f *fixture) published(slug string) Exam {
	f.Helper()
	exam := f.must(f.service.Create(f.ctx, f.first, f.series(slug)))
	exam = f.put(f.settings(exam), choice(1), trueFalse(2), essay(3, 5))
	return f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
}

// attempt is one of the exam's published version, in a state, as the start and the end store it.
func (f *fixture) attempt(exam Exam, account, status string) string {
	f.Helper()
	version := f.text(`SELECT published_version_id::text FROM exams WHERE id = $1::uuid`, exam.ID)
	id := f.text(`INSERT INTO exam_attempts (exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, 60, '[]') RETURNING id::text`, exam.ID, version, account, f.now, f.now.Add(20*time.Minute))
	switch status {
	case "in_progress":
	case "pending_grading":
		f.exec(`UPDATE exam_attempts SET status = $2, submitted_at = $3, submitted_by = 'student', auto_points = 1 WHERE id = $1::uuid`, id, status, f.now)
	default: // passed, failed
		f.exec(`UPDATE exam_attempts SET status = 'graded', submitted_at = $2, submitted_by = 'student', auto_points = 1, essay_points = 2, passed = $3
			WHERE id = $1::uuid`, id, f.now, status == "passed")
	}
	return id
}

func (f *fixture) versions(exam Exam) int {
	f.Helper()
	return f.count(`SELECT count(*) FROM exam_versions WHERE exam_id = $1::uuid`, exam.ID)
}

// versionOf is the content that an attempt is about.
func (f *fixture) versionOf(attempt string) (document Content) {
	f.Helper()
	encoded := f.text(`SELECT v.content::text FROM exam_versions v JOIN exam_attempts a ON a.version_id = v.id WHERE a.id = $1::uuid`, attempt)
	if err := json.Unmarshal([]byte(encoded), &document); err != nil {
		f.Fatal(err)
	}
	return document
}

func (f *fixture) wantAudits(exam string, actions ...string) {
	f.Helper()
	rows, err := f.pool.Query(f.ctx, `SELECT action || CASE WHEN module = 'EXAMS' THEN '' ELSE ' in ' || module END FROM audit_events
		WHERE target_id = $1 ORDER BY occurred_at, id`, exam)
	if err != nil {
		f.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action string
		if err := rows.Scan(&action); err != nil {
			f.Fatal(err)
		}
		got = append(got, action)
	}
	if !slices.Equal(got, actions) {
		f.Errorf("the audit log has %v, not %v", got, actions)
	}
}

// US5, 1 and 2: a draft that nobody sees, what it misses, and the first publishing.
func TestAnExamFromNothingToPublished(t *testing.T) {
	f := newFixture(t)
	series := f.series("first")
	if _, err := f.service.OfSeries(f.ctx, series); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("a series without an exam: %v", err)
	}
	exam := f.must(f.service.Create(f.ctx, f.first, series))
	if exam.Published || !exam.Draft || len(exam.Questions) != 0 || exam.Settings != (Settings{PassPct: 60, Shuffle: true, Reveal: RevealFinal}) ||
		exam.Version != 1 || exam.Changed != nil || exam.PublishedQuestions != nil {
		t.Errorf("an exam begins as %+v", exam)
	}
	if _, err := f.service.Create(f.ctx, f.second, series); !errors.Is(err, ErrExamExists) {
		t.Errorf("a second exam of one series: %v", err)
	}
	var missing *IncompleteError
	if _, err := f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""); !errors.As(err, &missing) || len(missing.Missing) != 3 {
		t.Errorf("an empty exam: %v", err)
	}
	draft := choice(1)
	draft.Right = nil
	exam = f.put(f.settings(exam), draft, trueFalse(2), essay(3, 5))
	if _, err := f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""); !errors.As(err, &missing) ||
		!reflect.DeepEqual(missing.Missing, []Gap{{optional(testID(1)), GapRight}}) {
		t.Errorf("an exam without a right answer: %v %+v", err, missing)
	}
	if n := f.count(`SELECT count(*) FROM public_exams`); n != 0 {
		t.Error("a draft is public")
	}
	exam = f.put(exam, choice(1))
	exam = f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
	if !exam.Published || exam.Draft || exam.Points != 7 || exam.Essays != 1 || *exam.PublishedQuestions != 3 || exam.Changed != nil {
		t.Errorf("a published exam is %+v", exam)
	}
	if n := f.count(`SELECT count(*) FROM public_exams WHERE open AND question_count = 3 AND essay_count = 1 AND points = 7
		AND duration_min = 20 AND max_attempts = 3 AND pass_pct = 60`); n != 1 {
		t.Error("the exam is not what visitors see")
	}
	f.wantAudits(exam.ID, "EXAM_CREATED", "EXAM_SETTINGS_CHANGED", "EXAM_QUESTION_ADDED", "EXAM_QUESTION_ADDED", "EXAM_QUESTION_ADDED",
		"EXAM_QUESTION_CHANGED", "EXAM_PUBLISHED")

	// The same again, after an answer that was lost, changes nothing and is no action.
	again := f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
	if !reflect.DeepEqual(again, exam) {
		t.Errorf("publishing once more made %+v", again)
	}
	if f.versions(exam) != 1 || f.count(`SELECT count(*) FROM audit_events WHERE action = 'EXAM_PUBLISHED'`) != 1 {
		t.Error("publishing once more is an action")
	}

	// Closed, it begins no attempt; opened again it is the same version.
	f.now = f.now.Add(time.Hour)
	exam = f.must(f.service.Close(f.ctx, f.second, exam.ID, exam.Version))
	if exam.Published || f.count(`SELECT count(*) FROM public_exams`) != 0 {
		t.Errorf("a closed exam is %+v", exam)
	}
	exam = f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
	if !exam.Published || f.versions(exam) != 1 {
		t.Errorf("opened again it is %+v", exam)
	}
	f.wantAudits(exam.ID, "EXAM_CREATED", "EXAM_SETTINGS_CHANGED", "EXAM_QUESTION_ADDED", "EXAM_QUESTION_ADDED", "EXAM_QUESTION_ADDED",
		"EXAM_QUESTION_CHANGED", "EXAM_PUBLISHED", "EXAM_CLOSED", "EXAM_PUBLISHED")
}

// US5, 3 and 4 (FR-019, FR-020): what students get changes only by publishing, and an old attempt only by a correction.
func TestChangingAPublishedExam(t *testing.T) {
	f := newFixture(t)
	exam := f.published("changed")

	// Nobody was in it yet: whatever is published replaces the version.
	other := choice(1)
	other.Right = &other.Options[0].ID
	exam = f.put(exam, other)
	if exam.Changed == nil || *exam.Changed != Structure || !exam.Draft || !exam.Published {
		t.Errorf("another right answer is %+v", exam)
	}
	if got := f.text(`SELECT content #>> '{questions,0,right}' FROM exam_versions WHERE exam_id = $1::uuid`, exam.ID); got != testID(102) {
		t.Errorf("students get %s before it is published", got)
	}
	exam = f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""))
	if f.versions(exam) != 1 || f.text(`SELECT content #>> '{questions,0,right}' FROM exam_versions WHERE exam_id = $1::uuid`, exam.ID) != testID(101) {
		t.Error("a version without an attempt was not replaced")
	}

	// With an attempt, wording asks first.
	attempt := f.attempt(exam, f.student("one"), "passed")
	before := f.versionOf(attempt)
	other.Text = "سؤال تجريبي مصحح"
	exam = f.put(exam, other)
	if *exam.Changed != Wording {
		t.Errorf("another text is %q", *exam.Changed)
	}
	if _, err := f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, ""); !errors.Is(err, ErrChoosePublishing) {
		t.Errorf("only wording changed: %v", err)
	}
	var field *content.FieldError
	if _, err := f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, "whatever"); !errors.As(err, &field) || field.Field != "as" {
		t.Errorf("published as something else: %v", err)
	}
	points := f.text(`SELECT auto_points || ' ' || essay_points || ' ' || passed FROM exam_attempts WHERE id = $1::uuid`, attempt)
	exam = f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, AsCorrection))
	after := f.versionOf(attempt)
	if f.versions(exam) != 1 || after.Questions[0].Text != "سؤال تجريبي مصحح" || Compare(before, after) != Wording {
		t.Errorf("a correction made %+v", after)
	}
	if now := f.text(`SELECT auto_points || ' ' || essay_points || ' ' || passed FROM exam_attempts WHERE id = $1::uuid`, attempt); now != points {
		t.Errorf("a correction moved the points from %s to %s", points, now)
	}

	// Wording as a new version leaves the old attempt alone.
	other.Text = "سؤال تجريبي مختلف"
	exam = f.put(exam, other)
	exam = f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, AsVersion))
	if f.versions(exam) != 2 || !reflect.DeepEqual(f.versionOf(attempt), after) {
		t.Error("a new version changed the old attempt")
	}

	// Structure is a new version, whatever was said, and never a correction.
	second := f.attempt(exam, f.student("two"), "in_progress")
	during := f.versionOf(second)
	exam = f.must(f.service.RemoveQuestion(f.ctx, f.first, exam.ID, exam.Version, testID(2)))
	if _, err := f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, AsCorrection); !errors.As(err, &field) || field.Field != "as" {
		t.Errorf("a question less as a correction: %v", err)
	}
	if exam = f.must(f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, "")); f.versions(exam) != 3 || exam.Points != 6 {
		t.Errorf("a question less is %+v", exam)
	}
	if !reflect.DeepEqual(f.versionOf(second), during) || !reflect.DeepEqual(f.versionOf(attempt), after) {
		t.Error("a new version changed an attempt that has begun")
	}
	if n := f.count(`SELECT count(*) FROM exam_versions WHERE exam_id = $1::uuid AND number IN (1, 2, 3)`, exam.ID); n != 3 {
		t.Error("the versions are not counted from 1")
	}
}

func TestTheDraftGoesBackToWhatIsPublished(t *testing.T) {
	f := newFixture(t)
	empty := f.must(f.service.Create(f.ctx, f.first, f.series("empty")))
	if _, err := f.service.DiscardDraft(f.ctx, f.first, empty.ID, empty.Version); !errors.Is(err, content.ErrStateTransition) {
		t.Errorf("a draft with nothing behind it: %v", err)
	}
	exam := f.published("back")
	published := exam.Questions
	exam = f.must(f.service.RemoveQuestion(f.ctx, f.first, exam.ID, exam.Version, testID(1)))
	exam = f.must(f.service.DiscardDraft(f.ctx, f.first, exam.ID, exam.Version))
	if exam.Draft || exam.Changed != nil || !reflect.DeepEqual(exam.Questions, published) {
		t.Errorf("thrown away, the draft leaves %+v", exam)
	}

	// Changing a text and changing it back leaves no draft either.
	changed := choice(1)
	changed.Text += "؟"
	if exam = f.put(exam, changed); !exam.Draft {
		t.Error("a changed text is no draft")
	}
	if exam = f.put(exam, choice(1)); exam.Draft || exam.Changed != nil {
		t.Errorf("the published text once more is %+v", exam)
	}
	version := exam.Version
	if exam = f.put(exam, choice(1)); exam.Version != version {
		t.Error("saving what is there is a change")
	}
	exam = f.must(f.service.Reorder(f.ctx, f.first, exam.ID, exam.Version, []string{testID(3), testID(1), testID(2)}))
	if exam.Questions[0].ID != testID(3) || *exam.Changed != Structure {
		t.Errorf("another order is %+v", exam)
	}
	for name, order := range map[string][]string{
		"one is left out": {testID(3), testID(1)}, "one twice": {testID(3), testID(1), testID(1)}, "one of nowhere": {testID(3), testID(1), testID(9)},
	} {
		if _, err := f.service.Reorder(f.ctx, f.first, exam.ID, exam.Version, order); !errors.Is(err, content.ErrEditConflict) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.service.RemoveQuestion(f.ctx, f.first, exam.ID, exam.Version, testID(9)); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("a question that is not there: %v", err)
	}
}

func TestTheSettingsOfAnExam(t *testing.T) {
	f := newFixture(t)
	exam := f.must(f.service.Create(f.ctx, f.first, f.series("settings")))
	some, none := content.Some[int], content.None[int]()
	for name, test := range map[string]struct {
		input SettingsInput
		field string
	}{
		"no minute":           {SettingsInput{DurationMin: some(0)}, "duration_min"},
		"more than 180":       {SettingsInput{DurationMin: some(181)}, "duration_min"},
		"no attempt":          {SettingsInput{MaxAttempts: some(0)}, "max_attempts"},
		"more than 20":        {SettingsInput{MaxAttempts: some(21)}, "max_attempts"},
		"nothing to pass":     {SettingsInput{PassPct: some(0)}, "pass_pct"},
		"more than all":       {SettingsInput{PassPct: some(101)}, "pass_pct"},
		"a pass mark of null": {SettingsInput{PassPct: none}, "pass_pct"},
		"shuffling of null":   {SettingsInput{Shuffle: content.None[bool]()}, "shuffle"},
		"another time":        {SettingsInput{Reveal: content.Some("never")}, "reveal"},
	} {
		var field *content.FieldError
		if _, err := f.service.ChangeSettings(f.ctx, f.first, exam.ID, exam.Version, test.input); !errors.As(err, &field) || field.Field != test.field {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, minutes := range []int{1, 180} {
		if exam = f.must(f.service.ChangeSettings(f.ctx, f.first, exam.ID, exam.Version, SettingsInput{DurationMin: some(minutes)})); *exam.Settings.DurationMin != minutes {
			t.Errorf("%d minutes became %d", minutes, *exam.Settings.DurationMin)
		}
	}
	exam = f.must(f.service.ChangeSettings(f.ctx, f.first, exam.ID, exam.Version, SettingsInput{
		MaxAttempts: some(20), PassPct: some(75), Shuffle: content.Some(false), Reveal: content.Some(RevealEach),
	}))
	if want := (Settings{optional(180), optional(20), 75, false, RevealEach}); !reflect.DeepEqual(exam.Settings, want) {
		t.Errorf("the settings are %+v", exam.Settings)
	}
	exam = f.must(f.service.ChangeSettings(f.ctx, f.first, exam.ID, exam.Version, SettingsInput{DurationMin: none}))
	if exam.Settings.DurationMin != nil {
		t.Error("a draft cannot lose its duration")
	}
	version := exam.Version
	if exam = f.must(f.service.ChangeSettings(f.ctx, f.first, exam.ID, exam.Version, SettingsInput{PassPct: some(75)})); exam.Version != version {
		t.Error("the same pass mark is a change")
	}

	published := f.published("settings-published")
	for _, input := range []SettingsInput{{DurationMin: none}, {MaxAttempts: none}} {
		var field *content.FieldError
		if _, err := f.service.ChangeSettings(f.ctx, f.first, published.ID, published.Version, input); !errors.As(err, &field) || field.Code != content.CodeRequired {
			t.Errorf("a published exam loses %+v: %v", input, err)
		}
	}
	f.attempt(published, f.student("settings"), "in_progress")
	if published = f.must(f.service.ChangeSettings(f.ctx, f.first, published.ID, published.Version, SettingsInput{PassPct: some(90)})); published.Draft || f.versions(published) != 1 {
		t.Error("a setting is part of the version")
	}
	if n := f.count(`SELECT pass_pct FROM exam_attempts`); n != 60 {
		t.Errorf("the pass mark of an attempt that runs became %d", n)
	}
}

// US5, 6 (FR-021): the second admin is told, for every way to change an exam.
func TestTwoAdminsWithOneExam(t *testing.T) {
	f := newFixture(t)
	exam := f.published("two")
	loaded := exam.Version
	exam = f.must(f.service.ChangeSettings(f.ctx, f.first, exam.ID, loaded, SettingsInput{PassPct: content.Some(70)}))
	for name, change := range map[string]func() error{
		"settings": func() error {
			_, err := f.service.ChangeSettings(f.ctx, f.second, exam.ID, loaded, SettingsInput{PassPct: content.Some(80)})
			return err
		},
		"a question": func() error {
			_, err := f.service.PutQuestion(f.ctx, f.second, exam.ID, loaded, trueFalse(8))
			return err
		},
		"a question less": func() error {
			_, err := f.service.RemoveQuestion(f.ctx, f.second, exam.ID, loaded, testID(1))
			return err
		},
		"the order": func() error {
			_, err := f.service.Reorder(f.ctx, f.second, exam.ID, loaded, []string{testID(2), testID(1), testID(3)})
			return err
		},
		"publishing":         func() error { _, err := f.service.Publish(f.ctx, f.second, exam.ID, loaded, ""); return err },
		"closing":            func() error { _, err := f.service.Close(f.ctx, f.second, exam.ID, loaded); return err },
		"throwing the draft": func() error { _, err := f.service.DiscardDraft(f.ctx, f.second, exam.ID, loaded); return err },
		"deleting":           func() error { return f.service.Delete(f.ctx, f.second, exam.ID, loaded) },
	} {
		if err := change(); !errors.Is(err, content.ErrEditConflict) {
			t.Errorf("%s over the first admin's: %v", name, err)
		}
	}
	if now, err := f.service.Get(f.ctx, exam.ID); err != nil || !reflect.DeepEqual(now, exam) {
		t.Errorf("the exam is %+v, not %+v (%v)", now, exam, err)
	}

	// At the same moment: one of the two, and nothing of the other.
	var group sync.WaitGroup
	results := make([]error, 10)
	for i := range results {
		group.Add(1)
		go func() {
			defer group.Done()
			_, results[i] = f.service.PutQuestion(f.ctx, f.second, exam.ID, exam.Version, trueFalse(20+i))
		}()
	}
	group.Wait()
	saved := 0
	for _, err := range results {
		if err == nil {
			saved++
		} else if !errors.Is(err, content.ErrEditConflict) {
			t.Errorf("at the same moment: %v", err)
		}
	}
	if now, _ := f.service.Get(f.ctx, exam.ID); saved != 1 || len(now.Questions) != 4 || now.Version != exam.Version+1 {
		t.Errorf("%d were saved, and the exam has %d questions", saved, len(now.Questions))
	}
	for _, id := range []string{uuid.NewString(), "x", ""} {
		if _, err := f.service.Close(f.ctx, f.first, id, 1); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("an exam %q: %v", id, err)
		}
	}
}

// FR-020: a start holds the exam while it reads it. A version that somebody began in that moment is not replaced.
func TestPublishingInTheMomentOfAStart(t *testing.T) {
	f := newFixture(t)
	exam := f.published("moment")
	student := f.student("moment")
	other := choice(1)
	other.Right = &other.Options[2].ID
	exam = f.put(exam, other)

	start, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer start.Rollback(f.ctx) //nolint:errcheck // only when the test ends early
	var version string
	if err := start.QueryRow(f.ctx, `SELECT published_version_id::text FROM exams WHERE id = $1::uuid FOR SHARE`, exam.ID).Scan(&version); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := f.service.Publish(f.ctx, f.first, exam.ID, exam.Version, "")
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("publishing did not wait for the start: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := start.Exec(f.ctx, `INSERT INTO exam_attempts (exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order)
		VALUES ($1::uuid, $2::uuid, $3::uuid, now(), now() + interval '20 minutes', 60, '[]')`, exam.ID, version, student); err != nil {
		t.Fatal(err)
	}
	if err := start.Commit(f.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := f.versions(exam); n != 2 {
		t.Errorf("there are %d versions: the one that somebody began was replaced", n)
	}
	if got := f.text(`SELECT v.content #>> '{questions,0,right}' FROM exam_attempts a JOIN exam_versions v ON v.id = a.version_id`); got != testID(102) {
		t.Errorf("the attempt is graded by %s", got)
	}
}

func TestDeletingAnExam(t *testing.T) {
	f := newFixture(t)
	exam := f.published("deleted")
	if err := f.service.Delete(f.ctx, f.first, exam.ID, exam.Version); err != nil {
		t.Fatal(err)
	}
	if f.count(`SELECT count(*) FROM exams`)+f.count(`SELECT count(*) FROM exam_versions`) != 0 {
		t.Error("something of the exam is left")
	}
	with := f.published("with-attempts")
	f.attempt(with, f.student("deleted"), "failed")
	if err := f.service.Delete(f.ctx, f.first, with.ID, with.Version); !errors.Is(err, ErrHasAttempts) {
		t.Errorf("an exam with an attempt: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM audit_events WHERE action = 'EXAM_DELETED'`); n != 1 {
		t.Errorf("%d exams were deleted", n)
	}
}

// noFiles is a storage that nothing is deleted from.
type noFiles struct{ media.RetiredFileStore }

// FR-037: results outlive the series, and an exam that nobody took does not.
func TestASeriesThatIsPurged(t *testing.T) {
	f := newFixture(t)
	without, with := f.published("without"), f.published("with")
	attempt := f.attempt(with, f.student("purged"), "passed")
	trash, err := content.NewService(content.Options{DB: f.pool})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(f.ctx, f.first, uuid.NewString()); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("an exam of no series: %v", err)
	}
	empty := f.series("trashed-empty")
	f.exec(`UPDATE series SET deleted_at = now() - interval '31 days', deleted_by = $1::uuid`, f.first.AccountID)
	if _, err := f.service.Create(f.ctx, f.first, empty); !errors.Is(err, content.ErrSeriesDeleted) {
		t.Errorf("an exam of a series in the trash: %v", err)
	}
	if _, err := f.service.ChangeSettings(f.ctx, f.first, with.ID, with.Version, SettingsInput{PassPct: content.Some(1)}); !errors.Is(err, content.ErrSeriesDeleted) {
		t.Errorf("changing the exam of a series in the trash: %v", err)
	}
	if _, err := trash.Purge(f.ctx, noFiles{}); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM exams WHERE id = $1::uuid`, without.ID); n != 0 {
		t.Error("the exam that nobody took is still there")
	}
	if n := f.count(`SELECT count(*) FROM exams WHERE id = $1::uuid AND series_id IS NULL`, with.ID); n != 1 {
		t.Error("the exam with an attempt went with its series")
	}
	if got := f.text(`SELECT v.series_title FROM exam_attempts a JOIN exam_versions v ON v.id = a.version_id WHERE a.id = $1::uuid`, attempt); got != "سلسلة تجريبية" {
		t.Errorf("the result is about %q", got)
	}
	if f.count(`SELECT count(*) FROM public_exams`) != 0 {
		t.Error("an exam without a series is public")
	}

	// The last attempt goes with its account: nothing holds the exam any more.
	f.exec(`DELETE FROM exam_attempts`)
	if _, err := trash.Purge(f.ctx, noFiles{}); err != nil {
		t.Fatal(err)
	}
	if f.count(`SELECT count(*) FROM exams`) != 0 {
		t.Error("an exam without a series and without an attempt stays for ever")
	}
}

func TestTheListOfExams(t *testing.T) {
	f := newFixture(t)
	exam := f.published("listed")
	f.attempt(exam, f.student("a"), "pending_grading")
	f.attempt(exam, f.student("b"), "in_progress")
	f.attempt(exam, f.student("c"), "failed")
	f.series("finished")
	ongoing := f.series("ongoing")
	f.exec(`UPDATE series SET status = 'ongoing' WHERE id = $1::uuid`, ongoing)
	f.exec(`UPDATE series SET deleted_at = now(), deleted_by = $2::uuid WHERE id = $1::uuid`, f.series("trashed"), f.first.AccountID)
	list, err := f.service.List(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Data) != 2 || list.Data[0].Exam == nil || list.Data[1].Exam != nil || list.Waiting != 1 {
		t.Fatalf("the list is %+v", list)
	}
	if got := *list.Data[0].Exam; got.ID != exam.ID || !got.Published || got.Draft || got.Questions != 3 || got.Essays != 1 || got.Points != 7 || got.Waiting != 1 || got.Attempts != 3 {
		t.Errorf("the exam is listed as %+v", got)
	}
	whole := f.must(f.service.Get(f.ctx, exam.ID))
	if whole.Running != 1 || whole.Attempts != 3 || whole.Waiting != 1 {
		t.Errorf("the exam has %d running of %d", whole.Running, whole.Attempts)
	}
}

// The warning about more attempts: a student who may enter again has seen the right answers.
func TestWhoSawTheRightAnswers(t *testing.T) {
	f := newFixture(t)
	exam := f.published("seen")
	revealed := func(max int, reveal string) bool {
		t.Helper()
		exam = f.must(f.service.ChangeSettings(f.ctx, f.first, exam.ID, exam.Version, SettingsInput{MaxAttempts: content.Some(max), Reveal: content.Some(reveal)}))
		return exam.AnyRevealed
	}
	if revealed(2, RevealEach) {
		t.Error("seen by nobody")
	}
	student := f.student("seen")
	f.attempt(exam, student, "failed")
	if !revealed(2, RevealEach) || revealed(2, RevealFinal) || !revealed(1, RevealFinal) {
		t.Error("one failed attempt")
	}
	last := f.attempt(exam, student, "in_progress")
	if revealed(2, RevealFinal) {
		t.Error("while the last attempt runs nobody sees them")
	}
	f.exec(`UPDATE exam_attempts SET status = 'graded', submitted_at = now(), submitted_by = 'student', auto_points = 2, essay_points = 5, passed = true WHERE id = $1::uuid`, last)
	if revealed(2, RevealFinal) || revealed(2, RevealEach) {
		t.Error("whoever passed enters no more")
	}
}

// FR-045: every action once, and no word of a question in the log or in an error.
func TestNoWordOfAnExamLeavesIt(t *testing.T) {
	f := newFixture(t)
	exam := f.published("words")
	exam = f.must(f.service.Reorder(f.ctx, f.first, exam.ID, exam.Version, []string{testID(2), testID(3), testID(1)}))
	exam = f.must(f.service.RemoveQuestion(f.ctx, f.first, exam.ID, exam.Version, testID(2)))
	exam = f.must(f.service.DiscardDraft(f.ctx, f.first, exam.ID, exam.Version))
	exam = f.must(f.service.Close(f.ctx, f.first, exam.ID, exam.Version))
	if err := f.service.Delete(f.ctx, f.first, exam.ID, exam.Version); err != nil {
		t.Fatal(err)
	}
	f.wantAudits(exam.ID, "EXAM_CREATED", "EXAM_SETTINGS_CHANGED", "EXAM_QUESTION_ADDED", "EXAM_QUESTION_ADDED", "EXAM_QUESTION_ADDED", "EXAM_PUBLISHED",
		"EXAM_REORDERED", "EXAM_QUESTION_REMOVED", "EXAM_DRAFT_DISCARDED", "EXAM_CLOSED", "EXAM_DELETED")
	log := f.text(`SELECT string_agg(to_jsonb(e)::text, ' ') FROM audit_events e`)
	for _, word := range []string{"سؤال", "اختيار", "شرح", "نقاط", "سلسلة"} {
		if strings.Contains(log, word) {
			t.Errorf("the audit log says %q", word)
		}
	}

	// A database that refuses describes the row. What comes out names the rule only.
	broken := f.published("broken")
	f.exec(`ALTER TABLE exams ADD CONSTRAINT exams_test_refuses CHECK (draft IS NULL) NOT VALID`)
	_, err := f.service.PutQuestion(f.ctx, f.first, broken.ID, broken.Version, trueFalse(9))
	if err == nil || !strings.Contains(err.Error(), "exams_test_refuses") || strings.Contains(fmt.Sprintf("%+v", err), "سؤال") {
		t.Errorf("a refusal of the database says %+v", err)
	}
}
