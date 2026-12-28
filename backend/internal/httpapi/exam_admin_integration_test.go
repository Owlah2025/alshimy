//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/exams"
)

// examDesk is the exams of the panel behind the real session, boundary and database.
type examDesk struct {
	*youTubeHTTP
	service *exams.Service
	used    map[string]bool
}

func newExamDesk(t *testing.T) *examDesk {
	t.Helper()
	desk := &examDesk{youTubeHTTP: newYouTubeHTTP(t, ""), used: map[string]bool{}}
	var err error
	if desk.service, err = exams.NewService(desk.pool); err != nil {
		t.Fatal(err)
	}
	foundation, err := NewExamFoundation(desk.service)
	if err != nil {
		t.Fatal(err)
	}
	mountExamAdminRoutes(desk.router.Group("/api/v1/admin"), foundation, desk.boundary)
	return desk
}

// series is a public series that is finished, or goes on.
func (d *examDesk) series(slug, status string) (id string) {
	d.Helper()
	if err := d.pool.QueryRow(context.Background(), `INSERT INTO series (title, slug, category_id, status, state, published_at, created_by, updated_by)
		SELECT 'سلسلة تجريبية', $1, $2::uuid, $3, 'published', now(), a.id, a.id FROM accounts a WHERE a.role = 'ADMIN' LIMIT 1 RETURNING id::text`,
		slug, d.category, status).Scan(&id); err != nil {
		d.Fatal(err)
	}
	return id
}

// deskExam is what the tests need of an exam as the panel sees it.
type deskExam struct {
	ID        string
	Version   int
	Published bool
	Draft     bool
	Changed   *string
	Questions []map[string]any
	Series    map[string]any
}

// press calls a route by its name in the list of routes, for one exam.
func (d *examDesk) press(method, route string, exam *deskExam, more []string, payload string, status int, holds string) *httptest.ResponseRecorder {
	d.Helper()
	d.used[method+" /api/v1/admin"+route] = true
	path, version := route, 0
	if exam != nil {
		path = strings.Replace(path, ":id", exam.ID, 1)
		if method != http.MethodGet {
			version = exam.Version
		}
	}
	for i := 0; i+1 < len(more); i += 2 {
		path = strings.Replace(path, more[i], more[i+1], 1)
	}
	response := d.callWith(method, path, payload, version)
	if response.Code != status || !strings.Contains(response.Body.String(), holds) || response.Header().Get("Cache-Control") != "no-store" {
		d.Fatalf("%s %s = %d %s (%s), want %d %s", method, path, response.Code, response.Body, response.Header().Get("Cache-Control"), status, holds)
	}
	if exam != nil && status == http.StatusOK {
		*exam = deskExam{}
		if err := json.Unmarshal(response.Body.Bytes(), exam); err != nil {
			d.Fatal(err)
		}
	}
	return response
}

func trueFalseJSON(id, text, right string) string {
	return `{"id":"` + id + `","kind":"true_false","text":"` + text + `","right":` + right + `,"explanation":null}`
}

