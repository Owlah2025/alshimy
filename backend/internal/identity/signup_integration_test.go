//go:build integration

package identity

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

func admissionPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	freshSchema(t)
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, testDSN)
	if err != nil {
		t.Fatalf("opening admission pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func admissionService(
	t *testing.T,
	pool *pgxpool.Pool,
	now time.Time,
	randomByte byte,
) *AdmissionService {
	t.Helper()
	return admissionServiceWithCompromised(t, pool, now, randomByte, clearCompromisedSource())
}

func admissionServiceWithCompromised(
	t *testing.T,
	pool *pgxpool.Pool,
	now time.Time,
	randomByte byte,
	compromised CompromisedRangeSource,
) *AdmissionService {
	t.Helper()
	service, err := NewAdmissionService(AdmissionServiceOptions{
		Codes: testCodes(t, pool, now, deterministicCodeSource(randomByte)), Compromised: compromised, Sessions: sessionRepository(t, pool, now),
	})
	if err != nil {
		t.Fatalf("constructing admission service: %v", err)
	}
	return service
}

// testCodes sends codes made from source at one moment, without the wait that
// hides how long an email takes.
func testCodes(t *testing.T, pool *pgxpool.Pool, now time.Time, source []byte) *EmailCodes {
	t.Helper()
	writer, err := outbox.NewWriter("test-v1", bytes.Repeat([]byte{0x51}, 32))
	if err != nil {
		t.Fatalf("constructing outbox writer: %v", err)
	}
	codes, err := NewEmailCodes(EmailCodesOptions{
		Pool: pool, Outbox: writer, Pepper: config.NewSecret(strings.Repeat("p", 32)), TTL: 10 * time.Minute,
		Now: func() time.Time { return now }, Random: bytes.NewReader(source),
	})
	if err != nil {
		t.Fatalf("constructing codes: %v", err)
	}
	codes.floor = 0
	return codes
}

// deterministicCodeSource makes each successive code drawn from one service
// predictable and distinct.
//
// Six bytes are consumed per code, and every byte below 250 maps to
// `byte % 10`, so a run of one repeated value produces one repeated digit. The
// chunks therefore advance by one per draw: draw n is the digit
// `(seed + n) % 10` six times, which differs from draw n+1 by construction.
// That is what lets a resend test assert "the replacement is a different code"
// without reaching into the generator.
func deterministicCodeSource(seed byte) []byte {
	source := make([]byte, 0, 6*64)
	for offset := byte(0); offset < 64; offset++ {
		source = append(source, bytes.Repeat([]byte{seed + offset}, 6)...)
	}
	return source
}

// deterministicCode is the code deterministicCodeSource yields for one draw.
func deterministicCode(seed byte, draw int) string {
	digit := rune('0' + int(seed+byte(draw))%10)
	return strings.Repeat(string(digit), 6)
}

func onlyAccountID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `SELECT id::text FROM accounts`).Scan(&id); err != nil {
		t.Fatalf("reading Account: %v", err)
	}
	return id
}

// mustRegister registers and returns the verification challenge the Student is
// expected to be holding.
func mustRegister(t *testing.T, service *AdmissionService, registration StudentRegistration) VerificationChallenge {
	t.Helper()
	challenge, err := service.RegisterStudent(context.Background(), registration)
	if err != nil {
		t.Fatalf("registering Student: %v", err)
	}
	return challenge
}

func studentRegistration() StudentRegistration {
	return StudentRegistration{
		FullName:  "نورة أحمد محمود",
		Email:     " Student.Name@Example.com ",
		Password:  config.NewSecret("correct horse battery staple 9"),
		Network:   netip.MustParseAddr("192.0.2.10"),
		RequestID: "request-registration-1",
	}
}

func deterministicBearer(fill byte) string {
	return base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{fill}, 32))
}

