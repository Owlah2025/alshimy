package httpapi

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/health"
	"github.com/Owlah2025/alshimy/backend/internal/humancheck"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
)

// NewRouter builds the API engine with an explicitly composed middleware
// chain.
//
// gin.Default() is deliberately not used: it installs a logger that prints the
// literal request path — identifiers, and any token that reached the URL — and
// a recovery handler that can emit the panic value. Both violate the telemetry
// boundary in design §10.2, so the chain is assembled here instead, in the
// order that boundary requires:
//
//	trusted proxy / client-IP normalization
//	  → trusted request-ID creation
//	    → structured request logging
//	      → panic recovery
//	        → routing and handlers
//
// Request-ID creation sits outside logging and recovery so every later error
// path, including a panic, already has the trusted identifier to report.
func NewRouter(
	cfg *config.Config,
	logger *logging.Logger,
	reporter *health.Reporter,
	authenticator auth.Authenticator,
	principals identity.PrincipalResolver,
	options ...RouterOption,
) (*gin.Engine, error) {
	r, err := newEngine(cfg, logger)
	if err != nil {
		return nil, err
	}
	if principals == nil {
		// Fail at construction rather than at the first request. A router built
		// without a principal resolver would serve protected routes with no
		// capability decision at all, which is the failure this whole link
		// exists to prevent — and it must not be possible to reach it by
		// forgetting an argument.
		return nil, fmt.Errorf("principal resolver is required")
	}
	routerConfig := routerOptions{}
	for _, option := range options {
		if option == nil {
			return nil, fmt.Errorf("router option is required")
		}
		if err := option(&routerConfig); err != nil {
			return nil, fmt.Errorf("configuring router option: %w", err)
		}
	}

	// Probes sit outside /api/v1: no version promise, no session, no CSRF, no
	// authentication, and no idle-session extension.
	r.GET(livenessPath, livenessHandler(reporter))
	r.GET(readinessPath, readinessHandler(reporter, logger))

	if routerConfig.recovery != nil {
		if routerConfig.admission == nil {
			return nil, fmt.Errorf("recovery foundation requires an anonymous admission boundary")
		}
		if routerConfig.recovery.admission != routerConfig.admission {
			return nil, fmt.Errorf("recovery foundation must share the configured anonymous admission boundary")
		}
	}
	if routerConfig.questions != nil && routerConfig.admission == nil {
		return nil, fmt.Errorf("question foundation requires an anonymous admission boundary")
	}

	v1 := r.Group("/api/v1")
	if routerConfig.sessions != nil {
		mountSessionRoutes(v1, routerConfig.sessions, authenticator, principals, logger)
	}
	if routerConfig.admission != nil && routerConfig.mountAdmissionRoutes {
		mountStudentAdmissionRoutesWithBootstrap(
			v1, routerConfig.admission, routerConfig.sessions == nil,
		)
	}
	if routerConfig.recovery != nil {
		mountRecoveryRoutes(v1, routerConfig.recovery, routerConfig.sessions == nil && !routerConfig.mountAdmissionRoutes)
	}
	if routerConfig.sessions != nil {
		mountAdminPingRoute(v1, routerConfig.sessions, authenticator, principals, logger)

		if routerConfig.students != nil {
			mountStudentRoutes(v1, routerConfig.students, studentBoundary{
				sessions: routerConfig.sessions, authenticator: authenticator, principals: principals, logger: logger,
			})
		}

		// Every other admin route goes through the boundary. Without a session
		// foundation there is no session to check, so none of them is mounted.
		admin := v1.Group("/admin")
		boundary := adminBoundary{
			sessions: routerConfig.sessions, authenticator: authenticator, principals: principals, logger: logger,
		}
		if routerConfig.media != nil {
			mountUploadRoutes(admin, routerConfig.media, routerConfig.content, boundary)
		}
		if routerConfig.content != nil {
			mountContentRoutes(admin, routerConfig.content, boundary)
		}
		if routerConfig.settings != nil {
			mountSettingsRoutes(admin, routerConfig.settings, boundary)
		}
		if routerConfig.schedule != nil {
			mountScheduleRoutes(admin, routerConfig.schedule, boundary)
		}
		if routerConfig.live != nil {
			mountLiveRoutes(admin, routerConfig.live, boundary)
		}
		if routerConfig.questions != nil {
			mountQuestionAdminRoutes(admin, routerConfig.questions, boundary)
		}
		if routerConfig.dashboard != nil {
			mountDashboardRoutes(admin, routerConfig.dashboard, boundary)
		}
	}
	if routerConfig.settings != nil {
		mountPublicSettingsRoute(v1, routerConfig.settings)
	}
	if routerConfig.public != nil {
		mountPublicRoutes(v1, routerConfig.public)
	}
	if routerConfig.questions != nil {
		mountQuestionRoutes(v1, routerConfig.questions, routerConfig.admission)
	}

	return r, nil
}

