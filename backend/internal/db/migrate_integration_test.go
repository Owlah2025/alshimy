//go:build integration

package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The migration test runs against its own database so it can drop and recreate
// the whole schema without touching a developer's working data.
const (
	adminDSN   = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	testDBName = "alshimy_migrate_test"
	testDSN    = "postgres://alshimy:alshimy@localhost:5432/" + testDBName + "?sslmode=disable"
	sourceURL  = "file://migrations"
	opTimeout  = 30 * time.Second
)

// freshDatabase drops and recreates the test database so every run starts from
// genuinely empty, not from whatever a previous failure left behind.
func freshDatabase(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	admin, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connecting to the admin database: %v", err)
	}
	defer admin.Close()

	// Terminate stragglers first; DROP DATABASE fails while sessions remain.
	_, _ = admin.Exec(ctx,
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1", testDBName)
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+testDBName); err != nil {
		t.Fatalf("dropping the test database: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+testDBName); err != nil {
		t.Fatalf("creating the test database: %v", err)
	}
}

func openMigrator(t *testing.T) *migrate.Migrate {
	t.Helper()
	m, err := migrate.New(sourceURL, testDSN)
	if err != nil {
		t.Fatalf("opening the migrator: %v", err)
	}
	t.Cleanup(func() { _, _ = m.Close() })
	return m
}

func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	pool, err := pgxpool.New(ctx, testDSN)
	if err != nil {
		t.Fatalf("connecting to the test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// publicTables lists every table in the public schema except golang-migrate's
// bookkeeping table.
func publicTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	rows, err := pool.Query(ctx,
		`SELECT table_name FROM information_schema.tables
		  WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND table_name <> $1
		  ORDER BY table_name`, schemaMigrationsTable)
	if err != nil {
		t.Fatalf("listing tables: %v", err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("reading table name: %v", err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterating tables: %v", err)
	}
	return tables
}

// TestMigrateUpDownUp walks the lifecycle the release process depends on,
// without any hand-installed binary: the whole thing runs from `go test`.
func TestMigrateUpDownUp(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)

	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	// 1. The database begins empty.
	if tables := publicTables(t, pool); len(tables) != 0 {
		t.Fatalf("tables exist before any migration ran: %v", tables)
	}
	if _, err := ReadSchemaState(ctx, pool); !errors.Is(err, ErrSchemaMissing) {
		t.Fatalf("empty database reported %v, want ErrSchemaMissing", err)
	}
	if err := CheckSchema(ctx, pool); err == nil {
		t.Fatal("an unmigrated database must not pass the schema check")
	}

	// 2. up applies the baseline.
	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("first up: %v", err)
	}
	if got := publicTables(t, pool); strings.Join(got, ",") != strings.Join(BaselineTables, ",") {
		t.Fatalf("tables after up = %v, want %v", got, BaselineTables)
	}
	state, err := ReadSchemaState(ctx, pool)
	if err != nil {
		t.Fatalf("reading schema state after up: %v", err)
	}
	if state.Version != MaxSchemaVersion || state.Dirty {
		t.Errorf("schema state = %+v, want version %d and clean", state, MaxSchemaVersion)
	}
	if err := CheckSchema(ctx, pool); err != nil {
		t.Errorf("schema check failed on a freshly migrated database: %v", err)
	}

	// 3. Re-running up is safe. A release step may run more than once.
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("second up: %v", err)
	}

	// 4. down returns the database to the empty state.
	if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("down: %v", err)
	}
	if tables := publicTables(t, pool); len(tables) != 0 {
		t.Errorf("tables survived down: %v", tables)
	}

	// 5. up succeeds again after down.
	if err := m.Up(); err != nil {
		t.Fatalf("up after down: %v", err)
	}
	if err := CheckSchema(ctx, pool); err != nil {
		t.Errorf("schema check failed after up/down/up: %v", err)
	}
}

// A migration that failed partway leaves the database in an unknown shape.
// Serving traffic against it risks acting on a half-applied schema.
// A migration that failed partway leaves the database in an unknown shape.
// Serving traffic against it risks acting on a half-applied schema.
func TestDirtySchemaFailsReadiness(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)

	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	if _, err := pool.Exec(ctx, "UPDATE "+schemaMigrationsTable+" SET dirty = true"); err != nil {
		t.Fatalf("marking the schema dirty: %v", err)
	}

	err := CheckSchema(ctx, pool)
	if !errors.Is(err, ErrSchemaDirty) {
		t.Fatalf("CheckSchema returned %v, want ErrSchemaDirty", err)
	}
	// The database is still reachable, so this must be the schema check
	// failing and not the connectivity check.
	if err := Ping(ctx, pool); err != nil {
		t.Errorf("Ping failed on a reachable database: %v", err)
	}
}

// A build whose supported range does not include the database's version must
// refuse traffic rather than guess at the shape it finds.
func TestSchemaOutsideSupportedRangeFailsReadiness(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version int64
	}{
		{name: "below minimum", version: int64(MinSchemaVersion - 1)},
		{name: "above maximum", version: int64(MaxSchemaVersion + 5)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			freshDatabase(t)
			pool := openPool(t)

			m := openMigrator(t)
			if err := m.Up(); err != nil {
				t.Fatalf("up: %v", err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
			defer cancel()

			if _, err := pool.Exec(ctx,
				"UPDATE "+schemaMigrationsTable+" SET version = $1", tc.version); err != nil {
				t.Fatalf("setting schema version: %v", err)
			}

			err := CheckSchema(ctx, pool)
			if !errors.Is(err, ErrSchemaIncompatible) {
				t.Fatalf("CheckSchema returned %v, want ErrSchemaIncompatible", err)
			}
			if msg := err.Error(); !strings.Contains(msg, fmt.Sprint(tc.version)) {
				t.Errorf("the error should name the version found, got %q", msg)
			}
		})
	}
}

