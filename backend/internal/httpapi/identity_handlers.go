package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
)

const (
	registrationBodyLimit            int64 = 2048
	verificationRequestBodyLimit     int64 = 512
	verificationConsumptionBodyLimit int64 = 512
	passwordResetRequestBodyLimit    int64 = 512
	passwordResetCompletionBodyLimit int64 = 2048
)

type admissionCommands interface {
	RegisterStudent(context.Context, identity.StudentRegistration) (identity.VerificationChallenge, error)
	RequestEmailVerification(context.Context, identity.VerificationRequest) (identity.VerificationChallenge, error)
	ResendEmailVerificationOTP(ctx context.Context, challengeID, requestID string) (identity.VerificationChallenge, error)
	VerifyEmailOTP(ctx context.Context, challengeID, code, requestID string) (identity.SessionGrant, error)
	// VerifyEmail consumes a pre-OTP emailed link. It stays on this interface
	// because links issued before the code flow keep working until they expire
	// on their own.
	VerifyEmail(context.Context, string, string) error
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
	RequestPasswordReset(context.Context, identity.PasswordResetRequest) error
	CompletePasswordReset(context.Context, identity.PasswordResetCompletion) error
}

type identityHandlers struct {
	service  admissionCommands
	recovery recoveryCommands
}

type studentRegistrationRequest struct {
	DisplayName string `json:"display_name" binding:"required"`
	Email       string `json:"email" binding:"required"`
	Password    string `json:"password" binding:"required"`
	Locale      string `json:"locale" binding:"required"`
}

type verificationRequestBody struct {
	Email string `json:"email" binding:"required"`
}

type verificationConsumptionBody struct {
	Token string `json:"token" binding:"required"`
}

type verificationCodeBody struct {
	ChallengeID string `json:"challenge_id" binding:"required"`
	Code        string `json:"code" binding:"required"`
}

