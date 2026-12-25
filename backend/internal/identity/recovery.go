package identity

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

// RecoveryService is a new password with a code by email (spec 007, US2; BR-A4), in
// three steps: the address, the code, the password. The code gives a one-time token,
// and only the token replaces a password.
type RecoveryService struct {
	codes       *EmailCodes
	pool        *pgxpool.Pool
	compromised CompromisedRangeSource
	resetTTL    time.Duration
	now         func() time.Time
}

type RecoveryServiceOptions struct {
	Codes       *EmailCodes
	Compromised CompromisedRangeSource
	// ResetTTL is the life of the token between the code and the new password.
	ResetTTL time.Duration
}

func NewRecoveryService(options RecoveryServiceOptions) (*RecoveryService, error) {
	if options.Codes == nil || options.Compromised == nil {
		return nil, errors.New("a new password needs the codes and the check of passwords")
	}
	if options.ResetTTL <= 0 {
		return nil, errors.New("the life of the token for a new password must be set")
	}
	return &RecoveryService{
		codes: options.Codes, pool: options.Codes.pool, compromised: options.Compromised, resetTTL: options.ResetTTL, now: options.Codes.now,
	}, nil
}

// PasswordResetRequest is the anonymous request to begin recovery.
type PasswordResetRequest struct {
	Email     string
	Network   netip.Addr
	RequestID string
}

// RequestPasswordReset sends a code. The answer for an address without an account,
// or with one that is stopped or deleted, is the same (FR-004); only no email goes
// out. An address that no mail can reach is refused for what was typed.
func (s *RecoveryService) RequestPasswordReset(ctx context.Context, request PasswordResetRequest) (VerificationChallenge, error) {
	email := TrimEmail(request.Email)
	normalizedEmail, err := NormalizeEmail(email)
	if err != nil {
		return VerificationChallenge{}, err
	}
	requestID, err := validateRequestID(request.RequestID)
	if err != nil {
		return VerificationChallenge{}, err
	}
	return s.codes.ask(ctx, codeForm{purpose: resetCode, normalizedEmail: normalizedEmail, email: email, network: request.Network, requestID: requestID})
}

// AskAgain sends a new code for a form of either kind. It is here and not with
// signing up, because recovery stays open while sign-up is closed.
func (s *RecoveryService) AskAgain(ctx context.Context, challengeID string, network netip.Addr, requestID string) (VerificationChallenge, error) {
	return s.codes.AskAgain(ctx, challengeID, network, requestID)
}

// EmailUntil says from when codes are sent again, or nil while they are.
func (s *RecoveryService) EmailUntil(ctx context.Context) (*time.Time, error) {
	return s.codes.Until(ctx)
}

// ResetGrant is the right to choose a new password, once.
type ResetGrant struct {
	Token     config.Secret
	ExpiresAt time.Time
}

// ProvePasswordReset exchanges the code for the token. The right code of an account
// that was stopped or deleted since is answered like a wrong one.
func (s *RecoveryService) ProvePasswordReset(ctx context.Context, challengeID, code, requestID string) (ResetGrant, error) {
	requestID, err := validateRequestID(requestID)
	if err != nil {
		return ResetGrant{}, err
	}
	var secret IssuedActionSecret
	err = s.codes.prove(ctx, resetCode, challengeID, code, requestID, func(ctx context.Context, tx pgx.Tx, form provenForm, now time.Time) (bool, error) {
		if form.accountID == nil {
			return false, nil
		}
		account, eligible, err := recoverable(ctx, tx, `a.id = $1::uuid`, *form.accountID, "FOR UPDATE OF a")
		if err != nil || !eligible {
			return false, err
		}
		if secret, err = newActionSecret(actionSecretOptions{Purpose: ActionPasswordReset, Now: now, TTL: s.resetTTL}); err != nil {
			return false, fmt.Errorf("%w: making a token", ErrAdmissionUnavailable)
		}
		if err := supersedeLiveResetSecret(ctx, tx, *account.id, secret); err != nil {
			return false, err
		}
		if err := insertActionSecret(ctx, tx, *account.id, secret); err != nil {
			return false, err
		}
		return true, useForm(ctx, tx, form.id, now)
	})
	if err != nil {
		return ResetGrant{}, err
	}
	return ResetGrant{Token: secret.Bearer, ExpiresAt: secret.ExpiresAt}, nil
}

