//go:build integration

package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/media"
	"github.com/Owlah2025/alshimy/backend/internal/publicsite"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_dashboard_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"

	// The marks of an asker, which no number and no sentence may show.
	markedEmail = "marked-asker@example.net"
	markedName  = "اسم سائل مميز"
	markedBody  = "سؤال تجريبي فيه كلام مميز"
	markedTitle = "عنوان سؤال تجريبي مميز"
)

type filmsOnTheirWay []media.FilmStatus

func (f filmsOnTheirWay) VideoUploads(context.Context) ([]content.LessonVideoUpload, error) {
	uploads := make([]content.LessonVideoUpload, len(f))
	for n, status := range f {
		uploads[n].ItemID, uploads[n].Upload = fmt.Sprint("film-", n), &content.VideoUpload{Status: status}
	}
	return uploads, nil
}

type shownNow struct {
	status live.Status
	promo  *live.PublicPromo
	hero   *publicsite.HeroSeries
}

func (s *shownNow) Status(context.Context) (live.Status, error)          { return s.status, nil }
func (s *shownNow) Current(context.Context) (*live.PublicPromo, error)   { return s.promo, nil }
func (s *shownNow) Hero(context.Context) (*publicsite.HeroSeries, error) { return s.hero, nil }

type fixture struct {
	*testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	service *Service
	site    *shownNow
	clock   time.Time
	admin   string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{T: t, ctx: context.Background(), clock: noon, site: &shownNow{}}
	server, err := pgxpool.New(f.ctx, adminDSN)
	f.must(err)
	defer server.Close()
	for _, statement := range []string{
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + dbName + "'",
		"DROP DATABASE IF EXISTS " + dbName, "CREATE DATABASE " + dbName,
	} {
		_, err := server.Exec(f.ctx, statement)
		f.must(err)
	}
	_, file, _, _ := runtime.Caller(0)
	m, err := migrate.New("file://"+filepath.ToSlash(filepath.Join(filepath.Dir(file), "../db/migrations")), testDSN)
	f.must(err)
	f.must(m.Up())
	_, _ = m.Close()
	f.pool, err = pgxpool.New(f.ctx, testDSN)
	f.must(err)
	t.Cleanup(f.pool.Close)
	f.service, err = NewService(Options{
		DB: f.pool, Films: filmsOnTheirWay{media.FilmUploading, media.FilmFailed, media.FilmPreparing, media.FilmWaiting, media.FilmWaiting, media.FilmFailed},
		Live: f.site, Promos: f.site, Site: f.site, EmailsOn: true, EmailDailyLimit: 100,
	})
	f.must(err)
	f.service.now = func() time.Time { return f.clock }
	f.admin = f.id(`INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('admin@example.test', 'admin@example.test', 'ADMIN', 'ACTIVE', 'أدمن أول', now()) RETURNING id::text`)
	return f
}

func (f *fixture) must(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) exec(sql string, args ...any) {
	f.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		f.Fatalf("%s: %v", sql, err)
	}
}

func (f *fixture) id(sql string, args ...any) (id string) {
	f.Helper()
	if err := f.pool.QueryRow(f.ctx, sql, args...).Scan(&id); err != nil {
		f.Fatalf("%s: %v", sql, err)
	}
	return id
}

func (f *fixture) board() Board {
	f.Helper()
	board, err := f.service.Board(f.ctx, f.admin)
	f.must(err)
	whole, err := json.Marshal(board)
	f.must(err)
	for _, mark := range []string{markedEmail, markedName, "مميز", "Q-"} {
		if strings.Contains(string(whole), mark) {
			f.Errorf("the board shows %q: %s", mark, whole)
		}
	}
	return board
}

var asked int

// question stores one, whole with its marks.
func (f *fixture) question(status string, at time.Time) string {
	f.Helper()
	asked++
	code := "Q-222" + string("23456789ABCDEFGH"[asked/16%16]) + string("23456789ABCDEFGH"[asked%16])
	return f.id(`
		INSERT INTO questions (request_id, code, track_hash, email, name, body, channel, status, close_reason, finished_at, created_at, public_title)
		VALUES (gen_random_uuid(), $1::text, sha256(convert_to($1, 'UTF8')), $2, $3, $4, 'email', $5::text, CASE WHEN $5 = 'closed' THEN 'duplicate' END,
		        CASE WHEN $5 IN ('answered', 'closed') THEN $6::timestamptz END, $6, $7) RETURNING id::text`,
		code, markedEmail, markedName, markedBody, status, at, markedTitle)
}

