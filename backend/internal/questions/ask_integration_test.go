//go:build integration

package questions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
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
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_questions_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"
)

type fixture struct {
	*testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	service *Service
	links   *Links
	now     time.Time
	// stored are the files of the private storage.
	stored storedFiles
}

type storedFiles map[string]string

func (files storedFiles) OpenObject(_ context.Context, key string) (io.ReadCloser, int64, error) {
	file, found := files[key]
	if !found {
		return nil, 0, fmt.Errorf("no file %q", key)
	}
	return io.NopCloser(strings.NewReader(file)), int64(len(file)), nil
}

// newFixture is the migrated database with an open intake, at noon in Cairo.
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
	links, err := NewLinks(config.NewSecret(strings.Repeat("5a", 32)))
	if err != nil {
		t.Fatal(err)
	}
	stored := storedFiles{}
	service, err := NewService(pool, links, stored)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{T: t, ctx: ctx, pool: pool, service: service, links: links, now: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), stored: stored}
	service.now = func() time.Time { return f.now }
	f.set("question_intake_open = true")
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		f.Fatalf("%s: %v", sql, err)
	}
}

func (f *fixture) set(change string) {
	f.Helper()
	f.exec("UPDATE site_settings SET " + change + " WHERE id = 1")
}

func (f *fixture) count(sql string, args ...any) int {
	f.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, sql, args...).Scan(&n); err != nil {
		f.Fatalf("%s: %v", sql, err)
	}
	return n
}

// traces is what a refusal must not change: the questions and the day's counts.
func (f *fixture) traces() string {
	f.Helper()
	return fmt.Sprint(f.count("SELECT count(*) FROM questions"), " questions, ",
		f.count("SELECT COALESCE(sum(used), 0) FROM question_counters"), " counted")
}

var testNetwork = netip.MustParseAddr("203.0.113.7")

// from is a press of its own from this address.
func from(email string) Submission {
	input := submission()
	input.RequestID, input.Email, input.Network = uuid.NewString(), email, testNetwork
	return input
}

func (f *fixture) ask(input Submission) Receipt {
	f.Helper()
	receipt, err := f.service.Ask(f.ctx, input)
	if err != nil {
		f.Fatalf("asking: %v", err)
	}
	return receipt
}

func (f *fixture) refusal(input Submission) error {
	f.Helper()
	before := f.traces()
	receipt, err := f.service.Ask(f.ctx, input)
	if err == nil {
		f.Fatalf("stored as %s, want a refusal", receipt.Code)
	}
	if after := f.traces(); after != before {
		f.Errorf("a refusal left a trace: %s, before %s", after, before)
	}
	return err
}

func isLimit(err error, kind string) bool {
	var limit *LimitError
	return errors.As(err, &limit) && limit.Kind == kind
}

