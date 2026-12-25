//go:build integration

package db

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testQuestion  = "9e000000-0000-0000-0000-000000000001"
	testRecording = "70000000-0000-0000-0000-000000000001"
	testMP3       = "60000000-0000-0000-0000-000000000001"
	testCopy      = "answers/0123456789abcdef0123456789abcdef/answer.mp3"
	voiceFolder   = "voice/" + testRecording + "/0123456789abcdef01234567/"
)

// question stores one with these columns beside those that every one has.
func question(columns, values string) string {
	if columns != "" {
		columns, values = ", "+columns, ", "+values
	}
	return `INSERT INTO questions (id, request_id, code, track_hash, email, body, channel` + columns + `)
		VALUES ('` + testQuestion + `', gen_random_uuid(), 'Q-7K3M9', sha256('track'), 'asker@example.com', 'سؤال تجريبي عن شيء ما', 'email'` + values + `); `
}

func answer(columns, values string) string {
	if columns != "" {
		columns, values = ", "+columns, ", "+values
	}
	return `INSERT INTO answers (question_id, drafted_by` + columns + `) VALUES ('` + testQuestion + `', '` + testAccount + `'` + values + `); `
}

func setQuestion(set string) string {
	return `UPDATE questions SET ` + set + ` WHERE id = '` + testQuestion + `'; `
}

func setAnswer(set string) string {
	return `UPDATE answers SET ` + set + ` WHERE question_id = '` + testQuestion + `'; `
}

// checkedFile stores an upload whose bytes were checked, in the state VALIDATED.
func checkedFile(id, kind, visibility, contentType string, size string) string {
	return `
		INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ('` + id + `', '` + kind + `', '` + testAccount + `', '` + visibility + `');
		INSERT INTO media_asset_versions (id, logical_asset_id, kind, storage_object_key, storage_object_version, content_type, size_bytes)
		VALUES ('` + id + `', '` + id + `', '` + kind + `', 'source/` + id + `', 'v1', '` + contentType + `', ` + size + `);
		INSERT INTO upload_intents (asset_version_id, expected_object_key, expected_content_type, expected_size_bytes, max_size_bytes, expires_at)
		VALUES ('` + id + `', 'source/` + id + `', '` + contentType + `', ` + size + `, 50000000, now() + interval '1 day');
		INSERT INTO validation_attempts (id, asset_version_id, attempt_number, work_id, storage_object_version, outcome, validator_identity,
			profile, declared_content_type, verified_size_bytes, max_size_bytes, sha256_hex)
		VALUES ('` + id + `', '` + id + `', 1, 'work-` + id + `', 'v1', 'PASSED', 'test', 'TRUSTED-ADMIN-UPLOAD-V1', '` + contentType + `', ` + size + `, 50000000, repeat('a', 64));
		UPDATE media_asset_versions SET state = 'QUARANTINED', sha256_hex = repeat('a', 64) WHERE id = '` + id + `';
		UPDATE media_asset_versions SET state = 'VALIDATED', successful_validation_attempt_id = '` + id + `' WHERE id = '` + id + `';
	`
}

func recording() string {
	return checkedFile(testRecording, "VOICE", "PRIVATE", "audio/webm", "1000")
}

func recordingReady(columns string) string {
	return `UPDATE media_asset_versions SET state = 'READY'` + columns + ` WHERE id = '` + testRecording + `'; `
}

const recordingFiles = `, voice_folder = '` + voiceFolder + `', duration_sec = 185`

