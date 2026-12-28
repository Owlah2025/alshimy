//go:build integration

package db

import (
	"context"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testStudent = "a0000000-0000-0000-0000-000000000002"
	testWaiting = "a0000000-0000-0000-0000-000000000003"
	testStopped = "a0000000-0000-0000-0000-000000000004"
	testExam    = "e0000000-0000-0000-0000-000000000001"
	testVersion = "f0000000-0000-0000-0000-000000000001"
	testAttempt = "d0000000-0000-0000-0000-000000000001"
	testAsked   = "b0000000-0000-0000-0000-000000000001"

	deletedName = "حساب محذوف"
)

// people are the accounts that 0007 finds: one of each state, with a password
// and a session where the state allows one.
func people() string {
	person := func(id, email, role, status, verified string) string {
		return `INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at)
			VALUES ('` + id + `', '` + email + `', '` + email + `', '` + role + `', '` + status + `', 'اسم تجريبي واحد', ` + verified + `);
			INSERT INTO password_credentials (account_id, password_hash, state) VALUES ('` + id + `', '$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g', 'ACTIVE');
			INSERT INTO sessions (account_id, admitted_epoch, authenticated_at, last_activity_at, idle_expires_at, absolute_expires_at)
			VALUES ('` + id + `', 1, now(), now(), now() + interval '1 hour', now() + interval '1 day');`
	}
	return person(testStudent, "student@example.com", "STUDENT", "ACTIVE", "now()") +
		person(testWaiting, "waiting@example.com", "STUDENT", "PENDING_VERIFICATION", "NULL") +
		person(testStopped, "stopped@example.com", "STUDENT", "SUSPENDED", "now()")
}

// peopleNow is every account but the waiting one, with what belongs to it and
// without the columns that 0007 adds.
func peopleNow(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var text string
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT string_agg((to_jsonb(a) - ARRAY['name_locked_at', 'telegram_chat_id', 'telegram_linked_at', 'telegram_dropped_at', 'telegram_link_hash', 'telegram_link_expires_at'])::text, E'\n' ORDER BY id) FROM accounts a WHERE id <> $1)
		    || (SELECT string_agg(to_jsonb(c)::text, E'\n' ORDER BY account_id) FROM password_credentials c WHERE account_id <> $1)
		    || (SELECT string_agg(to_jsonb(s)::text, E'\n' ORDER BY account_id) FROM sessions s WHERE account_id <> $1)`, testWaiting).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

// identityRules is what 0007 changes at tables that were there before.
func identityRules(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var text string
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT string_agg(conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid), E'\n' ORDER BY conrelid::regclass::text, conname)
		          FROM pg_constraint WHERE conrelid IN ('accounts'::regclass, 'identity_security_events'::regclass, 'outbox_protected_payloads'::regclass))
		    || (SELECT string_agg(pg_get_triggerdef(oid), E'\n' ORDER BY tgname) FROM pg_trigger
		         WHERE tgrelid IN ('accounts'::regclass, 'identity_security_events'::regclass, 'outbox_protected_payloads'::regclass) AND NOT tgisinternal)
		    || (SELECT string_agg(proname || ' ' || md5(prosrc), E'\n' ORDER BY proname) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		         WHERE n.nspname = 'public' AND p.prokind = 'f' AND p.prolang = (SELECT oid FROM pg_language WHERE lanname = 'plpgsql'))
		    || (SELECT string_agg(indexdef, E'\n' ORDER BY indexname) FROM pg_indexes WHERE schemaname = 'public' AND tablename = 'accounts')
		    || (SELECT string_agg(enumlabel, ',' ORDER BY enumsortorder) FROM pg_enum WHERE enumtypid = 'account_status'::regtype)
		    || (SELECT COALESCE(column_default, 'no default') FROM information_schema.columns WHERE table_name = 'accounts' AND column_name = 'status')
		    || (SELECT string_agg(column_name || ' ' || data_type, ',' ORDER BY ordinal_position) FROM information_schema.columns WHERE table_name = 'accounts')`).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