// US5 through every route of the contract, and every refusal with its code.
func TestTheExamsOfThePanel(t *testing.T) {
	d := newExamDesk(t)
	series, later := d.series("تجربة-1", "completed"), d.series("تجربة-2", "ongoing")
	of := func(id string) []string { return []string{":id", id} }

	d.press(http.MethodGet, "/exams", nil, nil, "", http.StatusOK, `"exam":null`)
	d.press(http.MethodGet, "/series/:id/exam", nil, of(series), "", http.StatusOK, `{"exam":null,"series":{"id":"`+series+`","title":"سلسلة تجريبية","status":"completed","state":"published"`)
	d.press(http.MethodGet, "/series/:id/exam", nil, of(uuid.NewString()), "", http.StatusNotFound, "NOT_FOUND")
	created := d.press(http.MethodPost, "/series/:id/exam", nil, of(series), "", http.StatusCreated, `"questions":[]`)
	var exam deskExam
	if err := json.Unmarshal(created.Body.Bytes(), &exam); err != nil {
		t.Fatal(err)
	}
	d.press(http.MethodPost, "/series/:id/exam", nil, of(series), "", http.StatusConflict, "EXAM_EXISTS")

	d.press(http.MethodPost, "/exams/:id/publication", &exam, nil, `{"as":null}`, http.StatusUnprocessableEntity,
		`"missing":[{"question":null,"what":"questions"},{"question":null,"what":"duration"},{"question":null,"what":"attempts"}]`)
	d.press(http.MethodPatch, "/exams/:id", &exam, nil, `{"duration_min":181}`, http.StatusUnprocessableEntity, `"pointer":"#/duration_min"`)
	d.press(http.MethodPatch, "/exams/:id", &exam, nil, `{"duration_min":20,"max_attempts":2,"reveal":"final"}`, http.StatusOK,
		`"settings":{"duration_min":20,"max_attempts":2,"pass_pct":60,"shuffle":true,"reveal":"final"}`)
	first, second := uuid.NewString(), uuid.NewString()
	put := func(id, text, right string, status int, holds string) {
		t.Helper()
		d.press(http.MethodPut, "/exams/:id/questions/:qid", &exam, []string{":qid", id}, trueFalseJSON(id, text, right), status, holds)
	}
	put(first, "سؤال تجريبي 1", "null", http.StatusOK, `"right":null`)
	put(second, "سؤال تجريبي 2", `"false"`, http.StatusOK, `"right":"false"`)
	put(second, strings.Repeat("ح", 1001), "null", http.StatusUnprocessableEntity, `"pointer":"#/text"`)
	d.press(http.MethodPut, "/exams/:id/questions/:qid", &exam, []string{":qid", second}, trueFalseJSON(first, "سؤال تجريبي", "null"),
		http.StatusUnprocessableEntity, `"pointer":"#/id"`)
	d.press(http.MethodPost, "/exams/:id/publication", &exam, nil, `{"as":null}`, http.StatusUnprocessableEntity,
		`"code":"EXAM_INCOMPLETE"`)
	d.press(http.MethodPost, "/exams/:id/publication", &exam, nil, `{"as":null}`, http.StatusUnprocessableEntity,
		`"missing":[{"question":"`+first+`","what":"right"}]`)
	put(first, "سؤال تجريبي 1", `"true"`, http.StatusOK, `"right":"true"`)
	d.press(http.MethodPost, "/exams/:id/publication", &exam, nil, `{"as":null}`, http.StatusOK, `"published":true`)

	stale := exam
	stale.Version--
	d.press(http.MethodPut, "/exams/:id/order", &stale, nil, `{"questions":["`+second+`","`+first+`"]}`, http.StatusConflict, "EDIT_CONFLICT")
	d.press(http.MethodPut, "/exams/:id/order", &exam, nil, `{"questions":["`+second+`","`+first+`"]}`, http.StatusOK, `"changed":"structure"`)
	d.press(http.MethodDelete, "/exams/:id/draft", &exam, nil, "", http.StatusOK, `"changed":null`)

	if _, err := d.pool.Exec(context.Background(), `
		WITH student AS (
			INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
			VALUES ('exam.student@example.com', 'exam.student@example.com', 'STUDENT', 'ACTIVE', 'محمد أحمد السيد', now()) RETURNING id)
		INSERT INTO exam_attempts (exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order)
		SELECT e.id, e.published_version_id, student.id, now(), now() + interval '20 minutes', 60, '[]'
		  FROM exams e, student WHERE e.id = $1::uuid`, exam.ID); err != nil {
		t.Fatal(err)
	}
	put(first, "سؤال تجريبي مصحح", `"true"`, http.StatusOK, `"changed":"wording"`)
	d.press(http.MethodPost, "/exams/:id/publication", &exam, nil, `{"as":null}`, http.StatusConflict, "CHOOSE_PUBLISHING")
	d.press(http.MethodPost, "/exams/:id/publication", &exam, nil, `{"as":"correction"}`, http.StatusOK, `"running":1`)
	d.press(http.MethodDelete, "/exams/:id/questions/:qid", &exam, []string{":qid", second}, "", http.StatusOK, `"published_questions":2`)
	d.press(http.MethodDelete, "/exams/:id/questions/:qid", &exam, []string{":qid", second}, "", http.StatusNotFound, "NOT_FOUND")
	d.press(http.MethodPost, "/exams/:id/publication", &exam, nil, `{"as":"correction"}`, http.StatusUnprocessableEntity, `"pointer":"#/as"`)
	d.press(http.MethodDelete, "/exams/:id/publication", &exam, nil, "", http.StatusOK, `"published":false`)
	d.press(http.MethodDelete, "/exams/:id", &exam, nil, "", http.StatusConflict, "EXAM_HAS_ATTEMPTS")
	d.press(http.MethodGet, "/series/:id/exam", nil, of(series), "", http.StatusOK, `"attempts":1`)
	d.press(http.MethodGet, "/exams", nil, nil, "", http.StatusOK, `"waiting":0`)
	d.press(http.MethodGet, "/exams/:id/attempts", nil, of(exam.ID), "", http.StatusOK, `"counts":{"all":1,"running":1`)
	d.press(http.MethodGet, "/exams/:id/attempts/file", nil, of(exam.ID), "", http.StatusOK, "")

	other := deskExam{Version: 1}
	response := d.press(http.MethodPost, "/series/:id/exam", nil, of(later), "", http.StatusCreated, `"status":"ongoing"`)
	if err := json.Unmarshal(response.Body.Bytes(), &other); err != nil {
		t.Fatal(err)
	}
	d.press(http.MethodDelete, "/exams/:id/draft", &other, nil, "", http.StatusConflict, "UNSUPPORTED_STATE_TRANSITION")
	d.press(http.MethodDelete, "/exams/:id", &other, nil, "", http.StatusNoContent, "")

	if response := d.callWith(http.MethodDelete, "/exams/"+exam.ID, "", 0); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "If-Match") {
		t.Errorf("without the loaded version: %d %s", response.Code, response.Body)
	}
	var unused []string
	for _, route := range d.router.Routes() {
		if name := route.Method + " " + route.Path; strings.Contains(route.Path, "exam") && !d.used[name] {
			unused = append(unused, name)
		}
	}
	if slices.Sort(unused); len(unused) != 0 {
		t.Errorf("never called: %v", unused)
	}
}

