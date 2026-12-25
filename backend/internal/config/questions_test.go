package config

import (
	"fmt"
	"strings"
	"testing"
)

const (
	testQuestionKey   = "0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f9"
	testBotToken      = "123456789:made-up_token-of-no-bot-000000000"
	testWebhookSecret = "0f0e0d0c0b0a09080706050403020100"
)

func TestQuestionSettingsAreRead(t *testing.T) {
	for _, role := range []string{"api", "worker"} {
		t.Run(role, func(t *testing.T) {
			settings := mustLoad(t, func(s map[string]string, secrets MapSecretResolver) {
				inRole(s, secrets, role)
				secrets["QUESTION_KEY"], secrets["TELEGRAM_WEBHOOK_SECRET"] = testQuestionKey, testWebhookSecret
				secrets["TELEGRAM_BOT_TOKEN"] = testBotToken
				s["EMAIL_DAILY_LIMIT"] = "250"
			}).Questions()
			if settings.Key().Expose() != testQuestionKey || settings.WebhookSecret().Expose() != testWebhookSecret || settings.EmailDailyLimit() != 250 {
				t.Error("a setting is not the one that was given")
			}
			if settings.TelegramAPIBaseURL() != TelegramAPIBaseURL {
				t.Errorf("address = %q", settings.TelegramAPIBaseURL())
			}
			// Only the worker speaks as the bot, so the API does not even hold the token.
			if want := role == "worker"; settings.HasBot() != want || settings.BotToken().IsEmpty() == want {
				t.Errorf("has a bot = %t, want %t", settings.HasBot(), want)
			}
		})
	}
}

// inRole gives a production-shaped deployment what this program needs besides.
func inRole(s map[string]string, secrets MapSecretResolver, role string) {
	s["SERVICE_ROLE"] = role
	if role == "worker" {
		s["EDGE_PURGE_MODE"], s["CLOUDFLARE_ZONE_ID"] = "cloudflare", strings.Repeat("0", 32)
		secrets["CLOUDFLARE_PURGE_TOKEN"] = "purge"
		s["EMAIL_ENABLED"], s["EMAIL_FROM_ADDRESS"], s["EMAIL_REPLY_TO"] = "true", "no-reply@alshimy.com", "info@alshimy.com"
		s["OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION"] = "v1"
		secrets["EMAIL_API_KEY"], secrets["OUTBOX_PROTECTED_PAYLOAD_KEY"] = "re_made-up", strings.Repeat("k", 32)
	}
}

func TestQuestionDefaults(t *testing.T) {
	for _, environment := range []string{"staging", "production"} {
		settings := mustLoad(t, func(s map[string]string, secrets MapSecretResolver) {
			inRole(s, secrets, "worker")
			s["APP_ENV"] = environment
		}).Questions()
		if settings.HasBot() || settings.EmailDailyLimit() != 100 || settings.TelegramAPIBaseURL() != "https://api.telegram.org" {
			t.Errorf("%s: %+v, want no bot, 100 emails a day and Telegram's own address", environment, settings)
		}
	}
	// A developer starts without making any key.
	settings := mustLoad(t, func(s map[string]string, secrets MapSecretResolver) {
		s["APP_ENV"] = "development"
		delete(secrets, "QUESTION_KEY")
		delete(secrets, "TELEGRAM_WEBHOOK_SECRET")
	}).Questions()
	if settings.Key().IsEmpty() || settings.WebhookSecret().IsEmpty() {
		t.Error("development has no key of its own")
	}
}

