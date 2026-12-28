//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
)

const (
	saysResultsCome = "تم الربط ✅ نتايج اختباراتك هتوصلك هنا"
	saysNoSuchLink  = "الرابط ده مش شغال. افتح حسابي ودوس «اربط تليجرام» تاني."
)

// botSite is the students and the bot on one database.
type botSite struct {
	*studentSite
	webhook http.Handler
	links   *questions.Links
}

func newBotSite(t *testing.T) *botSite {
	t.Helper()
	site := newStudentSite(t)
	links, err := questions.NewLinks(config.NewSecret(strings.Repeat("5a", 32)))
	if err != nil {
		t.Fatal(err)
	}
	bot, err := questions.NewBot(site.pool, links, "https://alshimy.example")
	if err != nil {
		t.Fatal(err)
	}
	students, err := identity.NewStudents(site.pool, realEmailCodes(t, site.pool))
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(requestIDMiddleware())
	router.POST("/api/v1/telegram/webhook", (&telegramHandlers{bot: bot, students: students, secret: testWebhookSecret}).webhook)
	site.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username":"alshimy_example_bot"}')`)
	return &botSite{site, router, links}
}

// writes is a person who writes to the bot, and what the bot answers.
func (s *botSite) writes(chat int64, kind, text string) string {
	s.Helper()
	encoded, _ := json.Marshal(text)
	response := callWebhook(s.webhook, fmt.Sprintf(`{"update_id":1,"message":{"chat":{"id":%d,"type":%q},"text":%s}}`, chat, kind, encoded), testWebhookSecret.Expose())
	if response.Code != http.StatusOK {
		s.Fatalf("the webhook answers %d %s", response.Code, response.Body)
	}
	if response.Body.Len() == 0 {
		return ""
	}
	var answer said
	if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil || answer.Chat != chat || len(answer.Buttons.Rows) != 0 {
		s.Fatalf("the webhook answers %s", response.Body)
	}
	return answer.Text
}

func (s *botSite) starts(chat int64, word string) string {
	s.Helper()
	return s.writes(chat, "private", "/start "+word)
}

// link is the word in a new link of a student.
func (b *browser) link() string {
	b.site.Helper()
	answer := b.said(http.StatusCreated, http.MethodPost, "/me/telegram", "")
	address, err := url.Parse(answer["url"].(string))
	if err != nil || address.Scheme != "https" || address.Host != "t.me" || address.Path != "/alshimy_example_bot" || len(address.Query()) != 1 {
		b.site.Fatalf("the link is %v", answer)
	}
	ends, err := time.Parse(time.RFC3339, answer["expires_at"].(string))
	if left := time.Until(ends); err != nil || left < 9*time.Minute || left > 10*time.Minute+time.Second || len(answer) != 2 {
		b.site.Errorf("the link ends in %s, %v", left, answer)
	}
	word := address.Query().Get("start")
	if !strings.HasPrefix(word, "me_") || len(word) != 35 {
		b.site.Errorf("a word with %d signs", len(word))
	}
	return word
}

// telegram is what «حسابي» says about the connection.
func (b *browser) telegram() string {
	b.site.Helper()
	encoded, _ := json.Marshal(b.said(http.StatusOK, http.MethodGet, "/me", "")["telegram"])
	return string(encoded)
}

func (s *botSite) chatOf(b *browser) (chat int64) {
	s.Helper()
	if err := s.pool.QueryRow(context.Background(), `SELECT COALESCE(telegram_chat_id, 0) FROM accounts WHERE id = $1::uuid`, b.account).Scan(&chat); err != nil {
		s.Fatal(err)
	}
	return chat
}

const (
	notLinked = `{"dropped":false,"linked":false}`
	isLinked  = `{"dropped":false,"linked":true}`
)

