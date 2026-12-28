//go:build integration

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5"
)

const (
	programDatabase = "alshimy_worker_program_test"
	programAdminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	programDSN      = "postgres://alshimy:alshimy@localhost:5432/" + programDatabase + "?sslmode=disable"
)

// quietRedis is there and has nothing to give out. The worker under test is a
// whole one, and from the Redis of the other tests it would take their jobs.
func quietRedis(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer connection.Close()
				answerPings(bufio.NewReader(connection), connection)
			}()
		}
	}()
	return listener.Addr().String()
}

// answerPings reads commands as Redis does, an array of strings with their
// lengths, and knows only one of them.
func answerPings(from *bufio.Reader, to io.Writer) {
	number := func(sign byte) (int, error) {
		line, err := from.ReadString('\n')
		if err != nil || line[0] != sign {
			return 0, errors.Join(err, errors.New("no command"))
		}
		return strconv.Atoi(strings.TrimSpace(line[1:]))
	}
	for {
		words, err := number('*')
		if err != nil {
			return
		}
		command := make([]string, words)
		for index := range command {
			length, err := number('$')
			if err != nil {
				return
			}
			word := make([]byte, length+2)
			if _, err := io.ReadFull(from, word); err != nil {
				return
			}
			command[index] = string(word[:length])
		}
		answer := "-ERR this Redis only answers\r\n"
		if strings.EqualFold(command[0], "ping") {
			answer = "+PONG\r\n"
		}
		if _, err := io.WriteString(to, answer); err != nil {
			return
		}
	}
}

func programDatabaseReady(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, programAdminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	for _, sql := range []string{"DROP DATABASE IF EXISTS " + programDatabase + " WITH (FORCE)", "CREATE DATABASE " + programDatabase} {
		if _, err := admin.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	changes, err := migrate.New("file://../../internal/db/migrations", programDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer changes.Close()
	if err := changes.Up(); err != nil {
		t.Fatal(err)
	}
}

// FR-014: a worker that begins takes away what a killed one left in the scratch
// folder. The container's check and the check of a release run beside a worker at
// work, in the same folder, and must leave its film alone.
func TestOnlyAWorkerThatBeginsEmptiesTheScratchFolder(t *testing.T) {
	programDatabaseReady(t)
	program := filepath.Join(t.TempDir(), "worker")
	if output, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		t.Fatalf("building the worker: %v\n%s", err, output)
	}
	bucket := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer bucket.Close()
	redis, scratch := quietRedis(t), t.TempDir()
	atWork, other := filepath.Join(scratch, "alshimy-film-1", "original"), filepath.Join(scratch, "notes")
	if err := os.Mkdir(filepath.Dir(atWork), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{atWork, other} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	there := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}
	settings := map[string]string{
		"APP_ENV": "development", "SERVICE_ROLE": "worker", "PUBLIC_ORIGIN": "http://localhost:3000",
		"DATABASE_URL": programDSN, "REDIS_ADDR": redis, "TMPDIR": scratch,
		"S3_ENDPOINT": bucket.URL, "S3_BUCKET": "alshimy-test", "S3_ACCESS_KEY": "made-up-access", "S3_SECRET_KEY": "made-up-secret",
		"OUTBOX_PROTECTED_PAYLOAD_KEY": strings.Repeat("0", 32), "OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION": "test-v1",
	}
	run := func(change map[string]string, arguments ...string) *exec.Cmd {
		command := exec.Command(program, arguments...)
		command.Env = []string{"PATH=" + os.Getenv("PATH")}
		for name, value := range settings {
			if changed, ok := change[name]; ok {
				value = changed
			}
			command.Env = append(command.Env, name+"="+value)
		}
		return command
	}

	for _, check := range []string{"-check-config", "-check-reachable"} {
		if output, err := run(nil, check).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", check, err, output)
		}
		if !there(atWork) {
			t.Fatalf("%s took away the film of a worker at work", check)
		}
	}
	nobody := httptest.NewServer(nil)
	nobody.Close()
	gone := strings.TrimPrefix(nobody.URL, "http://")
	for want, change := range map[string]map[string]string{
		"database_connect": {"DATABASE_URL": fmt.Sprintf("postgres://alshimy:made-up-password@%s/alshimy?sslmode=disable", gone)},
		"redis_check":      {"REDIS_ADDR": gone},
		"DATABASE_URL":     {"DATABASE_URL": ""},
	} {
		output, err := run(change, "-check-reachable").CombinedOutput()
		if err == nil || !strings.Contains(string(output), want) {
			t.Errorf("without %s the check says %v: %s", want, err, output)
		}
		if strings.Contains(string(output), "made-up") {
			t.Errorf("the check tells a key: %s", output)
		}
	}

	oldForms, overdue := oldAndNewForms(t), attemptThatIsOver(t)
	worker := run(nil)
	log, err := worker.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	late := time.AfterFunc(30*time.Second, func() { _ = worker.Process.Kill() })
	defer late.Stop()
	ready := false
	for lines := bufio.NewScanner(log); lines.Scan(); {
		if strings.Contains(lines.Text(), "READY") {
			ready = true
			if there(filepath.Dir(atWork)) || !there(other) {
				t.Errorf("when the worker is ready, its leftover is there: %v, and a file of somebody else: %v", there(atWork), there(other))
			}
			oldForms()
			overdue()
			_ = worker.Process.Signal(syscall.SIGTERM)
		}
	}
	if err := worker.Wait(); err != nil || !ready {
		t.Fatalf("the worker was ready: %v, and ended with %v", ready, err)
	}
}

