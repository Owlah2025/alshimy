package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/telegram/telegramtest"
)

const (
	testToken  = "100000000:made-up-canary-token-of-no-bot"
	testSecret = "made-up-canary-secret-of-the-webhook"
	// What Telegram's texts can hold and nobody may see.
	testPerson = "canary-of-a-person"
)

func newClient(t *testing.T, address string, timeout time.Duration) *Client {
	t.Helper()
	client, err := New(Options{
		Token: config.NewSecret(testToken), WebhookSecret: config.NewSecret(testSecret), BaseURL: address, Timeout: timeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

var testVoice = Voice{Content: []byte("OggS and what follows"), DurationSec: 185, Caption: "رد صوتي"}

// everyCall makes all five.
func everyCall(client *Client) map[string]error {
	ctx := context.Background()
	_, me := client.Username(ctx)
	_, info := client.Webhook(ctx)
	return map[string]error{
		"getMe": me, "getWebhookInfo": info, "setWebhook": client.SetWebhook(ctx, "https://site.example/webhook"),
		"sendMessage": client.SendMessage(ctx, 7, "نص", nil), "sendVoice": client.SendVoice(ctx, 7, testVoice, nil),
	}
}

// wantReason also proves that the error says nothing else.
func wantReason(t *testing.T, name string, err error, want Reason) {
	t.Helper()
	var failure *Error
	if !errors.As(err, &failure) || failure.Reason != want || ReasonOf(err) != want {
		t.Errorf("%s: %v, want %s", name, err, want)
		return
	}
	if errors.Unwrap(err) != nil {
		t.Errorf("%s: the error wraps another one", name)
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		text := fmt.Sprintf(format, err)
		for _, canary := range []string{testToken, "canary", "/bot", "127.0.0.1", "http"} {
			if strings.Contains(text, canary) {
				t.Errorf("%s: the error shows %q", name, canary)
			}
		}
	}
}

// Every answer of contracts/delivery.md becomes its word.
func TestAnswersBecomeWords(t *testing.T) {
	for name, test := range map[string]struct {
		status      int
		description string
		text, voice Reason
	}{
		"too many":             {429, "Too Many Requests: retry after 5", SlowDown, SlowDown},
		"blocked":              {403, "Forbidden: bot was blocked by the user " + testPerson, ChatGone, ChatGone},
		"gone":                 {403, "Forbidden: user is deactivated", ChatGone, ChatGone},
		"no such chat":         {400, "Bad Request: chat not found", ChatGone, ChatGone},
		"no such person":       {400, "Bad Request: PEER_ID_INVALID", ChatGone, ChatGone},
		"no voice messages":    {400, "Bad Request: VOICE_MESSAGES_FORBIDDEN", Refused, VoiceRefused},
		"another bad request":  {400, "Bad Request: message is too long", Refused, VoiceRefused},
		"too large":            {413, "Request Entity Too Large", Refused, VoiceRefused},
		"another token":        {401, "Unauthorized", BotRefused, BotRefused},
		"no such bot":          {404, "Not Found", BotRefused, BotRefused},
		"an error of theirs":   {500, "Internal Server Error", Unclear, Unclear},
		"a gate between us":    {502, "<html>" + testPerson, Unclear, Unclear},
		"somewhere else":       {302, "", Unclear, Unclear},
		"yes, but not in JSON": {200, "", Unclear, Unclear},
	} {
		t.Run(name, func(t *testing.T) {
			asked := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked++
				w.Header().Set("Location", "/"+testPerson)
				w.WriteHeader(test.status)
				if test.status == 502 || test.status == 200 {
					_, _ = io.WriteString(w, test.description)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ok": false, "error_code": test.status, "description": test.description, "parameters": map[string]any{"retry_after": 5},
				})
			}))
			defer server.Close()
			for call, err := range everyCall(newClient(t, server.URL, 0)) {
				want := test.text
				if call == "sendVoice" {
					want = test.voice
				}
				wantReason(t, call, err, want)
				var failure *Error
				if errors.As(err, &failure) && failure.Reason == SlowDown && failure.RetryAfter != 5*time.Second {
					t.Errorf("%s: wait %s, want 5s", call, failure.RetryAfter)
				}
			}
			if asked != 5 {
				t.Errorf("%d requests for 5 calls: one was repeated or a redirect followed", asked)
			}
		})
	}
}

// A 429 without a time is not asked again at once.
func TestSlowDownWithoutATime(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) }))
	defer server.Close()
	var failure *Error
	if err := newClient(t, server.URL, 0).SendMessage(context.Background(), 7, "نص", nil); !errors.As(err, &failure) || failure.RetryAfter < time.Second {
		t.Fatalf("error = %#v, want at least a second", err)
	}
}

