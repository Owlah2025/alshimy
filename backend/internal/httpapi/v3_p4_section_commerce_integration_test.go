//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/gradex/backend/internal/access"
	"github.com/Owlah2025/gradex/backend/internal/auth"
	"github.com/Owlah2025/gradex/backend/internal/catalogpublic"
	"github.com/Owlah2025/gradex/backend/internal/identity"
	"github.com/Owlah2025/gradex/backend/internal/outbox"
)

const (
	p4Revision     = "20000000-0000-0000-0000-0000000004a0"
	p4SectionA     = "20000000-0000-0000-0000-0000000004a1"
	p4SectionB     = "20000000-0000-0000-0000-0000000004a2"
	p4SectionC     = "20000000-0000-0000-0000-0000000004a3"
	p4InstructorID = "10000000-0000-0000-0000-000000000002"
	p4OtherStudent = "10000000-0000-0000-0000-000000000004"
	p4WhatsApp     = "+96551234567"
)

// p4PublishSectionedCourse publishes the seeded Course at 30.000 KWD with three
// Sections: A (12.000, listed), B (15.000, listed) and C (9.000, priced but not
// listed for sale).
func p4PublishSectionedCourse(t *testing.T, ctx context.Context, pool *pgxpool.Pool, courseID, adminID string) {
	t.Helper()
	statements := []string{
		`INSERT INTO course_revisions (id, course_id, state, revision_number, title_ar, title_en)
		 VALUES ('` + p4Revision + `', $1::uuid, 'APPROVED', 1, 'نظم التشغيل', 'Operating Systems')`,
		`UPDATE courses SET lifecycle = 'PUBLISHED', live_revision_id = '` + p4Revision + `'::uuid,
		        default_access_ends_at = now() + interval '200 days' WHERE id = $1::uuid`,
		`INSERT INTO course_section_identities (id, course_id, listed_for_sale) VALUES
		 ('` + p4SectionA + `', $1::uuid, true), ('` + p4SectionB + `', $1::uuid, true), ('` + p4SectionC + `', $1::uuid, false)`,
		`INSERT INTO course_sections (revision_id, course_id, section_identity_id, title_ar, title_en, position) VALUES
		 ('` + p4Revision + `', $1::uuid, '` + p4SectionA + `', 'العمليات', 'Processes', 1),
		 ('` + p4Revision + `', $1::uuid, '` + p4SectionB + `', 'الذاكرة', 'Memory', 2),
		 ('` + p4Revision + `', $1::uuid, '` + p4SectionC + `', 'الملفات', 'Files', 3)`,
		// Publication refuses an empty Section, so each one holds a Lesson.
		`INSERT INTO course_lesson_identities (course_id, section_identity_id)
		 SELECT $1::uuid, cs.section_identity_id FROM course_sections cs WHERE cs.revision_id = '` + p4Revision + `'::uuid`,
		`INSERT INTO course_lessons (section_id, course_id, section_identity_id, lesson_identity_id, title_ar, title_en, position)
		 SELECT cs.id, cs.course_id, cs.section_identity_id, cli.id, 'درس', 'Lesson', 0
		   FROM course_sections cs JOIN course_lesson_identities cli ON cli.section_identity_id = cs.section_identity_id
		  WHERE cs.revision_id = '` + p4Revision + `'::uuid AND cs.course_id = $1::uuid`,
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement, courseID); err != nil {
			t.Fatalf("publishing sectioned course: %v", err)
		}
	}
	for _, price := range []struct {
		section *string
		fils    int64
	}{{nil, 30000}, {strPtr(p4SectionA), 12000}, {strPtr(p4SectionB), 15000}, {strPtr(p4SectionC), 9000}} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO course_price_changes (course_id, section_id, new_value_minor_units, changed_by_account_id, reason)
			VALUES ($1::uuid, $2::uuid, $3, $4::uuid, 'v3 p4 price')
		`, courseID, price.section, price.fils, adminID); err != nil {
			t.Fatalf("pricing: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE accounts SET contact_phone = $1, contact_phone_updated_at = now() WHERE role = 'STUDENT'`, p4WhatsApp); err != nil {
		t.Fatalf("student contact: %v", err)
	}
}

func strPtr(value string) *string { return &value }