func TestAQuestionIsStored(t *testing.T) {
	f := newFixture(t)
	var category uuid.UUID
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO categories (name, slug) VALUES ('علم تجريبي', 'علم-تجريبي') RETURNING id`).Scan(&category); err != nil {
		t.Fatal(err)
	}
	input := from("Asker+tag@Example.com")
	id := category.String()
	input.Name, input.CategoryID = text(" سائل تجريبي "), &id
	receipt := f.ask(input)
	if receipt.LeftToday != 1 || receipt.Repeated || !ValidTrack(receipt.Track) {
		t.Fatalf("receipt %+v", receipt)
	}
	var stored struct {
		id                         uuid.UUID
		code, email, name, body    string
		category                   uuid.UUID
		channel, status            string
		track, start               []byte
		created                    time.Time
		telegram, finished, closed bool
	}
	if err := f.pool.QueryRow(f.ctx, `
		SELECT id, code, email, name, body, category_id, channel, status, track_hash, start_hash, created_at,
		       telegram_chat_id IS NOT NULL, finished_at IS NOT NULL, close_reason IS NOT NULL
		  FROM questions`).Scan(&stored.id, &stored.code, &stored.email, &stored.name, &stored.body, &stored.category, &stored.channel,
		&stored.status, &stored.track, &stored.start, &stored.created, &stored.telegram, &stored.finished, &stored.closed); err != nil {
		t.Fatal(err)
	}
	if stored.code != receipt.Code || stored.email != "Asker+tag@Example.com" || stored.name != "سائل تجريبي" || stored.body != testBody ||
		stored.category != category || stored.channel != "email" || stored.status != "received" || !stored.created.Equal(f.now) ||
		stored.start != nil || stored.telegram || stored.finished || stored.closed {
		t.Errorf("stored %+v", stored)
	}
	// The link is computed from the id, and the row has its hash only.
	if receipt.Track != f.links.Track(stored.id) || !slices.Equal(stored.track, Digest(receipt.Track)) {
		t.Error("the link of the answer does not open this question")
	}
	// No count shows whose it is.
	if n := f.count(`SELECT count(*) FROM question_counters WHERE day = '2026-12-25' AND used = 1 AND octet_length(key) = 32`); n != 2 {
		t.Errorf("%d counts, want one for the address and one for the network", n)
	}
	if n := f.count(`SELECT count(*) FROM audit_events`) + f.count(`SELECT count(*) FROM outbox_events`); n != 0 {
		t.Errorf("a question left %d rows in tables that never forget", n)
	}
}

// FR-030: Telegram can be chosen only while a bot is there and switched on.
func TestTelegramNeedsABot(t *testing.T) {
	f := newFixture(t)
	input := from(testEmail)
	input.Channel = ByTelegram
	if got := refused(f.refusal(input)); !slices.Equal(got, []string{"channel INVALID_VALUE"}) {
		t.Errorf("without a bot: %v", got)
	}
	f.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', false, '{"error": "network"}')`)
	if got := refused(f.refusal(input)); !slices.Equal(got, []string{"channel INVALID_VALUE"}) {
		t.Errorf("with a bot whose name nobody knows: %v", got)
	}
	f.exec(`UPDATE service_checks SET ok = true, detail = '{"username": "alshimy_example_bot"}'`)
	f.set("answers_by_telegram = false")
	if got := refused(f.refusal(input)); !slices.Equal(got, []string{"channel INVALID_VALUE"}) {
		t.Errorf("switched off: %v", got)
	}
	f.set("answers_by_telegram = true")
	f.ask(input)
	var id uuid.UUID
	var start []byte
	if err := f.pool.QueryRow(f.ctx, `SELECT id, start_hash FROM questions WHERE channel = 'telegram'`).Scan(&id, &start); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(start, Digest(f.links.Start(id))) {
		t.Error("the bot would not know this question")
	}
}

func TestAnUnknownCategory(t *testing.T) {
	f := newFixture(t)
	input := from(testEmail)
	id := uuid.NewString()
	input.CategoryID = &id
	if got := refused(f.refusal(input)); !slices.Equal(got, []string{"category_id UNKNOWN_REFERENCE"}) {
		t.Errorf("refused %v", got)
	}
}

// BR-Q6, FR-006, also between opening the form and sending it.
func TestAClosedIntake(t *testing.T) {
	f := newFixture(t)
	first := from(testEmail)
	receipt := f.ask(first)
	f.set("question_intake_open = false, question_closed_message = 'رسالة تجريبية'")
	var closed *ClosedError
	if err := f.refusal(from("other@example.com")); !errors.As(err, &closed) || closed.Message != "رسالة تجريبية" {
		t.Errorf("closed: %v", err)
	}
	// It is said before anything about the fields.
	broken := from("x")
	if err := f.refusal(broken); !errors.As(err, &closed) {
		t.Errorf("closed, with a broken address: %v", err)
	}
	if again := f.ask(first); !again.Repeated || again.Code != receipt.Code || again.Track != receipt.Track || again.LeftToday != 1 {
		t.Errorf("the same press after the closing: %+v, want %+v", again, receipt)
	}
}

