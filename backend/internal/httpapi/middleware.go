package httpapi

import (
	"errors"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
)

const (
	ctxUserIDKey    = "userID"
	ctxPrincipalKey = "principal"
)

// requireCapability resolves the caller's Principal and applies the
// deny-by-default policy. Must run after requireAuth.
//
// This is the middleware that makes the restricted bootstrap principal real:
// the bootstrap Administrator authenticates successfully and is then refused
// every capability except changing its password and ending its session, because
// its credential is CHANGE_REQUIRED. Nothing about that depends on the route
// knowing what a bootstrap Account is.
//
// The principal is resolved per request rather than read from the session, so a
// suspension or a completed password change takes effect on the next request
// instead of whenever a session happens to be rebuilt.
//
// Denials are uniform to the caller and typed in the log. §5 forbids letting a
// response distinguish "suspended" from "wrong role" from "no such Account";
// §6.1 puts the typed reason in security monitoring instead.
func requireCapability(
	resolver identity.PrincipalResolver,
	logger *logging.Logger,
	capability identity.Capability,
) gin.HandlerFunc {
	return requireAnyCapability(resolver, logger, capability)
}

// requireAnyCapability is requireCapability for a route that belongs to more than
// one kind of account. The log names the last one that was asked for.
func requireAnyCapability(
	resolver identity.PrincipalResolver,
	logger *logging.Logger,
	capabilities ...identity.Capability,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		capability := capabilities[0]
		accountID := c.GetString(ctxUserIDKey)

		principal, err := resolver.ResolvePrincipal(c.Request.Context(), accountID)
		if err != nil {
			if errors.Is(err, identity.ErrPrincipalNotFound) {
				logger.AuthorizationDenied(logging.AuthorizationEvent{
					RequestID:     requestid.FromContext(c.Request.Context()),
					Method:        c.Request.Method,
					RouteTemplate: c.FullPath(),
					Capability:    string(capability),
					DenyReason:    string(identity.DenyPrincipalNotFound),
				})
				writeProblem(c, problem.NotAuthorized())
				return
			}
			// A resolution fault is not a denial. Reporting it as one would
			// make a database outage look like an authorization decision in
			// every dashboard that counts refusals.
			logger.AuthorizationFault(logging.AuthorizationFaultEvent{
				RequestID:     requestid.FromContext(c.Request.Context()),
				Method:        c.Request.Method,
				RouteTemplate: c.FullPath(),
				Capability:    string(capability),
				Err:           err,
			})
			writeProblem(c, problem.Internal(""))
			return
		}

		var decision identity.Decision
		for _, capability = range capabilities {
			if decision = identity.Authorize(principal, capability); decision.Allowed {
				break
			}
		}
		if !decision.Allowed {
			logger.AuthorizationDenied(logging.AuthorizationEvent{
				RequestID:     requestid.FromContext(c.Request.Context()),
				Method:        c.Request.Method,
				RouteTemplate: c.FullPath(),
				Capability:    string(capability),
				DenyReason:    string(decision.Reason),
			})
			writeProblem(c, problem.NotAuthorized())
			return
		}

		c.Set(ctxPrincipalKey, principal)
		c.Next()
	}
}

// requireOwnAccount lets in who looks after an account of their own: an active
// student or an active admin. Whoever must change the password first, and a
// stopped or deleted account, is refused as everywhere.
func requireOwnAccount(resolver identity.PrincipalResolver, logger *logging.Logger) gin.HandlerFunc {
	return requireAnyCapability(resolver, logger, identity.CapOwnLearning, identity.CapAdminOperations)
}

// principalFrom returns the Principal established by requireCapability.
func principalFrom(c *gin.Context) (identity.Principal, bool) {
	v, ok := c.Get(ctxPrincipalKey)
	if !ok {
		return identity.Principal{}, false
	}
	p, ok := v.(identity.Principal)
	return p, ok
}

// requireAuth resolves the caller's identity but does not decide any
// capability; it is the shared first step of every protected route.
//
// The authenticator's error is not reported: it describes why authentication
// failed, and §5 keeps hidden Account state out of public responses. The
// response is the uniform challenge for every cause.
func requireAuth(authenticator auth.Authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := authenticator.UserFromRequest(c)
		if err != nil {
			writeProblem(c, problem.Unauthenticated())
			return
		}
		c.Set(ctxUserIDKey, userID)
		c.Next()
	}
}
