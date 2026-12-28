//go:build !production

// The e2e seeder: a test-only tool built with `go test -c` and driven by
// frontend/e2e/global-setup.ts. It recreates one disposable database, applies
// the baseline migration and seeds the accounts the browser journeys sign in
// as. It also answers a few read-only questions and issues sessions through the
// real session repository, so suites need not drive the login form each time.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/db/e2esafety"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

const (
	defaultAdminDB   = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	defaultTargetDB  = "alshimy_playwright_e2e"
	testPassword     = "StudentPassword123!"
	migrationsSource = "file://internal/db/migrations"
)

// The seeded accounts. One active admin and one active student, plus the
// admin in the state cmd/bootstrap-admin leaves behind (CHANGE_REQUIRED), so
// the mandatory password-change journey runs through the real login form.
const (
	seededAdminID           = "a0000000-0000-0000-0000-000000000000"
	seededAdminEmail        = "admin@example.test"
	seededBootstrapAdminID  = "a0000000-0000-0000-0000-000000000010"
	seededBootstrapAdminKey = "bootstrap-admin@example.test"
	seededStudentID         = "a7000000-0000-0000-0000-000000000001"
	seededStudentEmail      = "student@example.test"
)

// validateSeedSafety is the single fail-closed gate every tool invocation passes through.
func validateSeedSafety(allowReset, adminDSN, targetDSN, appDSN string) error {
	return e2esafety.ValidateE2EDatabaseTarget(e2esafety.SafetyConfig{
		AdminDSN:                adminDSN,
		TargetDSN:               targetDSN,
		AppDSN:                  appDSN,
		ResetAcknowledgementEnv: allowReset,
	})
}