// FR-004: one press is one question, whatever happened in between.
func TestTheSamePress(t *testing.T) {
	f := newFixture(t)
	first := from(testEmail)
	first.Name = text("سائل تجريبي")
	receipt := f.ask(first)
	f.ask(from(testEmail))
	before := f.traces()

	same := first
	same.Email, same.Body, same.Name = " "+testEmail+" ", testBody+"‏\r\n", text("سائل تجريبي ")
	if again := f.ask(same); !again.Repeated || again.Code != receipt.Code || again.Track != receipt.Track || again.LeftToday != 0 {
		t.Errorf("the same press after the last question of the day: %+v, want %+v", again, receipt)
	}
	for name, change := range map[string]func(*Submission){
		"another text":    func(s *Submission) { s.Body += " تاني" },
		"another address": func(s *Submission) { s.Email = "other@example.com" },
		"another case":    func(s *Submission) { s.Email = strings.ToUpper(testEmail) },
		"another name":    func(s *Submission) { s.Name = text("سائل تاني") },
		"no name":         func(s *Submission) { s.Name = nil },
		"another علم":     func(s *Submission) { s.CategoryID = text(uuid.NewString()) },
		"another way":     func(s *Submission) { s.Channel = ByTelegram },
		"a broken text":   func(s *Submission) { s.Body = "" },
	} {
		other := first
		change(&other)
		if err := f.refusal(other); !errors.Is(err, ErrPressReused) {
			t.Errorf("%s under the same id: %v", name, err)
		}
	}
	// What an admin changed since is not what the asker sent.
	f.exec(`INSERT INTO categories (name, slug) VALUES ('علم تجريبي', 'علم-تجريبي')`)
	f.exec(`UPDATE questions SET category_id = (SELECT id FROM categories LIMIT 1), version = 2 WHERE request_id = $1`, first.RequestID)
	if again := f.ask(first); !again.Repeated || again.Code != receipt.Code {
		t.Errorf("after an admin gave it a علم: %+v", again)
	}
	if after := f.traces(); after != before {
		t.Errorf("%s, before %s", after, before)
	}
}

func TestTheSamePressTwiceInOneMoment(t *testing.T) {
	f := newFixture(t)
	// With one question a day the second press also meets the limit.
	f.set("question_daily_limit = 1")
	for round := range 20 {
		input := from(fmt.Sprintf("asker%d@example.com", round))
		receipts, errs := atOnce(4, func(int) (Receipt, error) { return f.service.Ask(f.ctx, input) })
		fresh := 0
		for i, err := range errs {
			if err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
			if receipts[i].Code != receipts[0].Code || receipts[i].Track != receipts[0].Track {
				t.Fatalf("round %d: two questions from one press", round)
			}
			if !receipts[i].Repeated {
				fresh++
			}
		}
		if fresh != 1 {
			t.Fatalf("round %d: %d of 4 say that they stored it", round, fresh)
		}
	}
	if got := f.traces(); got != "20 questions, 40 counted" {
		t.Error(got)
	}
}

func atOnce(n int, do func(i int) (Receipt, error)) ([]Receipt, []error) {
	receipts, errs := make([]Receipt, n), make([]error, n)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range n {
		group.Go(func() {
			<-start
			receipts[i], errs[i] = do(i)
		})
	}
	close(start)
	group.Wait()
	return receipts, errs
}

// SC-002: of 20 at once from one address two are stored.
func TestTwentyAtOnceFromOneAddress(t *testing.T) {
	f := newFixture(t)
	_, errs := atOnce(20, func(int) (Receipt, error) { return f.service.Ask(f.ctx, from(testEmail)) })
	stored := 0
	for _, err := range errs {
		if err == nil {
			stored++
		} else if !isLimit(err, LimitEmail) {
			t.Errorf("refused with %v", err)
		}
	}
	if got := f.traces(); stored != 2 || got != "2 questions, 4 counted" {
		t.Errorf("%d say that they are stored, %s", stored, got)
	}
}

// FR-003: 20 a day from one network, whatever addresses are typed.
func TestFortyAtOnceFromOneNetwork(t *testing.T) {
	f := newFixture(t)
	_, errs := atOnce(40, func(i int) (Receipt, error) {
		input := from(fmt.Sprintf("asker%d@example.com", i))
		// The addresses of one connection.
		input.Network = netip.MustParseAddr(fmt.Sprintf("2001:db8:1:2::%x", i+1))
		return f.service.Ask(f.ctx, input)
	})
	stored := 0
	for _, err := range errs {
		if err == nil {
			stored++
		} else if !isLimit(err, LimitNetwork) {
			t.Errorf("refused with %v", err)
		}
	}
	if got := f.traces(); stored != 20 || got != "20 questions, 40 counted" {
		t.Errorf("%d say that they are stored, %s", stored, got)
	}
	neighbour := from("neighbour@example.com")
	neighbour.Network = netip.MustParseAddr("2001:db8:1:3::1")
	f.ask(neighbour)
}