func insertActionSecret(ctx context.Context, tx pgx.Tx, accountID string, secret IssuedActionSecret) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO identity_action_secrets (id, account_id, purpose, secret_digest, issued_at, expires_at, created_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $5)`,
		secret.ID, accountID, secret.Purpose, secret.Digest, secret.IssuedAt, secret.ExpiresAt); err != nil {
		return unnamed("writing a token for a new password", err)
	}
	return nil
}

func supersedeLiveResetSecret(
	ctx context.Context,
	tx pgx.Tx,
	accountID string,
	replacement IssuedActionSecret,
) error {
	var currentID string
	err := tx.QueryRow(ctx,
		`SELECT id::text
		   FROM identity_action_secrets
		  WHERE account_id = $1::uuid
		    AND purpose = 'PASSWORD_RESET'
		    AND consumed_at IS NULL
		    AND superseded_at IS NULL
		  FOR UPDATE`,
		accountID,
	).Scan(&currentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("locking live reset secret: %w", err)
	}
	// superseded_at records when supersession actually happened, so it is taken
	// here — after the Account row lock has been acquired — rather than from the
	// replacement's pre-transaction timestamp.
	//
	// Using the replacement's timestamp was wrong twice over. It is generated
	// before this transaction begins and before it waits on the lock, so lock
	// order and generation order invert under concurrency: an older
	// superseded_at could land on a newer row, violating
	// identity_action_secrets_superseded_after_issue and surfacing as a 500 on
	// an ordinary second reset request. Clamping that value with GREATEST fixed
	// the crash but recorded a fictional time.
	//
	// clock_timestamp() is the statement clock, not transaction start, so it is
	// the real moment. GREATEST still guards the constraint against clock skew
	// between the application clock that wrote issued_at and the database
	// clock, which is a correctness backstop rather than the normal path.
	if _, err := tx.Exec(ctx,
		`UPDATE identity_action_secrets
		    SET superseded_at = GREATEST(issued_at, clock_timestamp()),
		        superseded_by_id = $1::uuid
		  WHERE id = $2::uuid`,
		replacement.ID, currentID,
	); err != nil {
		return fmt.Errorf("superseding reset secret: %w", err)
	}
	return nil
}

// lockResetSecret locks a reset secret by digest and reports whether it is
// still usable. Purpose is part of the predicate, so a verification secret
// presented to a recovery endpoint does not resolve here.
//
// It returns the owning Account so the caller never has to trust an Account
// identifier supplied alongside the bearer.
func lockResetSecret(
	ctx context.Context,
	tx pgx.Tx,
	digest []byte,
	now time.Time,
) (secretID string, accountID string, valid bool, err error) {
	var expiresAt time.Time
	var consumedAt, supersededAt *time.Time
	err = tx.QueryRow(ctx,
		`SELECT id::text, account_id::text, expires_at, consumed_at, superseded_at
		   FROM identity_action_secrets
		  WHERE secret_digest = $1 AND purpose = 'PASSWORD_RESET'
		  FOR UPDATE`,
		digest,
	).Scan(&secretID, &accountID, &expiresAt, &consumedAt, &supersededAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("locking reset secret: %w", err)
	}
	valid = consumedAt == nil && supersededAt == nil && now.Before(expiresAt)
	return secretID, accountID, valid, nil
}

// consumeResetSecret marks the secret spent and records the attempt.
//
// The caller must already hold the row lock from lockResetSecret. Consumption
// and whatever the secret authorises must commit in one transaction: a secret
// marked spent without its effect applied strands the Account, and an effect
// applied without consumption leaves a replayable secret.
func consumeResetSecret(ctx context.Context, tx pgx.Tx, secretID string, now time.Time) error {
	if _, err := tx.Exec(ctx,
		`UPDATE identity_action_secrets
		    SET consumed_at = $1,
		        attempt_count = attempt_count + 1,
		        first_attempt_at = COALESCE(first_attempt_at, $1),
		        last_attempt_at = $1
		  WHERE id = $2::uuid`,
		now, secretID,
	); err != nil {
		return fmt.Errorf("consuming reset secret: %w", err)
	}
	return nil
}

// PasswordResetCompletion presents a reset secret together with the new
// password. There is no Account identifier: the secret is the only thing that
// names an Account here, so a caller cannot aim a valid secret at a different
// one.
type PasswordResetCompletion struct {
	Token     string
	Password  config.Secret
	RequestID string
}

// CompletePasswordReset replaces the password and invalidates every session.
//
// Everything commits in one transaction: secret consumption, credential
// replacement, revocation of every family, session-epoch advancement, Account
// revision advancement, security evidence, and notification intent. A partial
// application is the failure this ordering exists to prevent — a consumed
// secret without a new password strands the Account, and a new password
// without consumption leaves the secret replayable.
//
// Recovery issues no session. A recovered Account must log in normally, so a
// mailbox compromise cannot be converted straight into an authenticated
// browser session.
func (s *RecoveryService) CompletePasswordReset(
	ctx context.Context,
	completion PasswordResetCompletion,
) error {
	requestID, err := validateRequestID(completion.RequestID)
	if err != nil {
		return err
	}
	digest, err := DigestActionSecret(completion.Token)
	if err != nil {
		return ErrTokenInvalid
	}
	// Cheap, non-consuming preflight before any expensive work.
	//
	// This endpoint is unauthenticated, so without it an attacker could post
	// arbitrary random tokens and force a full Argon2id hash plus a
	// compromised-password screen per request — CPU exhaustion that costs the
	// attacker nothing. A digest lookup on an indexed column costs far less
	// than the work it now guards.
	//
	// The check is advisory only. It takes no lock and its result is never
	// trusted for the decision: the locked revalidation inside the transaction
	// below remains authoritative, so nothing here can be raced into accepting
	// a secret that is not live.
	live, err := resetSecretIsPlausiblyLive(ctx, s.pool, digest, s.now().UTC())
	if err != nil {
		return err
	}
	if !live {
		return ErrTokenInvalid
	}
	// Hashing happens outside the transaction. Argon2id is deliberately
	// expensive, and holding the Account row lock across it would let a burst
	// of resets serialise behind each other.
	credentialHash, err := hashNewPassword(ctx, completion.Password, s.compromised)
	if err != nil {
		if errors.Is(err, ErrPasswordPolicy) {
			return err
		}
		return fmt.Errorf("%w: credential screening", ErrAdmissionUnavailable)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("beginning password reset: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := s.now().UTC()
	secretID, accountID, secretValid, err := lockResetSecret(ctx, tx, digest, now)
	if err != nil {
		return err
	}
	if !secretValid {
		return ErrTokenInvalid
	}
	_, eligible, err := recoverable(ctx, tx, `a.id = $1::uuid`, accountID, "FOR UPDATE OF a")
	if err != nil {
		return err
	}
	// An Account suspended between request and completion must not be revived
	// by a secret issued while it was still active.
	if !eligible {
		return ErrTokenInvalid
	}

	if err := replaceRecoveredCredential(ctx, tx, accountID, credentialHash, now); err != nil {
		return err
	}
	if err := revokeAllSessionFamilies(ctx, tx, accountID, now); err != nil {
		return err
	}
	revision, err := advanceRecoveredAccount(ctx, tx, accountID, now)
	if err != nil {
		return err
	}
	if err := consumeResetSecret(ctx, tx, secretID, now); err != nil {
		return err
	}
	if err := appendIdentitySecurityEvent(
		ctx, tx, securityEventAppend{
			eventType:      "PASSWORD_RESET_COMPLETED",
			accountID:      accountID,
			actionSecretID: secretID,
			revision:       revision,
			requestID:      requestID,
			evidence: map[string]any{
				"schema_version": 1,
				"outcome_class":  "COMPLETED",
			},
		},
	); err != nil {
		return err
	}
	// BR-A6: this is where an address on the admins list gets its rights.
	if _, err := activatePendingAdmin(ctx, tx, accountID, requestID, now); err != nil {
		return err
	}
	// No completion email is sent: email is used only for the codes and
	// answers BR-T1 lists. The security event above records the reset.
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing password reset: %w", err)
	}
	return nil
}

func replaceRecoveredCredential(
	ctx context.Context,
	tx pgx.Tx,
	accountID string,
	credentialHash config.Secret,
	now time.Time,
) error {
	// An encoded Argon2id hash, not password plaintext. Exposing the wrapper
	// here hands it to PostgreSQL and nowhere else.
	tag, err := tx.Exec(ctx,
		`UPDATE password_credentials
		    SET password_hash = $2, state = 'ACTIVE', password_changed_at = $3
		  WHERE account_id = $1::uuid`,
		accountID, credentialHash.Expose(), now,
	)
	if err != nil {
		return fmt.Errorf("replacing recovered credential: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf(
			"replacing recovered credential: expected one row, changed %d", tag.RowsAffected(),
		)
	}
	return nil
}

// revokeAllSessionFamilies revokes every family, with no surviving session.
//
// This differs from a voluntary password change, which deliberately preserves
// the caller's own family. Recovery has no authenticated caller to preserve,
// and the reason it is invoked is that control of the credential is in doubt.
func revokeAllSessionFamilies(
	ctx context.Context,
	tx pgx.Tx,
	accountID string,
	now time.Time,
) error {
	if _, err := tx.Exec(ctx,
		`UPDATE sessions
		    SET state = 'REVOKED',
		        revoked_at = $2,
		        revocation_reason = 'PASSWORD_RESET',
		        updated_at = $2
		  WHERE account_id = $1::uuid
		    AND state = 'ACTIVE'`,
		accountID, now,
	); err != nil {
		return fmt.Errorf("revoking session families on recovery: %w", err)
	}
	return nil
}

// advanceRecoveredAccount bumps both the revision and the session epoch.
//
// Revoking the rows above only invalidates families that exist now. Advancing
// the epoch invalidates every family admitted under the old one, which closes
// the window where a family created concurrently with this transaction would
// otherwise survive a reset.
func advanceRecoveredAccount(
	ctx context.Context,
	tx pgx.Tx,
	accountID string,
	now time.Time,
) (int, error) {
	var revision int
	if err := tx.QueryRow(ctx,
		`UPDATE accounts
		    SET revision = revision + 1,
		        session_epoch = session_epoch + 1,
		        updated_at = $2
		  WHERE id = $1::uuid
		 RETURNING revision`,
		accountID, now,
	).Scan(&revision); err != nil {
		return 0, fmt.Errorf("advancing recovered Account: %w", err)
	}
	return revision, nil
}

// resetSecretIsPlausiblyLive reports whether a digest currently refers to a
// usable PASSWORD_RESET secret, without locking or consuming anything.
//
// It exists purely to keep unauthenticated callers from reaching Argon2id with
// a token they do not hold. Purpose is part of the predicate, so a
// verification secret does not qualify here either. A true result is not a
// decision — lockResetSecret re-checks the same facts under a row lock, and
// that check is the authoritative one.
func resetSecretIsPlausiblyLive(
	ctx context.Context,
	pool *pgxpool.Pool,
	digest []byte,
	now time.Time,
) (bool, error) {
	var live bool
	err := pool.QueryRow(ctx,
		`SELECT consumed_at IS NULL AND superseded_at IS NULL AND expires_at > $2
		   FROM identity_action_secrets
		  WHERE secret_digest = $1 AND purpose = 'PASSWORD_RESET'`,
		digest, now,
	).Scan(&live)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("preflighting reset secret: %w", err)
	}
	return live, nil
}
