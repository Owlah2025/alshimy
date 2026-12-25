// Package telegramtest is a Telegram in memory, for tests only (spec 006,
// contracts/delivery.md, "Telegram in memory"). It answers the calls that
// internal/telegram makes as the pages of the Bot API describe, calls the
// registered webhook, and takes orders: from Go with Do, from outside with
// POST /do. GET /do says what was called.
package telegramtest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// Username is the bot's name.
const Username = "alshimy_example_bot"

const (
	maxText    = 4096
	maxCaption = 1024
	// A connection of 20 seconds is what our client waits.
	webhookTimeout = 10 * time.Second
)

// Message is one that a chat got.
type Message struct {
	Kind string `json:"kind"`
	// Text is the caption of a recording.
	Text        string `json:"text"`
	DurationSec int    `json:"duration_sec,omitempty"`
	Bytes       int    `json:"bytes,omitempty"`
	Button      string `json:"button,omitempty"`
	ButtonURL   string `json:"button_url,omitempty"`
	// FromWebhook tells an answer in the reply to a call of the webhook.
	FromWebhook bool `json:"from_webhook,omitempty"`
}

// Command is one order.
type Command struct {
	Do      string `json:"do"`
	Chat    int64  `json:"chat,omitempty"`
	Payload string `json:"payload,omitempty"`
	Text    string `json:"text,omitempty"`
	Times   int    `json:"times,omitempty"`
	Status  int    `json:"status,omitempty"`
	Stored  bool   `json:"stored,omitempty"`
	Seconds int    `json:"seconds,omitempty"`
}

type trouble struct {
	kind   string
	times  int
	status int
	stored bool
	after  int
}

type Server struct {
	token string
	// WebhookBase stands in the place of scheme and host of the registered
	// address, when it is not reachable from here.
	webhookBase string
	http        *http.Client

	mu       sync.Mutex
	chats    map[int64][]Message
	blocked  map[int64]bool
	noVoice  map[int64]bool
	next     *trouble
	webhook  string
	secret   string
	failed   time.Time
	updateID int64
	calls    []string
}

// New is a Telegram with one bot, whose token this is.
func New(token, webhookBase string) *Server {
	server := &Server{token: token, webhookBase: strings.TrimSuffix(webhookBase, "/"), http: &http.Client{Timeout: webhookTimeout}}
	server.reset()
	return server
}

func (s *Server) reset() {
	s.chats, s.blocked, s.noVoice = map[int64][]Message{}, map[int64]bool{}, map[int64]bool{}
	s.next, s.calls = nil, nil
}

// Messages is what a chat got, in order.
func (s *Server) Messages(chat int64) []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.chats[chat])
}

// Calls are the methods that were called, also those that were refused.
func (s *Server) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// Webhook is the registered address and its secret.
func (s *Server) Webhook() (address, secret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.webhook, s.secret
}