func p4Repository(t *testing.T, pool *pgxpool.Pool) *access.Repository {
	t.Helper()
	writer, err := outbox.NewWriter("key-v1", bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatal(err)
	}
	repo, err := access.NewRepository(pool, writer)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func p4Confirm(ctx context.Context, repo *access.Repository, requestID, adminID string, now time.Time, amount *int64, note string) (access.ConfirmPurchaseRequestResult, error) {
	return repo.ConfirmPurchaseRequest(ctx, access.ConfirmPurchaseRequestParams{
		PurchaseRequestID: requestID, AdminAccountID: adminID, Locale: identity.LocaleEnglish, Now: now,
		AmountReceivedMinorUnits: amount, AmountReceivedNote: note,
	})
}

// D-119 item 4: a Section is bought on its own, at its own live price, only
// where it is listed; buying it grants that Section and nothing else; and a
// pending Section request and a full-course request never coexist.
func TestV3SectionPurchaseGrantsExactlyTheSection(t *testing.T) {
	_, pool, adminID, studentID, courseID, _, _ := setupAdminAccessAPIServer(t)
	ctx := context.Background()
	p4PublishSectionedCourse(t, ctx, pool, courseID, adminID)
	repo := p4Repository(t, pool)
	now := time.Now().UTC()

	// The store shows a price and an identity for listed, priced Sections only.
	public, err := catalogpublic.NewRepository(pool, catalogpublic.PublishedOnly)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := public.Detail(ctx, courseID, false)
	if err != nil || detail == nil || len(detail.Sections) != 3 {
		t.Fatalf("public detail = %+v, %v", detail, err)
	}
	if a := detail.Sections[0]; a.SectionID == nil || *a.SectionID != p4SectionA || a.Price == nil || a.Price.MinorUnits != 12000 {
		t.Fatalf("listed section A = %+v", a)
	}
	if c := detail.Sections[2]; c.SectionID != nil || c.Price != nil {
		t.Fatalf("unlisted section C exposes sale data: %+v", c)
	}

	create := func(sectionID string, at time.Time) (access.PurchaseRequest, error) {
		return repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
			CourseID: courseID, SectionID: sectionID, StudentAccountID: studentID, Now: at,
		})
	}

	for name, sectionID := range map[string]string{
		"unlisted": p4SectionC, "unknown": "20000000-0000-0000-0000-0000000004ff", "malformed": "nope",
	} {
		if _, err := create(sectionID, now); !errors.Is(err, access.ErrSectionNotPurchasable) {
			t.Fatalf("%s section request error = %v, want ErrSectionNotPurchasable", name, err)
		}
	}

	request, err := create(p4SectionA, now)
	if err != nil {
		t.Fatalf("section request: %v", err)
	}
	if request.TargetKind != access.PurchaseTargetSection || request.SectionID == nil || *request.SectionID != p4SectionA ||
		request.PriceMinorUnits != 12000 || request.QuoteExpiresAt == nil ||
		request.QuoteExpiresAt.Sub(request.RequestedAt) != access.QuoteValidity || !request.Created {
		t.Fatalf("section request = %+v", request)
	}
	again, err := create(p4SectionA, now.Add(time.Minute))
	if err != nil || again.ID != request.ID || again.Created {
		t.Fatalf("repeated section request = %+v, %v; want the same live request reused", again, err)
	}
	// A full-course request while a Section payment is pending would be quoted
	// against credit that is about to change.
	if _, err := create("", now); !errors.Is(err, access.ErrPurchaseRequestConflict) {
		t.Fatalf("full-course request with a pending section error = %v, want conflict", err)
	}

	// A different amount than quoted needs a reason; a negative one is refused.
	received := int64(11000)
	if _, err := p4Confirm(ctx, repo, request.ID, adminID, now, &received, ""); !errors.Is(err, access.ErrAmountReceivedNoteRequired) {
		t.Fatalf("confirm without note error = %v", err)
	}
	negative := int64(-1)
	if _, err := p4Confirm(ctx, repo, request.ID, adminID, now, &negative, "typo"); !errors.Is(err, access.ErrAmountReceivedInvalid) {
		t.Fatalf("negative amount error = %v", err)
	}
	result, err := p4Confirm(ctx, repo, request.ID, adminID, now, &received, "Student paid 11.000 after a 1.000 discount")
	if err != nil {
		t.Fatalf("confirm section: %v", err)
	}
	if result.CourseGrant == nil || result.CourseGrant.SectionID == nil || *result.CourseGrant.SectionID != p4SectionA ||
		result.CourseGrant.Disposition != "GRANTED" {
		t.Fatalf("section grant = %+v", result.CourseGrant)
	}

	var scopeKind, scopeID, grantSource string
	var amount *int64
	var note *string
	if err := pool.QueryRow(ctx, `
		SELECT e.scope_kind, e.scope_id::text, e.grant_source, pr.amount_received_minor_units, pr.amount_received_note
		  FROM entitlements e JOIN purchase_requests pr ON pr.id = e.source_purchase_request_id
		 WHERE e.student_account_id = $1::uuid AND e.course_id = $2::uuid AND e.state = 'ACTIVE'
	`, studentID, courseID).Scan(&scopeKind, &scopeID, &grantSource, &amount, &note); err != nil {
		t.Fatal(err)
	}
	if scopeKind != "SECTION" || scopeID != p4SectionA || grantSource != "PURCHASE_REQUEST" ||
		amount == nil || *amount != 11000 || note == nil {
		t.Fatalf("granted %s %s %s amount %v note %v", scopeKind, scopeID, grantSource, amount, note)
	}
	var auditedAmount int64
	if err := pool.QueryRow(ctx, `
		SELECT (metadata->>'amount_received_minor_units')::bigint FROM audit_events
		 WHERE action = 'PURCHASE_REQUEST_PAYMENT_CONFIRMED' AND target_id = $1
	`, request.ID).Scan(&auditedAmount); err != nil || auditedAmount != 11000 {
		t.Fatalf("audited amount = %d, %v", auditedAmount, err)
	}

	// Owning Section A is not owning the Course, and A cannot be bought twice.
	if _, err := create(p4SectionA, now); !errors.Is(err, access.ErrSectionAlreadyAccessible) {
		t.Fatalf("re-buying an owned section error = %v", err)
	}
	quote, err := repo.QuoteStudentCoursePurchase(ctx, studentID, courseID, now)
	if err != nil {
		t.Fatal(err)
	}
	if quote.OwnsCourse || len(quote.Sections) != 3 || !quote.Sections[0].Owned || quote.Sections[1].Owned || quote.Sections[2].Owned {
		t.Fatalf("quote after section purchase = %+v", quote)
	}

	// The amount, once confirmed, is immutable, and the database holds one
	// ACTIVE record per Section whatever the caller does.
	if _, err := pool.Exec(ctx, `UPDATE purchase_requests SET amount_received_minor_units = 12000 WHERE id = $1::uuid`, request.ID); err == nil {
		t.Fatal("rewriting a confirmed amount received succeeded")
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO entitlements (student_account_id, scope_kind, scope_id, course_id, grant_source,
			source_purchase_request_id, original_access_ends_at, access_ends_at, retirement_eligibility_at)
		VALUES ($1::uuid, 'SECTION', $2::uuid, $3::uuid, 'PURCHASE_REQUEST', $4::uuid, now() + interval '1 day',
			now() + interval '1 day', now())
	`, studentID, p4SectionA, courseID, request.ID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("second ACTIVE section record error = %v, want unique violation", err)
	}
	// A SECTION record's scope must be a Section of its Course.
	_, err = pool.Exec(ctx, `
		INSERT INTO entitlements (student_account_id, scope_kind, scope_id, course_id, grant_source,
			source_purchase_request_id, original_access_ends_at, access_ends_at, retirement_eligibility_at)
		VALUES ($1::uuid, 'SECTION', $2::uuid, $2::uuid, 'PURCHASE_REQUEST', $3::uuid, now() + interval '1 day',
			now() + interval '1 day', now())
	`, p4OtherStudent, courseID, request.ID)
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("section record scoped to a non-section error = %v, want foreign key violation", err)
	}
}

// D-119 item 5: upgrade credit is the amount an Admin confirmed as received,
// the upgrade price is max(0, full - credit), the quote is fixed, and the
// credit is spent exactly once — a zero-due upgrade is a zero-amount grant.
func TestV3UpgradeCreditIsReceivedAmountSpentOnce(t *testing.T) {
	_, pool, adminID, studentID, courseID, _, _ := setupAdminAccessAPIServer(t)
	ctx := context.Background()
	p4PublishSectionedCourse(t, ctx, pool, courseID, adminID)
	repo := p4Repository(t, pool)
	now := time.Now().UTC()
	buySection := func(student, section string, received int64) {
		t.Helper()
		request, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
			CourseID: courseID, SectionID: section, StudentAccountID: student, Now: now,
		})
		if err != nil {
			t.Fatalf("section request: %v", err)
		}
		note := ""
		if received != request.PriceMinorUnits {
			note = "different amount"
		}
		if _, err := p4Confirm(ctx, repo, request.ID, adminID, now, &received, note); err != nil {
			t.Fatalf("section confirm: %v", err)
		}
	}
	buySection(studentID, p4SectionA, 11000)

	quote, err := repo.QuoteStudentCoursePurchase(ctx, studentID, courseID, now)
	if err != nil || quote.CreditMinorUnits != 11000 || quote.DueMinorUnits == nil || *quote.DueMinorUnits != 19000 {
		t.Fatalf("upgrade quote = %+v, %v; want credit 11000 due 19000", quote, err)
	}
	upgrade, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, StudentAccountID: studentID, Now: now,
	})
	if err != nil {
		t.Fatalf("upgrade request: %v", err)
	}
	if upgrade.TargetKind != access.PurchaseTargetCourse || upgrade.CreditMinorUnits != 11000 ||
		upgrade.GrossPriceMinorUnits == nil || *upgrade.GrossPriceMinorUnits != 30000 ||
		upgrade.PriceMinorUnits != 19000 || upgrade.QuoteExpiresAt == nil || len(upgrade.CreditLines) != 1 {
		t.Fatalf("upgrade request = %+v", upgrade)
	}
	// While the upgrade waits, no Section request can change its credit.
	if _, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, SectionID: p4SectionB, StudentAccountID: studentID, Now: now,
	}); !errors.Is(err, access.ErrPurchaseRequestConflict) {
		t.Fatalf("section request during upgrade error = %v", err)
	}
	// A later price change does not touch the quote.
	if _, err := pool.Exec(ctx, `
		INSERT INTO course_price_changes (course_id, new_value_minor_units, changed_by_account_id, reason)
		VALUES ($1::uuid, 40000, $2::uuid, 'raise')`, courseID, p4InstructorID); err != nil {
		t.Fatal(err)
	}
	reused, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, StudentAccountID: studentID, Now: now,
	})
	if err != nil || reused.ID != upgrade.ID || reused.PriceMinorUnits != 19000 {
		t.Fatalf("repeated upgrade = %+v, %v; want the fixed quote reused", reused, err)
	}

	result, err := p4Confirm(ctx, repo, upgrade.ID, adminID, now, nil, "")
	if err != nil || result.CourseGrant == nil || result.CourseGrant.SectionID != nil {
		t.Fatalf("confirm upgrade = %+v, %v", result, err)
	}
	var consumed, consumedAmount int64
	var received int64
	if err := pool.QueryRow(ctx, `
		SELECT count(*), COALESCE(sum(amount_minor_units), 0),
		       (SELECT amount_received_minor_units FROM purchase_requests WHERE id = $1::uuid)
		  FROM purchase_credit_consumptions WHERE consumed_by_purchase_request_id = $1::uuid
	`, upgrade.ID).Scan(&consumed, &consumedAmount, &received); err != nil {
		t.Fatal(err)
	}
	if consumed != 1 || consumedAmount != 11000 || received != 19000 {
		t.Fatalf("consumption %d/%d, received %d", consumed, consumedAmount, received)
	}
	quote, err = repo.QuoteStudentCoursePurchase(ctx, studentID, courseID, now)
	if err != nil || !quote.OwnsCourse || quote.CreditMinorUnits != 0 {
		t.Fatalf("quote after upgrade = %+v, %v", quote, err)
	}
	// The database refuses spending a source twice, whoever tries.
	_, err = pool.Exec(ctx, `
		INSERT INTO purchase_credit_consumptions (source_purchase_request_id, consumed_by_purchase_request_id, amount_minor_units)
		SELECT source_purchase_request_id, purchase_request_id, amount_minor_units
		  FROM purchase_request_credit_lines WHERE purchase_request_id = $1::uuid`, upgrade.ID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("double consumption error = %v, want unique violation", err)
	}

	// Zero due: another Student paid 15.000 for B and the full price is now
	// 12.000. The upgrade is a zero-amount grant with credit provenance.
	if _, err := pool.Exec(ctx, `
		INSERT INTO course_price_changes (course_id, new_value_minor_units, changed_by_account_id, reason)
		VALUES ($1::uuid, 12000, $2::uuid, 'cut')`, courseID, p4InstructorID); err != nil {
		t.Fatal(err)
	}
	buySection(p4OtherStudent, p4SectionB, 15000)
	free, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, StudentAccountID: p4OtherStudent, Now: now,
	})
	if err != nil || free.PriceMinorUnits != 0 || free.CreditMinorUnits != 15000 || *free.GrossPriceMinorUnits != 12000 {
		t.Fatalf("zero-due upgrade = %+v, %v", free, err)
	}
	if _, err := p4Confirm(ctx, repo, free.ID, adminID, now, nil, ""); err != nil {
		t.Fatalf("confirm zero-due upgrade: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT amount_received_minor_units FROM purchase_requests WHERE id = $1::uuid`, free.ID).Scan(&received); err != nil || received != 0 {
		t.Fatalf("zero-due amount received = %d, %v", received, err)
	}
}

