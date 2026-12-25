package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
)

type fakeAdmissionService struct {
	registerErr error
	codeErr     error
	grant       identity.SessionGrant
	challenge   identity.VerificationChallenge
	registered  identity.StudentRegistration
}

func (f *fakeAdmissionService) RegisterStudent(_ context.Context, request identity.StudentRegistration) (identity.VerificationChallenge, error) {
	f.registered = request
	return f.challenge, f.registerErr
}

func (f *fakeAdmissionService) VerifyEmailOTP(
	context.Context, string, string, string,
) (identity.SessionGrant, error) {
	return f.grant, f.codeErr
}

// fakeRecoveryService stands in for RecoveryService at the route boundary.
type fakeRecoveryService struct {
	requestErr  error
	codeErr     error
	againErr    error
	completeErr error
	until       *time.Time
	untilErr    error
	challenge   identity.VerificationChallenge
	grant       identity.ResetGrant
	requests    int
	completions int
	networks    []netip.Addr
}

func (f *fakeRecoveryService) RequestPasswordReset(_ context.Context, request identity.PasswordResetRequest) (identity.VerificationChallenge, error) {
	f.requests++
	f.networks = append(f.networks, request.Network)
	return f.challenge, f.requestErr
}

func (f *fakeRecoveryService) ProvePasswordReset(context.Context, string, string, string) (identity.ResetGrant, error) {
	return f.grant, f.codeErr
}

func (f *fakeRecoveryService) CompletePasswordReset(
	context.Context,
	identity.PasswordResetCompletion,
) error {
	f.completions++
	return f.completeErr
}

func (f *fakeRecoveryService) AskAgain(_ context.Context, _ string, network netip.Addr, _ string) (identity.VerificationChallenge, error) {
	f.networks = append(f.networks, network)
	again := f.challenge
	again.MaskedEmail = ""
	return again, f.againErr
}

func (f *fakeRecoveryService) EmailUntil(context.Context) (*time.Time, error) {
	return f.until, f.untilErr
}

func admissionHandlerRouter(t *testing.T, service *fakeAdmissionService, recovery *fakeRecoveryService) *gin.Engine {
	t.Helper()
	handlers := &identityHandlers{service: service, recovery: recovery}
	router := gin.New()
	router.POST("/register", strictJSONMiddleware(func() any { return &studentRegistrationRequest{} }, registrationBodyLimit), handlers.registerStudent)
	router.POST("/verify-code", strictJSONMiddleware(func() any { return &codeBody{} }, codeBodyLimit), handlers.consumeVerificationCode)
	router.POST("/again", strictJSONMiddleware(func() any { return &codeResendBody{} }, codeBodyLimit), handlers.resendCode)
	router.POST("/reset", strictJSONMiddleware(func() any { return &passwordResetRequestBody{} }, passwordResetRequestBodyLimit), handlers.requestPasswordReset)
	router.POST("/reset-code", strictJSONMiddleware(func() any { return &codeBody{} }, codeBodyLimit), handlers.provePasswordReset)
	return router
}

const (
	registrationJSON = `{"full_name":"نورة أحمد محمود","email":"student@example.com","password":"correct horse battery staple"}`
	resetJSON        = `{"email":"student@example.com"}`
	codeJSON         = `{"challenge_id":"3f1d0a86-6f4a-4a1f-9d0b-2f3a4b5c6d7e","code":"482913"}`
	againJSON        = `{"challenge_id":"3f1d0a86-6f4a-4a1f-9d0b-2f3a4b5c6d7e"}`
)