func assertAdmissionCanariesAbsent(
	t *testing.T,
	pool *pgxpool.Pool,
	canaries ...string,
) {
	t.Helper()
	for _, canary := range canaries {
		var leaked bool
		if err := pool.QueryRow(context.Background(),
			`SELECT
			   EXISTS (
			     SELECT 1 FROM password_credentials
			      WHERE position($1 in password_hash) > 0
			   )
			   OR EXISTS (
			     SELECT 1 FROM identity_action_secrets
			      WHERE position(convert_to($1, 'UTF8') in secret_digest) > 0
			   )
			   OR EXISTS (
			     SELECT 1 FROM identity_security_events
			      WHERE position($1 in evidence::text) > 0
			   )
			   OR EXISTS (
			     SELECT 1 FROM outbox_events
			      WHERE position($1 in safe_payload::text) > 0
			   )
			   OR EXISTS (
			     SELECT 1 FROM outbox_protected_payloads
			      WHERE position(convert_to($1, 'UTF8') in ciphertext) > 0
			   )`,
			canary,
		).Scan(&leaked); err != nil {
			t.Fatalf("checking admission canary %q: %v", canary, err)
		}
		if leaked {
			t.Errorf("admission canary reached a forbidden storage surface: %q", canary)
		}
	}
}

// FR-001, FR-003: the form alone makes no account. What was typed waits beside the
// keyed digest of its code, and the email goes out encrypted.
func TestTheFormMakesNoAccount(t *testing.T) {
	pool := admissionPool(t)
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	service := admissionService(t, pool, now, 0x41)

	challenge := mustRegister(t, service, studentRegistration())
	// The mask is lower-cased: two spellings of one address must mask
	// identically, or the response echoes the caller's own casing back as a
	// feature that distinguishes a registered address from a new one.
	if challenge.ChallengeID == "" || challenge.MaskedEmail != "st***@e***.com" || challenge.MaximumAttempts != EmailOTPMaxAttempts {
		t.Fatalf("registration challenge = %+v", challenge)
	}
	if !challenge.ExpiresAt.Equal(now.Add(10*time.Minute)) ||
		!challenge.ResendAvailableAt.Equal(now.Add(EmailOTPResendCooldown)) {
		t.Fatalf("challenge timing = expires %v resend %v", challenge.ExpiresAt, challenge.ResendAvailableAt)
	}

	var accounts, secrets, securityEvents, sessions, forms, outboxEvents, payloads int
	if err := pool.QueryRow(context.Background(),
		`SELECT
		   (SELECT count(*) FROM accounts),
		   (SELECT count(*) FROM identity_action_secrets),
		   (SELECT count(*) FROM identity_security_events),
		   (SELECT count(*) FROM sessions),
		   (SELECT count(*) FROM email_codes),
		   (SELECT count(*) FROM outbox_events),
		   (SELECT count(*) FROM outbox_protected_payloads)`,
	).Scan(&accounts, &secrets, &securityEvents, &sessions, &forms, &outboxEvents, &payloads); err != nil {
		t.Fatalf("counting registration facts: %v", err)
	}
	if accounts+secrets+securityEvents+sessions != 0 || forms != 1 || outboxEvents != 1 || payloads != 1 {
		t.Fatalf("the form left %d accounts, %d secrets, %d events, %d sessions, %d forms and %d/%d emails",
			accounts, secrets, securityEvents, sessions, forms, outboxEvents, payloads)
	}
	// The safe payload names the form and the end of its code, and never the code.
	var safePayload string
	if err := pool.QueryRow(context.Background(), `SELECT safe_payload::text FROM outbox_events`).Scan(&safePayload); err != nil {
		t.Fatalf("reading verification safe payload: %v", err)
	}
	if !strings.Contains(safePayload, challenge.ChallengeID) || !strings.Contains(safePayload, codeKinds[signUpCode].template) {
		t.Fatalf("safe payload does not name the form and its email: %s", safePayload)
	}
	code := deterministicCode(0x41, 0)
	if mails := mailsOf(t, pool, challenge.ChallengeID); len(mails) != 1 || mails[0] != (mail{"Student.Name@Example.com", code, codeKinds[signUpCode].template}) {
		t.Fatalf("the email is %+v", mails)
	}

	// The stored digest must be the keyed HMAC, never the code and never an
	// unkeyed hash of it. Both are checked: a bare SHA-256 would be an offline
	// dictionary over one million entries.
	var storedDigest []byte
	if err := pool.QueryRow(context.Background(), `SELECT code_digest FROM email_codes`).Scan(&storedDigest); err != nil {
		t.Fatalf("reading stored verification challenge: %v", err)
	}
	if bytes.Contains(storedDigest, []byte(code)) {
		t.Fatal("the plaintext code was stored in the digest column")
	}
	plainHash := sha256.Sum256([]byte(code))
	if bytes.Equal(storedDigest, plainHash[:]) {
		t.Fatal("the stored digest is an unkeyed hash of the code")
	}
	if !service.codes.pepper.matches(emailOTPDomain, challenge.ChallengeID, code, storedDigest) {
		t.Fatal("the stored digest does not verify the issued code")
	}
	assertAdmissionCanariesAbsent(t, pool, "correct horse battery staple 9", "Student.Name@Example.com", code)
	var inClear bool
	if err := pool.QueryRow(context.Background(), `SELECT position('correct horse' in email_codes::text) > 0 OR
		(SELECT position('student.name' in lower(email_code_requests::text)) > 0 FROM email_code_requests) FROM email_codes`).Scan(&inClear); err != nil || inClear {
		t.Fatalf("a password stands beside the code, or an address in the lines of the limits (%v)", err)
	}
}

