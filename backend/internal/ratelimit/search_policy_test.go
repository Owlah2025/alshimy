package ratelimit

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Spec 003, research R7: twenty searches at once and then one a second, for each
// address by itself, also while Redis does not answer.
func TestPublicSearchPolicyLimitsOneAddress(t *testing.T) {
	policy := PublicSearchPolicy()
	if err := policy.Validate(); err != nil {
		t.Fatal(err)
	}
	limiter, err := New(unavailableStore{}, []byte(strings.Repeat("s", 32)), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0).UTC()
	limiter.now = func() time.Time { return now }
	limiter.local.now = func() time.Time { return now }
	search := func(address string) Decision {
		return limiter.Decide(context.Background(), policy, Input{ClientIP: address})
	}

	for n := 1; n <= 20; n++ {
		if decision := search("192.0.2.1"); !decision.Allowed {
			t.Fatalf("search %d of 20 is refused: %+v", n, decision)
		}
	}
	if decision := search("192.0.2.1"); decision.Allowed || decision.Outcome != OutcomeFallbackDenied || decision.RetryAfter != time.Minute {
		t.Fatalf("search 21 at once: %+v", decision)
	}
	if decision := search("192.0.2.2"); !decision.Allowed {
		t.Fatalf("a neighbour is refused for another address: %+v", decision)
	}
	now = now.Add(time.Second)
	if !search("192.0.2.1").Allowed || search("192.0.2.1").Allowed {
		t.Fatal("after a second there is room for one search")
	}
}