// Only a connection that was never opened says that nothing was sent.
func TestNothingWasSent(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := "http://" + closed.Addr().String()
	closed.Close()
	for name, base := range map[string]string{
		"refused": address, "unknown name": "http://nobody.invalid", "no such server": "http://127.0.0.1:1",
	} {
		for call, err := range everyCall(newClient(t, base, time.Second)) {
			wantReason(t, name+", "+call, err, Network)
		}
	}
	// A server that does not speak TLS: the handshake fails before anything is sent.
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	wantReason(t, "no TLS", newClient(t, "https://"+plain.Listener.Addr().String(), time.Second).SendMessage(context.Background(), 7, "نص", nil), Network)
}

func TestNobodyKnowsWhetherItWasSent(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"no answer": func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
		},
		"cut off": func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			panic(http.ErrAbortHandler)
		},
		"half an answer": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, `{"ok":true`)
		},
		"an answer without an end": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"ok":true,"result":"`+strings.Repeat("a", maxAnswerBytes)+`"}`)
		},
		"ok is false": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"ok":false}`) },
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(handler)
			defer server.Close()
			for call, err := range everyCall(newClient(t, server.URL, 300*time.Millisecond)) {
				wantReason(t, call, err, Unclear)
			}
		})
	}
}

// The name goes into a link, so nothing but a name gets in.
func TestUsernameIsAName(t *testing.T) {
	for name, want := range map[string]bool{"example_bot": true, "": false, "a/b": false, "bot?start=x": false, "بوت": false} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{"username": name}})
		}))
		got, err := newClient(t, server.URL, 0).Username(context.Background())
		if want && (err != nil || got != name) {
			t.Errorf("%q: %q, %v", name, got, err)
		}
		if !want {
			wantReason(t, name, err, Unclear)
		}
		server.Close()
	}
}

func TestNewNeedsItsSettings(t *testing.T) {
	token, secret := config.NewSecret(testToken), config.NewSecret(testSecret)
	for _, options := range []Options{
		{WebhookSecret: secret, BaseURL: "https://api.telegram.org"}, {Token: token, BaseURL: "https://api.telegram.org"},
		{Token: token, WebhookSecret: secret}, {Token: token, WebhookSecret: secret, BaseURL: "/bot"},
	} {
		if _, err := New(options); err == nil {
			t.Errorf("%+v was accepted", options)
		} else if strings.Contains(err.Error(), "canary") {
			t.Error("the error shows a secret")
		}
	}
	client := newClient(t, "https://api.telegram.org", 0)
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if strings.Contains(fmt.Sprintf(format, client)+fmt.Sprintf(format, *client), "canary") {
			t.Errorf("%s prints a secret", format)
		}
	}
}

