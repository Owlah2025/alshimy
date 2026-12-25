//go:build integration

package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_settings_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"
)

type fixture struct {
	*testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	service *Service
	actor   content.Actor
}

// newFixture starts from the migrated database with one active admin.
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
	pool, err := pgxpool.New(ctx, testDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	service, err := NewService(pool)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{T: t, ctx: ctx, pool: pool, service: service}
	f.actor = content.Actor{AccountID: f.account("first@example.test", "ADMIN", "ACTIVE"), CorrelationID: "test-request"}
	f.exec(`INSERT INTO admin_entries (email, status, account_id, added_by, activated_at)
		VALUES ('first@example.test', 'active', $1::uuid, $1::uuid, now())`, f.actor.AccountID)
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) account(email, role, status string) string {
	f.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ($1, $1, $2, $3::account_status, 'اسم الاختبار', CASE WHEN $3::account_status = 'ACTIVE' THEN now() END) RETURNING id::text`, email, role, status).Scan(&id); err != nil {
		f.Fatal(err)
	}
	return id
}

// activate stands in for the new password that makes a listed email an admin;
// the real one is tested in internal/identity.
func (f *fixture) activate(accountID string) {
	f.Helper()
	if err := pgx.BeginFunc(f.ctx, f.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(f.ctx, `UPDATE admin_entries e SET status = 'active', account_id = a.id, activated_at = now()
			FROM accounts a WHERE a.id = $1::uuid AND e.email = a.normalized_email`, accountID); err != nil {
			return err
		}
		return identity.SetRoleInTransaction(f.ctx, tx, accountID, identity.RoleAdmin, time.Now().UTC())
	}); err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) role(accountID string) string {
	f.Helper()
	var role string
	if err := f.pool.QueryRow(f.ctx, `SELECT role::text FROM accounts WHERE id = $1::uuid`, accountID).Scan(&role); err != nil {
		f.Fatal(err)
	}
	return role
}

func (f *fixture) add(email string) Admin {
	f.Helper()
	added, err := f.service.AddAdmin(f.ctx, f.actor, email)
	if err != nil {
		f.Fatalf("adding %s: %v", email, err)
	}
	return added
}

// audited proves one event per change, naming the admin who made it (BR-G6).
func (f *fixture) audited(action string, want int) {
	f.Helper()
	var got int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM audit_events WHERE action = $1 AND module = 'SETTINGS'
		AND actor_account_id = $2::uuid AND actor_role = 'ADMIN' AND correlation_id = 'test-request'`, action, f.actor.AccountID).Scan(&got); err != nil {
		f.Fatal(err)
	}
	if got != want {
		f.Fatalf("%d %s events, want %d", got, action, want)
	}
}

func text(value string) *string { return &value }

func inputOf(v Settings) Input {
	return Input{
		SiteName: &v.SiteName, SheikhName: &v.SheikhName, SheikhShortName: &v.SheikhShortName, MosqueLine: &v.MosqueLine,
		AboutText: &v.AboutText, YouTubeURL: v.YouTubeURL, FacebookURL: v.FacebookURL, TelegramURL: v.TelegramURL,
		TelegramBotURL: v.TelegramBotURL,
	}
}

