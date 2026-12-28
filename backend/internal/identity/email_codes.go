package identity

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

// The numbers of FR-005 and research R3. A code has six digits, so what protects
// it is how often somebody may try.
const (
	codesPerAddress            = 6
	codesPerAddressAndNetwork  = 4
	codesPerNetwork            = 30
	codesCountedFor            = 24 * time.Hour
	codeRepeatedFor            = 22 * time.Hour
	codeFormKeptFor            = 23 * time.Hour
	codeAnswerFloor            = 75 * time.Millisecond
	emailDayCountedAtMostEvery = 30 * time.Second
	// PasswordResetMaxAttempts is lower than the one of sign-up: this code opens an
	// account that exists.
	PasswordResetMaxAttempts = 3
)

var (
	// ErrCodeLimitReached refuses a further code. It does not say whether the
	// address or the network used them up.
	ErrCodeLimitReached = errors.New("no further code is sent for now")
	// ErrCodeRequestOver refuses asking again for a form that is used, too old or
	// unknown. The page begins with the form.
	ErrCodeRequestOver = errors.New("the request for a code is over")
)

// EmailDayFullError refuses every form while no email can go out.
type EmailDayFullError struct{ ResumeAt time.Time }

func (*EmailDayFullError) Error() string { return "the emails of this day are used up" }

type codePurpose string

const (
	signUpCode codePurpose = "signup"
	resetCode  codePurpose = "reset"
)

type codeKind struct {
	digestDomain    string
	event, template string
	tries           int
}

var codeKinds = map[codePurpose]codeKind{
	signUpCode: {emailOTPDomain, "identity.email_verification_code_requested", "student-email-verification-otp-v1", EmailOTPMaxAttempts},
	resetCode:  {"alshimy-password-reset-otp-v1", "identity.password_reset_requested", "account-password-reset-otp-v1", PasswordResetMaxAttempts},
}

// EmailCodes sends codes by email and checks them, for signing up and for a new
// password. A form that can lead nowhere, because of who has an account and who
// has none, gets a row like every other one, a decoy: the same lines of code count
// its tries, end it and refuse it, so no answer tells the two apart (research R2).
type EmailCodes struct {
	pool       *pgxpool.Pool
	outbox     *outbox.Writer
	pepper     EmailOTPPepper
	ttl        time.Duration
	dailyLimit int64
	floor      time.Duration
	now        func() time.Time

	random   io.Reader
	randomMu sync.Mutex

	dayMu      sync.Mutex
	dayUntil   *time.Time
	dayChecked time.Time
}

type EmailCodesOptions struct {
	Pool   *pgxpool.Pool
	Outbox *outbox.Writer
	Pepper config.Secret
	TTL    time.Duration
	// DailyLimit is how many emails the provider takes a day; 0 is no limit.
	DailyLimit int64
	Now        func() time.Time
	Random     io.Reader
}

func NewEmailCodes(options EmailCodesOptions) (*EmailCodes, error) {
	if options.Pool == nil || options.Outbox == nil || options.Now == nil || options.Random == nil {
		return nil, errors.New("codes by email need a database, an outbox, a clock and randomness")
	}
	if options.TTL <= 0 || options.DailyLimit < 0 {
		return nil, errors.New("the life of a code and the emails of a day must be set")
	}
	pepper, err := NewEmailOTPPepper(options.Pepper)
	if err != nil {
		return nil, err
	}
	return &EmailCodes{
		pool: options.Pool, outbox: options.Outbox, pepper: pepper, ttl: options.TTL, dailyLimit: options.DailyLimit,
		floor: codeAnswerFloor, now: options.Now, random: options.Random,
	}, nil
}

// VerificationChallenge is what a page needs to wait for a code. Its id
// authenticates nobody.
type VerificationChallenge struct {
	ChallengeID string
	// MaskedEmail is empty when somebody asks again: for a decoy the server does
	// not know the address, and the page has shown it already.
	MaskedEmail       string
	ExpiresAt         time.Time
	ResendAvailableAt time.Time
	MaximumAttempts   int
}

// codeForm is one form that asks for a code.
type codeForm struct {
	purpose                codePurpose
	normalizedEmail, email string
	network                netip.Addr
	requestID              string
	// Of a sign-up. They stay beside their code until it is entered.
	fullName, passwordHash string
}