// Do carries out one order. The answer of "messages" is a list.
func (s *Server) Do(command Command) (any, error) {
	switch command.Do {
	case "press_start":
		return nil, s.say(command.Chat, strings.TrimSpace("/start "+command.Payload))
	case "write":
		return nil, s.say(command.Chat, command.Text)
	case "messages":
		messages := s.Messages(command.Chat)
		if messages == nil {
			messages = []Message{}
		}
		return messages, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	times := max(1, command.Times)
	switch command.Do {
	case "reset":
		s.reset()
	case "block":
		s.blocked[command.Chat] = true
	case "refuse_voice":
		s.noVoice[command.Chat] = true
	case "fail":
		if command.Status < 300 || command.Status > 599 {
			return nil, errors.New("fail needs a status from 300 to 599")
		}
		s.next = &trouble{kind: "fail", times: times, status: command.Status, stored: command.Stored}
	case "hang":
		s.next = &trouble{kind: "hang", times: times, stored: true}
	case "slow_down":
		s.next = &trouble{kind: "fail", times: times, status: http.StatusTooManyRequests, after: max(1, command.Seconds)}
	default:
		return nil, fmt.Errorf("no order %q", command.Do)
	}
	return nil, nil
}

// say is a person who writes to the bot: Telegram calls the webhook, and sends
// what stands in the reply.
func (s *Server) say(chat int64, text string) error {
	if chat <= 0 {
		return errors.New("a chat is required")
	}
	s.mu.Lock()
	address, secret := s.webhook, s.secret
	s.updateID++
	update := s.updateID
	delete(s.blocked, chat)
	if _, known := s.chats[chat]; !known {
		s.chats[chat] = []Message{}
	}
	s.mu.Unlock()
	if address == "" {
		return errors.New("no webhook is registered")
	}
	if s.webhookBase != "" {
		parsed, err := url.Parse(address)
		if err != nil {
			return errors.New("the registered address is no address")
		}
		address = s.webhookBase + parsed.RequestURI()
	}
	person := map[string]any{"id": chat, "type": "private", "first_name": "شخص تجريبي"}
	body, err := json.Marshal(map[string]any{"update_id": update, "message": map[string]any{
		"message_id": update, "date": time.Now().Unix(), "chat": person, "text": text,
		"from": map[string]any{"id": chat, "is_bot": false, "first_name": "شخص تجريبي"},
	}})
	if err != nil {
		return err
	}
	request, err := http.NewRequest(http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return errors.New("the registered address is no address")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	response, err := s.http.Do(request)
	if err != nil {
		s.webhookFailed()
		return errors.New("the webhook does not answer")
	}
	defer response.Body.Close()
	reply, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil || response.StatusCode < 200 || response.StatusCode > 299 {
		s.webhookFailed()
		return fmt.Errorf("the webhook answered %d", response.StatusCode)
	}
	if len(bytes.TrimSpace(reply)) == 0 {
		return nil
	}
	var answer struct {
		Method string `json:"method"`
		sendMessage
	}
	if json.Unmarshal(reply, &answer) != nil || answer.Method == "" {
		return nil
	}
	if answer.Method != "sendMessage" {
		return fmt.Errorf("the webhook asks for %s", answer.Method)
	}
	message, _, problem := s.text(answer.sendMessage)
	if problem != "" {
		return errors.New(problem)
	}
	message.FromWebhook = true
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chats[answer.Chat] = append(s.chats[answer.Chat], message)
	return nil
}

func (s *Server) webhookFailed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failed = time.Now()
}

type sendMessage struct {
	Chat      int64   `json:"chat_id"`
	Text      string  `json:"text"`
	ParseMode string  `json:"parse_mode"`
	Markup    *markup `json:"reply_markup"`
}

type markup struct {
	Rows [][]struct {
		Text string `json:"text"`
		URL  string `json:"url"`
	} `json:"inline_keyboard"`
}

func (m *markup) into(message *Message) string {
	if m == nil {
		return ""
	}
	if len(m.Rows) != 1 || len(m.Rows[0]) != 1 {
		return "Bad Request: this Telegram knows one button only"
	}
	button := m.Rows[0][0]
	parsed, err := url.Parse(button.URL)
	if err != nil || parsed.Host == "" || button.Text == "" {
		return "Bad Request: BUTTON_URL_INVALID"
	}
	message.Button, message.ButtonURL = button.Text, button.URL
	return ""
}

// length is how Telegram counts characters.
func length(text string) int { return len(utf16.Encode([]rune(text))) }

func (s *Server) text(input sendMessage) (Message, int, string) {
	message := Message{Kind: "text", Text: input.Text}
	switch {
	case strings.TrimSpace(input.Text) == "":
		return message, http.StatusBadRequest, "Bad Request: message text is empty"
	case length(input.Text) > maxText:
		return message, http.StatusBadRequest, "Bad Request: message is too long"
	case input.ParseMode != "":
		return message, http.StatusBadRequest, "Bad Request: can't parse entities"
	}
	if problem := input.Markup.into(&message); problem != "" {
		return message, http.StatusBadRequest, problem
	}
	return message, http.StatusOK, ""
}

var secretForm = regexp.MustCompile(`\A[A-Za-z0-9_-]{1,256}\z`)

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/do" {
		s.order(w, r)
		return
	}
	method, ours := strings.CutPrefix(r.URL.Path, "/bot"+s.token+"/")
	if !ours {
		// The address of an unknown bot is not found, and its token is not said.
		refuse(w, http.StatusUnauthorized, "Unauthorized", 0)
		return
	}
	s.mu.Lock()
	s.calls = append(s.calls, method)
	now := s.next
	if now != nil {
		if now.times--; now.times == 0 {
			s.next = nil
		}
	}
	s.mu.Unlock()
	if now != nil && !now.stored {
		refuse(w, now.status, "made up", now.after)
		return
	}

	result, status, problem := s.answer(method, r)
	switch {
	case problem != "":
		refuse(w, status, problem, 0)
	case now != nil && now.kind == "hang":
		<-r.Context().Done()
	case now != nil:
		refuse(w, now.status, "made up", now.after)
	default:
		write(w, http.StatusOK, map[string]any{"ok": true, "result": result})
	}
}

