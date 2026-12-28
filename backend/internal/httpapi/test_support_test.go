package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/humancheck"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
)

// fakeAuth is a shared test seam for pre-existing router tests. It does not
// mount routes or emulate a production handler.
type fakeAuth struct{ err error }

func (f fakeAuth) UserFromRequest(c *gin.Context) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	// Both production authenticators publish the authenticated session; a double that does not is
	// not modelling an authenticated request.
	c.Set("authenticated_session", identity.Session{ID: "test-session-user-1", AccountID: "user-1", State: identity.SessionActive})
	return "user-1", nil
}

// testSessionEndpointPolicies is the complete set of session rate-limit
// policies. NewSessionFoundation refuses to build when one is missing, so it
// lives here rather than being re-listed in every router setup — a route added
// with a new policy then fails in one place instead of five.
func testSessionEndpointPolicies() map[string]ratelimit.Policy {
	return map[string]ratelimit.Policy{
		"session-bootstrap":     ratelimit.DevelopmentAnonymousBootstrapPolicy(),
		"sessions":              ratelimit.DevelopmentLoginPolicy(),
		"session-resolution":    ratelimit.SessionReadPolicy("session-resolution"),
		"admin-ping":            ratelimit.SessionPolicy("admin-ping"),
		"session-confirmations": ratelimit.SessionConfirmationPolicy(),
		"session-renewals":      ratelimit.SessionPolicy("session-renewals"),
		"session-logout":        ratelimit.SessionPolicy("session-logout"),
		"password-changes":      ratelimit.SessionPolicy("password-changes"),
		"session-list":          ratelimit.SessionReadPolicy("session-list"),
		"session-end-all":       ratelimit.SessionPolicy("session-end-all"),
	}
}

// testHumanCheck lets everybody through and has limits of its own that are never
// reached, for the tests that are about something else. The check itself is
// tested in human_check_test.go and internal/humancheck.
func testHumanCheck(t *testing.T) *HumanCheck {
	t.Helper()
	limiter, err := ratelimit.New(admissionRateStore{allowed: true}, bytes.Repeat([]byte{0x32}, 32), time.Second)
	if err != nil {
		t.Fatalf("constructing human check limiter: %v", err)
	}
	check, err := NewHumanCheck(HumanCheckOptions{
		Checker: &countingChecker{outcome: humancheck.Passed}, SiteKey: config.TurnstileTestSiteKey, Limiter: limiter,
	})
	if err != nil {
		t.Fatalf("constructing human check: %v", err)
	}
	return check
}

// storedRecordings are recorded answers in a private storage of memory.
type storedRecordings map[string]string

func (files storedRecordings) OpenObject(_ context.Context, key string) (io.ReadCloser, int64, error) {
	file, found := files[key]
	if !found {
		return nil, 0, errors.New("no such file")
	}
	return io.NopCloser(strings.NewReader(file)), int64(len(file)), nil
}

// CopyAnswerToPublic puts the copy beside the recordings, under its public name.
func (files storedRecordings) CopyAnswerToPublic(_ context.Context, privateKey, publicKey string) error {
	file, found := files[privateKey]
	if !found {
		return errors.New("no such file")
	}
	files[publicKey] = file
	return nil
}

// countingChecker answers every check with one outcome and remembers what it
// was asked.
type countingChecker struct {
	outcome humancheck.Outcome
	asked   []checkedToken
}

type checkedToken struct {
	token   string
	action  humancheck.Action
	address string
}

func (c *countingChecker) Check(_ context.Context, token string, action humancheck.Action, address string) humancheck.Outcome {
	c.asked = append(c.asked, checkedToken{token, action, address})
	return c.outcome
}

// testCompromisedSource is the network-free screening source. Constructed with
// no fixture digests it treats every password as unbreached, which is what a
// router test that is not about screening wants; a test that is about screening
// builds its own with the digests it needs.
func testCompromisedSource(t *testing.T) identity.CompromisedRangeSource {
	t.Helper()
	source, err := identity.NewDeterministicCompromisedSource()
	if err != nil {
		t.Fatalf("constructing compromised-password source: %v", err)
	}
	return source
}

// assertProblemEnvelope checks the repository-wide public error contract
// without reproducing any retired handler behavior.
func assertProblemEnvelope(t *testing.T, rec *httptest.ResponseRecorder) problem.Problem {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != problem.ContentType {
		t.Errorf("Content-Type = %q, want %q", ct, problem.ContentType)
	}

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	if _, legacy := raw["error"]; legacy {
		t.Errorf("legacy {\"error\": ...} shape survived: %s", rec.Body.String())
	}

	var p problem.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body is not a Problem: %v", err)
	}
	if p.Status != rec.Code {
		t.Errorf("body status %d disagrees with HTTP status %d", p.Status, rec.Code)
	}
	if p.Type == "" || p.Code == "" || p.Title == "" {
		t.Errorf("problem is missing type/code/title: %+v", p)
	}
	wantCode := strings.ToUpper(strings.ReplaceAll(
		strings.TrimPrefix(p.Type, "https://api.alshimy.com/problems/"), "-", "_"))
	if p.Code != wantCode {
		t.Errorf("code %q contradicts type %q", p.Code, p.Type)
	}
	if header := rec.Header().Get(requestid.HeaderName); p.RequestID != header {
		t.Errorf("body request_id %q != X-Request-ID %q", p.RequestID, header)
	}
	if p.Instance == "" || !strings.HasPrefix(p.Instance, "urn:alshimy:problem:") {
		t.Errorf("instance %q is not an opaque URN", p.Instance)
	}
	if strings.Contains(p.Instance, "/api/") {
		t.Errorf("instance %q leaks a resource path", p.Instance)
	}
	for _, forbidden := range []string{
		"alshimy-video/raw", "/var/lib/alshimy/tmp", "video:transcode",
		"videos_lesson_id_key", "AccessDenied: signature mismatch",
		"eyJhbGciOiJIUzI1NiJ9.signed-playback-token",
	} {
		if strings.Contains(rec.Body.String(), forbidden) {
			t.Errorf("response leaked internal detail %q: %s", forbidden, rec.Body.String())
		}
	}
	return p
}
