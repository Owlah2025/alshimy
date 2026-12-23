//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
)

// US5, scenarios 3 and 5, through the real session, boundary and database: a
// student is listed, becomes an admin, uses the admin area, is removed, and the
// session they already hold is refused on its very next admin request.
func TestRemovedAdminsExistingSessionIsRefusedAtOnce(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	insertHTTPSessionAccount(t, pool, "first@example.com", identity.StatusActive, true)
	insertHTTPSessionAccount(t, pool, "second@example.com", identity.StatusActive, true)
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO admin_entries (email, status) VALUES ('first@example.com', 'pending')`); err != nil {
		t.Fatal(err)
	}
	// Stands in for the new password that makes a listed email an admin; the real
	// one is tested in internal/identity.
	activate := func(email string) {
		t.Helper()
		if err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
			var accountID string
			if err := tx.QueryRow(context.Background(), `UPDATE admin_entries e SET status = 'active', account_id = a.id, activated_at = now()
				FROM accounts a WHERE e.email = $1 AND a.normalized_email = $1 RETURNING a.id::text`, email).Scan(&accountID); err != nil {
				return err
			}
			return identity.SetRoleInTransaction(context.Background(), tx, accountID, identity.RoleAdmin, time.Now().UTC())
		}); err != nil {
			t.Fatal(err)
		}
	}
	activate("first@example.com")
	router, sessions := realSessionRouterWithFoundation(t, pool, testCompromisedSource(t))
	service, err := settings.NewService(pool)
	if err != nil {
		t.Fatal(err)
	}
	foundation, err := NewSettingsFoundation(service, "contact@example.com")
	if err != nil {
		t.Fatal(err)
	}
	v1 := router.Group("/api/v1")
	mountPublicSettingsRoute(v1, foundation)
	mountSettingsRoutes(v1.Group("/admin"), foundation, adminBoundary{
		sessions: sessions, authenticator: sessions.authenticator, principals: identity.NewDBPrincipalResolver(pool),
		logger: logging.New(io.Discard, "alshimy-api-test", "development", logging.LevelFromString("info")),
	})

	type caller struct {
		cookie *http.Cookie
		csrf   string
	}
	signIn := func(email string) caller {
		t.Helper()
		login := postSessionLogin(t, router, email, httpSessionPassword)
		if login.status != http.StatusCreated {
			t.Fatalf("signing in %s: %d %s", email, login.status, login.body)
		}
		return caller{authenticatedCookie(t, login.setCookie), csrfFromSessionResponse(t, login.body)}
	}
	call := func(who caller, method, path, payload string, want int, code string) []byte {
		t.Helper()
		request := sessionRequest(method, path, who.cookie, who.csrf)
		if payload != "" {
			request.Body = io.NopCloser(bytes.NewReader([]byte(payload)))
			request.ContentLength = int64(len(payload))
			request.Header.Set("Content-Type", "application/json")
		}
		response := serveSessionRequest(router, request)
		if response.Code != want || !strings.Contains(response.Body.String(), code) {
			t.Fatalf("%s %s = %d %s, want %d %s", method, path, response.Code, response.Body.String(), want, code)
		}
		return response.Body.Bytes()
	}

	first, second := signIn("first@example.com"), signIn("second@example.com")
	call(second, http.MethodGet, "/api/v1/admin/admins", "", http.StatusForbidden, "NOT_AUTHORIZED")
	call(second, http.MethodPost, "/api/v1/admin/admins", `{"email":"second@example.com"}`, http.StatusForbidden, "NOT_AUTHORIZED")
	call(first, http.MethodPost, "/api/v1/admin/admins", `{"email":" Second@Example.com "}`, http.StatusCreated, `"needs_new_password":true`)

	// Being listed gives nothing by itself, whatever the password (BR-A6).
	call(second, http.MethodGet, "/api/v1/admin/admins", "", http.StatusForbidden, "NOT_AUTHORIZED")
	call(signIn("second@example.com"), http.MethodGet, "/api/v1/admin/admins", "", http.StatusForbidden, "NOT_AUTHORIZED")

	// The promotion ended the student session: an admin's session has the
	// admin's shorter limits.
	activate("second@example.com")
	call(second, http.MethodGet, "/api/v1/admin/admins", "", http.StatusUnauthorized, "")
	second = signIn("second@example.com")
	call(second, http.MethodGet, "/api/v1/admin/admins", "", http.StatusOK, `"limit":4`)

	call(first, http.MethodDelete, "/api/v1/admin/admins/first@example.com", "", http.StatusConflict, "CANNOT_REMOVE_SELF")
	call(first, http.MethodDelete, "/api/v1/admin/admins/second%40example.com", "", http.StatusNoContent, "")
	call(second, http.MethodGet, "/api/v1/admin/admins", "", http.StatusUnauthorized, "")
	call(second, http.MethodPost, "/api/v1/admin/admins", `{"email":"second@example.com"}`, http.StatusUnauthorized, "")
	second = signIn("second@example.com")
	call(second, http.MethodGet, "/api/v1/admin/site-settings", "", http.StatusForbidden, "NOT_AUTHORIZED")

	// Anyone reads the public fields, and only them.
	var public map[string]any
	if err := json.Unmarshal(call(second, http.MethodGet, "/api/v1/site-settings", "", http.StatusOK, "sheikh_name"), &public); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"about_text", "version", "updated_at"} {
		if _, there := public[field]; there {
			t.Errorf("the public settings carry %s", field)
		}
	}
	if public["contact_email"] != "contact@example.com" {
		t.Errorf("contact_email = %v", public["contact_email"])
	}

	// Without an address in the environment the field is there, and null.
	silent, err := NewSettingsFoundation(service, "")
	if err != nil {
		t.Fatal(err)
	}
	mountPublicSettingsRoute(router.Group("/silent"), silent)
	if body := call(second, http.MethodGet, "/silent/site-settings", "", http.StatusOK, "sheikh_name"); !strings.Contains(string(body), `"contact_email":null`) {
		t.Errorf("without an address: %s", body)
	}
}