func (c *EmailCodes) challenge(purpose codePurpose, id string, sentAt time.Time) VerificationChallenge {
	return VerificationChallenge{
		ChallengeID: id, ExpiresAt: sentAt.Add(c.ttl), ResendAvailableAt: sentAt.Add(EmailOTPResendCooldown),
		MaximumAttempts: codeKinds[purpose].tries,
	}
}

// ask writes a form with its code and sends the email. Everything that costs time
// and can fail happens before the address is looked up.
func (c *EmailCodes) ask(ctx context.Context, form codeForm) (VerificationChallenge, error) {
	id := uuid.NewString()
	sending, err := c.prepare(ctx, form.purpose, id)
	if err != nil {
		return VerificationChallenge{}, err
	}
	address, network, err := c.keys(form.normalizedEmail, form.network)
	if err != nil {
		return VerificationChallenge{}, err
	}
	defer c.hold(time.Now())

	var sentAt time.Time
	err = pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		sentAt, err = c.mayAsk(ctx, tx, form.purpose, address, network)
		if err != nil {
			return err
		}
		account, open, err := reachable(ctx, tx, form)
		if err != nil {
			return err
		}
		digest := sending.digest
		var typed struct{ normalized, email, name, hash *string }
		if !open {
			digest = sending.noDigest
		} else if form.purpose == signUpCode {
			typed.normalized, typed.email, typed.name, typed.hash = &form.normalizedEmail, &form.email, &form.fullName, &form.passwordHash
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO email_codes (id, purpose, address_key, decoy, normalized_email, email, full_name, password_hash, account_id,
			                         code_digest, sent_at, expires_at, created_at)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9::uuid, $10, $11, $12, $11)`,
			id, form.purpose, address, !open, typed.normalized, typed.email, typed.name, typed.hash, account.id,
			digest, sentAt, sentAt.Add(c.ttl)); err != nil {
			return unnamed("writing a form", err)
		}
		if err := countCode(ctx, tx, form.purpose, address, network, sentAt); err != nil {
			return err
		}
		if !open {
			return nil
		}
		if form.purpose == signUpCode {
			account.email = form.email
		}
		return c.send(ctx, tx, codeEmail{form.purpose, id, 1, account, sentAt, form.requestID}, sending)
	})
	if err != nil {
		return VerificationChallenge{}, err
	}
	challenge := c.challenge(form.purpose, id, sentAt)
	challenge.MaskedEmail = MaskEmail(form.email)
	return challenge, nil
}

// AskAgain sends a new code for a form; the old one is dead with it. It serves both
// purposes, a decoy like a real form.
func (c *EmailCodes) AskAgain(ctx context.Context, challengeID string, network netip.Addr, requestID string) (VerificationChallenge, error) {
	requestID, err := validateRequestID(requestID)
	if err != nil {
		return VerificationChallenge{}, err
	}
	id, err := uuid.Parse(challengeID)
	if err != nil {
		return VerificationChallenge{}, ErrCodeRequestOver
	}
	defer c.hold(time.Now())

	var purpose codePurpose
	var address []byte
	err = c.pool.QueryRow(ctx, `SELECT purpose, address_key FROM email_codes WHERE id = $1`, id).Scan(&purpose, &address)
	if errors.Is(err, pgx.ErrNoRows) {
		return VerificationChallenge{}, ErrCodeRequestOver
	}
	if err != nil {
		return VerificationChallenge{}, unnamed("finding a form", err)
	}
	sending, err := c.prepare(ctx, purpose, id.String())
	if err != nil {
		return VerificationChallenge{}, err
	}
	from, err := c.networkKey(network)
	if err != nil {
		return VerificationChallenge{}, err
	}

	var sentAt time.Time
	err = pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		if err := lockCodes(ctx, tx, address, from); err != nil {
			return err
		}
		now := c.now().UTC()
		var decoy, used bool
		var lastSent, created time.Time
		var email *string
		var accountID *string
		var sends int
		err := tx.QueryRow(ctx, `SELECT decoy, used_at IS NOT NULL, sent_at, created_at, email, account_id::text, sends FROM email_codes WHERE id = $1`, id).
			Scan(&decoy, &used, &lastSent, &created, &email, &accountID, &sends)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrCodeRequestOver
		case err != nil:
			return unnamed("reading a form", err)
		case used || !now.Before(created.Add(codeRepeatedFor)):
			return ErrCodeRequestOver
		case now.Before(lastSent.Add(EmailOTPResendCooldown)):
			return ErrOTPResendTooSoon
		}
		if err := c.withinLimits(ctx, tx, purpose, address, from, now); err != nil {
			return err
		}
		sentAt = now
		// An account that was stopped since keeps its form, and gets no email.
		account, sendable := recoverableAccount{}, !decoy
		if sendable && purpose == resetCode {
			if account, sendable, err = recoverable(ctx, tx, `a.id = $1::uuid`, *accountID, ""); err != nil {
				return err
			}
		} else if sendable {
			account.email = *email
		}
		digest := sending.digest
		if !sendable {
			digest = sending.noDigest
		}
		if _, err := tx.Exec(ctx, `UPDATE email_codes SET code_digest = $2, tries = 0, sends = sends + 1, sent_at = $3, expires_at = $4 WHERE id = $1`,
			id, digest, sentAt, sentAt.Add(c.ttl)); err != nil {
			return unnamed("writing the next code of a form", err)
		}
		if err := countCode(ctx, tx, purpose, address, from, sentAt); err != nil {
			return err
		}
		if !sendable {
			return nil
		}
		return c.send(ctx, tx, codeEmail{purpose, id.String(), sends + 1, account, sentAt, requestID}, sending)
	})
	if err != nil {
		return VerificationChallenge{}, err
	}
	return c.challenge(purpose, id.String(), sentAt), nil
}

// provenForm is a form whose code was entered.
type provenForm struct {
	id        string
	address   []byte
	accountID *string
	// Of a sign-up.
	normalizedEmail, email, fullName, passwordHash *string
}

// prove checks a code. accept does, in the same transaction, what the code is good
// for, and says false when it is good for nothing any more: the answer is then the
// one for a wrong code. A failed try is written although the call fails.
func (c *EmailCodes) prove(
	ctx context.Context, purpose codePurpose, challengeID, typed, requestID string,
	accept func(ctx context.Context, tx pgx.Tx, form provenForm, now time.Time) (bool, error),
) error {
	id, err := uuid.Parse(challengeID)
	if err != nil {
		return ErrOTPInvalid
	}
	// What is no code is no guess either, and costs none.
	code, ok := NormalizeEmailOTPInput(typed)
	if !ok {
		return ErrOTPInvalid
	}
	kind := codeKinds[purpose]
	var refused error
	err = pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		form := provenForm{id: id.String()}
		err := tx.QueryRow(ctx, `SELECT address_key FROM email_codes WHERE id = $1 AND purpose = $2`, id, purpose).Scan(&form.address)
		if errors.Is(err, pgx.ErrNoRows) {
			refused = ErrOTPInvalid
			return nil
		}
		if err != nil {
			return unnamed("finding a form", err)
		}
		// Whoever changes a form holds its address, so the row below is as it stays.
		if err := lockKey(ctx, tx, form.address); err != nil {
			return err
		}
		var decoy, used bool
		var digest []byte
		var expires time.Time
		var tries int
		err = tx.QueryRow(ctx, `
			SELECT decoy, used_at IS NOT NULL, code_digest, expires_at, tries, account_id::text, normalized_email, email, full_name, password_hash
			  FROM email_codes WHERE id = $1`, id,
		).Scan(&decoy, &used, &digest, &expires, &tries, &form.accountID, &form.normalizedEmail, &form.email, &form.fullName, &form.passwordHash)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return unnamed("reading a form", err)
		}
		now := c.now().UTC()
		switch {
		case err != nil || used || !now.Before(expires):
			refused = ErrOTPInvalid
			return nil
		case tries >= kind.tries:
			refused = ErrOTPAttemptsExhausted
			return nil
		}
		if c.pepper.matches(kind.digestDomain, form.id, code, digest) && !decoy {
			accepted, err := accept(ctx, tx, form, now)
			if err != nil || accepted {
				return err
			}
		}
		refused = ErrOTPInvalid
		if _, err := tx.Exec(ctx, `UPDATE email_codes SET tries = tries + 1 WHERE id = $1`, id); err != nil {
			return unnamed("counting a try", err)
		}
		if tries+1 < kind.tries {
			return nil
		}
		refused = ErrOTPAttemptsExhausted
		if form.accountID == nil {
			return nil
		}
		var revision int
		if err := tx.QueryRow(ctx, `SELECT revision FROM accounts WHERE id = $1::uuid`, form.accountID).Scan(&revision); err != nil {
			return unnamed("reading the account of a form", err)
		}
		return appendIdentitySecurityEvent(ctx, tx, securityEventAppend{
			eventType: "PASSWORD_RESET_CODE_EXHAUSTED", accountID: *form.accountID, revision: revision, requestID: requestID,
			evidence: map[string]any{"schema_version": 1, "attempt_limit": kind.tries},
		})
	})
	if err != nil {
		return err
	}
	return refused
}

// useForm ends a form whose code was accepted. Nothing that was typed stays in it.
func useForm(ctx context.Context, tx pgx.Tx, id string, now time.Time) error {
	if _, err := tx.Exec(ctx, `
		UPDATE email_codes SET used_at = $2, account_id = NULL, normalized_email = NULL, email = NULL, full_name = NULL, password_hash = NULL
		 WHERE id = $1::uuid`, id, now); err != nil {
		return unnamed("using up a form", err)
	}
	return nil
}

// makeDecoys turns the open forms that where names into decoys. Their tries, times
// and ends go on, so whoever has one open sees no difference (research R2). The
// caller holds the lock of the address.
func makeDecoys(ctx context.Context, tx pgx.Tx, where string, args ...any) error {
	if _, err := tx.Exec(ctx, `
		UPDATE email_codes
		   SET decoy = true, account_id = NULL, normalized_email = NULL, email = NULL, full_name = NULL, password_hash = NULL,
		       code_digest = sha256(uuid_send(gen_random_uuid()) || uuid_send(gen_random_uuid()))
		 WHERE NOT decoy AND used_at IS NULL AND `+where, args...); err != nil {
		return unnamed("turning forms into decoys", err)
	}
	return nil
}

// CleanEmailCodes deletes forms after 23 hours and the lines that the limits count
// after 24. A form can ask again for 22 hours, so no code that still works goes
// with it. The worker does this every hour, without the key of the codes.
func CleanEmailCodes(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	if _, err := pool.Exec(ctx, `DELETE FROM email_codes WHERE created_at <= $1`, now.Add(-codeFormKeptFor)); err != nil {
		return unnamed("deleting old forms", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM email_code_requests WHERE asked_at <= $1`, now.Add(-codesCountedFor)); err != nil {
		return unnamed("deleting old lines of codes", err)
	}
	return nil
}

