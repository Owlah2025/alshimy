//go:build integration

package identity

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	mathrand "math/rand/v2"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

// codeDesk is sign-up and reset with a clock that the test moves.
type codeDesk struct {
	*testing.T
	pool     *pgxpool.Pool
	codes    *EmailCodes
	signUp   *AdmissionService
	recovery *RecoveryService
	clock    *time.Time
	mutex    *sync.Mutex
}

func (d *codeDesk) at(moment time.Time) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	*d.clock = moment
}

func (d *codeDesk) after(wait time.Duration) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	*d.clock = d.clock.Add(wait)
}

func (d *codeDesk) now() time.Time {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return *d.clock
}

func newCodeDesk(t *testing.T, dailyLimit int64) *codeDesk {
	t.Helper()
	pool := admissionPool(t)
	start := time.Now().UTC().Truncate(24 * time.Hour).Add(10 * time.Hour)
	d := &codeDesk{T: t, pool: pool, clock: &start, mutex: &sync.Mutex{}}
	writer, err := outbox.NewWriter("test-v1", bytes.Repeat([]byte{0x51}, 32))
	if err != nil {
		t.Fatal(err)
	}
	if d.codes, err = NewEmailCodes(EmailCodesOptions{
		Pool: pool, Outbox: writer, Pepper: config.NewSecret(strings.Repeat("p", 32)), TTL: 10 * time.Minute,
		DailyLimit: dailyLimit, Now: d.now, Random: rand.Reader,
	}); err != nil {
		t.Fatal(err)
	}
	d.codes.floor = 0
	repository := sessionRepository(t, pool, start)
	repository.now = d.now
	if d.signUp, err = NewAdmissionService(AdmissionServiceOptions{Codes: d.codes, Compromised: clearCompromisedSource(), Sessions: repository}); err != nil {
		t.Fatal(err)
	}
	if d.recovery, err = NewRecoveryService(RecoveryServiceOptions{
		Codes: d.codes, Compromised: clearCompromisedSource(), ResetTTL: 15 * time.Minute,
	}); err != nil {
		t.Fatal(err)
	}
	return d
}

func (d *codeDesk) exec(sql string, args ...any) {
	d.Helper()
	if _, err := d.pool.Exec(context.Background(), sql, args...); err != nil {
		d.Fatal(err)
	}
}

func (d *codeDesk) count(sql string, args ...any) int {
	d.Helper()
	var n int
	if err := d.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		d.Fatal(err)
	}
	return n
}

// places are networks that have nothing to do with each other.
func place(n int) netip.Addr {
	return netip.AddrFrom4([4]byte{198, 18, byte(n / 250), byte(n%250 + 1)})
}

// ask sends the form of a purpose.
func (d *codeDesk) ask(purpose codePurpose, email string, network netip.Addr) (VerificationChallenge, error) {
	if purpose == resetCode {
		return d.recovery.RequestPasswordReset(context.Background(), PasswordResetRequest{Email: email, Network: network, RequestID: "request-ask"})
	}
	return d.signUp.RegisterStudent(context.Background(), StudentRegistration{
		FullName: "سارة أحمد محمود", Email: email, Password: fastPassword, Network: network, RequestID: "request-ask",
	})
}

func (d *codeDesk) mustAsk(purpose codePurpose, email string, network netip.Addr) VerificationChallenge {
	d.Helper()
	challenge, err := d.ask(purpose, email, network)
	if err != nil {
		d.Fatalf("asking for a code to %s: %v", purpose, err)
	}
	return challenge
}

func (d *codeDesk) again(id string, network netip.Addr) (VerificationChallenge, error) {
	return d.codes.AskAgain(context.Background(), id, network, "request-again")
}

// try enters a code and says what came out as a word, so that two answers can be
// compared.
func (d *codeDesk) try(purpose codePurpose, id, code string) error {
	if purpose == resetCode {
		_, err := d.recovery.ProvePasswordReset(context.Background(), id, code, "request-try")
		return err
	}
	_, err := d.signUp.VerifyEmailOTP(context.Background(), id, code, "request-try")
	return err
}

