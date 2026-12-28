//go:build integration

package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// everywhere is how often a mark stands in each table that has it. A new table is
// looked through without a change here.
func (s *studentSite) everywhere(mark string) map[string]int {
	s.Helper()
	ctx := context.Background()
	rows, err := s.pool.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`)
	if err != nil {
		s.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			s.Fatal(err)
		}
		tables = append(tables, table)
	}
	rows.Close()
	if len(tables) < 40 {
		s.Fatalf("only %d tables are looked through", len(tables))
	}
	found := map[string]int{}
	for _, table := range tables {
		var count int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM "`+table+`" one WHERE strpos(row_to_json(one)::text, $1) > 0`, mark).Scan(&count); err != nil {
			s.Fatalf("looking through %s: %v", table, err)
		}
		if count > 0 {
			found[table] = count
		}
	}
	return found
}

const (
	markedStudent = "سارة مميزة محمود"
	markedMail    = "marked.student@example.com"
	markedChat    = "7788990011"
	markedEssay   = "إجابة تجريبية مميزة"
)

// fullStudent has everything that an account can have: a chat, a waiting link, a
// place in a lesson, a locked name, an attempt with an essay and a running one.
func (s *studentSite) fullStudent() (student *browser, running string) {
	s.Helper()
	s.markedExam("deleted-1", "final", 2, true)
	s.markedExam("deleted-2", "final", 2, false)
	student = s.student(markedMail, markedStudent)
	first := student.begin("deleted-1")
	s.exec(`UPDATE exam_attempts SET status = 'pending_grading', submitted_at = now(), submitted_by = 'student', auto_points = 0 WHERE id = $1::uuid`, first)
	s.exec(`INSERT INTO attempt_answers (attempt_id, question_id, essay) SELECT $1::uuid, gen_random_uuid(), $2`, first, markedEssay)
	running = student.begin("deleted-2")
	s.exec(`WITH lesson AS (
			INSERT INTO items (series_id, number, title, recorded_at, duration_sec, video_source, youtube_video_id, state, published_at)
			SELECT id, 1, 'درس 1', '2026-01-01', 60, 'youtube', 'abcdefghijk', 'published', now() FROM series LIMIT 1 RETURNING id)
		INSERT INTO listening_progress (account_id, item_id, heard, heard_at) SELECT $1::uuid, id, true, now() FROM lesson`, student.account)
	s.exec(`UPDATE accounts SET telegram_chat_id = $2::bigint, telegram_linked_at = now(), telegram_link_hash = sha256('x'), telegram_link_expires_at = now() + interval '5 minutes', name_locked_at = now()
		WHERE id = $1::uuid`, student.account, markedChat)
	return student, running
}

func (s *studentSite) wantEmpty(account string) {
	s.Helper()
	for _, mark := range []string{markedStudent, markedMail, markedChat, markedEssay} {
		if found := s.everywhere(mark); len(found) != 0 {
			s.Errorf("after deleting %q stands in %v", mark, found)
		}
		if strings.Contains(s.logs.String(), mark) {
			s.Errorf("%q is in the log", mark)
		}
	}
	// Only the empty row and the logs that only grow know the id.
	for table := range s.everywhere(account) {
		if !slices.Contains([]string{"accounts", "audit_events", "identity_security_events"}, table) {
			s.Errorf("%s still has the account", table)
		}
	}
	var state, name string
	if err := s.pool.QueryRow(context.Background(), `SELECT status::text, display_name FROM accounts WHERE id = $1::uuid`, account).Scan(&state, &name); err != nil || state != "DELETED" || name != identity.DeletedName {
		s.Errorf("the account = %s, %s, %v", state, name, err)
	}
}

func (s *studentSite) oldSessions(account string) {
	s.Helper()
	s.exec(`UPDATE sessions SET authenticated_at = now() - interval '11 minutes', reauthenticated_at = NULL WHERE account_id = $1::uuid`, account)
}