func (f *fixture) answer(question, visibility string, sent *time.Time) {
	f.Helper()
	f.exec(`INSERT INTO answers (question_id, body, visibility, drafted_by, sent_by, sent_at)
		VALUES ($1, '[نص رد الشيخ]', $2, $3, CASE WHEN $4::timestamptz IS NOT NULL THEN $3::uuid END, $4)`, question, visibility, f.admin, sent)
}

func (f *fixture) deliver(question, channel, status, reason string, at time.Time) {
	f.Helper()
	f.exec(`INSERT INTO answer_deliveries (question_id, revision, channel, status, reason, created_at, sent_at)
		VALUES ($1, 1, $2, $3::text, NULLIF($4, ''), $5::timestamptz, CASE WHEN $3 = 'sent' THEN $5 END)`, question, channel, status, reason, at)
}

type lessons struct{ series, open, hidden string }

func (f *fixture) lessons() lessons {
	f.Helper()
	category := f.id(`INSERT INTO categories (name, slug) VALUES ('علم تجريبي', 'علم-تجريبي') RETURNING id::text`)
	var l lessons
	l.series = f.id(`INSERT INTO series (title, slug, category_id, state, published_at) VALUES ('سلسلة تجريبية', 'سلسلة-تجريبية', $1, 'published', now()) RETURNING id::text`, category)
	lesson := func(number int, title, state string) string {
		return f.id(`INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, hidden_reason, published_at)
			VALUES ($1, $2, $3, '2027-01-01', 'youtube', $4, $5::text, CASE WHEN $5 = 'hidden' THEN 'manual' END, now()) RETURNING id::text`, l.series, number, title, fmt.Sprintf("AAAAAAAAA%02d", number), state)
	}
	l.open, l.hidden = lesson(1, "درس تجريبي ظاهر", "published"), lesson(2, "درس تجريبي مخفي", "hidden")
	return l
}