func (s *Server) answer(method string, r *http.Request) (any, int, string) {
	switch method {
	case "getMe":
		return map[string]any{"id": 100000000, "is_bot": true, "first_name": "بوت تجريبي", "username": Username}, http.StatusOK, ""
	case "getWebhookInfo":
		s.mu.Lock()
		defer s.mu.Unlock()
		info := map[string]any{"url": s.webhook, "has_custom_certificate": false, "pending_update_count": 0}
		if !s.failed.IsZero() {
			info["last_error_date"], info["last_error_message"] = s.failed.Unix(), "Connection refused"
		}
		return info, http.StatusOK, ""
	case "setWebhook":
		var input struct {
			URL            string   `json:"url"`
			Secret         string   `json:"secret_token"`
			Allowed        []string `json:"allowed_updates"`
			MaxConnections int      `json:"max_connections"`
		}
		if problem := read(r, &input); problem != "" {
			return nil, http.StatusBadRequest, problem
		}
		address, err := url.Parse(input.URL)
		if err != nil || address.Host == "" || !secretForm.MatchString(input.Secret) || input.MaxConnections < 1 || input.MaxConnections > 100 ||
			!slices.Equal(input.Allowed, []string{"message"}) {
			return nil, http.StatusBadRequest, "Bad Request: bad webhook"
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.webhook, s.secret, s.failed = input.URL, input.Secret, time.Time{}
		return true, http.StatusOK, ""
	case "sendMessage":
		var input sendMessage
		if problem := read(r, &input); problem != "" {
			return nil, http.StatusBadRequest, problem
		}
		message, status, problem := s.text(input)
		if problem != "" {
			return nil, status, problem
		}
		return s.deliver(input.Chat, message)
	case "sendVoice":
		return s.voice(r)
	}
	return nil, http.StatusNotFound, "Not Found"
}

func (s *Server) voice(r *http.Request) (any, int, string) {
	if err := r.ParseMultipartForm(50 << 20); err != nil {
		return nil, http.StatusBadRequest, "Bad Request: there is no voice in the request"
	}
	file, header, err := r.FormFile("voice")
	if err != nil {
		return nil, http.StatusBadRequest, "Bad Request: there is no voice in the request"
	}
	defer file.Close()
	first := make([]byte, 4)
	if _, err := io.ReadFull(file, first); err != nil || string(first) != "OggS" {
		return nil, http.StatusBadRequest, "Bad Request: wrong file type"
	}
	var chat int64
	message := Message{Kind: "voice", Text: r.FormValue("caption"), Bytes: int(header.Size)}
	if _, err := fmt.Sscan(r.FormValue("chat_id"), &chat); err != nil {
		return nil, http.StatusBadRequest, "Bad Request: chat_id is empty"
	}
	if _, err := fmt.Sscan(r.FormValue("duration"), &message.DurationSec); err != nil || message.DurationSec < 1 {
		return nil, http.StatusBadRequest, "Bad Request: no duration"
	}
	if length(message.Text) > maxCaption {
		return nil, http.StatusBadRequest, "Bad Request: message caption is too long"
	}
	if raw := r.FormValue("reply_markup"); raw != "" {
		var buttons markup
		if json.Unmarshal([]byte(raw), &buttons) != nil {
			return nil, http.StatusBadRequest, "Bad Request: can't parse reply markup"
		}
		if problem := buttons.into(&message); problem != "" {
			return nil, http.StatusBadRequest, problem
		}
	}
	s.mu.Lock()
	refused := s.noVoice[chat]
	s.mu.Unlock()
	if refused {
		return nil, http.StatusBadRequest, "Bad Request: VOICE_MESSAGES_FORBIDDEN"
	}
	return s.deliver(chat, message)
}

func (s *Server) deliver(chat int64, message Message) (any, int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.blocked[chat] {
		return nil, http.StatusForbidden, "Forbidden: bot was blocked by the user"
	}
	if _, known := s.chats[chat]; !known {
		return nil, http.StatusBadRequest, "Bad Request: chat not found"
	}
	s.chats[chat] = append(s.chats[chat], message)
	return map[string]any{"message_id": len(s.chats[chat]), "chat": map[string]any{"id": chat, "type": "private"}}, http.StatusOK, ""
}

func read(r *http.Request, into any) string {
	if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(into) != nil {
		return "Bad Request: can't parse the request"
	}
	return ""
}

func (s *Server) order(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		address, _ := s.Webhook()
		write(w, http.StatusOK, map[string]any{"calls": append([]string{}, s.Calls()...), "webhook": address})
		return
	}
	var command Command
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
	decoder.DisallowUnknownFields()
	if r.Method != http.MethodPost || decoder.Decode(&command) != nil {
		http.Error(w, "an order is a JSON object with \"do\"", http.StatusBadRequest)
		return
	}
	result, err := s.Do(command)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if result == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	write(w, http.StatusOK, result)
}

func refuse(w http.ResponseWriter, status int, description string, after int) {
	answer := map[string]any{"ok": false, "error_code": status, "description": description}
	if after > 0 {
		answer["parameters"] = map[string]any{"retry_after": after}
	}
	write(w, status, answer)
}

func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
