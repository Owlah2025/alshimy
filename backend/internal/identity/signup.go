package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// AdmissionService is signing up (spec 007, US1). The form belongs to its code and
// not to the address: whoever reads the mailbox decides which form becomes the
// account, and until then there is none (research R1).
type AdmissionService struct {
	codes       *EmailCodes
	compromised CompromisedRangeSource
	sessions    *SessionRepository
}

func NewAdmissionService(options AdmissionServiceOptions) (*AdmissionService, error) {
	if options.Codes == nil || options.Compromised == nil || options.Sessions == nil {
		return nil, errors.New("signing up needs the codes, the check of passwords and the sessions")
	}
	return &AdmissionService{codes: options.Codes, compromised: options.Compromised, sessions: options.Sessions}, nil
}

// RegisterStudent takes the form and sends its code. The answer for an address that
// has an account is the same (FR-004); only no email goes out.
func (s *AdmissionService) RegisterStudent(ctx context.Context, request StudentRegistration) (VerificationChallenge, error) {
	name, err := FullName(request.FullName)
	if err != nil {
		return VerificationChallenge{}, err
	}
	email := TrimEmail(request.Email)
	normalizedEmail, err := NormalizeEmail(email)
	if err != nil {
		return VerificationChallenge{}, err
	}
	requestID, err := validateRequestID(request.RequestID)
	if err != nil {
		return VerificationChallenge{}, err
	}
	hash, err := hashNewPassword(ctx, request.Password, s.compromised)
	if errors.Is(err, ErrPasswordPolicy) {
		return VerificationChallenge{}, err
	}
	if err != nil {
		return VerificationChallenge{}, fmt.Errorf("%w: credential screening", ErrAdmissionUnavailable)
	}
	return s.codes.ask(ctx, codeForm{
		purpose: signUpCode, normalizedEmail: normalizedEmail, email: email, network: request.Network, requestID: requestID,
		fullName: name, passwordHash: hash.Expose(),
	})
}

// VerifyEmailOTP makes the account from the form that this code belongs to, and
// signs the student in, in one transaction. Every other open form for the address
// becomes a decoy: its owner must not learn that there is an account now.
func (s *AdmissionService) VerifyEmailOTP(ctx context.Context, challengeID, code, requestID string) (SessionGrant, error) {
	requestID, err := validateRequestID(requestID)
	if err != nil {
		return SessionGrant{}, err
	}
	var grant SessionGrant
	err = s.codes.prove(ctx, signUpCode, challengeID, code, requestID, func(ctx context.Context, tx pgx.Tx, form provenForm, now time.Time) (bool, error) {
		accountID, made, err := insertStudent(ctx, tx, form, now)
		if err != nil {
			return false, err
		}
		if !made {
			// Somebody made an account for this address without a form, for example the
			// command for the first admin. This form leads nowhere any more.
			return false, makeDecoys(ctx, tx, `address_key = $1 AND purpose = 'signup'`, form.address)
		}
		if err := useForm(ctx, tx, form.id, now); err != nil {
			return false, err
		}
		if err := makeDecoys(ctx, tx, `address_key = $1 AND purpose = 'signup'`, form.address); err != nil {
			return false, err
		}
		// Proving an address never makes an admin, not even of one on the admins list:
		// that takes a new password (BR-A6).
		if err := appendIdentitySecurityEvent(ctx, tx, securityEventAppend{
			eventType: "STUDENT_EMAIL_VERIFIED", accountID: accountID, revision: 1, requestID: requestID,
			evidence: map[string]any{"schema_version": 1, "outcome_class": "VERIFIED", "verification_method": "EMAIL_OTP"},
		}); err != nil {
			return false, err
		}
		grant, err = s.sessions.IssueSessionInTransaction(ctx, tx, accountID, requestID)
		return err == nil, err
	})
	if err != nil {
		return SessionGrant{}, err
	}
	return grant, nil
}

func insertStudent(ctx context.Context, tx pgx.Tx, form provenForm, now time.Time) (accountID string, made bool, err error) {
	err = tx.QueryRow(ctx, `
		INSERT INTO accounts (normalized_email, email, role, status, display_name, locale, email_verified_at, created_at, updated_at)
		VALUES ($1, $2, 'STUDENT', 'ACTIVE', $3, $4, $5, $5, $5)
		ON CONFLICT (normalized_email) DO NOTHING RETURNING id::text`,
		form.normalizedEmail, form.email, form.fullName, LocaleArabic, now).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, unnamed("making a student's account", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO password_credentials (account_id, password_hash, state, password_changed_at) VALUES ($1::uuid, $2, 'ACTIVE', $3)`,
		accountID, form.passwordHash, now); err != nil {
		return "", false, unnamed("writing a student's password", err)
	}
	return accountID, true, nil
}