func TestTheBoardWithOneOfEverythingThatWaitsOrFails(t *testing.T) {
	f := newFixture(t)
	quiet := f.board()
	if quiet.Admin != "أدمن أول" || quiet.Attention.Attention != (Attention{Lessons: 2}) || quiet.Attention.OldestQuestionAt != nil || quiet.Attention.OldestGradingAt != nil || quiet.Attention.Guessed == nil || len(quiet.Attention.Guessed) != 0 || quiet.Live != nil || quiet.Hero != nil ||
		len(quiet.Activity) != 0 || quiet.Activity == nil || quiet.Week != (Week{}) {
		t.Errorf("an empty site: %+v", quiet)
	}

	title := "بث تجريبي"
	f.site.status = live.Status{
		Shown:     &live.Stream{ID: "x", Title: &title},
		Detection: live.Detection{Connected: true, Channel: &settings.Channel{}, State: "live"}, Usage: live.Usage{Units: 1820, Limit: 10000},
	}
	f.site.hero = &publicsite.HeroSeries{SeriesCard: publicsite.SeriesCard{Title: "سلسلة تجريبية"}}

	l := f.lessons()
	f.exec(`UPDATE items SET review_reason = 'video_back' WHERE id = $1`, l.open)
	f.exec(`INSERT INTO items (item_type_id, category_id, slug, title, recorded_at, review_reason)
		SELECT t.id, c.id, 'مادة-تجريبية', 'مادة تجريبية', '2027-01-01', 'video_gone' FROM item_types t, categories c LIMIT 1`)
	f.exec(`UPDATE series SET missing_held_at = now() WHERE id = $1`, l.series)
	hour := func(hours int) time.Time { return noon.Add(-time.Duration(hours) * time.Hour) }
	// One attempt runs, one waits and one is graded.
	f.exec(`WITH student AS (INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at, created_at)
			SELECT e, e, 'STUDENT', 'ACTIVE', $2, now(), $4 FROM unnest(ARRAY['one@example.test', 'two@example.test', 'three@example.test']) e RETURNING id, email),
		exam AS (INSERT INTO exams (series_id, draft, created_by, updated_by) VALUES ($1, '{"questions": []}', $3, $3) RETURNING id),
		version AS (INSERT INTO exam_versions (exam_id, number, series_title, content, questions, essays, points, essay_points, created_by)
			SELECT id, 1, 'سلسلة تجريبية', '{"questions": []}', 1, 1, 5, 5, $3 FROM exam RETURNING id, exam_id)
		INSERT INTO exam_attempts (exam_id, version_id, account_id, status, started_at, deadline_at, pass_pct, question_order, submitted_at, submitted_by, auto_points, essay_points, passed)
		SELECT version.exam_id, version.id, student.id, state.name, $4, $4 + interval '1 hour', 60, '[]', state.at, state.by, state.auto, state.essays, state.passed
		  FROM version, student JOIN (VALUES
			('one@example.test', 'in_progress', NULL::timestamptz, NULL, NULL::int, NULL::int, NULL::boolean),
			('two@example.test', 'pending_grading', $4::timestamptz, 'student', 0, NULL, NULL),
			('three@example.test', 'graded', $4::timestamptz, 'student', 0, 5, true)) state (email, name, at, by, auto, essays, passed) ON state.email = student.email`,
		l.series, markedName, f.admin, hour(70))
	sent := hour(2)
	f.question("received", hour(1))
	f.question("received", hour(30))
	begun := f.question("in_progress", hour(50))
	f.answer(begun, "publishable", nil)
	f.question("closed", hour(90))
	forAll := f.question("answered", hour(20))
	f.answer(forAll, "publishable", &sent)
	f.deliver(forAll, "email", "failed", "network", hour(2))
	// Its address is gone, so nobody can send it again.
	old := f.question("answered", hour(200))
	f.exec(`UPDATE questions SET email = NULL, name = NULL, personal_deleted_at = now() WHERE id = $1`, old)
	f.deliver(old, "email", "failed", "network", hour(200))
	private := f.question("answered", hour(20))
	f.answer(private, "private", &sent)
	// It failed first and arrived later: nobody has to do anything.
	f.deliver(private, "telegram", "failed", "chat_gone", hour(2))
	f.deliver(private, "email", "sent", "", hour(1))
	open := f.question("answered", hour(20))
	f.answer(open, "publishable", &sent)
	f.exec(`UPDATE questions SET published_at = now(), published_by = $2, public_number = 1 WHERE id = $1`, open, f.admin)
	f.deliver(open, "email", "waiting", "daily_limit", hour(1))
	// Yesterday's, for a provider that counts in UTC.
	late := f.question("answered", hour(20))
	f.answer(late, "private", &sent)
	f.deliver(late, "email", "sent", "", noon.Truncate(24*time.Hour).Add(-time.Second))
	f.exec(`INSERT INTO service_checks (name, ok, detail, checked_at) VALUES
		('telegram', false, jsonb_build_object('username', 'x', 'waiting', 4, 'error', 'network', 'since', $1::timestamptz), $2),
		('storage', true, '{"public_bytes": 80000000000, "private_bytes": 6000000000}', $2),
		('email', false, jsonb_build_object('paused_until', $3::text), $2),
		('backup', true, '{"name": "daily/x"}', $2)`, hour(3), hour(9), noon.Add(time.Hour).Format(time.RFC3339))

	board := f.board()
	if board.Live != f.site.status.Shown || board.Hero == nil || board.Hero.Title != "سلسلة تجريبية" {
		t.Errorf("shown now: %+v, %+v", board.Live, board.Hero)
	}
	if board.Attention.Attention != (Attention{Questions: 2, ToPublish: 1, FailedDeliveries: 1, Lessons: 5, Grading: 1}) ||
		board.Attention.LessonsWhy != (LessonsWhy{Marked: 1, Lectures: 1, Missing: 1, Films: 2}) ||
		board.Attention.OldestQuestionAt == nil || !board.Attention.OldestQuestionAt.Equal(hour(50)) ||
		board.Attention.OldestGradingAt == nil || !board.Attention.OldestGradingAt.Equal(hour(70)) {
		t.Errorf("waits: %+v", board.Attention)
	}
	if board.Week != (Week{QuestionsAnswered: 4, QuestionsReceived: 8, Accounts: 3, ExamsSubmitted: 2, ExamsPassed: 1}) {
		t.Errorf("the week: %+v", board.Week)
	}
	since, nine := hour(3), hour(9)
	services := board.Services
	if services.YouTube.State != OK || services.YouTube.Used != 1820 || services.YouTube.Limit != 10000 {
		t.Errorf("YouTube: %+v", services.YouTube)
	}
	if services.Email != (Email{State: Warn, Sent: 1, Limit: 100, Waiting: 1, Full: true}) {
		t.Errorf("emails: %+v", services.Email)
	}
	if services.Telegram.State != Bad || services.Telegram.Waiting != 4 || !services.Telegram.Since.Equal(since) {
		t.Errorf("the bot: %+v", services.Telegram)
	}
	if services.Storage.State != OK || services.Storage.Bytes != 86e9 || services.Storage.Dollars != 1.41 || !services.Storage.CheckedAt.Equal(nine) {
		t.Errorf("the storage: %+v", services.Storage)
	}
	if film := services.Video; film.Link == nil || *film.Link != "/admin/items/film-1" || film != (Video{State: Bad, Failed: 2, Link: film.Link, Preparing: 1, Waiting: 2}) {
		t.Errorf("films: %+v", services.Video)
	}
	if services.Backup.State != OK || !services.Backup.At.Equal(nine) {
		t.Errorf("the backup: %+v", services.Backup)
	}
	small, err := f.service.Attention(f.ctx)
	if err != nil || small != board.Attention.Attention {
		t.Errorf("the small answer has other numbers: %+v, %v", small, err)
	}

	f.site.promo = &live.PublicPromo{Title: "إعلان تجريبي"}
	if board := f.board(); board.Hero.Title != "إعلان تجريبي" {
		t.Errorf("the front page opens with an announcement, and the board says %+v", board.Hero)
	}
}

