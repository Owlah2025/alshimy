//go:build integration

package exams

import (
	"bytes"
	"context"
	crand "crypto/rand"
	"fmt"
	"math/rand/v2"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/telegram"
	"github.com/Owlah2025/alshimy/backend/internal/telegram/telegramtest"
)

const (
	testBotToken = "123456789:a-made-up-token-of-a-bot-for-tests-only"
	testOrigin   = "https://alshimy.example.com"
)

// news is the exams with a bot: a Telegram in memory, our client of it and the
// loop that sends results.
type news struct {
	*fixture
	service *telegramtest.Server
	client  *telegram.Client
	away    func()
	notices *Notices
	chats   int64
}

func newNews(t *testing.T) *news {
	t.Helper()
	n := &news{fixture: newFixture(t), service: telegramtest.New(testBotToken, ""), chats: 200000000}
	server := httptest.NewServer(n.service)
	t.Cleanup(server.Close)
	n.away = server.Close
	client, err := telegram.New(telegram.Options{
		Token: config.NewSecret(testBotToken), WebhookSecret: config.NewSecret("a-made-up-secret-of-the-webhook-_1"), BaseURL: server.URL, Timeout: 300 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	n.client = client
	if n.notices, err = NewNotices(n.pool, client, testOrigin+"/"); err != nil {
		t.Fatal(err)
	}
	n.notices.now = func() time.Time { return n.now }
	n.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username":"alshimy_example_bot"}')`)
	return n
}

// opened is a chat in which somebody once pressed Start: the bot may write there.
func (n *news) opened() int64 {
	n.Helper()
	n.chats++
	n.order(telegramtest.Command{Do: "press_start", Chat: n.chats})
	return n.chats
}

func (n *news) order(command telegramtest.Command) {
	n.Helper()
	// Nobody listens at the webhook, so the fake says so. The chat is open all the same.
	if _, err := n.service.Do(command); err != nil && command.Do != "press_start" {
		n.Fatal(err)
	}
}

func (n *news) connect(account string, chat int64) {
	n.Helper()
	n.exec(`UPDATE accounts SET telegram_chat_id = $2, telegram_linked_at = now(), telegram_dropped_at = NULL WHERE id = $1::uuid`, account, chat)
}

// connected is a student with a chat, and an attempt that waits for its release
// with 8 of 12 points.
func (n *news) connected(name, slug string) (account string, chat int64, whole Whole) {
	n.Helper()
	account, chat = n.student(name), n.opened()
	n.connect(account, chat)
	return account, chat, n.score(n.read(n.submitted(account, slug, both("نص تجريبي 3", "نص تجريبي 4")...)), 4, 2)
}

func (n *news) release(whole Whole) Whole {
	n.Helper()
	points := *whole.Auto
	total := points.Points
	for _, question := range whole.Questions {
		if question.Points != nil {
			total += *question.Points
		}
	}
	return n.marked(n.fixture.service.Release(n.ctx, n.first, whole.ID, whole.Version, total))
}

func (n *news) send() bool {
	n.Helper()
	sent, err := n.notices.Send(n.ctx)
	if err != nil {
		n.Fatalf("sending: %v", err)
	}
	return sent
}

// ledger is what is written down about the messages of one attempt.
func (n *news) ledger(id string) string {
	n.Helper()
	return n.text(`SELECT COALESCE(string_agg(concat_ws(' ', release, status, tries, reason), ', ' ORDER BY release), 'nothing') FROM exam_notices WHERE attempt_id = $1::uuid`, id)
}

func (n *news) wantLedger(when, id, want string) {
	n.Helper()
	if got := n.ledger(id); got != want {
		n.Errorf("%s: the ledger says %q, want %q", when, got, want)
	}
}

func (n *news) chatOf(account string) string {
	n.Helper()
	return n.text(`SELECT concat_ws(' ', COALESCE(telegram_chat_id::text, 'none'), CASE WHEN telegram_dropped_at IS NOT NULL THEN 'dropped' END) FROM accounts WHERE id = $1::uuid`, account)
}

// leaves deletes the account as its student does.
func (n *news) leaves(account string) {
	n.Helper()
	writer, err := outbox.NewWriter("test-v1", bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		n.Fatal(err)
	}
	codes, err := identity.NewEmailCodes(identity.EmailCodesOptions{
		Pool: n.pool, Outbox: writer, Pepper: config.NewSecret(strings.Repeat("p", 32)), TTL: 10 * time.Minute, Now: time.Now, Random: crand.Reader,
	})
	if err != nil {
		n.Fatal(err)
	}
	students, err := identity.NewStudents(n.pool, codes)
	if err != nil {
		n.Fatal(err)
	}
	if err := students.DeleteOwn(n.ctx, identity.AdminAction{
		Principal: identity.Principal{AccountID: account}, Session: identity.Session{AccountID: account, AuthenticatedAt: time.Now()},
		Fresh: time.Minute, RequestID: "request-delete",
	}); err != nil {
		n.Fatal(err)
	}
}

func sentCount(messages []telegramtest.Message) int {
	count := 0
	for _, message := range messages {
		if !message.FromWebhook {
			count++
		}
	}
	return count
}

// US9, FR-041: one message for each release, to the one chat, with the button; and
// nothing without a chat. No email in any case (BR-T1).
func TestAResultGoesToTelegram(t *testing.T) {
	n := newNews(t)
	n.essays("told")
	account, chat, whole := n.connected("told", "told")
	if n.send() {
		t.Error("something is sent before a release")
	}
	n.release(whole)
	n.wantLedger("after the release", whole.ID, "1 waiting 0")
	if notice := n.read(whole.ID).Notice; notice == nil || *notice != "waiting" {
		t.Errorf("the admin reads %v", notice)
	}
	if !n.send() || n.send() {
		t.Error("not exactly one message was due")
	}
	want := telegramtest.Message{Kind: "text", Text: "نتيجة اختبار «سلسلة تجريبية»\n8 من 12 (66%) · ناجح", Button: "افتح حسابي", ButtonURL: testOrigin + "/me"}
	if got := n.service.Messages(chat); !slices.Equal(got, []telegramtest.Message{want}) {
		t.Errorf("the chat got %+v", got)
	}
	n.wantLedger("after it", whole.ID, "1 sent 0")
	if got := n.text(`SELECT concat_ws(' ', sent_at = $2, claim IS NULL, claimed_until IS NULL) FROM exam_notices WHERE attempt_id = $1::uuid`, whole.ID, n.now); got != "t t t" {
		t.Errorf("the row says %s", got)
	}

	// Taken back and released again: another message, about the other result.
	whole = n.marked(n.fixture.service.Reopen(n.ctx, n.first, whole.ID, n.read(whole.ID).Version))
	if n.send() {
		t.Error("something is sent about a result that was taken back")
	}
	n.release(n.score(whole, 1, 0))
	n.send()
	want.Text = "نتيجة اختبار «سلسلة تجريبية»\n3 من 12 (25%) · لم تنجح هذه المرة"
	if got := n.service.Messages(chat); len(got) != 2 || got[1] != want {
		t.Errorf("after the second release the chat got %+v", got)
	}
	n.wantLedger("after the second release", whole.ID, "1 sent 0, 2 sent 0")

	// Nobody without a chat gets one, nor an email.
	silent := n.student("silent")
	lonely := n.score(n.read(n.submitted(silent, "told", both("نص تجريبي 3", "نص تجريبي 4")...)), 1, 1)
	n.release(lonely)
	n.wantLedger("without a chat", lonely.ID, "nothing")
	if got := n.read(lonely.ID).Notice; got != nil {
		t.Errorf("without a chat the admin reads %s", *got)
	}
	// What the server grades alone was on the page at once.
	n.short("counted")
	n.submitted(account, "counted", picked(1, testID(102)))
	if n.send() {
		t.Error("something is due that nobody released")
	}
	if got := n.text(`SELECT concat_ws(' ', (SELECT count(*) FROM exam_notices), (SELECT count(*) FROM outbox_events), (SELECT count(*) FROM email_codes))`); got != "2 0 0" {
		t.Errorf("messages, outbox and codes: %s", got)
	}
}

// Every line of the table in research R14, and what a second try does.
func TestWhatTelegramAnswersToAResult(t *testing.T) {
	n := newNews(t)
	n.essays("answers")
	at := 0
	released := func() (string, int64, string) {
		at++
		account, chat, whole := n.connected(fmt.Sprintf("answers%d", at), "answers")
		n.release(whole)
		return account, chat, whole.ID
	}
	got := func(chat int64) int { return sentCount(n.service.Messages(chat)) }

	// Not done: again after a minute, ten minutes and an hour, and then not any more.
	for name, trouble := range map[string]struct {
		order  telegramtest.Command
		reason string
	}{
		"slow down": {telegramtest.Command{Do: "slow_down", Seconds: 5, Times: 4}, "slow_down"},
		"the token": {telegramtest.Command{Do: "fail", Status: 401, Times: 4}, "bot_refused"},
	} {
		_, chat, id := released()
		n.order(trouble.order)
		for try, pause := range []time.Duration{time.Minute, 10 * time.Minute, time.Hour} {
			if !n.send() || n.send() {
				t.Errorf("%s: try %d did not happen once", name, try+1)
			}
			n.wantLedger(name, id, fmt.Sprintf("1 waiting %d %s", try+1, trouble.reason))
			n.now = n.now.Add(pause - time.Second)
			if n.send() {
				t.Errorf("%s: tried again before %s", name, pause)
			}
			n.now = n.now.Add(time.Second)
		}
		n.send()
		n.wantLedger(name+", the last try", id, "1 failed 4 "+trouble.reason)
		n.now = n.now.Add(48 * time.Hour)
		if n.send() || got(chat) != 0 {
			t.Errorf("%s: sent after the last try", name)
		}
	}

	// A second try is enough when Telegram is well again.
	_, chat, id := released()
	n.order(telegramtest.Command{Do: "slow_down", Seconds: 5})
	n.send()
	n.now = n.now.Add(time.Minute)
	n.send()
	n.wantLedger("the second try", id, "1 sent 1")
	if got(chat) != 1 {
		t.Errorf("the second try sent %d messages", got(chat))
	}

	// Telegram asks for more time than we would give.
	_, _, id = released()
	n.order(telegramtest.Command{Do: "slow_down", Seconds: 1800})
	n.send()
	n.now = n.now.Add(29 * time.Minute)
	if n.send() {
		t.Error("tried again before Telegram wants it")
	}
	n.now = n.now.Add(time.Minute)
	n.send()
	n.wantLedger("after the long pause", id, "1 sent 1")

	// Nobody knows whether it arrived: it is not sent again.
	for name, order := range map[string]telegramtest.Command{
		"5xx": {Do: "fail", Status: 502}, "5xx, and it arrived": {Do: "fail", Status: 500, Stored: true}, "no answer": {Do: "hang"},
	} {
		_, chat, id := released()
		n.order(order)
		n.send()
		n.wantLedger(name, id, "1 unclear 0 unclear")
		n.now = n.now.Add(48 * time.Hour)
		if n.send() || got(chat) > 1 {
			t.Errorf("%s: sent again, %d messages", name, got(chat))
		}
	}

	// The message itself is refused, and would be again.
	account, chat, id := released()
	n.order(telegramtest.Command{Do: "fail", Status: 400})
	n.send()
	n.wantLedger("refused", id, "1 failed 0 refused")
	if got := n.chatOf(account); got != fmt.Sprint(chat) {
		t.Errorf("a refused message left the chat %s", got)
	}

	// The student blocked the bot, or Telegram does not know the chat: the connection
	// ends and "my account" says so (US9, scenario 2). The same chat of a brother stays.
	account, chat, id = released()
	brother := n.student("brother")
	n.connect(brother, chat)
	n.order(telegramtest.Command{Do: "block", Chat: chat})
	n.send()
	n.wantLedger("blocked", id, "1 failed 0 chat_gone")
	if got := n.chatOf(account); got != "none dropped" {
		t.Errorf("after a block the chat is %s", got)
	}
	if got := n.chatOf(brother); got != fmt.Sprint(chat) {
		t.Errorf("the chat of the brother is %s", got)
	}
	if got := n.text(`SELECT string_agg(event_type || ' ' || evidence::text, ', ') FROM identity_security_events WHERE account_id = $1::uuid`, account); got != `TELEGRAM_UNLINKED {"by": "telegram"}` {
		t.Errorf("written down: %s", got)
	}
	account, _, whole := n.connected("unknown", "answers")
	n.connect(account, 999)
	n.release(whole)
	n.send()
	n.wantLedger("a chat that nobody has", whole.ID, "1 failed 0 chat_gone")
	if got := n.chatOf(account); got != "none dropped" {
		t.Errorf("after it the chat is %s", got)
	}

	// No connection was opened, so nothing went out.
	_, _, id = released()
	n.away()
	n.send()
	n.wantLedger("Telegram is away", id, "1 waiting 1 network")
}

// What changes while a message waits, and while it is on its way.
func TestWhatChangesWhileAMessageWaits(t *testing.T) {
	n := newNews(t)
	n.essays("waits")
	at := 0
	released := func() (string, int64, Whole) {
		at++
		account, chat, whole := n.connected(fmt.Sprintf("waits%d", at), "waits")
		return account, chat, n.release(whole)
	}
	nothing := func(name string, chat int64, id, want string) {
		t.Helper()
		n.send()
		n.now = n.now.Add(2 * time.Hour)
		n.send()
		if n.send() || len(n.service.Messages(chat)) != 0 {
			t.Errorf("%s: a message was sent", name)
		}
		n.wantLedger(name, id, want)
	}

	account, chat, whole := released()
	n.exec(`UPDATE accounts SET telegram_chat_id = NULL, telegram_linked_at = NULL WHERE id = $1::uuid`, account)
	nothing("disconnected", chat, whole.ID, "1 cancelled 0 no_chat")

	account, chat, whole = released()
	n.exec(`UPDATE accounts SET status = 'SUSPENDED' WHERE id = $1::uuid`, account)
	nothing("a stopped account", chat, whole.ID, "1 cancelled 0 account_stopped")

	_, chat, whole = released()
	whole = n.marked(n.fixture.service.Reopen(n.ctx, n.first, whole.ID, whole.Version))
	n.wantLedger("taken back, at once", whole.ID, "1 cancelled 0 reopened")
	nothing("taken back", chat, whole.ID, "1 cancelled 0 reopened")
	n.release(whole)
	n.send()
	n.wantLedger("released again", whole.ID, "1 cancelled 0 reopened, 2 sent 0")

	// It goes to the chat that the account has now.
	account, chat, whole = released()
	other := n.opened()
	n.connect(account, other)
	n.send()
	if len(n.service.Messages(chat)) != 0 || len(n.service.Messages(other)) != 1 {
		t.Errorf("the old chat got %d messages and the new one %d", len(n.service.Messages(chat)), len(n.service.Messages(other)))
	}
	n.wantLedger("another chat", whole.ID, "1 sent 0")

	// The attempt is deleted: its message goes with it.
	_, chat, whole = released()
	n.exec(`DELETE FROM exam_attempts WHERE id = $1::uuid`, whole.ID)
	nothing("a deleted attempt", chat, whole.ID, "nothing")

	// The student deletes the account while the message is on its way, and while
	// Telegram says that the chat is gone: neither brings anything back.
	for name, blocked := range map[string]bool{"sent": false, "refused": true} {
		account, chat, whole = released()
		if blocked {
			n.order(telegramtest.Command{Do: "block", Chat: chat})
		}
		n.notices.bot = &through{to: n.client, during: func() { n.leaves(account) }}
		n.send()
		n.notices.bot = n.client
		if n.send() {
			t.Errorf("deleted on the way, %s: something is left to send", name)
		}
		n.wantLedger("deleted on the way, "+name, whole.ID, "nothing")
		if got := n.chatOf(account); got != "none" {
			t.Errorf("deleted on the way, %s: the chat is %s", name, got)
		}
	}

	// Taken back while the message is on its way, and while Telegram wants to be
	// asked again: the old result does not go out later.
	_, chat, whole = released()
	n.order(telegramtest.Command{Do: "slow_down", Seconds: 5})
	reopens := &through{to: n.client, during: func() {
		n.marked(n.fixture.service.Reopen(n.ctx, n.first, whole.ID, whole.Version))
	}}
	n.notices.bot = reopens
	n.send()
	n.notices.bot = n.client
	nothing("taken back on the way", chat, whole.ID, "1 cancelled 1 reopened")

	// A new chat while the old one says that it is gone: only the old one ends.
	account, chat, whole = released()
	n.order(telegramtest.Command{Do: "block", Chat: chat})
	other = n.opened()
	n.notices.bot = &through{to: n.client, during: func() { n.connect(account, other) }}
	n.send()
	n.notices.bot = n.client
	n.wantLedger("the old chat is gone", whole.ID, "1 failed 0 chat_gone")
	if got := n.chatOf(account); got != fmt.Sprint(other) {
		t.Errorf("the new chat is %s", got)
	}

	// Without a bot, or while the admins have it switched off, a release announces no
	// message, and what waited is not sent weeks later.
	for name, off := range map[string]string{
		"switched off": `UPDATE site_settings SET answers_by_telegram = false`,
		"no bot":       `DELETE FROM service_checks WHERE name = 'telegram'`,
	} {
		_, chat, whole = released()
		_, _, later := n.connected("off"+strings.ReplaceAll(name, " ", ""), "waits")
		n.exec(off)
		later = n.release(later)
		if later.Notice != nil {
			t.Errorf("%s: the admin reads %s", name, *later.Notice)
		}
		nothing(name, chat, whole.ID, "1 cancelled 0 bot_refused")
		// Both are back before the next one, whichever comes first.
		n.exec(`UPDATE site_settings SET answers_by_telegram = true`)
		n.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username":"alshimy_example_bot"}') ON CONFLICT (name) DO NOTHING`)
		if n.send() {
			t.Errorf("%s: sent afterwards", name)
		}
	}
	_, _, whole = released()
	without, err := NewNotices(n.pool, nil, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if sent, err := without.Send(n.ctx); err != nil || sent {
		t.Errorf("a worker without a bot: %t, %v", sent, err)
	}
	n.wantLedger("a worker without a bot", whole.ID, "1 waiting 0")
}

// through does something while a message is on its way.
type through struct {
	to     Messenger
	during func()
}

func (m *through) SendMessage(ctx context.Context, chat int64, text string, button *telegram.Button) error {
	m.during()
	return m.to.SendMessage(ctx, chat, text, button)
}

// deadly is a bot whose worker is killed before, inside or after the call.
type deadly struct {
	to Messenger
	at string
}

func (m *deadly) SendMessage(ctx context.Context, chat int64, text string, button *telegram.Button) error {
	if m.at == "before" {
		runtime.Goexit()
	}
	err := m.to.SendMessage(ctx, chat, text, button)
	if m.at == "after" {
		runtime.Goexit()
	}
	return err
}

// FR-041, SC-009: the worker is killed 100 times before, inside and after the call.
// There is one message at most, and the row says what is known.
func TestTheWorkerDiesWhileItSendsAResult(t *testing.T) {
	n := newNews(t)
	n.essays("dies")
	random := rand.New(rand.NewPCG(7, 41))
	for round := range 100 {
		_, chat, whole := n.connected(fmt.Sprintf("dies%d", round), "dies")
		n.release(whole)
		at := []string{"before", "after"}[random.IntN(2)]
		done := make(chan struct{})
		n.notices.bot = &deadly{to: n.client, at: at}
		go func() {
			defer close(done)
			_, _ = n.notices.Send(n.ctx)
		}()
		<-done
		n.notices.bot = n.client
		n.wantLedger("killed "+at, whole.ID, "1 sending 0")
		// Another worker does not touch what may still be on its way.
		if n.send() {
			t.Errorf("killed %s: another worker took it at once", at)
		}
		n.now = n.now.Add(lease + time.Second)
		n.send()
		n.wantLedger("killed "+at+", later", whole.ID, "1 unclear 0 unclear")
		if got, want := len(n.service.Messages(chat)), map[string]int{"before": 0, "after": 1}[at]; got != want {
			t.Fatalf("killed %s: %d messages", at, got)
		}
	}
}

// The same with the database: the worker is cut at each of its statements, before
// it and after it.
func TestTheDatabaseIsCutWhileAResultIsSent(t *testing.T) {
	n := newNews(t)
	n.essays("cut")
	round := 0
	var chat int64
	var id string
	n.killing(func() {
		round++
		var whole Whole
		_, chat, whole = n.connected(fmt.Sprintf("cut%d", round), "cut")
		id = whole.ID
		n.release(whole)
	}, func(ctx context.Context, service *Service) error {
		notices, err := NewNotices(service.db, n.client, testOrigin)
		if err != nil {
			return err
		}
		notices.now = func() time.Time { return n.now }
		_, err = notices.Send(ctx)
		return err
	}, func(told bool) {
		got, messages := n.ledger(id), len(n.service.Messages(chat))
		if told && (got != "1 sent 0" || messages != 1) {
			t.Errorf("all went well, and the ledger says %s with %d messages", got, messages)
		}
		if messages > 0 && got == "1 waiting 0" {
			t.Errorf("a message went out, and the ledger says %s", got)
		}
		n.now = n.now.Add(lease + time.Second)
		for range 2 {
			n.send()
		}
		got, messages = n.ledger(id), len(n.service.Messages(chat))
		if messages > 1 || got == "1 sent 0" && messages != 1 || got != "1 sent 0" && got != "1 unclear 0 unclear" {
			t.Errorf("later the ledger says %s with %d messages", got, messages)
		}
	})
}

// Two workers for a moment, as in a deployment: each message goes out once.
func TestTwoWorkersSendResults(t *testing.T) {
	n := newNews(t)
	n.essays("twice")
	var chats []int64
	for i := range 20 {
		_, chat, whole := n.connected(fmt.Sprintf("twice%d", i), "twice")
		n.release(whole)
		chats = append(chats, chat)
	}
	done := make(chan error)
	for range 4 {
		go func() {
			for {
				if sent, err := n.notices.Send(n.ctx); err != nil || !sent {
					done <- err
					return
				}
			}
		}()
	}
	for range 4 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	for _, chat := range chats {
		if got := len(n.service.Messages(chat)); got != 1 {
			t.Errorf("a chat got %d messages", got)
		}
	}
}
