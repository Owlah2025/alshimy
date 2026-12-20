package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// GET /api/v1/admin/ping is what the admin layout asks before it renders
// (contracts/ui-routes.md): 204 for an admin, 403 for a student, 401 signed out.
// That a role other than ADMIN or STUDENT cannot be stored is
// TestBaselineTables in internal/db.
func TestAdminPingAnswersAdminsAndRefusesStudents(t *testing.T) {
	admin := identity.Principal{
		AccountID: "11111111-1111-1111-1111-111111111111", Role: identity.RoleAdmin,
		Status: identity.StatusActive, CredentialState: identity.CredentialActive,
	}
	r, _ := authzRouter(t, fixedPrincipals{principal: admin})
	if rec := do(r, newAuthenticatedRequest(http.MethodGet, "/api/v1/admin/ping", nil)); rec.Code != http.StatusNoContent {
		t.Fatalf("admin ping status = %d, want 204 (body %s)", rec.Code, rec.Body.String())
	}

	student := identity.Principal{
		AccountID: "22222222-2222-2222-2222-222222222222", Role: identity.RoleStudent,
		Status: identity.StatusActive, CredentialState: identity.CredentialActive,
	}
	r, buf := authzRouter(t, fixedPrincipals{principal: student})
	rec := do(r, newAuthenticatedRequest(http.MethodGet, "/api/v1/admin/ping", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("student ping status = %d, want 403", rec.Code)
	}
	if p := assertProblemEnvelope(t, rec); p.Code != "NOT_AUTHORIZED" {
		t.Errorf("student ping code = %q, want NOT_AUTHORIZED", p.Code)
	}
	assertDenyLogged(t, buf, "ROLE_LACKS_CAPABILITY")

	signedOut := httptest.NewRequest(http.MethodGet, "/api/v1/admin/ping", nil)
	signedOut.Header.Set("Origin", "https://alshimy.example")
	if rec := do(r, signedOut); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out ping status = %d, want 401", rec.Code)
	}
}