// TestAccountsMigration moves a database with accounts through 0007, back, and up
// again: only an account that never proved its address changes.
func TestAccountsMigration(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Migrate(QuestionsSchemaVersion); err != nil {
		t.Fatalf("up to 0006: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	ownVideoContent(t, ctx, pool)

	// Without a waiting account the way back is open.
	rules := identityRules(t, ctx, pool)
	if err := m.Migrate(AccountsExamsSchemaVersion); err != nil {
		t.Fatalf("up: %v", err)
	}
	if err := m.Up(); err == nil || err.Error() != "no change" {
		t.Errorf("up twice = %v, want no change", err)
	}
	if err := m.Migrate(QuestionsSchemaVersion); err != nil {
		t.Fatalf("down to 0006: %v", err)
	}
	if got := identityRules(t, ctx, openPool(t)); got != rules {
		t.Errorf("the rules after going back:\n%s\nwant\n%s", got, rules)
	}

	if _, err := pool.Exec(ctx, people()); err != nil {
		t.Fatalf("the accounts of before: %v", err)
	}
	before := peopleNow(t, ctx, pool)
	if err := m.Migrate(AccountsExamsSchemaVersion); err != nil {
		t.Fatalf("up with accounts: %v", err)
	}
	pool = openPool(t)
	if got := peopleNow(t, ctx, pool); got != before {
		t.Errorf("up changed an account that had proved its address:\n%s\nwant\n%s", got, before)
	}
	var waiting string
	if err := pool.QueryRow(ctx, `
		SELECT concat_ws('|', normalized_email, email, display_name, status, email_verified_at,
		       (SELECT count(*) FROM password_credentials WHERE account_id = a.id), (SELECT count(*) FROM sessions WHERE account_id = a.id))
		  FROM accounts a WHERE id = $1`, testWaiting).Scan(&waiting); err != nil {
		t.Fatal(err)
	}
	empty := "deleted-" + testWaiting + "@account.invalid"
	if want := empty + "|" + empty + "|" + deletedName + "|DELETED|0|0"; waiting != want {
		t.Errorf("the account that waited = %s\nwant %s", waiting, want)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('waiting@example.com', 'waiting@example.com', 'STUDENT', 'ACTIVE', 'اسم تجريبي آخر', now())`); err != nil {
		t.Errorf("the address of the account that waited is not free: %v", err)
	}
	assertStatementFails(t, pool, ctx, `INSERT INTO accounts (normalized_email, email, role, display_name)
		VALUES ('nostate@example.com', 'nostate@example.com', 'STUDENT', 'اسم تجريبي آخر')`)
}

// TestAccountsMigrationRefuses: going back loses no exam, no attempt, no place and
// brings no deleted account to life.
func TestAccountsMigrationRefuses(t *testing.T) {
	pool, ctx := examsDatabase(t)
	migration, err := os.ReadFile("migrations/0007_accounts_exams.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct{ state, want string }{
		"an exam":                    {exam(), "would lose exams"},
		"a place":                    {listening("position_sec, duration_sec", "60, 100"), "would lose what students listened to"},
		"a deleted account":          {deleteStudent(""), "would bring deleted accounts back"},
		"an event that 0006 has not": {`INSERT INTO identity_security_events (event_type, account_id, account_revision, request_id, evidence) VALUES ('TELEGRAM_LINKED', '` + testStudent + `', 1, 'test', '{}')`, "does not know"},
	} {
		t.Run(name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, test.state); err != nil {
				t.Fatalf("the state before: %v", err)
			}
			if _, err := tx.Exec(ctx, string(migration)); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func examsDatabase(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	freshDatabase(t)
	pool := openPool(t)
	if err := openMigrator(t).Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	t.Cleanup(cancel)
	ownVideoContent(t, ctx, pool)
	if _, err := pool.Exec(ctx, `
		INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('`+testStudent+`', 'student@example.com', 'student@example.com', 'STUDENT', 'ACTIVE', 'اسم تجريبي واحد', now())`); err != nil {
		t.Fatalf("a student: %v", err)
	}
	return pool, ctx
}

func with(columns, values string) (string, string) {
	if columns == "" {
		return "", ""
	}
	return ", " + columns, ", " + values
}

const someQuestions = `{"questions": [{"id": "` + testAsked + `", "kind": "true_false", "text": "سؤال تجريبي 1", "right": "true", "explanation": null}]}`

// exam stores one with a version that is published.
func exam() string {
	return `INSERT INTO exams (id, series_id, draft, created_by, updated_by) VALUES ('` + testExam + `', '` + testSeries + `', '` + someQuestions + `', '` + testAccount + `', '` + testAccount + `');
		INSERT INTO exam_versions (id, exam_id, number, series_title, content, questions, essays, points, essay_points, created_by)
		VALUES ('` + testVersion + `', '` + testExam + `', 1, 'سلسلة تجريبية', '` + someQuestions + `', 1, 0, 1, 0, '` + testAccount + `');
		UPDATE exams SET draft = NULL, duration_min = 30, max_attempts = 2, published_version_id = '` + testVersion + `', published_at = now(), published_by = '` + testAccount + `'; `
}

func setExam(set string) string { return `UPDATE exams SET ` + set + `; ` }

func setVersion(set string) string { return `UPDATE exam_versions SET ` + set + `; ` }

func attempt(columns, values string) string {
	columns, values = with(columns, values)
	return `INSERT INTO exam_attempts (id, exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order` + columns + `)
		VALUES ('` + testAttempt + `', '` + testExam + `', '` + testVersion + `', '` + testStudent + `', now(), now() + interval '30 minutes', 60, '[]'` + values + `); `
}

func anotherAttempt(columns, values string) string {
	return strings.Replace(attempt(columns, values), "'"+testAttempt+"'", "gen_random_uuid()", 1)
}

func setAttempt(set string) string { return `UPDATE exam_attempts SET ` + set + `; ` }

// but is a list of values with one of them changed.
func but(set, column, value string) string {
	return regexp.MustCompile(column+` = [^,]+`).ReplaceAllLiteralString(set, column+" = "+value)
}

func attemptAnswer(columns, values string) string {
	columns, values = with(columns, values)
	return `INSERT INTO attempt_answers (attempt_id, question_id` + columns + `) VALUES ('` + testAttempt + `', '` + testAsked + `'` + values + `); `
}

func notice(columns, values string) string {
	columns, values = with(columns, values)
	return `INSERT INTO exam_notices (attempt_id, release` + columns + `) VALUES ('` + testAttempt + `', 1` + values + `); `
}

func listening(columns, values string) string {
	columns, values = with(columns, values)
	return `INSERT INTO listening_progress (account_id, item_id` + columns + `) VALUES ('` + testStudent + `', '` + testLesson + `'` + values + `); `
}

func form(columns, values string) string {
	columns, values = with(columns, values)
	return `INSERT INTO email_codes (address_key, code_digest, sent_at, expires_at` + columns + `)
		VALUES (sha256('address'), sha256('code'), now(), now() + interval '10 minutes'` + values + `); `
}

func openSignUp() string {
	return form("purpose, normalized_email, email, full_name, password_hash", "'signup', 'new@example.com', 'New@example.com', 'اسم تجريبي جديد', '$argon2id$'")
}

func openReset() string { return form("purpose, account_id", "'reset', '"+testStudent+"'") }

func setForm(set string) string { return `UPDATE email_codes SET ` + set + `; ` }

func setStudent(set string) string {
	return `UPDATE accounts SET ` + set + ` WHERE id = '` + testStudent + `'; `
}

// deleteStudent empties the student's account as identity/deletion.go does, but
// for what is set instead.
func deleteStudent(instead string) string {
	return setStudent(`status = 'DELETED', normalized_email = 'deleted-' || id || '@account.invalid', email = 'deleted-' || id || '@account.invalid',
		display_name = '`+deletedName+`', email_verified_at = NULL, name_locked_at = NULL, telegram_chat_id = NULL, telegram_linked_at = NULL,
		telegram_dropped_at = NULL, telegram_link_hash = NULL, telegram_link_expires_at = NULL`) + instead
}

// TestAccountsExamsSchemaRules holds every rule of data-model.md: what fits is
// taken and what does not is refused.
func TestAccountsExamsSchemaRules(t *testing.T) {
	pool, ctx := examsDatabase(t)
	run := func(statement string) error {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, statement)
		return err
	}
	taken := func(name, statement string) {
		t.Run("takes "+name, func(t *testing.T) {
			if err := run(statement); err != nil {
				t.Errorf("refused: %v", err)
			}
		})
	}
	refused := func(name, statement, why string) {
		t.Run("refuses "+name, func(t *testing.T) {
			if err := run(statement); err == nil || !strings.Contains(err.Error(), why) {
				t.Errorf("error = %v, want %s", err, why)
			}
		})
	}
	gone := func(what, from string) string {
		return `DO $$ BEGIN IF (SELECT count(*) FROM ` + from + `) <> 0 THEN RAISE EXCEPTION '` + what + ` is left'; END IF; END $$; `
	}

	// Accounts.
	taken("a connected chat and a lock", setStudent(`telegram_chat_id = 5, telegram_linked_at = now(), name_locked_at = now()`))
	taken("a link that waits for Start", setStudent(`telegram_link_hash = sha256('token'), telegram_link_expires_at = now()`))
	taken("one chat for two accounts", setStudent(`telegram_chat_id = 5, telegram_linked_at = now()`)+`UPDATE accounts SET telegram_chat_id = 5, telegram_linked_at = now()`)
	taken("an empty deleted account", deleteStudent(""))
	refused("a chat without its time", setStudent(`telegram_chat_id = 5`), "accounts_telegram_linked_whole")
	refused("a chat that Telegram refused", setStudent(`telegram_chat_id = 5, telegram_linked_at = now(), telegram_dropped_at = now()`), "accounts_telegram_dropped_without_chat")
	refused("a token instead of its hash", setStudent(`telegram_link_hash = 'abc'::bytea, telegram_link_expires_at = now()`), "accounts_telegram_link_whole")
	refused("a link without an end", setStudent(`telegram_link_hash = sha256('token')`), "accounts_telegram_link_whole")
	refused("the same link twice", `UPDATE accounts SET telegram_link_hash = sha256('token'), telegram_link_expires_at = now()`, "accounts_telegram_link_hash_key")
	for what, set := range map[string]string{
		"an address": `normalized_email = 'student@example.com', email = 'student@example.com'`,
		"a spelling": `email = 'Student@example.com'`, "a name": `display_name = 'اسم تجريبي واحد'`,
		"a lock": `name_locked_at = now()`, "a chat": `telegram_chat_id = 5, telegram_linked_at = now()`,
		"a refused chat": `telegram_dropped_at = now()`, "a link": `telegram_link_hash = sha256('token'), telegram_link_expires_at = now()`,
	} {
		refused("a deleted account with "+what, deleteStudent(setStudent(set)), "accounts_deleted_is_empty")
	}
	refused("a deleted account that is verified", deleteStudent(setStudent(`email_verified_at = now()`)), "accounts_")

	// Codes.
	taken("an open form of sign-up", openSignUp())
	taken("an open form for a new password", openReset())
	taken("both kinds of decoys", form("purpose, decoy", "'signup', true")+form("purpose, decoy", "'reset', true"))
	taken("a used form without its texts", openSignUp()+setForm(`used_at = now(), normalized_email = NULL, email = NULL, full_name = NULL, password_hash = NULL`))
	taken("a used form of a new password", openReset()+setForm(`used_at = now(), account_id = NULL`))
	taken("several forms of one address", openSignUp()+openSignUp())
	taken("the sixth code", openSignUp()+setForm(`sends = 6, tries = 5`))
	refused("a seventh code", openSignUp()+setForm(`sends = 7`), "email_codes_sends_range")
	refused("a sixth try", openSignUp()+setForm(`tries = 6`), "email_codes_tries_range")
	refused("another purpose", form("purpose, decoy", "'verify', true"), "email_codes_purpose_known")
	refused("an address in words where its hash belongs", openSignUp()+setForm(`address_key = 'new@example.com'::bytea`), "email_codes_hashes_whole")
	refused("a code in digits", openSignUp()+setForm(`code_digest = '123456'::bytea`), "email_codes_hashes_whole")
	refused("a code without an end", openSignUp()+setForm(`expires_at = sent_at`), "email_codes_expires_after_sent")
	refused("a decoy with an address", form("purpose, decoy, normalized_email, email, full_name, password_hash", "'signup', true, 'a@example.com', 'a@example.com', 'اسم تجريبي جديد', 'x'"), "email_codes_open_sign_up_whole")
	refused("a decoy with an account", form("purpose, decoy, account_id", "'reset', true, '"+testStudent+"'"), "email_codes_open_reset_whole")
	refused("a used form with its texts", openSignUp()+setForm(`used_at = now()`), "email_codes_open_sign_up_whole")
	refused("half a form", openSignUp()+setForm(`full_name = NULL`), "email_codes_open_sign_up_whole")
	refused("a sign-up without its texts", form("purpose", "'signup'"), "email_codes_open_sign_up_whole")
	refused("a new password for nobody", form("purpose", "'reset'"), "email_codes_open_reset_whole")
	refused("a used decoy", form("purpose, decoy, used_at", "'signup', true, now()"), "email_codes_decoy_never_used")

	asked := func(purpose, address, network string) string {
		return `INSERT INTO email_code_requests (purpose, address_key, network_key) VALUES ('` + purpose + `', ` + address + `, ` + network + `); `
	}
	taken("a line for each code", asked("signup", "sha256('a')", "sha256('n')")+asked("signup", "sha256('a')", "sha256('n')")+asked("reset", "sha256('a')", "sha256('n')"))
	refused("an address in a line", asked("signup", "'a@example.com'::bytea", "sha256('n')"), "email_code_requests_hashes_whole")
	refused("a network in a line", asked("signup", "sha256('a')", "'192.0.2.1'::bytea"), "email_code_requests_hashes_whole")
	refused("a line of another purpose", asked("verify", "sha256('a')", "sha256('n')"), "email_code_requests_purpose_known")

	// Listening.
	taken("a place in each and a mark", listening("position_sec, duration_sec, position_at, film_position_sec, film_duration_sec, film_position_at, heard, heard_at", "60, 100, now(), 70, 90, now(), true, now()"))
	taken("a place whose time is not known", listening("position_sec, duration_sec", "60, 100"))
	taken("listening, which goes with its lesson", listening("heard, heard_at", "true, now()")+`DELETE FROM items WHERE id = '`+testLesson+`'; `+gone("listening", "listening_progress"))
	refused("two rows for one lesson", listening("", "")+listening("", ""), "listening_progress_pkey")
	refused("a place without a length", listening("position_sec", "60"), "listening_progress_sound_whole")
	refused("a time without a place", listening("position_at", "now()"), "listening_progress_sound_whole")
	refused("a place before the beginning", listening("position_sec, duration_sec", "-1, 100"), "listening_progress_sound_whole")
	refused("a place in the film without a length", listening("film_position_sec", "60"), "listening_progress_film_whole")
	refused("a time of the film without a place", listening("film_position_at", "now()"), "listening_progress_film_whole")
	refused("a mark without its time", listening("heard", "true"), "listening_progress_heard_has_time")

	// Exams.
	taken("a published exam", exam())
	taken("a new exam", `INSERT INTO exams (series_id, draft, created_by, updated_by) VALUES ('`+testSeries+`', '{"questions": []}', '`+testAccount+`', '`+testAccount+`')`)
	taken("a closed one that keeps its version", exam()+setExam(`published_at = NULL, published_by = NULL`))
	taken("an exam without its series", exam()+setExam(`series_id = NULL`))
	taken("purging the series and keeping the exam", `INSERT INTO series (id, title, slug, category_id) VALUES ('5e000000-0000-0000-0000-000000000009', 'سلسلة', 'سلسلة-أخرى', '`+testCategory+`'); `+
		exam()+setExam(`series_id = '5e000000-0000-0000-0000-000000000009'`)+`DELETE FROM series WHERE id = '5e000000-0000-0000-0000-000000000009';
		DO $$ BEGIN IF (SELECT count(*) FROM exams WHERE series_id IS NULL) <> 1 THEN RAISE EXCEPTION 'the exam is gone'; END IF; END $$`)
	taken("deleting an exam with its versions", exam()+`DELETE FROM exams; `+gone("a version", "exam_versions"))
	refused("two exams of one series", exam()+`INSERT INTO exams (series_id, draft, created_by, updated_by) VALUES ('`+testSeries+`', '{}', '`+testAccount+`', '`+testAccount+`')`, "exams_series_id_key")
	for set, why := range map[string]string{
		`duration_min = 0`: "exams_duration_range", `duration_min = 181`: "exams_duration_range",
		`max_attempts = 0`: "exams_max_attempts_range", `max_attempts = 21`: "exams_max_attempts_range",
		`pass_pct = 0`: "exams_pass_pct_range", `pass_pct = 101`: "exams_pass_pct_range",
		`reveal = 'never'`: "exams_reveal_known", `draft = '[]'`: "exams_draft_is_an_object", `version = 0`: "exams_version_positive",
		`duration_min = NULL`: "exams_published_whole", `max_attempts = NULL`: "exams_published_whole",
		`published_by = NULL`: "exams_published_whole", `published_version_id = NULL, draft = '{}'`: "exams_published_whole",
		`published_version_id = NULL, published_at = NULL, published_by = NULL`: "exams_have_questions",
	} {
		refused("an exam with "+set, exam()+setExam(set), why)
	}
	taken("the edges of the settings", exam()+setExam(`duration_min = 1, max_attempts = 1, pass_pct = 1`)+setExam(`duration_min = 180, max_attempts = 20, pass_pct = 100, reveal = 'each', shuffle = false`))
	refused("a version of another exam", exam()+`INSERT INTO exams (id, draft, created_by, updated_by) VALUES ('e0000000-0000-0000-0000-000000000002', '{}', '`+testAccount+`', '`+testAccount+`');
		UPDATE exams SET published_version_id = '`+testVersion+`' WHERE id = 'e0000000-0000-0000-0000-000000000002'`, "exams_published_version_fkey")
	refused("the same number twice", exam()+`INSERT INTO exam_versions (exam_id, number, series_title, content, questions, essays, points, essay_points, created_by)
		SELECT exam_id, number, series_title, content, questions, essays, points, essay_points, created_by FROM exam_versions`, "exam_versions_exam_id_number_key")
	for set, why := range map[string]string{
		`questions = 0`: "exam_versions_counts", `questions = 101`: "exam_versions_counts", `essays = 2`: "exam_versions_counts",
		`points = 0`: "exam_versions_counts", `essay_points = 2`: "exam_versions_counts", `number = 0`: "exam_versions_counts",
		`content = '[]'`: "exam_versions_content_is_an_object",
	} {
		refused("a version with "+set, exam()+setVersion(set), why)
	}

	// Attempts.
	const (
		handedIn = `submitted_at = now(), submitted_by = 'student', auto_points = 1`
		waits    = `status = 'pending_grading', ` + handedIn
		done     = `status = 'graded', ` + handedIn + `, essay_points = 0, passed = true`
	)
	running := exam() + attempt("", "")
	taken("a running attempt", running+setAttempt(`holder = gen_random_uuid(), saved_seq = 1, saved_at = now()`))
	taken("one that waits", running+setAttempt(waits))
	taken("one without essays", running+setAttempt(done))
	taken("one that was graded by an admin", running+setAttempt(done+`, graded_by = '`+testAccount+`', graded_at = now(), release = 1`))
	taken("one that was taken back", running+setAttempt(waits+`, reopened_at = now(), release = 1`))
	taken("a new one after a graded one", running+setAttempt(done)+anotherAttempt("", ""))
	refused("a second one that runs", running+anotherAttempt("", ""), "exam_attempts_one_open")
	refused("a new one while one waits", running+setAttempt(waits)+anotherAttempt("", ""), "exam_attempts_one_open")
	for set, why := range map[string]string{
		`status = 'open'`:                             "exam_attempts_state_whole",
		`submitted_at = now()`:                        "exam_attempts_state_whole",
		`auto_points = 1`:                             "exam_attempts_state_whole",
		`passed = true`:                               "exam_attempts_state_whole",
		`essay_points = 1`:                            "exam_attempts_state_whole",
		`status = 'pending_grading'`:                  "exam_attempts_state_whole",
		waits + `, passed = true`:                     "exam_attempts_state_whole",
		but(waits, "auto_points", "NULL"):             "exam_attempts_state_whole",
		but(waits, "submitted_by", "NULL"):            "exam_attempts_state_whole",
		but(done, "passed", "NULL"):                   "exam_attempts_state_whole",
		but(done, "essay_points", "NULL"):             "exam_attempts_state_whole",
		done + `, reopened_at = now()`:                "exam_attempts_reopened_waits",
		`reopened_at = now()`:                         "exam_attempts_reopened_waits",
		but(waits, "submitted_by", "'worker'"):        "exam_attempts_submitted_by_known",
		waits + `, graded_by = '` + testAccount + `'`: "exam_attempts_graded_whole",
		done + `, graded_by = '` + testAccount + `'`:  "exam_attempts_graded_whole",
		done + `, graded_at = now()`:                  "exam_attempts_graded_whole",
		`deadline_at = started_at`:                    "exam_attempts_ends_after_start",
		`pass_pct = 0`:                                "exam_attempts_pass_pct_range",
		`question_order = '{}'`:                       "exam_attempts_order_is_a_list",
		`saved_seq = -1`:                              "exam_attempts_saved_whole",
		`saved_at = now()`:                            "exam_attempts_saved_whole",
		but(waits, "auto_points", "-1"):               "exam_attempts_points_positive",
		`version = 0`:                                 "exam_attempts_version_positive",
	} {
		refused("an attempt with "+set, running+setAttempt(set), why)
	}
	refused("grading an attempt of one's own", running+setAttempt(done+`, graded_by = account_id, graded_at = now()`), "exam_attempts_not_graded_by_owner")
	refused("a version of another exam in an attempt", exam()+`INSERT INTO exams (id, draft, created_by, updated_by) VALUES ('e0000000-0000-0000-0000-000000000002', '{}', '`+testAccount+`', '`+testAccount+`'); `+
		strings.Replace(attempt("", ""), testExam, "e0000000-0000-0000-0000-000000000002", 1), "exam_attempts_version_fkey")
	refused("deleting an exam that somebody took", running+`DELETE FROM exams`, "exam_attempts")

	// Answers and messages.
	taken("a choice", running+attemptAnswer("choice", "'true'"))
	taken("an essay with points", running+attemptAnswer("essay, points, comment", "repeat('ا', 5000), 5, repeat('ا', 1000)"))
	taken("an essay that was left empty", running+attemptAnswer("points", "0"))
	taken("deleting an attempt with everything in it", running+attemptAnswer("choice", "'true'")+notice("", "")+`DELETE FROM exam_attempts; `+gone("an answer", "attempt_answers")+gone("a message", "exam_notices"))
	refused("two answers to one question", running+attemptAnswer("choice", "'true'")+attemptAnswer("choice", "'false'"), "attempt_answers_pkey")
	refused("a choice and an essay", running+attemptAnswer("choice, essay", "'true', 'نص'"), "attempt_answers_one_kind")
	refused("an essay of 5001 characters", running+attemptAnswer("essay", "repeat('ا', 5001)"), "attempt_answers_lengths")
	refused("a comment of 1001 characters", running+attemptAnswer("points, comment", "1, repeat('ا', 1001)"), "attempt_answers_lengths")
	refused("a long choice", running+attemptAnswer("choice", "repeat('a', 37)"), "attempt_answers_lengths")
	refused("points below nothing", running+attemptAnswer("points", "-1"), "attempt_answers_points_range")

	taken("a message that waits", running+notice("", ""))
	taken("one that runs", running+notice("status, claim, claimed_until, begun_at", "'sending', gen_random_uuid(), now(), now()"))
	taken("one that arrived", running+notice("status, sent_at", "'sent', now()"))
	taken("one that nobody knows of", running+notice("status, reason", "'unclear', 'unclear'"))
	refused("two messages for one release", running+notice("", "")+notice("", ""), "exam_notices_pkey")
	refused("another state of a message", running+notice("status", "'lost'"), "exam_notices_status_known")
	refused("one that runs for nobody", running+notice("status", "'sending'"), "exam_notices_claimed_while_sending")
	refused("a failure without a reason", running+notice("status", "'failed'"), "exam_notices_failed_has_reason")
	refused("a reason that is a text of a service", running+notice("status, reason", "'failed', 'Forbidden: bot was blocked by the user'"), "exam_notices_reason_known")
	refused("a sent one without its time", running+notice("status", "'sent'"), "exam_notices_sent_has_time")
	refused("a fifth try", running+notice("tries", "5"), "exam_notices_tries_range")

	// What was there before.
	event := `INSERT INTO outbox_events (id, event_type, schema_version, source_module, aggregate_type, aggregate_id, aggregate_revision, correlation_id, safe_payload)
		VALUES ('` + testAsked + `', 'identity.password_reset_code_requested', 1, 'IDENTITY_AND_ACCESS', 'EMAIL_CODE', '` + testAsked + `', 1, 'test', '{}'); `
	address := func(age string) string {
		return event + `INSERT INTO outbox_protected_payloads (event_id, key_version, nonce, ciphertext, created_at)
			VALUES ('` + testAsked + `', 'v1', '123456789012', '1234567890123456', now() - interval '` + age + `'); `
	}
	taken("deleting an encrypted address of 8 days", address("8 days")+`DELETE FROM outbox_protected_payloads; `+gone("the address", "outbox_protected_payloads"))
	refused("deleting one of 6 days", address("6 days")+`DELETE FROM outbox_protected_payloads`, "outbox_protected_payloads is append-only (attempted DELETE)")
	refused("changing one of 8 days", address("8 days")+`UPDATE outbox_protected_payloads SET created_at = now()`, "outbox_protected_payloads is append-only (attempted UPDATE)")
	refused("deleting an event of the outbox", event+`DELETE FROM outbox_events`, "outbox_events is append-only")
	for _, kind := range []string{"ACCOUNT_DELETED", "PASSWORD_RESET_CODE_EXHAUSTED", "STUDENT_NAME_CHANGED", "TELEGRAM_LINKED", "TELEGRAM_UNLINKED", "PASSWORD_RESET_COMPLETED"} {
		taken("the event "+kind, `INSERT INTO identity_security_events (event_type, account_id, account_revision, request_id, evidence) VALUES ('`+kind+`', '`+testStudent+`', 1, 'test', '{}')`)
	}
	refused("an event that nobody named", `INSERT INTO identity_security_events (event_type, account_id, account_revision, request_id, evidence) VALUES ('ACCOUNT_LOST', '`+testStudent+`', 1, 'test', '{}')`, "identity_security_events_type")
	for _, module := range []string{"EXAMS", "STUDENTS"} {
		taken("an audit entry of "+module, `INSERT INTO audit_events (actor_role, actor_descriptor, action, module, target_type, target_id, reason) VALUES ('SYSTEM', 'test', 'TESTED', '`+module+`', 'TEST', 'x', 'test')`)
	}
}

// TestOneOpenAttemptForEachStudent: 20 starts at once make one row (BR-E12).
func TestOneOpenAttemptForEachStudent(t *testing.T) {
	pool, ctx := examsDatabase(t)
	if _, err := pool.Exec(ctx, exam()); err != nil {
		t.Fatal(err)
	}
	var all sync.WaitGroup
	refusals := make(chan error, 20)
	for range 20 {
		all.Add(1)
		go func() {
			defer all.Done()
			_, err := pool.Exec(ctx, anotherAttempt("", ""))
			refusals <- err
		}()
	}
	all.Wait()
	close(refusals)
	made := 0
	for err := range refusals {
		if err == nil {
			made++
		} else if !strings.Contains(err.Error(), "exam_attempts_one_open") {
			t.Errorf("refused for another reason: %v", err)
		}
	}
	if made != 1 {
		t.Errorf("%d attempts, want 1", made)
	}
}

// TestPublicExams holds the view: numbers of published exams of public series,
// and nothing that a student may not see (FR-032).
func TestPublicExams(t *testing.T) {
	pool, ctx := examsDatabase(t)
	const columns = "series_id uuid,question_count smallint,essay_count smallint,points smallint,duration_min smallint,max_attempts smallint," +
		"pass_pct smallint,open boolean,published_at timestamp with time zone"
	if got := columnsOf(t, ctx, pool, "public_exams"); got != columns {
		t.Fatalf("columns of public_exams = %s\nwant exactly %s", got, columns)
	}
	finished := `UPDATE series SET status = 'completed'; `
	for name, test := range map[string]struct{ state, want string }{
		"of a finished series":     {exam() + finished, testSeries + "|1|0|1|30|2|60|t"},
		"of a series that goes on": {exam(), testSeries + "|1|0|1|30|2|60|f"},
		"with a draft beside it":   {exam() + finished + setExam(`draft = '{}'`), testSeries + "|1|0|1|30|2|60|t"},
		"closed":                   {exam() + finished + setExam(`published_at = NULL, published_by = NULL`), ""},
		"of a hidden series":       {exam() + finished + `UPDATE series SET state = 'hidden', hidden_reason = 'manual'`, ""},
		"of a series in the trash": {exam() + finished + `UPDATE series SET deleted_at = now(), deleted_by = '` + testAccount + `'`, ""},
		"without its series":       {exam() + setExam(`series_id = NULL`), ""},
		"that was never published": {`INSERT INTO exams (series_id, draft, created_by, updated_by) VALUES ('` + testSeries + `', '{}', '` + testAccount + `', '` + testAccount + `')`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, test.state); err != nil {
				t.Fatalf("the state: %v", err)
			}
			var got string
			if err := tx.QueryRow(ctx, `SELECT COALESCE(string_agg(concat_ws('|', series_id, question_count, essay_count, points, duration_min, max_attempts, pass_pct, open), E'\n'), '') FROM public_exams`).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Errorf("public = %q, want %q", got, test.want)
			}
		})
	}
}
