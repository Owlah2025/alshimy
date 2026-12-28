//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// The marks of an exam. Whoever finds one where it may not be has found a leak.
const (
	markOfQuestion    = "سؤال تجريبي"
	markOfExplanation = "شرح تجريبي"
	markOfNotes       = "[نقاط الإجابة النموذجية]"
)

func questionID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// markedExam publishes an exam with a question of each kind for a finished series.
func (s *studentSite) markedExam(slug, reveal string, attempts int, essay bool) exams.Exam {
	s.Helper()
	ctx := context.Background()
	var admin, series string
	if err := s.pool.QueryRow(ctx, `INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('admin@example.com', 'admin@example.com', 'ADMIN', 'ACTIVE', 'مشرف', now())
		ON CONFLICT (normalized_email) DO UPDATE SET role = EXCLUDED.role RETURNING id::text`).Scan(&admin); err != nil {
		s.Fatal(err)
	}
	s.exec(`INSERT INTO categories (name, slug) VALUES ('فقه', 'فقه') ON CONFLICT DO NOTHING`)
	if err := s.pool.QueryRow(ctx, `INSERT INTO series (title, slug, category_id, status, state, published_at)
		SELECT 'سلسلة تجريبية', $1, id, 'completed', 'published', now() FROM categories WHERE slug = 'فقه' RETURNING id::text`, slug).Scan(&series); err != nil {
		s.Fatal(err)
	}
	actor := content.Actor{AccountID: admin}
	exam, err := s.exams.Create(ctx, actor, series)
	must := func() {
		s.Helper()
		if err != nil {
			s.Fatal(err)
		}
	}
	must()
	exam, err = s.exams.ChangeSettings(ctx, actor, exam.ID, exam.Version, exams.SettingsInput{
		DurationMin: content.Some(20), MaxAttempts: content.Some(attempts), Reveal: content.Some(reveal),
	})
	must()
	text := func(words string) *string { return &words }
	questions := []exams.Question{
		{ID: questionID(1), Kind: exams.KindChoice, Text: markOfQuestion + " 1", Right: text(questionID(12)), Explanation: text(markOfExplanation),
			Options: []exams.Option{{ID: questionID(11), Text: "اختيار 1"}, {ID: questionID(12), Text: "اختيار 2"}}},
		{ID: questionID(2), Kind: exams.KindTrueFalse, Text: markOfQuestion + " 2", Right: text("true"), Explanation: text(markOfExplanation)},
	}
	if essay {
		points, longest := 5, 1500
		questions = append(questions, exams.Question{ID: questionID(3), Kind: exams.KindEssay, Text: markOfQuestion + " 3", Points: &points, MaxLength: &longest, Notes: text(markOfNotes)})
	}
	for _, question := range questions {
		exam, err = s.exams.PutQuestion(ctx, actor, exam.ID, exam.Version, question)
		must()
	}
	exam, err = s.exams.Publish(ctx, actor, exam.ID, exam.Version, "")
	must()
	return exam
}

// said is an answer that has to be there, read into names.
func (b *browser) said(status int, method, path, body string) map[string]any {
	b.site.Helper()
	rec := b.ask(method, path, body)
	if rec.Code != status {
		b.site.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, status, rec.Body.String())
	}
	var answer map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		b.site.Fatalf("%s %s: %v", method, path, err)
	}
	return answer
}

func (b *browser) begin(slug string) string {
	b.site.Helper()
	return b.said(http.StatusCreated, http.MethodPost, "/me/attempts", `{"series":"`+slug+`"}`)["id"].(string)
}

// sheet is the body of storing and submitting. Each answer is a question and what
// was chosen or, for the third, written.
func sheet(holder any, seq int, answers ...string) string {
	var given []string
	for i := 0; i < len(answers); i += 2 {
		name := "choice"
		if answers[i] == questionID(3) {
			name = "essay"
		}
		given = append(given, fmt.Sprintf(`{"question":%q,%q:%q}`, answers[i], name, answers[i+1]))
	}
	return fmt.Sprintf(`{"holder":%q,"seq":%d,"answers":[%s]}`, holder, seq, strings.Join(given, ","))
}

