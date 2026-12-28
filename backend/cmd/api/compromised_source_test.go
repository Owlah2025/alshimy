package main

import (
	"strings"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

func productionAdmissionConfig(t *testing.T) *config.Config {
	t.Helper()
	settings := map[string]string{
		"APP_ENV":                               "production",
		"PUBLIC_ORIGIN":                         "https://alshimy.example",
		"CORS_ALLOWED_ORIGINS":                  "https://alshimy.example",
		"CORS_ALLOW_CREDENTIALS":                "true",
		"REDIS_ADDR":                            "redis:6379",
		"REDIS_TLS_ENABLED":                     "true",
		"S3_ENDPOINT":                           "https://storage.example",
		"S3_BUCKET":                             "alshimy-media",
		"S3_PUBLIC_BUCKET":                      "alshimy-public",
		"PUBLIC_MEDIA_BASE_URL":                 "https://media.alshimy.example",
		"AUTH_FAKE_MODE":                        "false",
		"STUDENT_REGISTRATION_ENABLED":          "true",
		"PASSWORD_SCREEN_MODE":                  "adapter",
		"COMPROMISED_PASSWORD_ADAPTER_APPROVED": "true",
		"HUMAN_CHECK_MODE":                      "turnstile",
		"HUMAN_CHECK_SITE_KEY":                  "0x4AAAAAAAsitekey",
		"OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION":  "prod-v1",
		"EMAIL_ENABLED":                         "true",
		"EMAIL_PROVIDER":                        "resend",
		"EMAIL_FROM_ADDRESS":                    "notifications@alshimy.com",
	}
	secrets := config.MapSecretResolver{
		"DATABASE_URL":   "postgres://alshimy:pw@db:5432/alshimy",
		"REDIS_PASSWORD": "redis-password",
		"S3_ACCESS_KEY":  "access",
		"S3_SECRET_KEY":  "secret",

		"HUMAN_CHECK_SECRET_KEY":       "0x4AAAAAAAsecretkey",
		"SESSION_CSRF_KEY":             strings.Repeat("s", 32),
		"ANONYMOUS_COOKIE_SIGNING_KEY": strings.Repeat("a", 32),
		"ANONYMOUS_CSRF_KEY":           strings.Repeat("b", 32),
		"IDENTITY_OTP_PEPPER":          strings.Repeat("o", 32),
		"ADMISSION_LIMITER_HMAC_KEY":   strings.Repeat("c", 32),
		"OUTBOX_PROTECTED_PAYLOAD_KEY": strings.Repeat("d", 32),
		"EMAIL_API_KEY":                "resend-key-canary",
		"QUESTION_KEY":                 strings.Repeat("d", 64),
		"TELEGRAM_WEBHOOK_SECRET":      strings.Repeat("e", 64),
	}
	cfg, err := config.LoadFrom(config.MapLookup(settings), secrets)
	if err != nil {
		t.Fatalf("loading production admission config: %v", err)
	}
	return cfg
}

func TestProductionCompositionSelectsHIBP(t *testing.T) {
	cfg := productionAdmissionConfig(t)
	source, err := buildCompromisedPasswordSource(cfg)
	if err != nil {
		t.Fatalf("building production compromised-password source: %v", err)
	}
	if source.Scheme() != identity.CompromisedSHA1V1 || source.PrefixLength() != 5 {
		t.Fatalf("production source = %s/%d, want HIBP SHA-1/5", source.Scheme(), source.PrefixLength())
	}
}
