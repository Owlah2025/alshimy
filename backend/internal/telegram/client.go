// Package telegram speaks to the Bot API (spec 006, contracts/delivery.md): five
// calls and nothing else. It knows nothing about questions.
//
// The token of the bot is a part of every address, and Go repeats addresses in
// its errors. So no error of this package wraps another one or holds a text that
// Telegram sent: each is a word of a list.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

const (
	callTimeout  = 20 * time.Second
	voiceTimeout = time.Minute

	maxAnswerBytes = 1 << 20
	// MaxVoiceBytes is more than twice what ten minutes of our recordings need.
	MaxVoiceBytes = 10 << 20
)

// Reason is why a call did not end well.
type Reason string

const (
	// Network: no connection was opened, so Telegram got nothing.
	Network Reason = "network"
	// Unclear: nobody knows whether Telegram did it. The connection ended, no
	// answer came in time, or it was a 5xx, which can come after the message was
	// taken.
	Unclear Reason = "unclear"
	// SlowDown: not done, and RetryAfter says when to ask again.
	SlowDown Reason = "slow_down"
	// ChatGone: the person blocked the bot, or there is no such chat.
	ChatGone Reason = "chat_gone"
	// VoiceRefused: the recording alone is refused. Some people forbid them.
	VoiceRefused Reason = "voice_refused"
	// BotRefused: the token is not good any more.
	BotRefused Reason = "bot_refused"
	// Refused: not done, and the same call would be refused again.
	Refused Reason = "refused"
)

// Error holds nothing that came from outside but the number of the answer.
type Error struct {
	Call       string
	Reason     Reason
	Status     int
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	return fmt.Sprintf("telegram: %s: %s (%d)", e.Call, e.Reason, e.Status)
}

// ReasonOf gives the word of an error of this package, and Unclear for any other.
func ReasonOf(err error) Reason {
	var failure *Error
	if errors.As(err, &failure) {
		return failure.Reason
	}
	return Unclear
}

// RetryAfter is how long Telegram asks to wait, and 0 when it does not.
func RetryAfter(err error) time.Duration {
	var failure *Error
	if errors.As(err, &failure) {
		return failure.RetryAfter
	}
	return 0
}

type Options struct {
	Token         config.Secret
	WebhookSecret config.Secret
	BaseURL       string
	// Timeout is for tests; it stands in for both limits.
	Timeout time.Duration
}

type Client struct {
	token, secret       config.Secret
	baseURL             string
	http                *http.Client
	timeout, voiceLimit time.Duration
}

