package ratelimit

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Spec 003, research R7, and spec 006, contracts/http-api.md: twenty at once and
// then one a second, for each address by itself, also while Redis does not answer.
func TestPoliciesWithABurstLimitOneAddress(t *testing.T) {
	for id, policy := range map[string]Policy{"public-search-v1": PublicSearchPolicy(), "question-track-v1": QuestionTrackPolicy()} {
		t.Run(id, func(t *testing.T) {
			if err := policy.Validate(); err != nil || policy.ID != id || policy.FailClosed {
				t.Fatalf("policy %s, fail closed %v: %v", policy.ID, policy.FailClosed, err)
			}
			limiter, err := New(unavailableStore{}, []byte(strings.Repeat("s", 32)), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Unix(1_800_000_000, 0).UTC()
			limiter.now = func() time.Time { return now }
			limiter.local.now = func() time.Time { return now }
			ask := func(address string) Decision {
				return limiter.Decide(context.Background(), policy, Input{ClientIP: address})
			}

			for n := 1; n <= 20; n++ {
				if decision := ask("192.0.2.1"); !decision.Allowed {
					t.Fatalf("request %d of 20 is refused: %+v", n, decision)
				}
			}
			if decision := ask("192.0.2.1"); decision.Allowed || decision.Outcome != OutcomeFallbackDenied || decision.RetryAfter != time.Minute {
				t.Fatalf("request 21 at once: %+v", decision)
			}
			if decision := ask("192.0.2.2"); !decision.Allowed {
				t.Fatalf("a neighbour is refused for another address: %+v", decision)
			}
			now = now.Add(time.Second)
			if !ask("192.0.2.1").Allowed || ask("192.0.2.1").Allowed {
				t.Fatal("after a second there is room for one request")
			}
		})
	}
}
