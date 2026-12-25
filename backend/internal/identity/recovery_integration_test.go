//go:build integration

package identity

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

func recoveryService(
	t *testing.T,
	pool *pgxpool.Pool,
	now time.Time,
	randomByte byte,
) *RecoveryService {
	t.Helper()
	return recoveryServiceScreening(t, pool, now, randomByte, clearCompromisedSource())
}

func recoveryServiceScreening(t *testing.T, pool *pgxpool.Pool, now time.Time, randomByte byte, compromised CompromisedRangeSource) *RecoveryService {
	t.Helper()
	service, err := NewRecoveryService(RecoveryServiceOptions{
		Codes: testCodes(t, pool, now, deterministicCodeSource(randomByte)), Compromised: compromised, ResetTTL: 15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("constructing recovery service: %v", err)
	}
	return service
}

// activeStudent registers and verifies a Student so recovery has an eligible
// Account to act on.
func activeStudent(t *testing.T, pool *pgxpool.Pool, verificationByte byte) {
	t.Helper()
	admission := admissionService(t, pool, time.Now().UTC(), verificationByte)
	challenge := mustRegister(t, admission, studentRegistration())
	if _, err := admission.VerifyEmailOTP(
		context.Background(), challenge.ChallengeID,
		deterministicCode(verificationByte, 0), "request-verify-1",
	); err != nil {
		t.Fatalf("verifying: %v", err)
	}
}

func countSessionFamilies(t *testing.T, pool *pgxpool.Pool, accountID string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM sessions WHERE account_id = $1::uuid`, accountID,
	).Scan(&count); err != nil {
		t.Fatalf("counting session families: %v", err)
	}
	return count
}

func countLiveResetSecrets(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM identity_action_secrets
		  WHERE purpose = 'PASSWORD_RESET'
		    AND consumed_at IS NULL AND superseded_at IS NULL`,
	).Scan(&count)
	if err != nil {
		t.Fatalf("counting live reset secrets: %v", err)
	}
	return count
}

// attemptConsumption runs the lock-then-consume pair the real recovery
// transaction uses. It is exercised through the unexported primitives on
// purpose: exporting a standalone "consume this reset secret" operation would
// create a supported way to burn a reset secret without replacing a password,
// which is precisely the state that strands an Account.
func attemptConsumption(pool *pgxpool.Pool, digest []byte, now time.Time) (bool, error) {
	ctx := context.Background()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	secretID, _, valid, err := lockResetSecret(ctx, tx, digest, now)
	if err != nil {
		return false, err
	}
	if !valid {
		return false, tx.Commit(ctx)
	}
	if err := consumeResetSecret(ctx, tx, secretID, now); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// TestPasswordResetRequestIsUniformAcrossAccountStates: every state of an address
// gets the same answer, and only an account that may sign in gets an email. The code
// alone gives a token; the request gives none.
func TestPasswordResetRequestIsUniformAcrossAccountStates(t *testing.T) {
	const email = "one@example.com"
	for scenario, test := range map[string]struct {
		setup func(d *codeDesk)
		mails int
	}{
		"unknown address": {func(*codeDesk) {}, 0},
		"a form is open":  {func(d *codeDesk) { d.mustAsk(signUpCode, email, place(1)) }, 0},
		"active":          {func(d *codeDesk) { insertSessionAccount(d.T, d.pool, email, StatusActive, true) }, 1},
		"stopped":         {func(d *codeDesk) { insertSessionAccount(d.T, d.pool, email, StatusSuspended, true) }, 0},
		"never proved":    {func(d *codeDesk) { insertSessionAccount(d.T, d.pool, email, StatusActive, false) }, 0},
	} {
		t.Run(scenario, func(t *testing.T) {
			d := newCodeDesk(t, 0)
			d.codes.floor = codeAnswerFloor
			test.setup(d)
			started := time.Now()
			challenge, err := d.ask(resetCode, email, place(2))
			if elapsed := time.Since(started); err != nil || elapsed < codeAnswerFloor {
				t.Fatalf("answered %v after %s", err, elapsed)
			}
			if challenge.MaskedEmail != "on***@e***.com" || challenge.MaximumAttempts != PasswordResetMaxAttempts || challenge.ChallengeID == "" {
				t.Fatalf("answered %+v", challenge)
			}
			if mails := mailsOf(t, d.pool, challenge.ChallengeID); len(mails) != test.mails {
				t.Fatalf("%d emails, want %d", len(mails), test.mails)
			}
			if live := countLiveResetSecrets(t, d.pool); live != 0 {
				t.Fatalf("the request alone gave %d tokens", live)
			}
		})
	}
	d := newCodeDesk(t, 0)
	if _, err := d.ask(resetCode, "not-an-address", place(1)); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("an address no mail can reach was answered %v", err)
	}
}