// US11, FR-012, FR-047, SC-010: a student leaves in the middle of an exam. All that
// says who it was is gone at once, on every device, and the address begins anew.
func TestAStudentDeletesTheAccount(t *testing.T) {
	site := newStudentSite(t)
	student, running := site.fullStudent()
	second := site.signIn(student.account, markedMail)
	for _, mark := range []string{markedStudent, markedMail, markedChat, markedEssay} {
		if len(site.everywhere(mark)) == 0 {
			t.Fatalf("%q stands nowhere, so this test would prove nothing", mark)
		}
	}
	before := site.everywhere(student.account)

	site.oldSessions(student.account)
	if rec := student.ask(http.MethodDelete, "/me", ""); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "RECENT_AUTHENTICATION_REQUIRED") {
		t.Fatalf("without the password = %d %s", rec.Code, rec.Body)
	}
	if rec := student.ask(http.MethodPost, "/session-confirmations", `{"password":"another-password-1"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("a wrong password = %d %s", rec.Code, rec.Body)
	}
	if rec := student.ask(http.MethodDelete, "/me", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("after a wrong password = %d %s", rec.Code, rec.Body)
	}
	if after := site.everywhere(student.account); after["exam_attempts"] != before["exam_attempts"] || after["listening_progress"] != before["listening_progress"] {
		t.Fatalf("the refused deleting did something: %v, before %v", after, before)
	}
	if rec := student.ask(http.MethodPost, "/session-confirmations", `{"password":"`+httpSessionPassword+`"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("the password = %d %s", rec.Code, rec.Body)
	}
	// The other device did not type it.
	if rec := second.ask(http.MethodDelete, "/me", ""); rec.Code != http.StatusForbidden {
		t.Errorf("another device = %d %s", rec.Code, rec.Body)
	}
	rec := student.ask(http.MethodDelete, "/me", "")
	if rec.Code != http.StatusNoContent || !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Fatalf("deleting = %d %q %s", rec.Code, rec.Header().Get("Set-Cookie"), rec.Body)
	}
	site.wantEmpty(student.account)

	for _, device := range []*browser{student, second} {
		for _, path := range []string{"/me", "/me/attempts/" + running} {
			if rec := device.ask(http.MethodGet, path, ""); rec.Code != http.StatusUnauthorized {
				t.Errorf("an open device at %s = %d", path, rec.Code)
			}
		}
		if rec := device.ask(http.MethodDelete, "/me", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("deleting twice = %d", rec.Code)
		}
	}
	if login := postSessionLogin(t, site.router, markedMail, httpSessionPassword); login.status != http.StatusUnauthorized {
		t.Errorf("signing in = %d", login.status)
	}

	// The address makes a new account, with nothing of the old one.
	again := site.student(markedMail, "منى سعيد إبراهيم")
	if again.account == student.account {
		t.Fatal("the new account is the old one")
	}
	if got := again.said(http.StatusOK, http.MethodGet, "/me", ""); got["name"] != "منى سعيد إبراهيم" || got["name_locked"] != false {
		t.Errorf("the new account = %v", got)
	}
	for _, path := range []string{"/me/exams", "/me/series", "/me/listening"} {
		if rec := again.ask(http.MethodGet, path, ""); rec.Body.String() != `{"data":[]}` {
			t.Errorf("the new account has at %s: %s", path, rec.Body)
		}
	}
	if rec := again.ask(http.MethodGet, "/me/attempts/"+running, ""); rec.Code != http.StatusNotFound {
		t.Errorf("the attempt of the old account = %d", rec.Code)
	}
	var events []string
	if err := site.pool.QueryRow(context.Background(), `SELECT array_agg(event_type || ' ' || evidence::text) FROM identity_security_events WHERE account_id = $1::uuid AND event_type = 'ACCOUNT_DELETED'`, student.account).Scan(&events); err != nil ||
		!slices.Equal(events, []string{`ACCOUNT_DELETED {"by": "student"}`}) {
		t.Errorf("written down: %q, %v", events, err)
	}
}

