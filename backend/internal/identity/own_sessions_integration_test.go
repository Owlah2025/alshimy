//go:build integration

package identity

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestOwnSessionsAreOnlyTheOnesThatStillWork(t *testing.T) {
	ctx := context.Background()
	pool := admissionPool(t)
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	mine := insertSessionAccount(t, pool, "mine@example.com", StatusActive, true)
	insertSessionAccount(t, pool, "other@example.com", StatusActive, true)

	earlier := loginSession(t, sessionRepository(t, pool, now.Add(-time.Hour)), "mine@example.com")
	repository := sessionRepository(t, pool, now)
	latest := loginSession(t, repository, "mine@example.com")
	loginSession(t, repository, "other@example.com")

	// One more session for each reason a session stops working.
	for name, change := range map[string]string{
		"ended":              `state = 'REVOKED', revoked_at = now(), revocation_reason = 'LOGOUT'`,
		"unused for long":    `idle_expires_at = authenticated_at + interval '1 minute'`,
		"past its last hour": `idle_expires_at = authenticated_at + interval '1 minute', absolute_expires_at = authenticated_at + interval '1 minute'`,
		"of an older epoch":  `admitted_epoch = admitted_epoch + 1`,
	} {
		grant := loginSession(t, sessionRepository(t, pool, now.Add(-30*time.Minute)), "mine@example.com")
		if _, err := pool.Exec(ctx, `UPDATE sessions SET `+change+` WHERE id = $1::uuid`, grant.Session.SessionID); err != nil {
			t.Fatalf("making a session %s: %v", name, err)
		}
		if _, err := repository.Resolve(ctx, SessionResolutionRequest{
			CredentialDigest: DigestToken(grant.Credential.Expose()), UseKind: UseReadOnly,
		}); !errors.Is(err, ErrAuthenticationRequired) {
			t.Fatalf("the session %s still works, so it proves nothing: %v", name, err)
		}
	}

	listed, err := repository.ListOwn(ctx, mine)
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	if len(listed) != 2 || listed[0].ID != latest.Session.SessionID || listed[1].ID != earlier.Session.SessionID {
		t.Fatalf("listed %+v, want the two working sessions, newest first", listed)
	}
	if !listed[0].SignedInAt.Equal(now) || !listed[0].LastUsedAt.Equal(now) ||
		!listed[0].EndsAt.Equal(latest.Session.IdleExpiresAt) {
		t.Fatalf("times of the newest = %+v", listed[0])
	}
}

// Work moves the end for lack of use, and never past the absolute end.
func TestWorkKeepsASessionOpenUntilItsAbsoluteEnd(t *testing.T) {
	ctx := context.Background()
	pool := admissionPool(t)
	start := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	mine := insertSessionAccount(t, pool, "mine@example.com", StatusActive, true)
	grant := loginSession(t, sessionRepository(t, pool, start), "mine@example.com")
	idle, absolute := grant.Session.IdleExpiresAt.Sub(start), grant.Session.AbsoluteExpiresAt
	ask := func(at time.Time, activity bool) error {
		_, err := sessionRepository(t, pool, at).Resolve(ctx, SessionResolutionRequest{
			CredentialDigest: DigestToken(grant.Credential.Expose()), UseKind: UseReadOnly, Activity: activity,
		})
		return err
	}
	at, end := start, grant.Session.IdleExpiresAt
	for at.Add(idle * 3 / 4).Before(absolute) {
		at = at.Add(idle * 3 / 4)
		// A page that asks by itself a moment earlier must not hide the work.
		if err := ask(at.Add(-time.Second), false); err != nil {
			t.Fatalf("asking at %s: %v", at, err)
		}
		if err := ask(at, true); err != nil {
			t.Fatalf("working at %s: %v", at, err)
		}
		end = minTime(at.Add(idle), absolute)
		listed, err := sessionRepository(t, pool, at).ListOwn(ctx, mine)
		if err != nil || len(listed) != 1 || !listed[0].EndsAt.Equal(end) {
			t.Fatalf("at %s: %+v, %v, want the end %s", at, listed, err, end)
		}
	}
	if !end.Equal(absolute) {
		t.Fatalf("the last end is %s, want the absolute end %s", end, absolute)
	}
	if err := ask(absolute, true); !errors.Is(err, ErrAuthenticationRequired) {
		t.Fatalf("work at the absolute end = %v, want ErrAuthenticationRequired", err)
	}
}