func TestMain(m *testing.M) {
	ctx := context.Background()

	var dbName string
	var dropOnly bool
	var issueSessionFlag bool
	var queryCredentialState bool
	var emailParam string
	var questionCode, questionState, codeForm, attempt, signIn string
	var age time.Duration
	flag.StringVar(&dbName, "dbname", "", "Target database name")
	flag.BoolVar(&dropOnly, "drop", false, "Drop target database and exit")
	flag.BoolVar(&queryCredentialState, "query-credential-state", false, "Emit the password credential state for an Account, so a browser journey can assert CHANGE_REQUIRED cleared without writing SQL")
	flag.BoolVar(&issueSessionFlag, "issue-session", false, "Issue a production-valid session for a seeded Account and emit its cookie and CSRF token")
	flag.StringVar(&emailParam, "email", "", "Account email for a query or session issuance")
	flag.StringVar(&questionCode, "move-question", "", "Code of a question to bring into the state of -to")
	flag.StringVar(&questionState, "to", "", "What happened to the question: see questionStates")
	flag.StringVar(&codeForm, "age-code", "", "Id of the form of a code whose last code is made older by -by")
	flag.StringVar(&attempt, "age-attempt", "", "Id of a running attempt at an exam that is made older by -by")
	flag.StringVar(&signIn, "age-sign-in", "", "Address of an account whose last sign-in is made older by -by")
	flag.DurationVar(&age, "by", 0, "How much older the code of -age-code, the attempt of -age-attempt or the sign-in of -age-sign-in gets")
	flag.Parse()

	// Is this the seeding tool, or an ordinary repository-wide `go test ./...`?
	// Any E2E signal at all runs the full fail-closed validation; absent every
	// signal nothing environment-dependent happens. See invocation_test.go.
	if !e2eToolInvocationRequested(seedInvocation{
		AllowReset:     os.Getenv("ALSHIMY_E2E_ALLOW_DATABASE_RESET"),
		TargetDBName:   os.Getenv("ALSHIMY_E2E_TARGET_DB_NAME"),
		TargetDSN:      os.Getenv("ALSHIMY_E2E_TARGET_DB_URL"),
		AdminDSN:       os.Getenv("ALSHIMY_E2E_ADMIN_DB_URL"),
		LegacyAdminDSN: os.Getenv("ADMIN_DATABASE_URL"),
		ToolFlagsSet:   countToolFlagsSet(flag.CommandLine),
	}) {
		os.Exit(m.Run())
	}

	targetDB := os.Getenv("ALSHIMY_E2E_TARGET_DB_NAME")
	if targetDB == "" {
		targetDB = dbName
	}
	if targetDB == "" {
		targetDB = defaultTargetDB
	}
	adminDSN := os.Getenv("ALSHIMY_E2E_ADMIN_DB_URL")
	if adminDSN == "" {
		adminDSN = os.Getenv("ADMIN_DATABASE_URL")
	}
	if adminDSN == "" {
		adminDSN = defaultAdminDB
	}
	targetDSN := os.Getenv("ALSHIMY_E2E_TARGET_DB_URL")
	if targetDSN == "" {
		targetDSN = fmt.Sprintf("postgres://alshimy:alshimy@localhost:5432/%s?sslmode=disable", targetDB)
	}
	appDSN := os.Getenv("DATABASE_URL")
	if appDSN == "" {
		appDSN = "postgres://alshimy:alshimy@localhost:5432/alshimy?sslmode=disable"
	}
	allowReset := os.Getenv("ALSHIMY_E2E_ALLOW_DATABASE_RESET")

	if err := validateSeedSafety(allowReset, adminDSN, targetDSN, appDSN); err != nil {
		log.Fatalf("E2E database safety validation failed: %v", err)
	}
	set, err := contentSet(os.Getenv(seedEnvironmentVariable))
	if err != nil {
		log.Fatalf("choosing the data set: %v", err)
	}

	// Read-only, and the credential state only. The mandatory password-change
	// journey must reach ACTIVE by driving the real browser flow, so the tool can
	// observe that state but never set it.
	if queryCredentialState {
		if emailParam == "" {
			log.Fatalf("-query-credential-state requires -email")
		}
		targetPool, err := pgxpool.New(ctx, targetDSN)
		if err != nil {
			log.Fatalf("connecting to target db for credential state: %v", err)
		}
		var state string
		err = targetPool.QueryRow(ctx,
			`SELECT c.state::text
			   FROM password_credentials c
			   JOIN accounts a ON a.id = c.account_id
			  WHERE a.normalized_email = $1`,
			emailParam,
		).Scan(&state)
		targetPool.Close()
		if err != nil {
			log.Fatalf("reading credential state: %v", err)
		}
		encoded, err := json.Marshal(map[string]string{"credential_state": state})
		if err != nil {
			log.Fatalf("encoding credential state: %v", err)
		}
		fmt.Printf("%s", encoded)
		os.Exit(0)
	}

	if codeForm != "" {
		if err := ageCode(ctx, targetDSN, codeForm, age); err != nil {
			log.Fatalf("moving the time of a code: %v", err)
		}
		os.Exit(0)
	}

	if attempt != "" {
		if err := ageAttempt(ctx, targetDSN, attempt, age); err != nil {
			log.Fatalf("moving the time of an attempt: %v", err)
		}
		os.Exit(0)
	}

	if signIn != "" {
		if err := ageSignIn(ctx, targetDSN, signIn, age); err != nil {
			log.Fatalf("moving the time of a sign-in: %v", err)
		}
		os.Exit(0)
	}

	if questionCode != "" {
		if err := moveQuestion(ctx, targetDSN, questionCode, questionState); err != nil {
			log.Fatalf("moving a question: %v", err)
		}
		os.Exit(0)
	}

	if issueSessionFlag {
		if emailParam == "" {
			log.Fatalf("-issue-session requires -email")
		}
		session, err := issueSession(ctx, targetDSN, emailParam, testPassword)
		if err != nil {
			log.Fatalf("issuing session: %v", err)
		}
		encoded, err := encodeIssuedSession(session)
		if err != nil {
			log.Fatalf("encoding issued session: %v", err)
		}
		fmt.Printf("%s", encoded)
		os.Exit(0)
	}

	quotedTargetDB, err := e2esafety.QuoteIdentifier(targetDB)
	if err != nil {
		log.Fatalf("invalid target database identifier %q: %v", targetDB, err)
	}

	if dropOnly {
		adminPool, err := pgxpool.New(ctx, adminDSN)
		if err != nil {
			log.Fatalf("connecting to admin db for drop: %v", err)
		}
		_, _ = adminPool.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()", targetDB)
		_, err = adminPool.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s", quotedTargetDB))
		adminPool.Close()
		if err != nil {
			log.Fatalf("dropping target db %s: %v", targetDB, err)
		}
		log.Printf("e2e database %s dropped successfully", targetDB)
		os.Exit(0)
	}

	adminPool, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		log.Fatalf("connecting to admin db: %v", err)
	}
	_, _ = adminPool.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()", targetDB)
	_, _ = adminPool.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s", quotedTargetDB))
	_, err = adminPool.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", quotedTargetDB))
	adminPool.Close()
	if err != nil {
		log.Fatalf("creating target db %s: %v", targetDB, err)
	}

	mig, err := migrate.New(migrationsSource, targetDSN)
	if err != nil {
		log.Fatalf("opening migrate instance: %v", err)
	}
	if err := mig.Up(); err != nil && err != migrate.ErrNoChange {
		mig.Close()
		log.Fatalf("applying migrations: %v", err)
	}
	mig.Close()

	pool, err := pgxpool.New(ctx, targetDSN)
	if err != nil {
		log.Fatalf("connecting to seeded db: %v", err)
	}
	defer pool.Close()
	if err := seedFixtures(ctx, pool, set); err != nil {
		log.Fatalf("seeding fixtures: %v", err)
	}
	log.Printf("e2e database %s seeding completed successfully", targetDB)
	os.Exit(0)
}