// The largest question and the longest order fit into one request.
func TestTheLargestExamFits(t *testing.T) {
	d := newExamDesk(t)
	var exam deskExam
	response := d.press(http.MethodPost, "/series/:id/exam", nil, []string{":id", d.series("تجربة", "completed")}, "", http.StatusCreated, "")
	if err := json.Unmarshal(response.Body.Bytes(), &exam); err != nil {
		t.Fatal(err)
	}
	// Four bytes a letter, as JSON escapes them twelve.
	long := func(n int) string { return strings.Repeat(`\ud83d\udcd6`, n) }
	id := uuid.NewString()
	d.press(http.MethodPut, "/exams/:id/questions/:qid", &exam, []string{":qid", id},
		`{"id":"`+id+`","kind":"essay","text":"`+long(1000)+`","points":100,"max_length":5000,"notes":"`+long(3000)+`"}`, http.StatusOK, `"points":100`)
	order := []string{id}
	for len(order) < exams.MaxQuestions {
		id = uuid.NewString()
		d.press(http.MethodPut, "/exams/:id/questions/:qid", &exam, []string{":qid", id}, trueFalseJSON(id, "سؤال تجريبي", `"true"`), http.StatusOK, id)
		order = append(order, id)
	}
	id = uuid.NewString()
	d.press(http.MethodPut, "/exams/:id/questions/:qid", &exam, []string{":qid", id}, trueFalseJSON(id, "سؤال تجريبي", `"true"`),
		http.StatusUnprocessableEntity, `"pointer":"#/questions"`)
	slices.Reverse(order)
	d.press(http.MethodPut, "/exams/:id/order", &exam, nil, `{"questions":["`+strings.Join(order, `","`)+`"]}`, http.StatusOK, "")
	if exam.Questions[0]["id"] != order[0] || len(exam.Questions) != exams.MaxQuestions {
		t.Errorf("the order of %d questions was not taken", len(exam.Questions))
	}
}

// graded is what the tests need of an attempt as the panel sees it.
type gradedAttempt struct {
	Version int
	State   string
}