// An admin does it for a student who asks for it, also for a stopped one, and never
// to an admin or to the version of an old page.
func TestAnAdminDeletesAnAccount(t *testing.T) {
	site := newStudentSite(t)
	student, _ := site.fullStudent()
	admin := site.admin("second.admin@example.com")
	path := "/admin/students/" + student.account
	now := site.readStudent(admin.ask(http.MethodGet, path, ""), http.StatusOK)
	now = site.readStudent(admin.change(http.MethodPost, path+"/suspension", `{"reason":"request"}`, now.Version), http.StatusOK)

	site.oldSessions(admin.account)
	if rec := admin.change(http.MethodDelete, path, "", now.Version); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "RECENT_AUTHENTICATION_REQUIRED") {
		t.Fatalf("with an old session = %d %s", rec.Code, rec.Body)
	}
	if rec := admin.ask(http.MethodPost, "/session-confirmations", `{"password":"`+httpSessionPassword+`"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("the password = %d %s", rec.Code, rec.Body)
	}
	for id, want := range map[string]int{admin.account: http.StatusNotFound, uuid.NewString(): http.StatusNotFound, "someone": http.StatusNotFound} {
		if rec := admin.change(http.MethodDelete, "/admin/students/"+id, "", 1); rec.Code != want {
			t.Errorf("deleting %s = %d %s", id, rec.Code, rec.Body)
		}
	}
	if rec := admin.ask(http.MethodDelete, "/me", ""); rec.Code != http.StatusForbidden {
		t.Errorf("an admin at the student's own route = %d %s", rec.Code, rec.Body)
	}
	if rec := admin.change(http.MethodDelete, path, "", now.Version-1); rec.Code != http.StatusConflict {
		t.Errorf("an old page = %d %s", rec.Code, rec.Body)
	}
	if rec := admin.change(http.MethodDelete, path, "", now.Version); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting = %d %s", rec.Code, rec.Body)
	}
	site.wantEmpty(student.account)
	if rec := admin.change(http.MethodDelete, path, "", now.Version+1); rec.Code != http.StatusNotFound {
		t.Errorf("deleting twice = %d %s", rec.Code, rec.Body)
	}
	if rec := admin.change(http.MethodDelete, path+"/suspension", "", now.Version+1); rec.Code != http.StatusNotFound {
		t.Errorf("opening a deleted account = %d %s", rec.Code, rec.Body)
	}
	if rec := admin.ask(http.MethodGet, "/me", ""); rec.Code != http.StatusForbidden {
		t.Errorf("the admin afterwards = %d", rec.Code)
	}
	var entries []string
	if err := site.pool.QueryRow(context.Background(), `SELECT array_agg(action || ' ' || target_id || ' ' || metadata::text ORDER BY occurred_at) FROM audit_events WHERE module = 'STUDENTS' AND action = 'STUDENT_DELETED'`).Scan(&entries); err != nil ||
		!slices.Equal(entries, []string{"STUDENT_DELETED " + student.account + " {}"}) {
		t.Errorf("the audit log has %q, %v", entries, err)
	}
}

// Deleting waits for whoever holds the attempt in this moment, and afterwards
// nothing of it comes back.
func TestDeletingWhileAnAnswerIsStored(t *testing.T) {
	site := newStudentSite(t)
	student, running := site.fullStudent()
	opened := student.said(http.StatusOK, http.MethodPost, "/me/attempts/"+running+"/holder", `{"after":null,"as":null}`)
	holder, question := opened["holder"].(string), opened["questions"].([]any)[0].(map[string]any)["id"].(string)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	held, err := site.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Rollback(context.Background())
	if _, err := held.Exec(ctx, `SELECT 1 FROM exam_attempts WHERE id = $1::uuid FOR UPDATE`, running); err != nil {
		t.Fatal(err)
	}
	deleted, stored := make(chan int, 1), make(chan int, 1)
	go func() { deleted <- student.ask(http.MethodDelete, "/me", "").Code }()
	go func() {
		stored <- student.ask(http.MethodPut, "/me/attempts/"+running+"/answers",
			`{"holder":"`+holder+`","seq":2,"answers":[{"question":"`+question+`","choice":"true","essay":null}]}`).Code
	}()
	select {
	case code := <-deleted:
		t.Fatalf("the account was deleted under a held attempt: %d", code)
	case <-time.After(300 * time.Millisecond):
	}
	if err := held.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if code := <-deleted; code != http.StatusNoContent {
		t.Errorf("deleting = %d", code)
	}
	if code := <-stored; code >= http.StatusInternalServerError {
		t.Errorf("storing beside it = %d", code)
	}
	site.wantEmpty(student.account)
}
