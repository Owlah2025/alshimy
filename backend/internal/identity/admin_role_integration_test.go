//go:build integration

package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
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

const (
	chosenBeforeProof = "attacker chosen passphrase 77"
	chosenFromTheLink = "owner own passphrase 4242"
)

// loginRole signs in and returns the role of the session, or "" when refused.
func loginRole(t *testing.T, pool *pgxpool.Pool, email, password string) Role {
	t.Helper()
	grant, err := sessionRepository(t, pool, time.Now().UTC()).Login(context.Background(), LoginRequest{
		Email: email, Password: config.NewSecret(password), RequestID: "request-login",
	})
	if errors.Is(err, ErrAuthenticationFailed) {
		return ""
	}
	if err != nil {
		t.Fatalf("signing in: %v", err)
	}
	return grant.Session.Role
}

// setPasswordFromTheLink is what makes a listed address an admin: the owner of
// the mailbox sets a new password from the link that reached them.
func setPasswordFromTheLink(t *testing.T, pool *pgxpool.Pool, email string) {
	t.Helper()
	recovery := recoveryService(t, pool, time.Now().UTC(), 0x91)
	if err := recovery.RequestPasswordReset(context.Background(), PasswordResetRequest{Email: email, RequestID: "request-owner-link"}); err != nil {
		t.Fatalf("asking for the link: %v", err)
	}
	if err := recovery.CompletePasswordReset(context.Background(), PasswordResetCompletion{
		Token: deterministicBearer(0x91), Password: config.NewSecret(chosenFromTheLink), RequestID: "request-owner-reset",
	}); err != nil {
		t.Fatalf("setting the new password: %v", err)
	}
}