func postJSON(router *gin.Engine, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

// BR-001: hidden registration and resend outcomes share one acknowledgment
// shape with no cookie, identifier, Account, or delivery claim.
//
// The body is no longer byte-identical, because the response now carries the
// verification context the screen needs to render a code prompt without asking
// for the address a second time. The invariant that mattered is unchanged and
// is asserted more directly below: the acknowledgment carries a fixed key set,
// and the *same* key set with structurally identical values whether the address
// was new or already registered. The domain guarantees that by answering a
// duplicate with a synthetic challenge; this test guarantees the boundary does
// not add a distinguishing field on top of it.
func TestAdmissionAcknowledgmentsAreFixedAndNoStore(t *testing.T) {
	challenge := identity.VerificationChallenge{
		ChallengeID:       "3f1d0a86-6f4a-4a1f-9d0b-2f3a4b5c6d7e",
		MaskedEmail:       "st***@e***.com",
		ExpiresAt:         time.Date(2026, 9, 1, 12, 10, 0, 0, time.UTC),
		ResendAvailableAt: time.Date(2026, 9, 1, 12, 1, 0, 0, time.UTC),
	}
	challenge.MaximumAttempts = 3
	for scenario, test := range map[string]struct{ path, body, wantCode string }{
		"registration":   {"/register", registrationJSON, "REGISTRATION_REQUEST_ACCEPTED"},
		"password reset": {"/reset", resetJSON, "PASSWORD_RESET_REQUEST_ACCEPTED"},
		"asking again":   {"/again", againJSON, "VERIFICATION_REQUEST_ACCEPTED"},
	} {
		t.Run(scenario, func(t *testing.T) {
			response := postJSON(admissionHandlerRouter(t, &fakeAdmissionService{challenge: challenge}, &fakeRecoveryService{challenge: challenge}), test.path, test.body)
			if response.Code != http.StatusAccepted {
				t.Fatalf("response = %d %q", response.Code, response.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("acknowledgment is not JSON: %v", err)
			}
			if body["code"] != test.wantCode {
				t.Fatalf("code = %v, want %s", body["code"], test.wantCode)
			}
			if len(body) != 2 {
				t.Fatalf("acknowledgment carries unexpected top-level keys: %v", body)
			}
			verification, ok := body["verification"].(map[string]any)
			if !ok {
				t.Fatal("acknowledgment carries no verification context")
			}
			wantKeys := []string{
				"challenge_id", "expires_at", "resend_available_at", "code_length", "maximum_attempts",
			}
			// The server does not know the address of a decoy, so nobody who asks
			// again is shown one.
			if scenario != "asking again" {
				wantKeys = append(wantKeys, "masked_email")
			}
			if len(verification) != len(wantKeys) {
				t.Fatalf("verification context key set changed: %v", verification)
			}
			for _, key := range wantKeys {
				if _, present := verification[key]; !present {
					t.Fatalf("verification context is missing %q", key)
				}
			}
			if verification["maximum_attempts"] != 3.0 || verification["code_length"] != 6.0 {
				t.Fatalf("the numbers of the code are not the domain's: %v", verification)
			}
			// Nothing in the acknowledgment may name the Account, the address,
			// or the code.
			raw := response.Body.String()
			for _, forbidden := range []string{"student@example.com", "نورة أحمد"} {
				if strings.Contains(raw, forbidden) {
					t.Fatalf("acknowledgment echoed %q", forbidden)
				}
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", response.Header().Get("Cache-Control"))
			}
			if len(response.Result().Cookies()) != 0 || response.Header().Get("Location") != "" {
				t.Fatal("uniform acknowledgment exposed cookie or Location state")
			}
		})
	}
}

// TestRegistrationAcknowledgmentDoesNotDistinguishAKnownAddress is the
// enumeration guard the fixed-body assertion used to provide.
//
// The domain answers a duplicate address with a synthetic challenge, so both
// outcomes reach this boundary as an ordinary VerificationChallenge. What is
// proved here is that the boundary emits the same shape for both, with values
// that differ only in ways an attacker already controls or already knows.
func TestRegistrationAcknowledgmentDoesNotDistinguishAKnownAddress(t *testing.T) {
	shapes := make([]string, 0, 2)
	for _, challenge := range []identity.VerificationChallenge{
		{
			ChallengeID:       "11111111-1111-4111-8111-111111111111",
			MaskedEmail:       "st***@e***.com",
			ExpiresAt:         time.Date(2026, 9, 1, 12, 10, 0, 0, time.UTC),
			ResendAvailableAt: time.Date(2026, 9, 1, 12, 1, 0, 0, time.UTC),
		},
		{
			ChallengeID:       "22222222-2222-4222-8222-222222222222",
			MaskedEmail:       "st***@e***.com",
			ExpiresAt:         time.Date(2026, 9, 1, 12, 10, 0, 0, time.UTC),
			ResendAvailableAt: time.Date(2026, 9, 1, 12, 1, 0, 0, time.UTC),
		},
	} {
		response := postJSON(admissionHandlerRouter(t, &fakeAdmissionService{challenge: challenge}, &fakeRecoveryService{}), "/register", registrationJSON)
		if response.Code != http.StatusAccepted {
			t.Fatalf("response = %d", response.Code)
		}
		var parsed map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
			t.Fatal(err)
		}
		verification := parsed["verification"].(map[string]any)
		// The challenge id is expected to differ — it is a fresh opaque handle
		// either way. Everything else must match, or it is a signal.
		delete(verification, "challenge_id")
		normalized, err := json.Marshal(parsed)
		if err != nil {
			t.Fatal(err)
		}
		shapes = append(shapes, string(normalized))
	}
	if shapes[0] != shapes[1] {
		t.Fatalf("a known address is distinguishable from a new one:\n%s\n%s", shapes[0], shapes[1])
	}
}

// FR-006: the code for a new password gives the right to the next step and nothing
// else. No cookie, so nobody is signed in by it, and no store keeps the token.
func TestTheCodeOfAResetGivesATokenAndNoSession(t *testing.T) {
	recovery := &fakeRecoveryService{grant: identity.ResetGrant{
		Token: config.NewSecret("one-time-token"), ExpiresAt: time.Date(2026, 9, 1, 12, 15, 0, 0, time.UTC),
	}}
	response := postJSON(admissionHandlerRouter(t, &fakeAdmissionService{}, recovery), "/reset-code", codeJSON)
	if response.Code != http.StatusOK || response.Body.String() != `{"token":"one-time-token","expires_at":"2026-09-01T12:15:00Z"}` {
		t.Fatalf("response = %d %q", response.Code, response.Body.String())
	}
	if len(response.Result().Cookies()) != 0 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("the answer has a cookie or can be stored: %v", response.Header())
	}
}