// fastPassword is long enough; each hash costs a fraction of a second.
var fastPassword = config.NewSecret("invented passphrase 48 lanterns")

type mail struct{ to, code, template string }

// mailsOf are the emails with a code of one form, in their order.
func mailsOf(t *testing.T, pool *pgxpool.Pool, challenge string) []mail {
	t.Helper()
	ctx := context.Background()
	writer, err := outbox.NewWriter("test-v1", bytes.Repeat([]byte{0x51}, 32))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `
		SELECT e.id::text, e.event_type, e.schema_version, e.source_module, e.aggregate_type, e.aggregate_id::text, e.aggregate_revision,
		       p.key_version, p.nonce, p.ciphertext
		  FROM outbox_events e JOIN outbox_protected_payloads p ON p.event_id = e.id
		 WHERE e.aggregate_type = 'EMAIL_CODE' AND e.aggregate_id = $1::uuid ORDER BY e.aggregate_revision`, challenge)
	if err != nil {
		t.Fatal(err)
	}
	mails, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mail, error) {
		var event outbox.Event
		var stored outbox.StoredProtectedPayload
		if err := row.Scan(&event.ID, &event.Type, &event.SchemaVersion, &event.SourceModule, &event.AggregateType, &event.AggregateID,
			&event.AggregateRevision, &stored.KeyVersion, &stored.Nonce, &stored.Ciphertext); err != nil {
			return mail{}, err
		}
		var payload outbox.VerificationCodeDelivery
		if err := writer.OpenProtectedPayload(ctx, event, stored, &payload); err != nil {
			return mail{}, err
		}
		return mail{payload.Destination, payload.Code, payload.TemplateContract}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return mails
}

func (d *codeDesk) code(challenge string) string {
	d.Helper()
	mails := mailsOf(d.T, d.pool, challenge)
	if len(mails) == 0 {
		d.Fatal("no email with a code went out")
	}
	return mails[len(mails)-1].code
}

// another is a code that is not this one.
func another(code string) string {
	if code[0] == '9' {
		return "0" + code[1:]
	}
	return string(code[0]+1) + code[1:]
}

// FR-004, SC-006: whatever an address is, every step of a form for it answers the
// same: the first answer, the tries, asking again, the waiting time, the limits
// and the end. In the middle of it the owner signs up, is stopped, or deletes the
// account.
func TestNoStepTellsWhoHasAnAccount(t *testing.T) {
	const owner = "owner@example.com"
	account := func(status AccountStatus) func(*codeDesk) {
		return func(d *codeDesk) { insertSessionAccount(d.T, d.pool, owner, status, true) }
	}
	admins := func(d *codeDesk) {
		d.exec(`WITH made AS (INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
			VALUES ($1, $1, 'ADMIN', 'ACTIVE', 'مشرف تجريبي واحد', now()) RETURNING id)
			INSERT INTO password_credentials (account_id, password_hash, state) SELECT id, '$argon2id$invented', 'ACTIVE' FROM made`, owner)
	}
	deleted := func(d *codeDesk) {
		insertSessionAccount(d.T, d.pool, owner, StatusActive, true)
		deleteAccounts(d)
	}
	nothing := func(*codeDesk) {}
	for name, situation := range map[string]struct{ before, during func(*codeDesk) }{
		"new":                          {nothing, nothing},
		"active":                       {account(StatusActive), nothing},
		"stopped":                      {account(StatusSuspended), nothing},
		"deleted":                      {deleted, nothing},
		"an admin's":                   {admins, nothing},
		"the owner signs up meanwhile": {nothing, func(d *codeDesk) { ownerSignsUp(d, owner) }},
		"stopped meanwhile":            {account(StatusActive), func(d *codeDesk) { d.exec(`UPDATE accounts SET status = 'SUSPENDED'`) }},
		"deleted meanwhile":            {account(StatusActive), deleteAccounts},
	} {
		for _, purpose := range []codePurpose{signUpCode, resetCode} {
			t.Run(string(purpose)+" "+name, func(t *testing.T) {
				d := newCodeDesk(t, 0)
				situation.before(d)
				if got, want := strings.Join(aStrangersForm(d, purpose, owner, situation.during), "\n"), strings.Join(theSameForEverybody(purpose), "\n"); got != want {
					t.Errorf("a stranger sees\n%s\nand not\n%s", got, want)
				}
			})
		}
	}
}

