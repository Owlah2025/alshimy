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
	// `inLinkFragment` means the credential reaches the reader inside a URL
	// fragment; the verification code deliberately has no URL to put it in.
	cases := []struct {
		eventType, template string
		inLinkFragment      bool
	}{
		{"identity.email_verification_code_requested", TemplateVerifyEmailOTP, false},
		{"identity.password_reset_requested", TemplatePasswordReset, true},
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
			for _, forbidden := range []string{"tracking pixel", "unsubscribe", "utm_", "debug", "localhost", "resend.dev", "mailpit", "127.0.0.1", "gradex"} {
				if strings.Contains(lower, forbidden) {
					t.Errorf("content contains forbidden %q", forbidden)
				}
			}
			if !strings.Contains(message.HTML, "موقع الشيخ") {
				t.Error("the site name from configuration is missing")
			}
			// Every link a recipient can follow is built from the production
			// origin, which is where the token stays valid.
			for _, scheme := range []string{"http://", "https://"} {
				for _, link := range linksWithScheme(message.Text, scheme) {
					if !strings.HasPrefix(link, "https://alshimy.example/") {
						t.Errorf("message links to %q, outside the production origin", link)
					}
				}
			}
			if tc.inLinkFragment && !strings.Contains(message.Text, "https://alshimy.example/auth/reset/confirm#token=TOKEN_CANARY") {
				t.Error("reset credential is not carried in the URL fragment of the reset page")
			}
			// No template may ever put a credential in a query string: a query
			// survives referrers, proxy logs, and browser history.
			if strings.Contains(message.Text, "?token=") {
				t.Error("credential leaked into query string")
			}
		})
	}
}

// linksWithScheme returns every whitespace-delimited token that starts a URL,
// which is how the plain-text part presents an action link.
func linksWithScheme(text, scheme string) []string {
	var links []string
	for _, field := range strings.Fields(text) {
		if strings.HasPrefix(field, scheme) {
			links = append(links, field)
		}
	}
	return links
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
	_, err := renderer.Render(RenderRequest{Event: outbox.Event{Type: "identity.password_reset_requested"}, Template: TemplatePasswordReset, Locale: "en", Payload: DeliveryPayload{Destination: "student@example.com", Locale: "en", TemplateContract: TemplatePasswordReset, VerificationToken: "canary", ExpiresAt: time.Now().Add(time.Hour)}})
	if err == nil {
		t.Fatal("an English message was rendered on an Arabic-only site")
	}
}

// TestVerificationCodeMessageCarriesTheCodeAndNoLink: a verification message
// that also contained a URL would put two live credentials for one challenge
// in one mailbox, and the whole reason the code exists is that a forwarded link
// is a usable credential while a typed code is not.
func TestVerificationCodeMessageCarriesTheCodeAndNoLink(t *testing.T) {
	renderer := testRenderer(t)
	message, err := renderer.Render(RenderRequest{
		Event:    outbox.Event{ID: uuid.NewString(), Type: "identity.email_verification_code_requested", AggregateID: uuid.NewString()},
		Template: TemplateVerifyEmailOTP,
		Locale:   "ar",
		Payload: DeliveryPayload{
			Destination: "student@example.com", Locale: "ar",
			TemplateContract: TemplateVerifyEmailOTP, VerificationToken: "482913",
			ExpiresAt: time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message.HTML, "482913") || !strings.Contains(message.Text, "482913") {
		t.Error("the code is not readable in the message")
	}
	if strings.Contains(message.HTML, "<a ") || strings.Contains(message.HTML, "#token=") {
		t.Error("a code message must carry no action link")
	}
	if strings.Contains(message.Text, "https://") {
		t.Error("a code text part must carry no URL")
	}
	if !strings.Contains(message.Text, "تنتهي صلاحية الرمز:") {
		t.Error("expiry label does not name the code")
	}
}

// TestVerificationCodeMessageRefusesToRenderWithoutACode proves the render
// fails closed. Sending "your code is:" with nothing after it would burn the
// challenge for a Student who can never complete it.
func TestVerificationCodeMessageRefusesToRenderWithoutACode(t *testing.T) {
	renderer := testRenderer(t)
	_, err := renderer.Render(RenderRequest{
		Event:    outbox.Event{ID: uuid.NewString(), Type: "identity.email_verification_code_requested"},
		Template: TemplateVerifyEmailOTP,
		Locale:   "ar",
		Payload:  DeliveryPayload{Destination: "student@example.com", Locale: "ar", TemplateContract: TemplateVerifyEmailOTP, ExpiresAt: time.Now().Add(time.Hour)},
	})
	if err == nil {
		t.Fatal("rendering a code message with no code must fail")
	}
}

func TestPriorityHeadersAreOffForOrdinaryMessages(t *testing.T) {
	if priorityHeaders(Message{}) != nil {
		t.Error("an ordinary message carries priority headers")
	}
}
