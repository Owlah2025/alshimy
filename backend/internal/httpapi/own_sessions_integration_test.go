//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

type listedSessions struct {
	Data []struct {
		ID      string `json:"id"`
		Current bool   `json:"current"`
	} `json:"data"`
}

// FR-039 of 009 and FR-009 of 007 on the real router, database and permission
// policy: an admin and a student each see and end only their own.
func TestEverybodySeesAndEndsOnlyTheirOwnSessions(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	for _, email := range []string{"first@example.com", "second@example.com", "student@example.com"} {
		insertHTTPSessionAccount(t, pool, email, identity.StatusActive, true)
	}
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("beginning: %v", err)
	}
	if _, err := tx.Exec(context.Background(), `SELECT set_config('alshimy.admin_list_change', 'on', true)`); err != nil {
		t.Fatalf("opening the role change: %v", err)
	}
	if _, err := tx.Exec(context.Background(), `UPDATE accounts SET role = 'ADMIN' WHERE email <> 'student@example.com'`); err != nil {
		t.Fatalf("making two admins: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("committing: %v", err)
	}
	router := realSessionRouter(t, pool)
	signIn := func(email string) (*http.Cookie, string) {
		login := postSessionLogin(t, router, email, httpSessionPassword)
		if login.status != http.StatusCreated {
			t.Fatalf("signing in as %s = %d: %s", email, login.status, login.body)
		}
		return authenticatedCookie(t, login.setCookie), csrfFromSessionResponse(t, login.body)
	}
	there, _ := signIn("first@example.com")
	here, csrf := signIn("first@example.com")
	second, _ := signIn("second@example.com")
	student, studentCSRF := signIn("student@example.com")

	list := func(cookie *http.Cookie) listedSessions {
		answer := serveSessionRequest(router, sessionRequest(http.MethodGet, "/api/v1/sessions", cookie, ""))
		if answer.Code != http.StatusOK || answer.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("list = %d, %q: %s", answer.Code, answer.Header().Get("Cache-Control"), answer.Body.String())
		}
		var got listedSessions
		if err := json.Unmarshal(answer.Body.Bytes(), &got); err != nil {
			t.Fatalf("decoding the list: %v", err)
		}
		return got
	}
	if got := list(here).Data; len(got) != 2 || !got[0].Current || got[1].Current {
		t.Fatalf("the first admin's list = %+v, want two, the newest current", got)
	}
	if got := list(there).Data; len(got) != 2 || got[0].Current || !got[1].Current {
		t.Fatalf("the same list from the other device = %+v", got)
	}
	if got := list(second).Data; len(got) != 1 || !got[0].Current {
		t.Fatalf("the second admin's list = %+v, want only their own", got)
	}

	ended := serveSessionRequest(router, sessionRequest(http.MethodDelete, "/api/v1/sessions", here, csrf))
	if ended.Code != http.StatusNoContent {
		t.Fatalf("ending all = %d: %s", ended.Code, ended.Body.String())
	}
	if cleared := authenticatedCookie(t, ended.Header().Values("Set-Cookie")); cleared.MaxAge >= 0 {
		t.Fatalf("the cookie was not cleared: %#v", cleared)
	}
	for name, cookie := range map[string]*http.Cookie{"this device": here, "the other device": there} {
		if after := serveSessionRequest(router, sessionRequest(http.MethodGet, "/api/v1/session", cookie, "")); after.Code != http.StatusUnauthorized {
			t.Fatalf("%s still answers %d", name, after.Code)
		}
	}
	if got := list(second).Data; len(got) != 1 {
		t.Fatalf("the second admin lost their session: %+v", got)
	}

	if got := list(student).Data; len(got) != 1 || !got[0].Current {
		t.Fatalf("the student's list = %+v, want only their own", got)
	}
	phone, _ := signIn("student@example.com")
	if ended := serveSessionRequest(router, sessionRequest(http.MethodDelete, "/api/v1/sessions", student, studentCSRF)); ended.Code != http.StatusNoContent {
		t.Fatalf("a student ending all = %d: %s", ended.Code, ended.Body.String())
	}
	for name, cookie := range map[string]*http.Cookie{"the student's laptop": student, "the student's phone": phone} {
		if after := serveSessionRequest(router, sessionRequest(http.MethodGet, "/api/v1/session", cookie, "")); after.Code != http.StatusUnauthorized {
			t.Fatalf("%s still answers %d", name, after.Code)
		}
	}
	if got := list(second).Data; len(got) != 1 {
		t.Fatalf("a student ended an admin's session: %+v", got)
	}
}