func TestQuestionSettingsRefuse(t *testing.T) {
	for _, test := range []struct{ name, value, why string }{
		{"QUESTION_KEY", "", "is required outside development"},
		{"QUESTION_KEY", testQuestionKey[1:], "must be 64"},
		{"QUESTION_KEY", testQuestionKey + "0", "must be 64"},
		{"QUESTION_KEY", strings.ToUpper(testQuestionKey), "must be 64"},
		{"QUESTION_KEY", strings.Repeat("z", 64), "must be 64"},
		{"QUESTION_KEY", testQuestionKey + "\n", "must be 64"},
		{"QUESTION_KEY", developmentQuestionKey, "is the one of the example"},
		{"TELEGRAM_WEBHOOK_SECRET", "", "is required outside development"},
		{"TELEGRAM_WEBHOOK_SECRET", testWebhookSecret[1:], "must be 32 to 256"},
		{"TELEGRAM_WEBHOOK_SECRET", strings.Repeat("a", 257), "must be 32 to 256"},
		{"TELEGRAM_WEBHOOK_SECRET", testWebhookSecret + "%", "must be 32 to 256"},
		{"TELEGRAM_WEBHOOK_SECRET", developmentWebhookSecret, "is the one of the example"},
		{"TELEGRAM_BOT_TOKEN", "made-up_token-of-no-bot-000000000", "is not a token of a bot"},
		{"TELEGRAM_BOT_TOKEN", "123456789:short", "is not a token of a bot"},
		{"TELEGRAM_BOT_TOKEN", testBotToken + "/../x", "is not a token of a bot"},
		{"TELEGRAM_BOT_TOKEN", testBotToken + " ", "is not a token of a bot"},
		{"TELEGRAM_BOT_TOKEN", "bot" + testBotToken, "is not a token of a bot"},
	} {
		t.Run(test.name+" "+test.why, func(t *testing.T) {
			_, err := loadWith(t, func(s map[string]string, secrets MapSecretResolver) {
				inRole(s, secrets, "worker")
				s["APP_ENV"] = "staging"
				secrets[test.name] = test.value
			})
			if err == nil || !strings.Contains(err.Error(), test.name+" "+test.why) {
				t.Fatalf("error = %v, want %s %s", err, test.name, test.why)
			}
			if test.value != "" && strings.Contains(err.Error(), strings.TrimSpace(test.value)) {
				t.Error("the error shows the value")
			}
		})
	}
	for _, test := range []struct {
		value string
		ok    bool
	}{{"0", true}, {"21", true}, {"100", true}, {"50000", true}, {"20", false}, {"1", false}, {"-1", false}, {"many", false}} {
		change := func(s map[string]string, _ MapSecretResolver) { s["EMAIL_DAILY_LIMIT"] = test.value }
		if test.ok {
			mustLoad(t, change)
		} else {
			wantErrContaining(t, change, "EMAIL_DAILY_LIMIT")
		}
	}
}

func TestTelegramAddress(t *testing.T) {
	const fake = "http://127.0.0.1:9912"
	for _, environment := range []string{"staging", "production"} {
		wantErrContaining(t, func(s map[string]string, _ MapSecretResolver) {
			s["APP_ENV"], s["TELEGRAM_API_BASE_URL"] = environment, fake
		}, "TELEGRAM_API_BASE_URL")
	}
	in := func(address string) func(map[string]string, MapSecretResolver) {
		return func(s map[string]string, _ MapSecretResolver) {
			s["APP_ENV"], s["TELEGRAM_API_BASE_URL"] = "development", address
		}
	}
	if got := mustLoad(t, in(fake)).Questions().TelegramAPIBaseURL(); got != fake {
		t.Errorf("address = %q", got)
	}
	for _, bad := range []string{"ftp://127.0.0.1", "/bot", "http://a:b@127.0.0.1", "http://127.0.0.1?key=1", "http://127.0.0.1/"} {
		wantErrContaining(t, in(bad), "TELEGRAM_API_BASE_URL")
	}
}

func TestQuestionSecretsArePrintedByNobody(t *testing.T) {
	cfg := mustLoad(t, func(s map[string]string, secrets MapSecretResolver) {
		inRole(s, secrets, "worker")
		secrets["QUESTION_KEY"], secrets["TELEGRAM_WEBHOOK_SECRET"], secrets["TELEGRAM_BOT_TOKEN"] = testQuestionKey, testWebhookSecret, testBotToken
	})
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		text := fmt.Sprintf(format, cfg.Questions().Key()) + fmt.Sprintf(format, cfg.Questions().BotToken()) + fmt.Sprintf(format, cfg.Questions().WebhookSecret())
		for _, canary := range []string{testQuestionKey, testWebhookSecret, testBotToken} {
			if strings.Contains(text, canary) {
				t.Errorf("%s prints a secret", format)
			}
		}
	}
}