// seedFixtures creates the seeded accounts, all with the throwaway fixture
// password, and the content of one data set, in one transaction.
func seedFixtures(ctx context.Context, pool *pgxpool.Pool, set string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	passwordHash, err := identity.HashPassword(testPassword)
	if err != nil {
		return fmt.Errorf("hashing password: %w", err)
	}
	now := time.Now().UTC()
	for _, account := range []struct {
		id, email, role, displayName, credential string
	}{
		{seededAdminID, seededAdminEmail, "ADMIN", "مشرف الموقع", "ACTIVE"},
		{seededBootstrapAdminID, seededBootstrapAdminKey, "ADMIN", "المشرف الأول", "CHANGE_REQUIRED"},
		{seededStudentID, seededStudentEmail, "STUDENT", "طالب العلم", "ACTIVE"},
	} {
		if _, err := tx.Exec(ctx, `
			INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at)
			VALUES ($1, $2, $2, $3, 'ACTIVE', $4, $5)
		`, account.id, account.email, account.role, account.displayName, now); err != nil {
			return fmt.Errorf("insert account %s: %w", account.email, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO password_credentials (account_id, password_hash, state)
			VALUES ($1, $2, $3)
		`, account.id, passwordHash.Expose(), account.credential); err != nil {
			return fmt.Errorf("insert credential %s: %w", account.email, err)
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO admin_entries (email, status, account_id, added_by, activated_at)
		SELECT normalized_email, 'active', id, id, now() FROM accounts WHERE role = 'ADMIN'`); err != nil {
		return fmt.Errorf("insert admins list: %w", err)
	}
	seed := seedContent
	if set == publicSeed {
		seed = seedPublicContent
	}
	if err := seed(ctx, tx); err != nil {
		return fmt.Errorf("seeding content: %w", err)
	}
	if err := seedExams(ctx, tx, set); err != nil {
		return fmt.Errorf("seeding the exams: %w", err)
	}
	if err := seedStudents(ctx, tx, passwordHash.Expose(), now); err != nil {
		return fmt.Errorf("seeding the students: %w", err)
	}
	if err := seedTries(ctx, tx, set); err != nil {
		return fmt.Errorf("seeding the attempts: %w", err)
	}
	// As migration 0004 says of every lesson that an admin made.
	if _, err := tx.Exec(ctx, `UPDATE items SET locally_edited = true`); err != nil {
		return fmt.Errorf("marking the lessons made by hand: %w", err)
	}
	if set == youTubeSeed {
		if err := seedYouTube(ctx, tx); err != nil {
			return fmt.Errorf("seeding content: %w", err)
		}
	}
	// The run's YouTube does not have the videos of the seed. The worker would
	// call them missing and hide their lessons in the middle of a run, so they
	// are looked at already, and never due.
	if _, err := tx.Exec(ctx, `
		INSERT INTO youtube_videos (youtube_video_id, checked_at, check_next_at)
		SELECT DISTINCT youtube_video_id, timestamptz '2100-01-01', timestamptz '2100-01-01' FROM items WHERE youtube_video_id IS NOT NULL
		ON CONFLICT DO NOTHING`); err != nil {
		return fmt.Errorf("seeding what is known of the videos: %w", err)
	}
	return tx.Commit(ctx)
}
