package db

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The schema versions this build can serve.
//
// alshimy.com starts from one baseline migration (0001_baseline, spec 001).
// A range is kept rather than a single number because later schema changes
// are staged as expand → migrate → cutover → contract: during a rollout the
// old and new application versions both run against the expanded schema.
const (
	// BaselineSchemaVersion is 0001_baseline: accounts and sessions, email
	// codes, audit, outbox, transactional email and the media pipeline.
	BaselineSchemaVersion = 1
	// ContentSchemaVersion is 0002_content (spec 002): categories, item types,
	// series, items and attachments, site settings, the admins list, and the
	// media kinds, public copy and duration the content admin uses.
	ContentSchemaVersion = 2
	// PublicSiteSchemaVersion is 0003_public_site (spec 003): the two views
	// that define what is public, the search columns, the weekly schedule and
	// four site settings.
	PublicSiteSchemaVersion = 3
	// YouTubeSchemaVersion is 0004_youtube (spec 004): the memory of imported
	// playlists, the lengths of videos, the live stream and announcements.
	YouTubeSchemaVersion = 4
	// OwnVideoSchemaVersion is 0005_ownvideo (spec 005): the film of a lesson
	// and the one on its way, the public address of a film and its sound.
	OwnVideoSchemaVersion = 5
	// QuestionsSchemaVersion is 0006_questions (spec 006): questions, answers and
	// their deliveries, the view of the published ones, recorded answers, and the
	// tables of the dashboard.
	QuestionsSchemaVersion = 6
	// AccountsExamsSchemaVersion is 0007_accounts_exams (spec 007): forms that wait
	// for their emailed code, deleted accounts, listening on several devices, exams
	// with their versions, attempts and results, and the view of the published ones.
	AccountsExamsSchemaVersion = 7

	MinSchemaVersion = BaselineSchemaVersion
	// APIRequiredSchemaVersion is the readiness floor for the API and worker.
	// Migration tooling and readiness share this authority. The API and the
	// worker read and write the tables of 0007.
	APIRequiredSchemaVersion = AccountsExamsSchemaVersion
	MaxSchemaVersion         = AccountsExamsSchemaVersion
)

// BaselineTables is the exact table list of 0001_baseline (data-model.md),
// sorted by name. TestBaselineTables holds the migration to it.
var BaselineTables = []string{
	"accounts",
	"audit_events",
	"bootstrap_operations",
	"identity_action_secrets",
	"identity_security_events",
	"media_asset_versions",
	"media_assets",
	"media_auto_enhancement_recovery",
	"media_callback_receipts",
	"media_copy_jobs",
	"media_outbox_dispatches",
	"media_thumbnail_cleanup",
	"media_thumbnail_variants",
	"outbox_events",
	"outbox_protected_payloads",
	"password_credentials",
	"processing_attempts",
	"scan_attempts",
	"session_credentials",
	"sessions",
	"transactional_email_activation",
	"transactional_email_attempts",
	"transactional_email_deliveries",
	"upload_intents",
	"validation_attempts",
	"video_renditions",
}

// ContentTables are the tables 0002_content adds, sorted by name.
var ContentTables = []string{
	"admin_entries",
	"categories",
	"item_attachments",
	"item_types",
	"items",
	"series",
	"site_settings",
}

// PublicSiteTables are the tables 0003_public_site adds, sorted by name. Its
// views are not tables and are not listed.
var PublicSiteTables = []string{
	"schedule_entries",
}

// YouTubeTables are the tables 0004_youtube adds, sorted by name.
var YouTubeTables = []string{
	"live_overrides",
	"promos",
	"series_videos",
	"youtube_live",
	"youtube_usage",
	"youtube_videos",
}

// QuestionTables are the tables 0006_questions adds, sorted by name. Its view
// is not a table and is not listed.
var QuestionTables = []string{
	"answer_deliveries",
	"answers",
	"play_counts",
	"public_voice_copies",
	"question_counters",
	"questions",
	"service_checks",
}