// ownerSignsUp makes the account while other forms for the address are open.
func ownerSignsUp(d *codeDesk, email string) {
	d.Helper()
	challenge := d.mustAsk(signUpCode, email, place(900))
	if err := d.try(signUpCode, challenge.ChallengeID, d.code(challenge.ChallengeID)); err != nil {
		d.Fatal(err)
	}
}

// deleteAccounts lets every student delete the account.
func deleteAccounts(d *codeDesk) {
	d.Helper()
	students, err := NewStudents(d.pool, d.codes)
	if err != nil {
		d.Fatal(err)
	}
	students.now = d.now
	rows, err := d.pool.Query(context.Background(), `SELECT id::text FROM accounts WHERE role = 'STUDENT' AND status <> 'DELETED'`)
	if err != nil {
		d.Fatal(err)
	}
	accounts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(accounts) == 0 {
		d.Fatalf("no account to delete: %v", err)
	}
	for _, id := range accounts {
		if err := students.DeleteOwn(context.Background(), AdminAction{
			Principal: Principal{AccountID: id, Role: RoleStudent, Status: StatusActive},
			Session:   Session{AccountID: id, AuthenticatedAt: d.now()}, Fresh: 10 * time.Minute, RequestID: "request-delete",
		}); err != nil {
			d.Fatal(err)
		}
	}
}

// aStrangersForm is everything somebody sees who fills in a form for an address
// that is not theirs, without its mailbox.
func aStrangersForm(d *codeDesk, purpose codePurpose, email string, meanwhile func(*codeDesk)) []string {
	d.Helper()
	var seen []string
	see := func(step string, challenge VerificationChallenge, err error) {
		line := step + ": " + fmt.Sprint(err)
		if err == nil {
			line = fmt.Sprintf("%s: %s, %d tries, ends in %s, again in %s", step, challenge.MaskedEmail, challenge.MaximumAttempts,
				challenge.ExpiresAt.Sub(d.now()), challenge.ResendAvailableAt.Sub(d.now()))
		}
		seen = append(seen, line)
	}
	guess := func(step string, id string) {
		for n := 1; n <= 6; n++ {
			seen = append(seen, fmt.Sprintf("%s %d: %v", step, n, d.try(purpose, id, "000000")))
		}
	}
	form, err := d.ask(purpose, email, place(1))
	see("the form", form, err)
	seen = append(seen, fmt.Sprint("a try: ", d.try(purpose, form.ChallengeID, "000000")))
	meanwhile(d)
	seen = append(seen, fmt.Sprint("a try after it: ", d.try(purpose, form.ChallengeID, "000000")))
	d.after(59 * time.Second)
	again, err := d.again(form.ChallengeID, place(1))
	see("again too soon", again, err)
	d.after(time.Second)
	again, err = d.again(form.ChallengeID, place(1))
	see("again", again, err)
	if again.ChallengeID != form.ChallengeID {
		d.Errorf("asking again changed the form")
	}
	guess("a try of the second", form.ChallengeID)
	d.after(10 * time.Minute)
	guess("after its end", form.ChallengeID)
	again, err = d.again(form.ChallengeID, place(1))
	see("a third", again, err)
	again, err = d.ask(purpose, email, place(1))
	see("another form", again, err)
	d.after(time.Minute)
	again, err = d.again(form.ChallengeID, place(1))
	see("the fifth from this network", again, err)
	d.after(22 * time.Hour)
	again, err = d.again(form.ChallengeID, place(2))
	see("too late", again, err)
	return seen
}

