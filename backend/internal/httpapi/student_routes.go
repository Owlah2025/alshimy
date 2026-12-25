package httpapi

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/listening"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

// StudentFoundation is everything under /me (spec 007). Its limiter is its own:
// without Redis a limiter remembers a fixed number of names, and a flood of
// made-up sessions must not fill the list in which attempts are counted
// (research R18).
type StudentFoundation struct {
	students  *identity.Students
	listening *listening.Store
	limiter   *ratelimit.Limiter
}

type StudentFoundationOptions struct {
	Students  *identity.Students
	Listening *listening.Store
	Limiter   *ratelimit.Limiter
}

func NewStudentFoundation(options StudentFoundationOptions) (*StudentFoundation, error) {
	if options.Students == nil || options.Listening == nil || options.Limiter == nil {
		return nil, errors.New("the students, their listening and a rate limiter of their own are required")
	}
	return &StudentFoundation{students: options.Students, listening: options.Listening, limiter: options.Limiter}, nil
}

// WithStudentFoundation mounts the routes under /me. They need the sessions.
func WithStudentFoundation(foundation *StudentFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil {
			return fmt.Errorf("complete student foundation is required")
		}
		if options.students != nil {
			return fmt.Errorf("student foundation is already configured")
		}
		options.students = foundation
		return nil
	}
}

// studentLimit is how often a route under /me answers.
type studentLimit struct {
	policy ratelimit.Policy
	// of names what is counted. The account is always part of it.
	of func(*gin.Context) string
	// letThrough: when neither Redis nor the process can count, go on. Only for the
	// routes of an attempt: a student must not lose an exam because a counter is
	// away, and the account's own boundary stands before them.
	letThrough bool
}

// everythingElse is the limit of every route without a number of its own.
var everythingElse = studentLimit{policy: ratelimit.StudentPolicy("me", ratelimit.StudentRequestsPerMinute), of: signedInAccount}

// listeningChanges: a page gathers what it has to say and sends it rarely.
var listeningChanges = studentLimit{policy: ratelimit.StudentPolicy("me-listening", ratelimit.ListeningChangesPerMinute), of: signedInAccount}

// studentRoute is one route under /me. The list is a value, so that a test can
// read the limit of each one.
type studentRoute struct {
	method, path string
	limit        studentLimit
	body         func() any
	handle       gin.HandlerFunc
}

func (f *StudentFoundation) routes() []studentRoute {
	h := &studentHandlers{students: f.students, listening: f.listening}
	return []studentRoute{
		{method: http.MethodGet, path: "", limit: everythingElse, handle: h.profile},
		{method: http.MethodPatch, path: "", limit: everythingElse, body: func() any { return &studentNameRequest{} }, handle: h.rename},
		{method: http.MethodGet, path: "/series", limit: everythingElse, handle: h.series},
		{method: http.MethodGet, path: "/listening", limit: everythingElse, handle: h.places},
		{method: http.MethodPost, path: "/listening", limit: listeningChanges, body: func() any { return &listeningRequest{} }, handle: h.listen},
	}
}

// studentBoundary is the one door of every route under /me, built from the parts
// of adminBoundary: the Origin and CSRF checks for a request that changes
// something, the session, the capability OWN_LEARNING and the role. Only then the
// limit, and the body last, so a refused caller learns nothing about a request.
type studentBoundary struct {
	sessions      *SessionFoundation
	authenticator auth.Authenticator
	principals    identity.PrincipalResolver
	logger        *logging.Logger
}

func mountStudentRoutes(v1 *gin.RouterGroup, foundation *StudentFoundation, boundary studentBoundary) {
	group := v1.Group("/me")
	group.Use(
		privateNoStore(),
		mutationsOnly(boundary.sessions.requireSessionMutationSecurity()),
		mutationsOnly(boundary.sessions.requireMatchingSessionCSRF()),
		requireAuth(boundary.authenticator),
		requireCapability(boundary.principals, boundary.logger, identity.CapOwnLearning),
		requireRole(identity.RoleStudent),
	)
	for _, route := range foundation.routes() {
		chain := []gin.HandlerFunc{foundation.requireStudentRate(route.limit)}
		if route.body != nil {
			chain = append(chain, strictJSONMiddleware(route.body, contentRequestBodyLimit))
		}
		group.Handle(route.method, route.path, append(chain, privateNoStore(), route.handle)...)
	}
}

// privateNoStore keeps what belongs to one person out of every store on the way.
func privateNoStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Next()
	}
}

func (f *StudentFoundation) requireStudentRate(limit studentLimit) gin.HandlerFunc {
	return func(c *gin.Context) {
		decision := f.limiter.Decide(c.Request.Context(), limit.policy, ratelimit.Input{Identifier: limit.of(c), ClientIP: c.ClientIP()})
		c.Set(limiterOutcomeContextKey, string(decision.Outcome))
		if decision.Allowed || limit.letThrough && decision.Outcome == ratelimit.OutcomeUnavailable {
			c.Next()
			return
		}
		if decision.Outcome == ratelimit.OutcomeUnavailable {
			writeProblem(c, problem.RateLimitingUnavailable())
			return
		}
		if seconds := int(math.Ceil(decision.RetryAfter.Seconds())); seconds > 0 {
			c.Header("Retry-After", strconv.Itoa(seconds))
		}
		writeProblem(c, problem.RateLimited())
	}
}
