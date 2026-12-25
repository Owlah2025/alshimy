package ratelimit

import (
	"testing"
	"time"
)

// The limits of the forms and of signed-in accounts, as decided for this site
// (specs/009-deployment/research.md, R6). A number that gets looser, a dimension
// that disappears or a policy that starts to let through when Redis is away
// fails here, so that it is a decision and not an accident.
func TestTheLimitsOfTheSite(t *testing.T) {
	admission := map[Dimension]int64{
		DimensionEndpoint: 60, DimensionIdentifier: 6, DimensionNetwork: 30, DimensionAnonymous: 10, DimensionGlobal: 300,
	}
	session := map[Dimension]int64{
		DimensionEndpoint: 120, DimensionIdentifier: 30, DimensionNetwork: 60, DimensionGlobal: 600,
	}
	// Two questions that every page of an exam asks again. The students of one
	// exam would refuse each other with the numbers of 009 while their time runs
	// (specs/007-accounts-exams/research.md, R18).
	reads := map[Dimension]int64{
		DimensionEndpoint: 12_000, DimensionIdentifier: 30, DimensionNetwork: 3_000, DimensionGlobal: 12_000,
	}
	for _, test := range []struct {
		policy     Policy
		id         string
		limits     map[Dimension]int64
		failClosed bool
	}{
		{ProductionLoginPolicy(), "sessions-v3", map[Dimension]int64{
			DimensionEndpoint: 600, DimensionIdentifier: 6, DimensionSourceAddr: 30, DimensionAnonymous: 10, DimensionGlobal: 600,
		}, true},
		{HumanCheckPolicy(), "human-check-v1", map[Dimension]int64{DimensionSourceAddr: 30, DimensionAnonymous: 10}, false},
		{ProductionAnonymousBootstrapPolicy(), "anonymous-session-bootstrap-v2", map[Dimension]int64{
			DimensionEndpoint: 600, DimensionSourceAddr: 600, DimensionGlobal: 600,
		}, false},
		{AdmissionPolicy("student-registrations"), "student-registrations-v1", admission, false},
		{AdmissionPolicy("email-verification-requests"), "email-verification-requests-v1", admission, false},
		{AdmissionPolicy("email-verification-codes"), "email-verification-codes-v1", admission, false},
		{AdmissionPolicy("email-verification-code-resends"), "email-verification-code-resends-v1", admission, false},
		{AdmissionPolicy("email-verifications"), "email-verifications-v1", admission, false},
		{AdmissionPolicy("password-reset-requests"), "password-reset-requests-v1", admission, false},
		{PasswordResetCompletionPolicy(), "password-resets-v1", map[Dimension]int64{
			DimensionEndpoint: 20, DimensionIdentifier: 5, DimensionNetwork: 10, DimensionAnonymous: 5, DimensionGlobal: 60,
		}, false},
		{QuestionPolicy(), "questions-v1", map[Dimension]int64{
			DimensionEndpoint: 60, DimensionNetwork: 30, DimensionAnonymous: 10, DimensionGlobal: 300,
		}, false},
		{SimilarQuestionsPolicy(), "similar-questions-v1", map[Dimension]int64{DimensionSourceAddr: 30}, false},
		{SessionReadPolicy("session-resolution"), "session-resolution-v2", reads, false},
		{SessionPolicy("admin-ping"), "admin-ping-v1", session, false},
		{SessionPolicy("session-renewals"), "session-renewals-v1", session, false},
		{SessionPolicy("session-logout"), "session-logout-v1", session, false},
		{SessionPolicy("password-changes"), "password-changes-v1", session, false},
		{SessionReadPolicy("session-list"), "session-list-v2", reads, false},
		{SessionPolicy("session-end-all"), "session-end-all-v1", session, false},
		// The numbers of signing in, for the account of the session.
		{SessionConfirmationPolicy(), "session-confirmations-v1", map[Dimension]int64{
			DimensionEndpoint: 600, DimensionIdentifier: 6, DimensionSourceAddr: 30, DimensionGlobal: 600,
		}, true},
		{StudentPolicy("me", StudentRequestsPerMinute), "me-v1", map[Dimension]int64{DimensionIdentifier: 120}, false},
		{StudentPolicy("me-listening", ListeningChangesPerMinute), "me-listening-v1", map[Dimension]int64{DimensionIdentifier: 12}, false},
		{StudentPolicy("attempt-answers", AttemptAnswersPerMinute), "attempt-answers-v1", map[Dimension]int64{DimensionIdentifier: 120}, false},
		{StudentPolicy("attempt-holder", AttemptPagesPerMinute), "attempt-holder-v1", map[Dimension]int64{DimensionIdentifier: 20}, false},
		{StudentPolicy("attempt-submission", AttemptPagesPerMinute), "attempt-submission-v1", map[Dimension]int64{DimensionIdentifier: 20}, false},
	} {
		t.Run(test.id, func(t *testing.T) {
			if err := test.policy.Validate(); err != nil {
				t.Fatal(err)
			}
			if test.policy.ID != test.id || test.policy.Window != time.Minute || test.policy.FailClosed != test.failClosed {
				t.Errorf("policy = %s, window %s, fail closed %v", test.policy.ID, test.policy.Window, test.policy.FailClosed)
			}
			if len(test.policy.Rules) != len(test.limits) {
				t.Errorf("%d rules, want %d", len(test.policy.Rules), len(test.limits))
			}
			for dimension, want := range test.limits {
				rule, ok := policyRule(test.policy, dimension)
				if !ok || rule.Limit != want || rule.LocalLimit > want || rule.Burst != 0 {
					t.Errorf("%s = %+v (present %v), want %d a minute", dimension, rule, ok, want)
				}
			}
		})
	}
}