// everyRule is what 0006 changes at tables that were there before: their rules
// and indexes, the function, and the words of the two types.
func everyRule(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var more string
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT string_agg(conname || ' ' || pg_get_constraintdef(oid), E'\n' ORDER BY conname) FROM pg_constraint WHERE conrelid = 'public.site_settings'::regclass)
		    || (SELECT string_agg(indexdef, E'\n' ORDER BY indexname) FROM pg_indexes WHERE schemaname = 'public' AND tablename IN ('media_asset_versions', 'site_settings', 'categories', 'items'))
		    || (SELECT string_agg(enumlabel, ',' ORDER BY enumsortorder) FROM pg_enum WHERE enumtypid = 'media_asset_kind'::regtype)
	`).Scan(&more); err != nil {
		t.Fatal(err)
	}
	return constraintsAndFunction(t, ctx, pool) + more
}

// everyRow is every row that was there before, without the columns that 0006
// adds.
func everyRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var text string
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT string_agg((to_jsonb(v) - 'voice_folder')::text, E'\n' ORDER BY id) FROM media_asset_versions v)
		    || (SELECT string_agg(to_jsonb(a)::text, E'\n' ORDER BY id) FROM media_assets a)
		    || (SELECT string_agg(to_jsonb(i)::text, E'\n' ORDER BY id) FROM items i)
		    || (SELECT string_agg((to_jsonb(s) - ARRAY['question_intake_open', 'question_closed_message', 'question_daily_limit', 'question_intro', 'answers_by_telegram'])::text, E'\n') FROM site_settings s)
	`).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

