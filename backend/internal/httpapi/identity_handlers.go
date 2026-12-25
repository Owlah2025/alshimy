package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
)

const (
	registrationBodyLimit            int64 = 2048
	codeBodyLimit                    int64 = 512
	passwordResetRequestBodyLimit    int64 = 512
	passwordResetCompletionBodyLimit int64 = 2048
)

type admissionCommands interface {
	RegisterStudent(context.Context, identity.StudentRegistration) (identity.VerificationChallenge, error)
	VerifyEmailOTP(ctx context.Context, challengeID, code, requestID string) (identity.SessionGrant, error)
}

// recoveryCommands is the recovery surface reachable over HTTP.
//
// Completion was deliberately withheld from this interface until it could
// consume the secret in the same transaction as password replacement,
// revision/epoch advancement, all-family invalidation, security evidence, and
// outbox intent. A reachable consumption route that did less than that would
// burn a reset secret without replacing a password and strand the Account.
// CompletePasswordReset now satisfies that whole contract, so it is routable.
type recoveryCommands interface {
	RequestPasswordReset(context.Context, identity.PasswordResetRequest) (identity.VerificationChallenge, error)
	ProvePasswordReset(ctx context.Context, challengeID, code, requestID string) (identity.ResetGrant, error)
	CompletePasswordReset(context.Context, identity.PasswordResetCompletion) error
	AskAgain(ctx context.Context, challengeID string, network netip.Addr, requestID string) (identity.VerificationChallenge, error)
	EmailUntil(context.Context) (*time.Time, error)
}

type identityHandlers struct {
	service  admissionCommands
	recovery recoveryCommands
}