func TestSiteSettings(t *testing.T) {
	f := newFixture(t)
	start, err := f.service.Get(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if start.AboutText != "" {
		t.Fatal("the about text must start empty: it is the sheikh's to write (constitution VI)")
	}

	in := inputOf(start)
	in.MosqueLine, in.YouTubeURL = text("  سطر المسجد الجديد "), text("https://www.youtube.com/@example")
	saved, err := f.service.Update(f.ctx, f.actor, start.Version, in)
	if err != nil {
		t.Fatal(err)
	}
	if saved.MosqueLine != "سطر المسجد الجديد" || *saved.YouTubeURL != "https://www.youtube.com/@example" || saved.Version != start.Version+1 {
		t.Fatalf("saved %+v", saved)
	}
	f.audited("SETTINGS_UPDATED", 1)

	if _, err := f.service.Update(f.ctx, f.actor, start.Version, in); !errors.Is(err, content.ErrEditConflict) {
		t.Fatalf("a stale save answered %v", err)
	}
	if again, err := f.service.Update(f.ctx, f.actor, saved.Version, in); err != nil || again.Version != saved.Version {
		t.Fatalf("saving no change made version %d (%v)", again.Version, err)
	}
	f.audited("SETTINGS_UPDATED", 1)

	in.YouTubeURL = text(" ")
	if saved, err = f.service.Update(f.ctx, f.actor, saved.Version, in); err != nil || saved.YouTubeURL != nil {
		t.Fatalf("a blank link was kept: %v (%v)", saved.YouTubeURL, err)
	}

	for name, refused := range map[string]struct {
		change func(*Input)
		field  string
		code   string
	}{
		"http":          {func(in *Input) { in.YouTubeURL = text("http://youtube.com/@x") }, "youtube_url", CodeNotHTTPS},
		"script":        {func(in *Input) { in.FacebookURL = text("javascript:alert(1)") }, "facebook_url", CodeNotHTTPS},
		"no host":       {func(in *Input) { in.TelegramURL = text("https:///channel") }, "telegram_url", CodeNotHTTPS},
		"plain word":    {func(in *Input) { in.TelegramBotURL = text("https://telegram") }, "telegram_bot_url", CodeNotHTTPS},
		"user info":     {func(in *Input) { in.TelegramURL = text("https://t.me@evil.example/x") }, "telegram_url", CodeNotHTTPS},
		"quote":         {func(in *Input) { in.TelegramURL = text(`https://t.me/"x`) }, "telegram_url", CodeNotHTTPS},
		"empty name":    {func(in *Input) { in.SiteName = text("  ") }, "site_name", content.CodeRequired},
		"missing about": {func(in *Input) { in.AboutText = nil }, "about_text", content.CodeRequired},
		"long mosque":   {func(in *Input) { in.MosqueLine = text(strings.Repeat("م", 201)) }, "mosque_line", content.CodeTooLong},
	} {
		in := inputOf(saved)
		refused.change(&in)
		var field *content.FieldError
		if _, err := f.service.Update(f.ctx, f.actor, saved.Version, in); !errors.As(err, &field) || field.Field != refused.field || field.Code != refused.code {
			t.Errorf("%s: %v, want %s on %s", name, err, refused.code, refused.field)
		}
	}
}

// The mosque's details and the line under the sheikh's name are an admin's to
// write: they start empty, an empty one is null, and it may always be emptied
// again (FR-031, FR-040).
func TestMosqueAndRoleLine(t *testing.T) {
	f := newFixture(t)
	start, err := f.service.Get(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if start.MosqueName != nil || start.MosqueAddress != nil || start.MosqueMapURL != nil || start.SheikhRoleLine != nil {
		t.Fatalf("a new site already has mosque details: %+v", start)
	}
	if start.Mosque() != nil {
		t.Fatalf("a mosque without any detail is %+v, want null", start.Mosque())
	}

	save := func(from Settings, change func(*Input)) Settings {
		t.Helper()
		in := inputOf(from)
		change(&in)
		saved, err := f.service.Update(f.ctx, f.actor, from.Version, in)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}

	saved := save(start, func(in *Input) {
		in.MosqueName, in.MosqueAddress = text(" مسجد الاختبار "), text("شارع الاختبار")
		in.MosqueMapURL, in.SheikhRoleLine = text(" https://maps.example.com/x "), text("سطر الاختبار")
	})
	mosque := saved.Mosque()
	if mosque == nil || *mosque.Name != "مسجد الاختبار" || *mosque.Address != "شارع الاختبار" ||
		*mosque.MapURL != "https://maps.example.com/x" || *saved.SheikhRoleLine != "سطر الاختبار" {
		t.Fatalf("saved %+v, mosque %+v", saved, mosque)
	}
	f.audited("SETTINGS_UPDATED", 1)
	var logged string
	if err := f.pool.QueryRow(f.ctx, `SELECT string_agg(field, ',' ORDER BY field) FROM audit_events, jsonb_object_keys(metadata) AS field
		WHERE action = 'SETTINGS_UPDATED'`).Scan(&logged); err != nil || logged != "mosque_address,mosque_map_url,mosque_name,sheikh_role_line" {
		t.Fatalf("the audit event names %q (%v)", logged, err)
	}

	// The form of 002 does not send them until 003 gives it the fields.
	kept := save(saved, func(in *Input) { in.MosqueLine = text("سطر آخر") })
	if kept.Mosque() == nil || *kept.Mosque().Name != "مسجد الاختبار" || *kept.Mosque().MapURL != "https://maps.example.com/x" || *kept.SheikhRoleLine != "سطر الاختبار" {
		t.Fatalf("a save without the four fields lost them: %+v", kept)
	}

	// Each may be empty on its own, and what is left still shows.
	partly := save(kept, func(in *Input) { in.MosqueAddress, in.MosqueMapURL = text(""), text("  ") })
	if mosque := partly.Mosque(); mosque == nil || mosque.Name == nil || mosque.Address != nil || mosque.MapURL != nil {
		t.Fatalf("a mosque with a name only is %+v", mosque)
	}
	emptied := save(partly, func(in *Input) { in.MosqueName, in.SheikhRoleLine = text(" "), text("") })
	if emptied.MosqueName != nil || emptied.SheikhRoleLine != nil || emptied.Mosque() != nil {
		t.Fatalf("emptied %+v", emptied)
	}

	for name, refused := range map[string]struct {
		change func(*Input)
		field  string
		code   string
	}{
		"http map":     {func(in *Input) { in.MosqueMapURL = text("http://maps.example.com/x") }, "mosque_map_url", CodeNotHTTPS},
		"script map":   {func(in *Input) { in.MosqueMapURL = text("javascript:alert(1)") }, "mosque_map_url", CodeNotHTTPS},
		"long name":    {func(in *Input) { in.MosqueName = text(strings.Repeat("م", 201)) }, "mosque_name", content.CodeTooLong},
		"long address": {func(in *Input) { in.MosqueAddress = text(strings.Repeat("م", 301)) }, "mosque_address", content.CodeTooLong},
		"long role":    {func(in *Input) { in.SheikhRoleLine = text(strings.Repeat("م", 201)) }, "sheikh_role_line", content.CodeTooLong},
	} {
		in := inputOf(emptied)
		refused.change(&in)
		var field *content.FieldError
		if _, err := f.service.Update(f.ctx, f.actor, emptied.Version, in); !errors.As(err, &field) || field.Field != refused.field || field.Code != refused.code {
			t.Errorf("%s: %v, want %s on %s", name, err, refused.code, refused.field)
		}
	}
}

// What any visitor may read has the mosque's name and nothing of the biography,
// the address or the role line, which only their own pages carry.
func TestPublicSettingsFields(t *testing.T) {
	f := newFixture(t)
	start, err := f.service.Get(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	fields := func(v Public) map[string]any {
		t.Helper()
		encoded, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	before := fields(start.Public)
	if value, present := before["mosque_name"]; !present || value != nil {
		t.Errorf("an empty mosque name is %v (present %t), want null", value, present)
	}

	in := inputOf(start)
	in.MosqueName, in.MosqueAddress, in.SheikhRoleLine, in.AboutText = text("مسجد الاختبار"), text("شارع الاختبار"), text("سطر الاختبار"), text("ترجمة الاختبار")
	saved, err := f.service.Update(f.ctx, f.actor, start.Version, in)
	if err != nil {
		t.Fatal(err)
	}
	after := fields(saved.Public)
	if after["mosque_name"] != "مسجد الاختبار" {
		t.Errorf("mosque_name = %v", after["mosque_name"])
	}
	want := []string{"facebook_url", "mosque_line", "mosque_name", "sheikh_name", "sheikh_short_name", "site_name", "telegram_bot_url", "telegram_url", "youtube_url"}
	if got := slices.Sorted(maps.Keys(after)); !slices.Equal(got, want) {
		t.Errorf("public fields = %v, want %v", got, want)
	}
}

// Spec 006, D13, D20: the settings know whether there is a bot, by the rule of the
// form for visitors: one with a name. Saving tells it as well, and nobody writes it.
func TestSettingsKnowTheBot(t *testing.T) {
	f := newFixture(t)
	for _, step := range []struct {
		name, stored string
		want         *TelegramBot
	}{
		{"never connected", `DELETE FROM service_checks`, nil},
		{"a token that is refused", `INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', false, '{"error": "bot_refused"}')`, nil},
		{"connected", `UPDATE service_checks SET ok = true, detail = '{"username": "alshimy_example_bot", "waiting": 0, "error": null}'`, &TelegramBot{Works: true}},
		{"out of reach", `UPDATE service_checks SET ok = false, detail = detail || '{"error": "network"}'`, &TelegramBot{}},
		{"another service", `UPDATE service_checks SET name = 'storage'`, nil},
	} {
		if _, err := f.pool.Exec(f.ctx, step.stored); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		read, err := f.service.Get(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		in := inputOf(read)
		in.MosqueLine = text("سطر " + step.name)
		saved, err := f.service.Update(f.ctx, f.actor, read.Version, in)
		if err != nil {
			t.Fatal(err)
		}
		for from, got := range map[string]*TelegramBot{"read": read.TelegramBot, "saved": saved.TelegramBot} {
			if (got == nil) != (step.want == nil) || got != nil && *got != *step.want {
				t.Errorf("%s, %s: %+v, want %+v", step.name, from, got, step.want)
			}
		}
		if public, err := json.Marshal(saved.Public); err != nil || strings.Contains(string(public), `"telegram_bot":`) {
			t.Errorf("%s: a visitor reads the state of the bot: %s %v", step.name, public, err)
		}
	}
}

// Spec 006, FR-002, FR-006, FR-043: what an admin sets for the questions. It
// starts closed and without a word in the sheikh's name.
func TestQuestionSettings(t *testing.T) {
	f := newFixture(t)
	start, err := f.service.Get(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if start.Questions != (Questions{DailyLimit: 2, AnswersByTelegram: true}) {
		t.Fatalf("a new site has %+v, want a closed intake, two a day and no text", start.Questions)
	}
	save := func(from Settings, change func(*Input)) Settings {
		t.Helper()
		in := inputOf(from)
		change(&in)
		saved, err := f.service.Update(f.ctx, f.actor, from.Version, in)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	yes, no := true, false
	number := func(n int) *int { return &n }

	saved := save(start, func(in *Input) {
		in.QuestionIntakeOpen, in.QuestionClosedMessage, in.QuestionDailyLimit = &yes, text(" رسالة الاختبار "), number(10)
		in.QuestionIntro, in.AnswersByTelegram = text("مقدمة الاختبار\nسطر تاني "), &no
	})
	if want := (Questions{true, "رسالة الاختبار", 10, "مقدمة الاختبار\nسطر تاني", false}); saved.Questions != want || saved.Version != start.Version+1 {
		t.Fatalf("saved %+v in version %d, want %+v", saved.Questions, saved.Version, want)
	}
	f.audited("SETTINGS_UPDATED", 1)
	var logged string
	if err := f.pool.QueryRow(f.ctx, `SELECT string_agg(key || '=' || value, ' ' ORDER BY key) FROM audit_events, jsonb_each_text(metadata)
		WHERE action = 'SETTINGS_UPDATED'`).Scan(&logged); err != nil {
		t.Fatal(err)
	}
	if want := `answers_by_telegram=["yes", "no"] question_closed_message=["", "رسالة الاختبار"] question_daily_limit=["2", "10"] question_intake_open=["no", "yes"] question_intro=changed`; logged != want {
		t.Errorf("the audit event has %s\nwant %s", logged, want)
	}

	// A form that does not know them changes nothing, and so does the same again.
	kept := save(saved, func(in *Input) { in.MosqueLine = text("سطر آخر") })
	if kept.Questions != saved.Questions {
		t.Fatalf("a save without them left %+v, want %+v", kept.Questions, saved.Questions)
	}
	if again := save(kept, func(in *Input) { in.QuestionIntakeOpen, in.QuestionDailyLimit = &yes, number(10) }); again.Version != kept.Version {
		t.Fatalf("saving no change made version %d", again.Version)
	}
	emptied := save(kept, func(in *Input) {
		in.QuestionClosedMessage, in.QuestionIntro, in.QuestionDailyLimit = text("  "), text(""), number(1)
	})
	if want := (Questions{IntakeOpen: true, DailyLimit: 1}); emptied.Questions != want {
		t.Fatalf("emptied %+v, want %+v", emptied.Questions, want)
	}
	save(emptied, func(in *Input) {
		in.QuestionClosedMessage, in.QuestionIntro = text(strings.Repeat("م", 300)), text(strings.Repeat("م", 2000))
	})

	for name, refused := range map[string]struct {
		change func(*Input)
		field  string
		code   string
	}{
		"none a day":   {func(in *Input) { in.QuestionDailyLimit = number(0) }, "question_daily_limit", content.CodeInvalid},
		"minus a day":  {func(in *Input) { in.QuestionDailyLimit = number(-1) }, "question_daily_limit", content.CodeInvalid},
		"eleven a day": {func(in *Input) { in.QuestionDailyLimit = number(11) }, "question_daily_limit", content.CodeInvalid},
		"long message": {func(in *Input) { in.QuestionClosedMessage = text(strings.Repeat("م", 301)) }, "question_closed_message", content.CodeTooLong},
		"long intro":   {func(in *Input) { in.QuestionIntro = text(strings.Repeat("م", 2001)) }, "question_intro", content.CodeTooLong},
	} {
		in := inputOf(emptied)
		refused.change(&in)
		var field *content.FieldError
		if _, err := f.service.Update(f.ctx, f.actor, emptied.Version, in); !errors.As(err, &field) || field.Field != refused.field || field.Code != refused.code {
			t.Errorf("%s: %v, want %s on %s", name, err, refused.code, refused.field)
		}
	}
}

// FR-006: the switch of the inbox. It changes nothing else, and the settings of
// another admin who has them open notice it.
func TestTheSwitchOfTheIntake(t *testing.T) {
	f := newFixture(t)
	before, err := f.service.Get(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	press := func(open bool, message string) Settings {
		t.Helper()
		if got, err := f.service.SetIntake(f.ctx, f.actor, Intake{open, message}); err != nil || got != (Intake{open, strings.TrimSpace(message)}) {
			t.Fatalf("the switch gave %+v, %v", got, err)
		}
		after, err := f.service.Get(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		return after
	}
	opened := press(true, " رسالة الاختبار ")
	want := before
	want.IntakeOpen, want.ClosedMessage, want.Version, want.UpdatedAt = true, "رسالة الاختبار", before.Version+1, opened.UpdatedAt
	if !reflect.DeepEqual(opened, want) {
		t.Errorf("the switch made %+v\nwant %+v", opened, want)
	}
	if again := press(true, "رسالة الاختبار"); again.Version != opened.Version {
		t.Errorf("pressing it again made version %d", again.Version)
	}
	f.audited("SETTINGS_UPDATED", 1)
	if _, err := f.service.Update(f.ctx, f.actor, before.Version, inputOf(before)); !errors.Is(err, content.ErrEditConflict) {
		t.Errorf("an open form saved over the switch: %v", err)
	}
	if closed := press(false, ""); closed.IntakeOpen || closed.ClosedMessage != "" {
		t.Errorf("closing left %+v", closed.Questions)
	}
	f.audited("SETTINGS_UPDATED", 2)

	var field *content.FieldError
	if _, err := f.service.SetIntake(f.ctx, f.actor, Intake{true, strings.Repeat("م", 301)}); !errors.As(err, &field) || field.Field != "message" || field.Code != content.CodeTooLong {
		t.Errorf("a long message: %v", err)
	}
	if after := press(false, ""); after.IntakeOpen {
		t.Error("a refused switch opened the intake")
	}
}

func TestAdminsList(t *testing.T) {
	f := newFixture(t)
	student := f.account("student@example.test", "STUDENT", "ACTIVE")
	unverified := f.account("unverified@example.test", "STUDENT", "PENDING_VERIFICATION")

	// The password of an existing account may be somebody else's, even when the
	// address is verified, so listing it promotes nobody (BR-A6).
	if added := f.add(" Student@Example.test "); added.Status != "pending" || !added.NeedsNewPassword || f.role(student) != "STUDENT" {
		t.Fatalf("an existing student was promoted without a new password: %+v, %s", added, f.role(student))
	}
	if added := f.add("unverified@example.test"); added.Status != "pending" || added.NeedsNewPassword || f.role(unverified) != "STUDENT" {
		t.Fatalf("an unverified account: %+v", added)
	}
	// The direction marks came along with the paste.
	if added := f.add("\u200Fnobody@example.test\u200F"); added.Email != "nobody@example.test" || added.Status != "pending" || added.NeedsNewPassword || added.Name != nil {
		t.Fatalf("an unknown email: %+v", added)
	}
	f.audited("ADMIN_ADDED", 3)

	var field *content.FieldError
	if _, err := f.service.AddAdmin(f.ctx, f.actor, "nobody@example.test"); !errors.As(err, &field) || field.Code != CodeAlreadyListed {
		t.Fatalf("a listed email was answered %v", err)
	}
	// Three of these lowercase to an ASCII address, and one of them to a listed one (BR-A7).
	// The rest are addresses the email sender refuses.
	for _, malformed := range []string{
		"not-an-email", "f\u0130fth@example.test", "un\u212Anown@example.test", "ver\u0130fied@example.test",
		"<fifth@example.test>", "Fifth<fifth@example.test>", "fifth@example.test.", "fifth@@example.test", "a,fifth@example.test", "fifth\x00@example.test",
	} {
		if _, err := f.service.AddAdmin(f.ctx, f.actor, malformed); !errors.As(err, &field) || field.Field != "email" || field.Code != content.CodeInvalid {
			t.Fatalf("the malformed email %q was answered %v", malformed, err)
		}
	}
	if _, err := f.service.AddAdmin(f.ctx, f.actor, "fifth@example.test"); !errors.Is(err, ErrAdminLimit) {
		t.Fatalf("a fifth admin was answered %v (BR-A6)", err)
	}

	f.activate(student)
	list, err := f.service.ListAdmins(f.ctx, f.actor)
	if err != nil || len(list) != 4 || !list[0].Self || list[1].Self || list[1].Status != "active" || list[1].NeedsNewPassword || list[1].Name == nil {
		t.Fatalf("list %+v (%v)", list, err)
	}

	if err := f.service.RemoveAdmin(f.ctx, f.actor, "first@example.test"); !errors.Is(err, ErrCannotRemoveSelf) {
		t.Fatalf("removing oneself was answered %v", err)
	}
	if err := f.service.RemoveAdmin(f.ctx, f.actor, "student@example.test"); err != nil || f.role(student) != "STUDENT" {
		t.Fatalf("removing an admin: %v, role %s", err, f.role(student))
	}
	if err := f.service.RemoveAdmin(f.ctx, f.actor, "nobody@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := f.service.RemoveAdmin(f.ctx, f.actor, "nobody@example.test"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("removing nobody was answered %v", err)
	}
	f.audited("ADMIN_REMOVED", 2)

	// Whoever left the list cannot use a request that was already on its way.
	gone := content.Actor{AccountID: student}
	if _, err := f.service.AddAdmin(f.ctx, gone, "friend@example.test"); !errors.Is(err, ErrNotAdmin) {
		t.Fatalf("a removed admin added someone: %v", err)
	}
	if err := f.service.RemoveAdmin(f.ctx, gone, "first@example.test"); !errors.Is(err, ErrNotAdmin) {
		t.Fatalf("a removed admin removed someone: %v", err)
	}
}

func TestAdminLimitHoldsUnderConcurrentRequests(t *testing.T) {
	f := newFixture(t)
	const requests = 12
	errs := make([]error, requests)
	var wait sync.WaitGroup
	for i := range requests {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errs[i] = f.service.AddAdmin(f.ctx, f.actor, fmt.Sprintf("admin%d@example.test", i))
		}()
	}
	wait.Wait()
	added := 0
	for _, err := range errs {
		if err == nil {
			added++
		} else if !errors.Is(err, ErrAdminLimit) {
			t.Errorf("a refused add answered %v", err)
		}
	}
	list, err := f.service.ListAdmins(f.ctx, f.actor)
	if err != nil || added != MaxAdmins-1 || len(list) != MaxAdmins {
		t.Fatalf("%d added, %d listed (%v)", added, len(list), err)
	}
	f.audited("ADMIN_ADDED", MaxAdmins-1)
}

// Two admins remove each other at the same moment: one of them stays.
func TestTheSiteNeverLosesItsLastAdmin(t *testing.T) {
	f := newFixture(t)
	other := content.Actor{AccountID: f.account("second@example.test", "STUDENT", "ACTIVE")}
	f.add("second@example.test")
	f.activate(other.AccountID)
	var wait sync.WaitGroup
	errs := make([]error, 2)
	for i, removal := range []struct {
		actor content.Actor
		email string
	}{{f.actor, "second@example.test"}, {other, "first@example.test"}} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			errs[i] = f.service.RemoveAdmin(f.ctx, removal.actor, removal.email)
		}()
	}
	wait.Wait()
	var active int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM admin_entries e JOIN accounts a ON a.id = e.account_id
		WHERE e.status = 'active' AND a.role = 'ADMIN'`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != 1 || (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("%d active admins left, errors %v", active, errs)
	}
}

// FR-021: the settings say whether the channel of the link was found.
func TestSettingsSayWhichChannelWasFound(t *testing.T) {
	f := newFixture(t)
	want := func(when, title, problem string) {
		t.Helper()
		got, err := f.service.Get(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		gotTitle := ""
		if got.YouTubeChannel != nil {
			gotTitle = got.YouTubeChannel.Title
		}
		if gotTitle != title || deref(got.YouTubeChannelProblem) != problem {
			t.Errorf("%s: channel %q, problem %q; want %q, %q", when, gotTitle, deref(got.YouTubeChannelProblem), title, problem)
		}
	}
	link := func(link string) {
		t.Helper()
		f.exec(`UPDATE site_settings SET youtube_url = NULLIF($1, '') WHERE id = 1`, link)
	}
	link("")
	want("without a link", "", NoLink)
	link("https://www.youtube.com/c/oldname")
	want("with an old kind of link", "", LinkNotUnderstood)
	link("https://www.youtube.com/@first")
	want("before the worker looked", "", "")
	f.exec(`UPDATE youtube_live SET channel_link = 'https://www.youtube.com/@first', channel_id = 'x', channel_title = 'قناة تجريبية', uploads_playlist_id = 'y'`)
	want("after the worker looked", "قناة تجريبية", "")
	link("https://www.youtube.com/@second")
	want("with another link", "", "")
	f.exec(`UPDATE youtube_live SET channel_link = 'https://www.youtube.com/@second', channel_id = NULL, channel_title = NULL, uploads_playlist_id = NULL,
		channel_problem = 'channel_not_found'`)
	want("with a name that nobody has", "", ChannelNotFound)
}