// TestQuestionsMigration moves a database with content through 0006, back, and
// up again.
func TestQuestionsMigration(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Migrate(OwnVideoSchemaVersion); err != nil {
		t.Fatalf("up to 0005: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	ownVideoContent(t, ctx, pool)
	if _, err := pool.Exec(ctx, checkedFile(testMP3, "AUDIO", "PUBLIC", "audio/mpeg", "1000")); err != nil {
		t.Fatalf("an MP3 that is being checked: %v", err)
	}
	rules, rows := everyRule(t, ctx, pool), everyRow(t, ctx, pool)
	tables := map[string]string{}
	for _, table := range []string{"media_assets", "media_asset_versions", "site_settings", "items", "categories"} {
		tables[table] = columnsOf(t, ctx, pool, table)
	}

	up := func(when string) {
		t.Helper()
		if err := m.Migrate(QuestionsSchemaVersion); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if got := everyRow(t, ctx, pool); got != rows {
			t.Errorf("%s changed a row:\n%s\nwant\n%s", when, got, rows)
		}
		var closed string
		if err := pool.QueryRow(ctx, `SELECT concat_ws('|', question_intake_open, question_closed_message, question_daily_limit, question_intro, answers_by_telegram) FROM site_settings`).Scan(&closed); err != nil {
			t.Fatal(err)
		}
		if want := "f||2||t"; closed != want {
			t.Errorf("%s: settings = %s, want %s: closed, two a day, and nothing in the sheikh's name", when, closed, want)
		}
	}
	up("up")

	// The trap of the renamed value: a connection that used the function before
	// has its old plan and would not notice, so this one is new.
	later := openPool(t)
	tx, err := later.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE media_asset_versions SET state = 'READY', duration_sec = 60,
		public_key = 'media/`+testMP3+`/`+testMP3+`.mp3' WHERE id = '`+testMP3+`'`); err != nil {
		t.Errorf("an MP3 of before the migration on a new connection: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	if err := m.Migrate(QuestionsSchemaVersion); err == nil || err.Error() != "no change" {
		t.Errorf("up twice = %v, want no change", err)
	}
	if err := m.Migrate(OwnVideoSchemaVersion); err != nil {
		t.Fatalf("down to 0005: %v", err)
	}
	if got := everyRule(t, ctx, pool); got != rules {
		t.Errorf("the rules after going back:\n%s\nwant\n%s", got, rules)
	}
	for table, want := range tables {
		if got := columnsOf(t, ctx, pool, table); got != want {
			t.Errorf("%s after going back = %s\nwant %s", table, got, want)
		}
	}
	if got := everyRow(t, ctx, pool); got != rows {
		t.Errorf("going back changed a row:\n%s\nwant\n%s", got, rows)
	}
	up("up again")
}

// TestQuestionsMigrationRefuses: nothing is given another meaning, and nothing
// that people sent is lost by going back.
func TestQuestionsMigrationRefuses(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Migrate(OwnVideoSchemaVersion); err != nil {
		t.Fatalf("up to 0005: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	ownVideoContent(t, ctx, pool)
	refuses := func(name, file, state, want string) {
		t.Run(name, func(t *testing.T) {
			migration, err := os.ReadFile("migrations/" + file)
			if err != nil {
				t.Fatal(err)
			}
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, state); err != nil {
				t.Fatalf("the state before: %v", err)
			}
			if _, err := tx.Exec(ctx, string(migration)); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("error = %v, want %q", err, want)
			}
		})
	}
	refuses("up with a picture of the reused code", "0006_questions.up.sql",
		`INSERT INTO media_assets (kind, owner_account_id, visibility) VALUES ('THUMBNAIL', '`+testAccount+`', 'PRIVATE')`, "there is a file of that kind")

	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	const down = "0006_questions.down.sql"
	refuses("down with a question", down, question("", ""), "would lose the questions that people sent")
	refuses("down with a recording", down, recording(), "would forget where recorded answers are stored")
	refuses("down with a public copy", down, `INSERT INTO public_voice_copies (key) VALUES ('`+testCopy+`')`, "would forget recordings in the public storage")

	// The audit log keeps its word, also when somebody used it.
	if err := m.Migrate(OwnVideoSchemaVersion); err != nil {
		t.Fatalf("down: %v", err)
	}
	if err := m.Up(); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// TestQuestionsSchemaRules holds every rule of data-model.md: what fits is
// taken and what does not is refused.
func TestQuestionsSchemaRules(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	ownVideoContent(t, ctx, pool)

	// Each statement runs in a transaction of its own that is rolled back, so
	// none depends on another.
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
	const (
		answered  = `status = 'answered', finished_at = now()`
		closed    = `status = 'closed', finished_at = now(), close_reason = 'unclear'`
		wording   = `, public_title = 'عنوان السؤال', public_number = 1`
		published = answered + wording + `, published_at = now(), published_by = '` + testAccount + `'`
		telegram  = `channel = 'telegram', start_hash = sha256('start')`
		linked    = telegram + `, telegram_chat_id = 5, telegram_linked_at = now()`
		forgotten = `, email = NULL, name = NULL, personal_deleted_at = now()`
	)
	asked := question("name", "'سائل'")

	taken("a question", asked)
	taken("one that is answered", asked+setQuestion(answered))
	taken("one that is closed", asked+setQuestion(closed))
	taken("one that is connected to a chat", asked+setQuestion(linked))
	taken("one without its details", asked+setQuestion(answered+forgotten))
	taken("one that is published and put first", asked+setQuestion(published+`, featured_at = now()`))
	taken("one that was taken back and keeps its number", asked+setQuestion(answered+wording))

	other := func(columns, values string) string {
		return `INSERT INTO questions (request_id, code, track_hash, email, body, channel` + columns + `) VALUES (gen_random_uuid(), 'Q-7K3M8', sha256('other'), 'b@example.com', 'سؤال تجريبي آخر هنا', 'email'` + values + `); `
	}
	taken("another question", asked+other("", ""))
	refused("the same press twice", asked+`INSERT INTO questions (request_id, code, track_hash, email, body, channel)
		SELECT request_id, 'Q-7K3M8', sha256('other'), email, body, channel FROM questions`, "questions_request_id_unique")
	refused("the same code twice", asked+`INSERT INTO questions (request_id, code, track_hash, email, body, channel)
		SELECT gen_random_uuid(), code, sha256('other'), email, body, channel FROM questions`, "questions_code_unique")
	refused("the same link twice", asked+`INSERT INTO questions (request_id, code, track_hash, email, body, channel)
		SELECT gen_random_uuid(), 'Q-7K3M8', track_hash, email, body, channel FROM questions`, "questions_track_hash_unique")
	refused("the same link of the bot twice", asked+setQuestion(telegram)+`INSERT INTO questions (request_id, code, track_hash, email, body, channel, start_hash)
		SELECT gen_random_uuid(), 'Q-7K3M8', sha256('other'), email, body, channel, start_hash FROM questions`, "questions_start_hash_unique")
	refused("the same public number twice", asked+setQuestion(answered+wording)+other(", public_number", ", 1"), "questions_public_number_unique")

	for _, code := range []string{"Q-7K3M", "Q-7K3M9A", "q-7k3m9", "7K3M9", "Q-7K3M0", "Q-7K3M1", "Q-7K3MI", "Q-7K3ML", "Q-7K3MO", "Q-7K3MU"} {
		refused("the code "+code, asked+setQuestion(`code = '`+code+`'`), "questions_code_format")
	}
	refused("a link instead of its hash", asked+setQuestion(`track_hash = 'abcdefghijklmnopqrstuvwxyzabcdefghijklmnopq'::bytea`), "questions_hashes_whole")
	refused("a cut hash of the bot's link", asked+setQuestion(`channel = 'telegram', start_hash = 'abc'::bytea`), "questions_hashes_whole")
	refused("a name of spaces", asked+setQuestion(`name = '  '`), "questions_name_length")
	refused("a name of 81 characters", asked+setQuestion(`name = repeat('ا', 81)`), "questions_name_length")
	taken("a name of 80 characters", asked+setQuestion(`name = repeat('ا', 80)`))
	refused("a question of 14 characters", asked+setQuestion(`body = repeat('ا', 14)`), "questions_body_length")
	refused("a question of 1501 characters", asked+setQuestion(`body = repeat('ا', 1501)`), "questions_body_length")
	taken("a question of 1500 characters", asked+setQuestion(`body = repeat('ا', 1500)`))
	refused("another way", asked+setQuestion(`channel = 'sms'`), "questions_channel_known")
	refused("a chat without Telegram", asked+setQuestion(`telegram_chat_id = 5, telegram_linked_at = now()`), "questions_telegram_only_when_chosen")
	refused("a link of the bot without Telegram", asked+setQuestion(`start_hash = sha256('start')`), "questions_telegram_only_when_chosen")
	refused("a chat without its time", asked+setQuestion(telegram+`, telegram_chat_id = 5`), "questions_telegram_linked_whole")

	refused("another state", asked+setQuestion(`status = 'waiting'`), "questions_status_known")
	refused("a closed one without a reason", asked+setQuestion(`status = 'closed', finished_at = now()`), "questions_closed_has_reason")
	refused("a reason without closing", asked+setQuestion(`close_reason = 'unclear'`), "questions_closed_has_reason")
	refused("another reason", asked+setQuestion(`status = 'closed', finished_at = now(), close_reason = 'rude'`), "questions_closed_has_reason")
	refused("an answered one without its time", asked+setQuestion(`status = 'answered'`), "questions_finished_has_time")
	refused("a waiting one with an end", asked+setQuestion(`finished_at = now()`), "questions_finished_has_time")

	refused("no address while the details are there", asked+setQuestion(`email = NULL`), "questions_personal_deleted_whole")
	refused("an address after the details went", asked+setQuestion(answered+`, name = NULL, personal_deleted_at = now()`), "questions_personal_deleted_whole")
	refused("a name after the details went", asked+setQuestion(answered+`, email = NULL, personal_deleted_at = now()`), "questions_personal_deleted_whole")
	refused("a chat after the details went", asked+setQuestion(answered+`, channel = 'telegram', telegram_chat_id = 5, telegram_linked_at = now()`+forgotten), "questions_personal_deleted_whole")
	refused("a link of the bot after the details went", asked+setQuestion(answered+`, `+telegram+forgotten), "questions_personal_deleted_whole")
	refused("a waiting question without its details", asked+setQuestion(`email = NULL, name = NULL, personal_deleted_at = now()`), "questions_personal_deleted_when_finished")

	refused("a title of 4 characters", asked+setQuestion(`public_title = 'عنوا'`), "questions_public_title_length")
	refused("a title of 151 characters", asked+setQuestion(`public_title = repeat('ا', 151)`), "questions_public_title_length")
	refused("a public text of 1501 characters", asked+setQuestion(`public_body = repeat('ا', 1501)`), "questions_public_body_length")
	refused("publishing what is not answered", asked+setQuestion(`published_at = now(), published_by = '`+testAccount+`'`+wording), "questions_published_whole")
	refused("publishing without a title", asked+setQuestion(answered+`, public_number = 1, published_at = now(), published_by = '`+testAccount+`'`), "questions_published_whole")
	refused("publishing without a number", asked+setQuestion(answered+`, public_title = 'عنوان السؤال', published_at = now(), published_by = '`+testAccount+`'`), "questions_published_whole")
	refused("publishing without an admin", asked+setQuestion(answered+wording+`, published_at = now()`), "questions_published_by_whole")
	refused("putting first what is not published", asked+setQuestion(answered+`, featured_at = now()`), "questions_featured_only_published")

	stored := `INSERT INTO public_voice_copies (key) VALUES ('` + testCopy + `'); `
	taken("a published recording", asked+stored+setQuestion(published+`, public_voice_key = '`+testCopy+`'`))
	refused("a public recording of what is not published", asked+stored+setQuestion(answered+`, public_voice_key = '`+testCopy+`'`), "questions_public_voice_only_published")
	refused("a public recording that nobody wrote down", asked+setQuestion(published+`, public_voice_key = '`+testCopy+`'`), "questions_public_voice_key_fkey")
	refused("forgetting a copy that a question names", asked+stored+setQuestion(published+`, public_voice_key = '`+testCopy+`'`)+`DELETE FROM public_voice_copies`, "questions_public_voice_key_fkey")
	taken("deleting the question and keeping the copy's key", asked+stored+setQuestion(published+`, public_voice_key = '`+testCopy+`'`)+`DELETE FROM questions;
		DO $$ BEGIN IF (SELECT count(*) FROM public_voice_copies) <> 1 THEN RAISE EXCEPTION 'the key is gone'; END IF; END $$`)
	refused("a copy outside its folder", `INSERT INTO public_voice_copies (key) VALUES ('media/x/answer.mp3')`, "public_voice_copies_key_format")
	refused("deleting a علم that a question uses", asked+setQuestion(`category_id = '`+testCategory+`'`)+`DELETE FROM items; DELETE FROM series; DELETE FROM categories`, "questions_category_id_fkey")

	taken("an empty draft", asked+answer("", ""))
	taken("a sent answer that was changed", asked+answer("sent_by, sent_at", "'"+testAccount+"', now()")+setAnswer(`edited_at = now(), revision = 2`))
	refused("two answers", asked+answer("", "")+answer("", ""), "answers_pkey")
	refused("an answer of 10001 characters", asked+answer("body", "repeat('ا', 10001)"), "answers_body_length")
	taken("an answer of 10000 characters", asked+answer("body", "repeat('ا', 10000)"))
	refused("a minute before the lesson", asked+answer("item_id, item_at_sec", "'"+testLesson+"', -1"), "answers_item_at_whole")
	refused("another visibility", asked+answer("visibility", "'public'"), "answers_visibility_known")
	refused("a sent answer without its admin", asked+answer("sent_at", "now()"), "answers_sent_whole")
	refused("a changed draft", asked+answer("edited_at", "now()"), "answers_edited_after_sent")
	refused("a second version of a draft", asked+answer("revision", "2"), "answers_revision_positive")
	taken("purging a lesson that is the only part of a sent answer",
		asked+setQuestion(published)+answer("item_id, item_at_sec, sent_by, sent_at", "'"+testLesson+"', 60, '"+testAccount+"', now()")+`DELETE FROM items WHERE id = '`+testLesson+`';
		DO $$ BEGIN IF (SELECT count(*) FROM answers WHERE item_id IS NULL) <> 1 THEN RAISE EXCEPTION 'the answer is gone'; END IF; END $$`)
	taken("deleting a question with everything in it", asked+answer("", "")+`INSERT INTO answer_deliveries (question_id, revision, channel) VALUES ('`+testQuestion+`', 1, 'email'); DELETE FROM questions;
		DO $$ BEGIN IF (SELECT count(*) FROM answers) + (SELECT count(*) FROM answer_deliveries) <> 0 THEN RAISE EXCEPTION 'something is left'; END IF; END $$`)

	delivery := func(columns, values string) string {
		if columns != "" {
			columns, values = ", "+columns, ", "+values
		}
		return `INSERT INTO answer_deliveries (question_id, revision, channel` + columns + `) VALUES ('` + testQuestion + `', 1, 'telegram'` + values + `); `
	}
	taken("a delivery", asked+delivery("", ""))
	taken("a delivery that runs", asked+delivery("status, claim, claimed_until, parts_done, part_begun_at", "'sending', gen_random_uuid(), now(), 1, now()"))
	taken("one after another", asked+delivery("status, sent_at", "'sent', now()")+delivery("status, reason", "'failed', 'chat_gone'")+delivery("status", "'cancelled'")+delivery("", ""))
	refused("two at once", asked+delivery("", "")+delivery("status, claim, claimed_until", "'sending', gen_random_uuid(), now()"), "answer_deliveries_one_running")
	refused("one that runs for nobody", asked+delivery("status", "'sending'"), "answer_deliveries_claimed_while_sending")
	refused("one that waits for somebody", asked+delivery("claim, claimed_until", "gen_random_uuid(), now()"), "answer_deliveries_claimed_while_sending")
	refused("a claim without an end", asked+delivery("status, claim", "'sending', gen_random_uuid()"), "answer_deliveries_claimed_while_sending")
	refused("a fifth try", asked+delivery("attempts", "5"), "answer_deliveries_attempts_range")
	refused("a reason that is a text of a service", asked+delivery("reason", "'Forbidden: bot was blocked by the user'"), "answer_deliveries_reason_known")
	refused("a failure without a reason", asked+delivery("status", "'failed'"), "answer_deliveries_failed_has_reason")
	refused("sent without a time", asked+delivery("status", "'sent'"), "answer_deliveries_sent_has_time")
	refused("a time without sent", asked+delivery("sent_at", "now()"), "answer_deliveries_sent_has_time")
	refused("parts of an email", asked+delivery("", "")+`UPDATE answer_deliveries SET channel = 'email', parts_done = 1`, "answer_deliveries_parts_only_of_telegram")

	counter := func(kind, key, used string) string {
		return `INSERT INTO question_counters (day, kind, key, used) VALUES ('2026-12-25', '` + kind + `', ` + key + `, ` + used + `); `
	}
	taken("both counts of a day", counter("email", "sha256('a')", "1")+counter("network", "sha256('a')", "1"))
	refused("the same count twice", counter("email", "sha256('a')", "1")+counter("email", "sha256('a')", "2"), "question_counters_pkey")
	refused("an address instead of its hash", counter("email", "'asker@example.com'::bytea", "1"), "question_counters_key_is_a_hash")
	refused("another count", counter("phone", "sha256('a')", "1"), "question_counters_kind_known")

	plays := `INSERT INTO play_counts (day, item_id, plays) VALUES ('2026-12-25', '` + testLesson + `', 3); `
	taken("plays, which go with their lesson", plays+`DELETE FROM items WHERE id = '`+testLesson+`';
		DO $$ BEGIN IF (SELECT count(*) FROM play_counts) <> 0 THEN RAISE EXCEPTION 'plays of no lesson'; END IF; END $$`)
	refused("no play", `INSERT INTO play_counts (day, item_id, plays) VALUES ('2026-12-25', '`+testLesson+`', 0)`, "play_counts_plays_positive")
	taken("the state of a service", `INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "example_bot"}')`)
	refused("another service", `INSERT INTO service_checks (name, ok) VALUES ('weather', true)`, "service_checks_name_known")
	refused("a state that is a text", `INSERT INTO service_checks (name, ok, detail) VALUES ('email', false, '"text of a service"')`, "service_checks_detail_is_an_object")

	settings := func(set string) string { return `UPDATE site_settings SET ` + set + `; ` }
	taken("one question a day", settings(`question_daily_limit = 1`))
	taken("ten questions a day", settings(`question_daily_limit = 10`))
	refused("no question a day", settings(`question_daily_limit = 0`), "site_settings_question_daily_limit_range")
	refused("eleven questions a day", settings(`question_daily_limit = 11`), "site_settings_question_daily_limit_range")
	refused("a closed message of 301 characters", settings(`question_closed_message = repeat('ا', 301)`), "site_settings_question_closed_message_length")
	refused("an introduction of 2001 characters", settings(`question_intro = repeat('ا', 2001)`), "site_settings_question_intro_length")

	taken("a recording", recording()+recordingReady(recordingFiles))
	taken("a recording that cannot be prepared", recording()+`UPDATE media_asset_versions SET state = 'PROCESS_FAILED', last_failure_category = 'VOICE_SILENT' WHERE id = '`+testRecording+`'`)
	refused("a public recording file", `UPDATE media_assets SET visibility = 'PUBLIC'; `+checkedFile(testRecording, "VOICE", "PUBLIC", "audio/webm", "1000"), "media_assets_visibility_by_kind")
	refused("a recording with a public address", recording()+recordingReady(recordingFiles+`, public_key = 'media/`+testRecording+`/`+testRecording+`.mp3'`), "media_asset_versions_voice_is_private")
	refused("a recording without its files", recording()+recordingReady(`, duration_sec = 185`), "without its files in its own folder")
	refused("a recording without its length", recording()+recordingReady(`, voice_folder = '`+voiceFolder+`'`), "without its files in its own folder")
	refused("the files of another recording", recording()+recordingReady(`, duration_sec = 185, voice_folder = 'voice/`+testSound+`/0123456789abcdef01234567/'`), "without its files in its own folder")
	refused("files before READY", recording()+`UPDATE media_asset_versions SET voice_folder = '`+voiceFolder+`' WHERE id = '`+testRecording+`'`, "only when it becomes READY")
	for name, folder := range map[string]string{
		"without its end":   "voice/" + testRecording + "/0123456789abcdef01234567",
		"with a short part": "voice/" + testRecording + "/0123/",
		"of a film":         "media/" + testRecording + "/0123456789abcdef01234567/",
		"with a step out":   "voice/" + testRecording + "/../",
	} {
		refused("a folder "+name, recording()+recordingReady(`, duration_sec = 185, voice_folder = '`+folder+`'`), "media_asset_versions_voice_folder_format")
	}
	for _, kind := range []string{"audio/mpeg", "audio/mp4", "audio/ogg"} {
		taken("a recording as "+kind, checkedFile(testRecording, "VOICE", "PRIVATE", kind, "31457280")+recordingReady(recordingFiles))
	}
	refused("a recording of more than 30 MB", checkedFile(testRecording, "VOICE", "PRIVATE", "audio/webm", "31457281"), "outside the D-088 trusted-validation profile")
	refused("a film as a recording", checkedFile(testRecording, "VOICE", "PRIVATE", "video/webm", "1000"), "outside the D-088 trusted-validation profile")
	refused("a sound with the files of a recording", checkedFile(testMP3, "AUDIO", "PUBLIC", "audio/mpeg", "1000")+`UPDATE media_asset_versions SET state = 'READY', duration_sec = 1, public_key = 'media/`+testMP3+`/`+testMP3+`.mp3', voice_folder = 'voice/`+testMP3+`/0123456789abcdef01234567/' WHERE id = '`+testMP3+`'`, "media_asset_versions_voice_folder_format")
	refused("an MP3 without evidence", checkedFile(testMP3, "AUDIO", "PUBLIC", "audio/mpeg", "1000")+`UPDATE media_asset_versions SET state = 'READY', duration_sec = 1, successful_validation_attempt_id = NULL, public_key = 'media/`+testMP3+`/`+testMP3+`.mp3' WHERE id = '`+testMP3+`'`, "lacks successful exact-version scan or validation evidence")
}

// TestPublicQuestionsView: nothing is public but what an admin published, and
// nothing in it says who asked (FR-031, FR-033).
func TestPublicQuestionsView(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	ownVideoContent(t, ctx, pool)

	const columns = "number bigint,title text,body text,category_id uuid,answer_text text,voice_key text,voice_sec integer," +
		"item_id uuid,item_at_sec integer,answered_at timestamp with time zone,published_at timestamp with time zone," +
		"featured_at timestamp with time zone,search_title text,search_text text"
	if got := columnsOf(t, ctx, pool, "public_questions"); got != columns {
		t.Fatalf("columns of public_questions = %s\nwant exactly %s", got, columns)
	}

	const (
		published = `status = 'answered', finished_at = now(), public_title = 'عنوان السُّؤال', public_body = 'نص للنشر', public_number = 7,
			category_id = '` + testCategory + `', published_at = now(), published_by = '` + testAccount + `'`
		copied = published + `, public_voice_key = '` + testCopy + `'`
		// What nobody may see.
		sent = "sent_by, sent_at, visibility"
	)
	by := "'" + testAccount + "', '2026-12-24T10:00:00Z', 'publishable'"
	asked := question("name", "'سائل'")
	voice := recording() + recordingReady(recordingFiles) + `INSERT INTO public_voice_copies (key) VALUES ('` + testCopy + `'); `
	for name, test := range map[string]struct{ state, want string }{
		"all three": {
			voice + asked + setQuestion(copied) + answer(sent+", body, voice_version_id, item_id, item_at_sec", by+", '[نص رد الشيخ]', '"+testRecording+"', '"+testLesson+"', 760"),
			"7|عنوان السُّؤال|نص للنشر|[نص رد الشيخ]|" + testCopy + "|185|" + testLesson + "|760|عنوان السؤال|عنوان السؤال نص للنشر نص رد الشيخ",
		},
		"a text only": {
			asked + setQuestion(published) + answer(sent+", body", by+", 'نص'"), "7|عنوان السُّؤال|نص للنشر|نص|-|-|-|-|عنوان السؤال|عنوان السؤال نص للنشر نص",
		},
		"a lesson that was hidden, beside a text": {
			asked + setQuestion(published) + answer(sent+", body, item_id, item_at_sec", by+", 'نص', '"+testLesson+"', 60") + `UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE id = '` + testLesson + `'`,
			"7|عنوان السُّؤال|نص للنشر|نص|-|-|-|-|عنوان السؤال|عنوان السؤال نص للنشر نص",
		},
		"a recording that has no public copy, beside a text": {
			voice + asked + setQuestion(published) + answer(sent+", body, voice_version_id", by+", 'نص', '"+testRecording+"'"),
			"7|عنوان السُّؤال|نص للنشر|نص|-|-|-|-|عنوان السؤال|عنوان السؤال نص للنشر نص",
		},
		"a recording that has no public copy": {voice + asked + setQuestion(published) + answer(sent+", voice_version_id", by+", '"+testRecording+"'"), ""},
		"a lesson that was hidden":            {asked + setQuestion(published) + answer(sent+", item_id", by+", '"+testLesson+"'") + `UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE id = '` + testLesson + `'`, ""},
		"a lesson that was purged":            {asked + setQuestion(published) + answer(sent+", item_id", by+", '"+testLesson+"'") + `DELETE FROM items WHERE id = '` + testLesson + `'`, ""},
		"a private answer":                    {asked + setQuestion(published) + answer(sent+", body", "'"+testAccount+"', now(), 'private', 'نص'"), ""},
		"a draft":                             {asked + setQuestion(published) + answer("visibility, body", "'publishable', 'نص'"), ""},
		"an answer that waits to be published": {
			asked + setQuestion(`status = 'answered', finished_at = now(), public_title = 'عنوان السؤال', public_number = 7`) + answer(sent+", body", by+", 'نص'"), ""},
		"a new question": {asked, ""},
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
			if err := tx.QueryRow(ctx, `SELECT COALESCE(string_agg(concat_ws('|', number, title, body, answer_text, COALESCE(voice_key, '-'), COALESCE(voice_sec::text, '-'),
				COALESCE(item_id::text, '-'), COALESCE(item_at_sec::text, '-'), search_title, search_text), E'\n'), '') FROM public_questions`).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Errorf("public:\n%s\nwant\n%s", got, test.want)
			}
		})
	}
}