// US8 through every route of the contract, and every refusal with its code.
func TestGradingOverHTTP(t *testing.T) {
	d := newExamDesk(t)
	ctx := context.Background()
	response := d.press(http.MethodPost, "/series/:id/exam", nil, []string{":id", d.series("تجربة", "completed")}, "", http.StatusCreated, "")
	var exam deskExam
	if err := json.Unmarshal(response.Body.Bytes(), &exam); err != nil {
		t.Fatal(err)
	}
	put := func(id, question string) {
		t.Helper()
		d.press(http.MethodPut, "/exams/:id/questions/:qid", &exam, []string{":qid", id}, question, http.StatusOK, id)
	}
	first, second := uuid.NewString(), uuid.NewString()
	put(first, trueFalseJSON(first, "سؤال تجريبي 1", `"true"`))
	put(second, `{"id":"`+second+`","kind":"essay","text":"سؤال تجريبي 2","points":5,"max_length":1500,"notes":"[نقاط الإجابة النموذجية]"}`)
	d.press(http.MethodPatch, "/exams/:id", &exam, nil, `{"duration_min":20,"max_attempts":3}`, http.StatusOK, "")
	d.press(http.MethodPost, "/exams/:id/publication", &exam, nil, `{"as":null}`, http.StatusOK, `"published":true`)

	var student string
	if err := d.pool.QueryRow(ctx, `INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ('exam.student@example.com', 'exam.student@example.com', 'STUDENT', 'ACTIVE', 'محمد أحمد السيد', now()) RETURNING id::text`).Scan(&student); err != nil {
		t.Fatal(err)
	}
	begin := func() (string, string) {
		t.Helper()
		id, _, err := d.service.Start(ctx, student, "تجربة", time.Now().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		paper, err := d.service.Open(ctx, student, id, exams.Page{})
		if err != nil {
			t.Fatal(err)
		}
		return id, paper.Holder
	}
	submit := func(id, holder string) {
		t.Helper()
		answer, text := "true", "نص تجريبي"
		if _, err := d.service.Submit(ctx, student, id, exams.Sheet{Holder: holder, Seq: 1, Answers: []exams.Answer{
			{Question: first, Choice: &answer}, {Question: second, Essay: &text}}}); err != nil {
			t.Fatal(err)
		}
	}

	used := map[string]bool{}
	attempt := gradedAttempt{Version: 1}
	press := func(method, route, id, payload string, status int, holds string) {
		t.Helper()
		used[method+" /api/v1/admin"+route] = true
		version := attempt.Version
		if method == http.MethodGet {
			version = 0
		}
		response := d.callWith(method, strings.Replace(route, ":id", id, 1), payload, version)
		if response.Code != status || !strings.Contains(response.Body.String(), holds) || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s = %d %s, want %d %s", method, route, response.Code, response.Body, status, holds)
		}
		if strings.Contains(response.Body.String(), "example.com") {
			t.Errorf("%s %s shows an address: %s", method, route, response.Body)
		}
		if status == http.StatusOK {
			if err := json.Unmarshal(response.Body.Bytes(), &attempt); err != nil {
				t.Fatal(err)
			}
		}
	}
	const one, scores, release, reopening = "/attempts/:id", "/attempts/:id/scores", "/attempts/:id/release", "/attempts/:id/reopening"
	give := func(points string) string {
		return `{"question":"` + second + `","points":` + points + `,"comment":null}`
	}

	id, holder := begin()
	press(http.MethodGet, one, id, "", http.StatusConflict, `"ends_at":"`)
	press(http.MethodPut, scores, id, give("1"), http.StatusConflict, "STILL_RUNNING")
	press(http.MethodGet, one, uuid.NewString(), "", http.StatusNotFound, "NOT_FOUND")
	d.press(http.MethodGet, "/grading", nil, nil, "", http.StatusOK, `{"data":[],"total":0,"page":1,"page_size":50}`)
	submit(id, holder)
	list := d.press(http.MethodGet, "/grading", nil, nil, "", http.StatusOK, `"student":{"id":"`+student+`","name":"محمد أحمد السيد"}`)
	used[http.MethodGet+" /api/v1/admin/grading"] = true
	if strings.Contains(list.Body.String(), "example.com") || strings.Contains(list.Body.String(), "سؤال") {
		t.Errorf("the list says too much: %s", list.Body)
	}
	press(http.MethodGet, one, id, "", http.StatusOK, `"auto":{"points":1,"of":1}`)
	press(http.MethodPost, release, id, `{"total":1}`, http.StatusUnprocessableEntity, "NOT_ALL_SCORED")
	press(http.MethodPut, scores, id, give("6"), http.StatusUnprocessableEntity, `"pointer":"#/points"`)
	press(http.MethodPut, scores, id, give("2.5"), http.StatusBadRequest, "MALFORMED_JSON")
	press(http.MethodPut, scores, id, give(`"3"`), http.StatusBadRequest, "MALFORMED_JSON")
	press(http.MethodPut, scores, id, give("3"), http.StatusOK, `"points":3,"comment":null`)
	press(http.MethodPost, release, id, `{"total":3}`, http.StatusConflict, "TOTAL_CHANGED")
	press(http.MethodPost, release, id, `{}`, http.StatusUnprocessableEntity, `"pointer":"#/total"`)
	press(http.MethodPost, reopening, id, "", http.StatusConflict, "UNSUPPORTED_STATE_TRANSITION")
	attempt.Version--
	press(http.MethodPost, release, id, `{"total":4}`, http.StatusConflict, "EDIT_CONFLICT")
	attempt.Version++
	press(http.MethodPost, release, id, `{"total":4}`, http.StatusOK, `"points":4,"total":6,"percent":66,"passed":true`)
	press(http.MethodPost, reopening, id, "", http.StatusOK, `"reopened":true`)
	press(http.MethodPut, scores, id, give("0"), http.StatusOK, `"state":"waiting"`)
	press(http.MethodPost, release, id, `{"total":1}`, http.StatusOK, `"passed":false`)
	other, _ := begin()
	press(http.MethodPost, reopening, id, "", http.StatusConflict, "ANOTHER_ATTEMPT_OPEN")
	if _, err := d.pool.Exec(ctx, `UPDATE exam_attempts SET status = 'graded', submitted_at = now(), submitted_by = 'student', auto_points = 0, essay_points = 0, passed = false
		WHERE id = $1::uuid`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := d.pool.Exec(ctx, `UPDATE exam_versions SET content = jsonb_set(content, '{questions}', jsonb_build_array(content #> '{questions,0}'))`); err != nil {
		t.Fatal(err)
	}
	press(http.MethodPost, reopening, id, "", http.StatusConflict, "NOTHING_TO_GRADE")
	if response := d.callWith(http.MethodPost, "/attempts/"+id+"/release", `{"total":1}`, 0); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "If-Match") {
		t.Errorf("without the loaded version: %d %s", response.Code, response.Body)
	}
	if _, err := d.pool.Exec(ctx, `UPDATE exam_attempts SET graded_by = NULL, graded_at = NULL, account_id = (SELECT id FROM accounts WHERE role = 'ADMIN' LIMIT 1) WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	press(http.MethodPost, reopening, id, "", http.StatusConflict, "OWN_ATTEMPT")
	press(http.MethodGet, one, id, "", http.StatusOK, `"own":true`)
	press(http.MethodDelete, one, id, "", http.StatusConflict, "OWN_ATTEMPT")

	third, _ := begin()
	whole := map[string]any{}
	list = d.press(http.MethodGet, "/exams/:id/attempts", nil, []string{":id", exam.ID}, "", http.StatusOK, `"counts":{"all":3,"running":1,"waiting":0,"passed":0,"failed":2}`)
	used[http.MethodGet+" /api/v1/admin/exams/:id/attempts"] = true
	if err := json.Unmarshal(list.Body.Bytes(), &whole); err != nil || whole["total"] != 3.0 || strings.Contains(list.Body.String(), "example.com") {
		t.Errorf("the attempts of the exam: %s, %v", list.Body, err)
	}
	d.press(http.MethodGet, "/exams/:id/attempts?state=running&page=2", nil, []string{":id", exam.ID}, "", http.StatusOK, `"data":[],"total":1,"page":2`)
	d.press(http.MethodGet, "/exams/:id/attempts?state=all", nil, []string{":id", exam.ID}, "", http.StatusUnprocessableEntity, `state`)
	d.press(http.MethodGet, "/exams/:id/attempts", nil, []string{":id", uuid.NewString()}, "", http.StatusNotFound, "NOT_FOUND")
	d.press(http.MethodGet, "/exams/:id/attempts/file", nil, []string{":id", uuid.NewString()}, "", http.StatusNotFound, "NOT_FOUND")
	file := d.press(http.MethodGet, "/exams/:id/attempts/file", nil, []string{":id", exam.ID}, "", http.StatusOK, "محمد أحمد السيد")
	used[http.MethodGet+" /api/v1/admin/exams/:id/attempts/file"] = true
	if file.Header().Get("Content-Type") != "text/csv; charset=utf-8" || file.Header().Get("Content-Disposition") != `attachment; filename="exam-results.csv"` ||
		!strings.HasPrefix(file.Body.String(), "\ufeff") || strings.Contains(file.Body.String(), "نص تجريبي") {
		t.Errorf("the file is %v, %q", file.Header(), file.Body)
	}
	press(http.MethodDelete, one, third, "", http.StatusConflict, "STILL_RUNNING")
	press(http.MethodDelete, one, uuid.NewString(), "", http.StatusNotFound, "NOT_FOUND")
	if err := d.pool.QueryRow(ctx, `SELECT version FROM exam_attempts WHERE id = $1::uuid`, other).Scan(&attempt.Version); err != nil {
		t.Fatal(err)
	}
	attempt.Version++
	press(http.MethodDelete, one, other, "", http.StatusConflict, "EDIT_CONFLICT")
	attempt.Version--
	press(http.MethodDelete, one, other, "", http.StatusNoContent, "")
	press(http.MethodGet, one, other, "", http.StatusNotFound, "NOT_FOUND")
	for _, route := range d.router.Routes() {
		if name := route.Method + " " + route.Path; (strings.Contains(route.Path, "/attempts") || strings.Contains(route.Path, "/grading")) && !used[name] {
			t.Errorf("never called: %s", name)
		}
	}
}
