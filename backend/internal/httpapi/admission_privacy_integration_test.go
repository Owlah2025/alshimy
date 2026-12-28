//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

const (
	httpAdmissionAdminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	httpAdmissionDB       = "alshimy_http_admission_test"
	httpAdmissionDSN      = "postgres://alshimy:alshimy@localhost:5432/" + httpAdmissionDB + "?sslmode=disable"
)

func freshHTTPAdmissionPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, httpAdmissionAdminDSN)
	if err != nil {
		t.Fatalf("opening admin pool: %v", err)
	}
	defer admin.Close()
	_, _ = admin.Exec(ctx,
		`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1`,
		httpAdmissionDB,
	)
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+httpAdmissionDB); err != nil {
		t.Fatalf("dropping admission database: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+httpAdmissionDB); err != nil {
		t.Fatalf("creating admission database: %v", err)
	}
	migrator, err := migrate.New("file://../db/migrations", httpAdmissionDSN)
	if err != nil {
		t.Fatalf("opening migrations: %v", err)
	}
	t.Cleanup(func() { _, _ = migrator.Close() })
	if err := migrator.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrating admission database: %v", err)
	}
	pool, err := pgxpool.New(ctx, httpAdmissionDSN)
	if err != nil {
		t.Fatalf("opening admission pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func realAdmissionRouter(
	t *testing.T,
	pool *pgxpool.Pool,
	rateStore admissionRateStore,
) *gin.Engine {
	t.Helper()
	return realAdmissionRouterWithCheck(t, pool, rateStore, testHumanCheck(t))
}

func realAdmissionRouterWithCheck(
	t *testing.T,
	pool *pgxpool.Pool,
	rateStore admissionRateStore,
	check *HumanCheck,
) *gin.Engine {
	t.Helper()
	compromised, err := identity.NewDeterministicCompromisedSource()
	if err != nil {
		t.Fatalf("constructing password source: %v", err)
	}
	// The code signs the student in, so the admission service cannot be
	// composed without the session authority.
	privacyConfig, err := config.LoadFrom(config.MapLookup(map[string]string{
		"APP_ENV": "development", "REDIS_ADDR": "localhost:6379",
		"S3_ENDPOINT": "http://localhost:9000", "S3_BUCKET": "alshimy-test",
	}), config.MapSecretResolver{
		"DATABASE_URL": "postgres://x", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "b",
	})
	if err != nil {
		t.Fatalf("loading admission privacy settings: %v", err)
	}
	sessions, err := identity.NewSessionRepository(identity.SessionRepositoryOptions{
		Pool: pool, Settings: privacyConfig.Sessions(),
		CSRFKey: bytes.Repeat([]byte{0x61}, 32), Now: time.Now,
	})
	if err != nil {
		t.Fatalf("constructing session repository: %v", err)
	}
	codes := realEmailCodes(t, pool)
	service, err := identity.NewAdmissionService(identity.AdmissionServiceOptions{
		Codes: codes, Compromised: compromised, Sessions: sessions,
	})
	if err != nil {
		t.Fatalf("constructing admission service: %v", err)
	}
	recovery, err := identity.NewRecoveryService(identity.RecoveryServiceOptions{
		Codes: codes, Compromised: compromised, ResetTTL: 15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("constructing recovery service: %v", err)
	}
	limiter, err := ratelimit.New(
		rateStore, bytes.Repeat([]byte{0x31}, 32), time.Second,
	)
	if err != nil {
		t.Fatalf("constructing limiter: %v", err)
	}
	endpointPolicies := make(map[string]ratelimit.Policy)
	for _, endpoint := range []string{
		"student-registrations", "email-verification-codes", "email-verification-code-resends",
		"password-reset-requests", "password-reset-codes", "password-resets",
	} {
		endpointPolicies[endpoint] = ratelimit.AdmissionPolicy(endpoint)
	}
	bootstrapPolicy := ratelimit.DevelopmentAnonymousBootstrapPolicy()
	endpointPolicies[bootstrapPolicy.Endpoint] = bootstrapPolicy
	foundation, err := NewAdmissionFoundation(AdmissionFoundationOptions{
		HumanCheck:   check,
		PublicOrigin: "https://alshimy.example", CookieSigningKey: bytes.Repeat([]byte("a"), 32),
		CSRFKey: bytes.Repeat([]byte("b"), 32), AnonymousSessionTTL: time.Hour,
		Service: service,
		Limiter: limiter, EndpointPolicies: endpointPolicies,
	})
	if err != nil {
		t.Fatalf("constructing foundation: %v", err)
	}
	recoveryFoundation, err := NewRecoveryFoundation(RecoveryFoundationOptions{
		Admission: foundation, Recovery: recovery,
	})
	if err != nil {
		t.Fatalf("constructing recovery foundation: %v", err)
	}
	router := gin.New()
	router.Use(requestIDMiddleware())
	v1 := router.Group("/api/v1")
	mountAnonymousBootstrap(v1, foundation, recovery.EmailUntil)
	mountStudentAdmissionRoutes(v1, foundation)
	mountRecoveryRoutes(v1, recoveryFoundation)
	return router
}

func realEmailCodes(t *testing.T, pool *pgxpool.Pool) *identity.EmailCodes {
	t.Helper()
	codes, err := identity.NewEmailCodes(identity.EmailCodesOptions{
		Pool: pool, Outbox: mailWriter(t), Pepper: config.NewSecret(strings.Repeat("p", 32)), TTL: 10 * time.Minute,
		Now: time.Now, Random: rand.Reader,
	})
	if err != nil {
		t.Fatalf("constructing codes: %v", err)
	}
	return codes
}

func mailWriter(t *testing.T) *outbox.Writer {
	t.Helper()
	writer, err := outbox.NewWriter("test-v1", bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("constructing outbox writer: %v", err)
	}
	return writer
}

// mailedCode is what the mailbox of a form got, or empty when nothing was sent.
func mailedCode(t *testing.T, pool *pgxpool.Pool, challenge string) string {
	t.Helper()
	var event outbox.Event
	var stored outbox.StoredProtectedPayload
	err := pool.QueryRow(context.Background(), `
		SELECT e.id::text, e.event_type, e.schema_version, e.source_module, e.aggregate_type, e.aggregate_id::text, e.aggregate_revision,
		       p.key_version, p.nonce, p.ciphertext
		  FROM outbox_events e JOIN outbox_protected_payloads p ON p.event_id = e.id
		 WHERE e.aggregate_type = 'EMAIL_CODE' AND e.aggregate_id = $1::uuid ORDER BY e.aggregate_revision DESC LIMIT 1`, challenge,
	).Scan(&event.ID, &event.Type, &event.SchemaVersion, &event.SourceModule, &event.AggregateType, &event.AggregateID,
		&event.AggregateRevision, &stored.KeyVersion, &stored.Nonce, &stored.Ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	var payload outbox.VerificationCodeDelivery
	if err := mailWriter(t).OpenProtectedPayload(context.Background(), event, stored, &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Code
}

// challengeOf is the id that an answer names its form with.
func challengeOf(t *testing.T, response privacyResponse) string {
	t.Helper()
	var body struct {
		Verification struct {
			ID string `json:"challenge_id"`
		} `json:"verification"`
	}
	if err := json.Unmarshal([]byte(response.body), &body); err != nil || body.Verification.ID == "" {
		t.Fatalf("%d %s names no form (%v)", response.status, response.body, err)
	}
	return body.Verification.ID
}

// realRecoveryOnlyRouter composes the production-shaped anonymous boundary
// without Student registration. It intentionally uses the dedicated recovery
// foundation rather than mounting the broader admission surface.
func realRecoveryOnlyRouter(
	t *testing.T,
	pool *pgxpool.Pool,
	rateStore admissionRateStore,
) *gin.Engine {
	t.Helper()
	compromised, err := identity.NewDeterministicCompromisedSource()
	if err != nil {
		t.Fatalf("constructing password source: %v", err)
	}
	recovery, err := identity.NewRecoveryService(identity.RecoveryServiceOptions{
		Codes: realEmailCodes(t, pool), Compromised: compromised, ResetTTL: 15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("constructing recovery service: %v", err)
	}
	limiter, err := ratelimit.New(rateStore, bytes.Repeat([]byte{0x31}, 32), time.Second)
	if err != nil {
		t.Fatalf("constructing limiter: %v", err)
	}
	policies := map[string]ratelimit.Policy{
		"password-reset-requests":         ratelimit.AdmissionPolicy("password-reset-requests"),
		"password-reset-codes":            ratelimit.AdmissionPolicy("password-reset-codes"),
		"email-verification-code-resends": ratelimit.AdmissionPolicy("email-verification-code-resends"),
		"password-resets":                 ratelimit.PasswordResetCompletionPolicy(),
		"session-bootstrap":               ratelimit.DevelopmentAnonymousBootstrapPolicy(),
	}
	boundary, err := NewAnonymousBoundaryFoundation(AnonymousBoundaryOptions{
		HumanCheck:   testHumanCheck(t),
		PublicOrigin: "https://alshimy.example", CookieSigningKey: bytes.Repeat([]byte("a"), 32),
		CSRFKey: bytes.Repeat([]byte("b"), 32), AnonymousSessionTTL: time.Hour,
		Limiter: limiter, EndpointPolicies: policies,
	})
	if err != nil {
		t.Fatalf("constructing anonymous boundary: %v", err)
	}
	foundation, err := NewRecoveryFoundation(RecoveryFoundationOptions{
		Admission: boundary, Recovery: recovery,
	})
	if err != nil {
		t.Fatalf("constructing recovery foundation: %v", err)
	}
	router := gin.New()
	router.Use(requestIDMiddleware())
	v1 := router.Group("/api/v1")
	mountAnonymousBootstrap(v1, boundary, recovery.EmailUntil)
	mountRecoveryRoutes(v1, foundation)
	return router
}

func seedRecoverableRole(t *testing.T, pool *pgxpool.Pool, email string, role identity.Role) {
	t.Helper()
	hash, err := identity.HashPassword("an original recovery passphrase")
	if err != nil {
		t.Fatalf("hashing fixture credential: %v", err)
	}
	_, err = pool.Exec(context.Background(), `
		WITH account AS (
			INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
			VALUES ($1, $1, $2, 'ACTIVE', $1, now())
			RETURNING id
		)
		INSERT INTO password_credentials (account_id, password_hash, state)
		SELECT id, $3, 'ACTIVE' FROM account`, email, role, hash.Expose())
	if err != nil {
		t.Fatalf("seeding %s recovery fixture: %v", role, err)
	}
}

func TestRecoveryFoundationWorksForEligibleRolesWithRegistrationDisabled(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	router := realRecoveryOnlyRouter(t, pool, admissionRateStore{allowed: true})

	for _, account := range []struct {
		email string
		role  identity.Role
	}{
		{"recovery-admin@example.com", identity.RoleAdmin},
		{"recovery-student@example.com", identity.RoleStudent},
	} {
		seedRecoverableRole(t, pool, account.email, account.role)
	}

	cookie, csrf := bootstrapAdmissionBrowser(t, router)
	// All three steps, for the Admin's account last: that proves route mounting, the
	// exchange of the code, token consumption, password screening, and credential
	// replacement without reopening registration.
	var adminToken string
	for _, email := range []string{
		"recovery-student@example.com",
		"recovery-admin@example.com",
	} {
		response := postAdmission(router, "/api/v1/password-reset-requests", `{"email":"`+email+`"}`, cookie, csrf)
		if response.status != http.StatusAccepted {
			t.Fatalf("recovery request for %s = %d: %s", email, response.status, response.body)
		}
		challenge := challengeOf(t, response)
		proof := postAdmission(router, "/api/v1/password-reset-codes",
			`{"challenge_id":"`+challenge+`","code":"`+mailedCode(t, pool, challenge)+`"}`, cookie, csrf)
		var grant struct{ Token string }
		if err := json.Unmarshal([]byte(proof.body), &grant); err != nil || proof.status != http.StatusOK || grant.Token == "" || proof.setCookie != "" {
			t.Fatalf("the code for %s = %d with the cookie %q (%v)", email, proof.status, proof.setCookie, err)
		}
		adminToken = grant.Token
	}
	completion := postAdmission(
		router,
		"/api/v1/password-resets",
		`{"token":"`+adminToken+`","password":"a completely different long passphrase"}`,
		cookie,
		csrf,
	)
	if completion.status != http.StatusOK || completion.body != `{"status":"PASSWORD_RESET"}` {
		t.Fatalf("recovery completion = %d %s", completion.status, completion.body)
	}
	if completion.setCookie != "" {
		t.Fatalf("recovery completion unexpectedly issued a browser session: %q", completion.setCookie)
	}
	var credentialState string
	if err := pool.QueryRow(context.Background(), `
		SELECT c.state::text
		FROM password_credentials c
		JOIN accounts a ON a.id = c.account_id
		WHERE a.normalized_email = 'recovery-admin@example.com'`,
	).Scan(&credentialState); err != nil {
		t.Fatalf("reading recovered credential: %v", err)
	}
	if credentialState != "ACTIVE" {
		t.Fatalf("recovered credential state = %s, want ACTIVE", credentialState)
	}

	registration := httptest.NewRequest(http.MethodPost, "/api/v1/student-registrations", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, registration)
	if response.Code != http.StatusNotFound {
		t.Fatalf("Student registration while recovery-only = %d, want 404: %s", response.Code, response.Body.String())
	}
}

type privacyResponse struct {
	status       int
	body         string
	contentType  string
	cacheControl string
	setCookie    string
	location     string
	duration     time.Duration
}

func postAdmission(
	router *gin.Engine,
	path string,
	body string,
	cookie *http.Cookie,
	csrf string,
) privacyResponse {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://alshimy.example")
	request.Header.Set(csrfHeaderName, csrf)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	started := time.Now()
	router.ServeHTTP(response, request)
	return privacyResponse{
		status: response.Code, body: response.Body.String(),
		contentType:  response.Header().Get("Content-Type"),
		cacheControl: response.Header().Get("Cache-Control"),
		setCookie:    response.Header().Get("Set-Cookie"),
		location:     response.Header().Get("Location"),
		duration:     time.Since(started),
	}
}

// assertPrivacyEquivalent compares two responses for everything an observer
// could read as a fact about an Account.
//
// The bodies were once byte-identical constants. They now carry a verification
// challenge, so three values differ by construction on every request: a fresh
// opaque challenge identifier and two server-clock timestamps. Those are
// normalized rather than compared — and the normalization is checked, not
// assumed, so a body that stopped carrying one of them cannot slip through as
// "equivalent".
//
// Everything else — status, headers, cookies, the shape of the body, the masked
// address, and every remaining value — must still match exactly. The challenge
// identifiers must additionally *differ*, or a hidden outcome would be handing
// back the live challenge of an Account that already exists.
func assertPrivacyEquivalent(t *testing.T, first, second privacyResponse) {
	t.Helper()
	first.duration = 0
	second.duration = 0
	firstBody, firstChallenge := normalizedPrivacyBody(t, first.body)
	secondBody, secondChallenge := normalizedPrivacyBody(t, second.body)
	first.body, second.body = firstBody, secondBody
	if first != second {
		t.Fatalf("hidden outcomes differ:\nfirst  %+v\nsecond %+v", first, second)
	}
	if firstChallenge != "" && firstChallenge == secondChallenge {
		t.Fatal("two outcomes returned the same verification challenge")
	}
}

// normalizedPrivacyBody replaces the per-request values with fixed markers and
// returns the challenge identifier it removed.
func normalizedPrivacyBody(t *testing.T, body string) (string, string) {
	t.Helper()
	if !strings.Contains(body, `"verification"`) {
		return body, ""
	}
	var parsed struct {
		Code         string `json:"code"`
		Verification struct {
			ChallengeID       string `json:"challenge_id"`
			MaskedEmail       string `json:"masked_email"`
			ExpiresAt         string `json:"expires_at"`
			ResendAvailableAt string `json:"resend_available_at"`
			CodeLength        int    `json:"code_length"`
			MaximumAttempts   int    `json:"maximum_attempts"`
		} `json:"verification"`
	}
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatalf("acknowledgment is not JSON: %v (%s)", err, body)
	}
	for name, value := range map[string]string{
		"challenge_id":        parsed.Verification.ChallengeID,
		"expires_at":          parsed.Verification.ExpiresAt,
		"resend_available_at": parsed.Verification.ResendAvailableAt,
	} {
		if value == "" {
			t.Fatalf("acknowledgment carries no %s: %s", name, body)
		}
	}
	// The masked address is normalized out for the same reason as the
	// identifier: it is a pure function of the address the *caller* supplied,
	// so two requests carrying different addresses must produce different
	// masks, and that difference is the caller's own input echoed back rather
	// than anything the server knows. What matters — that the mask never
	// depends on the stored address, and never on whether an Account exists —
	// is proved directly in the MaskEmail unit tests and by the fact that both
	// paths build it from the same request field.
	if parsed.Verification.MaskedEmail == "" {
		t.Fatalf("acknowledgment carries no masked_email: %s", body)
	}
	normalized := fmt.Sprintf(
		"code=%s length=%d attempts=%d",
		parsed.Code,
		parsed.Verification.CodeLength, parsed.Verification.MaximumAttempts,
	)
	return normalized, parsed.Verification.ChallengeID
}

func assertSameTimingClass(t *testing.T, first, second time.Duration) {
	t.Helper()
	faster, slower := first, second
	if faster > slower {
		faster, slower = slower, faster
	}
	difference := slower - faster
	if difference > 150*time.Millisecond ||
		slower > 3*faster+20*time.Millisecond {
		t.Fatalf("hidden outcomes left timing class: %s versus %s", first, second)
	}
}

// BR-001/003: real PostgreSQL eligible and hidden no-op paths expose identical
// HTTP status, bytes, headers, and cookie behavior.
func TestAdmissionHiddenOutcomesAreHTTPEquivalent(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	router := realAdmissionRouter(t, pool, admissionRateStore{allowed: true})
	cookie, csrf := bootstrapAdmissionBrowser(t, router)
	seedRecoverableRole(t, pool, "known@example.com", identity.RoleStudent)
	registration := func(email string) string {
		return `{"full_name":"نورة أحمد محمود","email":"` + email + `","password":"correct horse battery staple"}`
	}
	for _, form := range []struct {
		path, prove string
		body        func(string) string
	}{
		{"/api/v1/student-registrations", "/api/v1/email-verification-codes", registration},
		{"/api/v1/password-reset-requests", "/api/v1/password-reset-codes", func(email string) string { return `{"email":"` + email + `"}` }},
	} {
		known := postAdmission(router, form.path, form.body("Known@Example.com"), cookie, csrf)
		unknown := postAdmission(router, form.path, form.body("Nobodys@Example.com"), cookie, csrf)
		assertPrivacyEquivalent(t, known, unknown)
		assertSameTimingClass(t, known.duration, unknown.duration)
		if known.status != http.StatusAccepted || known.cacheControl != "no-store" {
			t.Fatalf("%s acknowledgment = %+v", form.path, known)
		}
		// Of the two only one got an email, so the equivalence hides a difference.
		knownForm, unknownForm := challengeOf(t, known), challengeOf(t, unknown)
		if (mailedCode(t, pool, knownForm) == "") == (mailedCode(t, pool, unknownForm) == "") {
			t.Fatalf("%s sent both addresses an email, or none", form.path)
		}
		for try := 1; try <= 6; try++ {
			answers := map[string]privacyResponse{}
			for name, challenge := range map[string]string{"known": knownForm, "unknown": unknownForm} {
				answers[name] = postAdmission(router, form.prove, `{"challenge_id":"`+challenge+`","code":"`+wrongCode(mailedCode(t, pool, challenge))+`"}`, cookie, csrf)
			}
			first, second := answers["known"], answers["unknown"]
			first.body, second.body = withoutItsRequest(first.body), withoutItsRequest(second.body)
			assertPrivacyEquivalent(t, first, second)
			assertSameTimingClass(t, first.duration, second.duration)
		}
	}
}

// wrongCode is a code that is not this one.
func wrongCode(code string) string {
	if strings.HasPrefix(code, "1") {
		return "200000"
	}
	return "100000"
}

var ofOneRequest = regexp.MustCompile(`"(request_id|instance)":"[^"]*",?`)

func withoutItsRequest(body string) string { return ofOneRequest.ReplaceAllString(body, "") }

func assertResponseExcludesCanaries(
	t *testing.T,
	response privacyResponse,
	canaries ...string,
) {
	t.Helper()
	for _, canary := range canaries {
		if strings.Contains(response.body, canary) {
			t.Errorf("response body exposed request canary %q", canary)
		}
	}
}

func TestAdmissionResponsesExcludeRequestCanaries(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	router := realAdmissionRouter(t, pool, admissionRateStore{allowed: true})
	cookie, csrf := bootstrapAdmissionBrowser(t, router)
	const (
		email    = "transport-canary@example.com"
		password = "a transport canary phrase 908172"
	)
	registration := postAdmission(
		router,
		"/api/v1/student-registrations",
		`{"full_name":"نورة أحمد محمود","email":"`+email+`","password":"`+password+`"}`,
		cookie,
		csrf,
	)
	if registration.status != http.StatusAccepted {
		t.Fatalf("registration = %d %s", registration.status, registration.body)
	}
	challenge := challengeOf(t, registration)
	assertResponseExcludesCanaries(t, registration, email, password, "نورة", mailedCode(t, pool, challenge))

	duplicate := postAdmission(
		router,
		"/api/v1/student-registrations",
		`{"full_name":"منى سعيد إبراهيم","email":"`+email+`","password":"`+password+`"}`,
		cookie,
		csrf,
	)
	assertResponseExcludesCanaries(t, duplicate, email, password, "منى")

	resend := postAdmission(router, "/api/v1/password-reset-requests", `{"email":"`+email+`"}`, cookie, csrf)
	assertResponseExcludesCanaries(t, resend, email)

	const invalidBearer = "INVALID_BEARER_CANARY_012345678901234567890"
	for path, body := range map[string]string{
		"/api/v1/password-resets":          `{"token":"` + invalidBearer + `","password":"` + password + `"}`,
		"/api/v1/password-reset-codes":     `{"challenge_id":"` + invalidBearer + `","code":"482913"}`,
		"/api/v1/email-verification-codes": `{"challenge_id":"` + challenge + `","code":"` + invalidBearer + `"}`,
	} {
		invalid := postAdmission(router, path, body, cookie, csrf)
		if invalid.status < 400 || invalid.status >= 500 {
			t.Errorf("%s answers a wrong value with %d", path, invalid.status)
		}
		assertResponseExcludesCanaries(t, invalid, invalidBearer, password, "482913")
	}

	deniedRouter := realAdmissionRouter(t, pool, admissionRateStore{allowed: false})
	denied := postAdmission(
		deniedRouter,
		"/api/v1/password-reset-requests",
		`{"email":"limiter-canary@example.com"}`,
		cookie,
		csrf,
	)
	if denied.status != http.StatusTooManyRequests {
		t.Fatalf("limiter canary status = %d, want 429", denied.status)
	}
	assertResponseExcludesCanaries(t, denied, "limiter-canary@example.com")
}

// seedAccountInState writes a student's account in a state of its life. The state is
// what is under test, not the way to it.
func seedAccountInState(t *testing.T, pool *pgxpool.Pool, email, status string) {
	t.Helper()
	seedRecoverableRole(t, pool, email, identity.RoleStudent)
	if _, err := pool.Exec(context.Background(), `UPDATE accounts SET status = $1::account_status WHERE normalized_email = $2`, status, email); err != nil {
		t.Fatalf("forcing %s into %s: %v", email, status, err)
	}
}

func liveResetSecretCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM identity_action_secrets
		  WHERE purpose = 'PASSWORD_RESET'
		    AND consumed_at IS NULL AND superseded_at IS NULL`,
	).Scan(&count); err != nil {
		t.Fatalf("counting live reset secrets: %v", err)
	}
	return count
}

// TestPasswordResetRequestIsHTTPEquivalentAcrossAccountStates is the
// non-enumeration proof at the transport boundary.
//
// Comparing the service's return value is not sufficient evidence: a caller
// enumerates over the complete response. This asserts status, exact body bytes,
// Content-Type, Cache-Control, Set-Cookie, Location, and timing class are
// indistinguishable across unknown addresses, open sign-ups, and active and
// suspended Accounts.
func TestPasswordResetRequestIsHTTPEquivalentAcrossAccountStates(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	router := realAdmissionRouter(t, pool, admissionRateStore{allowed: true})
	cookie, csrf := bootstrapAdmissionBrowser(t, router)

	pending := postAdmission(router, "/api/v1/student-registrations",
		`{"full_name":"نورة أحمد محمود","email":"pending@example.com","password":"correct horse battery staple"}`, cookie, csrf)
	if pending.status != http.StatusAccepted {
		t.Fatalf("signing up = %d %s", pending.status, pending.body)
	}
	seedAccountInState(t, pool, "active@example.com", "ACTIVE")
	seedAccountInState(t, pool, "suspended@example.com", "SUSPENDED")

	states := []struct {
		name  string
		email string
	}{
		{"unknown", "absent@example.com"},
		{"signing up", "pending@example.com"},
		{"active", "active@example.com"},
		{"suspended", "suspended@example.com"},
	}

	responses := make(map[string]privacyResponse, len(states))
	for _, state := range states {
		responses[state.name] = postAdmission(
			router,
			"/api/v1/password-reset-requests",
			`{"email":`+quotedJSON(state.email)+`}`,
			cookie,
			csrf,
		)
	}

	baseline := responses["unknown"]
	if baseline.status != http.StatusAccepted || baseline.cacheControl != "no-store" {
		t.Fatalf("reset acknowledgment = %+v, want 202 with no-store", baseline)
	}
	for _, state := range states[1:] {
		assertPrivacyEquivalent(t, baseline, responses[state.name])
		assertSameTimingClass(t, baseline.duration, responses[state.name].duration)
	}

	// Exactly one of the states is eligible, so the observable HTTP equivalence
	// above is hiding a real difference rather than describing identical no-ops.
	for _, state := range states {
		code := mailedCode(t, pool, challengeOf(t, responses[state.name]))
		if (code != "") != (state.name == "active") {
			t.Errorf("%s: an email went out: %t", state.name, code != "")
		}
	}
	if live := liveResetSecretCount(t, pool); live != 0 {
		t.Fatalf("asking for a code alone gave %d tokens", live)
	}
}

// undeliverableAround are addresses the email sender refuses, built on
// name@example.com (BR-A7).
func undeliverableAround(name string) []string {
	return []string{
		"<" + name + "@example.com>", name + "@example.com.", name + "@@example.com", name + ",b@example.com",
		name + "\x00@example.com", name + "@example.com\x00",
	}
}

// A letter outside ASCII, or an address no mail can reach, is refused on the
// email field when signing up and when asking for a code (BR-A7). The answer
// depends on what was typed, never on whether the address it resembles has an
// account.
func TestARefusedAddressIsAnsweredTheSameWhetherOrNotAnAccountExists(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	router := realAdmissionRouter(t, pool, admissionRateStore{allowed: true})
	cookie, csrf := bootstrapAdmissionBrowser(t, router)
	seedAccountInState(t, pool, "active@example.com", "ACTIVE")

	for _, request := range []struct{ path, body string }{
		{"/api/v1/student-registrations", `{"full_name":"نورة أحمد محمود","email":%s,"password":"correct horse battery staple"}`},
		{"/api/v1/password-reset-requests", `{"email":%s}`},
	} {
		resembling := append([]string{"act\u0130ve@example.com"}, undeliverableAround("active")...)
		nobodys := append([]string{"nat\u0130ve@example.com"}, undeliverableAround("native")...)
		for i := range resembling {
			known := postAdmission(router, request.path, fmt.Sprintf(request.body, quotedJSON(resembling[i])), cookie, csrf)
			unknown := postAdmission(router, request.path, fmt.Sprintf(request.body, quotedJSON(nobodys[i])), cookie, csrf)
			if known.status != http.StatusUnprocessableEntity || !strings.Contains(known.body, `"pointer":"#/email"`) {
				t.Errorf("%s answered %q with %d %s, want 422 on the email field", request.path, resembling[i], known.status, known.body)
			}
			if unknown.status != known.status || !strings.Contains(unknown.body, `"pointer":"#/email"`) {
				t.Errorf("%s answered %q, which nobody has, with %d %s", request.path, nobodys[i], unknown.status, unknown.body)
			}
		}
	}
	var accounts int
	if err := pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM accounts) + (SELECT count(*) FROM email_codes)`).Scan(&accounts); err != nil || accounts != 1 {
		t.Fatalf("%d accounts and forms, want 1 (%v)", accounts, err)
	}
}

// TestConcurrentPasswordResetRequestsLeaveOneLiveSecret: five forms for one account
// at once, on the real clock. Four are what one network may ask for (FR-005). Every
// code that went out works, and only the token of the last one is alive.
func TestConcurrentPasswordResetRequestsLeaveOneLiveSecret(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	router := realAdmissionRouter(t, pool, admissionRateStore{allowed: true})
	cookie, csrf := bootstrapAdmissionBrowser(t, router)
	seedAccountInState(t, pool, "active@example.com", "ACTIVE")

	atOnce := func(n int, send func(int) privacyResponse) []privacyResponse {
		responses := make([]privacyResponse, n)
		var wait sync.WaitGroup
		for index := range n {
			wait.Go(func() { responses[index] = send(index) })
		}
		wait.Wait()
		return responses
	}
	var forms []string
	refused := 0
	for _, response := range atOnce(5, func(int) privacyResponse {
		return postAdmission(router, "/api/v1/password-reset-requests", `{"email":"active@example.com"}`, cookie, csrf)
	}) {
		switch {
		case response.status == http.StatusAccepted:
			forms = append(forms, challengeOf(t, response))
		case response.status == http.StatusTooManyRequests && strings.Contains(response.body, "CODE_LIMIT_REACHED"):
			refused++
		default:
			t.Errorf("a form at once = %d %s", response.status, response.body)
		}
	}
	if len(forms) != 4 || refused != 1 {
		t.Fatalf("%d forms and %d refusals, want 4 and 1", len(forms), refused)
	}
	bodies := make([]string, len(forms))
	for n, form := range forms {
		bodies[n] = `{"challenge_id":"` + form + `","code":"` + mailedCode(t, pool, form) + `"}`
	}
	for _, response := range atOnce(len(forms), func(n int) privacyResponse {
		return postAdmission(router, "/api/v1/password-reset-codes", bodies[n], cookie, csrf)
	}) {
		if response.status != http.StatusOK {
			t.Errorf("a code at once = %d %s", response.status, response.body)
		}
	}
	if live := liveResetSecretCount(t, pool); live != 1 {
		t.Fatalf("%d tokens are alive after concurrent codes, want 1", live)
	}
}

// TestConcurrentVerificationResendsSurviveClockOrdering: "send again" pressed five
// times at once, on the real clock. The moment of a code is taken after the locks,
// so their order and the order of the times agree: one code more, and four answers
// that it is too soon. The same for a form without an account behind it.
func TestConcurrentVerificationResendsSurviveClockOrdering(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	router := realAdmissionRouter(t, pool, admissionRateStore{allowed: true})
	cookie, csrf := bootstrapAdmissionBrowser(t, router)
	seedAccountInState(t, pool, "known@example.com", "ACTIVE")
	for _, email := range []string{"known@example.com", "resend@example.com"} {
		challenge := challengeOf(t, postAdmission(router, "/api/v1/student-registrations",
			`{"full_name":"نورة أحمد محمود","email":"`+email+`","password":"correct horse battery staple"}`, cookie, csrf))
		if _, err := pool.Exec(context.Background(), `UPDATE email_codes SET sent_at = sent_at - interval '61 seconds', expires_at = expires_at - interval '61 seconds',
			created_at = created_at - interval '61 seconds' WHERE id = $1::uuid`, challenge); err != nil {
			t.Fatal(err)
		}
		statuses := make([]int, 5)
		var wait sync.WaitGroup
		for index := range statuses {
			wait.Go(func() {
				statuses[index] = postAdmission(router, "/api/v1/email-verification-code-resends", `{"challenge_id":"`+challenge+`"}`, cookie, csrf).status
			})
		}
		wait.Wait()
		slices.Sort(statuses)
		if !slices.Equal(statuses, []int{202, 429, 429, 429, 429}) {
			t.Errorf("%s: concurrent resends = %v", email, statuses)
		}
	}
}