// Until says from when codes are sent again, or nil while they are. Every page with
// a form asks, so it counts at most twice a minute.
func (c *EmailCodes) Until(ctx context.Context) (*time.Time, error) {
	c.dayMu.Lock()
	defer c.dayMu.Unlock()
	now := c.now().UTC()
	if c.dayChecked.IsZero() || now.Sub(c.dayChecked) >= emailDayCountedAtMostEvery || c.dayUntil != nil && !now.Before(*c.dayUntil) {
		until, err := c.closedUntil(ctx, c.pool, now)
		if err != nil {
			return nil, err
		}
		c.dayUntil, c.dayChecked = until, now
	}
	return c.dayUntil, nil
}

type rowQueryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// closedUntil counts the day's emails as the provider does, from midnight UTC: the
// answers that went out, and every code that was asked for, also one that no email
// went out for. Otherwise the last one of a day would tell who has an account.
func (c *EmailCodes) closedUntil(ctx context.Context, db rowQueryer, now time.Time) (*time.Time, error) {
	midnight := now.Truncate(24 * time.Hour)
	var used int64
	var paused *time.Time
	if err := db.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM email_code_requests WHERE asked_at >= $1)
		     + (SELECT count(*) FROM answer_deliveries WHERE channel = 'email' AND sent_at >= $1),
		       (SELECT (detail->>'paused_until')::timestamptz FROM service_checks WHERE name = 'email')`, midnight,
	).Scan(&used, &paused); err != nil {
		return nil, unnamed("counting the emails of the day", err)
	}
	if paused != nil && paused.After(now) {
		until := paused.UTC()
		return &until, nil
	}
	if c.dailyLimit > 0 && used >= c.dailyLimit {
		until := midnight.Add(24 * time.Hour)
		return &until, nil
	}
	return nil, nil
}

// mayAsk takes the locks and says at what moment the code is asked for.
func (c *EmailCodes) mayAsk(ctx context.Context, tx pgx.Tx, purpose codePurpose, address, network []byte) (time.Time, error) {
	if err := lockCodes(ctx, tx, address, network); err != nil {
		return time.Time{}, err
	}
	now := c.now().UTC()
	return now, c.withinLimits(ctx, tx, purpose, address, network, now)
}

// withinLimits asks for the day first, so that a full one tells nothing about an
// address.
func (c *EmailCodes) withinLimits(ctx context.Context, tx pgx.Tx, purpose codePurpose, address, network []byte, now time.Time) error {
	until, err := c.closedUntil(ctx, tx, now)
	if err != nil {
		return err
	}
	if until != nil {
		return &EmailDayFullError{ResumeAt: *until}
	}
	var ofAddress, ofBoth, ofNetwork int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE address_key = $1 AND purpose = $2),
		       count(*) FILTER (WHERE address_key = $1 AND purpose = $2 AND network_key = $3),
		       count(*) FILTER (WHERE network_key = $3)
		  FROM email_code_requests WHERE asked_at > $4 AND (address_key = $1 OR network_key = $3)`,
		address, purpose, network, now.Add(-codesCountedFor)).Scan(&ofAddress, &ofBoth, &ofNetwork); err != nil {
		return unnamed("counting codes", err)
	}
	if ofAddress >= codesPerAddress || ofBoth >= codesPerAddressAndNetwork || ofNetwork >= codesPerNetwork {
		return ErrCodeLimitReached
	}
	return nil
}