func New(options Options) (*Client, error) {
	if options.Token.IsEmpty() || options.WebhookSecret.IsEmpty() {
		return nil, errors.New("telegram: a token and the secret of the webhook are required")
	}
	base, err := url.Parse(options.BaseURL)
	if err != nil || base.Host == "" {
		return nil, errors.New("telegram: the address of the API is not absolute")
	}
	client := &Client{
		token: options.Token, secret: options.WebhookSecret, baseURL: options.BaseURL,
		timeout: callTimeout, voiceLimit: voiceTimeout,
	}
	if options.Timeout > 0 {
		client.timeout, client.voiceLimit = options.Timeout, options.Timeout
	}
	// A connection of its own for every call: only then "no connection was opened"
	// says for certain that nothing was sent. There are a few calls a minute.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = true
	client.http = &http.Client{
		Transport: transport,
		// The address is fixed. Following a redirect would hand an answer to
		// whatever host was named.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return client, nil
}

// String and GoString stand in for the fields: fmt does not ask a Secret in an
// unexported field to hide itself.
func (c Client) String() string   { return "telegram.Client" }
func (c Client) GoString() string { return c.String() }

var usernameForm = regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9_]{3,31}\z`)

// Username is the bot's name, for the link that opens it.
func (c *Client) Username(ctx context.Context) (string, error) {
	var bot struct {
		Username string `json:"username"`
	}
	if err := c.call(ctx, "getMe", struct{}{}, &bot); err != nil {
		return "", err
	}
	if !usernameForm.MatchString(bot.Username) {
		return "", &Error{Call: "getMe", Reason: Unclear, Status: http.StatusOK}
	}
	return bot.Username, nil
}

// Webhook is what Telegram knows of the address it calls.
type Webhook struct {
	URL     string
	Waiting int
	// LastError is when Telegram could not reach it, zero for never. Its text is
	// left out: it can name addresses.
	LastError time.Time
}

func (c *Client) Webhook(ctx context.Context) (Webhook, error) {
	var info struct {
		URL     string `json:"url"`
		Waiting int    `json:"pending_update_count"`
		Error   int64  `json:"last_error_date"`
	}
	if err := c.call(ctx, "getWebhookInfo", struct{}{}, &info); err != nil {
		return Webhook{}, err
	}
	webhook := Webhook{URL: info.URL, Waiting: info.Waiting}
	if info.Error > 0 {
		webhook.LastError = time.Unix(info.Error, 0).UTC()
	}
	return webhook, nil
}

// SetWebhook names the address that Telegram calls with every message, and what
// it shows there so that we know it.
func (c *Client) SetWebhook(ctx context.Context, address string) error {
	return c.call(ctx, "setWebhook", struct {
		URL            string   `json:"url"`
		Secret         string   `json:"secret_token"`
		Allowed        []string `json:"allowed_updates"`
		MaxConnections int      `json:"max_connections"`
	}{address, c.secret.Expose(), []string{"message"}, 5}, nil)
}

// Button is one link under a message.
type Button struct{ Text, URL string }

type keyboard struct {
	Rows [][]keyboardButton `json:"inline_keyboard"`
}

type keyboardButton struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

func (b *Button) markup() *keyboard {
	if b == nil {
		return nil
	}
	return &keyboard{[][]keyboardButton{{{b.Text, b.URL}}}}
}

// message is plain text: nothing in it is read as formatting, and a link in it
// gets no preview.
type message struct {
	Chat    int64     `json:"chat_id"`
	Text    string    `json:"text"`
	Preview preview   `json:"link_preview_options"`
	Markup  *keyboard `json:"reply_markup,omitempty"`
}

type preview struct {
	Disabled bool `json:"is_disabled"`
}

func newMessage(chat int64, text string, button *Button) message {
	return message{Chat: chat, Text: text, Preview: preview{Disabled: true}, Markup: button.markup()}
}

func (c *Client) SendMessage(ctx context.Context, chat int64, text string, button *Button) error {
	return c.call(ctx, "sendMessage", newMessage(chat, text, button), nil)
}

// Voice is a recording as OGG with Opus, which Telegram plays as a voice message.
type Voice struct {
	Content     []byte
	DurationSec int
	Caption     string
}

func (c *Client) SendVoice(ctx context.Context, chat int64, voice Voice, button *Button) error {
	if len(voice.Content) == 0 || len(voice.Content) > MaxVoiceBytes {
		return &Error{Call: "sendVoice", Reason: VoiceRefused}
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	fields := [][2]string{
		{"chat_id", strconv.FormatInt(chat, 10)}, {"duration", strconv.Itoa(voice.DurationSec)}, {"caption", voice.Caption},
	}
	if button != nil {
		markup, err := json.Marshal(button.markup())
		if err != nil {
			return &Error{Call: "sendVoice", Reason: Refused}
		}
		fields = append(fields, [2]string{"reply_markup", string(markup)})
	}
	for _, field := range fields {
		_ = form.WriteField(field[0], field[1])
	}
	file, err := form.CreateFormFile("voice", "answer.ogg")
	if err != nil {
		return &Error{Call: "sendVoice", Reason: Refused}
	}
	_, _ = file.Write(voice.Content)
	_ = form.Close()
	return c.post(ctx, "sendVoice", form.FormDataContentType(), body.Bytes(), c.voiceLimit, nil)
}

func (c *Client) call(ctx context.Context, call string, input, into any) error {
	body, err := json.Marshal(input)
	if err != nil {
		return &Error{Call: call, Reason: Refused}
	}
	return c.post(ctx, call, "application/json", body, c.timeout, into)
}

func (c *Client) post(ctx context.Context, call, contentType string, body []byte, limit time.Duration, into any) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var opened atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { opened.Store(true) }})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/bot"+c.token.Expose()+"/"+call, bytes.NewReader(body))
	if err != nil {
		return &Error{Call: call, Reason: Network}
	}
	request.Header.Set("Content-Type", contentType)
	response, err := c.http.Do(request)
	if err != nil {
		if opened.Load() {
			return &Error{Call: call, Reason: Unclear}
		}
		return &Error{Call: call, Reason: Network}
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes+1))
	var answer struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	readable := err == nil && len(raw) <= maxAnswerBytes && json.Unmarshal(raw, &answer) == nil
	if response.StatusCode != http.StatusOK {
		failure := &Error{Call: call, Reason: refusal(call, response.StatusCode, answer.Description), Status: response.StatusCode}
		if failure.Reason == SlowDown {
			failure.RetryAfter = time.Duration(max(1, answer.Parameters.RetryAfter)) * time.Second
		}
		return failure
	}
	if !readable || !answer.OK || (into != nil && json.Unmarshal(answer.Result, into) != nil) {
		return &Error{Call: call, Reason: Unclear, Status: response.StatusCode}
	}
	return nil
}

// What Telegram's 400 says when the chat is the reason. The texts are in no list
// of theirs, so an unknown one is only Refused.
var aboutTheChat = []string{
	"chat not found", "user not found", "chat_id is empty", "peer_id_invalid", "input_user_deactivated",
	"user_is_blocked", "user is deactivated", "group chat was upgraded", "have no rights to send",
}

func refusal(call string, status int, description string) Reason {
	switch {
	case status == http.StatusTooManyRequests:
		return SlowDown
	case status == http.StatusUnauthorized, status == http.StatusNotFound:
		return BotRefused
	case status == http.StatusForbidden:
		return ChatGone
	case status < 400 || status >= 500:
		return Unclear
	}
	description = strings.ToLower(description)
	for _, text := range aboutTheChat {
		if strings.Contains(description, text) {
			return ChatGone
		}
	}
	if call == "sendVoice" {
		return VoiceRefused
	}
	return Refused
}