// A code of the sign-up counts for the provider like an answer does.
func TestCodesCountAsEmailsOfToday(t *testing.T) {
	f := newFixture(t)
	code := func(at time.Time) {
		tx, err := f.pool.Begin(f.ctx)
		f.must(err)
		defer func() { _ = tx.Rollback(f.ctx) }()
		for _, statement := range []string{`SET LOCAL session_replication_role = replica`,
			`INSERT INTO transactional_email_deliveries (event_id, template_contract, locale, provider, status, accepted_at, provider_message_id)
			 VALUES (gen_random_uuid(), 'x', 'ar', 'resend', 'ACCEPTED', '` + at.Format(time.RFC3339) + `', 'x')`} {
			_, err := tx.Exec(f.ctx, statement)
			f.must(err)
		}
		f.must(tx.Commit(f.ctx))
	}
	midnight := noon.Truncate(24 * time.Hour)
	code(midnight.Add(-time.Second))
	for range 80 {
		code(midnight)
	}
	if got := f.board().Services.Email; got != (Email{State: Warn, Sent: 80, Limit: 100}) {
		t.Errorf("emails: %+v", got)
	}
}

func TestTheLastSevenDaysAreThoseOfCairo(t *testing.T) {
	f := newFixture(t)
	l := f.lessons()
	plays := func(day string, count int) {
		f.exec(`INSERT INTO play_counts (day, item_id, plays) VALUES ($1::date, $2, $3)`, day, l.open, count)
	}
	// It is 14:00 on 10 March in Cairo, two hours before UTC.
	for _, at := range []string{"2027-03-03T21:59:59Z", "2027-03-03T22:00:00Z", "2027-03-10T11:00:00Z"} {
		moment, err := time.Parse(time.RFC3339, at)
		f.must(err)
		f.answer(f.question("answered", moment), "private", &moment)
	}
	plays("2027-03-04", 5)
	plays("2027-03-10", 7)
	plays("2027-02-26", 90)
	if week := f.board().Week; week != (Week{Plays: 12, QuestionsAnswered: 2, QuestionsReceived: 2}) {
		t.Errorf("thirteen days: %+v", week)
	}
	plays("2027-02-25", 8)
	plays("2027-03-03", 2)
	if week := f.board().Week; week.PlaysBefore == nil || *week.PlaysBefore != 100 || week.Plays != 12 {
		t.Errorf("fourteen days: %+v", week)
	}
	plays("2027-02-24", 4000)
	if week := f.board().Week; *week.PlaysBefore != 100 {
		t.Errorf("a day before both weeks counts: %d", *week.PlaysBefore)
	}

	// The clocks of Cairo went forward in the night to 30 April 2027.
	f.exec(`DELETE FROM questions`)
	f.clock = time.Date(2027, time.May, 1, 9, 0, 0, 0, time.UTC)
	for _, at := range []string{"2027-04-24T21:59:59Z", "2027-04-24T22:00:00Z"} {
		moment, err := time.Parse(time.RFC3339, at)
		f.must(err)
		f.question("received", moment)
	}
	if week := f.board().Week; week.QuestionsReceived != 1 || week.Plays != 0 || *week.PlaysBefore != 0 {
		t.Errorf("after the change of the clocks: %+v", week)
	}
}