func mountStudentAdmissionRoutes(
	v1 *gin.RouterGroup,
	foundation *AdmissionFoundation,
) {
	mountStudentAdmissionRoutesWithBootstrap(v1, foundation, true)
}

func mountStudentAdmissionRoutesWithBootstrap(
	v1 *gin.RouterGroup,
	foundation *AdmissionFoundation,
	includeBootstrap bool,
) {
	handlers := &identityHandlers{service: foundation.service}
	if includeBootstrap {
		v1.GET(
			"/session/bootstrap",
			foundation.requireRateDecision("session-bootstrap", nil),
			foundation.security.bootstrapHandler(foundation.humanCheck),
		)
	}
	v1.POST(
		"/student-registrations",
		strictJSONMiddleware(func() any { return &studentRegistrationRequest{} }, registrationBodyLimit),
		foundation.security.requireAdmission(),
		foundation.humanCheck.require(humancheck.ActionSignUp),
		foundation.requireRateDecision("student-registrations", registrationIdentifier),
		handlers.registerBoundStudent,
	)
	v1.POST(
		"/email-verification-requests",
		strictJSONMiddleware(func() any { return &verificationRequestBody{} }, verificationRequestBodyLimit),
		foundation.security.requireAdmission(),
		foundation.humanCheck.require(humancheck.ActionVerify),
		foundation.requireRateDecision("email-verification-requests", verificationRequestIdentifier),
		handlers.requestBoundVerification,
	)
	// The canonical verification route. Proving a code activates the Account
	// and returns an authenticated session in the same response.
	v1.POST(
		"/email-verification-codes",
		strictJSONMiddleware(func() any { return &verificationCodeBody{} }, verificationConsumptionBodyLimit),
		foundation.security.requireAdmission(),
		foundation.requireRateDecision("email-verification-codes", verificationCodeIdentifier),
		handlers.consumeBoundVerificationCode,
	)
	v1.POST(
		"/email-verification-code-resends",
		strictJSONMiddleware(func() any { return &verificationResendBody{} }, verificationRequestBodyLimit),
		foundation.security.requireAdmission(),
		foundation.requireRateDecision("email-verification-code-resends", verificationResendIdentifier),
		handlers.resendBoundVerificationCode,
	)
	// Legacy link consumption. Retained for the lifetime of verification links
	// that were already delivered when the code flow shipped; it activates the
	// Account and returns no session, exactly as it did before.
	v1.POST(
		"/email-verifications",
		strictJSONMiddleware(func() any { return &verificationConsumptionBody{} }, verificationConsumptionBodyLimit),
		foundation.security.requireAdmission(),
		foundation.requireRateDecision("email-verifications", verificationTokenIdentifier),
		handlers.consumeBoundVerification,
	)
}

func mountRecoveryRoutes(
	v1 *gin.RouterGroup,
	foundation *RecoveryFoundation,
	includeBootstrap bool,
) {
	handlers := &identityHandlers{recovery: foundation.recovery}
	boundary := foundation.admission
	if includeBootstrap {
		v1.GET(
			"/session/bootstrap",
			boundary.requireRateDecision("session-bootstrap", nil),
			boundary.security.bootstrapHandler(boundary.humanCheck),
		)
	}
	v1.POST(
		"/password-reset-requests",
		strictJSONMiddleware(func() any { return &passwordResetRequestBody{} }, passwordResetRequestBodyLimit),
		boundary.security.requireAdmission(),
		boundary.humanCheck.require(humancheck.ActionReset),
		boundary.requireRateDecision("password-reset-requests", passwordResetIdentifier),
		handlers.requestBoundPasswordReset,
	)
	v1.POST(
		"/password-resets",
		strictJSONMiddleware(func() any { return &passwordResetCompletionBody{} }, passwordResetCompletionBodyLimit),
		boundary.security.requireAdmission(),
		boundary.requireRateDecision("password-resets", passwordResetTokenIdentifier),
		handlers.completeBoundPasswordReset,
	)
}