// FR-002: another spelling is no other mailbox.
func TestSpellingsOfOneAddress(t *testing.T) {
	f := newFixture(t)
	f.ask(from("some.body@gmail.com"))
	f.ask(from("SomeBody+questions@googlemail.com"))
	var limit *LimitError
	if err := f.refusal(from(" s.o.m.e.b.o.d.y@GMAIL.com ")); !errors.As(err, &limit) || limit.Kind != LimitEmail || limit.Limit != 2 {
		t.Errorf("the third spelling: %v", err)
	}
	// Dots mean something everywhere else.
	f.ask(from("some.body@example.com"))
	f.ask(from("some.body+x@example.com"))
	f.ask(from("somebody@example.com"))
	if err := f.refusal(from("some.body+y@example.com")); !isLimit(err, LimitEmail) {
		t.Errorf("the third tag: %v", err)
	}
}

func TestMidnightInCairo(t *testing.T) {
	f := newFixture(t)
	f.now = time.Date(2026, 12, 25, 21, 59, 0, 0, time.UTC)
	f.ask(from(testEmail))
	if left := f.ask(from(testEmail)).LeftToday; left != 0 {
		t.Errorf("%d left after two", left)
	}
	if err := f.refusal(from(testEmail)); !isLimit(err, LimitEmail) {
		t.Errorf("the third before midnight: %v", err)
	}
	f.now = f.now.Add(time.Minute)
	if left := f.ask(from(testEmail)).LeftToday; left != 1 {
		t.Errorf("%d left after the first of the new day", left)
	}
}

// BR-Q3: the number is a setting, and what was counted stays counted.
func TestTheLimitChangesDuringTheDay(t *testing.T) {
	f := newFixture(t)
	first := from(testEmail)
	f.ask(first)
	f.ask(from(testEmail))
	f.set("question_daily_limit = 1")
	var limit *LimitError
	if err := f.refusal(from(testEmail)); !errors.As(err, &limit) || limit.Limit != 1 {
		t.Errorf("two of one: %v", err)
	}
	if left := f.ask(first).LeftToday; left != 0 {
		t.Errorf("%d left with two of one", left)
	}
	f.set("question_daily_limit = 3")
	if left := f.ask(from(testEmail)).LeftToday; left != 0 {
		t.Errorf("%d left after three of three", left)
	}
}

func TestAClosedQuestionStillCounts(t *testing.T) {
	f := newFixture(t)
	f.ask(from(testEmail))
	f.exec(`UPDATE questions SET status = 'closed', close_reason = 'duplicate', finished_at = now()`)
	f.ask(from(testEmail))
	f.exec(`DELETE FROM questions`)
	if err := f.refusal(from(testEmail)); !isLimit(err, LimitEmail) {
		t.Errorf("after closing and deleting: %v", err)
	}
}

// A code that is taken is not the asker's problem.
func TestACodeThatIsTaken(t *testing.T) {
	f := newFixture(t)
	taken := f.ask(from("first@example.com")).Code
	codes := []string{taken, taken, "Q-22222"}
	f.service.code = func() (string, error) {
		code := codes[0]
		codes = codes[1:]
		return code, nil
	}
	if got := f.ask(from("second@example.com")).Code; got != "Q-22222" {
		t.Errorf("code %s", got)
	}
	f.service.code = func() (string, error) { return taken, nil }
	if err := f.refusal(from("third@example.com")); err == nil {
		t.Error("a code was given twice")
	}
}