// FR-001: the code makes the account, whole and in one step.
func TestTheCodeMakesTheAccount(t *testing.T) {
	pool := admissionPool(t)
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	service := admissionService(t, pool, now, 0x41)
	challenge := mustRegister(t, service, studentRegistration())
	if _, err := service.VerifyEmailOTP(context.Background(), challenge.ChallengeID, deterministicCode(0x41, 0), "request-verify"); err != nil {
		t.Fatal(err)
	}
	var role, status, email, normalized, name, credentialState string
	var verifiedAt *time.Time
	var revision int
	if err := pool.QueryRow(context.Background(),
		`SELECT a.role, a.status, a.email, a.normalized_email, a.display_name, a.email_verified_at, a.revision, c.state
		   FROM accounts a JOIN password_credentials c ON c.account_id = a.id`,
	).Scan(&role, &status, &email, &normalized, &name, &verifiedAt, &revision, &credentialState); err != nil {
		t.Fatalf("reading registered identity: %v", err)
	}
	if role != "STUDENT" || status != "ACTIVE" || email != "Student.Name@Example.com" || normalized != "student.name@example.com" ||
		name != "نورة أحمد محمود" || verifiedAt == nil || !verifiedAt.Equal(now) || revision != 1 || credentialState != "ACTIVE" {
		t.Fatalf("registered identity has wrong state: %q %q %q %q %q %v %d %q", role, status, email, normalized, name, verifiedAt, revision, credentialState)
	}
	if role := loginRole(t, pool, "student.name@example.com", "correct horse battery staple 9"); role != RoleStudent {
		t.Fatalf("the password of the form signs in as %q", role)
	}
	assertNothingTyped(t, pool)
}