type studentRegistrationRequest struct {
	FullName string `json:"full_name" binding:"required"`
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// codeBody is a typed code, of a sign-up or for a new password.
type codeBody struct {
	ChallengeID string `json:"challenge_id" binding:"required"`
	Code        string `json:"code" binding:"required"`
}

type codeResendBody struct {
	ChallengeID string `json:"challenge_id" binding:"required"`
}

type passwordResetRequestBody struct {
	Email string `json:"email" binding:"required"`
}

type passwordResetCompletionBody struct {
	Token    string `json:"token" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// verificationContext is the non-secret half of a challenge, shaped for the
// browser.
//
// Nothing here authenticates: challenge_id names a challenge and proves
// nothing about who is asking, and masked_email is built from an address the
// caller has already typed. It is left out when somebody asks again: the server
// does not know the address of a decoy. The two timestamps exist so the screen can
// render a truthful countdown rather than guessing at server policy.
func verificationContext(challenge identity.VerificationChallenge) gin.H {
	context := gin.H{
		"challenge_id":        challenge.ChallengeID,
		"expires_at":          challenge.ExpiresAt.UTC(),
		"resend_available_at": challenge.ResendAvailableAt.UTC(),
		"code_length":         6,
		"maximum_attempts":    challenge.MaximumAttempts,
	}
	if challenge.MaskedEmail != "" {
		context["masked_email"] = challenge.MaskedEmail
	}
	return context
}

// networkOf is the network that a request comes from. The limits of the codes
// count it, so a request without one gets none (EmailCodes.networkKey).
func networkOf(c *gin.Context) netip.Addr {
	address, _ := netip.ParseAddr(c.ClientIP())
	return address
}

func (h *identityHandlers) registerStudent(c *gin.Context) {
	request := bound[studentRegistrationRequest](c)
	challenge, err := h.service.RegisterStudent(c.Request.Context(), identity.StudentRegistration{
		FullName:  request.FullName,
		Email:     request.Email,
		Password:  config.NewSecret(request.Password),
		Network:   networkOf(c),
		RequestID: requestid.FromContext(c.Request.Context()),
	})
	if err != nil {
		h.writeAdmissionError(c, err)
		return
	}
	// The verification context travels in the response body rather than being
	// re-derived on the next screen, which is what removes the second "what is
	// your email address?" prompt from the journey.
	writeAdmissionSuccess(c, http.StatusAccepted, gin.H{
		"code":         "REGISTRATION_REQUEST_ACCEPTED",
		"verification": verificationContext(challenge),
	})
}

func (h *identityHandlers) resendCode(c *gin.Context) {
	challenge, err := h.recovery.AskAgain(
		c.Request.Context(),
		bound[codeResendBody](c).ChallengeID,
		networkOf(c),
		requestid.FromContext(c.Request.Context()),
	)
	if err != nil {
		h.writeAdmissionError(c, err)
		return
	}
	writeAdmissionSuccess(c, http.StatusAccepted, gin.H{
		"code":         "VERIFICATION_REQUEST_ACCEPTED",
		"verification": verificationContext(challenge),
	})
}

// consumeVerificationCode proves a code and returns an authenticated session.
//
// The session is written only after the domain transaction that activated the
// Account committed, so a rolled-back verification can never leave the browser
// holding a cookie for a generation the database does not have — the same rule
// the login and password-change writers follow.
//
// The anonymous admission cookie is cleared for the same reason login clears
// it: the browser has stopped being anonymous, and leaving the old cookie
// behind keeps a second, weaker identity alongside the new session.
func (h *identityHandlers) consumeVerificationCode(c *gin.Context) {
	request := bound[codeBody](c)
	grant, err := h.service.VerifyEmailOTP(
		c.Request.Context(),
		request.ChallengeID,
		request.Code,
		requestid.FromContext(c.Request.Context()),
	)
	if err != nil {
		h.writeAdmissionError(c, err)
		return
	}
	clearAnonymousCookie(c)
	_ = auth.WriteSessionResponse(
		c.Writer, http.StatusCreated, grant.Session, &grant.Credential, grant.CSRFToken,
	)
}

// requestPasswordReset answers identically for every Account state.
//
// The single success response is written unconditionally on a nil error, and the
// service returns a challenge for unknown, stopped, deleted and eligible addresses
// alike. Only infrastructure faults and what was typed branch, and those are no
// facts about an Account.
func (h *identityHandlers) requestPasswordReset(c *gin.Context) {
	challenge, err := h.recovery.RequestPasswordReset(
		c.Request.Context(),
		identity.PasswordResetRequest{
			Email:     bound[passwordResetRequestBody](c).Email,
			Network:   networkOf(c),
			RequestID: requestid.FromContext(c.Request.Context()),
		},
	)
	if err != nil {
		h.writeAdmissionError(c, err)
		return
	}
	writeAdmissionSuccess(c, http.StatusAccepted, gin.H{
		"code":         "PASSWORD_RESET_REQUEST_ACCEPTED",
		"verification": verificationContext(challenge),
	})
}

// provePasswordReset exchanges the code for the right to choose a new password. It
// gives no session: the code opens nothing but the next step.
func (h *identityHandlers) provePasswordReset(c *gin.Context) {
	request := bound[codeBody](c)
	grant, err := h.recovery.ProvePasswordReset(
		c.Request.Context(),
		request.ChallengeID,
		request.Code,
		requestid.FromContext(c.Request.Context()),
	)
	if err != nil {
		h.writeAdmissionError(c, err)
		return
	}
	_ = auth.WriteResetGrant(c.Writer, http.StatusOK, grant)
}

// completePasswordReset returns no session on success.
//
// The 200 body says only that the password was replaced. A caller must sign in
// normally afterwards, so reaching the mailbox cannot be converted directly
// into an authenticated browser session.
func (h *identityHandlers) completePasswordReset(c *gin.Context) {
	request := bound[passwordResetCompletionBody](c)
	err := h.recovery.CompletePasswordReset(
		c.Request.Context(),
		identity.PasswordResetCompletion{
			Token:     request.Token,
			Password:  config.NewSecret(request.Password),
			RequestID: requestid.FromContext(c.Request.Context()),
		},
	)
	if err != nil {
		h.writeAdmissionError(c, err)
		return
	}
	writeAdmissionSuccess(c, http.StatusOK, gin.H{"status": "PASSWORD_RESET"})
}

func writeAdmissionSuccess(c *gin.Context, status int, body gin.H) {
	c.Header("Cache-Control", "no-store")
	c.JSON(status, body)
}

func (h *identityHandlers) writeAdmissionError(c *gin.Context, err error) {
	c.Header("Cache-Control", "no-store")
	setAdmissionFailureStage(c, admissionFailureStageDomain)
	var full *identity.EmailDayFullError
	switch {
	case errors.As(err, &full):
		c.Header("Retry-After", strconv.Itoa(max(1, int(math.Ceil(time.Until(full.ResumeAt).Seconds())))))
		writeProblem(c, problem.EmailDayFull(full.ResumeAt))
	case errors.Is(err, identity.ErrCodeLimitReached):
		writeProblem(c, problem.CodeLimitReached())
	case errors.Is(err, identity.ErrCodeRequestOver):
		writeProblem(c, problem.CodeRequestOver())
	case errors.Is(err, identity.ErrTokenInvalid):
		writeProblem(c, problem.TokenInvalid())
	case errors.Is(err, identity.ErrOTPInvalid):
		writeProblem(c, problem.VerificationCodeInvalid())
	case errors.Is(err, identity.ErrOTPAttemptsExhausted):
		writeProblem(c, problem.VerificationCodeExhausted())
	case errors.Is(err, identity.ErrOTPResendTooSoon):
		writeProblem(c, problem.VerificationCodeResendTooSoon())
	case errors.Is(err, identity.ErrOTPUnavailable):
		writeProblem(c, problem.RegistrationUnavailable())
	case errors.Is(err, identity.ErrAuthenticationFailed):
		// The code was right but the Account stopped being eligible between the
		// lock and the session write. Answering "invalid code" is the honest
		// available response: nothing about the Account may be disclosed here.
		writeProblem(c, problem.VerificationCodeInvalid())
	case errors.Is(err, identity.ErrDeliveryUnavailable):
		writeProblem(c, problem.TransactionalDeliveryUnavailable())
	case errors.Is(err, identity.ErrAdmissionUnavailable):
		writeProblem(c, problem.RegistrationUnavailable())
	case isAdmissionValidation(err):
		writeProblem(c, admissionValidationProblem(err))
	default:
		writeProblem(c, problem.Internal(requestid.FromContext(c.Request.Context())))
	}
}

func admissionValidationProblem(err error) problem.Problem {
	var name identity.NameError
	if errors.As(err, &name) {
		return nameProblem(name, "full_name")
	}
	field := "email"
	if errors.Is(err, identity.ErrPasswordPolicy) {
		field = "password"
	}
	return problem.ValidationFailed().WithViolations(problem.Violation{
		Code: "INVALID_VALUE", Detail: "This field is invalid.",
		Location: problem.LocationBody, Pointer: "#/" + field,
	})
}

func isAdmissionValidation(err error) bool {
	var name identity.NameError
	return errors.As(err, &name) ||
		errors.Is(err, identity.ErrInvalidEmail) ||
		errors.Is(err, identity.ErrPasswordPolicy)
}