func theSameForEverybody(purpose codePurpose) []string {
	tries := map[codePurpose]int{signUpCode: 5, resetCode: 3}[purpose]
	guesses := func(step string, tries int) []string {
		var lines []string
		for n := 1; n <= 6; n++ {
			answer := error(ErrOTPInvalid)
			if n >= tries {
				answer = ErrOTPAttemptsExhausted
			}
			lines = append(lines, fmt.Sprintf("%s %d: %v", step, n, answer))
		}
		return lines
	}
	challenge := func(masked string) string {
		return fmt.Sprintf("%s, %d tries, ends in 10m0s, again in 1m0s", masked, tries)
	}
	return slices.Concat(
		[]string{
			"the form: " + challenge("ow***@e***.com"),
			"a try: " + ErrOTPInvalid.Error(),
			"a try after it: " + ErrOTPInvalid.Error(),
			"again too soon: " + ErrOTPResendTooSoon.Error(),
			"again: " + challenge(""),
		},
		guesses("a try of the second", tries),
		guesses("after its end", 7),
		[]string{
			"a third: " + challenge(""),
			"another form: " + challenge("ow***@e***.com"),
			"the fifth from this network: " + ErrCodeLimitReached.Error(),
			"too late: " + ErrCodeRequestOver.Error(),
		},
	)
}

// FR-004: for a decoy no email goes out, and what stands in the table about it has
// no address, no name and no password.
func TestADecoySendsNothingAndHoldsNothing(t *testing.T) {
	d := newCodeDesk(t, 0)
	insertSessionAccount(t, d.pool, "owner@example.com", StatusActive, true)
	known := d.mustAsk(signUpCode, "owner@example.com", place(1))
	unknown := d.mustAsk(resetCode, "nobody@example.com", place(1))
	d.after(time.Minute)
	for _, id := range []string{known.ChallengeID, unknown.ChallengeID} {
		if _, err := d.again(id, place(1)); err != nil {
			t.Fatal(err)
		}
		if mails := mailsOf(t, d.pool, id); len(mails) != 0 {
			t.Errorf("a decoy sent %d emails", len(mails))
		}
	}
	if n := d.count(`SELECT count(*) FROM outbox_events`); n != 0 {
		t.Errorf("%d events in the outbox", n)
	}
	if n := d.count(`SELECT count(*) FROM email_codes WHERE decoy AND num_nonnulls(normalized_email, email, full_name, password_hash, account_id) = 0`); n != 2 {
		t.Errorf("%d empty decoys, want 2", n)
	}
	// The code of another form does not open a decoy, and neither does any other.
	other := d.mustAsk(signUpCode, "new@example.com", place(1))
	if err := d.try(signUpCode, known.ChallengeID, d.code(other.ChallengeID)); !errors.Is(err, ErrOTPInvalid) {
		t.Errorf("the code of another form was answered %v", err)
	}
}

// SC-006: the middle of the answers for a known and for a new address differs by
// less than 10 ms, with the floor of the site.
func TestTheTimeOfAnAnswerDoesNotTellWhoHasAnAccount(t *testing.T) {
	d := newCodeDesk(t, 0)
	d.codes.floor = codeAnswerFloor
	insertSessionAccount(t, d.pool, "owner@example.com", StatusActive, true)
	const each = 100
	for _, purpose := range []codePurpose{signUpCode, resetCode} {
		took := map[string][]time.Duration{}
		for n := range each {
			for _, who := range []string{"known", "new"} {
				email := "owner@example.com"
				if who == "new" {
					email = fmt.Sprintf("new%d.%s@example.com", n, purpose)
				}
				// The hash of the password is made before anything is looked up, for
				// both the same, and would only blur the measurement.
				form := codeForm{purpose: purpose, normalizedEmail: email, email: email, network: place(n), requestID: "request-time",
					fullName: "سارة أحمد محمود", passwordHash: "$argon2id$invented"}
				started := time.Now()
				if _, err := d.codes.ask(context.Background(), form); err != nil {
					t.Fatal(err)
				}
				took[who] = append(took[who], time.Since(started))
			}
			d.after(5 * time.Hour)
		}
		middle := func(who string) time.Duration {
			slices.Sort(took[who])
			return took[who][each/2]
		}
		if difference := (middle("known") - middle("new")).Abs(); difference > 10*time.Millisecond || middle("new") < codeAnswerFloor {
			t.Errorf("%s: %s for a known address and %s for a new one", purpose, middle("known"), middle("new"))
		}
	}
}