// FR-011, US9, BR-A5: a link works once, for ten minutes, in a private chat only.
func TestAStudentConnectsTelegram(t *testing.T) {
	site := newBotSite(t)
	const first, second = int64(300000001), int64(300000002)
	me := site.student("student@example.com", "سارة أحمد محمود")
	brother := site.student("brother@example.com", "عمر أحمد محمود")
	if got := me.telegram(); got != notLinked {
		t.Fatalf("before: %s", got)
	}

	word := me.link()
	for name, wrong := range map[string]string{
		"cut": word[:34], "longer": word + "a", "only the beginning": "me_", "one that nobody has": "me_" + strings.Repeat("a", 32), "in capitals": "ME_" + word[3:],
		"twice": word + " " + word,
	} {
		if got := site.starts(first, wrong); got != saysNoSuchLink && !strings.HasPrefix(name, "in capitals") || got == saysResultsCome {
			t.Errorf("%s: the bot says %q", name, got)
		}
	}
	for _, kind := range []string{"group", "supergroup", "channel"} {
		if got := site.writes(first, kind, "/start "+word); got != "" {
			t.Errorf("in a %s the bot says %q", kind, got)
		}
	}
	if got := me.telegram(); got != notLinked {
		t.Fatalf("a wrong word connected: %s", got)
	}

	if got := site.starts(first, word); got != saysResultsCome {
		t.Errorf("the right word: %q", got)
	}
	if got := me.telegram(); got != isLinked || site.chatOf(me) != first {
		t.Errorf("connected: %s, %d", got, site.chatOf(me))
	}
	if got := brother.telegram(); got != notLinked {
		t.Errorf("the other student has %s", got)
	}
	for _, chat := range []int64{first, second} {
		if got := site.starts(chat, word); got != saysNoSuchLink {
			t.Errorf("used again in %d: %q", chat, got)
		}
	}
	if site.chatOf(me) != first {
		t.Error("a used word changed the chat")
	}

	// A family with one telephone: the same chat serves a second account.
	if got := site.starts(first, brother.link()); got != saysResultsCome || site.chatOf(brother) != first || site.chatOf(me) != first {
		t.Errorf("the second account: %q, %d, %d", got, site.chatOf(brother), site.chatOf(me))
	}

	// A new link ends the old one, and moves the connection.
	old, now := me.link(), me.link()
	if got := site.starts(second, old); got != saysNoSuchLink {
		t.Errorf("an old link: %q", got)
	}
	if got := me.telegram(); got != isLinked || site.chatOf(me) != first {
		t.Errorf("a link that waits changes the connection: %s", got)
	}
	if got := site.starts(second, now); got != saysResultsCome || site.chatOf(me) != second {
		t.Errorf("the new link: %q, %d", got, site.chatOf(me))
	}

	late := me.link()
	site.exec(`UPDATE accounts SET telegram_link_expires_at = now() - interval '1 second' WHERE id = $1::uuid`, me.account)
	if got := site.starts(first, late); got != saysNoSuchLink || site.chatOf(me) != second {
		t.Errorf("after ten minutes: %q, %d", got, site.chatOf(me))
	}

	// Disconnected, at any time and more than once. A link that waits ends with it.
	waiting := me.link()
	for range 2 {
		if rec := me.ask(http.MethodDelete, "/me/telegram", ""); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Errorf("disconnecting: %d %s", rec.Code, rec.Body)
		}
	}
	if got := me.telegram(); got != notLinked || site.chatOf(me) != 0 || site.chatOf(brother) != first {
		t.Errorf("disconnected: %s, %d, the other %d", got, site.chatOf(me), site.chatOf(brother))
	}
	if got := site.starts(first, waiting); got != saysNoSuchLink || site.chatOf(me) != 0 {
		t.Errorf("a link from before: %q", got)
	}

	// Telegram refused the last message: the page says so until the next connection.
	site.exec(`UPDATE accounts SET telegram_dropped_at = now() WHERE id = $1::uuid`, me.account)
	if got := me.telegram(); got != `{"dropped":true,"linked":false}` {
		t.Errorf("dropped: %s", got)
	}
	site.starts(first, me.link())
	if got := me.telegram(); got != isLinked {
		t.Errorf("connected again: %s", got)
	}

	// What is written down has neither a chat nor a word.
	var events, hashes string
	if err := site.pool.QueryRow(context.Background(), `
		SELECT string_agg(event_type || ' ' || evidence::text, ', ' ORDER BY occurred_at, event_type),
		       (SELECT count(*)::text FROM accounts WHERE telegram_link_hash IS NOT NULL)
		  FROM identity_security_events WHERE account_id = $1::uuid AND event_type LIKE 'TELEGRAM%'`, me.account).Scan(&events, &hashes); err != nil {
		t.Fatal(err)
	}
	const linked, unlinked = `TELEGRAM_LINKED {"by": "student"}`, `TELEGRAM_UNLINKED {"by": "student"}`
	if want := strings.Join([]string{linked, linked, unlinked, linked}, ", "); events != want || hashes != "0" {
		t.Errorf("written down: %s, and %s hashes are left", events, hashes)
	}
}

// FR-011: the word of a question and the word of a student come to one webhook, and
// neither does what the other is for.
func TestTheBotKnowsQuestionsAndStudentsApart(t *testing.T) {
	site := newBotSite(t)
	const chat = int64(300000003)
	me := site.student("student@example.com", "سارة أحمد محمود")
	question := uuid.New()
	of := site.links.Start(question)
	site.exec(`INSERT INTO questions (id, request_id, code, body, name, email, channel, track_hash, start_hash)
		VALUES ($1, gen_random_uuid(), 'Q-AAAAA', 'سؤال تجريبي للبوت', 'شخص تجريبي', 'asker@example.com', 'telegram', sha256('track'), sha256(convert_to($2, 'UTF8')))`, question, of)

	const unknownQuestion = "الرابط ده مش شغال. افتح صفحة متابعة السؤال ودوس «اربط تليجرام» تاني."
	mine := me.link()
	if got := site.starts(chat, "me_"+of); got != saysNoSuchLink {
		t.Errorf("the word of a question as a student's: %q", got)
	}
	if got := site.starts(chat, mine[3:]); got != unknownQuestion || site.chatOf(me) != 0 {
		t.Errorf("the word of a student as a question's: %q", got)
	}
	if got := site.starts(chat, of); got != "تم الربط ✅ هيوصلك الرد هنا إن شاء الله" || site.chatOf(me) != 0 {
		t.Errorf("the word of the question: %q", got)
	}
	if got := site.starts(chat, mine); got != saysResultsCome || site.chatOf(me) != chat {
		t.Errorf("the word of the student: %q", got)
	}
	if got := site.writes(chat, "private", mine); !strings.HasPrefix(got, "البوت ده بيوصّل الردود بس.") {
		t.Errorf("a word without a start: %q", got)
	}
}