func TestStudentAdmissionSchemaInvariants(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	var fingerprintColumns int
	if err := pool.QueryRow(ctx,
		`SELECT count(*)
		   FROM information_schema.columns
		  WHERE table_schema = 'public'
		    AND table_name = 'bootstrap_operations'
		    AND column_name IN ('fingerprint_version', 'request_fingerprint')`,
	).Scan(&fingerprintColumns); err != nil {
		t.Fatalf("checking bootstrap fingerprint columns: %v", err)
	}
	if fingerprintColumns != 2 {
		t.Fatalf("bootstrap fingerprint column count = %d, want 2", fingerprintColumns)
	}

	var accountID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO accounts (normalized_email, email, role, status, display_name)
		 VALUES ('student@example.com', 'Student@Example.com', 'STUDENT', 'PENDING_VERIFICATION', 'Student Name')
		 RETURNING id::text`,
	).Scan(&accountID); err != nil {
		t.Fatalf("creating Account fixture: %v", err)
	}

	var firstSecretID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO identity_action_secrets
		   (account_id, purpose, secret_digest, expires_at)
		 VALUES ($1, 'EMAIL_VERIFICATION', decode(repeat('aa', 32), 'hex'), now() + interval '1 hour')
		 RETURNING id::text`,
		accountID,
	).Scan(&firstSecretID); err != nil {
		t.Fatalf("creating action secret: %v", err)
	}
	assertStatementFails(t, pool, ctx,
		`INSERT INTO identity_action_secrets
		   (account_id, purpose, secret_digest, expires_at)
		 VALUES ($1, 'EMAIL_VERIFICATION', decode(repeat('bb', 32), 'hex'), now() + interval '1 hour')`,
		accountID,
	)
	if _, err := pool.Exec(ctx,
		`UPDATE identity_action_secrets SET consumed_at = now() WHERE id = $1`,
		firstSecretID,
	); err != nil {
		t.Fatalf("consuming action secret: %v", err)
	}
	assertStatementFails(t, pool, ctx,
		`UPDATE identity_action_secrets SET consumed_at = consumed_at + interval '1 second' WHERE id = $1`,
		firstSecretID,
	)

	var eventID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO identity_security_events
		   (event_type, account_id, account_revision, request_id, evidence)
		 VALUES ('STUDENT_REGISTRATION_ACCEPTED', $1, 1, 'request-1', '{"schema_version":1}')
		 RETURNING id::text`,
		accountID,
	).Scan(&eventID); err != nil {
		t.Fatalf("creating Identity event: %v", err)
	}
	assertStatementFails(t, pool, ctx,
		`UPDATE identity_security_events SET evidence = '{}' WHERE id = $1`,
		eventID,
	)

	var outboxID string
	if err := pool.QueryRow(ctx,
		`INSERT INTO outbox_events
		   (event_type, schema_version, source_module, aggregate_type, aggregate_id,
		    aggregate_revision, safe_payload, correlation_id)
		 VALUES ('identity.email_verification_code_requested', 1, 'IDENTITY_AND_ACCESS',
		         'ACCOUNT', $1, 1, '{"purpose":"EMAIL_VERIFICATION_OTP"}', 'request-1')
		 RETURNING id::text`,
		accountID,
	).Scan(&outboxID); err != nil {
		t.Fatalf("creating outbox event: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO outbox_protected_payloads (event_id, key_version, nonce, ciphertext)
		 VALUES ($1, 'dev-v1', decode(repeat('cc', 12), 'hex'), decode(repeat('dd', 32), 'hex'))`,
		outboxID,
	); err != nil {
		t.Fatalf("creating protected payload: %v", err)
	}
	assertStatementFails(t, pool, ctx,
		`UPDATE outbox_events SET safe_payload = '{}' WHERE id = $1`,
		outboxID,
	)
	assertStatementFails(t, pool, ctx,
		`INSERT INTO outbox_protected_payloads (event_id, key_version, nonce, ciphertext)
		 VALUES ($1, 'dev-v1', decode(repeat('ee', 12), 'hex'), decode(repeat('ff', 32), 'hex'))`,
		outboxID,
	)
}

func assertStatementFails(
	t *testing.T,
	pool *pgxpool.Pool,
	ctx context.Context,
	statement string,
	args ...any,
) {
	t.Helper()
	if _, err := pool.Exec(ctx, statement, args...); err == nil {
		t.Fatalf("statement unexpectedly succeeded: %s", statement)
	}
}

func assertConstraintViolation(
	t *testing.T,
	pool *pgxpool.Pool,
	ctx context.Context,
	expectedConstraint string,
	statement string,
	args ...any,
) {
	t.Helper()
	_, err := pool.Exec(ctx, statement, args...)
	if err == nil {
		t.Fatalf("statement unexpectedly succeeded, expected constraint violation %s: %s", expectedConstraint, statement)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected pgconn.PgError for constraint %s, got %v", expectedConstraint, err)
	}
	if pgErr.ConstraintName != expectedConstraint {
		t.Fatalf("expected constraint violation %s, got constraint %s (code %s, msg: %s)", expectedConstraint, pgErr.ConstraintName, pgErr.Code, pgErr.Message)
	}
}