// FR-005: 6 codes for an address and a purpose in 24 hours, 4 of them from one
// network, 30 for a network; the purposes are counted apart, and nothing depends
// on Redis or on whether there is an account.
func TestHowManyCodesInADay(t *testing.T) {
	for name, known := range map[string]bool{"a known address": true, "a new address": false} {
		for _, purpose := range []codePurpose{signUpCode, resetCode} {
			t.Run(string(purpose)+" of "+name, func(t *testing.T) {
				d := newCodeDesk(t, 0)
				if known {
					insertSessionAccount(t, d.pool, "one@example.com", StatusActive, true)
				}
				for n := range 4 {
					d.mustAsk(purpose, "one@example.com", place(1))
					if n == 0 {
						d.after(time.Hour)
					}
				}
				if _, err := d.ask(purpose, "one@example.com", place(1)); !errors.Is(err, ErrCodeLimitReached) {
					t.Errorf("the fifth from one network: %v", err)
				}
				d.mustAsk(purpose, "one@example.com", place(2))
				d.mustAsk(purpose, "one@example.com", place(3))
				if _, err := d.ask(purpose, "one@example.com", place(4)); !errors.Is(err, ErrCodeLimitReached) {
					t.Errorf("the seventh: %v", err)
				}
				other := map[codePurpose]codePurpose{signUpCode: resetCode, resetCode: signUpCode}[purpose]
				d.mustAsk(other, "one@example.com", place(1))
				d.mustAsk(purpose, "two@example.com", place(1))
				if n := d.count(`SELECT count(*) FROM email_code_requests`); n != 8 {
					t.Errorf("%d lines for 8 codes: a refused one must not count", n)
				}
				// The first one is a day old, the others an hour less.
				d.after(23*time.Hour + time.Second)
				d.mustAsk(purpose, "one@example.com", place(5))
				if _, err := d.ask(purpose, "one@example.com", place(5)); !errors.Is(err, ErrCodeLimitReached) {
					t.Errorf("a second one after a day: %v", err)
				}
			})
		}
	}
}

func TestHowManyCodesForOneNetwork(t *testing.T) {
	d := newCodeDesk(t, 0)
	insertSessionAccount(t, d.pool, "a1@example.com", StatusActive, true)
	home := netip.MustParseAddr("2001:db8:1:2:aaaa::1")
	for n := range 30 {
		purpose, network := signUpCode, home
		if n%2 == 1 {
			// The last 64 bits change by themselves.
			purpose, network = resetCode, netip.MustParseAddr(fmt.Sprintf("2001:db8:1:2:bbbb::%x", n+1))
		}
		d.mustAsk(purpose, fmt.Sprintf("a%d@example.com", n), network)
	}
	if _, err := d.ask(resetCode, "another@example.com", home); !errors.Is(err, ErrCodeLimitReached) {
		t.Errorf("the 31st for a network: %v", err)
	}
	d.mustAsk(resetCode, "another@example.com", netip.MustParseAddr("2001:db8:1:3::1"))
	// An IPv4 address is the same network when it arrives as an IPv6 one.
	for range 4 {
		d.mustAsk(signUpCode, "mapped@example.com", netip.MustParseAddr("192.0.2.1"))
	}
	if _, err := d.ask(signUpCode, "mapped@example.com", netip.MustParseAddr("::ffff:192.0.2.1")); !errors.Is(err, ErrCodeLimitReached) {
		t.Errorf("a mapped address: %v", err)
	}
}