// FR-044: new accounts against the week before, in the days of Cairo. An admin is
// no new student, and a student who left is not counted.
func TestNewStudentsOfTheWeek(t *testing.T) {
	f := newFixture(t)
	cairo, err := time.LoadLocation("Africa/Cairo")
	f.must(err)
	local := noon.In(cairo)
	first := time.Date(local.Year(), local.Month(), local.Day()-6, 0, 0, 0, 0, cairo)
	account := func(name, status string, at time.Time) {
		f.exec(`INSERT INTO accounts (id, normalized_email, email, role, status, display_name, created_at)
			SELECT id, address, address, 'STUDENT', $2::text::account_status, CASE $2::text WHEN 'DELETED' THEN 'حساب محذوف' ELSE 'طالب تجريبي ثلاثي' END, $3
			  FROM (SELECT id, CASE $2::text WHEN 'DELETED' THEN 'deleted-' || id || '@account.invalid' ELSE $1 || '@example.test' END AS address
			          FROM (SELECT gen_random_uuid() AS id) one) made`, name, status, at)
	}
	account("now", "ACTIVE", noon.Add(-time.Hour))
	account("stopped", "SUSPENDED", first)
	account("before", "ACTIVE", first.Add(-time.Second))
	account("long.before", "ACTIVE", first.AddDate(0, 0, -7))
	account("too.old", "ACTIVE", first.AddDate(0, 0, -7).Add(-time.Second))
	account("gone", "DELETED", noon)
	if week := f.board().Week; week.Accounts != 2 || week.AccountsBefore != 2 {
		t.Errorf("the new students: %+v", week)
	}
}

// Research R2: whoever tries codes for the password of an admin is seen on the board,
// for a day.
func TestTriesForThePasswordOfAnAdminAreSaid(t *testing.T) {
	f := newFixture(t)
	student := f.id(`INSERT INTO accounts (normalized_email, email, role, status, display_name) VALUES ('student@example.test', 'student@example.test', 'STUDENT', 'ACTIVE', $1) RETURNING id::text`, markedName)
	event := func(account, kind string, at time.Time) {
		f.exec(`INSERT INTO identity_security_events (event_type, account_id, account_revision, request_id, evidence, occurred_at) VALUES ($2, $1::uuid, 1, 'x', '{}', $3)`, account, kind, at)
	}
	const usedUp = "PASSWORD_RESET_CODE_EXHAUSTED"
	event(student, usedUp, noon.Add(-time.Hour))
	event(f.admin, usedUp, noon.Add(-25*time.Hour))
	event(f.admin, "TELEGRAM_LINKED", noon.Add(-time.Hour))
	if got := f.board().Attention.Guessed; len(got) != 0 {
		t.Errorf("nothing of today: %q", got)
	}
	event(f.admin, usedUp, noon.Add(-23*time.Hour))
	event(f.admin, usedUp, noon.Add(-time.Hour))
	if got := f.board().Attention.Guessed; !slices.Equal(got, []string{"أدمن أول"}) {
		t.Errorf("tries of today: %q", got)
	}
}

