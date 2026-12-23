package httpapi

import (
	"context"
	"errors"
	"math"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/humancheck"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

const (
	humanCheckHeaderName        = "X-Human-Check"
	humanCheckOutcomeContextKey = "humanCheckOutcome"
	// humanCheckRetrySeconds is what a form is told when Cloudflare is away.
	humanCheckRetrySeconds = 30
)

type humanChecker interface {
	Check(ctx context.Context, token string, action humancheck.Action, address string) humancheck.Outcome
}

// HumanCheck stands before the four forms that anyone can send (spec 009,
// FR-012). The foundations require it, so no composition of the router can
// mount one of these routes without it.
type HumanCheck struct {
	checker humanChecker
	siteKey string
	limiter *ratelimit.Limiter
	policy  ratelimit.Policy
}

type HumanCheckOptions struct {
	Checker humanChecker
	// SiteKey is public. The forms get it from the session bootstrap.
	SiteKey string
	Limiter *ratelimit.Limiter
}

func NewHumanCheck(options HumanCheckOptions) (*HumanCheck, error) {
	if options.Checker == nil || options.SiteKey == "" || options.Limiter == nil {
		return nil, errors.New("human check dependencies are required")
	}
	policy := ratelimit.HumanCheckPolicy()
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	return &HumanCheck{checker: options.Checker, siteKey: options.SiteKey, limiter: options.Limiter, policy: policy}, nil
}

// require belongs after requireAdmission and before the limits of the route
// (specs/009-deployment/contracts/http-api.md, "Order on such a route"). A
// token works once, so it is not used up on a request that the form protection
// refuses; and a program that never passes cannot use up the tries of somebody
// else's email address.
func (h *HumanCheck) require(action humancheck.Action) gin.HandlerFunc {
	return func(c *gin.Context) {
		decision := h.limiter.Decide(c.Request.Context(), h.policy, ratelimit.Input{
			ClientIP: c.ClientIP(), AnonymousID: c.GetString(anonymousIDContextKey),
		})
		c.Set(limiterOutcomeContextKey, string(decision.Outcome))
		if !decision.Allowed {
			c.Header("Cache-Control", "no-store")
			setAdmissionFailureStage(c, admissionFailureStageRateDecision)
			if decision.Outcome == ratelimit.OutcomeDenied || decision.Outcome == ratelimit.OutcomeFallbackDenied {
				if seconds := int(math.Ceil(decision.RetryAfter.Seconds())); seconds > 0 {
					c.Header("Retry-After", strconv.Itoa(seconds))
				}
				writeProblem(c, problem.RateLimited())
				return
			}
			writeProblem(c, problem.RateLimitingUnavailable())
			return
		}

		outcome := h.checker.Check(c.Request.Context(), c.GetHeader(humanCheckHeaderName), action, c.ClientIP())
		c.Set(humanCheckOutcomeContextKey, string(outcome))
		if outcome == humancheck.Passed {
			c.Next()
			return
		}
		c.Header("Cache-Control", "no-store")
		setAdmissionFailureStage(c, admissionFailureStageHumanCheck)
		if outcome == humancheck.Unavailable || outcome == humancheck.Misconfigured {
			c.Header("Retry-After", strconv.Itoa(humanCheckRetrySeconds))
			writeProblem(c, problem.HumanCheckUnavailable())
			return
		}
		writeProblem(c, problem.HumanCheckFailed())
	}
}
