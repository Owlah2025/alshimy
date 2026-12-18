//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
)

const v3Origin = "https://gradex.example"

func decodeJSON(t *testing.T, response *http.Response, target any) {
	t.Helper()
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if err := json.Unmarshal(body, target); err != nil {
		t.Fatalf("decoding %s: %v", body, err)
	}
}

// D-119: the Course owner prices their own Course through the owned routes;
// nobody else does, and offer prices are not accepted there.
func TestV3InstructorPricingRoutes(t *testing.T) {
	ts, pool, _, _, courseID, sectionID, adminToken, instToken := setupAdminPricingAPIServer(t)
	client := ts.Client()
	ctx := context.Background()
	rows := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM course_price_changes WHERE course_id = $1::uuid`, courseID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	response := doPricingRequest(t, client, http.MethodPut, ts.URL+"/api/v1/courses/"+courseID+"/price", instToken, v3Origin, instToken, []byte(`{"price_minor_units":30000}`))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("owner course price status = %d", response.StatusCode)
	}
	response.Body.Close()
	response = doPricingRequest(t, client, http.MethodPut, ts.URL+"/api/v1/courses/"+courseID+"/sections/"+sectionID+"/price", instToken, v3Origin, instToken, []byte(`{"price_minor_units":8000,"reason":"Launch"}`))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("owner section price status = %d", response.StatusCode)
	}
	response.Body.Close()

	// An Admin change with an internal reason, which the owner must not see.
	response = doPricingRequest(t, client, http.MethodPut, ts.URL+"/api/v1/admin/courses/"+courseID+"/price", adminToken, v3Origin, adminToken, []byte(`{"price_minor_units":31000,"reason":"internal: matched competitor promo"}`))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("admin course price status = %d", response.StatusCode)
	}
	response.Body.Close()

	response = doPricingRequest(t, client, http.MethodGet, ts.URL+"/api/v1/courses/"+courseID+"/price-history", instToken, "", "", nil)
	var history []map[string]any
	decodeJSON(t, response, &history)
	if len(history) != 3 {
		t.Fatalf("owner price history = %d rows, want 3", len(history))
	}
	for _, row := range history {
		if _, leaked := row["changed_by_account_id"]; leaked {
			t.Fatalf("owner price history exposes an account id: %v", row)
		}
		switch row["changed_by"] {
		case "YOU":
		case "GRADEX":
			if _, leaked := row["reason"]; leaked {
				t.Fatalf("owner price history exposes an Admin reason: %v", row)
			}
		default:
			t.Fatalf("owner price history changed_by = %v", row["changed_by"])
		}
	}
	before := rows()

	cases := []struct {
		name, method, path, token, body string
		want                            int
	}{
		{"admin is not the owner", http.MethodPut, "/api/v1/courses/" + courseID + "/price", adminToken, `{"price_minor_units":1}`, http.StatusForbidden},
		{"offer price is not accepted", http.MethodPut, "/api/v1/courses/" + courseID + "/price", instToken, `{"price_minor_units":30000,"offer_price_minor_units":20000}`, 0},
		{"negative price", http.MethodPut, "/api/v1/courses/" + courseID + "/price", instToken, `{"price_minor_units":-1}`, http.StatusUnprocessableEntity},
		{"missing price", http.MethodPut, "/api/v1/courses/" + courseID + "/price", instToken, `{"reason":"x"}`, http.StatusUnprocessableEntity},
		{"malformed section id", http.MethodPut, "/api/v1/courses/" + courseID + "/sections/not-a-uuid/price", instToken, `{"price_minor_units":1}`, http.StatusNotFound},
		// The authoring surface answers 403 for anything outside the owned Course.
		{"section of no course", http.MethodPut, "/api/v1/courses/" + courseID + "/sections/00000000-0000-0000-0000-0000000000aa/price", instToken, `{"price_minor_units":1}`, http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			response := doPricingRequest(t, client, c.method, ts.URL+c.path, c.token, v3Origin, c.token, []byte(c.body))
			defer response.Body.Close()
			if c.want == 0 {
				if response.StatusCode < 400 || response.StatusCode >= 500 {
					t.Fatalf("status = %d, want a 4xx refusal", response.StatusCode)
				}
			} else if response.StatusCode != c.want {
				t.Fatalf("status = %d, want %d", response.StatusCode, c.want)
			}
		})
	}
	if after := rows(); after != before {
		t.Fatalf("refused price changes wrote %d row(s)", after-before)
	}

	// Without the CSRF/origin protections the mutation never reaches the handler.
	response = doPricingRequest(t, client, http.MethodPut, ts.URL+"/api/v1/courses/"+courseID+"/price", instToken, "", "", []byte(`{"price_minor_units":1}`))
	response.Body.Close()
	if response.StatusCode < 400 || rows() != before {
		t.Fatalf("price change without CSRF/origin = %d, want refused with no write", response.StatusCode)
	}
}

// D-119: an Admin reviews activity after the fact; the review is separate from
// the event and only Admins can write it.
func TestV3AdminActivityReviewRoutes(t *testing.T) {
	ts, pool, _, instID, courseID, _, adminToken, instToken := setupAdminPricingAPIServer(t)
	client := ts.Client()
	ctx := context.Background()

	var eventID string
	if err := pool.QueryRow(ctx, `INSERT INTO audit_events (actor_account_id, actor_role, actor_descriptor, action, module, target_type, target_id, reason, metadata)
		VALUES ($1::uuid, 'INSTRUCTOR', 'fixture', 'COURSE_REVISION_PUBLISHED', 'CATALOG_AND_AUTHORING', 'COURSE', $2, 'fixture', '{"first_publication": true}')
		RETURNING id::text`, instID, courseID).Scan(&eventID); err != nil {
		t.Fatal(err)
	}

	list := func(query string) []map[string]any {
		response := doPricingRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/audit-events?"+query, adminToken, "", "", nil)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("audit list %s status = %d", query, response.StatusCode)
		}
		var page struct {
			Events []map[string]any `json:"audit_events"`
		}
		decodeJSON(t, response, &page)
		return page.Events
	}
	needs := list("reviewState=NEEDS_ATTENTION&courseId=" + courseID)
	if len(needs) != 1 || needs[0]["id"] != eventID {
		t.Fatalf("NEEDS_ATTENTION for course = %v, want the first publication", needs)
	}

	path := ts.URL + "/api/v1/admin/audit-events/" + eventID
	response := doPricingRequest(t, client, http.MethodPut, path+"/review", instToken, v3Origin, instToken, []byte(`{"state":"REVIEWED"}`))
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("Instructor review status = %d, want 403", response.StatusCode)
	}
	response = doPricingRequest(t, client, http.MethodPut, path+"/review", adminToken, v3Origin, adminToken, []byte(`{"state":"REVIEWED","expected_revision":0}`))
	var review map[string]any
	if response.StatusCode != http.StatusOK {
		t.Fatalf("Admin review status = %d", response.StatusCode)
	}
	decodeJSON(t, response, &review)
	if review["state"] != "REVIEWED" || review["revision"] != float64(1) {
		t.Fatalf("review = %v, want REVIEWED revision 1", review)
	}
	response = doPricingRequest(t, client, http.MethodPut, path+"/review", adminToken, v3Origin, adminToken, []byte(`{"state":"INTERVENED","expected_revision":0}`))
	response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("stale review status = %d, want 409", response.StatusCode)
	}
	response = doPricingRequest(t, client, http.MethodPost, path+"/notes", adminToken, v3Origin, adminToken, []byte(`{"body":"Looks fine."}`))
	response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("note status = %d, want 201", response.StatusCode)
	}
	response = doPricingRequest(t, client, http.MethodGet, path+"/notes", adminToken, "", "", nil)
	var notes struct {
		Notes []map[string]any `json:"notes"`
	}
	decodeJSON(t, response, &notes)
	if len(notes.Notes) != 1 {
		t.Fatalf("notes = %v, want 1", notes.Notes)
	}
	reviewed := list(fmt.Sprintf("reviewState=REVIEWED&courseId=%s", courseID))
	if len(reviewed) != 1 {
		t.Fatalf("REVIEWED for course = %d events, want 1", len(reviewed))
	}
	if response := doPricingRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/audit-events?reviewState=bogus", adminToken, "", "", nil); response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("bogus review filter status = %d, want 422", response.StatusCode)
	}
}