func TestRequestsAtOnceAreCountedOneAfterTheOther(t *testing.T) {
	d := newCodeDesk(t, 100)
	// 90 of the day are used.
	d.exec(`INSERT INTO email_code_requests (purpose, address_key, network_key, asked_at)
		SELECT 'signup', sha256(('a' || n)::bytea), sha256(('n' || n)::bytea), $1 FROM generate_series(1, 90) n`, d.now().Add(-time.Hour))
	atOnce := func(times int, ask func(n int) error) (accepted int, refusals []error) {
		var wait sync.WaitGroup
		var mutex sync.Mutex
		for n := range times {
			wait.Go(func() {
				err := ask(n)
				mutex.Lock()
				defer mutex.Unlock()
				if err == nil {
					accepted++
				} else {
					refusals = append(refusals, err)
				}
			})
		}
		wait.Wait()
		return accepted, refusals
	}
	// 20 for one address, from as many networks.
	accepted, refusals := atOnce(20, func(n int) error { _, err := d.ask(resetCode, "one@example.com", place(n)); return err })
	if accepted != 6 || slices.ContainsFunc(refusals, func(err error) bool { return !errors.Is(err, ErrCodeLimitReached) }) {
		t.Errorf("%d of 20 were accepted, and %v", accepted, refusals)
	}
	// 50 forms of 50 addresses and 50 networks have four left.
	accepted, refusals = atOnce(50, func(n int) error {
		_, err := d.ask(resetCode, fmt.Sprintf("many%d@example.com", n), place(100+n))
		return err
	})
	var full *EmailDayFullError
	if accepted != 4 || slices.ContainsFunc(refusals, func(err error) bool { return !errors.As(err, &full) }) {
		t.Errorf("%d of 50 were accepted, and %v", accepted, refusals)
	}
	if n := d.count(`SELECT count(*) FROM email_code_requests`); n != 100 {
		t.Errorf("%d lines, want 100", n)
	}
}

// FR-005: the day's emails. A decoy uses one up like a real one, so the next
// answer does not tell which it was.
func TestTheDaysEmails(t *testing.T) {
	for name, known := range map[string]bool{"a known address": true, "a new address": false} {
		t.Run(name, func(t *testing.T) {
			d := newCodeDesk(t, 100)
			if known {
				insertSessionAccount(t, d.pool, "one@example.com", StatusActive, true)
			}
			midnight := d.now().Truncate(24 * time.Hour)
			d.exec(`INSERT INTO email_code_requests (purpose, address_key, network_key, asked_at)
				SELECT 'reset', sha256(('a' || n)::bytea), sha256(('n' || n)::bytea), $1::timestamptz + n * interval '1 second' FROM generate_series(0, 98) n`, midnight)
			// Those of yesterday are over.
			d.exec(`INSERT INTO email_code_requests (purpose, address_key, network_key, asked_at) VALUES ('reset', sha256('y'), sha256('y'), $1)`, midnight.Add(-time.Second))
			if until, err := d.codes.Until(context.Background()); err != nil || until != nil {
				t.Errorf("at 99 the forms are closed until %v, %v", until, err)
			}
			d.mustAsk(signUpCode, "one@example.com", place(1))
			before := d.count(`SELECT count(*) FROM email_codes`) + d.count(`SELECT count(*) FROM email_code_requests`)
			for _, email := range []string{"one@example.com", "two@example.com"} {
				for _, purpose := range []codePurpose{signUpCode, resetCode} {
					var full *EmailDayFullError
					if _, err := d.ask(purpose, email, place(2)); !errors.As(err, &full) || !full.ResumeAt.Equal(midnight.Add(24*time.Hour)) {
						t.Errorf("at 100 %s for %s: %v", purpose, email, err)
					}
				}
			}
			if after := d.count(`SELECT count(*) FROM email_codes`) + d.count(`SELECT count(*) FROM email_code_requests`); after != before {
				t.Error("a refused form left a row")
			}
			d.after(31 * time.Second)
			if until, err := d.codes.Until(context.Background()); err != nil || until == nil || !until.Equal(midnight.Add(24*time.Hour)) {
				t.Errorf("at 100 the page is told %v, %v", until, err)
			}
			d.at(midnight.Add(24 * time.Hour))
			d.mustAsk(signUpCode, "two@example.com", place(2))
		})
	}
}

