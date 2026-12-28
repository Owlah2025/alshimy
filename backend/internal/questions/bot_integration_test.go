//go:build integration

package questions

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/telegram"
	"github.com/Owlah2025/alshimy/backend/internal/telegram/telegramtest"
)

const (
	testBotToken = "123456789:a-made-up-token-of-a-bot-for-tests-only"
	testOrigin   = "https://alshimy.example.com"
)

// testBot is a Telegram in memory and our client of it.
func testBot(t *testing.T, limit time.Duration) (*telegramtest.Server, *telegram.Client, func()) {
	t.Helper()
	service := telegramtest.New(testBotToken, "")
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	client, err := telegram.New(telegram.Options{
		Token: config.NewSecret(testBotToken), WebhookSecret: config.NewSecret("a-made-up-secret-of-the-webhook-_1"), BaseURL: server.URL, Timeout: limit,
	})
	if err != nil {
		t.Fatal(err)
	}
	return service, client, server.Close
}

// FR-030: the bot is offered only while Telegram knows it, and Telegram calls us at
// our own address.
func TestLookingAfterTheBot(t *testing.T) {
	f := newFixture(t)
	service, client, away := testBot(t, time.Second)
	var silentSince *time.Time
	look := func(client *telegram.Client, well bool, detail, bot string) {
		t.Helper()
		silentBefore := silentSince
		before := len(service.Calls())
		got, err := LookAfterBot(f.ctx, f.pool, client, testOrigin+"/")
		if err != nil || got != well {
			t.Errorf("well: %t, %v", got, err)
		}
		var stored string
		if err := f.pool.QueryRow(f.ctx, `
			SELECT COALESCE((SELECT ok::text || ' ' || (detail - 'since')::text FROM service_checks WHERE name = 'telegram' AND checked_at > now() - interval '1 minute'), 'none'),
			       (SELECT (detail->>'since')::timestamptz FROM service_checks WHERE name = 'telegram')`).Scan(&stored, &silentSince); err != nil {
			t.Fatal(err)
		}
		// The first moment of a fault stays while it goes on, whatever it is called.
		if (silentSince == nil) != well || !well && silentBefore != nil && !silentSince.Equal(*silentBefore) {
			t.Errorf("silent since %v, before that %v, well: %t", silentSince, silentBefore, well)
		}
		if stored != detail {
			t.Errorf("written down: %s, want %s (after %v)", stored, detail, service.Calls()[before:])
		}
		intake, err := f.service.Intake(f.ctx)
		if err != nil || intake.Telegram != (bot != "") || (intake.BotName != nil && *intake.BotName != bot) {
			t.Errorf("the form has %+v, %v", intake, err)
		}
	}
	const well = `true {"error": null, "waiting": 0, "username": "alshimy_example_bot"}`

	look(client, true, well, telegramtest.Username)
	if address, _ := service.Webhook(); address != testOrigin+"/api/v1/telegram/webhook" {
		t.Errorf("Telegram calls %s", address)
	}
	look(client, true, well, telegramtest.Username)
	if calls := service.Calls(); !slices.Equal(calls, []string{"getMe", "getWebhookInfo", "setWebhook", "getMe", "getWebhookInfo"}) {
		t.Errorf("calls: %v", calls)
	}

	// Somebody gave the bot another address.
	if err := client.SetWebhook(f.ctx, "https://another.example/x"); err != nil {
		t.Fatal(err)
	}
	look(client, true, well, telegramtest.Username)
	if address, _ := service.Webhook(); address != testOrigin+"/api/v1/telegram/webhook" {
		t.Errorf("Telegram calls %s", address)
	}

	// Our site did not take a message: that is said, and the secret is told anew.
	if _, err := service.Do(telegramtest.Command{Do: "write", Chat: 7, Text: "x"}); err == nil {
		t.Fatal("a site that is not there took a message")
	}
	look(client, false, `false {"error": "webhook", "waiting": 0, "username": "alshimy_example_bot"}`, telegramtest.Username)
	look(client, true, well, telegramtest.Username)

	// The name stays while Telegram only does not answer.
	for order, reason := range map[string]telegramtest.Command{
		"unclear": {Do: "fail", Status: 502}, "slow_down": {Do: "slow_down", Seconds: 3},
	} {
		if _, err := service.Do(reason); err != nil {
			t.Fatal(err)
		}
		look(client, false, `false {"error": "`+order+`", "waiting": 0, "username": "alshimy_example_bot"}`, telegramtest.Username)
	}
	if _, err := service.Do(telegramtest.Command{Do: "fail", Status: 401}); err != nil {
		t.Fatal(err)
	}
	look(client, false, `false {"error": "bot_refused"}`, "")
	look(client, true, well, telegramtest.Username)

	// Without a token there is no bot.
	look(nil, true, "none", "")
	look(nil, true, "none", "")

	// Telegram is out of reach at the first look.
	away()
	look(client, false, `false {"error": "network"}`, "")
	var everything string
	if err := f.pool.QueryRow(f.ctx, `SELECT string_agg(detail::text, '') FROM service_checks`).Scan(&everything); err != nil || strings.Contains(everything, "token") {
		t.Errorf("%s, %v", everything, err)
	}
}