type routerOptions struct {
	admission            *AdmissionFoundation
	mountAdmissionRoutes bool
	recovery             *RecoveryFoundation
	sessions             *SessionFoundation
	media                *MediaFoundation
	content              *ContentFoundation
	settings             *SettingsFoundation
	schedule             *ScheduleFoundation
	live                 *LiveFoundation
	public               *PublicFoundation
	questions            *QuestionFoundation
	dashboard            *DashboardFoundation
	students             *StudentFoundation
}

// RouterOption adds a validated optional product boundary to the router.
type RouterOption func(*routerOptions) error

// WithAdmissionFoundation mounts only the anonymous bootstrap and the
// Student-registration commands after their complete fail-closed
// dependency set and ordered middleware chain have been constructed.
func WithAdmissionFoundation(foundation *AdmissionFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil {
			return fmt.Errorf("admission foundation is required")
		}
		if options.admission != nil {
			return fmt.Errorf("anonymous admission is already configured")
		}
		options.admission = foundation
		options.mountAdmissionRoutes = true
		return nil
	}
}

// WithRecoveryFoundation mounts password recovery independently from Student
// registration. NewRouter verifies it shares the one anonymous boundary.
func WithRecoveryFoundation(foundation *RecoveryFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil {
			return fmt.Errorf("recovery foundation is required")
		}
		if options.recovery != nil {
			return fmt.Errorf("password recovery is already configured")
		}
		options.recovery = foundation
		return nil
	}
}

// WithAdmissionSecurityFoundation makes the anonymous admission boundary
// available to password recovery without enabling Student-registration
// routes, for an environment where registration is deliberately closed.
func WithAdmissionSecurityFoundation(foundation *AdmissionFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil {
			return fmt.Errorf("admission foundation is required")
		}
		if options.admission != nil {
			return fmt.Errorf("anonymous admission is already configured")
		}
		options.admission = foundation
		return nil
	}
}

// WithSessionFoundation mounts the anonymous login bootstrap and complete
// server-managed session boundary.
func WithSessionFoundation(foundation *SessionFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil {
			return fmt.Errorf("session foundation is required")
		}
		if options.sessions != nil {
			return fmt.Errorf("authenticated sessions are already configured")
		}
		options.sessions = foundation
		return nil
	}
}