func TestAnswersCountAndAPauseCloses(t *testing.T) {
	d := newCodeDesk(t, 100)
	d.exec(`INSERT INTO email_code_requests (purpose, address_key, network_key, asked_at)
		SELECT 'reset', sha256(('a' || n)::bytea), sha256(('n' || n)::bytea), $1 FROM generate_series(1, 99) n`, d.now().Add(-time.Hour))
	sentAnswer(d, d.now().Add(-time.Minute))
	var full *EmailDayFullError
	if _, err := d.ask(signUpCode, "one@example.com", place(1)); !errors.As(err, &full) {
		t.Errorf("99 codes and an answer: %v", err)
	}

	d = newCodeDesk(t, 0)
	pause := d.now().Add(3 * time.Hour)
	d.exec(`INSERT INTO service_checks (name, ok, detail, checked_at) VALUES ('email', false, jsonb_build_object('paused_until', $1::text), now())`,
		pause.Format(time.RFC3339))
	for _, purpose := range []codePurpose{signUpCode, resetCode} {
		if _, err := d.ask(purpose, "one@example.com", place(1)); !errors.As(err, &full) || !full.ResumeAt.Equal(pause) {
			t.Errorf("while the provider refuses, %s: %v", purpose, err)
		}
	}
	d.at(pause)
	d.mustAsk(signUpCode, "one@example.com", place(1))
}

// sentAnswer is an answer of 006 that went out by email.
func sentAnswer(d *codeDesk, at time.Time) {
	d.Helper()
	d.exec(`ALTER TABLE answer_deliveries DROP CONSTRAINT IF EXISTS answer_deliveries_question_id_fkey`)
	d.exec(`INSERT INTO answer_deliveries (question_id, revision, channel, status, attempts, sent_at, next_attempt_at, created_at)
		VALUES (gen_random_uuid(), 1, 'email', 'sent', 1, $1, $1, $1)`, at)
}

// FR-005 across the border of a day, for a real form and for a decoy.
func TestAFormAcrossTheBorderOfADay(t *testing.T) {
	for name, known := range map[string]bool{"a real form": false, "a decoy": true} {
		t.Run(name, func(t *testing.T) {
			d := newCodeDesk(t, 0)
			if known {
				insertSessionAccount(t, d.pool, "one@example.com", StatusActive, true)
			}
			start := d.now()
			form := d.mustAsk(signUpCode, "one@example.com", place(1))
			d.at(start.Add(21*time.Hour + 59*time.Minute))
			if _, err := d.again(form.ChallengeID, place(1)); err != nil {
				t.Fatalf("just before 22 hours: %v", err)
			}
			d.at(start.Add(22*time.Hour + time.Minute))
			if _, err := d.again(form.ChallengeID, place(1)); !errors.Is(err, ErrCodeRequestOver) {
				t.Errorf("after 22 hours: %v", err)
			}
			// Its last code works for its whole ten minutes, also over the hourly job.
			d.at(start.Add(22*time.Hour + 8*time.Minute + 59*time.Second))
			if err := CleanEmailCodes(context.Background(), d.pool, d.now()); err != nil {
				t.Fatal(err)
			}
			if n := d.count(`SELECT count(*) FROM email_codes`); n != 1 {
				t.Errorf("the job left %d forms after 22 hours", n)
			}
			if !known {
				if err := d.try(signUpCode, form.ChallengeID, d.code(form.ChallengeID)); err != nil {
					t.Errorf("the last code in its tenth minute: %v", err)
				}
			}
			d.at(start.Add(23 * time.Hour))
			if err := CleanEmailCodes(context.Background(), d.pool, d.now()); err != nil {
				t.Fatal(err)
			}
			if n := d.count(`SELECT count(*) FROM email_codes`); n != 0 {
				t.Errorf("%d forms after 23 hours", n)
			}
			// The form is gone and its two codes still count.
			if n := d.count(`SELECT count(*) FROM email_code_requests`); n != 2 {
				t.Errorf("%d lines after 23 hours", n)
			}
			for n := range 4 {
				d.mustAsk(signUpCode, "one@example.com", place(2+n))
			}
			if _, err := d.ask(signUpCode, "one@example.com", place(9)); !errors.Is(err, ErrCodeLimitReached) {
				t.Errorf("the seventh code in 24 hours: %v", err)
			}
			d.at(start.Add(24 * time.Hour))
			if err := CleanEmailCodes(context.Background(), d.pool, d.now()); err != nil {
				t.Fatal(err)
			}
			d.mustAsk(signUpCode, "one@example.com", place(9))
		})
	}
}