// A Section or upgrade quote holds for QuoteValidity. Past it, confirmation is
// refused with nothing written, and the Student's next request replaces it.
func TestV3PurchaseQuoteExpires(t *testing.T) {
	_, pool, adminID, studentID, courseID, _, _ := setupAdminAccessAPIServer(t)
	ctx := context.Background()
	p4PublishSectionedCourse(t, ctx, pool, courseID, adminID)
	repo := p4Repository(t, pool)
	start := time.Now().UTC()
	request, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, SectionID: p4SectionB, StudentAccountID: studentID, Now: start,
	})
	if err != nil {
		t.Fatal(err)
	}
	late := start.Add(access.QuoteValidity + time.Minute)
	if _, err := p4Confirm(ctx, repo, request.ID, adminID, late, nil, ""); !errors.Is(err, access.ErrPurchaseQuoteExpired) {
		t.Fatalf("expired confirm error = %v", err)
	}
	var state string
	var entitlements int
	if err := pool.QueryRow(ctx, `SELECT state, (SELECT count(*) FROM entitlements WHERE course_id = $2::uuid)
		FROM purchase_requests WHERE id = $1::uuid`, request.ID, courseID).Scan(&state, &entitlements); err != nil {
		t.Fatal(err)
	}
	if state != "WAITING_PAYMENT" || entitlements != 0 {
		t.Fatalf("expired confirm wrote state %s and %d entitlements", state, entitlements)
	}
	// The Student asking again replaces the expired quote with a fresh one.
	replacement, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, SectionID: p4SectionB, StudentAccountID: studentID, Now: late,
	})
	if err != nil || replacement.ID == request.ID || !replacement.Created {
		t.Fatalf("replacement = %+v, %v", replacement, err)
	}
	if err := pool.QueryRow(ctx, `SELECT state FROM purchase_requests WHERE id = $1::uuid`, request.ID).Scan(&state); err != nil || state != "CANCELLED" {
		t.Fatalf("expired request state = %s, %v", state, err)
	}
}

