//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// admin signs in somebody of the list of admins.
func (s *studentSite) admin(email string) *browser {
	s.Helper()
	insertHTTPAdmin(s.T, s.pool, email)
	var id string
	if err := s.pool.QueryRow(context.Background(), `SELECT id::text FROM accounts WHERE email = $1`, email).Scan(&id); err != nil {
		s.Fatal(err)
	}
	return s.signIn(id, email)
}

// change asks with the version that the page was loaded with.
func (b *browser) change(method, path, body string, version int) *httptest.ResponseRecorder {
	request := sessionRequest(method, "/api/v1"+path, b.cookie, b.csrf)
	if body != "" {
		request = httptest.NewRequest(method, request.URL.String(), strings.NewReader(body))
		request.Header = sessionRequest(method, "/api/v1"+path, b.cookie, b.csrf).Header
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("If-Match", strconv.Quote(strconv.Itoa(version)))
	return serveSessionRequest(b.site.router, request)
}

type adminStudent struct {
	ID         string `json:"id"`
	Version    int    `json:"version"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	State      string `json:"state"`
	Attempts   int    `json:"attempts"`
	NameLocked *bool  `json:"name_locked"`
	Telegram   *bool  `json:"telegram"`
	Exams      []struct {
		Series   struct{ Title string }
		Attempts []struct{ ID, State string }
	} `json:"exams"`
}

func (s *studentSite) readStudent(rec *httptest.ResponseRecorder, status int) (student adminStudent) {
	s.Helper()
	if rec.Code != status {
		s.Fatalf("answered %d, want %d: %s", rec.Code, status, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &student); err != nil {
		s.Fatal(err)
	}
	return student
}

// FR-043, FR-046: found by a name in every spelling and by an address, and what
// was looked for stands in no log.
func TestStudentsAreFound(t *testing.T) {
	site := newStudentSite(t)
	site.student("sara.ahmed@example.com", "سارة أحمد إبراهيم")
	site.student("mona_100@example.com", "مُنى عبد الله علي")
	site.student("stopped@example.com", "سارة محمود علي")
	site.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE email = 'stopped@example.com'`)
	site.exec(`INSERT INTO accounts (id, normalized_email, email, role, status, display_name)
		SELECT id, 'deleted-' || id || '@account.invalid', 'deleted-' || id || '@account.invalid', 'STUDENT', 'DELETED', 'حساب محذوف' FROM (SELECT gen_random_uuid() AS id) one`)
	admin := site.admin("admin@example.com")
	site.exec(`UPDATE accounts SET created_at = now() - CASE email WHEN 'sara.ahmed@example.com' THEN interval '3 days' WHEN 'mona_100@example.com' THEN interval '2 days' ELSE interval '1 day' END`)

	search := func(q, state string, page int) (found []string, total int) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"q": q, "state": map[bool]any{true: nil, false: state}[state == ""], "page": page})
		rec := admin.ask(http.MethodPost, "/admin/students/search", string(body))
		var list struct {
			Data  []adminStudent
			Total int
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &list); rec.Code != http.StatusOK || err != nil || list.Data == nil {
			t.Fatalf("a search for %q = %d %s", q, rec.Code, rec.Body)
		}
		for _, student := range list.Data {
			found = append(found, strings.Split(student.Email, "@")[0])
		}
		return found, list.Total
	}
	for _, c := range []struct {
		q, state string
		want     []string
	}{
		{"", "", []string{"stopped", "mona_100", "sara.ahmed"}},
		{"", "suspended", []string{"stopped"}},
		{"", "active", []string{"mona_100", "sara.ahmed"}},
		{"ساره", "", []string{"stopped", "sara.ahmed"}},
		{"سَارَة  احمد", "", []string{"sara.ahmed"}},
		{"ابراهيم ساره", "", []string{"sara.ahmed"}},
		{"منى", "", []string{"mona_100"}},
		{"مني عبد", "", []string{"mona_100"}},
		{"SARA.AHMED@Example", "", []string{"sara.ahmed"}},
		{" mona_100@example.com ", "", []string{"mona_100"}},
		{"_", "", []string{"mona_100"}},
		{"%", "", nil},
		{"admin", "", nil},
		{"مشرف", "", nil},
		{"deleted", "", nil},
		{"محذوف", "", nil},
		{"ساره منى", "", nil},
		{"\u064b", "", nil},
		{"\x00", "", []string{"stopped", "mona_100", "sara.ahmed"}},
		{"'; DROP TABLE accounts; --", "", nil},
		{strings.Repeat("س", 5000), "", nil},
	} {
		if got, total := search(c.q, c.state, 1); !slices.Equal(got, c.want) || total != len(c.want) {
			t.Errorf("%.40q %q found %q (%d), want %q", c.q, c.state, got, total, c.want)
		}
	}
	if got, total := search("", "", 2); got != nil || total != 3 {
		t.Errorf("the second page = %q, %d", got, total)
	}
	if rec := admin.ask(http.MethodPost, "/admin/students/search", `{"q":"","state":"deleted","page":1}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("an unknown state = %d %s", rec.Code, rec.Body)
	}
	logs := site.logs.String()
	if !strings.Contains(logs, "http_request") {
		t.Fatal("the log of the requests is not looked at")
	}
	for _, mark := range []string{"سار", "sara", "SARA", "mona", "example.com", "منى", "DROP"} {
		if strings.Contains(logs, mark) {
			t.Errorf("the log has %q", mark)
		}
	}
}

// FR-043, FR-045: one student, with a name that an admin corrects also when it is
// locked, and that nobody writes over.
func TestAnAdminLooksAfterAStudent(t *testing.T) {
	site := newStudentSite(t)
	const name, corrected = "سارة أحمد إبراهيم", "سارة أحمد محمود"
	site.markedExam("exam", "final", 2, false)
	student := site.student("sara@example.com", name)
	admin := site.admin("second.admin@example.com")
	attempt := student.begin("exam")
	site.exec(`UPDATE accounts SET name_locked_at = now() WHERE id = $1::uuid`, student.account)

	path := "/admin/students/" + student.account
	got := site.readStudent(admin.ask(http.MethodGet, path, ""), http.StatusOK)
	if got.Name != name || got.Email != "sara@example.com" || got.State != "active" || got.Attempts != 1 || got.NameLocked == nil || !*got.NameLocked || got.Telegram == nil || *got.Telegram ||
		len(got.Exams) != 1 || got.Exams[0].Series.Title != "سلسلة تجريبية" || len(got.Exams[0].Attempts) != 1 || got.Exams[0].Attempts[0].ID != attempt || got.Exams[0].Attempts[0].State != "running" {
		t.Fatalf("the student = %+v", got)
	}

	for _, typed := range []string{"سارة أحمد", "Sara Ahmed Mahmoud", ""} {
		if rec := admin.change(http.MethodPatch, path, `{"name":"`+typed+`"}`, got.Version); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "#/name") {
			t.Errorf("the name %q = %d %s", typed, rec.Code, rec.Body)
		}
	}
	renamed := site.readStudent(admin.change(http.MethodPatch, path, `{"name":" سارة  أحمد محمود"}`, got.Version), http.StatusOK)
	if renamed.Name != corrected || renamed.Version != got.Version+1 || len(renamed.Exams) != 1 {
		t.Fatalf("after the correction = %+v", renamed)
	}
	if rec := admin.change(http.MethodPatch, path, `{"name":"منى أحمد محمود"}`, got.Version); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "EDIT_CONFLICT") {
		t.Errorf("an old page = %d %s", rec.Code, rec.Body)
	}
	if same := site.readStudent(admin.change(http.MethodPatch, path, `{"name":"`+corrected+`"}`, renamed.Version), http.StatusOK); same.Version != renamed.Version {
		t.Errorf("the same name again = %+v", same)
	}
	if mine := student.said(http.StatusOK, http.MethodGet, "/me", ""); mine["name"] != corrected {
		t.Errorf("the student sees %v", mine)
	}

	var entries, events string
	if err := site.pool.QueryRow(context.Background(), `SELECT
		(SELECT string_agg(row_to_json(e)::text, ' ') FROM audit_events e WHERE module = 'STUDENTS'),
		(SELECT string_agg(row_to_json(e)::text, ' ') FROM identity_security_events e WHERE event_type = 'STUDENT_NAME_CHANGED')`).Scan(&entries, &events); err != nil {
		t.Fatal(err)
	}
	if strings.Count(entries, "STUDENT_RENAMED") != 1 || !strings.Contains(entries, admin.account) || !strings.Contains(entries, student.account) || strings.Count(events, `"by": "admin"`)+strings.Count(events, `"by":"admin"`) != 1 {
		t.Errorf("written down: %s, %s", entries, events)
	}
	for _, mark := range []string{"سارة", "sara", "منى"} {
		if strings.Contains(entries+events+site.logs.String(), mark) {
			t.Errorf("%q was written down: %s %s", mark, entries, events)
		}
	}

	// An admin is no student, nobody is nobody, and an admin is not a student's.
	for _, id := range []string{admin.account, uuid.NewString(), "someone"} {
		other := "/admin/students/" + id
		for _, rec := range []*httptest.ResponseRecorder{
			admin.ask(http.MethodGet, other, ""),
			admin.change(http.MethodPatch, other, `{"name":"`+corrected+`"}`, 1),
			admin.change(http.MethodPost, other+"/suspension", `{"reason":"abuse"}`, 1),
			admin.change(http.MethodDelete, other+"/suspension", "", 1),
		} {
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s = %d %s", id, rec.Code, rec.Body)
			}
		}
	}
	if rec := student.ask(http.MethodGet, path, ""); rec.Code != http.StatusForbidden {
		t.Errorf("a student in the panel = %d", rec.Code)
	}
}

// FR-045: a stopped account is out at once on every device, and signing in says no
// more than for a wrong password. Both ways ask for a password typed just now.
func TestStoppingAndOpeningAnAccount(t *testing.T) {
	site := newStudentSite(t)
	const email = "sara@example.com"
	student := site.student(email, "سارة أحمد إبراهيم")
	second := site.signIn(student.account, email)
	admin := site.admin("admin@example.com")
	path := "/admin/students/" + student.account
	stop := path + "/suspension"
	now := site.readStudent(admin.ask(http.MethodGet, path, ""), http.StatusOK)

	for _, reason := range []string{`""`, `"كلام عن حد"`, `"ABUSE"`} {
		if rec := admin.change(http.MethodPost, stop, `{"reason":`+reason+`}`, now.Version); rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "كلام") {
			t.Errorf("the reason %s = %d %s", reason, rec.Code, rec.Body)
		}
	}
	old := func() {
		site.exec(`UPDATE sessions SET authenticated_at = now() - interval '11 minutes', reauthenticated_at = NULL WHERE account_id = $1::uuid`, admin.account)
	}
	confirm := func() {
		t.Helper()
		if rec := admin.ask(http.MethodPost, "/session-confirmations", `{"password":"`+httpSessionPassword+`"}`); rec.Code != http.StatusNoContent {
			t.Fatalf("confirming = %d %s", rec.Code, rec.Body)
		}
	}
	old()
	if rec := admin.change(http.MethodPost, stop, `{"reason":"abuse"}`, now.Version); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "RECENT_AUTHENTICATION_REQUIRED") {
		t.Fatalf("with an old session = %d %s", rec.Code, rec.Body)
	}
	if rec := student.ask(http.MethodGet, "/me", ""); rec.Code != http.StatusOK {
		t.Fatalf("the refused stop did something: %d", rec.Code)
	}
	confirm()
	if rec := admin.change(http.MethodPost, stop, `{"reason":"abuse"}`, now.Version+1); rec.Code != http.StatusConflict {
		t.Errorf("another version = %d %s", rec.Code, rec.Body)
	}
	stopped := site.readStudent(admin.change(http.MethodPost, stop, `{"reason":"abuse"}`, now.Version), http.StatusOK)
	if stopped.State != "suspended" || stopped.Version <= now.Version {
		t.Fatalf("stopped = %+v", stopped)
	}
	for _, device := range []*browser{student, second} {
		if rec := device.ask(http.MethodGet, "/me", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("an open device after the stop = %d", rec.Code)
		}
	}
	refused, wrong := postSessionLogin(t, site.router, email, httpSessionPassword), postSessionLogin(t, site.router, "nobody@example.com", httpSessionPassword)
	var one, other map[string]any
	if json.Unmarshal(refused.body, &one) != nil || json.Unmarshal(wrong.body, &other) != nil || refused.status != wrong.status || refused.status != http.StatusUnauthorized || one["code"] != other["code"] || one["detail"] != other["detail"] {
		t.Errorf("signing in = %d %s, nobody = %d %s", refused.status, refused.body, wrong.status, wrong.body)
	}

	if again := site.readStudent(admin.change(http.MethodPost, stop, `{"reason":"other"}`, stopped.Version), http.StatusOK); again.Version != stopped.Version {
		t.Errorf("stopped twice = %+v", again)
	}
	old()
	if rec := admin.change(http.MethodDelete, stop, "", stopped.Version); rec.Code != http.StatusForbidden {
		t.Errorf("opening with an old session = %d %s", rec.Code, rec.Body)
	}
	confirm()
	opened := site.readStudent(admin.change(http.MethodDelete, stop, "", stopped.Version), http.StatusOK)
	if opened.State != "active" {
		t.Fatalf("opened = %+v", opened)
	}
	if rec := student.ask(http.MethodGet, "/me", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("an old session came back: %d", rec.Code)
	}
	site.signIn(student.account, email).said(http.StatusOK, http.MethodGet, "/me", "")

	var entries []string
	if err := site.pool.QueryRow(context.Background(), `SELECT array_agg(action || ' ' || metadata::text ORDER BY occurred_at) FROM audit_events WHERE module = 'STUDENTS'`).Scan(&entries); err != nil {
		t.Fatal(err)
	}
	if want := []string{`STUDENT_SUSPENDED {"reason": "abuse"}`, `STUDENT_REINSTATED {}`}; !slices.Equal(entries, want) {
		t.Errorf("the audit log has %q", entries)
	}
}
