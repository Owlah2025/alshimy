package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

// denyingRateStore refuses every request, and remembers under which keys.
type denyingRateStore struct{ keys []string }

func (s *denyingRateStore) Decide(_ context.Context, entries []ratelimit.Entry) (bool, error) {
	for _, entry := range entries {
		s.keys = append(s.keys, entry.Key)
	}
	return false, nil
}

// FR-027: over the limit the answer is 429 with the time to wait, the search does
// not run, and each address has a limit of its own.
func TestSearchOverTheLimitIsRefusedBeforeItRuns(t *testing.T) {
	store := &denyingRateStore{}
	limiter, err := ratelimit.New(store, bytes.Repeat([]byte{0x31}, 32), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	foundation := &PublicFoundation{limiter: limiter}
	r := gin.New()
	ran := false
	r.GET("/search", foundation.limited(ratelimit.PublicSearchPolicy()), func(c *gin.Context) { ran = true })

	for _, address := range []string{"192.0.2.1:1234", "192.0.2.2:1234"} {
		req := httptest.NewRequest(http.MethodGet, "/search?q=x", nil)
		req.RemoteAddr = address
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"RATE_LIMITED"`) {
			t.Errorf("over the limit: %d %s", rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Retry-After"); got != "60" {
			t.Errorf("Retry-After = %q, want 60", got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", got)
		}
	}
	if ran {
		t.Error("a refused search ran")
	}
	if len(store.keys) != 2 || store.keys[0] == store.keys[1] {
		t.Errorf("two addresses share a limit: %v", store.keys)
	}
}