// assertNothingTyped: no form holds a name, a password or an address any more.
func assertNothingTyped(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var left int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM email_codes WHERE num_nonnulls(normalized_email, email, full_name, password_hash, account_id) > 0`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d forms still hold what was typed (%v)", left, err)
	}
}

// FR-001, research R1: three people fill in the form for one address. The account
// gets the name and the password of the form whose code was entered, whichever it
// is, and the other forms lead nowhere and hold nothing.
func TestTheAccountIsOfTheProvenForm(t *testing.T) {
	for proven := range 3 {
		t.Run(fmt.Sprint("form ", proven+1), func(t *testing.T) {
			d := newCodeDesk(t, 0)
			names := []string{"سارة أحمد محمود", "منى سعيد إبراهيم", "هدى علي حسن"}
			var forms []VerificationChallenge
			for n, name := range names {
				challenge, err := d.signUp.RegisterStudent(context.Background(), StudentRegistration{
					FullName: name, Email: "one@example.com", Password: config.NewSecret(fmt.Sprintf("invented passphrase of form %d", n)),
					Network: place(n), RequestID: "request-form",
				})
				if err != nil {
					t.Fatal(err)
				}
				forms = append(forms, challenge)
			}
			codes := []string{d.code(forms[0].ChallengeID), d.code(forms[1].ChallengeID), d.code(forms[2].ChallengeID)}
			next := (proven + 1) % 3
			if codes[next] != codes[proven] {
				if err := d.try(signUpCode, forms[next].ChallengeID, codes[proven]); !errors.Is(err, ErrOTPInvalid) {
					t.Fatalf("the code of one form in another: %v", err)
				}
			}
			if err := d.try(signUpCode, forms[proven].ChallengeID, codes[proven]); err != nil {
				t.Fatal(err)
			}
			for n := range forms {
				if err := d.try(signUpCode, forms[n].ChallengeID, codes[n]); !errors.Is(err, ErrOTPInvalid) {
					t.Errorf("form %d after it: %v", n+1, err)
				}
				want := Role("")
				if n == proven {
					want = RoleStudent
				}
				if role := loginRole(t, d.pool, "one@example.com", fmt.Sprintf("invented passphrase of form %d", n)); role != want {
					t.Errorf("the password of form %d signs in as %q", n+1, role)
				}
			}
			if n := d.count(`SELECT count(*) FROM accounts WHERE display_name = $1`, names[proven]); n != 1 {
				t.Error("the account has the name of another form")
			}
			if n := d.count(`SELECT count(*) FROM accounts`); n != 1 {
				t.Errorf("%d accounts", n)
			}
			assertNothingTyped(t, d.pool)
		})
	}
}

// Research R1: two forms of one address, proved at the same moment, 30 times. Without
// the lock on the address PostgreSQL ended one of them with a deadlock each time.
func TestTwoProofsAtOnceMakeOneAccount(t *testing.T) {
	d := newCodeDesk(t, 0)
	for round := range 30 {
		email := fmt.Sprintf("round%d@example.com", round)
		var forms [2]VerificationChallenge
		for n := range forms {
			var err error
			if forms[n], err = d.codes.ask(context.Background(), codeForm{purpose: signUpCode, normalizedEmail: email, email: email, network: place(round),
				requestID: "request-form", fullName: "سارة أحمد محمود", passwordHash: "$argon2id$invented"}); err != nil {
				t.Fatal(err)
			}
		}
		codes := [2]string{d.code(forms[0].ChallengeID), d.code(forms[1].ChallengeID)}
		var errs [2]error
		var wait sync.WaitGroup
		for n := range forms {
			wait.Go(func() { errs[n] = d.try(signUpCode, forms[n].ChallengeID, codes[n]) })
		}
		wait.Wait()
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs[0], errs[1]), ErrOTPInvalid) {
			t.Fatalf("round %d: %v and %v", round+1, errs[0], errs[1])
		}
		if n := d.count(`SELECT count(*) FROM accounts WHERE normalized_email = $1`, email); n != 1 {
			t.Fatalf("round %d made %d accounts", round+1, n)
		}
	}
}

// An account that came without a form, as the first admin's does, is not taken over
// by an open form for its address.
func TestAnOpenFormDoesNotReachAnAccountThatCameWithoutOne(t *testing.T) {
	d := newCodeDesk(t, 0)
	form := d.mustAsk(signUpCode, "one@example.com", place(1))
	insertSessionAccount(t, d.pool, "one@example.com", StatusActive, true)
	if err := d.try(signUpCode, form.ChallengeID, d.code(form.ChallengeID)); !errors.Is(err, ErrOTPInvalid) {
		t.Fatalf("the code of the form: %v", err)
	}
	if role := loginRole(t, d.pool, "one@example.com", sessionTestPassword); role != RoleStudent {
		t.Fatalf("the account's own password signs in as %q", role)
	}
	if n := d.count(`SELECT count(*) FROM email_codes WHERE decoy AND tries = 1`); n != 1 {
		t.Error("the form is not a decoy with one try")
	}
	assertNothingTyped(t, d.pool)
}

func TestRegisterExistingEmailCreatesNoAdditionalFacts(t *testing.T) {
	d := newCodeDesk(t, 0)
	first := d.mustAsk(signUpCode, "student.name@example.com", place(1))
	if err := d.try(signUpCode, first.ChallengeID, d.code(first.ChallengeID)); err != nil {
		t.Fatal(err)
	}
	facts := `SELECT (SELECT count(*) FROM accounts) + (SELECT count(*) FROM password_credentials) + (SELECT count(*) FROM identity_action_secrets)
		+ (SELECT count(*) FROM identity_security_events) + (SELECT count(*) FROM outbox_events)`
	before := d.count(facts)
	second, err := d.signUp.RegisterStudent(context.Background(), StudentRegistration{
		FullName: "منى سعيد إبراهيم", Email: "Student.Name@example.com", Password: fastPassword, Network: place(2), RequestID: "request-second",
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.ChallengeID == "" || second.ChallengeID == first.ChallengeID {
		t.Fatalf("duplicate challenge = %+v, first = %+v", second, first)
	}
	if after := d.count(facts); after != before {
		t.Fatalf("a form for a known address changed %d facts", after-before)
	}
	if n := d.count(`SELECT count(*) FROM accounts WHERE display_name = 'منى سعيد إبراهيم'`); n != 0 {
		t.Fatal("a form changed the name of an account")
	}
	assertNothingTyped(t, d.pool)
	assertAdmissionCanariesAbsent(t, d.pool, "منى سعيد")
}

func TestRegistrationFarthestWriteFailureRollsBackEverything(t *testing.T) {
	pool := admissionPool(t)
	if _, err := pool.Exec(context.Background(), `
		CREATE FUNCTION reject_admission_payload() RETURNS TRIGGER AS $$
		BEGIN
		  RAISE EXCEPTION 'forced final-write failure';
		END;
		$$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_admission_payload
		  BEFORE INSERT ON outbox_protected_payloads
		  FOR EACH ROW EXECUTE FUNCTION reject_admission_payload();
	`); err != nil {
		t.Fatalf("installing final-write tripwire: %v", err)
	}
	service := admissionService(t, pool, time.Now().UTC(), 0x43)
	_, err := service.RegisterStudent(context.Background(), studentRegistration())
	if err == nil {
		t.Fatal("registration succeeded despite final outbox-payload failure")
	}
	if strings.Contains(strings.ToLower(err.Error()), "student.name") || !errors.Is(err, ErrDeliveryUnavailable) {
		t.Fatalf("the failure says %v", err)
	}

	var facts int
	if err := pool.QueryRow(context.Background(),
		`SELECT
		   (SELECT count(*) FROM accounts)
		 + (SELECT count(*) FROM password_credentials)
		 + (SELECT count(*) FROM identity_action_secrets)
		 + (SELECT count(*) FROM identity_security_events)
		 + (SELECT count(*) FROM email_codes)
		 + (SELECT count(*) FROM email_code_requests)
		 + (SELECT count(*) FROM outbox_events)
		 + (SELECT count(*) FROM outbox_protected_payloads)`,
	).Scan(&facts); err != nil {
		t.Fatalf("counting rollback facts: %v", err)
	}
	if facts != 0 {
		t.Fatalf("failed registration left %d durable facts", facts)
	}
	assertAdmissionCanariesAbsent(
		t, pool, "correct horse battery staple 9", deterministicCode(0x43, 0),
	)
}

// FR-003: a new code kills the old one of its form, and a code works once.
func TestVerificationResendSupersedesAndConsumptionIsSingleUse(t *testing.T) {
	d := newCodeDesk(t, 0)
	challenge := d.mustAsk(signUpCode, "one@example.com", place(1))
	original := d.code(challenge.ChallengeID)
	d.after(2 * time.Minute)
	again, err := d.again(challenge.ChallengeID, place(1))
	if err != nil {
		t.Fatalf("requesting replacement: %v", err)
	}
	if again.ChallengeID != challenge.ChallengeID || again.MaskedEmail != "" || !again.ExpiresAt.Equal(d.now().Add(10*time.Minute)) {
		t.Fatalf("asking again was answered %+v", again)
	}
	replacement := d.code(challenge.ChallengeID)
	if original != replacement {
		if err := d.try(signUpCode, challenge.ChallengeID, original); !errors.Is(err, ErrOTPInvalid) {
			t.Fatalf("superseded code error = %v, want ErrOTPInvalid", err)
		}
	}
	grant, err := d.signUp.VerifyEmailOTP(context.Background(), challenge.ChallengeID, replacement, "request-consume-new")
	if err != nil {
		t.Fatalf("consuming replacement: %v", err)
	}
	if grant.Session.AccountID == "" || grant.Credential.IsEmpty() || grant.CSRFToken.IsEmpty() {
		t.Fatal("verification returned an incomplete session grant")
	}
	if err := d.try(signUpCode, challenge.ChallengeID, replacement); !errors.Is(err, ErrOTPInvalid) {
		t.Fatalf("replay error = %v, want ErrOTPInvalid", err)
	}
	if _, err := d.again(challenge.ChallengeID, place(1)); !errors.Is(err, ErrCodeRequestOver) {
		t.Fatalf("asking again for a used form = %v, want ErrCodeRequestOver", err)
	}
	assertAdmissionCanariesAbsent(t, d.pool, original, replacement)
}

// TestSuccessfulVerificationCreatesOneOrdinarySession is the A4 contract: the
// Student who proves a code is authenticated, using the same session machinery
// as an ordinary sign-in and no weaker variant of it.
func TestSuccessfulVerificationCreatesOneOrdinarySession(t *testing.T) {
	pool := admissionPool(t)
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	service := admissionService(t, pool, now, 0x44)
	challenge := mustRegister(t, service, studentRegistration())

	grant, err := service.VerifyEmailOTP(
		context.Background(), challenge.ChallengeID, deterministicCode(0x44, 0), "request-verify")
	if err != nil {
		t.Fatalf("verifying: %v", err)
	}

	var families, generations int
	var sessionAccount string
	var generation int
	var sessionState string
	if err := pool.QueryRow(context.Background(),
		`SELECT (SELECT count(*) FROM sessions),
		        (SELECT count(*) FROM session_credentials),
		        (SELECT account_id::text FROM sessions),
		        (SELECT max(generation) FROM session_credentials),
		        (SELECT state::text FROM sessions)`,
	).Scan(&families, &generations, &sessionAccount, &generation, &sessionState); err != nil {
		t.Fatalf("reading created session: %v", err)
	}
	if families != 1 || generations != 1 || generation != 1 || sessionState != "ACTIVE" {
		t.Fatalf("session state = families %d generations %d generation %d state %q",
			families, generations, generation, sessionState)
	}
	if sessionAccount != grant.Session.AccountID {
		t.Fatalf("session belongs to %q, grant says %q", sessionAccount, grant.Session.AccountID)
	}
	if grant.Session.Role != RoleStudent {
		t.Fatalf("granted role = %q, want STUDENT", grant.Session.Role)
	}

	// The session credential and CSRF token must not be recoverable from the
	// database, exactly as after a password login.
	assertAdmissionCanariesAbsent(t, pool, grant.Credential.Expose(), grant.CSRFToken.Expose())
}

// TestVerificationRefusesToAuthenticateBeforeTheCodeIsProven: a wrong code makes
// neither a session nor an account.
func TestVerificationRefusesToAuthenticateBeforeTheCodeIsProven(t *testing.T) {
	pool := admissionPool(t)
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	service := admissionService(t, pool, now, 0x44)
	challenge := mustRegister(t, service, studentRegistration())

	if _, err := service.VerifyEmailOTP(
		context.Background(), challenge.ChallengeID, "000000", "request-wrong",
	); !errors.Is(err, ErrOTPInvalid) {
		t.Fatalf("wrong code error = %v, want ErrOTPInvalid", err)
	}
	var sessions, accounts int
	if err := pool.QueryRow(context.Background(),
		`SELECT (SELECT count(*) FROM sessions), (SELECT count(*) FROM accounts)`,
	).Scan(&sessions, &accounts); err != nil {
		t.Fatalf("reading post-failure state: %v", err)
	}
	if sessions != 0 || accounts != 0 {
		t.Fatalf("a failed code left %d sessions and %d accounts", sessions, accounts)
	}
}

// FR-003: five tries for a sign-up, three for a new password. They are counted across
// requests, and after the last one the right code is refused too, until a new one
// is asked for.
func TestVerificationAttemptBudgetIsEnforcedAndRecorded(t *testing.T) {
	for purpose, tries := range map[codePurpose]int{signUpCode: 5, resetCode: 3} {
		t.Run(string(purpose), func(t *testing.T) {
			d := newCodeDesk(t, 0)
			if purpose == resetCode {
				insertSessionAccount(t, d.pool, "one@example.com", StatusActive, true)
			}
			challenge := d.mustAsk(purpose, "one@example.com", place(1))
			correct := d.code(challenge.ChallengeID)
			for _, junk := range []string{"", "12345", "abcdef", "1234567"} {
				if err := d.try(purpose, challenge.ChallengeID, junk); !errors.Is(err, ErrOTPInvalid) {
					t.Fatalf("%q = %v", junk, err)
				}
			}
			for n := 1; n <= tries; n++ {
				want := ErrOTPInvalid
				if n == tries {
					want = ErrOTPAttemptsExhausted
				}
				if err := d.try(purpose, challenge.ChallengeID, another(correct)); !errors.Is(err, want) {
					t.Fatalf("try %d = %v, want %v", n, err, want)
				}
				if recorded := d.count(`SELECT tries FROM email_codes`); recorded != n {
					t.Fatalf("after try %d the count is %d", n, recorded)
				}
			}
			if err := d.try(purpose, challenge.ChallengeID, correct); !errors.Is(err, ErrOTPAttemptsExhausted) {
				t.Fatalf("the right code after the last try = %v", err)
			}
			if d.count(`SELECT count(*) FROM accounts`) != map[codePurpose]int{signUpCode: 0, resetCode: 1}[purpose] || countLiveResetSecrets(t, d.pool) != 0 {
				t.Fatal("a used-up code led somewhere")
			}
			if events := d.count(`SELECT count(*) FROM identity_security_events WHERE event_type = 'PASSWORD_RESET_CODE_EXHAUSTED'`); events != map[codePurpose]int{signUpCode: 0, resetCode: 1}[purpose] {
				t.Fatalf("%d events about a used-up code", events)
			}
			d.after(time.Minute)
			if _, err := d.again(challenge.ChallengeID, place(1)); err != nil {
				t.Fatal(err)
			}
			if err := d.try(purpose, challenge.ChallengeID, d.code(challenge.ChallengeID)); err != nil {
				t.Fatalf("a new code after it = %v", err)
			}
		})
	}
}

// TestResendCooldownRefusesASecondCodeTooSoon bounds both mailbox flooding and
// the rate at which a guesser can trade a spent budget for a fresh one.
func TestResendCooldownRefusesASecondCodeTooSoon(t *testing.T) {
	d := newCodeDesk(t, 0)
	challenge := d.mustAsk(signUpCode, "one@example.com", place(1))
	first := d.code(challenge.ChallengeID)
	d.after(EmailOTPResendCooldown - time.Second)
	if _, err := d.again(challenge.ChallengeID, place(1)); !errors.Is(err, ErrOTPResendTooSoon) {
		t.Fatalf("early resend error = %v, want ErrOTPResendTooSoon", err)
	}
	// The refused resend must not have replaced or counted anything.
	if d.code(challenge.ChallengeID) != first || d.count(`SELECT count(*) FROM email_code_requests`) != 1 || d.count(`SELECT sends FROM email_codes`) != 1 {
		t.Fatal("a refused resend changed the form")
	}
	d.after(time.Second)
	if _, err := d.again(challenge.ChallengeID, place(1)); err != nil {
		t.Fatalf("resend after cooldown: %v", err)
	}
}

// TestExpiredVerificationCodeIsUniformlyInvalid keeps expiry indistinguishable
// from a wrong code.
func TestExpiredVerificationCodeIsUniformlyInvalid(t *testing.T) {
	pool := admissionPool(t)
	issuedAt := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	issuer := admissionService(t, pool, issuedAt, 0x60)
	challenge := mustRegister(t, issuer, studentRegistration())

	consumer := admissionService(t, pool, issuedAt.Add(11*time.Minute), 0x70)
	if _, err := consumer.VerifyEmailOTP(
		context.Background(), challenge.ChallengeID, deterministicCode(0x60, 0), "request-expired"); !errors.Is(err, ErrOTPInvalid) {
		t.Fatalf("expired code error = %v, want ErrOTPInvalid", err)
	}
}

func TestConcurrentVerificationActivatesExactlyOnce(t *testing.T) {
	pool := admissionPool(t)
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	service := admissionService(t, pool, now, 0x45)
	challenge := mustRegister(t, service, studentRegistration())
	code := deterministicCode(0x45, 0)

	const attempts = 6
	var wait sync.WaitGroup
	var mutex sync.Mutex
	successes := 0
	refused := 0
	for index := 0; index < attempts; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			_, err := service.VerifyEmailOTP(
				context.Background(), challenge.ChallengeID, code,
				"request-concurrent-"+string(rune('a'+index)))
			mutex.Lock()
			defer mutex.Unlock()
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrOTPInvalid), errors.Is(err, ErrOTPAttemptsExhausted):
				refused++
			default:
				t.Errorf("concurrent verification: %v", err)
			}
		}(index)
	}
	wait.Wait()
	if successes != 1 || refused != attempts-1 {
		t.Fatalf("concurrent outcomes = %d success/%d refused", successes, refused)
	}
	var sessions int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions`).Scan(&sessions); err != nil {
		t.Fatalf("counting sessions: %v", err)
	}
	if sessions != 1 {
		t.Fatalf("concurrent verification created %d sessions", sessions)
	}
}