// FR-006: the token lives 15 minutes from the code, and the password that it sets
// signs in where the old one did.
func TestTheThreeStepsOfANewPassword(t *testing.T) {
	d := newCodeDesk(t, 0)
	insertSessionAccount(t, d.pool, "one@example.com", StatusActive, true)
	complete := func(token string) error {
		return d.recovery.CompletePasswordReset(context.Background(), PasswordResetCompletion{
			Token: token, Password: config.NewSecret("another invented passphrase 91"), RequestID: "request-complete",
		})
	}
	grantFor := func() ResetGrant {
		form := d.mustAsk(resetCode, "one@example.com", place(1))
		grant, err := d.recovery.ProvePasswordReset(context.Background(), form.ChallengeID, d.code(form.ChallengeID), "request-code")
		if err != nil {
			t.Fatal(err)
		}
		if err := d.try(resetCode, form.ChallengeID, d.code(form.ChallengeID)); !errors.Is(err, ErrOTPInvalid) {
			t.Fatalf("a code entered twice = %v", err)
		}
		return grant
	}
	late := grantFor()
	if !late.ExpiresAt.Equal(d.now().Add(15 * time.Minute)) {
		t.Fatalf("the token ends at %s", late.ExpiresAt)
	}
	d.after(15 * time.Minute)
	if err := complete(late.Token.Expose()); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("a token after 15 minutes = %v", err)
	}
	if role := loginRole(t, d.pool, "one@example.com", sessionTestPassword); role != RoleStudent {
		t.Fatalf("the old password signs in as %q after a refusal", role)
	}
	first, second := grantFor(), grantFor()
	d.after(14*time.Minute + 59*time.Second)
	if err := complete(first.Token.Expose()); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("an older token beside a newer one = %v", err)
	}
	if err := complete(second.Token.Expose()); err != nil {
		t.Fatal(err)
	}
	if err := complete(second.Token.Expose()); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("a token used twice = %v", err)
	}
	if n := d.count(`SELECT count(*) FROM sessions WHERE state = 'ACTIVE'`); n != 0 {
		t.Fatalf("%d sessions are alive after a new password", n)
	}
	if role := loginRole(t, d.pool, "one@example.com", sessionTestPassword); role != "" {
		t.Fatalf("the old password signs in as %q", role)
	}
	if role := loginRole(t, d.pool, "one@example.com", "another invented passphrase 91"); role != RoleStudent {
		t.Fatalf("the new password signs in as %q", role)
	}
}

// FR-006: a stopped account stays stopped, whichever step it is stopped at.
func TestAStoppedAccountGetsNoNewPassword(t *testing.T) {
	d := newCodeDesk(t, 0)
	insertSessionAccount(t, d.pool, "one@example.com", StatusActive, true)
	form := d.mustAsk(resetCode, "one@example.com", place(1))
	d.exec(`UPDATE accounts SET status = 'SUSPENDED'`)
	if err := d.try(resetCode, form.ChallengeID, d.code(form.ChallengeID)); !errors.Is(err, ErrOTPInvalid) {
		t.Fatalf("the right code of a stopped account = %v", err)
	}
	if d.count(`SELECT tries FROM email_codes`) != 1 || countLiveResetSecrets(t, d.pool) != 0 {
		t.Fatal("it did not cost a try, or gave a token")
	}
	d.after(time.Minute)
	if _, err := d.again(form.ChallengeID, place(1)); err != nil {
		t.Fatal(err)
	}
	if mails := mailsOf(t, d.pool, form.ChallengeID); len(mails) != 1 {
		t.Fatalf("a stopped account got %d emails", len(mails))
	}
}