// What is sent, seen by the Telegram in memory, which checks its limits.
func TestWithTelegramInMemory(t *testing.T) {
	ctx := context.Background()
	var received []string
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/telegram/webhook" || r.Header.Get("X-Telegram-Bot-Api-Secret-Token") != testSecret {
			t.Errorf("the webhook was called at %s without the secret", r.URL.Path)
		}
		var update struct {
			Message struct {
				Text string `json:"text"`
				Chat struct {
					ID   int64  `json:"id"`
					Type string `json:"type"`
				} `json:"chat"`
			} `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&update); err != nil || update.Message.Chat.Type != "private" {
			t.Errorf("update %+v (%v)", update, err)
		}
		received = append(received, update.Message.Text)
		if strings.HasPrefix(update.Message.Text, "/start") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"method":"sendMessage","chat_id":%d,"text":"تم الربط"}`, update.Message.Chat.ID)
		}
	}))
	defer site.Close()
	fake := telegramtest.New(testToken, site.URL)
	server := httptest.NewServer(fake)
	defer server.Close()
	client := newClient(t, server.URL, 5*time.Second)
	order := func(command telegramtest.Command) {
		t.Helper()
		if _, err := fake.Do(command); err != nil {
			t.Fatalf("%s: %v", command.Do, err)
		}
	}

	if name, err := client.Username(ctx); err != nil || name != telegramtest.Username {
		t.Fatalf("name %q, %v", name, err)
	}
	if webhook, err := client.Webhook(ctx); err != nil || webhook != (Webhook{}) {
		t.Fatalf("webhook %+v, %v, want none", webhook, err)
	}
	const address = "https://site.example/api/v1/telegram/webhook"
	if err := client.SetWebhook(ctx, address); err != nil {
		t.Fatal(err)
	}
	if webhook, err := client.Webhook(ctx); err != nil || webhook.URL != address || !webhook.LastError.IsZero() {
		t.Fatalf("webhook %+v, %v", webhook, err)
	}

	wantReason(t, "a chat that never wrote", client.SendMessage(ctx, 7, "نص", nil), ChatGone)
	order(telegramtest.Command{Do: "press_start", Chat: 7, Payload: "payload"})
	order(telegramtest.Command{Do: "write", Chat: 7, Text: "سؤال تجريبي"})
	if want := []string{"/start payload", "سؤال تجريبي"}; !slices.Equal(received, want) {
		t.Fatalf("the webhook got %q, want %q", received, want)
	}
	button := &Button{Text: "افتح صفحة المتابعة", URL: "https://site.example/ask/track/x"}
	if err := client.SendMessage(ctx, 7, "<b>نص</b> *و* _رموز_ https://example.com", button); err != nil {
		t.Fatal(err)
	}
	if err := client.SendVoice(ctx, 7, testVoice, button); err != nil {
		t.Fatal(err)
	}
	want := []telegramtest.Message{
		{Kind: "text", Text: "تم الربط", FromWebhook: true},
		{Kind: "text", Text: "<b>نص</b> *و* _رموز_ https://example.com", Button: button.Text, ButtonURL: button.URL},
		{Kind: "voice", Text: "رد صوتي", DurationSec: 185, Bytes: len(testVoice.Content), Button: button.Text, ButtonURL: button.URL},
	}
	if got := fake.Messages(7); !slices.Equal(got, want) {
		t.Fatalf("messages = %+v\nwant %+v", got, want)
	}

	// 4,096 characters as Telegram counts them, and no recording that is none.
	if err := client.SendMessage(ctx, 7, strings.Repeat("ن", 4096), nil); err != nil {
		t.Errorf("4,096 characters: %v", err)
	}
	wantReason(t, "4,097 characters", client.SendMessage(ctx, 7, strings.Repeat("ن", 4097), nil), Refused)
	wantReason(t, "an MP3 as a voice", client.SendVoice(ctx, 7, Voice{Content: []byte("ID3 x"), DurationSec: 1}, nil), VoiceRefused)
	calls := len(fake.Calls())
	wantReason(t, "nothing as a voice", client.SendVoice(ctx, 7, Voice{DurationSec: 1}, nil), VoiceRefused)
	wantReason(t, "too much as a voice", client.SendVoice(ctx, 7, Voice{Content: make([]byte, MaxVoiceBytes+1), DurationSec: 1}, nil), VoiceRefused)
	if len(fake.Calls()) != calls {
		t.Error("a recording that cannot be right was sent")
	}

	// Trouble, in the way it is ordered.
	order(telegramtest.Command{Do: "refuse_voice", Chat: 7})
	wantReason(t, "no voice messages", client.SendVoice(ctx, 7, testVoice, nil), VoiceRefused)
	before := len(fake.Messages(7))
	order(telegramtest.Command{Do: "fail", Times: 2, Status: 500})
	wantReason(t, "500", client.SendMessage(ctx, 7, "نص", nil), Unclear)
	wantReason(t, "500 again", client.SendMessage(ctx, 7, "نص", nil), Unclear)
	if len(fake.Messages(7)) != before {
		t.Error("a message was stored")
	}
	order(telegramtest.Command{Do: "fail", Status: 502, Stored: true})
	wantReason(t, "502 after it was taken", client.SendMessage(ctx, 7, "نص", nil), Unclear)
	impatient := newClient(t, server.URL, 300*time.Millisecond)
	order(telegramtest.Command{Do: "hang"})
	wantReason(t, "no answer", impatient.SendMessage(ctx, 7, "نص", nil), Unclear)
	if got := len(fake.Messages(7)); got != before+2 {
		t.Errorf("%d messages were taken, want 2", got-before)
	}
	order(telegramtest.Command{Do: "slow_down", Seconds: 3})
	var failure *Error
	if err := client.SendMessage(ctx, 7, "نص", nil); !errors.As(err, &failure) || failure.Reason != SlowDown || failure.RetryAfter != 3*time.Second {
		t.Errorf("slow down: %v", err)
	}
	if err := client.SendMessage(ctx, 7, "نص", nil); err != nil {
		t.Errorf("after all that: %v", err)
	}
	order(telegramtest.Command{Do: "block", Chat: 7})
	wantReason(t, "blocked", client.SendMessage(ctx, 7, "نص", nil), ChatGone)

	// Another bot's token.
	other, err := New(Options{Token: config.NewSecret("1:other-canary-token"), WebhookSecret: config.NewSecret(testSecret), BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	for call, err := range everyCall(other) {
		wantReason(t, call, err, BotRefused)
	}
	site.Close()
	if _, err := fake.Do(telegramtest.Command{Do: "write", Chat: 7, Text: "نص"}); err == nil {
		t.Error("a webhook that is gone answered")
	}
	if webhook, err := client.Webhook(ctx); err != nil || webhook.LastError.IsZero() {
		t.Errorf("webhook %+v, %v, want the time of the error", webhook, err)
	}
}