// Four people press "send again" for one form at once: one new code, and the others
// are told that it is too soon.
func TestConcurrentVerificationRequestsLeaveOneLiveReplacement(t *testing.T) {
	d := newCodeDesk(t, 0)
	challenge := d.mustAsk(signUpCode, "one@example.com", place(1))
	d.after(2 * time.Minute)
	var errs [4]error
	var wait sync.WaitGroup
	for n := range errs {
		wait.Go(func() { _, errs[n] = d.again(challenge.ChallengeID, place(1)) })
	}
	wait.Wait()
	sent, tooSoon := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			sent++
		case errors.Is(err, ErrOTPResendTooSoon):
			tooSoon++
		default:
			t.Errorf("concurrent resend: %v", err)
		}
	}
	if sent != 1 || tooSoon != 3 || len(mailsOf(t, d.pool, challenge.ChallengeID)) != 2 || d.count(`SELECT sends FROM email_codes`) != 2 {
		t.Fatalf("%d sent, %d too soon, %d emails", sent, tooSoon, len(mailsOf(t, d.pool, challenge.ChallengeID)))
	}
	if err := d.try(signUpCode, challenge.ChallengeID, d.code(challenge.ChallengeID)); err != nil {
		t.Fatalf("the last code: %v", err)
	}
}