// TestConcurrentResetConsumptionHasExactlyOneWinner proves single use under
// real contention rather than under a sequential replay.
func TestConcurrentResetConsumptionHasExactlyOneWinner(t *testing.T) {
	pool := admissionPool(t)
	activeStudent(t, pool, 0x63)
	now := time.Now().UTC()
	service := recoveryService(t, pool, now, 0x71)
	digest, err := DigestActionSecret(issuedResetBearer(t, pool, service))
	if err != nil {
		t.Fatalf("digesting bearer: %v", err)
	}

	const attempts = 6
	var wait sync.WaitGroup
	var mutex sync.Mutex
	winners := 0
	for index := 0; index < attempts; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			won, err := attemptConsumption(pool, digest, now)
			mutex.Lock()
			defer mutex.Unlock()
			if err != nil {
				t.Errorf("concurrent consumption: %v", err)
				return
			}
			if won {
				winners++
			}
		}()
	}
	wait.Wait()

	if winners != 1 {
		t.Fatalf("consumption winners = %d, want exactly 1", winners)
	}
	if live := countLiveResetSecrets(t, pool); live != 0 {
		t.Fatalf("live reset secrets after consumption = %d, want 0", live)
	}
}

// TestResetSecretRefusesExpiredReplayedAndWrongPurpose covers the three ways a
// presented secret must fail closed.
func TestResetSecretRefusesExpiredReplayedAndWrongPurpose(t *testing.T) {
	t.Run("replayed", func(t *testing.T) {
		pool := admissionPool(t)
		activeStudent(t, pool, 0x64)
		now := time.Now().UTC()
		service := recoveryService(t, pool, now, 0x72)
		digest, err := DigestActionSecret(issuedResetBearer(t, pool, service))
		if err != nil {
			t.Fatalf("digesting bearer: %v", err)
		}
		first, err := attemptConsumption(pool, digest, now)
		if err != nil || !first {
			t.Fatalf("first consumption = %v, %v; want true, nil", first, err)
		}
		second, err := attemptConsumption(pool, digest, now)
		if err != nil {
			t.Fatalf("second consumption: %v", err)
		}
		if second {
			t.Fatal("a consumed reset secret was accepted a second time")
		}
	})

	t.Run("expired", func(t *testing.T) {
		pool := admissionPool(t)
		activeStudent(t, pool, 0x65)
		issuedAt := time.Now().UTC()
		service := recoveryService(t, pool, issuedAt, 0x73)
		digest, err := DigestActionSecret(issuedResetBearer(t, pool, service))
		if err != nil {
			t.Fatalf("digesting bearer: %v", err)
		}
		// The service issued a secret for 15 minutes; present it two hours later.
		consumed, err := attemptConsumption(pool, digest, issuedAt.Add(2*time.Hour))
		if err != nil {
			t.Fatalf("expired consumption: %v", err)
		}
		if consumed {
			t.Fatal("an expired reset secret was accepted")
		}
	})

	t.Run("wrong purpose", func(t *testing.T) {
		pool := admissionPool(t)
		// Nothing issues a link to prove an address any more. One that a database of
		// before still holds must open nothing here.
		accountID := insertSessionAccount(t, pool, "one@example.com", StatusActive, true)
		insertOldLink(t, pool, accountID, deterministicBearer(0x66))
		digest, err := DigestActionSecret(deterministicBearer(0x66))
		if err != nil {
			t.Fatalf("digesting bearer: %v", err)
		}
		consumed, err := attemptConsumption(pool, digest, time.Now().UTC())
		if err != nil {
			t.Fatalf("wrong-purpose consumption: %v", err)
		}
		if consumed {
			t.Fatal("an email-verification secret was accepted for password recovery")
		}
	})
}

