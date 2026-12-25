package config

import "regexp"

// TelegramAPIBaseURL is the address of the Bot API, and the only one a deployment
// outside development may use. The tests point it at a fake.
const TelegramAPIBaseURL = "https://api.telegram.org"

const (
	defaultEmailDailyLimit = 100
	// EmailsKeptForCodes is how many of a day's emails no answer may use, so that
	// people can still sign up (spec 006, FR-026).
	EmailsKeptForCodes = 20

	// The values of .env.example and docker-compose.yml. A developer needs none of
	// their own, and no other environment starts with them.
	developmentQuestionKey   = "0000000000000000000000000000000000000000000000000000000000000000"
	developmentWebhookSecret = "changeme-telegram-webhook-secret-for-local-development"
)

var (
	questionKeyForm = regexp.MustCompile(`\A[0-9a-f]{64}\z`)
	// What Telegram accepts as secret_token, and long enough for a secret.
	webhookSecretForm = regexp.MustCompile(`\A[A-Za-z0-9_-]{32,256}\z`)
	// The token becomes a part of an address, so nothing else may get in.
	botTokenForm = regexp.MustCompile(`\A[0-9]{1,20}:[A-Za-z0-9_-]{30,100}\z`)
)

// QuestionSettings is what the API and the worker need for «اسأل الشيخ»
// (spec 006, contracts/delivery.md). Without a bot every answer goes by email.
type QuestionSettings struct {
	key             Secret
	botToken        Secret
	webhookSecret   Secret
	telegramBaseURL string
	emailDailyLimit int64
}

// Key makes the private links and the keys of the day's counts.
func (s QuestionSettings) Key() Secret { return s.key }

// HasBot is false in the API, which does not get the token.
func (s QuestionSettings) HasBot() bool               { return !s.botToken.IsEmpty() }
func (s QuestionSettings) BotToken() Secret           { return s.botToken }
func (s QuestionSettings) WebhookSecret() Secret      { return s.webhookSecret }
func (s QuestionSettings) TelegramAPIBaseURL() string { return s.telegramBaseURL }

// EmailDailyLimit is how many emails the provider takes a day; 0 is no limit.
func (s QuestionSettings) EmailDailyLimit() int64 { return s.emailDailyLimit }

func questionSettings(p *parser, environment Environment, role ServiceRole, key, botToken, webhookSecret Secret) QuestionSettings {
	settings := QuestionSettings{
		key:             key,
		webhookSecret:   webhookSecret,
		telegramBaseURL: p.str("TELEGRAM_API_BASE_URL", TelegramAPIBaseURL),
		emailDailyLimit: p.integer("EMAIL_DAILY_LIMIT", defaultEmailDailyLimit),
	}
	for _, secret := range []struct {
		name        string
		value       *Secret
		form        *regexp.Regexp
		says        string
		development string
	}{
		{"QUESTION_KEY", &settings.key, questionKeyForm, "must be 64 of 0-9 and a-f", developmentQuestionKey},
		{"TELEGRAM_WEBHOOK_SECRET", &settings.webhookSecret, webhookSecretForm, "must be 32 to 256 of A-Z, a-z, 0-9, _ and -", developmentWebhookSecret},
	} {
		switch {
		case secret.value.IsEmpty() && environment == EnvDevelopment:
			*secret.value = NewSecret(secret.development)
		case secret.value.IsEmpty():
			p.errf("%s is required outside development", secret.name)
		case !secret.value.matches(secret.form):
			p.errf("%s %s", secret.name, secret.says)
		case secret.value.EqualString(secret.development) && environment != EnvDevelopment:
			p.errf("%s is the one of the example, which everybody knows", secret.name)
		}
	}
	if role == RoleWorker {
		settings.botToken = botToken
		if settings.HasBot() && !botToken.matches(botTokenForm) {
			p.errf("TELEGRAM_BOT_TOKEN is not a token of a bot; without one every answer goes by email")
		}
	}
	if err := validateProviderAddress(settings.telegramBaseURL, TelegramAPIBaseURL, "Telegram's", environment); err != nil {
		p.errf("TELEGRAM_API_BASE_URL %v", err)
	}
	if settings.emailDailyLimit < 0 || (settings.emailDailyLimit > 0 && settings.emailDailyLimit <= EmailsKeptForCodes) {
		p.errf("EMAIL_DAILY_LIMIT must be 0, which is no limit, or more than the %d emails that are kept for codes", EmailsKeptForCodes)
	}
	return settings
}