func countCode(ctx context.Context, tx pgx.Tx, purpose codePurpose, address, network []byte, at time.Time) error {
	if _, err := tx.Exec(ctx, `INSERT INTO email_code_requests (purpose, address_key, network_key, asked_at) VALUES ($1, $2, $3, $4)`,
		purpose, address, network, at); err != nil {
		return unnamed("counting a code", err)
	}
	return nil
}

// emailDayLock makes the requests for codes wait for each other: 50 forms from 50
// addresses and 50 networks would otherwise all count 90 emails and all write.
const emailDayLock int64 = 0x616c7368696d7907

// lockCodes takes the locks of a request for a code, always in this order: the
// address, the network, the day. They end with the transaction.
func lockCodes(ctx context.Context, tx pgx.Tx, address, network []byte) error {
	if err := lockKey(ctx, tx, address); err != nil {
		return err
	}
	if err := lockKey(ctx, tx, network); err != nil {
		return err
	}
	return lockNumber(ctx, tx, emailDayLock)
}

// lockKey locks an address or a network. Whoever touches the forms of an address
// takes this one first, then the account, then the rows: without it two proofs at
// once ended in a deadlock (research R1).
func lockKey(ctx context.Context, tx pgx.Tx, key []byte) error {
	return lockNumber(ctx, tx, int64(binary.BigEndian.Uint64(key))) // #nosec G115 -- every bit pattern is a lock
}

