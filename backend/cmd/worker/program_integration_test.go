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
			_ = worker.Process.Signal(syscall.SIGTERM)
		}
	}
	if err := worker.Wait(); err != nil || !ready {
		t.Fatalf("the worker was ready: %v, and ended with %v", ready, err)
	}
}