// attemptThatIsOver writes an attempt whose time ended a minute ago. What it returns
// says whether the worker submitted it (spec 007, FR-029).
func attemptThatIsOver(t *testing.T) func() {
	t.Helper()
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, programDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close(ctx) })
	if _, err := connection.Exec(ctx, `
		WITH admin AS (
			INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
			VALUES ('admin@example.com', 'admin@example.com', 'ADMIN', 'ACTIVE', 'مشرف', now()) RETURNING id),
		student AS (
			INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
			VALUES ('student@example.com', 'student@example.com', 'STUDENT', 'ACTIVE', 'محمد أحمد السيد', now()) RETURNING id),
		subject AS (INSERT INTO categories (name, slug) VALUES ('حديث', 'حديث') RETURNING id),
		one AS (
			INSERT INTO series (title, slug, category_id, status, state, published_at, created_by, updated_by)
			SELECT 'سلسلة تجريبية', 'one', subject.id, 'completed', 'published', now(), admin.id, admin.id FROM subject, admin RETURNING id),
		exam AS (
			INSERT INTO exams (series_id, pass_pct, draft, created_by, updated_by)
			SELECT one.id, 60, '{"questions": []}', admin.id, admin.id FROM one, admin RETURNING id),
		version AS (
			INSERT INTO exam_versions (exam_id, number, series_title, content, questions, essays, points, essay_points, created_by, created_at)
			SELECT exam.id, 1, 'سلسلة تجريبية', '{"questions": [{"id": "00000000-0000-4000-8000-000000000001", "kind": "true_false", "text": "سؤال تجريبي 1", "right": "true", "explanation": null}]}',
			       1, 0, 1, 0, admin.id, now() FROM exam, admin RETURNING id, exam_id)
		INSERT INTO exam_attempts (exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order)
		SELECT version.exam_id, version.id, student.id, now() - interval '21 minutes', now() - interval '1 minute', 60, '[]' FROM version, student`); err != nil {
		t.Fatal(err)
	}
	return func() {
		var state string
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if err := connection.QueryRow(ctx, `SELECT status || ' ' || COALESCE(submitted_by, '-') FROM exam_attempts`).Scan(&state); err != nil {
				t.Error(err)
				return
			}
			if state == "graded deadline" {
				return
			}
		}
		t.Errorf("the worker left the attempt %s", state)
	}
}

// oldAndNewForms writes a form of 23 hours ago and one of now, with the lines that
// the limits count. What it returns says whether the worker took the old form
// away and nothing else (spec 007, FR-005).
func oldAndNewForms(t *testing.T) func() {
	t.Helper()
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, programDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close(ctx) })
	if _, err := connection.Exec(ctx, `
		INSERT INTO email_codes (purpose, address_key, decoy, code_digest, created_at, sent_at, expires_at)
		SELECT 'signup', sha256('address'), true, sha256('code'), at, at, at + interval '10 minutes'
		  FROM (VALUES (now()), (now() - interval '23 hours 1 minute')) AS asked (at)`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `
		INSERT INTO email_code_requests (purpose, address_key, network_key, asked_at)
		SELECT 'signup', sha256('address'), sha256('network'), now() - make_interval(hours => h) FROM (VALUES (0), (23), (25)) AS asked (h)`); err != nil {
		t.Fatal(err)
	}
	return func() {
		var forms, lines int
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM email_codes), (SELECT count(*) FROM email_code_requests)`).Scan(&forms, &lines); err != nil {
				t.Error(err)
				return
			}
			if forms == 1 && lines == 2 {
				return
			}
		}
		t.Errorf("the worker left %d forms and %d lines, want 1 and 2", forms, lines)
	}
}