// US6 and US7 in one go: contracts/http-api.md, "The student".
func TestAnExamOverHTTP(t *testing.T) {
	site := newStudentSite(t)
	site.markedExam("exam", "final", 2, true)
	me := site.student("student@example.com", "سارة أحمد محمود")
	if mine := me.said(http.StatusOK, http.MethodGet, "/me/exams/exam", ""); mine["state"] != "open" || mine["attempts_left"] != 2.0 || len(mine["attempts"].([]any)) != 0 {
		t.Errorf("before the first attempt: %v", mine)
	}
	id := me.begin("exam")
	if again := me.said(http.StatusOK, http.MethodPost, "/me/attempts", `{"series":"exam"}`); again["id"] != id {
		t.Errorf("pressed again: %v", again)
	}
	line := me.said(http.StatusOK, http.MethodGet, "/me/exams/exam", "")["attempts"].([]any)[0].(map[string]any)
	if left, ok := line["remaining_ms"].(float64); !ok || left < 19*60*1000 || line["state"] != "running" || line["submitted_at"] != nil {
		t.Errorf("the line of a running attempt: %v", line)
	}
	of := "/me/attempts/" + id
	if running := me.said(http.StatusOK, http.MethodGet, of, ""); running["state"] != "running" || running["number"] != 1.0 || running["attempts"] != 2.0 {
		t.Errorf("a running attempt: %v", running)
	}
	paper := me.said(http.StatusOK, http.MethodPost, of+"/holder", `{"after":null,"as":null}`)
	if len(paper["questions"].([]any)) != 3 || paper["continues"] != false || paper["seq"] != 0.0 || paper["duration_min"] != 20.0 {
		t.Errorf("the paper: %v", paper)
	}
	stored := me.said(http.StatusOK, http.MethodPut, of+"/answers", sheet(paper["holder"], 1, questionID(1), questionID(12), questionID(3), "نص تجريبي"))
	if stored["seq"] != 1.0 || stored["remaining_ms"].(float64) < 19*60*1000 || len(stored) != 2 {
		t.Errorf("stored: %v", stored)
	}
	for name, refused := range map[string]struct {
		method, path, body string
		status             int
		says               string
	}{
		"another page":           {http.MethodPut, of + "/answers", sheet(questionID(9), 2), http.StatusConflict, "HELD_ELSEWHERE"},
		"a foreign option":       {http.MethodPut, of + "/answers", sheet(paper["holder"], 2, questionID(1), questionID(99)), http.StatusUnprocessableEntity, "#/answers"},
		"no number":              {http.MethodPut, of + "/answers", `{"holder":"x","answers":[]}`, http.StatusConflict, "HELD_ELSEWHERE"},
		"a time of the device":   {http.MethodPut, of + "/answers", `{"holder":"x","seq":2,"answers":[],"at":1}`, http.StatusBadRequest, ""},
		"a point for the answer": {http.MethodPost, of + "/submission", `{"holder":"x","seq":2,"answers":[{"question":"x","points":5}]}`, http.StatusBadRequest, ""},
		"a series without exam":  {http.MethodPost, "/me/attempts", `{"series":"none"}`, http.StatusConflict, "EXAM_CLOSED"},
		"an id spelled anew":     {http.MethodGet, "/me/attempts/" + strings.ReplaceAll(id, "-", ""), "", http.StatusNotFound, "NOT_FOUND"},
	} {
		if rec := me.ask(refused.method, refused.path, refused.body); rec.Code != refused.status || !strings.Contains(rec.Body.String(), refused.says) || strings.Contains(rec.Body.String(), "نص") {
			t.Errorf("%s = %d: %s", name, rec.Code, rec.Body.String())
		}
	}
	waiting := me.said(http.StatusOK, http.MethodPost, of+"/submission", sheet(paper["holder"], 2, questionID(2), "true"))
	if waiting["state"] != "waiting" || waiting["submitted_by"] != "student" || fmt.Sprint(waiting["auto"]) != "map[of:2 points:2]" || waiting["essays_of"] != 5.0 {
		t.Errorf("submitted: %v", waiting)
	}
	line = me.said(http.StatusOK, http.MethodGet, "/me/exams/exam", "")["attempts"].([]any)[0].(map[string]any)
	if line["remaining_ms"] != nil || line["submitted_at"] == nil || line["percent"] != nil {
		t.Errorf("the line of a submitted attempt: %v", line)
	}
	if again := me.said(http.StatusOK, http.MethodPost, of+"/submission", sheet(paper["holder"], 3)); again["state"] != "waiting" {
		t.Errorf("submitted again: %v", again)
	}
	for body, says := range map[string]string{`{"after":null,"as":null}`: "SUBMITTED"} {
		if rec := me.ask(http.MethodPost, of+"/holder", body); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), says) {
			t.Errorf("opening it after the end = %d: %s", rec.Code, rec.Body.String())
		}
	}
	if rec := me.ask(http.MethodPost, "/me/attempts", `{"series":"exam"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "AWAITING_GRADING") {
		t.Errorf("a second attempt while the first waits = %d: %s", rec.Code, rec.Body.String())
	}
	site.grade(id, 1)
	graded := me.said(http.StatusOK, http.MethodGet, of, "")
	if graded["state"] != "graded" || graded["points"] != 3.0 || graded["total"] != 7.0 || graded["percent"] != 42.0 || graded["passed"] != false ||
		graded["review"] != nil || graded["review_after"] != "pass_or_last" || fmt.Sprint(graded["essay_marks"]) != "[map[comment:[تعليق] of:5 points:1]]" {
		t.Errorf("graded: %v", graded)
	}
	if list := me.said(http.StatusOK, http.MethodGet, "/me/exams", "")["data"].([]any); len(list) != 1 || list[0].(map[string]any)["state"] != "open" {
		t.Errorf("the list: %v", list)
	}
}

// grade releases a result, as an admin does it.
func (s *studentSite) grade(attempt string, points int) {
	s.Helper()
	ctx := context.Background()
	var actor content.Actor
	if err := s.pool.QueryRow(ctx, `SELECT id::text FROM accounts WHERE role = 'ADMIN' LIMIT 1`).Scan(&actor.AccountID); err != nil {
		s.Fatal(err)
	}
	whole, err := s.exams.Whole(ctx, actor.AccountID, attempt)
	if err == nil {
		comment := "[تعليق]"
		whole, err = s.exams.Score(ctx, actor, attempt, whole.Version, exams.Scoring{Question: questionID(3), Points: &points, Comment: &comment})
	}
	if err == nil {
		_, err = s.exams.Release(ctx, actor, attempt, whole.Version, whole.Auto.Points+points)
	}
	if err != nil {
		s.Fatal(err)
	}
}

// FR-032, FR-046, SC-005, SC-011: an attempt of another student is for every route
// what an id is that was never given, and nothing that a student is told depends on
// what others did.
func TestTheExamOfAnotherStudent(t *testing.T) {
	site := newStudentSite(t)
	site.markedExam("exam", "each", 3, true)
	first, second := site.student("first@example.com", "منى سعيد إبراهيم"), site.student("second@example.com", "سارة أحمد محمود")
	before := second.ask(http.MethodGet, "/me/exams/exam", "").Body.String()
	id := first.begin("exam")
	holder := first.said(http.StatusOK, http.MethodPost, "/me/attempts/"+id+"/holder", `{"after":null,"as":null}`)["holder"]
	first.said(http.StatusOK, http.MethodPut, "/me/attempts/"+id+"/answers", sheet(holder, 1, questionID(3), "إجابة الأولى"))
	routes := 0
	look := func(state string) {
		for _, route := range studentRoutes(t, site.router) {
			if route.foreign != anAttempt {
				continue
			}
			routes++
			path := strings.TrimPrefix(route.path, "/api/v1")
			body := strings.Replace(route.body, "55555555-5555-4555-8555-555555555555", fmt.Sprint(holder), 1)
			never := second.ask(route.method, path, body)
			theirs := second.ask(route.method, strings.Replace(path, "33333333-3333-4333-8333-333333333333", id, 1), body)
			if theirs.Code != http.StatusNotFound || withoutItsID(theirs) != withoutItsID(never) {
				t.Errorf("%s of another student, %s = %d: %s, and for no attempt %s", route.key, state, theirs.Code, theirs.Body.String(), never.Body.String())
			}
		}
		if now := second.ask(http.MethodGet, "/me/exams/exam", "").Body.String(); now != before {
			t.Errorf("%s: the exam for the second student was %s and is %s", state, before, now)
		}
		if list := second.ask(http.MethodGet, "/me/exams", "").Body.String(); list != `{"data":[]}` {
			t.Errorf("%s: the exams of the second student are %s", state, list)
		}
	}
	look("running")
	if got := first.said(http.StatusOK, http.MethodPut, "/me/attempts/"+id+"/answers", sheet(holder, 2))["seq"]; got != 2.0 {
		t.Errorf("after the other student the attempt is at %v", got)
	}
	first.said(http.StatusOK, http.MethodPost, "/me/attempts/"+id+"/submission", sheet(holder, 3))
	look("waiting")
	site.grade(id, 5)
	look("graded")
	if routes != 3*4 {
		t.Errorf("%d requests for an attempt of another student", routes)
	}
	if own := second.begin("exam"); own == id {
		t.Error("the second student began the attempt of the first")
	}
}

func withoutItsID(rec *httptest.ResponseRecorder) string {
	var answer map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		return rec.Body.String()
	}
	delete(answer, "request_id")
	delete(answer, "instance")
	return fmt.Sprint(rec.Code, answer)
}

// SC-005, FR-032, FR-036: whatever a student asks while the right answers are
// closed, the answer is byte for byte the same with other right answers, other
// explanations and other notes. So no route tells anything of them, in a field with
// a name or without one. The notes of the graders are never told.
func TestTheRightAnswersAreNotTold(t *testing.T) {
	for _, reveal := range []string{exams.RevealFinal, exams.RevealEach} {
		site := newStudentSite(t)
		exam := site.markedExam("exam", reveal, 3, true)
		me := site.student("student@example.com", "سارة أحمد محمود")
		var attempts []string

		// all is what this student can read now: every reading route, with every attempt.
		all := func() string {
			var said []string
			for _, route := range studentRoutes(t, site.router) {
				if route.method != http.MethodGet {
					continue
				}
				paths := []string{strings.Replace(strings.TrimPrefix(route.path, "/api/v1"), "33333333-3333-4333-8333-333333333333", "exam", 1)}
				if route.foreign == anAttempt {
					paths = nil
					for _, id := range attempts {
						paths = append(paths, "/me/attempts/"+id)
					}
				}
				for _, path := range paths {
					rec := me.ask(http.MethodGet, path, "")
					if rec.Code != http.StatusOK {
						t.Fatalf("%s = %d: %s", path, rec.Code, rec.Body.String())
					}
					said = append(said, path+" "+withoutTime(rec.Body.String()))
				}
			}
			return strings.Join(said, "\n")
		}
		// other makes every other answer the right one.
		other := func() {
			site.exec(`UPDATE exam_versions SET content = replace(replace(replace(replace(replace(content::text,
				'"right": "`+questionID(12)+`"', '"right": "`+questionID(11)+`"'), '"right": "true"', '"right": "false"'),
				$2, 'شرح مختلف'), $3, 'نقاط مختلفة'), '"right": "x"', '"right": "y"')::jsonb WHERE exam_id = $1::uuid`, exam.ID, markOfExplanation, markOfNotes)
		}
		version := func() (content string) {
			if err := site.pool.QueryRow(context.Background(), `SELECT content::text FROM exam_versions WHERE exam_id = $1::uuid`, exam.ID).Scan(&content); err != nil {
				t.Fatal(err)
			}
			return content
		}
		original := version()
		look := func(when string, open bool, more func() string) {
			t.Helper()
			before := all() + more()
			other()
			if version() == original {
				t.Fatal("the other right answers are the same ones")
			}
			after := all() + more()
			site.exec(`UPDATE exam_versions SET content = $2::jsonb WHERE exam_id = $1::uuid`, exam.ID, original)
			if (before == after) == open {
				t.Errorf("%s, %s: the right answers are open: %v, and with other ones a student reads\n%s\nand not\n%s", reveal, when, open, after, before)
			}
			for mark, may := range map[string]bool{markOfExplanation: open, `"right"`: open, markOfNotes: false, "notes": false, "graded_by": false} {
				if strings.Contains(before, mark) != may {
					t.Errorf("%s, %s: a student reads %q: %v", reveal, when, mark, !may)
				}
			}
			// The questions too are only on the paper and beside the right answers.
			if strings.Contains(all(), markOfQuestion) != open {
				t.Errorf("%s, %s: a student reads the questions: %v", reveal, when, !open)
			}
		}
		nothing := func() string { return "" }

		// take is an attempt from its start to its result, with a look at each state.
		take := func(number int, points int, passed, open bool) {
			id := me.begin("exam")
			attempts = append(attempts, id)
			of, seq := "/me/attempts/"+id, 0
			var holder any
			look(fmt.Sprintf("while attempt %d runs", number), false, func() string {
				paper := me.ask(http.MethodPost, of+"/holder", `{"after":null,"as":null}`)
				var read struct {
					Holder string `json:"holder"`
				}
				if err := json.Unmarshal(paper.Body.Bytes(), &read); err != nil || !strings.Contains(paper.Body.String(), markOfQuestion) {
					t.Fatalf("the paper: %v, %s", err, paper.Body.String())
				}
				holder = read.Holder
				seq++
				stored := me.ask(http.MethodPut, of+"/answers", sheet(holder, seq, questionID(1), questionID(12), questionID(2), "false", questionID(3), "نص تجريبي"))
				if stored.Code != http.StatusOK {
					t.Fatalf("storing: %s", stored.Body.String())
				}
				refused := me.ask(http.MethodPut, of+"/answers", sheet(holder, seq+1, questionID(1), questionID(13)))
				said := strings.ReplaceAll(paper.Body.String(), read.Holder, "") + stored.Body.String() + withoutItsID(refused)
				// The number of the last request, and the answers of the look before.
				said = strings.ReplaceAll(said, fmt.Sprintf(`"seq":%d`, seq), "")
				said = strings.ReplaceAll(said, fmt.Sprintf(`"seq":%d`, seq-1), "")
				if at := strings.Index(said, `"answers":{`); at >= 0 {
					said = said[:at] + said[at+strings.Index(said[at:], "}"):]
				}
				return withoutTime(said)
			})
			submitted := me.ask(http.MethodPost, of+"/submission", sheet(holder, seq+1))
			if submitted.Code != http.StatusOK || strings.Contains(submitted.Body.String(), markOfQuestion) {
				t.Fatalf("submitting: %s", submitted.Body.String())
			}
			if number < 3 || !open {
				look(fmt.Sprintf("while attempt %d waits", number), reveal == exams.RevealEach && number > 1, nothing)
			}
			site.grade(id, points)
			look(fmt.Sprintf("after attempt %d", number), open, nothing)
		}
		each := reveal == exams.RevealEach
		look("before the first attempt", false, nothing)
		take(1, 0, false, each)
		take(2, 1, false, each)
		take(3, 0, false, true)
		// Closed, or without its series, the exam tells no more and no less.
		var admin string
		if err := site.pool.QueryRow(context.Background(), `SELECT id::text FROM accounts WHERE role = 'ADMIN'`).Scan(&admin); err != nil {
			t.Fatal(err)
		}
		if _, err := site.exams.Close(context.Background(), content.Actor{AccountID: admin}, exam.ID, exam.Version); err != nil {
			t.Fatal(err)
		}
		site.exec(`UPDATE series SET state = 'hidden', hidden_reason = 'manual' WHERE slug = 'exam'`)
		closed := me.said(http.StatusOK, http.MethodGet, "/me/attempts/"+attempts[2], "")
		if len(closed["review"].([]any)) != 3 || fmt.Sprint(closed["series"]) != "map[slug:<nil> title:سلسلة تجريبية]" {
			t.Errorf("a closed exam of a hidden series: %v", closed)
		}
	}
}

// withoutTime takes the milliseconds out that are left.
func withoutTime(said string) string {
	for {
		before, after, found := strings.Cut(said, `"remaining_ms":`)
		if !found {
			return said
		}
		said = before + strings.TrimLeft(after, "0123456789")
	}
}

// Research R18: the numbers are for an attempt that the student has. Ids that
// somebody made up count together, so they cannot fill the list of the limiter.
func TestHowOftenAnAttemptIsAsked(t *testing.T) {
	site := newStudentSiteCounting(t, awayRateStore{})
	site.markedExam("exam", "final", 3, true)
	site.markedExam("another", "final", 3, true)
	me := site.student("student@example.com", "سارة أحمد محمود")
	one, two := me.begin("exam"), me.begin("another")
	open := func(id string) int {
		return me.ask(http.MethodPost, "/me/attempts/"+id+"/holder", `{"after":null,"as":null}`).Code
	}
	var codes []int
	for range 22 {
		codes = append(codes, open(one))
	}
	if slices.Index(codes, http.StatusTooManyRequests) != 20 || codes[0] != http.StatusOK {
		t.Errorf("opening one paper again and again: %v", codes)
	}
	if code := open(two); code != http.StatusOK {
		t.Errorf("the paper of another exam = %d", code)
	}
	// Two starts were counted already.
	made := 0
	for n := range 200 {
		if code := open(fmt.Sprintf("77777777-7777-4777-8777-%012d", n)); code == http.StatusTooManyRequests {
			break
		} else if code != http.StatusNotFound {
			t.Fatalf("a made-up id = %d", code)
		}
		made++
	}
	if made < 110 || made > 120 {
		t.Errorf("%d made-up ids were answered", made)
	}
	if rec := me.ask(http.MethodPut, "/me/attempts/"+two+"/answers", sheet(questionID(9), 1)); rec.Code != http.StatusConflict {
		t.Errorf("after them the attempt itself = %d: %s", rec.Code, rec.Body.String())
	}
}

// FR-046: a student who is stopped or deleted while an attempt runs is refused with
// the next request. What was stored stays, and the server ends the attempt.
func TestAStoppedStudentInAnExam(t *testing.T) {
	site := newStudentSite(t)
	site.markedExam("exam", "final", 3, false)
	me := site.student("student@example.com", "سارة أحمد محمود")
	id := me.begin("exam")
	holder := me.said(http.StatusOK, http.MethodPost, "/me/attempts/"+id+"/holder", `{"after":null,"as":null}`)["holder"]
	me.said(http.StatusOK, http.MethodPut, "/me/attempts/"+id+"/answers", sheet(holder, 1, questionID(2), "true"))
	site.exec(`UPDATE accounts SET status = $2::account_status WHERE id = $1::uuid`, me.account, string(identity.StatusSuspended))
	for _, route := range studentRoutes(t, site.router) {
		if route.foreign == ownAccountOnly {
			continue
		}
		path := strings.Replace(strings.TrimPrefix(route.path, "/api/v1"), "33333333-3333-4333-8333-333333333333", id, 1)
		if rec := me.ask(route.method, path, route.body); rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
			t.Errorf("%s for a stopped student = %d", route.key, rec.Code)
		}
	}
	site.exec(`UPDATE exam_attempts SET started_at = started_at - interval '1 hour', deadline_at = deadline_at - interval '1 hour' WHERE id = $1::uuid`, id)
	if ended, err := site.exams.EndOverdue(context.Background()); ended != 1 || err != nil {
		t.Errorf("the worker ended %d, %v", ended, err)
	}
	var state string
	if err := site.pool.QueryRow(context.Background(), `SELECT status || ' ' || auto_points FROM exam_attempts WHERE id = $1::uuid`, id).Scan(&state); err != nil || state != "graded 1" {
		t.Errorf("the attempt of a stopped student is %s, %v", state, err)
	}
}
