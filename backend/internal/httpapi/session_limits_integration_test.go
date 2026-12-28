//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

// examDay is the two questions about sessions and the panel's, with the limits of
// the site. Every made-up session is a good one, because this is about counting.
func examDay(t *testing.T, store ratelimit.Store) *gin.Engine {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	limiter, err := ratelimit.New(store, key, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	repository := &fakeSessionRepository{view: identity.SessionView{Session: identity.AuthenticatedSession{
		AccountID: "11111111-1111-1111-1111-111111111111", SessionID: "one", Role: identity.RoleAdmin,
		CredentialState: identity.CredentialActive, AuthenticatedAt: now, IdleExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(time.Hour),
	}}}
	foundation, err := NewSessionFoundation(SessionFoundationOptions{
		HumanCheck: testHumanCheck(t), PublicOrigin: "https://alshimy.example",
		CookieSigningKey: bytes.Repeat([]byte("a"), 32), AnonymousCSRFKey: bytes.Repeat([]byte("b"), 32), AnonymousSessionTTL: time.Hour,
		Repository: repository, Compromised: testCompromisedSource(t), Limiter: limiter, EndpointPolicies: testSessionEndpointPolicies(),
	})
	if err != nil {
		t.Fatal(err)
	}
	admin := fixedPrincipals{principal: identity.Principal{
		AccountID: "11111111-1111-1111-1111-111111111111", Role: identity.RoleAdmin, Status: identity.StatusActive, CredentialState: identity.CredentialActive,
	}}
	logger := logging.New(io.Discard, "alshimy-api-test", "development", logging.LevelFromString("info"))
	router := gin.New()
	router.Use(requestIDMiddleware())
	mountSessionRoutes(router.Group("/api/v1"), foundation, foundation.authenticator, admin, logger, nil)
	mountAdminPingRoute(router.Group("/api/v1"), foundation, foundation.authenticator, admin, logger)
	return router
}

func askAs(router *gin.Engine, path string, session int, address string) int {
	raw := make([]byte, 32)
	copy(raw, fmt.Sprintf("session %d", session))
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.RemoteAddr = address + ":40000"
	request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: base64.RawURLEncoding.EncodeToString(raw)})
	return do(router, request).Code
}

func realRedisStore(t *testing.T) ratelimit.Store {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("Redis is required for this test: %v", err)
	}
	return ratelimit.NewRedisStore(client)
}

// Research R18, SC-011: 200 students load five pages each in the minute in which
// an exam begins, behind one address and behind 200, with Redis and without it.
func TestTheStudentsOfAnExamDoNotRefuseEachOther(t *testing.T) {
	for name, store := range map[string]func(*testing.T) ratelimit.Store{
		"with Redis":    realRedisStore,
		"without Redis": func(*testing.T) ratelimit.Store { return awayRateStore{} },
	} {
		for place, address := range map[string]func(int) string{
			"behind one address":   func(int) string { return "192.0.2.7" },
			"behind 200 addresses": func(student int) string { return fmt.Sprintf("198.51.%d.%d", student/100, student%100+1) },
		} {
			t.Run(name+" "+place, func(t *testing.T) {
				t.Parallel()
				router := examDay(t, store(t))
				for load := range 5 {
					for student := range 200 {
						if code := askAs(router, "/api/v1/session", student, address(student)); code != http.StatusOK {
							t.Fatalf("load %d of student %d = %d", load+1, student, code)
						}
					}
				}
				if code := askAs(router, "/api/v1/sessions", 1, address(1)); code != http.StatusOK {
					t.Errorf("the list of devices after them = %d", code)
				}
				if code := askAs(router, "/api/v1/admin/ping", 900, "203.0.113.9"); code != http.StatusNoContent {
					t.Errorf("the panel after them = %d", code)
				}
			})
		}
	}
}

// One network with made-up sessions takes its own part and no more.
func TestAFloodOfSessionsLeavesRoomForTheOthers(t *testing.T) {
	router := examDay(t, realRedisStore(t))
	passed := 0
	for session := range 3_200 {
		if askAs(router, "/api/v1/session", 1_000+session, fmt.Sprintf("192.0.2.%d", session%250+1)) == http.StatusOK {
			passed++
		}
	}
	if passed != 3_000 {
		t.Errorf("one network passed %d times", passed)
	}
	for student := range 200 {
		if code := askAs(router, "/api/v1/session", student, "198.51.100.7"); code != http.StatusOK {
			t.Fatalf("student %d after the flood = %d", student, code)
		}
	}
}

// Without Redis two networks of made-up sessions fill the list of the sessions.
// The attempts are counted in another one.
func TestAFloodWithoutRedisRefusesNoAttempt(t *testing.T) {
	router := examDay(t, awayRateStore{})
	refused := 0
	for session := range 5_000 {
		if askAs(router, "/api/v1/session", 1_000+session, fmt.Sprintf("192.0.%d.7", 2+session%2)) != http.StatusOK {
			refused++
		}
	}
	if refused == 0 {
		t.Fatal("the flood never filled the list, so this test proves nothing")
	}
	limiter, err := ratelimit.New(awayRateStore{}, bytes.Repeat([]byte{0x33}, 32), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	foundation := &StudentFoundation{limiter: limiter}
	attempts := gin.New()
	attempts.Use(requestIDMiddleware())
	attempts.GET("/:id", foundation.requireStudentRate(studentLimit{
		policy: ratelimit.StudentPolicy("attempt-answers", ratelimit.AttemptAnswersPerMinute),
		of:     func(c *gin.Context) string { return c.Param("id") }, letThrough: true,
	}), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	for answer := range 60 {
		for student := range 200 {
			if code := do(attempts, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/%d", student), nil)).Code; code != http.StatusNoContent {
				t.Fatalf("answer %d of student %d = %d", answer+1, student, code)
			}
		}
	}
}