// The HTTP surface: a Student asks for a Section and reads their quote; an
// Admin confirms with or without an explicit amount.
func TestV3SectionCommerceRoutes(t *testing.T) {
	ts, pool, adminID, _, courseID, adminToken, studentToken := setupAdminAccessAPIServer(t)
	ctx := context.Background()
	p4PublishSectionedCourse(t, ctx, pool, courseID, adminID)
	client := ts.Client()
	post := func(path, token string, body any) (int, map[string]any) {
		t.Helper()
		var payload []byte
		if body != nil {
			payload, _ = json.Marshal(body)
		}
		response := purchaseFlowRequest(t, client, ts.URL+path, token, "https://gradex.example", payload)
		defer response.Body.Close()
		raw, _ := io.ReadAll(response.Body)
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return response.StatusCode, out
	}

	if status, body := post("/api/v1/me/purchase-requests", studentToken, map[string]any{"section_id": p4SectionA}); status != http.StatusUnprocessableEntity {
		t.Fatalf("section without course = %d %v", status, body)
	}
	if status, body := post("/api/v1/me/purchase-requests", studentToken, map[string]any{"course_id": courseID, "section_id": p4SectionC}); status != http.StatusNotFound {
		t.Fatalf("unlisted section = %d %v", status, body)
	}
	status, created := post("/api/v1/me/purchase-requests", studentToken, map[string]any{"course_id": courseID, "section_id": p4SectionA})
	if status != http.StatusCreated || created["target_kind"] != "SECTION" || created["section_title"] != "Processes" ||
		created["price_minor_units"] != float64(12000) || created["quote_expires_at"] == nil {
		t.Fatalf("section request = %d %v", status, created)
	}
	if status, body := post("/api/v1/me/purchase-requests", studentToken, map[string]any{"course_id": courseID}); status != http.StatusConflict || body["code"] == nil {
		t.Fatalf("course request while section pending = %d %v", status, body)
	}

	request, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/me/purchase-quote?course_id="+courseID, nil)
	request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: studentToken, Secure: true})
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(response.Body)
	response.Body.Close()
	var quote access.CoursePurchaseQuote
	if response.StatusCode != http.StatusOK || json.Unmarshal(raw, &quote) != nil || len(quote.Pending) != 1 ||
		!quote.Sections[0].Pending || quote.GrossMinorUnits == nil || *quote.GrossMinorUnits != 30000 {
		t.Fatalf("quote = %d %s", response.StatusCode, raw)
	}

	var requestID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM purchase_requests WHERE target_kind = 'SECTION'`).Scan(&requestID); err != nil {
		t.Fatal(err)
	}
	confirmPath := "/api/v1/admin/purchase-requests/" + requestID + "/confirm-payment"
	if status, body := post(confirmPath, adminToken, map[string]any{"amount_received_minor_units": 10000}); status != http.StatusUnprocessableEntity {
		t.Fatalf("different amount without note = %d %v", status, body)
	}
	if status, body := post(confirmPath, adminToken, map[string]any{"unexpected": true}); status != http.StatusUnprocessableEntity && status != http.StatusBadRequest {
		t.Fatalf("unknown confirm field = %d %v", status, body)
	}
	status, confirmed := post(confirmPath, adminToken, nil)
	grant, _ := confirmed["course_grant"].(map[string]any)
	if status != http.StatusOK || grant["section_id"] != p4SectionA {
		t.Fatalf("confirm = %d %v", status, confirmed)
	}
}

// Review follow-ups on D-119 items 4–5: a repeated Section confirmation
// reports that Section's grant; an Admin's explanation of a different amount
// is audit evidence; a cancelled upgrade releases its credit; the
// confirmation path itself refuses credit already spent; a revoked Section
// purchase is no longer credit; and a recorded amount is bounded.
func TestV3SectionCreditEdges(t *testing.T) {
	_, pool, adminID, studentID, courseID, _, _ := setupAdminAccessAPIServer(t)
	ctx := context.Background()
	p4PublishSectionedCourse(t, ctx, pool, courseID, adminID)
	repo := p4Repository(t, pool)
	now := time.Now().UTC()

	section, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, SectionID: p4SectionA, StudentAccountID: studentID, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	tooMuch := access.MaxAmountReceivedMinorUnits + 1
	if _, err := p4Confirm(ctx, repo, section.ID, adminID, now, &tooMuch, "typo"); !errors.Is(err, access.ErrAmountReceivedInvalid) {
		t.Fatalf("unbounded amount error = %v, want ErrAmountReceivedInvalid", err)
	}
	received := int64(10000)
	first, err := p4Confirm(ctx, repo, section.ID, adminID, now, &received, "paid 10 of 12 by agreement")
	if err != nil || first.CourseGrant == nil || first.CourseGrant.SectionID == nil || *first.CourseGrant.SectionID != p4SectionA {
		t.Fatalf("section confirm = %+v, %v", first, err)
	}
	var note string
	if err := pool.QueryRow(ctx, `
		SELECT metadata->>'amount_received_note' FROM audit_events
		 WHERE action = 'PURCHASE_REQUEST_PAYMENT_CONFIRMED' AND target_id = $1`, section.ID).Scan(&note); err != nil || note != "paid 10 of 12 by agreement" {
		t.Fatalf("confirmation audit note = %q, %v", note, err)
	}
	again, err := p4Confirm(ctx, repo, section.ID, adminID, now, nil, "")
	if err != nil || again.CourseGrant == nil || again.CourseGrant.EntitlementID != first.CourseGrant.EntitlementID ||
		again.CourseGrant.SectionID == nil || *again.CourseGrant.SectionID != p4SectionA {
		t.Fatalf("repeated section confirm = %+v, %v; want the same Section grant", again, err)
	}

	// Cancelling the upgrade leaves its credit unspent and quotable again.
	upgrade, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, StudentAccountID: studentID, Now: now,
	})
	if err != nil || upgrade.CreditMinorUnits != 10000 {
		t.Fatalf("upgrade = %+v, %v", upgrade, err)
	}
	if _, err := repo.CancelPurchaseRequest(ctx, access.CancelPurchaseRequestParams{
		PurchaseRequestID: upgrade.ID, AdminAccountID: adminID, Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	var cancelledCredit int64
	if err := pool.QueryRow(ctx, `
		SELECT (metadata->>'credit_minor_units')::bigint FROM audit_events
		 WHERE action = 'PURCHASE_REQUEST_CANCELLED' AND target_id = $1`, upgrade.ID).Scan(&cancelledCredit); err != nil || cancelledCredit != 10000 {
		t.Fatalf("cancellation audit credit = %d, %v", cancelledCredit, err)
	}
	quote, err := repo.QuoteStudentCoursePurchase(ctx, studentID, courseID, now)
	if err != nil || quote.CreditMinorUnits != 10000 {
		t.Fatalf("quote after cancelled upgrade = %+v, %v", quote, err)
	}

	// A credit line spent elsewhere is refused by the confirmation itself, and
	// the refusal writes nothing.
	second, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, StudentAccountID: studentID, Now: now,
	})
	if err != nil || second.CreditMinorUnits != 10000 {
		t.Fatalf("second upgrade = %+v, %v", second, err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO purchase_credit_consumptions (source_purchase_request_id, consumed_by_purchase_request_id, amount_minor_units)
		VALUES ($1::uuid, $2::uuid, 10000)`, section.ID, upgrade.ID); err != nil {
		t.Fatalf("spending the line elsewhere: %v", err)
	}
	if _, err := p4Confirm(ctx, repo, second.ID, adminID, now, nil, ""); !errors.Is(err, access.ErrCreditAlreadyConsumed) {
		t.Fatalf("confirming spent credit error = %v, want ErrCreditAlreadyConsumed", err)
	}
	var state string
	var courseGrants int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT state FROM purchase_requests WHERE id = $1::uuid),
		       (SELECT count(*) FROM entitlements WHERE student_account_id = $2::uuid AND course_id = $3::uuid AND scope_kind = 'COURSE')`,
		second.ID, studentID, courseID).Scan(&state, &courseGrants); err != nil || state != "WAITING_PAYMENT" || courseGrants != 0 {
		t.Fatalf("after refused confirmation: state %s, course grants %d, %v", state, courseGrants, err)
	}

	// Revoking a Section purchase's own grant removes it from credit.
	other, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, SectionID: p4SectionB, StudentAccountID: p4OtherStudent, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	granted, err := p4Confirm(ctx, repo, other.ID, adminID, now, nil, "")
	if err != nil || granted.CourseGrant == nil {
		t.Fatalf("other section confirm = %+v, %v", granted, err)
	}
	quote, err = repo.QuoteStudentCoursePurchase(ctx, p4OtherStudent, courseID, now)
	if err != nil || quote.CreditMinorUnits != 15000 {
		t.Fatalf("quote before revocation = %+v, %v", quote, err)
	}
	quoted, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, StudentAccountID: p4OtherStudent, Now: now,
	})
	if err != nil || quoted.CreditMinorUnits != 15000 {
		t.Fatalf("upgrade quoted before revocation = %+v, %v", quoted, err)
	}
	var revision int64
	if err := pool.QueryRow(ctx, `SELECT revision FROM entitlements WHERE id = $1::uuid`, granted.CourseGrant.EntitlementID).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.RevokeEntitlement(ctx, access.RevokeEntitlementParams{
		EntitlementID: granted.CourseGrant.EntitlementID, AdminAccountID: adminID, ActorDescriptor: adminID,
		Reason: "payment reversed", ExpectedRevision: revision, Now: now,
	}); err != nil {
		t.Fatalf("revoking: %v", err)
	}
	quote, err = repo.QuoteStudentCoursePurchase(ctx, p4OtherStudent, courseID, now)
	if err != nil || quote.CreditMinorUnits != 0 {
		t.Fatalf("quote after revocation = %+v, %v; want no credit", quote, err)
	}
	// A quote taken before the revocation cannot spend the revoked credit.
	if _, err := p4Confirm(ctx, repo, quoted.ID, adminID, now, nil, ""); !errors.Is(err, access.ErrCreditAlreadyConsumed) {
		t.Fatalf("confirming a quote on revoked credit error = %v, want ErrCreditAlreadyConsumed", err)
	}
	if _, err := repo.CancelPurchaseRequest(ctx, access.CancelPurchaseRequestParams{
		PurchaseRequestID: quoted.ID, AdminAccountID: adminID, Now: now,
	}); err != nil {
		t.Fatal(err)
	}

	// A listed Section whose price later drops to zero cannot be requested.
	if _, err := pool.Exec(ctx, `
		INSERT INTO course_price_changes (course_id, section_id, new_value_minor_units, changed_by_account_id, reason)
		VALUES ($1::uuid, $2::uuid, 0, $3::uuid, 'free now')`, courseID, p4SectionC, p4InstructorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE course_section_identities SET listed_for_sale = true WHERE id = $1::uuid`, p4SectionC); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
		CourseID: courseID, SectionID: p4SectionC, StudentAccountID: p4OtherStudent, Now: now,
	}); !errors.Is(err, access.ErrSectionNotPurchasable) {
		t.Fatalf("zero-priced listed section request error = %v, want ErrSectionNotPurchasable", err)
	}
}

