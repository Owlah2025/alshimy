//go:build integration

package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Owlah2025/gradex/backend/internal/admin"
	"github.com/Owlah2025/gradex/backend/internal/identity"
)

// D-119 item 7: an Instructor adds a missing university or subject and uses it
// immediately; duplicates are refused with the existing entry attached; every
// creation is audited as INSTRUCTOR and flagged for the Admin afterwards.
func TestV3InstructorAcademicSelfService(t *testing.T) {
	e := setupT4B(t)
	ctx := e.ctx
	decode := func(raw []byte) map[string]any {
		t.Helper()
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decoding %s: %v", raw, err)
		}
		return out
	}
	create := func(token string, body map[string]any) (int, map[string]any) {
		status, raw := e.env.call(t, http.MethodPost, "/api/v1/authoring/academic/institutions", token, body)
		return status, decode(raw)
	}

	status, inst := create(e.env.instructorToken, map[string]any{
		"name_ar": "كلية الكويت للتقنية", "name_en": "Kuwait College of Technology", "max_academic_level": 4,
	})
	if status != http.StatusCreated || inst["slug"] != "kuwait-college-of-technology" || inst["country_code"] != "KW" {
		t.Fatalf("institution create = %d %v", status, inst)
	}
	institutionID := inst["id"].(string)

	// The same name again, differently cased and spaced, is refused with the existing one.
	status, dup := create(e.env.instructorBToken, map[string]any{
		"name_ar": "كلية  الكويت للتقنية", "name_en": "  kuwait college of TECHNOLOGY ", "max_academic_level": 4,
	})
	existing, _ := dup["existing_institution"].(map[string]any)
	if status != http.StatusConflict || dup["code"] != "INSTITUTION_ALREADY_EXISTS" || existing["id"] != institutionID {
		t.Fatalf("duplicate institution = %d %v", status, dup)
	}

	// A different name whose slug collides gets a suffixed slug.
	status, sibling := create(e.env.instructorToken, map[string]any{
		"name_ar": "كلية الكويت للتقنية - الفرع", "name_en": "Kuwait College of Technology!", "max_academic_level": 4,
	})
	if status != http.StatusCreated || sibling["slug"] != "kuwait-college-of-technology-2" {
		t.Fatalf("slug-colliding institution = %d %v", status, sibling)
	}

	// The level bound is never assumed (D-091), and only Instructors create.
	if status, _ := create(e.env.instructorToken, map[string]any{"name_ar": "جامعة", "name_en": "Some University"}); status != http.StatusUnprocessableEntity {
		t.Fatalf("missing max_academic_level status = %d, want 422", status)
	}
	if status, _ := create(e.env.studentToken, map[string]any{"name_ar": "جامعة", "name_en": "Student University", "max_academic_level": 4}); status != http.StatusForbidden {
		t.Fatalf("student institution create status = %d, want 403", status)
	}

	subjectPath := "/api/v1/authoring/academic/institutions/" + institutionID + "/subjects"
	status, raw := e.env.call(t, http.MethodPost, subjectPath, e.env.instructorToken, map[string]any{
		"title_ar": "شبكات الحاسوب", "title_en": "Computer Networks", "official_code": "CN-210",
	})
	subject := decode(raw)
	if status != http.StatusCreated || subject["institution_id"] != institutionID {
		t.Fatalf("subject create = %d %s", status, raw)
	}
	status, raw = e.env.call(t, http.MethodPost, subjectPath, e.env.instructorBToken, map[string]any{
		"title_ar": "شبكات", "title_en": "Networks", "official_code": "CN-210",
	})
	dupSubject := decode(raw)
	existingSubject, _ := dupSubject["existing_subject"].(map[string]any)
	if status != http.StatusConflict || existingSubject["id"] != subject["id"] {
		t.Fatalf("duplicate subject code = %d %s", status, raw)
	}
	for _, path := range []string{
		"/api/v1/authoring/academic/institutions/not-a-uuid/subjects",
		"/api/v1/authoring/academic/institutions/00000000-0000-0000-0000-0000000000ab/subjects",
	} {
		if status, raw := e.env.call(t, http.MethodPost, path, e.env.instructorToken, map[string]any{"title_ar": "م", "title_en": "Orphan"}); status != http.StatusNotFound {
			t.Fatalf("subject under %s status = %d, want 404; body %s", path, status, raw)
		}
	}

	// A retired institution takes no new subjects.
	if status, raw := e.env.call(t, http.MethodPost, "/api/v1/admin/academic/institutions/"+e.otherInstitution+"/retire", e.env.adminToken, nil); status != http.StatusOK {
		t.Fatalf("retiring other institution = %d %s", status, raw)
	}
	if status, _ := e.env.call(t, http.MethodPost, "/api/v1/authoring/academic/institutions/"+e.otherInstitution+"/subjects", e.env.instructorToken, map[string]any{"title_ar": "م", "title_en": "Late"}); status != http.StatusConflict {
		t.Fatalf("subject on retired institution status = %d, want 409", status)
	}

	// The new university is immediately selectable by Instructors.
	status, raw = e.env.call(t, http.MethodGet, "/api/v1/authoring/academic/institutions", e.env.instructorToken, nil)
	if status != http.StatusOK || !containsT4D(string(raw), institutionID) {
		t.Fatalf("instructor institution list = %d, missing the new one: %s", status, raw)
	}

	// Audited as INSTRUCTOR with the acting account, a distinct reason, and
	// the created names, and nothing else was audited for the refused calls.
	type auditRow struct{ action, actor, reason, nameEn string }
	rows, err := e.env.pool.Query(ctx, `SELECT action, actor_account_id::text, reason,
		COALESCE(metadata->>'name_en', metadata->>'title_en', '')
		FROM audit_events
		WHERE action IN ('ACADEMIC_INSTITUTION_CREATED', 'ACADEMIC_SUBJECT_CREATED') AND actor_role = 'INSTRUCTOR'
		ORDER BY occurred_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	var audits []auditRow
	for rows.Next() {
		var row auditRow
		if err := rows.Scan(&row.action, &row.actor, &row.reason, &row.nameEn); err != nil {
			t.Fatal(err)
		}
		audits = append(audits, row)
	}
	rows.Close()
	want := []auditRow{
		{"ACADEMIC_INSTITUTION_CREATED", "20000000-0000-0000-0000-000000000002", "Academic Institution created by an Instructor", "Kuwait College of Technology"},
		{"ACADEMIC_INSTITUTION_CREATED", "20000000-0000-0000-0000-000000000002", "Academic Institution created by an Instructor", "Kuwait College of Technology!"},
		{"ACADEMIC_SUBJECT_CREATED", "20000000-0000-0000-0000-000000000002", "", "Computer Networks"},
	}
	if len(audits) != len(want) {
		t.Fatalf("instructor academic audit events = %+v, want %d", audits, len(want))
	}
	for i := range want {
		if audits[i].action != want[i].action || audits[i].actor != want[i].actor || audits[i].nameEn != want[i].nameEn ||
			(want[i].reason != "" && audits[i].reason != want[i].reason) || audits[i].reason == "" {
			t.Fatalf("audit %d = %+v, want %+v", i, audits[i], want[i])
		}
	}

	// The Activity Center lists each of them as needing attention.
	activity, err := admin.NewRepository(e.env.pool)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := activity.ListAuditEvents(ctx, admin.AuditEventRequest{
		Principal: identity.Principal{AccountID: "20000000-0000-0000-0000-000000000001", Role: identity.RoleAdmin,
			Status: identity.StatusActive, CredentialState: identity.CredentialActive},
		ReviewState: "NEEDS_ATTENTION", Page: 1, Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	flagged := map[string]bool{}
	for _, event := range listed.Events {
		flagged[event.TargetID] = true
	}
	for _, id := range []string{institutionID, subject["id"].(string)} {
		if !flagged[id] {
			t.Fatalf("activity needing attention is missing %s: %+v", id, listed.Events)
		}
	}
}

// Only an ACTIVE Instructor creates, through the session-protected mutation
// group. An Admin holds the same capability and is refused by the account
// check; a suspended Instructor is refused; no session or a bad CSRF token is
// refused before the handler runs. None of the refusals writes anything.
func TestV3InstructorAcademicSelfServiceRefusals(t *testing.T) {
	e := setupT4B(t)
	ctx := e.ctx
	body := map[string]any{"name_ar": "جامعة الرفض", "name_en": "Refusal University", "max_academic_level": 4}
	const path = "/api/v1/authoring/academic/institutions"

	if status, raw := e.env.call(t, http.MethodPost, path, e.env.adminToken, body); status != http.StatusForbidden {
		t.Fatalf("admin institution create = %d %s, want 403", status, raw)
	}
	subjectPath := path + "/" + e.institutionID + "/subjects"
	if status, raw := e.env.call(t, http.MethodPost, subjectPath, e.env.adminToken, map[string]any{"title_ar": "م", "title_en": "Admin Subject"}); status != http.StatusForbidden {
		t.Fatalf("admin subject create = %d %s, want 403", status, raw)
	}

	payload, _ := json.Marshal(body)
	for name, request := range map[string]struct{ token, csrf string }{
		"anonymous": {"", ""},
		"bad CSRF":  {e.env.instructorToken, "not-the-session-token"},
	} {
		resp := doPricingRequest(t, e.env.server.Client(), http.MethodPost, e.env.server.URL+path,
			request.token, "https://gradex.example", request.csrf, payload)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s institution create = %d, want 401/403", name, resp.StatusCode)
		}
	}

	if _, err := e.env.pool.Exec(ctx, `UPDATE accounts SET status = 'SUSPENDED' WHERE id = '20000000-0000-0000-0000-000000000004'`); err != nil {
		t.Fatal(err)
	}
	if status, raw := e.env.call(t, http.MethodPost, path, e.env.instructorBToken, body); status != http.StatusForbidden {
		t.Fatalf("suspended instructor institution create = %d %s, want 403", status, raw)
	}

	var institutions, audits int
	if err := e.env.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM institutions WHERE name_en = 'Refusal University'),
		(SELECT count(*) FROM audit_events WHERE actor_role = 'INSTRUCTOR'
		   AND action IN ('ACADEMIC_INSTITUTION_CREATED', 'ACADEMIC_SUBJECT_CREATED'))`).Scan(&institutions, &audits); err != nil {
		t.Fatal(err)
	}
	if institutions != 0 || audits != 0 {
		t.Fatalf("refused calls wrote %d institutions and %d audit events", institutions, audits)
	}
}