func TestWorkAfterTheEndOpensNothingAgain(t *testing.T) {
	ctx := context.Background()
	pool := admissionPool(t)
	start := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	insertSessionAccount(t, pool, "mine@example.com", StatusActive, true)
	grant := loginSession(t, sessionRepository(t, pool, start), "mine@example.com")
	for range 2 {
		if _, err := sessionRepository(t, pool, grant.Session.IdleExpiresAt).Resolve(ctx, SessionResolutionRequest{
			CredentialDigest: DigestToken(grant.Credential.Expose()), UseKind: UseReadOnly, Activity: true,
		}); !errors.Is(err, ErrAuthenticationRequired) {
			t.Fatalf("work after the end = %v, want ErrAuthenticationRequired", err)
		}
	}
}

// The list says when a session was last used. A request that is no activity changes nothing else.
func TestUsingASessionIsNotedAndDoesNotLengthenIt(t *testing.T) {
	ctx := context.Background()
	pool := admissionPool(t)
	start := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	mine := insertSessionAccount(t, pool, "mine@example.com", StatusActive, true)
	grant := loginSession(t, sessionRepository(t, pool, start), "mine@example.com")
	for _, step := range []struct{ after, noted time.Duration }{
		{30 * time.Second, 0},
		{10 * time.Minute, 10 * time.Minute},
		{10*time.Minute + 59*time.Second, 10 * time.Minute},
	} {
		repository := sessionRepository(t, pool, start.Add(step.after))
		if _, err := repository.Resolve(ctx, SessionResolutionRequest{
			CredentialDigest: DigestToken(grant.Credential.Expose()), UseKind: UseReadOnly,
		}); err != nil {
			t.Fatalf("using the session after %s: %v", step.after, err)
		}
		listed, err := repository.ListOwn(ctx, mine)
		if err != nil || len(listed) != 1 {
			t.Fatalf("listing after %s = %+v, %v", step.after, listed, err)
		}
		if !listed[0].LastUsedAt.Equal(start.Add(step.noted)) || !listed[0].EndsAt.Equal(grant.Session.IdleExpiresAt) {
			t.Fatalf("after %s: %+v, want last use %s after the start and the same end", step.after, listed[0], step.noted)
		}
	}
}

func TestLogoutAllEndsEverySessionOfOneAccountAndIsRecordedOnce(t *testing.T) {
	ctx := context.Background()
	pool := admissionPool(t)
	repository := sessionRepository(t, pool, time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC))
	mine := insertSessionAccount(t, pool, "mine@example.com", StatusActive, true)
	insertSessionAccount(t, pool, "other@example.com", StatusActive, true)
	here := loginSession(t, repository, "mine@example.com")
	there := loginSession(t, repository, "mine@example.com")
	other := loginSession(t, repository, "other@example.com")

	forged := mutationFor(here, "request-forged")
	forged.CSRFDigest = mutationFor(there, "").CSRFDigest
	if err := repository.LogoutAll(ctx, forged); !errors.Is(err, ErrSessionCSRFFailed) {
		t.Fatalf("another session's token = %v, want ErrSessionCSRFFailed", err)
	}
	if err := repository.LogoutAll(ctx, mutationFor(here, "request-end-all")); err != nil {
		t.Fatalf("ending all: %v", err)
	}
	for name, grant := range map[string]SessionGrant{"this one": here, "the other device": there} {
		if err := repository.LogoutAll(ctx, mutationFor(grant, "again")); !errors.Is(err, ErrAuthenticationRequired) {
			t.Fatalf("%s after the end = %v, want ErrAuthenticationRequired", name, err)
		}
	}
	if _, err := repository.Resolve(ctx, SessionResolutionRequest{
		CredentialDigest: DigestToken(other.Credential.Expose()), UseKind: UseReadOnly,
	}); err != nil {
		t.Fatalf("another account's session ended too: %v", err)
	}

	var ended, events, recorded int
	var correlation string
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM sessions
		         WHERE account_id = $1::uuid AND state = 'REVOKED' AND revocation_reason = 'LOGOUT_ALL'),
		       count(*), max((metadata->>'sessions_ended')::int), max(correlation_id)
		  FROM audit_events
		 WHERE action = 'SESSIONS_REVOKED_BY_OWNER' AND actor_account_id = $1::uuid
		   AND target_type = 'ACCOUNT' AND target_id = $1::text`, mine).Scan(&ended, &events, &recorded, &correlation); err != nil {
		t.Fatalf("reading the evidence: %v", err)
	}
	if ended != 2 || events != 1 || recorded != 2 || correlation != "request-end-all" {
		t.Fatalf("ended %d sessions, %d events saying %d by %q; want 2, 1, 2, request-end-all", ended, events, recorded, correlation)
	}
}