// assertOnlyTheNewPasswordIsAnAdmins ends every case below: the first password
// never opens an admin's session, before the reset or after it.
func assertOnlyTheNewPasswordIsAnAdmins(t *testing.T, pool *pgxpool.Pool, accountID, email string) {
	t.Helper()
	if role := loginRole(t, pool, email, chosenBeforeProof); role != RoleStudent {
		t.Fatalf("the first password signs in as %q before the reset, want STUDENT", role)
	}
	assertPromoted(t, pool, accountID, false)

	setPasswordFromTheLink(t, pool, email)
	assertPromoted(t, pool, accountID, true)
	var live int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE account_id = $1::uuid AND state = 'ACTIVE'`, accountID).Scan(&live); err != nil || live != 0 {
		t.Fatalf("%d earlier sessions are alive after the reset (%v)", live, err)
	}
	if role := loginRole(t, pool, email, chosenBeforeProof); role != "" {
		t.Fatalf("the first password still signs in, as %s", role)
	}
	if role := loginRole(t, pool, email, chosenFromTheLink); role != RoleAdmin {
		t.Fatalf("the new password signs in as %q, want ADMIN", role)
	}
	assertPromoted(t, pool, accountID, true)
}

// BR-A6: entering the emailed code proves the address and nothing more, so a
// listed address stays a student's until its owner sets a new password.
func TestSignUpWithAListedEmailBecomesAdminOnlyWithANewPassword(t *testing.T) {
	pool := admissionPool(t)
	start := time.Now().UTC().Add(-time.Minute)
	service := admissionService(t, pool, start, 0x44)
	registration := studentRegistration()
	registration.Password = config.NewSecret(chosenBeforeProof)
	email, err := NormalizeEmail(registration.Email)
	if err != nil {
		t.Fatal(err)
	}
	listPending(t, pool, email)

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
	if grant.Session.Role != RoleStudent {
		t.Fatalf("the code gave the role %q, want STUDENT", grant.Session.Role)
	}
	assertPromoted(t, pool, accountID, false)
	assertOnlyTheNewPasswordIsAnAdmins(t, pool, accountID, email)
}

// The review of 002 found this: someone registers a future admin's address with
// a password of their own, and the owner later proves the address with a code
// asked for by address. The account goes live with the first person's password.
func TestPreRegistrationCannotTakeOverAListedAdmin(t *testing.T) {
	for _, tc := range []struct {
		name string
		// asks is when the owner asks for a code: inside the cooldown the live
		// challenge is handed out again, after it a new one is made.
		asks time.Duration
		seed byte
		draw int
		// listedLate lists the address after the first person signed up.
		listedLate bool
	}{
		{"a new code", 5 * time.Minute, 0x52, 1, false},
		{"the first person's code, inside the cooldown", 30 * time.Second, 0x44, 0, false},
		{"listed after the first sign-up", 5 * time.Minute, 0x52, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			pool := admissionPool(t)
			start := time.Now().UTC().Add(-10 * time.Minute)
			registration := studentRegistration()
			email, err := NormalizeEmail(registration.Email)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.listedLate {
				listPending(t, pool, email)
			}
			registration.Password = config.NewSecret(chosenBeforeProof)
			mustRegister(t, admissionService(t, pool, start, 0x44), registration)
			if tc.listedLate {
				listPending(t, pool, email)
			}

			owner := admissionService(t, pool, start.Add(tc.asks), 0x52)
			registration.Password = config.NewSecret("owner sign up passphrase 31")
			registration.RequestID = "request-owner-signup"
			mustRegister(t, owner, registration)
			challenge, err := owner.RequestEmailVerification(ctx, VerificationRequest{Email: email, RequestID: "request-owner-resend"})
			if err != nil {
				t.Fatal(err)
			}
			grant, err := owner.VerifyEmailOTP(ctx, challenge.ChallengeID, deterministicCode(tc.seed, tc.draw), "request-owner-verify")
			if err != nil {
				t.Fatal(err)
			}
			if grant.Session.Role != RoleStudent {
				t.Fatalf("the code gave the role %q, want STUDENT", grant.Session.Role)
			}
			assertOnlyTheNewPasswordIsAnAdmins(t, pool, onlyAccountID(t, pool), email)
		})
	}
}

// lookAlikes are spellings that lowercase to a listed ASCII address while their
// mail goes elsewhere. The second review of 002 found this (BR-A7).
var lookAlikes = []struct{ name, listed, typed string }{
	{"dotted I in the domain", "admin@masjid.example", "admin@masj\u0130d.example"},
	{"dotted I before the at", "admin@masjid.example", "adm\u0130n@masjid.example"},
	{"Kelvin sign in the domain", "admin@markaz.example", "admin@mar\u212Aaz.example"},
	{"Kelvin sign before the at", "mark@masjid.example", "mar\u212A@masjid.example"},
}

// Somebody who owns no mailbox signs up once with a look-alike and never
// verifies it. The listed person still signs up, gets the mail, and becomes an
// admin.
func TestALookAlikeSignUpCannotLockOutAListedAdmin(t *testing.T) {
	for _, tc := range lookAlikes {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			pool := admissionPool(t)
			start := time.Now().UTC().Add(-10 * time.Minute)
			registration := studentRegistration()
			registration.Email = tc.typed
			registration.Password = config.NewSecret(chosenBeforeProof)
			_, refusal := admissionService(t, pool, start, 0x44).RegisterStudent(ctx, registration)
			listPending(t, pool, tc.listed)

			owner := admissionService(t, pool, start.Add(5*time.Minute), 0x52)
			registration.Email = tc.listed
			registration.RequestID = "request-owner-signup"
			challenge := mustRegister(t, owner, registration)
			var mailbox string
			if err := pool.QueryRow(ctx, `SELECT email FROM accounts WHERE normalized_email = $1`, tc.listed).Scan(&mailbox); err != nil {
				t.Fatal(err)
			}
			if mailbox != tc.listed {
				t.Fatalf("the mail of %q goes to %q", tc.listed, mailbox)
			}
			if _, err := owner.VerifyEmailOTP(ctx, challenge.ChallengeID, deterministicCode(0x52, 0), "request-owner-verify"); err != nil {
				t.Fatalf("the listed person cannot verify: %v", err)
			}
			assertOnlyTheNewPasswordIsAnAdmins(t, pool, onlyAccountID(t, pool), tc.listed)
			if !errors.Is(refusal, ErrInvalidEmail) {
				t.Fatalf("signing up as %q was answered %v, want ErrInvalidEmail", tc.typed, refusal)
			}
		})
	}
}

// Every step is taken by the person who owns the look-alike mailbox; the listed
// person does nothing.
func TestALookAlikeMailboxNeverBecomesAdmin(t *testing.T) {
	for _, tc := range lookAlikes {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			pool := admissionPool(t)
			service := admissionService(t, pool, time.Now().UTC().Add(-time.Minute), 0x44)
			registration := studentRegistration()
			registration.Email = tc.typed
			registration.Password = config.NewSecret(chosenBeforeProof)
			challenge, refusal := service.RegisterStudent(ctx, registration)
			if refusal == nil {
				if _, err := service.VerifyEmailOTP(ctx, challenge.ChallengeID, deterministicCode(0x44, 0), "request-verify"); err != nil {
					t.Fatal(err)
				}
			}
			listPending(t, pool, tc.listed)

			recovery := recoveryService(t, pool, time.Now().UTC(), 0x91)
			if err := recovery.RequestPasswordReset(ctx, PasswordResetRequest{Email: tc.listed, RequestID: "request-reset"}); err != nil {
				t.Fatal(err)
			}
			completed := recovery.CompletePasswordReset(ctx, PasswordResetCompletion{
				Token: deterministicBearer(0x91), Password: config.NewSecret(chosenFromTheLink), RequestID: "request-complete",
			})
			if role := loginRole(t, pool, tc.listed, chosenFromTheLink); role != "" {
				t.Fatalf("the mailbox of %q signs in as %q with the role %q", tc.typed, tc.listed, role)
			}
			if completed == nil {
				t.Fatal("a reset link was issued for a look-alike account")
			}
			if !errors.Is(refusal, ErrInvalidEmail) {
				t.Fatalf("signing up as %q was answered %v, want ErrInvalidEmail", tc.typed, refusal)
			}
		})
	}
}

// Direction marks around a pasted address are dropped before it is stored, so
// the mail goes to the address itself and it has one account (BR-A7).
func TestSignUpDropsDirectionMarksAroundTheEmail(t *testing.T) {
	ctx := context.Background()
	pool := admissionPool(t)
	start := time.Now().UTC().Add(-10 * time.Minute)
	registration := studentRegistration()
	registration.Email = "\u200FStudent.Name@Example.com\u200E"
	mustRegister(t, admissionService(t, pool, start, 0x44), registration)
	registration.Email = "student.name@example.com"
	registration.RequestID = "request-again"
	mustRegister(t, admissionService(t, pool, start.Add(5*time.Minute), 0x52), registration)

	var email, normalized string
	if err := pool.QueryRow(ctx, `SELECT email, normalized_email FROM accounts WHERE id = $1`, onlyAccountID(t, pool)).Scan(&email, &normalized); err != nil {
		t.Fatal(err)
	}
	if email != "Student.Name@Example.com" || normalized != "student.name@example.com" {
		t.Fatalf("stored %+q and %+q", email, normalized)
	}
}

// Asking with a look-alike of a real account reaches that account nowhere, and
// the answers are those of an address nobody has.
func TestALookAlikeReachesNoAccount(t *testing.T) {
	ctx := context.Background()
	pool := admissionPool(t)
	start := time.Now().UTC().Add(-time.Minute)
	for _, tc := range lookAlikes[1:3] {
		insertSessionAccount(t, pool, tc.listed, StatusActive, true)
		if role := loginRole(t, pool, tc.listed, sessionTestPassword); role != RoleStudent {
			t.Fatalf("%q signs in as %q, want STUDENT", tc.listed, role)
		}
		if role := loginRole(t, pool, tc.typed, sessionTestPassword); role != "" {
			t.Errorf("%q signs in to the account of %q", tc.typed, tc.listed)
		}
		if err := recoveryService(t, pool, time.Now().UTC(), 0x91).RequestPasswordReset(ctx, PasswordResetRequest{Email: tc.typed, RequestID: "request-reset"}); err != nil {
			t.Errorf("a reset for %q was answered %v, want no error", tc.typed, err)
		}
		if live := countLiveResetSecrets(t, pool); live != 0 {
			t.Errorf("a reset for %q issued a link for %q", tc.typed, tc.listed)
		}
		if _, err := admissionService(t, pool, start, 0x44).RequestEmailVerification(ctx, VerificationRequest{Email: tc.typed, RequestID: "request-code"}); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("a code for %q was answered %v, want ErrInvalidEmail", tc.typed, err)
		}
	}
}

// Signing in to a verified account whose address is on the list promotes nobody:
// this is the state AddAdmin leaves such an account in.
func TestSignInWithAListedEmailStaysAStudent(t *testing.T) {
	pool := admissionPool(t)
	registration := studentRegistration()
	registration.Password = config.NewSecret(chosenBeforeProof)
	email, err := NormalizeEmail(registration.Email)
	if err != nil {
		t.Fatal(err)
	}
	service := admissionService(t, pool, time.Now().UTC().Add(-time.Minute), 0x44)
	challenge := mustRegister(t, service, registration)
	if _, err := service.VerifyEmailOTP(context.Background(), challenge.ChallengeID, deterministicCode(0x44, 0), "request-verify"); err != nil {
		t.Fatal(err)
	}
	listPending(t, pool, email)
	assertOnlyTheNewPasswordIsAnAdmins(t, pool, onlyAccountID(t, pool), email)
}

// A reset promotes only the address it belongs to, and only if it is listed.
func TestANewPasswordOfAnUnlistedEmailPromotesNobody(t *testing.T) {
	pool := admissionPool(t)
	activeStudent(t, pool, 0x81)
	listPending(t, pool, "somebody.else@example.com")
	setPasswordFromTheLink(t, pool, studentRegistration().Email)
	assertPromoted(t, pool, onlyAccountID(t, pool), false)
}

// An admin's session from a promotion has the admin's own limits.
func TestAPromotedAdminsSessionHasTheAdminLimits(t *testing.T) {
	pool := admissionPool(t)
	activeStudent(t, pool, 0x81)
	email, err := NormalizeEmail(studentRegistration().Email)
	if err != nil {
		t.Fatal(err)
	}
	listPending(t, pool, email)
	setPasswordFromTheLink(t, pool, studentRegistration().Email)
	now := time.Now().UTC()
	repository := sessionRepository(t, pool, now)
	grant, err := repository.Login(context.Background(), LoginRequest{
		Email: email, Password: config.NewSecret(chosenFromTheLink), RequestID: "request-login",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := now.Add(repository.window(RoleAdmin).AbsoluteExpiry()); !grant.Session.AbsoluteExpiresAt.Equal(want) {
		t.Fatalf("the session ends at %s, want the admin limit %s", grant.Session.AbsoluteExpiresAt, want)
	}
}