// insertOldLink writes what the emailed link of before 007 was.
func insertOldLink(t *testing.T, pool *pgxpool.Pool, accountID, bearer string) {
	t.Helper()
	digest, err := DigestActionSecret(bearer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO identity_action_secrets (account_id, purpose, secret_digest, issued_at, expires_at, created_at)
		VALUES ($1::uuid, 'EMAIL_VERIFICATION', $2, now() - interval '1 minute', now() + interval '1 hour', now() - interval '1 minute')`,
		accountID, digest); err != nil {
		t.Fatal(err)
	}
}

// TestResetRequestSupersedesPreviousLiveSecret proves a second code invalidates the
// token of the first rather than leaving two usable paths into one Account.
func TestResetRequestSupersedesPreviousLiveSecret(t *testing.T) {
	pool := admissionPool(t)
	activeStudent(t, pool, 0x67)
	now := time.Now().UTC()
	service := recoveryService(t, pool, now, 0x74)
	first := issuedResetBearer(t, pool, service)
	issuedResetBearer(t, pool, service)
	firstDigest, err := DigestActionSecret(first)
	if err != nil {
		t.Fatalf("digesting first bearer: %v", err)
	}
	consumed, err := attemptConsumption(pool, firstDigest, now)
	if err != nil {
		t.Fatalf("superseded consumption: %v", err)
	}
	if consumed {
		t.Fatal("a superseded reset secret was still accepted")
	}
}

// plantSessionFamilies inserts live families directly so recovery has
// something real to invalidate.
func plantSessionFamilies(t *testing.T, pool *pgxpool.Pool, accountID string, count int) {
	t.Helper()
	for index := 0; index < count; index++ {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO sessions
			   (account_id, admitted_epoch, idle_expires_at, absolute_expires_at)
			 SELECT $1::uuid, session_epoch, now() + interval '1 day', now() + interval '7 days'
			   FROM accounts WHERE id = $1::uuid`,
			accountID,
		); err != nil {
			t.Fatalf("planting session family: %v", err)
		}
	}
}

func accountFacts(t *testing.T, pool *pgxpool.Pool) (id string, revision int, epoch int, hash string) {
	t.Helper()
	if err := pool.QueryRow(context.Background(),
		`SELECT a.id::text, a.revision, a.session_epoch, c.password_hash
		   FROM accounts a JOIN password_credentials c ON c.account_id = a.id`,
	).Scan(&id, &revision, &epoch, &hash); err != nil {
		t.Fatalf("reading Account facts: %v", err)
	}
	return id, revision, epoch, hash
}

func issuedResetBearer(t *testing.T, pool *pgxpool.Pool, service *RecoveryService) string {
	t.Helper()
	bearer := tokenFor(t, pool, service, studentRegistration().Email)
	if live := countLiveResetSecrets(t, pool); live != 1 {
		t.Fatalf("live reset secrets after the code = %d, want 1", live)
	}
	return bearer
}

