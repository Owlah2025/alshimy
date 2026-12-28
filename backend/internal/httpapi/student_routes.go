package httpapi

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/exams"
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
	exams     *exams.Service
	limiter   *ratelimit.Limiter
	fresh     time.Duration
}

type StudentFoundationOptions struct {
	Students  *identity.Students
	Listening *listening.Store
	Exams     *exams.Service
	Limiter   *ratelimit.Limiter
	// Fresh is how long ago the password may have been typed for what stops or
	// deletes an account (research R16).
	Fresh time.Duration
}

func NewStudentFoundation(options StudentFoundationOptions) (*StudentFoundation, error) {
	if options.Students == nil || options.Listening == nil || options.Exams == nil || options.Limiter == nil || options.Fresh <= 0 {
		return nil, errors.New("the students, their listening, the exams, a rate limiter of their own and the time of a confirmed session are required")
	}
	return &StudentFoundation{students: options.Students, listening: options.Listening, exams: options.Exams, limiter: options.Limiter, fresh: options.Fresh}, nil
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

// ofAttempt counts one attempt. The path gives its id, and only the student whose
// it is gets as far as this number (requireRouteRate).
func ofAttempt(c *gin.Context) string { return signedInAccount(c) + " " + c.Param("id") }

func attemptLimit(endpoint string, perMinute int64) studentLimit {
	return studentLimit{policy: ratelimit.StudentPolicy(endpoint, perMinute), of: ofAttempt, letThrough: true}
}

var (
	// readingAttempt has the number of everything else and goes on without a counter.
	readingAttempt    = studentLimit{policy: everythingElse.policy, of: signedInAccount, letThrough: true}
	openingAttempt    = attemptLimit("attempt-holder", ratelimit.AttemptPagesPerMinute)
	storingAnswers    = attemptLimit("attempt-answers", ratelimit.AttemptAnswersPerMinute)
	submittingAttempt = attemptLimit("attempt-submission", ratelimit.AttemptPagesPerMinute)
)

// studentRoute is one route under /me. The list is a value, so that a test can
// read the limit of each one.
type studentRoute struct {
	method, path string
	limit        studentLimit
	// ofAttempt: the number is for each attempt of the student.
	ofAttempt bool
	body      func() any
	handle    gin.HandlerFunc
}

func (f *StudentFoundation) routes() []studentRoute {
	h := &studentHandlers{students: f.students, listening: f.listening, fresh: f.fresh}
	e := &examHandlers{exams: f.exams}
	sheet := func() any { return &exams.Sheet{} }
	return []studentRoute{
		{method: http.MethodGet, path: "", limit: everythingElse, handle: h.profile},
		{method: http.MethodPatch, path: "", limit: everythingElse, body: func() any { return &studentNameRequest{} }, handle: h.rename},
		{method: http.MethodDelete, path: "", limit: everythingElse, handle: h.delete},
		{method: http.MethodPost, path: "/telegram", limit: everythingElse, handle: h.telegramLink},
		{method: http.MethodDelete, path: "/telegram", limit: everythingElse, handle: h.disconnectTelegram},
		{method: http.MethodGet, path: "/series", limit: everythingElse, handle: h.series},
		{method: http.MethodGet, path: "/listening", limit: everythingElse, handle: h.places},
		{method: http.MethodPost, path: "/listening", limit: listeningChanges, body: func() any { return &listeningRequest{} }, handle: h.listen},
		{method: http.MethodGet, path: "/exams", limit: everythingElse, handle: e.mine},
		{method: http.MethodGet, path: "/exams/:slug", limit: everythingElse, handle: e.mineAt},
		{method: http.MethodPost, path: "/attempts", limit: everythingElse, body: func() any { return &startRequest{} }, handle: e.start},
		{method: http.MethodGet, path: "/attempts/:id", limit: readingAttempt, handle: e.attempt},
		{method: http.MethodPost, path: "/attempts/:id/holder", limit: openingAttempt, ofAttempt: true, body: func() any { return &exams.Page{} }, handle: e.open},
		{method: http.MethodPut, path: "/attempts/:id/answers", limit: storingAnswers, ofAttempt: true, body: sheet, handle: e.store},
		{method: http.MethodPost, path: "/attempts/:id/submission", limit: submittingAttempt, ofAttempt: true, body: sheet, handle: e.submit},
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
		chain := []gin.HandlerFunc{foundation.requireRouteRate(route)}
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

// requireRouteRate counts the attempts that the student has by themselves. An id that
// is not one of them counts like everything else of the account, so that nobody can
// fill the list of the limiter with made-up ids. Then the route says that there is
// no such attempt, or, when the database is away, that.
func (f *StudentFoundation) requireRouteRate(route studentRoute) gin.HandlerFunc {
	limited := f.requireStudentRate(route.limit)
	if !route.ofAttempt {
		return limited
	}
	others := f.requireStudentRate(readingAttempt)
	return func(c *gin.Context) {
		if owns, err := f.exams.Owns(c.Request.Context(), signedInAccount(c), c.Param("id")); err != nil || !owns {
			others(c)
			return
		}
		limited(c)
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
