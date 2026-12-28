//go:build !production

// The e2e seeder: a test-only tool built with `go test -c` and driven by
// frontend/e2e/global-setup.ts. It recreates one disposable database, applies
// the baseline migration and seeds the accounts the browser journeys sign in
// as. It also answers a few read-only questions and issues sessions through the
// real session repository, so suites need not drive the login form each time.
package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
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

	"github.com/Owlah2025/alshimy/backend/internal/config"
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
	var queryEmailVerificationToken bool
	var queryCredentialState bool
	var emailParam string
	var questionCode, questionState string
	flag.StringVar(&dbName, "dbname", "", "Target database name")
	flag.BoolVar(&dropOnly, "drop", false, "Drop target database and exit")
	flag.BoolVar(&queryEmailVerificationToken, "query-email-verification-token", false, "Emit the emailed verification code and Account ID for a registered student")
	flag.BoolVar(&queryCredentialState, "query-credential-state", false, "Emit the password credential state for an Account, so a browser journey can assert CHANGE_REQUIRED cleared without writing SQL")
	flag.BoolVar(&issueSessionFlag, "issue-session", false, "Issue a production-valid session for a seeded Account and emit its cookie and CSRF token")
	flag.StringVar(&emailParam, "email", "", "Account email for a query or session issuance")
	flag.StringVar(&questionCode, "move-question", "", "Code of a question to bring into the state of -to")
	flag.StringVar(&questionState, "to", "", "What happened to the question: see questionStates")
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

	if queryEmailVerificationToken {
		if emailParam == "" {
			log.Fatalf("-query-email-verification-token requires -email flag")
		}
		targetPool, err := pgxpool.New(ctx, targetDSN)
		if err != nil {
			log.Fatalf("connecting to target db for email verification token query: %v", err)
		}
		accountID, token, err := queryEmailVerificationTokenFromOutbox(ctx, targetPool, emailParam)
		targetPool.Close()
		if err != nil {
			log.Fatalf("reading email verification token: %v", err)
		}
		encoded, err := json.Marshal(map[string]string{
			"account_id":        accountID,
			"verification_code": token,
		})
		if err != nil {
			log.Fatalf("encoding email verification result: %v", err)
		}
		fmt.Printf("%s", encoded)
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

// queryEmailVerificationTokenFromOutbox returns the Account and the emailed
// verification code for a registered Student.
//
// The code cannot be read from `identity_action_secrets`: what is stored there
// is a keyed HMAC over a server-held pepper, precisely so that a database copy
// is not an offline dictionary over the million six-digit values. The outbox's
// protected payload is the only place the plaintext exists, it is AES-GCM
// encrypted at rest, and this is the same ciphertext the dispatcher opens to
// send the message — so a fixture reading it is reading what the Student was
// actually sent.
func queryEmailVerificationTokenFromOutbox(ctx context.Context, targetPool *pgxpool.Pool, email string) (string, string, error) {
	var accountID string
	if err := targetPool.QueryRow(
		ctx,
		`SELECT id::text FROM accounts WHERE normalized_email = lower(btrim($1))`,
		email,
	).Scan(&accountID); err != nil {
		return "", "", fmt.Errorf("resolving registered Account: %w", err)
	}
	token, err := queryVerificationTokenFromOutbox(
		ctx,
		targetPool,
		accountID,
		"identity.email_verification_code_requested",
	)
	if err != nil {
		return "", "", err
	}
	return accountID, token, nil
}

func queryVerificationTokenFromOutbox(
	ctx context.Context,
	targetPool *pgxpool.Pool,
	aggregateID string,
	eventTypeFilter string,
) (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", fmt.Errorf("loading config: %w", err)
	}

	admissionCfg := cfg.Admission()
	key := []byte(admissionCfg.ProtectedPayloadKey().Expose())

	var keyVersion string
	var nonce, ciphertext []byte
	var eventID, eventType, sourceModule, aggType, aggID string
	var schemaVer, aggRev int

	err = targetPool.QueryRow(ctx, `
		SELECT oe.id::text, oe.event_type, oe.schema_version, oe.source_module,
		       oe.aggregate_type, oe.aggregate_id::text, oe.aggregate_revision,
		       opp.key_version, opp.nonce, opp.ciphertext
		FROM outbox_events oe
		JOIN outbox_protected_payloads opp ON opp.event_id = oe.id
		WHERE oe.aggregate_id = $1 AND oe.event_type = $2
		ORDER BY oe.occurred_at DESC
		LIMIT 1
	`, aggregateID, eventTypeFilter).Scan(
		&eventID, &eventType, &schemaVer, &sourceModule,
		&aggType, &aggID, &aggRev,
		&keyVersion, &nonce, &ciphertext,
	)
	if err != nil {
		return "", fmt.Errorf("querying outbox protected payload: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("aead: %w", err)
	}

	aad, err := json.Marshal(struct {
		ID                string `json:"id"`
		Type              string `json:"type"`
		SchemaVersion     int    `json:"schema_version"`
		SourceModule      string `json:"source_module"`
		AggregateType     string `json:"aggregate_type"`
		AggregateID       string `json:"aggregate_id"`
		AggregateRevision int    `json:"aggregate_revision"`
	}{
		ID:                eventID,
		Type:              eventType,
		SchemaVersion:     schemaVer,
		SourceModule:      sourceModule,
		AggregateType:     aggType,
		AggregateID:       aggID,
		AggregateRevision: aggRev,
	})
	if err != nil {
		return "", fmt.Errorf("marshaling aad: %w", err)
	}

	plaintext, err := aead.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return "", fmt.Errorf("decrypting payload: %w", err)
	}

	var delivery struct {
		VerificationToken string `json:"verification_token"`
	}
	if err := json.Unmarshal(plaintext, &delivery); err != nil {
		return "", fmt.Errorf("unmarshaling delivery: %w", err)
	}
	return delivery.VerificationToken, nil
}