func TestAdmissionDomainErrorsMapToSafeProblemClasses(t *testing.T) {
	full := &identity.EmailDayFullError{ResumeAt: time.Now().Add(90 * time.Minute)}
	for name, test := range map[string]struct {
		err    error
		status int
		code   string
	}{
		"credential dependency":  {identity.ErrAdmissionUnavailable, http.StatusServiceUnavailable, "REGISTRATION_UNAVAILABLE"},
		"delivery admission":     {identity.ErrDeliveryUnavailable, http.StatusServiceUnavailable, "TRANSACTIONAL_DELIVERY_UNAVAILABLE"},
		"the day is full":        {full, http.StatusServiceUnavailable, "EMAIL_DAY_FULL"},
		"too many codes":         {identity.ErrCodeLimitReached, http.StatusTooManyRequests, "CODE_LIMIT_REACHED"},
		"asked again too soon":   {identity.ErrOTPResendTooSoon, http.StatusTooManyRequests, "VERIFICATION_CODE_RESEND_TOO_SOON"},
		"asked again too late":   {identity.ErrCodeRequestOver, http.StatusGone, "CODE_REQUEST_OVER"},
		"a wrong code":           {identity.ErrOTPInvalid, http.StatusBadRequest, "VERIFICATION_CODE_INVALID"},
		"no tries left":          {identity.ErrOTPAttemptsExhausted, http.StatusTooManyRequests, "VERIFICATION_CODE_EXHAUSTED"},
		"an address without use": {identity.ErrInvalidEmail, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
		"invalid token":          {identity.ErrTokenInvalid, http.StatusBadRequest, "TOKEN_INVALID"},
		"a fault":                {errors.New("database fault at student@example.com"), http.StatusInternalServerError, "INTERNAL_ERROR"},
	} {
		router := admissionHandlerRouter(t, &fakeAdmissionService{registerErr: test.err, codeErr: test.err},
			&fakeRecoveryService{requestErr: test.err, codeErr: test.err, againErr: test.err})
		for path, body := range map[string]string{"/register": registrationJSON, "/verify-code": codeJSON, "/again": againJSON, "/reset": resetJSON, "/reset-code": codeJSON} {
			response := postJSON(router, path, body)
			var got problem.Problem
			if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
				t.Fatalf("%s at %s: %v", name, path, err)
			}
			if response.Code != test.status || got.Code != test.code {
				t.Errorf("%s at %s: %d %s, want %d %s", name, path, response.Code, got.Code, test.status, test.code)
			}
			if response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), "student@example.com") {
				t.Errorf("%s at %s: the answer can be stored, or repeats the address", name, path)
			}
			if (got.ResumeAt != nil) != (test.err == error(full)) || test.err == error(full) && (!got.ResumeAt.Equal(full.ResumeAt) || response.Header().Get("Retry-After") != "5400") {
				t.Errorf("%s at %s: resume_at %v, Retry-After %q", name, path, got.ResumeAt, response.Header().Get("Retry-After"))
			}
		}
	}
}

