package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/email"
)

func TestPreviewRequiresDevelopment(t *testing.T) {
	if err := validatePreviewEnvironment("production"); err == nil {
		t.Fatal("production preview was accepted")
	}
	if err := validatePreviewEnvironment("development"); err != nil {
		t.Fatalf("development preview was refused: %v", err)
	}
}

func TestPreviewAcceptsOnlyLoopbackIPv4(t *testing.T) {
	for _, address := range []string{"127.0.0.1:18081"} {
		if err := validateLoopbackAddress(address); err != nil {
			t.Fatalf("%s refused: %v", address, err)
		}
	}
	for _, address := range []string{"0.0.0.0:18081", "[::1]:18081", "localhost:18081"} {
		if err := validateLoopbackAddress(address); err == nil {
			t.Fatalf("non-127.0.0.1 address %s accepted", address)
		}
	}
}

func TestPreviewRendersEverySupportedContractInArabic(t *testing.T) {
	renderer, err := email.NewRenderer(email.RendererOptions{
		PublicOrigin: "http://localhost:3000",
		FromAddress:  "preview@alshimy.invalid",
		FromName:     "الموقع",
		SiteName:     "الموقع",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(supportedContracts) != 3 {
		t.Fatalf("supported preview contract count = %d, want 3 (BR-T1: verification code, password reset and an answer)", len(supportedContracts))
	}
	for _, contract := range supportedContracts {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest("GET", "/email/"+contract+"/ar", nil)
		previewHandler(renderer, contract, "ar")(recorder, request)
		if recorder.Code != 200 {
			t.Fatalf("%s status = %d", contract, recorder.Code)
		}
		html := recorder.Body.String()
		message, err := renderFixture(renderer, contract, "ar")
		if err != nil {
			t.Fatalf("%s render: %v", contract, err)
		}
		if strings.TrimSpace(message.HTML) == "" || strings.TrimSpace(message.Text) == "" {
			t.Fatalf("%s preview has an empty HTML or plaintext part", contract)
		}
		// Only the email about an answer leads anywhere. The two others have a code.
		withCTA := contract == answerContract
		if strings.Contains(html, "<a href") != withCTA {
			t.Fatalf("%s CTA presence = %t, want %t", contract, strings.Contains(html, "<a href"), withCTA)
		}
		if !withCTA && strings.Contains(message.Text, "http://") {
			t.Fatalf("%s plaintext unexpectedly contains an action URL", contract)
		}
		if !strings.Contains(html, `dir="rtl"`) {
			t.Fatalf("%s preview has no rtl document direction", contract)
		}
	}
}
