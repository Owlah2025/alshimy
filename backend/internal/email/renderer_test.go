package email

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

func testRenderer(t *testing.T) *Renderer {
	t.Helper()
	renderer, err := NewRenderer(RendererOptions{
		PublicOrigin: "https://alshimy.example", FromAddress: "no-reply@alshimy.example",
		FromName: "موقع الشيخ", SiteName: "موقع الشيخ", ReplyTo: "support@alshimy.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	return renderer
}

func TestRendererCoversEveryTemplateInArabic(t *testing.T) {
	renderer := testRenderer(t)
	cases := []struct{ eventType, template string }{
		{"identity.email_verification_code_requested", TemplateVerifyEmailOTP},
		{"identity.password_reset_requested", TemplatePasswordResetOTP},
	}

	// The inventory is whatever the dispatcher will actually carry, so it is
	// read from the contract map rather than restated here.
	covered := make(map[string]bool, len(cases))
	for _, tc := range cases {
		covered[tc.eventType] = true
	}
	for eventType, template := range eventTemplates {
		if !covered[eventType] {
			t.Fatalf("event %q (%s) is deliverable but has no rendering case", eventType, template)
		}
	}
	if len(eventTemplates) != 2 {
		t.Fatalf("BR-T1 allows two code messages today, the dispatcher carries %d", len(eventTemplates))
	}
	for _, tc := range cases {
		t.Run(tc.template, func(t *testing.T) {
			payload := DeliveryPayload{
				Destination: "student@example.com", Locale: "ar", TemplateContract: tc.template,
				VerificationToken: "TOKEN_CANARY", ExpiresAt: time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC),
			}
			message, err := renderer.Render(RenderRequest{Event: outbox.Event{ID: uuid.NewString(), Type: tc.eventType, AggregateID: uuid.NewString()}, Template: tc.template, Locale: "ar", Payload: payload})
			if err != nil {
				t.Fatal(err)
			}
			for name, value := range map[string]string{"from": message.From, "recipient": message.Recipient, "subject": message.Subject, "text": message.Text, "html": message.HTML} {
				if strings.TrimSpace(value) == "" {
					t.Errorf("%s is empty", name)
				}
			}
			if !strings.Contains(message.HTML, `lang="ar" dir="rtl"`) {
				t.Error("HTML is not Arabic, right to left")
			}
			lower := strings.ToLower(message.HTML + message.Text)
			// `resend.dev` and `mailpit` would mean a production message built
			// from a sandbox sender or a local capture host.
			for _, forbidden := range []string{"tracking pixel", "unsubscribe", "utm_", "debug", "localhost", "resend.dev", "mailpit", "127.0.0.1"} {
				if strings.Contains(lower, forbidden) {
					t.Errorf("content contains forbidden %q", forbidden)
				}
			}
			if !strings.Contains(message.HTML, "موقع الشيخ") {
				t.Error("the site name from configuration is missing")
			}
			// A forwarded link is a usable credential and a typed code is not, so
			// neither message has anything to follow (FR-006).
			for _, link := range []string{"http://", "https://", "<a ", "token="} {
				if strings.Contains(message.Text, link) || strings.Contains(strings.ReplaceAll(message.HTML, "http://www.w3.org/", ""), link) {
					t.Errorf("the message contains %q", link)
				}
			}
			// The subject shows on a locked phone.
			if strings.Contains(message.Subject, "TOKEN_CANARY") {
				t.Error("the subject contains the code")
			}
		})
	}
}

func TestRendererRefusesContractConfusion(t *testing.T) {
	renderer := testRenderer(t)
	_, err := renderer.Render(RenderRequest{Event: outbox.Event{Type: "identity.password_reset_requested"}, Template: TemplateVerifyEmailOTP, Locale: "ar", Payload: DeliveryPayload{Destination: "student@example.com", Locale: "ar", TemplateContract: TemplateVerifyEmailOTP, VerificationToken: "canary", ExpiresAt: time.Now().Add(time.Hour)}})
	if err == nil {
		t.Fatal("cross-purpose event/template pair was accepted")
	}
}

func TestRendererRefusesEnglish(t *testing.T) {
	renderer := testRenderer(t)
	_, err := renderer.Render(RenderRequest{Event: outbox.Event{Type: "identity.password_reset_requested"}, Template: TemplatePasswordResetOTP, Locale: "en", Payload: DeliveryPayload{Destination: "student@example.com", Locale: "en", TemplateContract: TemplatePasswordResetOTP, VerificationToken: "canary", ExpiresAt: time.Now().Add(time.Hour)}})
	if err == nil {
		t.Fatal("an English message was rendered on an Arabic-only site")
	}
}

// codeMessage renders one of the two messages of an account.
func codeMessage(t *testing.T, eventType, code string) (Message, error) {
	t.Helper()
	return testRenderer(t).Render(RenderRequest{
		Event:    outbox.Event{ID: uuid.NewString(), Type: eventType, AggregateID: uuid.NewString()},
		Template: eventTemplates[eventType],
		Locale:   "ar",
		Payload: DeliveryPayload{
			Destination: "student@example.com", Locale: "ar",
			TemplateContract: eventTemplates[eventType], VerificationToken: code,
			ExpiresAt: time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC),
		},
	})
}

// TestCodeMessagesCarryTheCode: whoever did not ask for the code learns what to do,
// and that nobody ever needs it from them (FR-006).
func TestCodeMessagesCarryTheCode(t *testing.T) {
	for eventType := range eventTemplates {
		message, err := codeMessage(t, eventType, "482913")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(message.HTML, "482913") != 1 || strings.Count(message.Text, "482913") != 1 {
			t.Errorf("%s: the code does not stand once in each part", eventType)
		}
		if !strings.Contains(message.Text, "تنتهي صلاحية الرمز:") {
			t.Errorf("%s: expiry label does not name the code", eventType)
		}
		if !strings.Contains(message.Text, "لو مش إنت") || !strings.Contains(message.Text, "لحد.") {
			t.Errorf("%s: nothing is said to whoever did not ask", eventType)
		}
	}
	signUp, _ := codeMessage(t, "identity.email_verification_code_requested", "482913")
	reset, _ := codeMessage(t, "identity.password_reset_requested", "482913")
	if signUp.Subject == reset.Subject || !strings.Contains(reset.Text, "كلمة السر زي ما هي") {
		t.Error("the two messages cannot be told apart")
	}
}

// TestCodeMessagesRefuseToRenderWithoutACode proves the render fails closed.
// Sending "your code is:" with nothing after it would burn the challenge for a
// Student who can never complete it.
func TestCodeMessagesRefuseToRenderWithoutACode(t *testing.T) {
	for eventType := range eventTemplates {
		if _, err := codeMessage(t, eventType, ""); err == nil {
			t.Errorf("%s was rendered with no code", eventType)
		}
	}
}

func TestPriorityHeadersAreOffForOrdinaryMessages(t *testing.T) {
	if priorityHeaders(Message{}) != nil {
		t.Error("an ordinary message carries priority headers")
	}
}