// resetForm asks for a code. Each form comes from a network of its own, so that a
// limit does not end a test about something else.
func resetForm(t *testing.T, pool *pgxpool.Pool, service *RecoveryService, email string) VerificationChallenge {
	t.Helper()
	var forms int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM email_code_requests`).Scan(&forms); err != nil {
		t.Fatal(err)
	}
	challenge, err := service.RequestPasswordReset(context.Background(), PasswordResetRequest{Email: email, Network: place(500 + forms), RequestID: "request-reset"})
	if err != nil {
		t.Fatalf("asking for a code: %v", err)
	}
	return challenge
}

// tokenFor goes the first two steps with the mailbox of an address: the code, and
// the token that it gives.
func tokenFor(t *testing.T, pool *pgxpool.Pool, service *RecoveryService, email string) string {
	t.Helper()
	challenge := resetForm(t, pool, service, email)
	mails := mailsOf(t, pool, challenge.ChallengeID)
	if len(mails) != 1 {
		t.Fatalf("%d emails for a new password", len(mails))
	}
	grant, err := service.ProvePasswordReset(context.Background(), challenge.ChallengeID, mails[0].code, "request-code")
	if err != nil {
		t.Fatalf("entering the code: %v", err)
	}
	return grant.Token.Expose()
}

// TestCompletePasswordResetIsAtomicAndInvalidatesEverySession is the Must 3
// stop condition: one transaction replaces the credential, revokes every
// family, advances revision and epoch, consumes the secret, and records
// evidence plus notification intent.
func TestCompletePasswordResetIsAtomicAndInvalidatesEverySession(t *testing.T) {
	pool := admissionPool(t)
	activeStudent(t, pool, 0x81)
	now := time.Now().UTC()
	service := recoveryService(t, pool, now, 0x91)
	accountID, revisionBefore, epochBefore, hashBefore := accountFacts(t, pool)
	plantSessionFamilies(t, pool, accountID, 3)
	// Verification now authenticates the Student it verifies, so the fixture
	// carries that family in addition to the planted ones. The count is read
	// rather than restated: the invariant is "every family this Account had is
	// revoked and none is created", which a literal would quietly stop
	// asserting the next time the fixture changes.
	familiesBefore := countSessionFamilies(t, pool, accountID)
	if familiesBefore < 4 {
		t.Fatalf("fixture produced %d session families, want the planted three plus the verification session", familiesBefore)
	}
	bearer := issuedResetBearer(t, pool, service)

	if err := service.CompletePasswordReset(context.Background(), PasswordResetCompletion{
		Token:     bearer,
		Password:  config.NewSecret("a different sufficiently long passphrase"),
		RequestID: "request-complete-1",
	}); err != nil {
		t.Fatalf("completing reset: %v", err)
	}

	_, revisionAfter, epochAfter, hashAfter := accountFacts(t, pool)
	if hashAfter == hashBefore {
		t.Fatal("password hash was not replaced")
	}
	if revisionAfter != revisionBefore+1 {
		t.Fatalf("revision = %d, want %d", revisionAfter, revisionBefore+1)
	}
	if epochAfter != epochBefore+1 {
		t.Fatalf("session epoch = %d, want %d", epochAfter, epochBefore+1)
	}

	var live int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM sessions WHERE account_id = $1::uuid AND state = 'ACTIVE'`,
		accountID,
	).Scan(&live); err != nil {
		t.Fatalf("counting live families: %v", err)
	}
	if live != 0 {
		t.Fatalf("live session families after recovery = %d, want 0", live)
	}
	var revokedForReset int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM sessions
		  WHERE account_id = $1::uuid AND state = 'REVOKED'
		    AND revocation_reason = 'PASSWORD_RESET'`,
		accountID,
	).Scan(&revokedForReset); err != nil {
		t.Fatalf("counting revoked families: %v", err)
	}
	if revokedForReset != familiesBefore {
		t.Fatalf("families revoked as PASSWORD_RESET = %d, want %d", revokedForReset, familiesBefore)
	}

	// Recovery must not hand back a session: no family may be created by it.
	var created int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM sessions WHERE account_id = $1::uuid`, accountID,
	).Scan(&created); err != nil {
		t.Fatalf("counting all families: %v", err)
	}
	if created != familiesBefore {
		t.Fatalf("total families = %d, want the original %d and no new session", created, familiesBefore)
	}

	if live := countLiveResetSecrets(t, pool); live != 0 {
		t.Fatalf("live reset secrets after completion = %d, want 0", live)
	}
	var events int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM identity_security_events
		  WHERE account_id = $1::uuid AND event_type = 'PASSWORD_RESET_COMPLETED'`,
		accountID,
	).Scan(&events); err != nil {
		t.Fatalf("counting completion evidence: %v", err)
	}
	if events != 1 {
		t.Fatalf("PASSWORD_RESET_COMPLETED events = %d, want 1", events)
	}
	var intents int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM outbox_events WHERE event_type = 'identity.password_reset_completed'`,
	).Scan(&intents); err != nil {
		t.Fatalf("counting notification intent: %v", err)
	}
	// BR-T1: email is sent only for codes and answers, so a completed reset
	// mails nothing.
	if intents != 0 {
		t.Fatalf("completion outbox intents = %d, want 0", intents)
	}
}