type verificationResendBody struct {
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
// caller has already typed. The two timestamps exist so the screen can render a
// truthful countdown rather than guessing at server policy.
func verificationContext(challenge identity.VerificationChallenge) gin.H {
	return gin.H{
		"challenge_id":        challenge.ChallengeID,
		"masked_email":        challenge.MaskedEmail,
		"expires_at":          challenge.ExpiresAt.UTC(),
		"resend_available_at": challenge.ResendAvailableAt.UTC(),
		"code_length":         6,
		"maximum_attempts":    identity.EmailOTPMaxAttempts,
	}
}

func (h *identityHandlers) registerStudent(
	c *gin.Context,
	request *studentRegistrationRequest,
) {
	challenge, err := h.service.RegisterStudent(c.Request.Context(), identity.StudentRegistration{
		DisplayName: request.DisplayName,
		Email:       request.Email,
		Password:    config.NewSecret(request.Password),
		Locale:      identity.Locale(request.Locale),
		RequestID:   requestid.FromContext(c.Request.Context()),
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

func (h *identityHandlers) registerBoundStudent(c *gin.Context) {
	request := c.MustGet(strictJSONBodyContextKey).(*studentRegistrationRequest)
	h.registerStudent(c, request)
}

func (h *identityHandlers) requestVerification(
	c *gin.Context,
	request *verificationRequestBody,
) {
	challenge, err := h.service.RequestEmailVerification(
		c.Request.Context(),
		identity.VerificationRequest{
			Email: request.Email, RequestID: requestid.FromContext(c.Request.Context()),
		},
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

func (h *identityHandlers) resendVerificationCode(
	c *gin.Context,
	request *verificationResendBody,
) {
	challenge, err := h.service.ResendEmailVerificationOTP(
		c.Request.Context(),
		request.ChallengeID,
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

func (h *identityHandlers) resendBoundVerificationCode(c *gin.Context) {
	request := c.MustGet(strictJSONBodyContextKey).(*verificationResendBody)
	h.resendVerificationCode(c, request)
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
func (h *identityHandlers) consumeVerificationCode(
	c *gin.Context,
	request *verificationCodeBody,
) {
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

func (h *identityHandlers) consumeBoundVerificationCode(c *gin.Context) {
	request := c.MustGet(strictJSONBodyContextKey).(*verificationCodeBody)
	h.consumeVerificationCode(c, request)
}

func (h *identityHandlers) requestBoundVerification(c *gin.Context) {
	request := c.MustGet(strictJSONBodyContextKey).(*verificationRequestBody)
	h.requestVerification(c, request)
}

func (h *identityHandlers) consumeVerification(
	c *gin.Context,
	request *verificationConsumptionBody,
) {
	err := h.service.VerifyEmail(
		c.Request.Context(),
		request.Token,
		requestid.FromContext(c.Request.Context()),
	)
	if err != nil {
		h.writeAdmissionError(c, err)
		return
	}
	writeAdmissionSuccess(c, http.StatusOK, gin.H{"status": "VERIFIED"})
}

func (h *identityHandlers) consumeBoundVerification(c *gin.Context) {
	request := c.MustGet(strictJSONBodyContextKey).(*verificationConsumptionBody)
	h.consumeVerification(c, request)
}

// requestPasswordReset answers identically for every Account state.
//
// The single success response is written unconditionally on a nil error, and
// the service returns nil for unknown, unverified, suspended, and eligible
// addresses alike. Only infrastructure faults branch, and those are states of
// the system rather than facts about an Account.
func (h *identityHandlers) requestPasswordReset(
	c *gin.Context,
	request *passwordResetRequestBody,
) {
	err := h.recovery.RequestPasswordReset(
		c.Request.Context(),
		identity.PasswordResetRequest{
			Email:     request.Email,
			RequestID: requestid.FromContext(c.Request.Context()),
		},
	)
	if err != nil {
		h.writeAdmissionError(c, err)
		return
	}
	writeAdmissionSuccess(c, http.StatusAccepted, gin.H{
		"code": "PASSWORD_RESET_REQUEST_ACCEPTED",
	})
}

func (h *identityHandlers) requestBoundPasswordReset(c *gin.Context) {
	request := c.MustGet(strictJSONBodyContextKey).(*passwordResetRequestBody)
	h.requestPasswordReset(c, request)
}

// completePasswordReset returns no session on success.
//
// The 200 body says only that the password was replaced. A caller must sign in
// normally afterwards, so reaching the mailbox cannot be converted directly
// into an authenticated browser session.
func (h *identityHandlers) completePasswordReset(
	c *gin.Context,
	request *passwordResetCompletionBody,
) {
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

func (h *identityHandlers) completeBoundPasswordReset(c *gin.Context) {
	request := c.MustGet(strictJSONBodyContextKey).(*passwordResetCompletionBody)
	h.completePasswordReset(c, request)
}

func writeAdmissionSuccess(c *gin.Context, status int, body gin.H) {
	c.Header("Cache-Control", "no-store")
	c.JSON(status, body)
}

func (h *identityHandlers) writeAdmissionError(c *gin.Context, err error) {
	c.Header("Cache-Control", "no-store")
	setAdmissionFailureStage(c, admissionFailureStageDomain)
	switch {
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
	field := "email"
	switch {
	case errors.Is(err, identity.ErrInvalidDisplayName):
		field = "display_name"
	case errors.Is(err, identity.ErrInvalidLocale):
		field = "locale"
	case errors.Is(err, identity.ErrPasswordPolicy):
		field = "password"
	}
	return problem.ValidationFailed().WithViolations(problem.Violation{
		Code: "INVALID_VALUE", Detail: "This field is invalid.",
		Location: problem.LocationBody, Pointer: "#/" + field,
	})
}

func isAdmissionValidation(err error) bool {
	return errors.Is(err, identity.ErrInvalidDisplayName) ||
		errors.Is(err, identity.ErrInvalidEmail) ||
		errors.Is(err, identity.ErrInvalidLocale) ||
		errors.Is(err, identity.ErrPasswordPolicy)
}