// D-119: a buyer after an archive never gets the archived Lesson, so a Section
// whose every Lesson is archived has nothing a new buyer could open. It is not
// quoted, and a quote taken before the archive is refused at confirmation for
// an Admin to cancel, rather than granting an Entitlement that opens nothing.
func TestV3SectionWithOnlyArchivedLessonsIsNotSold(t *testing.T) {
	_, pool, adminID, studentID, courseID, _, _ := setupAdminAccessAPIServer(t)
	ctx := context.Background()
	p4PublishSectionedCourse(t, ctx, pool, courseID, adminID)
	repo := p4Repository(t, pool)
	now := time.Now().UTC()
	archiveSection := func(sectionID string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE course_lesson_identities SET retired_at = now() WHERE section_identity_id = $1::uuid`, sectionID); err != nil {
			t.Fatal(err)
		}
	}
	create := func(sectionID, student string) (access.PurchaseRequest, error) {
		return repo.CreateStudentPurchaseRequest(ctx, access.CreateStudentPurchaseRequestParams{
			CourseID: courseID, SectionID: sectionID, StudentAccountID: student, Now: now,
		})
	}

	archiveSection(p4SectionB)
	if _, err := create(p4SectionB, studentID); !errors.Is(err, access.ErrSectionNotPurchasable) {
		t.Fatalf("all-archived section request error = %v, want ErrSectionNotPurchasable", err)
	}

	request, err := create(p4SectionA, p4OtherStudent)
	if err != nil {
		t.Fatalf("section A request: %v", err)
	}
	archiveSection(p4SectionA)
	received := request.PriceMinorUnits
	if _, err := p4Confirm(ctx, repo, request.ID, adminID, now, &received, ""); !errors.Is(err, access.ErrSectionNotPurchasable) {
		t.Fatalf("confirming a quote for an all-archived section = %v, want ErrSectionNotPurchasable", err)
	}
	var entitlements int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM entitlements WHERE student_account_id = $1::uuid`, p4OtherStudent).Scan(&entitlements); err != nil || entitlements != 0 {
		t.Fatalf("entitlements after the refused confirmation = %d (err=%v), want 0", entitlements, err)
	}
}