// No error may repeat what was typed: errors end in logs.
func TestADatabaseErrorSaysNothingOfTheQuestion(t *testing.T) {
	f := newFixture(t)
	f.exec(`ALTER TABLE questions ADD CONSTRAINT refuses_everything CHECK (length(body) < 5)`)
	err := f.refusal(from("canary@example.com"))
	for _, format := range []string{"%v", "%+v", "%#v"} {
		if said := fmt.Sprintf(format, err); strings.Contains(said, "canary") || strings.Contains(said, "سؤال") {
			t.Errorf("%s: %s", format, said)
		}
	}
	for unwrapped := err; unwrapped != nil; unwrapped = errors.Unwrap(unwrapped) {
		if said := fmt.Sprintf("%#v", unwrapped); strings.Contains(said, "canary") {
			t.Errorf("inside: %s", said)
		}
	}
	if !strings.Contains(err.Error(), "refuses_everything") {
		t.Errorf("the error does not say what refused: %v", err)
	}
	f.pool.Close()
	if _, err := f.service.Ask(f.ctx, from("canary@example.com")); err == nil || strings.Contains(err.Error(), "canary") {
		t.Errorf("without a database: %v", err)
	}
}

func TestTheIntakeAsVisitorsSeeIt(t *testing.T) {
	f := newFixture(t)
	want := func(want string) {
		t.Helper()
		intake, err := f.service.Intake(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		show := func(value *string) string {
			if value == nil {
				return "-"
			}
			return *value
		}
		if got := fmt.Sprintf("%v|%s|%s|%d|%v|%s", intake.Open, show(intake.Message), show(intake.Intro), intake.DailyLimit,
			intake.Telegram, show(intake.BotName)); got != want {
			t.Errorf("intake %s, want %s", got, want)
		}
	}
	want("true|-|-|2|false|-")
	if intake, err := f.service.Intake(f.ctx); err != nil || intake.Categories == nil || len(intake.Categories) != 0 {
		t.Errorf("without content: %+v, %v", intake.Categories, err)
	}
	f.set("question_closed_message = 'رسالة تجريبية', question_intro = '[نص الشيخ]', question_daily_limit = 5")
	f.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "alshimy_example_bot"}')`)
	want("true|-|[نص الشيخ]|5|true|alshimy_example_bot")
	f.set("question_intake_open = false")
	want("false|رسالة تجريبية|[نص الشيخ]|5|true|alshimy_example_bot")
	f.set("question_closed_message = '', answers_by_telegram = false")
	want("false|-|[نص الشيخ]|5|false|-")
}

// A علم is offered when a visitor can already see it: one that only holds a
// draft is not public, not even by name.
func TestTheFormOffersThePublicCategories(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO categories (name, slug, sort_order) VALUES
		('علم بسلسلة', 'c-series', 2), ('علم بمحاضرة', 'c-item', 1), ('علم بمسودة', 'c-draft', 3), ('علم بسلسلة فاضية', 'c-empty', 4), ('علم فاضي', 'c-none', 5)`)
	f.exec(`INSERT INTO item_types (name, slug) VALUES ('نوع تجريبي', 'type')`)
	f.exec(`INSERT INTO series (title, slug, category_id, state, published_at)
		SELECT 'سلسلة تجريبية', 's-' || slug, id, CASE slug WHEN 'c-draft' THEN 'draft' ELSE 'published' END, CASE slug WHEN 'c-draft' THEN NULL ELSE now() END
		  FROM categories WHERE slug IN ('c-series', 'c-draft', 'c-empty')`)
	f.exec(`INSERT INTO items (series_id, number, title, recorded_at, video_source, youtube_video_id, state, published_at)
		SELECT id, 1, 'درس تجريبي', '2026-12-01', 'youtube', 'AAAAAAAAAA' || row_number() OVER (ORDER BY slug), 'published', now()
		  FROM series WHERE slug <> 's-c-empty'`)
	f.exec(`INSERT INTO items (item_type_id, category_id, slug, title, recorded_at, video_source, youtube_video_id, state, published_at)
		SELECT t.id, c.id, 'item', 'محاضرة تجريبية', '2026-12-01', 'youtube', 'BBBBBBBBBB1', 'published', now()
		  FROM item_types t, categories c WHERE t.slug = 'type' AND c.slug = 'c-item'`)

	intake, err := f.service.Intake(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, category := range intake.Categories {
		names = append(names, category.Name)
	}
	if want := []string{"علم بمحاضرة", "علم بسلسلة"}; !slices.Equal(names, want) {
		t.Fatalf("offered %q, want %q", names, want)
	}
	input := from("asker@example.com")
	input.CategoryID = &intake.Categories[0].ID
	if _, err := f.service.Ask(f.ctx, input); err != nil {
		t.Errorf("a question with an offered علم: %v", err)
	}
}