// TestCompletedResetSecretCannotBeReplayed proves the consumed secret is spent
// for good, and that the second attempt changes nothing.
func TestCompletedResetSecretCannotBeReplayed(t *testing.T) {
	pool := admissionPool(t)
	activeStudent(t, pool, 0x82)
	now := time.Now().UTC()
	service := recoveryService(t, pool, now, 0x92)
	bearer := issuedResetBearer(t, pool, service)

	completion := PasswordResetCompletion{
		Token:     bearer,
		Password:  config.NewSecret("a different sufficiently long passphrase"),
		RequestID: "request-complete-1",
	}
	if err := service.CompletePasswordReset(context.Background(), completion); err != nil {
		t.Fatalf("first completion: %v", err)
	}
	_, revisionAfterFirst, epochAfterFirst, hashAfterFirst := accountFacts(t, pool)

	completion.RequestID = "request-complete-2"
	completion.Password = config.NewSecret("yet another sufficiently long phrase")
	if err := service.CompletePasswordReset(context.Background(), completion); !errors.Is(
		err, ErrTokenInvalid,
	) {
		t.Fatalf("replayed completion error = %v, want ErrTokenInvalid", err)
	}
	_, revisionAfterSecond, epochAfterSecond, hashAfterSecond := accountFacts(t, pool)
	if revisionAfterSecond != revisionAfterFirst ||
		epochAfterSecond != epochAfterFirst ||
		hashAfterSecond != hashAfterFirst {
		t.Fatal("a replayed reset mutated Account state")
	}
}