// No order of forms, repeats and runs of the job gives an address a seventh code
// in any 24 hours, a fifth from one network, or a network a 31st.
func TestNoOrderGivesOneCodeMore(t *testing.T) {
	d := newCodeDesk(t, 0)
	insertSessionAccount(t, d.pool, "known@example.com", StatusActive, true)
	random := mathrand.New(mathrand.NewPCG(7, 2026))
	type sent struct {
		purpose codePurpose
		address string
		network int
		at      time.Time
	}
	ctx := context.Background()
	seventh, order := 0, 0
	for order = range 500 {
		d.exec(`TRUNCATE email_codes, email_code_requests`)
		var given []sent
		type open struct {
			id string
			sent
		}
		var forms []open
		for range 25 {
			step := sent{
				purpose: []codePurpose{signUpCode, resetCode}[random.IntN(2)],
				address: []string{"known@example.com", "new@example.com"}[random.IntN(2)],
				network: random.IntN(3),
			}
			var err error
			switch choice := random.IntN(10); {
			case choice < 4 || len(forms) == 0:
				var challenge VerificationChallenge
				challenge, err = d.codes.ask(ctx, codeForm{purpose: step.purpose, normalizedEmail: step.address, email: step.address, network: place(step.network),
					requestID: "request-order", fullName: "سارة أحمد محمود", passwordHash: "$argon2id$invented"})
				if err == nil {
					forms = append(forms, open{challenge.ChallengeID, step})
				}
			case choice < 9:
				form := forms[random.IntN(len(forms))]
				step.purpose, step.address = form.purpose, form.address
				_, err = d.again(form.id, place(step.network))
			default:
				err = errors.Join(errors.New("the job"), CleanEmailCodes(ctx, d.pool, d.now()))
			}
			if err == nil {
				step.at = d.now()
				given = append(given, step)
			} else if errors.Is(err, ErrCodeLimitReached) {
				seventh++
			}
			d.after(time.Duration(random.Int64N(int64(3 * time.Hour))))
		}
		for i, last := range given {
			address, network, both := 0, 0, 0
			for _, earlier := range given[:i+1] {
				if last.at.Sub(earlier.at) >= 24*time.Hour {
					continue
				}
				sameAddress := earlier.address == last.address && earlier.purpose == last.purpose
				if sameAddress {
					address++
				}
				if earlier.network == last.network {
					network++
				}
				if sameAddress && earlier.network == last.network {
					both++
				}
			}
			if address > 6 || both > 4 || network > 30 {
				t.Fatalf("order %d gave %d codes to an address, %d of them from one network, and %d to a network", order, address, both, network)
			}
		}
	}
	if order != 499 || seventh < 100 {
		t.Fatalf("%d orders met the limit %d times, so this test proves too little", order+1, seventh)
	}
}