func mountSessionRoutes(
	v1 *gin.RouterGroup,
	foundation *SessionFoundation,
	authenticator auth.Authenticator,
	principals identity.PrincipalResolver,
	logger *logging.Logger,
) {
	handlers := &sessionHandlers{
		repository: foundation.repository, authenticator: foundation.authenticator,
		compromised: foundation.compromised,
	}
	v1.GET(
		"/session/bootstrap",
		foundation.requireSessionRateDecision("session-bootstrap", nil),
		foundation.security.bootstrapHandler(foundation.humanCheck),
	)
	v1.POST(
		"/sessions",
		foundation.loginAdmission(),
		strictJSONMiddleware(func() any { return &sessionLoginRequest{} }, sessionLoginBodyLimit),
		foundation.security.requireAdmission(),
		foundation.humanCheck.require(humancheck.ActionSignIn),
		foundation.requireSessionRateDecision("sessions", loginRateIdentifier),
		handlers.login,
	)
	v1.GET(
		"/session",
		foundation.requireSessionRateDecision("session-resolution", sessionRateIdentifier),
		handlers.resolve,
	)
	v1.POST(
		"/session-renewals",
		foundation.requireSessionMutationSecurity(),
		foundation.requireSessionRateDecision("session-renewals", sessionRateIdentifier),
		handlers.renew,
	)
	v1.DELETE(
		"/session",
		foundation.requireSessionMutationSecurity(),
		foundation.requireSessionRateDecision("session-logout", sessionRateIdentifier),
		handlers.logout,
	)

	// The authenticated password change.
	//
	// PASSWORD_CHANGE is the capability §4.5 grants a restricted principal and
	// SESSION_TERMINATE is the other; every other capability is refused while
	// the credential is CHANGE_REQUIRED. Gating this route on PASSWORD_CHANGE
	// is therefore the ordinary capability decision, not an exemption from it —
	// the same middleware runs, and it is the policy that says yes. Mounting it
	// behind ADMIN_OPERATIONS or any product capability instead would make the
	// restricted state unescapable, which is the defect this route closes.
	//
	// requireAuth still runs first, so an unauthenticated caller is refused
	// before any principal is resolved.
	v1.POST(
		"/password-changes",
		strictJSONMiddleware(func() any { return &passwordChangeRequest{} }, passwordChangeBodyLimit),
		foundation.requireSessionMutationSecurity(),
		foundation.requireSessionRateDecision("password-changes", sessionRateIdentifier),
		requireAuth(authenticator),
		requireCapability(principals, logger, identity.CapPasswordChange),
		handlers.changePassword,
	)

	// The password once more, before something that cannot be undone (spec 007).
	// The limit counts for the account and not for the session, or every new
	// sign-in would bring new tries.
	v1.POST(
		"/session-confirmations",
		foundation.loginAdmission(),
		strictJSONMiddleware(func() any { return &sessionConfirmationRequest{} }, sessionLoginBodyLimit),
		foundation.requireSessionMutationSecurity(),
		foundation.requireMatchingSessionCSRF(),
		requireAuth(authenticator),
		requireCapability(principals, logger, identity.CapPasswordChange),
		foundation.requireSessionRateDecision("session-confirmations", signedInAccount),
		handlers.confirm,
	)

	// Where the caller's own account is signed in, and ending all of it (spec
	// 009, US8; spec 007, FR-009).
	v1.GET(
		"/sessions",
		foundation.requireSessionRateDecision("session-list", sessionRateIdentifier),
		requireAuth(authenticator),
		requireOwnAccount(principals, logger),
		noStore(),
		handlers.listOwn,
	)
	v1.DELETE(
		"/sessions",
		foundation.requireSessionMutationSecurity(),
		foundation.requireSessionRateDecision("session-end-all", sessionRateIdentifier),
		foundation.requireMatchingSessionCSRF(),
		requireAuth(authenticator),
		requireOwnAccount(principals, logger),
		handlers.logoutAll,
	)
}

// mountAdminPingRoute mounts the one admin endpoint of this feature: a role
// check the admin layout calls before it renders (research R13). It answers
// 204 to an admin, 401 when signed out and 403 to anyone else, including an
// admin whose password must still be changed.
func mountAdminPingRoute(
	v1 *gin.RouterGroup,
	foundation *SessionFoundation,
	authenticator auth.Authenticator,
	principals identity.PrincipalResolver,
	logger *logging.Logger,
) {
	v1.GET(
		"/admin/ping",
		foundation.requireSessionRateDecision("admin-ping", sessionRateIdentifier),
		requireAuth(authenticator),
		requireCapability(principals, logger, identity.CapAdminOperations),
		requireRole(identity.RoleAdmin),
		func(c *gin.Context) {
			c.Header("Cache-Control", "no-store")
			c.Status(http.StatusNoContent)
		},
	)
}

// newEngine composes the middleware chain and the fallback handlers, without
// registering any product route. Tests build on it directly so that what they
// exercise is the same chain NewRouter ships.
func newEngine(cfg *config.Config, logger *logging.Logger) (*gin.Engine, error) {
	r := gin.New()

	// Client-IP normalization. Gin's default is to trust every proxy, which
	// lets any client forge its apparent address through a forwarding header.
	// An empty configured list means trust none.
	if err := r.SetTrustedProxies(cfg.TrustedProxies()); err != nil {
		return nil, fmt.Errorf("configuring trusted proxies: %w", err)
	}

	// Required for methodNotAllowedHandler to run at all; without it Gin
	// answers an unsupported method with a bare 404.
	r.HandleMethodNotAllowed = true

	r.Use(requestIDMiddleware())
	r.Use(requestLogger(logger))
	r.Use(recovery(logger))

	// Unmatched routes and unsupported methods run through the same chain, so
	// they are correlated and logged like any other attempt.
	r.NoRoute(notFoundHandler())
	r.NoMethod(methodNotAllowedHandler(r))

	return r, nil
}