// FR-044, FR-046: exams, results and students on the board, without a name of a
// student, and with a link only while there is something behind it.
func TestExamsAndStudentsAmongTheActivities(t *testing.T) {
	f := newFixture(t)
	l := f.lessons()
	const gone = "22222222-2222-4222-8222-222222222222"
	student := f.id(`INSERT INTO accounts (normalized_email, email, role, status, display_name) VALUES ('student@example.test', 'student@example.test', 'STUDENT', 'ACTIVE', $1) RETURNING id::text`, markedName)
	exam := f.id(`INSERT INTO exams (series_id, draft, created_by, updated_by) VALUES ($1, '{"questions": []}', $2, $2) RETURNING id::text`, l.series, f.admin)
	attempt := f.id(`WITH version AS (INSERT INTO exam_versions (exam_id, number, series_title, content, questions, essays, points, essay_points, created_by)
			VALUES ($1, 1, 'سلسلة تجريبية', '{"questions": []}', 1, 1, 5, 5, $2) RETURNING id)
		INSERT INTO exam_attempts (exam_id, version_id, account_id, status, started_at, deadline_at, pass_pct, question_order)
		SELECT $1, id, $3, 'in_progress', now(), now() + interval '1 hour', 60, '[]' FROM version RETURNING id::text`, exam, f.admin, student)
	for n, entry := range [][3]string{
		{"EXAM_PUBLISHED", "EXAM", exam}, {"EXAM_CLOSED", "EXAM", exam}, {"EXAM_DELETED", "EXAM", gone},
		{"ATTEMPT_RELEASED", "EXAM_ATTEMPT", attempt}, {"ATTEMPT_REOPENED", "EXAM_ATTEMPT", attempt}, {"ATTEMPT_DELETED", "EXAM_ATTEMPT", gone},
		{"STUDENT_RENAMED", "ACCOUNT", student}, {"STUDENT_SUSPENDED", "ACCOUNT", student}, {"STUDENT_REINSTATED", "ACCOUNT", gone}, {"STUDENT_DELETED", "ACCOUNT", gone},
		{"EXAM_RESULTS_DOWNLOADED", "EXAM", exam}, {"ATTEMPT_SCORED", "EXAM_ATTEMPT", attempt},
	} {
		module := "EXAMS"
		if entry[1] == "ACCOUNT" {
			module = "STUDENTS"
		}
		f.exec(`INSERT INTO audit_events (occurred_at, actor_account_id, actor_role, actor_descriptor, action, module, target_type, target_id, reason, metadata)
			VALUES ($1, $2::uuid, 'ADMIN', 'x', $3, $4, $5, $6, 'x', '{}')`, noon.Add(-time.Duration(n)*time.Minute), f.admin, entry[0], module, entry[1], entry[2])
	}
	var got []string
	for _, a := range f.board().Activity {
		line := a.Kind
		for _, part := range []*string{a.By, a.Text, a.Link} {
			line += "|"
			if part != nil {
				line += *part
			}
		}
		got = append(got, line)
	}
	if want := []string{
		"exam_published|أدمن أول|سلسلة تجريبية|/admin/exams/" + l.series, "exam_closed|أدمن أول|سلسلة تجريبية|/admin/exams/" + l.series, "exam_deleted|أدمن أول||",
		"result_released|أدمن أول||/admin/grading/" + attempt, "result_reopened|أدمن أول||/admin/grading/" + attempt, "attempt_deleted|أدمن أول||",
		"student_renamed|أدمن أول||/admin/students/" + student, "student_suspended|أدمن أول||/admin/students/" + student, "student_reinstated|أدمن أول||", "student_deleted|أدمن أول||",
	}; !slices.Equal(got, want) {
		t.Errorf("the board says\n%s", strings.Join(got, "\n"))
	}
}