// TestSuspensionBetweenRequestAndCompletionBlocksRecovery proves eligibility is
// re-checked against the locked row at completion time, so a secret issued
// while an Account was active cannot revive it after suspension.
func TestSuspensionBetweenRequestAndCompletionBlocksRecovery(t *testing.T) {
	pool := admissionPool(t)
	activeStudent(t, pool, 0x83)
	now := time.Now().UTC()
	service := recoveryService(t, pool, now, 0x93)
	bearer := issuedResetBearer(t, pool, service)

	accountID, _, _, hashBefore := accountFacts(t, pool)
	if _, err := pool.Exec(context.Background(),
		`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, accountID,
	); err != nil {
		t.Fatalf("suspending Account: %v", err)
	}

	if err := service.CompletePasswordReset(context.Background(), PasswordResetCompletion{
		Token:     bearer,
		Password:  config.NewSecret("a different sufficiently long passphrase"),
		RequestID: "request-complete-1",
	}); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("suspended completion error = %v, want ErrTokenInvalid", err)
	}
	_, _, _, hashAfter := accountFacts(t, pool)
	if hashAfter != hashBefore {
		t.Fatal("a suspended Account's password was replaced by recovery")
	}
	if live := countLiveResetSecrets(t, pool); live != 1 {
		t.Fatalf("live reset secrets = %d; a refused completion must not consume", live)
	}
}

// TestWeakRecoveryPasswordIsRefusedWithoutConsumingTheSecret proves password
// policy runs before anything is spent, so a rejected password leaves the user
// able to try again with the same token.
func TestWeakRecoveryPasswordIsRefusedWithoutConsumingTheSecret(t *testing.T) {
	pool := admissionPool(t)
	activeStudent(t, pool, 0x84)
	now := time.Now().UTC()
	service := recoveryService(t, pool, now, 0x94)
	bearer := issuedResetBearer(t, pool, service)

	if err := service.CompletePasswordReset(context.Background(), PasswordResetCompletion{
		Token:     bearer,
		Password:  config.NewSecret("short"),
		RequestID: "request-complete-1",
	}); !errors.Is(err, ErrPasswordPolicy) {
		t.Fatalf("weak password error = %v, want ErrPasswordPolicy", err)
	}
	if live := countLiveResetSecrets(t, pool); live != 1 {
		t.Fatalf("live reset secrets = %d; a refused password must not consume", live)
	}
}

// countingCompromisedSource records how many times screening was reached.
//
// screenCompromised runs immediately before HashPassword inside
// prepareCredential, and nothing else in the completion path calls it. A zero
// count therefore proves the Argon2id hash was never reached either — this is
// a structural consequence of that ordering, not an inference from timing.
type countingCompromisedSource struct {
	inner  CompromisedRangeSource
	mutex  sync.Mutex
	visits int
}

func (c *countingCompromisedSource) Scheme() CompromisedLookupScheme {
	return c.inner.Scheme()
}

func (c *countingCompromisedSource) PrefixLength() int { return c.inner.PrefixLength() }

func (c *countingCompromisedSource) Lookup(
	ctx context.Context,
	lookup CompromisedRangeLookup,
) (CompromisedRangeResult, error) {
	c.mutex.Lock()
	c.visits++
	c.mutex.Unlock()
	return c.inner.Lookup(ctx, lookup)
}

func (c *countingCompromisedSource) count() int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.visits
}

// TestRefusedResetTokensNeverReachPasswordHashing guards the CPU-exhaustion
// boundary on the unauthenticated completion endpoint.
//
// Completion is the only anonymous route that can reach Argon2id. Without the
// preflight, posting arbitrary tokens would force a full hash plus a
// compromised-password screen per request at no cost to the attacker.
//
// The assertion is an invocation count on an injected screener, not elapsed
// time: a timing comparison is too environment-sensitive to be the proof.
func TestRefusedResetTokensNeverReachPasswordHashing(t *testing.T) {
	newPassword := config.NewSecret("a different sufficiently long passphrase")

	tests := []struct {
		scenario string
		// token returns the bearer to present, after any setup that makes it
		// unusable has been applied.
		token func(t *testing.T, pool *pgxpool.Pool, service *RecoveryService) string
	}{
		{
			scenario: "unknown",
			token: func(*testing.T, *pgxpool.Pool, *RecoveryService) string {
				return deterministicBearer(0xEE)
			},
		},
		{
			scenario: "wrong purpose",
			token: func(t *testing.T, pool *pgxpool.Pool, _ *RecoveryService) string {
				// A live link of before 007 belongs to this Account; present it to the
				// recovery endpoint.
				insertOldLink(t, pool, onlyAccountID(t, pool), deterministicBearer(0x86))
				return deterministicBearer(0x86)
			},
		},
		{
			scenario: "consumed",
			token: func(t *testing.T, pool *pgxpool.Pool, service *RecoveryService) string {
				bearer := issuedResetBearer(t, pool, service)
				digest, err := DigestActionSecret(bearer)
				if err != nil {
					t.Fatalf("digesting bearer: %v", err)
				}
				consumed, err := attemptConsumption(pool, digest, time.Now().UTC())
				if err != nil || !consumed {
					t.Fatalf("pre-consuming secret = %v, %v", consumed, err)
				}
				return bearer
			},
		},
		{
			scenario: "superseded",
			token: func(t *testing.T, pool *pgxpool.Pool, service *RecoveryService) string {
				first := issuedResetBearer(t, pool, service)
				// A second code supersedes the first token.
				issuedResetBearer(t, pool, service)
				return first
			},
		},
		{
			scenario: "expired",
			token: func(t *testing.T, pool *pgxpool.Pool, service *RecoveryService) string {
				// Expiry is reached by moving the completing service's clock
				// past the 15 minutes, not by rewriting the row: the schema
				// refuses that, because action-secret issuance is immutable.
				return issuedResetBearer(t, pool, service)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.scenario, func(t *testing.T) {
			pool := admissionPool(t)
			activeStudent(t, pool, 0x86)
			// The issuing service uses the real clock so "expired" can be made
			// to bite; the counting service is what the assertion watches.
			issuer := recoveryService(t, pool, time.Now().UTC(), 0x96)
			bearer := test.token(t, pool, issuer)

			screener := &countingCompromisedSource{inner: clearCompromisedSource()}
			// Far enough ahead that an expired secret is unambiguously past its
			// window at completion time.
			guarded := recoveryServiceScreening(t, pool, time.Now().UTC().Add(2*time.Hour), 0xC1, screener)

			if err := guarded.CompletePasswordReset(
				context.Background(), PasswordResetCompletion{
					Token: bearer, Password: newPassword, RequestID: "request-refused-1",
				},
			); !errors.Is(err, ErrTokenInvalid) {
				t.Fatalf("completion error = %v, want ErrTokenInvalid", err)
			}
			if visits := screener.count(); visits != 0 {
				t.Fatalf(
					"compromised-password screener called %d times for a %s secret; "+
						"refusal must happen before password hashing",
					visits, test.scenario,
				)
			}
		})
	}
}

// TestAcceptedResetReachesPasswordHashing is the counterpart: it proves the
// zero counts above come from the preflight refusing, not from the screener
// being unreachable in this harness.
func TestAcceptedResetReachesPasswordHashing(t *testing.T) {
	pool := admissionPool(t)
	activeStudent(t, pool, 0x87)
	now := time.Now().UTC()
	issuer := recoveryService(t, pool, now, 0x97)
	bearer := issuedResetBearer(t, pool, issuer)

	screener := &countingCompromisedSource{inner: clearCompromisedSource()}
	guarded := recoveryServiceScreening(t, pool, now, 0xC2, screener)

	if err := guarded.CompletePasswordReset(context.Background(), PasswordResetCompletion{
		Token:     bearer,
		Password:  config.NewSecret("a different sufficiently long passphrase"),
		RequestID: "request-accepted-1",
	}); err != nil {
		t.Fatalf("completing reset: %v", err)
	}
	if visits := screener.count(); visits != 1 {
		t.Fatalf("screener called %d times for an accepted reset, want 1", visits)
	}
}

// TestBootstrapAdminRecoveryRotatesWithoutGrantingAccess extends the staged
// bootstrap-Admin denial evidence across S1B's recovery surface.
//
// S1B added no new capability-gated route — its routes are either anonymous or
// session-lifecycle — so the protected-route table in the httpapi package is
// unchanged. What S1B did add is a second way to replace the bootstrap
// Administrator's out-of-band password, and that path has to be shown not to
// weaken the restriction it satisfies.
//
// The restriction exists so a password delivered out of band is replaced.
// Recovery replaces it, and additionally requires control of the Admin mailbox,
// revokes every family, and issues no session. Clearing CHANGE_REQUIRED
// afterwards is therefore correct rather than a bypass — but only because
// recovery grants no access of its own, which is what this asserts.
func TestBootstrapAdminRecoveryRotatesWithoutGrantingAccess(t *testing.T) {
	pool := admissionPool(t)
	conn, ctx := connect(t)
	if _, err := Bootstrap(ctx, conn, request("op-recovery-1")); err != nil {
		t.Fatalf("bootstrapping Admin: %v", err)
	}

	var accountID, credentialState, accountStatus string
	if err := pool.QueryRow(ctx,
		`SELECT a.id::text, c.state::text, a.status::text
		   FROM accounts a JOIN password_credentials c ON c.account_id = a.id`,
	).Scan(&accountID, &credentialState, &accountStatus); err != nil {
		t.Fatalf("reading bootstrap Admin: %v", err)
	}
	if credentialState != "CHANGE_REQUIRED" || accountStatus != "ACTIVE" {
		t.Fatalf(
			"bootstrap Admin = %s/%s, want ACTIVE/CHANGE_REQUIRED",
			accountStatus, credentialState,
		)
	}
	plantSessionFamilies(t, pool, accountID, 2)

	now := time.Now().UTC()
	service := recoveryService(t, pool, now, 0x98)
	token := tokenFor(t, pool, service, "Admin@Alshimy.Example")
	if live := countLiveResetSecrets(t, pool); live != 1 {
		t.Fatalf("live reset secrets = %d, want 1; recovery must reach a restricted Admin", live)
	}

	if err := service.CompletePasswordReset(ctx, PasswordResetCompletion{
		Token:     token,
		Password:  config.NewSecret("quiet lantern beside seventeen rivers"),
		RequestID: "request-admin-reset-2",
	}); err != nil {
		t.Fatalf("completing Admin reset: %v", err)
	}

	// The out-of-band password is gone and the restriction it justified is
	// satisfied, so the credential is unrestricted again.
	if err := pool.QueryRow(ctx,
		`SELECT c.state::text FROM password_credentials c WHERE c.account_id = $1::uuid`,
		accountID,
	).Scan(&credentialState); err != nil {
		t.Fatalf("re-reading credential: %v", err)
	}
	if credentialState != "ACTIVE" {
		t.Fatalf("credential state after recovery = %s, want ACTIVE", credentialState)
	}

	// Recovery granted no access of its own: every family the Admin had is
	// revoked, and none was created.
	var live, total int
	if err := pool.QueryRow(ctx,
		`SELECT
		   count(*) FILTER (WHERE state = 'ACTIVE'),
		   count(*)
		 FROM sessions WHERE account_id = $1::uuid`,
		accountID,
	).Scan(&live, &total); err != nil {
		t.Fatalf("counting Admin families: %v", err)
	}
	if live != 0 {
		t.Fatalf("live Admin families after recovery = %d, want 0", live)
	}
	if total != 2 {
		t.Fatalf("Admin families = %d, want the original 2 and no new session", total)
	}
}
