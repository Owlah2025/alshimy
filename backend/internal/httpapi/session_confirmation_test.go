package httpapi

import (
	"net/http"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// FR-012, FR-043: the password once more, with every protection of a change.
func TestConfirmingASessionOverHTTP(t *testing.T) {
	student := identity.Principal{
		AccountID: "22222222-2222-2222-2222-222222222222", Role: identity.RoleStudent,
		Status: identity.StatusActive, CredentialState: identity.CredentialActive,
	}
	for _, test := range []struct {
		name   string
		change func(*http.Request)
		status int
		code   string
	}{
		{"right", func(*http.Request) {}, http.StatusNoContent, ""},
		{"without the token", func(r *http.Request) { r.Header.Del("X-CSRF-Token") }, http.StatusForbidden, "CSRF_FAILED"},
		{"from another site", func(r *http.Request) { r.Header.Set("Origin", "https://attacker.example") }, http.StatusForbidden, "ORIGIN_NOT_ALLOWED"},
		{"signed out", func(r *http.Request) { r.Header.Del("Cookie") }, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r, _ := authzRouter(t, fixedPrincipals{principal: student})
			req := newAuthenticatedRequest(http.MethodPost, "/api/v1/session-confirmations", []byte(`{"password":"a password of a test 9"}`))
			test.change(req)
			rec := do(r, req)
			if rec.Code != test.status || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, %q: %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
			}
			if test.code != "" {
				if p := assertProblemEnvelope(t, rec); p.Code != test.code {
					t.Errorf("code = %q, want %q", p.Code, test.code)
				}
			}
		})
	}
	stopped := student
	stopped.Status = identity.StatusSuspended
	r, _ := authzRouter(t, fixedPrincipals{principal: stopped})
	if rec := do(r, newAuthenticatedRequest(http.MethodPost, "/api/v1/session-confirmations", []byte(`{"password":"a password of a test 9"}`))); rec.Code != http.StatusForbidden {
		t.Errorf("a stopped account = %d", rec.Code)
	}
}
