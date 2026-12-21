//go:build integration

package identity

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func listPending(t *testing.T, pool *pgxpool.Pool, email string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO admin_entries (email, status) VALUES ($1, 'pending')`, email); err != nil {
		t.Fatalf("listing a pending admin: %v", err)
	}
}

func assertPromoted(t *testing.T, pool *pgxpool.Pool, accountID string, want bool) {
	t.Helper()
	var role, status string
	var linked bool
	var activations int
	if err := pool.QueryRow(context.Background(), `
		SELECT a.role::text, e.status, e.account_id IS NOT DISTINCT FROM a.id,
		       (SELECT count(*) FROM audit_events WHERE action = 'ADMIN_ACTIVATED' AND module = 'SETTINGS')
		  FROM accounts a, admin_entries e WHERE a.id = $1::uuid`, accountID,
	).Scan(&role, &status, &linked, &activations); err != nil {
		t.Fatalf("reading the promotion: %v", err)
	}
	promoted := role == "ADMIN" && status == "active" && linked && activations == 1
	untouched := role == "STUDENT" && status == "pending" && !linked && activations == 0
	if (want && !promoted) || (!want && !untouched) {
		t.Fatalf("role %s, entry %s linked=%v, %d activation events; want promoted=%v", role, status, linked, activations, want)
	}
}

// BR-A6: the owner of a listed address becomes an admin when they prove it by
// signing up, and the session they get is an admin's.
func TestSignUpWithAListedEmailBecomesAdminOnlyOnceVerified(t *testing.T) {
	pool := admissionPool(t)
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	service := admissionService(t, pool, now, 0x44)
	registration := studentRegistration()
	normalized, err := NormalizeEmail(registration.Email)
	if err != nil {
		t.Fatal(err)
	}
	listPending(t, pool, normalized)

	// Registering proves nothing: anyone can type another person's address.
	challenge := mustRegister(t, service, registration)
	accountID := onlyAccountID(t, pool)
	assertPromoted(t, pool, accountID, false)
	if _, err := service.VerifyEmailOTP(context.Background(), challenge.ChallengeID, "000000", "request-wrong"); err == nil {
		t.Fatal("a wrong code was accepted")
	}
	assertPromoted(t, pool, accountID, false)

	grant, err := service.VerifyEmailOTP(context.Background(), challenge.ChallengeID, deterministicCode(0x44, 0), "request-verify")
	if err != nil {
		t.Fatalf("verifying: %v", err)
	}
	assertPromoted(t, pool, accountID, true)
	if grant.Session.Role != RoleAdmin {
		t.Fatalf("granted role = %q, want ADMIN", grant.Session.Role)
	}
}

func TestSignInWithAListedEmailBecomesAdmin(t *testing.T) {
	pool := admissionPool(t)
	now := time.Now().UTC()
	repository := sessionRepository(t, pool, now)
	accountID := insertSessionAccount(t, pool, "listed@example.com", StatusActive, true)
	insertSessionAccount(t, pool, "other@example.com", StatusActive, true)
	listPending(t, pool, "listed@example.com")

	if grant := loginSession(t, repository, "other@example.com"); grant.Session.Role != RoleStudent {
		t.Fatalf("an unlisted student signed in as %s", grant.Session.Role)
	}
	assertPromoted(t, pool, accountID, false)

	grant := loginSession(t, repository, "listed@example.com")
	assertPromoted(t, pool, accountID, true)
	if grant.Session.Role != RoleAdmin {
		t.Fatalf("granted role = %q, want ADMIN", grant.Session.Role)
	}
	if want := now.Add(repository.window(RoleAdmin).AbsoluteExpiry()); !grant.Session.AbsoluteExpiresAt.Equal(want) {
		t.Fatalf("the session ends at %s, want the admin limit %s", grant.Session.AbsoluteExpiresAt, want)
	}
	if again := loginSession(t, repository, "listed@example.com"); again.Session.Role != RoleAdmin {
		t.Fatalf("second sign-in as %s", again.Session.Role)
	}
	assertPromoted(t, pool, accountID, true)
}
