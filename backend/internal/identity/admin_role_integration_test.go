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
	chosenWithTheCode = "owner own passphrase 4242"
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

// setPasswordWithTheCode is what makes a listed address an admin: the owner of
// the mailbox sets a new password with the code that reached them.
func setPasswordWithTheCode(t *testing.T, pool *pgxpool.Pool, email string) {
	t.Helper()
	recovery := recoveryService(t, pool, time.Now().UTC(), 0x91)
	if err := recovery.CompletePasswordReset(context.Background(), PasswordResetCompletion{
		Token: tokenFor(t, pool, recovery, email), Password: config.NewSecret(chosenWithTheCode), RequestID: "request-owner-reset",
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

	setPasswordWithTheCode(t, pool, email)
	assertPromoted(t, pool, accountID, true)
	var live int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE account_id = $1::uuid AND state = 'ACTIVE'`, accountID).Scan(&live); err != nil || live != 0 {
		t.Fatalf("%d earlier sessions are alive after the reset (%v)", live, err)
	}
	if role := loginRole(t, pool, email, chosenBeforeProof); role != "" {
		t.Fatalf("the first password still signs in, as %s", role)
	}
	if role := loginRole(t, pool, email, chosenWithTheCode); role != RoleAdmin {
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
	if _, err := service.VerifyEmailOTP(context.Background(), challenge.ChallengeID, "000000", "request-wrong"); err == nil {
		t.Fatal("a wrong code was accepted")
	}

	grant, err := service.VerifyEmailOTP(context.Background(), challenge.ChallengeID, deterministicCode(0x44, 0), "request-verify")
	if err != nil {
		t.Fatalf("verifying: %v", err)
	}
	if grant.Session.Role != RoleStudent {
		t.Fatalf("the code gave the role %q, want STUDENT", grant.Session.Role)
	}
	accountID := onlyAccountID(t, pool)
	assertPromoted(t, pool, accountID, false)
	assertOnlyTheNewPasswordIsAnAdmins(t, pool, accountID, email)
}

// The review of 002 found this: someone signs up with a future admin's address and a
// password of their own. With 007 their form leads nowhere without the mailbox; the
// owner's own form makes the account. Should the owner enter the code of the first
// form after all, by asking the first person for its page, the account has the first
// password and is still a student's until a new one is set.
func TestPreRegistrationCannotTakeOverAListedAdmin(t *testing.T) {
	for _, tc := range []struct {
		name string
		// ofTheFirst enters the code of the first person's form.
		ofTheFirst bool
		// listedLate lists the address after the first person signed up.
		listedLate bool
	}{
		{"the owner's own form", false, false},
		{"the first person's form", true, false},
		{"listed after the first sign-up", false, true},
		{"the first person's form, listed after it", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newCodeDesk(t, 0)
			d.at(time.Now().UTC().Add(-10 * time.Minute))
			ctx := context.Background()
			registration := studentRegistration()
			email, err := NormalizeEmail(registration.Email)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.listedLate {
				listPending(t, d.pool, email)
			}
			registration.Password = config.NewSecret(chosenBeforeProof)
			first := mustRegister(t, d.signUp, registration)
			if tc.listedLate {
				listPending(t, d.pool, email)
			}
			d.after(5 * time.Minute)
			registration.Password = config.NewSecret("owner sign up passphrase 31")
			registration.RequestID = "request-owner-signup"
			owners := mustRegister(t, d.signUp, registration)

			proven, other := owners, first
			if tc.ofTheFirst {
				proven, other = first, owners
			}
			otherCode := d.code(other.ChallengeID)
			grant, err := d.signUp.VerifyEmailOTP(ctx, proven.ChallengeID, d.code(proven.ChallengeID), "request-owner-verify")
			if err != nil {
				t.Fatal(err)
			}
			if grant.Session.Role != RoleStudent {
				t.Fatalf("the code gave the role %q, want STUDENT", grant.Session.Role)
			}
			if err := d.try(signUpCode, other.ChallengeID, otherCode); !errors.Is(err, ErrOTPInvalid) {
				t.Fatalf("the other form still leads somewhere: %v", err)
			}
			accountID := onlyAccountID(t, d.pool)
			if tc.ofTheFirst {
				assertOnlyTheNewPasswordIsAnAdmins(t, d.pool, accountID, email)
				return
			}
			// The first person's password never opened anything.
			if role := loginRole(t, d.pool, email, chosenBeforeProof); role != "" {
				t.Fatalf("the first person signs in as %q", role)
			}
			assertPromoted(t, d.pool, accountID, false)
			setPasswordWithTheCode(t, d.pool, email)
			assertPromoted(t, d.pool, accountID, true)
			for _, old := range []string{chosenBeforeProof, "owner sign up passphrase 31"} {
				if role := loginRole(t, d.pool, email, old); role != "" {
					t.Fatalf("a password of before signs in as %q", role)
				}
			}
			if role := loginRole(t, d.pool, email, chosenWithTheCode); role != RoleAdmin {
				t.Fatalf("the new password signs in as %q, want ADMIN", role)
			}
		})
	}
}

// BR-A6, research R4: what counts is that the new password is chosen after the
// address was listed. A code that was asked for before works; a code that was
// entered and not followed by a password gives nothing; and an address that was taken
// off the list in between gets a new password and no rights.
func TestTheRightsBeginWithTheNewPasswordOnly(t *testing.T) {
	const email = "future.admin@example.com"
	begin := func(t *testing.T) (*codeDesk, string, VerificationChallenge) {
		d := newCodeDesk(t, 0)
		d.at(time.Now().UTC())
		accountID := insertSessionAccount(t, d.pool, email, StatusActive, true)
		return d, accountID, d.mustAsk(resetCode, email, place(1))
	}
	prove := func(d *codeDesk, form VerificationChallenge) string {
		grant, err := d.recovery.ProvePasswordReset(context.Background(), form.ChallengeID, d.code(form.ChallengeID), "request-code")
		if err != nil {
			d.Fatal(err)
		}
		return grant.Token.Expose()
	}
	complete := func(d *codeDesk, token string) {
		if err := d.recovery.CompletePasswordReset(context.Background(), PasswordResetCompletion{
			Token: token, Password: config.NewSecret(chosenWithTheCode), RequestID: "request-complete",
		}); err != nil {
			d.Fatal(err)
		}
	}
	t.Run("a code from before the listing", func(t *testing.T) {
		d, accountID, form := begin(t)
		listPending(t, d.pool, email)
		token := prove(d, form)
		assertPromoted(t, d.pool, accountID, false)
		complete(d, token)
		assertPromoted(t, d.pool, accountID, true)
	})
	t.Run("a code and no new password", func(t *testing.T) {
		d, accountID, form := begin(t)
		listPending(t, d.pool, email)
		prove(d, form)
		assertPromoted(t, d.pool, accountID, false)
		if role := loginRole(t, d.pool, email, sessionTestPassword); role != RoleStudent {
			t.Fatalf("the old password signs in as %q", role)
		}
		assertPromoted(t, d.pool, accountID, false)
	})
	t.Run("taken off the list in between", func(t *testing.T) {
		d, _, form := begin(t)
		listPending(t, d.pool, email)
		token := prove(d, form)
		d.exec(`DELETE FROM admin_entries`)
		complete(d, token)
		if role := loginRole(t, d.pool, email, chosenWithTheCode); role != RoleStudent {
			t.Fatalf("the new password signs in as %q, want STUDENT", role)
		}
		if n := d.count(`SELECT count(*) FROM audit_events WHERE action = 'ADMIN_ACTIVATED'`); n != 0 {
			t.Fatal("somebody became an admin")
		}
	})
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
			if mails := mailsOf(t, pool, challenge.ChallengeID); len(mails) != 1 || mails[0].to != tc.listed {
				t.Fatalf("the mail of %q is %+v", tc.listed, mails)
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
			form := resetForm(t, pool, recovery, tc.listed)
			_, proved := recovery.ProvePasswordReset(ctx, form.ChallengeID, deterministicCode(0x91, 0), "request-code")
			if role := loginRole(t, pool, tc.listed, chosenWithTheCode); role != "" {
				t.Fatalf("the mailbox of %q signs in as %q with the role %q", tc.typed, tc.listed, role)
			}
			if mails := mailsOf(t, pool, form.ChallengeID); proved == nil || len(mails) != 0 {
				t.Fatalf("a code was sent for a look-alike account: %+v", mails)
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
	service := admissionService(t, pool, start, 0x44)
	challenge := mustRegister(t, service, registration)
	if challenge.MaskedEmail != "st***@e***.com" {
		t.Fatalf("the page shows %+q", challenge.MaskedEmail)
	}
	if _, err := service.VerifyEmailOTP(ctx, challenge.ChallengeID, deterministicCode(0x44, 0), "request-verify"); err != nil {
		t.Fatal(err)
	}
	registration.Email = "student.name@example.com"
	registration.RequestID = "request-again"
	again := mustRegister(t, admissionService(t, pool, start.Add(5*time.Minute), 0x52), registration)
	if mails := mailsOf(t, pool, again.ChallengeID); len(mails) != 0 {
		t.Fatalf("the same address got a second account's code: %+v", mails)
	}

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
		if _, err := recoveryService(t, pool, time.Now().UTC(), 0x91).RequestPasswordReset(ctx, PasswordResetRequest{Email: tc.typed, Network: place(1), RequestID: "request-reset"}); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("a new password for %q was answered %v, want ErrInvalidEmail", tc.typed, err)
		}
		registration := studentRegistration()
		registration.Email = tc.typed
		if _, err := admissionService(t, pool, start, 0x44).RegisterStudent(ctx, registration); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("signing up as %q was answered %v, want ErrInvalidEmail", tc.typed, err)
		}
		var forms int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM email_codes`).Scan(&forms); err != nil || forms != 0 {
			t.Errorf("%q left %d forms for %q (%v)", tc.typed, forms, tc.listed, err)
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
	setPasswordWithTheCode(t, pool, studentRegistration().Email)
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
	setPasswordWithTheCode(t, pool, studentRegistration().Email)
	now := time.Now().UTC()
	repository := sessionRepository(t, pool, now)
	grant, err := repository.Login(context.Background(), LoginRequest{
		Email: email, Password: config.NewSecret(chosenWithTheCode), RequestID: "request-login",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := now.Add(repository.window(RoleAdmin).AbsoluteExpiry()); !grant.Session.AbsoluteExpiresAt.Equal(want) {
		t.Fatalf("the session ends at %s, want the admin limit %s", grant.Session.AbsoluteExpiresAt, want)
	}
}