func lockNumber(ctx context.Context, tx pgx.Tx, number int64) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, number); err != nil {
		return unnamed("locking codes", err)
	}
	return nil
}

const (
	addressKeyDomain = "alshimy-email-code-address-v1"
	networkKeyDomain = "alshimy-email-code-network-v1"
)

func (c *EmailCodes) keys(normalizedEmail string, network netip.Addr) (address, from []byte, err error) {
	if address, err = c.addressKey(normalizedEmail); err != nil {
		return nil, nil, err
	}
	from, err = c.networkKey(network)
	return address, from, err
}

func (c *EmailCodes) addressKey(normalizedEmail string) ([]byte, error) {
	if normalizedEmail == "" {
		return nil, ErrInvalidEmail
	}
	return c.pepper.sum(addressKeyDomain, normalizedEmail)
}

// networkKey counts an IPv4 address as it is and an IPv6 address by its first 64
// bits, because the others change by themselves.
func (c *EmailCodes) networkKey(address netip.Addr) ([]byte, error) {
	if !address.IsValid() {
		return nil, errors.New("a code is asked for without a network")
	}
	address = address.Unmap().WithZone("")
	bits := address.BitLen()
	if address.Is6() {
		bits = 64
	}
	network, err := address.Prefix(bits)
	if err != nil {
		return nil, errors.New("a code is asked for from no network")
	}
	return c.pepper.sum(networkKeyDomain, network.String())
}

// preparedCode is a code before anybody knows whether it can be used.
type preparedCode struct {
	code     config.Secret
	digest   []byte
	noDigest []byte
	envelope outbox.ProtectedPayloadReservation
}

func (c *EmailCodes) prepare(ctx context.Context, purpose codePurpose, id string) (preparedCode, error) {
	c.randomMu.Lock()
	code, err := randomNumericCode(c.random, emailOTPDigits)
	c.randomMu.Unlock()
	if err != nil {
		return preparedCode{}, fmt.Errorf("%w: making a code", ErrAdmissionUnavailable)
	}
	digest, err := c.pepper.digestFor(codeKinds[purpose].digestDomain, id, code)
	if err != nil {
		return preparedCode{}, err
	}
	noDigest := make([]byte, len(digest))
	if _, err := rand.Read(noDigest); err != nil {
		return preparedCode{}, fmt.Errorf("%w: making a decoy", ErrAdmissionUnavailable)
	}
	envelope, err := c.outbox.ReserveProtectedPayload(ctx)
	if err != nil {
		return preparedCode{}, fmt.Errorf("%w: preparing an email", ErrDeliveryUnavailable)
	}
	return preparedCode{config.NewSecret(code), digest, noDigest, envelope}, nil
}

