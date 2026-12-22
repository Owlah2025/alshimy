package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
)

// adminBoundary is the one door of every route under /api/v1/admin/ that spec
// 002 adds (FR-020). A group taken from it always carries, in this order: the
// Origin and CSRF checks for a request that changes something, the session, the
// capability, and the admin role. Request bodies are read only after all of
// them, so a refused caller learns nothing about the shape of a request.
type adminBoundary struct {
	sessions      *SessionFoundation
	authenticator auth.Authenticator
	principals    identity.PrincipalResolver
	logger        *logging.Logger
}

func (b adminBoundary) group(parent *gin.RouterGroup, path string, capability identity.Capability) *gin.RouterGroup {
	group := parent.Group(path)
	group.Use(
		mutationsOnly(b.sessions.requireSessionMutationSecurity()),
		mutationsOnly(b.sessions.requireMatchingSessionCSRF()),
		requireAuth(b.authenticator),
		requireCapability(b.principals, b.logger, capability),
		requireRole(identity.RoleAdmin),
		noStore(),
	)
	return group
}

// mutationsOnly skips a check for GET, which changes nothing.
func mutationsOnly(check gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet {
			c.Next()
			return
		}
		check(c)
	}
}

// requireMatchingSessionCSRF compares the header with the token of the
// caller's own session. It runs after requireSessionMutationSecurity, which has
// already refused a missing or malformed token and stored the credential digest.
func (f *SessionFoundation) requireMatchingSessionCSRF() gin.HandlerFunc {
	return func(c *gin.Context) {
		view, err := f.repository.Resolve(c.Request.Context(), identity.SessionResolutionRequest{
			CredentialDigest: c.GetString(sessionCredentialDigestContextKey), UseKind: identity.UseStateChanging,
		})
		if err != nil {
			writeProblem(c, problem.Unauthenticated())
			return
		}
		if !view.CSRFToken.EqualString(c.GetHeader(csrfHeaderName)) {
			writeProblem(c, problem.SessionCSRFFailed())
			return
		}
		c.Next()
	}
}

// noStore keeps admin data out of every cache: it names unpublished content and
// carries the addresses of files that are not public yet (FR-014).
func noStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