// AccountsExamsTables are the tables 0007_accounts_exams adds, sorted by name. Its
// view is not a table and is not listed.
var AccountsExamsTables = []string{
	"attempt_answers",
	"email_code_requests",
	"email_codes",
	"exam_attempts",
	"exam_notices",
	"exam_versions",
	"exams",
	"listening_progress",
}

// AllTables is every table at MaxSchemaVersion, sorted by name.
func AllTables() []string {
	tables := append(append([]string(nil), BaselineTables...), ContentTables...)
	tables = append(tables, PublicSiteTables...)
	tables = append(tables, YouTubeTables...)
	tables = append(tables, QuestionTables...)
	tables = append(tables, AccountsExamsTables...)
	sort.Strings(tables)
	return tables
}

// schemaMigrationsTable is golang-migrate's bookkeeping table. cmd/migrate
// writes it; the application only reads it.
const schemaMigrationsTable = "schema_migrations"

var (
	// ErrSchemaMissing means migrations have never run against this database.
	ErrSchemaMissing = errors.New("schema is not initialized")
	// ErrSchemaDirty means a migration failed partway. The database is in an
	// unknown state and an operator must resolve it; serving traffic against
	// it risks acting on a half-applied shape.
	ErrSchemaDirty = errors.New("schema is dirty from a failed migration")
	// ErrSchemaIncompatible means the database is outside the range this build
	// supports.
	ErrSchemaIncompatible = errors.New("schema version is not supported by this build")
)

// SchemaState is what the bookkeeping table currently reports.
type SchemaState struct {
	Version int64
	Dirty   bool
}

// Ping proves the pool can execute a statement, not merely that a TCP
// connection opened. It is deliberately the cheapest possible query: a probe
// must never become load.
func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	var one int
	if err := pool.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
		return fmt.Errorf("executing readiness query: %w", err)
	}
	return nil
}

// ReadSchemaState reads the migration marker through the normal application
// pool.
func ReadSchemaState(ctx context.Context, pool *pgxpool.Pool) (SchemaState, error) {
	var s SchemaState
	err := pool.QueryRow(ctx,
		"SELECT version, dirty FROM "+schemaMigrationsTable+" ORDER BY version DESC LIMIT 1",
	).Scan(&s.Version, &s.Dirty)

	if errors.Is(err, pgx.ErrNoRows) {
		return SchemaState{}, ErrSchemaMissing
	}
	if err != nil {
		// An absent table is the same operational situation as an empty one:
		// this database has not been migrated.
		return SchemaState{}, fmt.Errorf("%w: %v", ErrSchemaMissing, err)
	}
	return s, nil
}

// CheckSchema reports whether this build may serve traffic against the
// database's current schema.
//
// It fails closed: a missing marker, a dirty marker, or a version outside the
// supported range all mean not ready. Readiness is the right place to enforce
// this — the process starts, so an operator can reach its logs, but it
// receives no traffic until the schema is one this build understands.
func CheckSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return CheckSchemaAtLeast(ctx, pool, MinSchemaVersion)
}

// CheckSchemaAtLeast applies the build's supported range plus the migration
// floor required by the capabilities this process has actually enabled.
//
// Keeping the floor at composition avoids reporting ready against a database
// that is globally supported but lacks an enabled route's tables.
func CheckSchemaAtLeast(
	ctx context.Context,
	pool *pgxpool.Pool,
	requiredMinimum int64,
) error {
	if requiredMinimum < MinSchemaVersion || requiredMinimum > MaxSchemaVersion {
		return fmt.Errorf("%w: required minimum %d is outside build range %d..%d",
			ErrSchemaIncompatible, requiredMinimum, MinSchemaVersion, MaxSchemaVersion)
	}
	state, err := ReadSchemaState(ctx, pool)
	if err != nil {
		return err
	}
	if state.Dirty {
		return fmt.Errorf("%w: version %d", ErrSchemaDirty, state.Version)
	}
	if state.Version < requiredMinimum || state.Version > MaxSchemaVersion {
		return fmt.Errorf("%w: found %d, this build supports %d..%d",
			ErrSchemaIncompatible, state.Version, requiredMinimum, MaxSchemaVersion)
	}
	return nil
}