type codeEmail struct {
	purpose   codePurpose
	id        string
	number    int
	account   recoverableAccount
	sentAt    time.Time
	requestID string
}

// send hands the email to the outbox. What stands there in clear names the form and
// the end of the code; the address and the code are in the encrypted part alone.
func (c *EmailCodes) send(ctx context.Context, tx pgx.Tx, email codeEmail, prepared preparedCode) error {
	kind := codeKinds[email.purpose]
	expires := email.sentAt.Add(c.ttl)
	if email.purpose == resetCode {
		if err := appendIdentitySecurityEvent(ctx, tx, securityEventAppend{
			eventType: "PASSWORD_RESET_REQUESTED", accountID: *email.account.id, revision: email.account.revision, requestID: email.requestID,
			evidence: map[string]any{"schema_version": 1, "outcome_class": "ELIGIBLE", "verification_method": "EMAIL_OTP"},
		}); err != nil {
			return err
		}
	}
	if _, err := c.outbox.AppendReserved(ctx, tx, outbox.ReservedAppend{
		Event: outbox.Event{
			Type: kind.event, SchemaVersion: 1, SourceModule: "IDENTITY_AND_ACCESS",
			AggregateType: "EMAIL_CODE", AggregateID: email.id, AggregateRevision: email.number, CorrelationID: email.requestID,
			SafePayload: map[string]any{
				"purpose": email.purpose, "challenge_id": email.id, "locale": LocaleArabic,
				"template_contract": kind.template, "code_expires_at": expires,
			},
		},
		Protected: outbox.VerificationCodeDelivery{
			Destination: email.account.email, Locale: string(LocaleArabic), TemplateContract: kind.template,
			Code: prepared.code.Expose(), ExpiresAt: expires,
		},
		Reservation: prepared.envelope,
	}); err != nil {
		return fmt.Errorf("%w: %w", ErrDeliveryUnavailable, unnamed("queueing an email", err))
	}
	return nil
}

type recoverableAccount struct {
	id       *string
	email    string
	revision int
}

// reachable says whether the code of a form can lead anywhere: to a new account for
// an address without one, to a new password for an account that may sign in.
func reachable(ctx context.Context, tx pgx.Tx, form codeForm) (recoverableAccount, bool, error) {
	if form.purpose == resetCode {
		return recoverable(ctx, tx, `a.normalized_email = $1`, form.normalizedEmail, "")
	}
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE normalized_email = $1)`, form.normalizedEmail).Scan(&taken); err != nil {
		return recoverableAccount{}, false, unnamed("looking for an account", err)
	}
	return recoverableAccount{}, !taken, nil
}

// recoverable reads the account that where names, and says whether its password can
// be replaced: it is active, its address was proved, and it has a password. An admin
// can, and so can somebody who must change the password first.
func recoverable(ctx context.Context, tx pgx.Tx, where, value, lock string) (recoverableAccount, bool, error) {
	var account recoverableAccount
	var eligible bool
	err := tx.QueryRow(ctx, `
		SELECT a.id::text, a.email, a.revision, a.status = 'ACTIVE' AND a.email_verified_at IS NOT NULL AND c.account_id IS NOT NULL
		  FROM accounts a LEFT JOIN password_credentials c ON c.account_id = a.id
		 WHERE `+where+` `+lock, value).Scan(&account.id, &account.email, &account.revision, &eligible)
	if errors.Is(err, pgx.ErrNoRows) {
		return recoverableAccount{}, false, nil
	}
	if err != nil {
		return recoverableAccount{}, false, unnamed("reading an account for a new password", err)
	}
	if !eligible {
		return recoverableAccount{}, false, nil
	}
	return account, true, nil
}

// hold waits until an answer took as long as every other one. An email costs a write
// more than none. It waits after the end of the transaction, never under its locks.
func (c *EmailCodes) hold(started time.Time) {
	if remaining := time.Until(started.Add(c.floor)); remaining > 0 {
		time.Sleep(remaining)
	}
}
