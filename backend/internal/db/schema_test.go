//go:build integration

package db

import (
	"context"
	"strings"
	"testing"
)

// TestBaselineTables holds 0001_baseline to data-model.md: exactly the kept
// tables exist, and an account's role can only be admin or student (BR-A6).
func TestBaselineTables(t *testing.T) {
	freshDatabase(t)
	pool := openPool(t)
	m := openMigrator(t)
	if err := m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}

	if got := publicTables(t, pool); strings.Join(got, ",") != strings.Join(BaselineTables, ",") {
		t.Fatalf("baseline tables = %v\nwant %v", got, BaselineTables)
	}

	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	var roles string
	if err := pool.QueryRow(ctx,
		`SELECT string_agg(enumlabel, ',' ORDER BY enumsortorder)
		   FROM pg_enum WHERE enumtypid = 'account_role'::regtype`,
	).Scan(&roles); err != nil {
		t.Fatalf("reading the account role type: %v", err)
	}
	if roles != "STUDENT,ADMIN" {
		t.Fatalf("account roles = %q, want only STUDENT and ADMIN", roles)
	}

	for _, role := range []string{"STUDENT", "ADMIN"} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO accounts (normalized_email, email, role, status, display_name)
			 VALUES ($1, $1, $2::account_role, 'ACTIVE', 'Role Check')`,
			strings.ToLower(role)+"@example.com", role,
		); err != nil {
			t.Fatalf("storing role %s: %v", role, err)
		}
	}
	for _, role := range []string{"INSTRUCTOR", "STAFF", "SUPERUSER", "admin2"} {
		assertStatementFails(t, pool, ctx,
			`INSERT INTO accounts (normalized_email, email, role, status, display_name)
			 VALUES ($1, $1, $2::account_role, 'ACTIVE', 'Role Check')`,
			"refused-"+strings.ToLower(role)+"@example.com", role,
		)
	}
}

// TestBaselineVersionIsTheWholeSupportedRange keeps the schema constants and
// the migration files in step: one baseline, and this build serves only it.
func TestBaselineVersionIsTheWholeSupportedRange(t *testing.T) {
	if MinSchemaVersion != BaselineSchemaVersion || MaxSchemaVersion != BaselineSchemaVersion ||
		APIRequiredSchemaVersion != BaselineSchemaVersion {
		t.Fatalf("schema range = %d..%d (API %d), want only the baseline %d",
			MinSchemaVersion, MaxSchemaVersion, APIRequiredSchemaVersion, BaselineSchemaVersion)
	}
}
