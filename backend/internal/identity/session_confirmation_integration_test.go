//go:build integration

package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

// FR-012, FR-043: the password once more makes the session count as fresh, for
// ten minutes, and makes it no longer.
func TestConfirmingASession(t *testing.T) {
	pool := admissionPool(t)
	ctx := context.Background()
	start := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	insertSessionAccount(t, pool, "student@example.com", StatusActive, true)
	other := insertSessionAccount(t, pool, "other@example.com", StatusActive, true)
	grant := loginSession(t, sessionRepository(t, pool, start), "student@example.com")
	elsewhere := loginSession(t, sessionRepository(t, pool, start), "student@example.com")

	type row struct {
		confirmed      *time.Time
		idle, absolute time.Time
	}
	stored := func(session string) row {
		t.Helper()
		var got row
		if err := pool.QueryRow(ctx, `SELECT reauthenticated_at, idle_expires_at, absolute_expires_at FROM sessions WHERE id = $1::uuid`,
			session).Scan(&got.confirmed, &got.idle, &got.absolute); err != nil {
			t.Fatal(err)
		}
		return got
	}
	confirm := func(at time.Time, grant SessionGrant, password string) error {
		return sessionRepository(t, pool, at).Confirm(ctx, SessionConfirmation{
			SessionMutation: mutationFor(grant, "request-confirm"), Password: config.NewSecret(password),
		})
	}
	before := stored(grant.Session.SessionID)
	later := start.Add(time.Hour)

	if err := confirm(later, grant, "not the password 9"); !errors.Is(err, ErrAuthenticationFailed) {
		t.Fatalf("a wrong password: %v", err)
	}
	if got := stored(grant.Session.SessionID); got.confirmed != nil {
		t.Fatalf("a wrong password confirmed the session at %v", got.confirmed)
	}
	if err := confirm(later, grant, sessionTestPassword); err != nil {
		t.Fatalf("the right password: %v", err)
	}
	after := stored(grant.Session.SessionID)
	if after.confirmed == nil || !after.confirmed.Equal(later) || !after.idle.Equal(before.idle) || !after.absolute.Equal(before.absolute) {
		t.Fatalf("after confirming %+v, before %+v", after, before)
	}
	if got := stored(elsewhere.Session.SessionID); got.confirmed != nil {
		t.Error("another device was confirmed along with it")
	}

	fresh := func(at time.Time, session AuthenticatedSession) error {
		return CheckRecentAuthentication(Session{
			AuthenticatedAt: session.AuthenticatedAt, ReauthenticatedAt: session.ReauthenticatedAt,
		}, sessionTestSettings(t).GeneralRecentAuthWindow(), at)
	}
	// A renewed session keeps it, and ten minutes later it is over.
	renewed, err := sessionRepository(t, pool, later.Add(time.Minute)).Renew(ctx, mutationFor(grant, "request-renew"))
	if err != nil {
		t.Fatal(err)
	}
	if err := fresh(later.Add(9*time.Minute), renewed.Session); err != nil {
		t.Errorf("nine minutes later, after a renewal: %v", err)
	}
	if err := fresh(later.Add(11*time.Minute), renewed.Session); !errors.Is(err, ErrRecentAuthRequired) {
		t.Errorf("eleven minutes later: %v", err)
	}

	// The form token of another session, an ended session, a stopped account.
	crossed := mutationFor(renewed, "request-crossed")
	crossed.CSRFDigest = mutationFor(elsewhere, "").CSRFDigest
	if err := sessionRepository(t, pool, later).Confirm(ctx, SessionConfirmation{
		SessionMutation: crossed, Password: config.NewSecret(sessionTestPassword),
	}); !errors.Is(err, ErrSessionCSRFFailed) {
		t.Errorf("another session's token: %v", err)
	}
	if err := confirm(before.absolute.Add(time.Second), elsewhere, sessionTestPassword); !errors.Is(err, ErrAuthenticationRequired) {
		t.Errorf("an ended session: %v", err)
	}
	stranger := loginSession(t, sessionRepository(t, pool, start), "other@example.com")
	if _, err := pool.Exec(ctx, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, other); err != nil {
		t.Fatal(err)
	}
	if err := confirm(start, stranger, sessionTestPassword); !errors.Is(err, ErrAuthenticationRequired) {
		t.Errorf("a stopped account: %v", err)
	}
}