// Without a bot, or while the admins have it switched off, «حسابي» has no line about
// Telegram, and a link is refused. Disconnecting works at any time.
func TestWithoutABotThereIsNothingToConnect(t *testing.T) {
	site := newBotSite(t)
	me := site.student("student@example.com", "سارة أحمد محمود")
	site.starts(300000004, me.link())
	for name, change := range map[string]string{
		"switched off": `UPDATE site_settings SET answers_by_telegram = false`,
		"no name":      `UPDATE service_checks SET detail = detail - 'username'`,
		"no bot":       `DELETE FROM service_checks`,
	} {
		site.exec(change)
		if got := me.telegram(); got != "null" {
			t.Errorf("%s: %s", name, got)
		}
		if refused := me.said(http.StatusConflict, http.MethodPost, "/me/telegram", ""); refused["code"] != "TELEGRAM_OFF" {
			t.Errorf("%s: %v", name, refused)
		}
		site.exec(`UPDATE site_settings SET answers_by_telegram = true`)
	}
	if rec := me.ask(http.MethodDelete, "/me/telegram", ""); rec.Code != http.StatusNoContent || site.chatOf(me) != 0 {
		t.Errorf("disconnecting: %d", rec.Code)
	}
}

// Two presses of Start at the same moment, in two chats: one of them is connected.
func TestTwoChatsPressStartAtOnce(t *testing.T) {
	site := newBotSite(t)
	me := site.student("student@example.com", "سارة أحمد محمود")
	for range 10 {
		word := me.link()
		answers := make([]string, 8)
		var together sync.WaitGroup
		for i := range answers {
			together.Go(func() { answers[i] = site.starts(300000010+int64(i), word) })
		}
		together.Wait()
		connected := 0
		for i, answer := range answers {
			if answer == saysResultsCome {
				connected++
				if site.chatOf(me) != 300000010+int64(i) {
					t.Errorf("chat %d is told that it is connected, and the account has %d", i, site.chatOf(me))
				}
			}
		}
		if connected != 1 {
			t.Errorf("%d chats are connected", connected)
		}
	}
}

// Whoever is stopped cannot connect, and a stopped account keeps no link that works.
func TestAStoppedStudentConnectsNothing(t *testing.T) {
	site := newBotSite(t)
	me := site.student("student@example.com", "سارة أحمد محمود")
	word := me.link()
	site.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, me.account)
	if got := site.starts(300000005, word); got != saysNoSuchLink || site.chatOf(me) != 0 {
		t.Errorf("the bot says %q, the chat is %d", got, site.chatOf(me))
	}
}

// The hourly job takes the hash of a link whose time is over, and nothing else of the account.
func TestLinksThatAreOverAreForgotten(t *testing.T) {
	site := newBotSite(t)
	now := time.Now()
	stored := func() (names string) {
		if err := site.pool.QueryRow(context.Background(), `SELECT coalesce(string_agg(display_name, ' · ' ORDER BY display_name), '') FROM accounts
			WHERE telegram_link_hash IS NOT NULL AND telegram_link_expires_at IS NOT NULL`).Scan(&names); err != nil {
			t.Fatal(err)
		}
		return names
	}
	first, second := site.student("first@example.com", "طالب تجريبي أول"), site.student("second@example.com", "طالب تجريبي ثان")
	site.starts(71, first.link())
	first.link()
	second.link()
	site.exec(`UPDATE accounts SET telegram_link_expires_at = telegram_link_expires_at + interval '5 minutes' WHERE display_name = 'طالب تجريبي ثان'`)
	for _, step := range []struct {
		after time.Duration
		want  string
	}{{9 * time.Minute, "طالب تجريبي أول · طالب تجريبي ثان"}, {11 * time.Minute, "طالب تجريبي ثان"}, {16 * time.Minute, ""}} {
		if err := identity.CleanTelegramLinks(context.Background(), site.pool, now.Add(step.after)); err != nil {
			t.Fatal(err)
		}
		if got := stored(); got != step.want {
			t.Errorf("after %s there are links of %q, want %q", step.after, got, step.want)
		}
	}
	if chat := site.chatOf(first); chat != 71 {
		t.Errorf("the chat is %d after the cleaning, want 71", chat)
	}
}
