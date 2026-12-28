package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

type recordingSessionResolver struct {
	view       identity.SessionView
	err        error
	gotRequest identity.SessionResolutionRequest
}

func (r *recordingSessionResolver) Resolve(
	_ context.Context,
	request identity.SessionResolutionRequest,
) (identity.SessionView, error) {
	r.gotRequest = request
	return r.view, r.err
}

func TestSessionAuthenticatorPreservesUserIDSeam(t *testing.T) {
	credential := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	resolver := &recordingSessionResolver{view: identity.SessionView{
		Session: identity.AuthenticatedSession{AccountID: "account-1"},
	}}
	authenticator, err := NewSessionAuthenticator(resolver)
	if err != nil {
		t.Fatalf("NewSessionAuthenticator: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{Name: SessionCookieName, Value: credential})
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request

	userID, err := authenticator.UserFromRequest(context)
	if err != nil {
		t.Fatalf("UserFromRequest: %v", err)
	}
	if userID != "account-1" {
		t.Errorf("user ID = %q, want account-1", userID)
	}
	if resolver.gotRequest.CredentialDigest != identity.DigestToken(credential) ||
		resolver.gotRequest.UseKind != identity.UseReadOnly {
		t.Errorf("resolution input = %q/%v", resolver.gotRequest.CredentialDigest, resolver.gotRequest.UseKind)
	}
}

// Work moves the end of a session; a page that asks by itself, and a look at the
// session, do not.
func TestOnlyWorkIsActivity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	resolver := &recordingSessionResolver{}
	authenticator, err := NewSessionAuthenticator(resolver)
	if err != nil {
		t.Fatalf("NewSessionAuthenticator: %v", err)
	}
	router := gin.New()
	handler := func(c *gin.Context) { _, _ = authenticator.UserFromRequest(c) }
	for _, route := range AskedByItself {
		router.GET(route, handler)
	}
	router.POST("/api/v1/admin/uploads/:id/retry", handler)
	router.POST("/api/v1/admin/live/manual", handler)
	router.GET("/api/v1/admin/series", handler)
	router.GET("/api/v1/session", func(c *gin.Context) {
		_, _ = authenticator.Authenticate(c.Request, identity.UseReadOnly)
	})
	for _, test := range []struct {
		method, path string
		want         bool
	}{
		{http.MethodGet, "/api/v1/admin/series", true},
		{http.MethodPost, "/api/v1/admin/uploads/1/retry", true},
		{http.MethodPost, "/api/v1/admin/live/manual", true},
		{http.MethodGet, "/api/v1/admin/uploads/1", false},
		{http.MethodGet, "/api/v1/admin/video-uploads", false},
		{http.MethodGet, "/api/v1/admin/live", false},
		{http.MethodGet, "/api/v1/admin/attention", false},
		{http.MethodGet, "/api/v1/admin/dashboard", false},
		{http.MethodGet, "/api/v1/session", false},
	} {
		request := httptest.NewRequest(test.method, test.path, nil)
		request.AddCookie(&http.Cookie{
			Name: SessionCookieName, Value: base64.RawURLEncoding.EncodeToString(make([]byte, 32)),
		})
		resolver.gotRequest = identity.SessionResolutionRequest{}
		router.ServeHTTP(httptest.NewRecorder(), request)
		if resolver.gotRequest.CredentialDigest == "" || resolver.gotRequest.Activity != test.want {
			t.Errorf("%s %s: activity = %v, want %v", test.method, test.path, resolver.gotRequest.Activity, test.want)
		}
	}
}

func TestSessionCredentialDigestRejectsAmbiguousOrMalformedCookies(t *testing.T) {
	valid := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	tests := map[string][]*http.Cookie{
		"missing":   nil,
		"duplicate": {{Name: SessionCookieName, Value: valid}, {Name: SessionCookieName, Value: valid}},
		"short":     {{Name: SessionCookieName, Value: "c2hvcnQ"}},
		"padded":    {{Name: SessionCookieName, Value: valid + "="}},
		"wrong alphabet": {{
			Name: SessionCookieName, Value: strings.Repeat("/", 43),
		}},
	}
	for name, cookies := range tests {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			for _, cookie := range cookies {
				request.AddCookie(cookie)
			}
			if _, err := SessionCredentialDigest(request); !errors.Is(
				err, identity.ErrAuthenticationRequired,
			) {
				t.Errorf("error = %v, want authentication required", err)
			}
		})
	}
}

func TestWriteSessionResponseUsesHardenedCookieAndNeverReflectsCredential(t *testing.T) {
	credentialBytes := make([]byte, 32)
	csrfBytes := make([]byte, 32)
	for i := range csrfBytes {
		csrfBytes[i] = 1
	}
	credential := config.NewSecret(base64.RawURLEncoding.EncodeToString(credentialBytes))
	csrf := config.NewSecret(base64.RawURLEncoding.EncodeToString(csrfBytes))
	recorder := httptest.NewRecorder()
	err := WriteSessionResponse(
		recorder,
		http.StatusCreated,
		identity.AuthenticatedSession{
			DisplayName: "Session Student",
			Role:        identity.RoleStudent,
			IdleExpiresAt: time.Date(
				2026, 8, 1, 12, 0, 0, 0, time.UTC,
			),
			AbsoluteExpiresAt: time.Date(
				2026, 8, 30, 12, 0, 0, 0, time.UTC,
			),
		},
		&credential,
		csrf,
	)
	if err != nil {
		t.Fatalf("WriteSessionResponse: %v", err)
	}
	if strings.Contains(recorder.Body.String(), credential.Expose()) {
		t.Fatal("JSON response reflected the session credential")
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookie count = %d, want 1", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != SessionCookieName || !cookie.Secure || !cookie.HttpOnly ||
		cookie.Path != "/" || cookie.Domain != "" ||
		cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie attributes are unsafe: %#v", cookie)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}