func TestPlaysAreCountedForEachDayAndLesson(t *testing.T) {
	f := newFixture(t)
	l := f.lessons()
	var work sync.WaitGroup
	for range 20 {
		work.Go(func() {
			if err := f.service.CountPlay(f.ctx, l.open); err != nil {
				t.Error(err)
			}
		})
	}
	work.Wait()
	// Half past midnight in Cairo.
	f.clock = time.Date(2027, time.March, 10, 22, 30, 0, 0, time.UTC)
	for _, id := range []string{l.open, l.hidden, l.series, "11111111-1111-4111-8111-111111111111", "", "' OR 1=1"} {
		if err := f.service.CountPlay(f.ctx, id); err != nil {
			t.Errorf("%q: %v", id, err)
		}
	}
	if got := f.id(`SELECT string_agg(day || ' ' || plays || ' ' || (item_id = $1), ', ' ORDER BY day) FROM play_counts`, l.open); got != "2027-03-10 20 true, 2027-03-11 1 true" {
		t.Errorf("counted: %s", got)
	}
}

func TestWhatHappenedLast(t *testing.T) {
	f := newFixture(t)
	l := f.lessons()
	var minute int
	log := func(role, action, targetType, target string, metadata string) {
		minute++
		f.exec(`INSERT INTO audit_events (occurred_at, actor_account_id, actor_role, actor_descriptor, action, module, target_type, target_id, reason, metadata)
			VALUES ($1, CASE WHEN $2 = 'ADMIN' THEN $3::uuid END, $2, 'x', $4, 'CONTENT', $5, $6, 'x', $7)`,
			noon.Add(time.Duration(minute)*time.Minute), role, f.admin, action, targetType, target, metadata)
	}
	question := f.question("received", noon)
	const gone = "22222222-2222-4222-8222-222222222222"

	log("SYSTEM", "LESSON_CREATED", "LESSON", l.open, `{"title": "عنوان قديم", "youtube_video_id": "AAAAAAAAAAA"}`)
	log("ADMIN", "QUESTION_ANSWERED", "QUESTION", question, `{"code": "Q-22222"}`)
	log("ADMIN", "LESSON_DELETED", "LESSON", gone, `{"title": "درس تجريبي محذوف"}`)
	log("ADMIN", "QUESTION_DELETED", "QUESTION", gone, `{"code": "Q-22223", "title": "`+markedTitle+`"}`)
	log("SYSTEM", "LESSON_HIDDEN", "LESSON", l.hidden, `{}`)
	log("ADMIN", "SERIES_PUBLISHED", "SERIES", l.series, `{}`)
	log("ADMIN", "ADMIN_ADDED", "ADMIN_ENTRY", gone, `{"email": "second@example.test", "title": "x"}`)
	// None of these has a sentence: by its kind, or by who did it.
	log("SYSTEM", "LESSON_UPDATED", "LESSON", l.open, `{}`)
	log("ADMIN", "LESSON_CREATED", "LESSON", l.open, `{"youtube_video_id": "AAAAAAAAAAA"}`)
	log("ADMIN", "QUESTION_DRAFT_STARTED", "QUESTION", question, `{}`)
	log("ADMIN", "CATEGORY_REORDERED", "CATEGORY", "all", `{}`)

	// A film that failed twice is said once, at its last time.
	film := f.film(l.open)
	for _, after := range []int{1, 3} {
		f.exec(`INSERT INTO processing_attempts (asset_version_id, operation_id, state, error_reason, completed_at) VALUES ($1, gen_random_uuid()::text, 'FAILED', 'x', $2)`,
			film, noon.Add(time.Duration(after)*time.Hour))
	}

	admin, lesson := pointer("أدمن أول"), pointer("درس تجريبي ظاهر")
	want := []Activity{
		{Kind: "film_failed", Text: lesson, Link: pointer("/admin/items/" + l.open)},
		{Kind: "admin_added", By: admin},
		{Kind: "published", By: admin, Text: pointer("سلسلة تجريبية"), Link: pointer("/admin/series/" + l.series)},
		{Kind: "gone_from_youtube", Text: pointer("درس تجريبي مخفي"), Link: pointer("/admin/items/" + l.hidden)},
		{Kind: "question_deleted", By: admin},
		{Kind: "deleted", By: admin, Text: pointer("درس تجريبي محذوف")},
		{Kind: "question_answered", By: admin, Link: pointer("/admin/questions/" + question)},
		{Kind: "lesson_from_youtube", Text: lesson, Link: pointer("/admin/items/" + l.open)},
		{Kind: "question_received", Link: pointer("/admin/questions/" + question)},
	}
	got := f.board().Activity
	said := func(a Activity) string {
		text := a.Kind
		for _, part := range []*string{a.By, a.Text, a.Link} {
			if part == nil {
				text += " | -"
			} else {
				text += " | " + *part
			}
		}
		return text
	}
	for n := range max(len(got), len(want)) {
		if n >= len(got) || n >= len(want) || said(got[n]) != said(want[n]) {
			t.Errorf("%d is another one:", n)
			break
		}
	}
	if t.Failed() {
		for _, activity := range got {
			t.Log("  ", activity.At.Format(time.TimeOnly), said(activity))
		}
	}
	if !slices.IsSortedFunc(got, func(a, b Activity) int { return b.At.Compare(a.At) }) {
		t.Error("they are not in their order")
	}

	for range 12 {
		log("ADMIN", "SETTINGS_UPDATED", "SITE_SETTINGS", "1", `{}`)
	}
	if got := f.board().Activity; len(got) != 10 || got[0].Kind != "film_failed" || got[9].Kind != "settings" {
		t.Errorf("%d of them", len(got))
	}
}