// BR-A2: the answer names the field and what it misses, and not what was typed.
func TestSigningUpNamesTheFieldThatIsRefused(t *testing.T) {
	for want, refused := range map[string]error{
		`{"code":"TOO_FEW_WORDS","detail":"The full name does not fit.","location":"body","pointer":"#/full_name"}`: identity.NameTooFewWords,
		`{"code":"INVALID_VALUE","detail":"This field is invalid.","location":"body","pointer":"#/email"}`:          identity.ErrInvalidEmail,
		`{"code":"INVALID_VALUE","detail":"This field is invalid.","location":"body","pointer":"#/password"}`:       identity.ErrPasswordPolicy,
	} {
		response := postJSON(admissionHandlerRouter(t, &fakeAdmissionService{registerErr: refused}, &fakeRecoveryService{}), "/register", registrationJSON)
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"errors":[`+want+`]`) {
			t.Errorf("%v: %d %s", refused, response.Code, response.Body)
		}
	}
}

// The limits of FR-005 count networks, so every request for a code says where it
// comes from.
func TestEveryRequestForACodeSaysItsNetwork(t *testing.T) {
	admissions, recoveries := &fakeAdmissionService{}, &fakeRecoveryService{}
	router := admissionHandlerRouter(t, admissions, recoveries)
	postJSON(router, "/register", registrationJSON)
	postJSON(router, "/reset", resetJSON)
	postJSON(router, "/again", againJSON)
	want := netip.MustParseAddr("192.0.2.1")
	if admissions.registered.Network != want || len(recoveries.networks) != 2 || recoveries.networks[0] != want || recoveries.networks[1] != want {
		t.Fatalf("the networks are %v and %v", admissions.registered.Network, recoveries.networks)
	}
}

// D3: the page learns before anything is typed that no code would go out. When that
// cannot be found out, it says nothing.
func TestTheBootstrapSaysWhenCodesGoOutAgain(t *testing.T) {
	at := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	for want, recovery := range map[string]*fakeRecoveryService{
		`"email_until":"2026-09-02T00:00:00Z"`: {until: &at},
		`"email_until":null`:                   {untilErr: errors.New("a fault")},
	} {
		router := gin.New()
		router.GET("/bootstrap", newTestAnonymousSecurity(t).bootstrapHandler(testHumanCheck(t), recovery.EmailUntil))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/bootstrap", nil))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), want) {
			t.Errorf("bootstrap = %d %s, want %s", response.Code, response.Body, want)
		}
	}
}

var _ admissionCommands = (*fakeAdmissionService)(nil)