// TestWrongPurposeActionSecretIsRejectedAtPersistenceBoundary asserts that the
// action-secret purpose allowlist is closed at the database, not merely
// respected by application code.
//
// The example purpose changed in S1B3. This test previously used
// 'PASSWORD_RESET' as its out-of-allowlist value; migration 0007 admits that
// purpose for password recovery, so continuing to use it would have asserted
// the opposite of the intended property. The guarded property is unchanged —
// only the example needed to move to a purpose the schema still refuses.
func TestWrongPurposeActionSecretIsRejectedAtPersistenceBoundary(t *testing.T) {
	pool := admissionPool(t)
	accountID := insertSessionAccount(t, pool, "one@example.com", StatusActive, true)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO identity_action_secrets
		   (account_id, purpose, secret_digest, issued_at, expires_at)
		 VALUES ($1::uuid, 'ACCOUNT_DELETION', decode(repeat('99', 32), 'hex'), now(), now() + interval '1 hour')`,
		accountID,
	); err == nil {
		t.Fatal("persistence accepted an action secret outside the closed purpose allowlist")
	}
}

// TestUnknownVerificationRequestAndInvalidCodeMutateNothing keeps the public entry
// points from becoming an account-existence oracle.
func TestUnknownVerificationRequestAndInvalidCodeMutateNothing(t *testing.T) {
	d := newCodeDesk(t, 0)
	challenge := d.mustAsk(resetCode, "unknown@example.com", place(1))
	if challenge.ChallengeID == "" {
		t.Fatal("an unknown address produced no challenge, which distinguishes it")
	}
	if err := d.try(resetCode, challenge.ChallengeID, "123456"); !errors.Is(err, ErrOTPInvalid) {
		t.Fatalf("a decoy's error = %v, want ErrOTPInvalid", err)
	}
	for _, id := range []string{"no-id", uuid.NewString()} {
		if err := d.try(signUpCode, id, "123456"); !errors.Is(err, ErrOTPInvalid) {
			t.Fatalf("an unknown form = %v, want ErrOTPInvalid", err)
		}
		if _, err := d.again(id, place(1)); !errors.Is(err, ErrCodeRequestOver) {
			t.Fatalf("asking again for an unknown form = %v, want ErrCodeRequestOver", err)
		}
	}
	// A form of one purpose is none of the other.
	if err := d.try(signUpCode, challenge.ChallengeID, "123456"); !errors.Is(err, ErrOTPInvalid) || d.count(`SELECT tries FROM email_codes`) != 1 {
		t.Fatalf("a form for a new password at the page of signing up = %v", err)
	}
	if facts := d.count(`SELECT
		   (SELECT count(*) FROM identity_action_secrets)
		 + (SELECT count(*) FROM identity_security_events)
		 + (SELECT count(*) FROM outbox_events)
		 + (SELECT count(*) FROM accounts)
		 + (SELECT count(*) FROM sessions)`); facts != 0 {
		t.Fatalf("hidden outcomes created %d facts", facts)
	}
	assertAdmissionCanariesAbsent(t, d.pool, "unknown@example.com")
}