// film is one that waits for its lesson, without the rest of an upload.
func (f *fixture) film(lesson string) string {
	f.Helper()
	const id = "33333333-3333-4333-8333-333333333333"
	tx, err := f.pool.Begin(f.ctx)
	f.must(err)
	defer func() { _ = tx.Rollback(f.ctx) }()
	for _, statement := range []string{
		`SET LOCAL session_replication_role = replica`,
		`INSERT INTO media_asset_versions (id, logical_asset_id, kind, storage_object_key, storage_object_version, content_type, size_bytes, state)
		 VALUES ('` + id + `', '` + id + `', 'VIDEO', 'x', 'x', 'video/mp4', 1, 'PROCESS_FAILED')`,
		`UPDATE items SET pending_video_asset_id = '` + id + `' WHERE id = '` + lesson + `'`,
	} {
		_, err := tx.Exec(f.ctx, statement)
		f.must(err)
	}
	f.must(tx.Commit(f.ctx))
	return id
}

type buckets struct {
	asked int
	err   error
}

func (b *buckets) Sizes(context.Context) (int64, int64, error) {
	b.asked++
	return int64(b.asked) * 100, 7, b.err
}

func TestTheStorageIsMeasuredOnceADay(t *testing.T) {
	f := newFixture(t)
	files := &buckets{err: errors.New("no storage")}
	written := func() string {
		return f.id(`SELECT COALESCE((SELECT ok || ' ' || detail::text || ' ' || (checked_at > now() - interval '1 minute') FROM service_checks WHERE name = 'storage'), 'none')`)
	}
	if err := MeasureStorage(f.ctx, f.pool, files); err == nil || written() != "none" {
		t.Errorf("without a storage: %v, %s", err, written())
	}
	files.err = nil
	for range 2 {
		f.must(MeasureStorage(f.ctx, f.pool, files))
	}
	if got := written(); files.asked != 2 || got != `true {"public_bytes": 200, "private_bytes": 7} true` {
		t.Errorf("asked %d times, written down: %s", files.asked, got)
	}
	f.exec(`UPDATE service_checks SET checked_at = now() - interval '24 hours 1 second'`)
	files.err = errors.New("no storage")
	if err := MeasureStorage(f.ctx, f.pool, files); err == nil || written() != `true {"public_bytes": 200, "private_bytes": 7} false` {
		t.Errorf("the old numbers are gone: %v, %s", err, written())
	}
	files.err = nil
	f.must(MeasureStorage(f.ctx, f.pool, files))
	if got := written(); got != `true {"public_bytes": 400, "private_bytes": 7} true` {
		t.Errorf("a day later: %s", got)
	}
}
