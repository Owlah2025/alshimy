//go:build integration

package questions

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/telegram"
	"github.com/Owlah2025/alshimy/backend/internal/telegram/telegramtest"
)

const askersChat = int64(100000001)

// chats is a courier with both ways: a Telegram in memory behind our real client,
// and the emails of resend.
type chats struct {
	*resend
	telegram *telegramtest.Server
	client   *telegram.Client
	// killedAt ends the worker around the given call of the bot, counted from 1:
	// before Telegram has the message, or after it.
	killedAt int
	after    bool
	sent     int
	// during runs when a message is there, before the worker knows it.
	during func()
	away   func()
}

func (c *chats) around(call func() error) error {
	c.sent++
	if c.sent == c.killedAt && !c.after {
		runtime.Goexit()
	}
	err := call()
	if c.sent == c.killedAt {
		runtime.Goexit()
	}
	if c.during != nil {
		c.during()
	}
	return err
}

func (c *chats) SendMessage(ctx context.Context, chat int64, text string, button *telegram.Button) error {
	return c.around(func() error { return c.client.SendMessage(ctx, chat, text, button) })
}

func (c *chats) SendVoice(ctx context.Context, chat int64, voice telegram.Voice, button *telegram.Button) error {
	return c.around(func() error { return c.client.SendVoice(ctx, chat, voice, button) })
}

func newChats(f *fixture) *chats {
	f.Helper()
	c := &chats{resend: newResend(f)}
	c.telegram, c.client, c.away = testBot(f.T, 300*time.Millisecond)
	courier, err := NewCourier(f.pool, f.links, c.courier.post, &Chats{Bot: c, Recordings: f.stored, PublicOrigin: testOrigin})
	if err != nil {
		f.Fatal(err)
	}
	courier.clock, courier.between = c.courier.clock, 0
	c.courier = courier
	if err := c.client.SetWebhook(f.ctx, testOrigin); err != nil {
		f.Fatal(err)
	}
	f.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "alshimy_example_bot"}')`)
	c.meet(askersChat)
	return c
}

// meet is somebody who wrote to the bot, so that it may write to them.
func (c *chats) meet(chat int64) {
	c.Helper()
	// The site is not there and takes no message, but Telegram knows the chat now.
	_, _ = c.telegram.Do(telegramtest.Command{Do: "write", Chat: chat, Text: "x"})
}

// order tells the Telegram in memory how to behave.
func (c *chats) order(command telegramtest.Command) {
	c.Helper()
	if _, err := c.telegram.Do(command); err != nil {
		c.Fatal(err)
	}
}

// answered is a question that waits for the bot, and its answer.
func (c *chats) answered(admin content.Actor, answer Draft) Question {
	c.Helper()
	c.now = c.now.Add(time.Second)
	question := c.asked(admin, func(s *Submission) { s.Channel = ByTelegram })
	c.exec(`UPDATE questions SET telegram_chat_id = $2, telegram_linked_at = now() WHERE id = $1::uuid`, question.ID, askersChat)
	answer.Visibility = ForAsker
	sent := c.saved(c.service.Send(c.ctx, admin, question.ID, 1, answer))
	if sent.Deliveries[0].Channel != ByTelegram {
		c.Fatalf("the answer goes by %s", sent.Deliveries[0].Channel)
	}
	return sent
}

// spoken is a recording whose file for Telegram is in the storage.
func (c *chats) spoken() *string {
	c.Helper()
	voice := c.recording()
	c.stored["voice/"+voice+"/0123456789abcdef01234567/answer.ogg"] = "OggS" + strings.Repeat("x", 100)
	return &voice
}

// got is what is in the chat, each message as its kind and its first words.
func (c *chats) got() []telegramtest.Message { return c.telegram.Messages(askersChat) }

// ways is every sending of a question, the first one first.
func (c *chats) ways(question string) string {
	c.Helper()
	var all string
	if err := c.pool.QueryRow(c.ctx, `
		SELECT string_agg(channel || ' ' || status || COALESCE(' ' || reason, ''), ', ' ORDER BY created_at, channel DESC)
		  FROM answer_deliveries WHERE question_id = $1::uuid`, question).Scan(&all); err != nil {
		c.Fatal(err)
	}
	return all
}

func (c *chats) wantWays(question, want string) {
	c.Helper()
	if got := c.ways(question); got != want {
		c.Errorf("the sendings are %q, want %q", got, want)
	}
}

// killAt lets a worker begin and ends it at one of its calls.
func (c *chats) killAt(call int, after bool) {
	c.Helper()
	survived := false
	done := make(chan struct{})
	c.sent, c.killedAt, c.after = 0, call, after
	go func() {
		defer close(done)
		_, _ = c.courier.Deliver(c.ctx)
		survived = true
	}()
	<-done
	c.killedAt = 0
	if survived {
		c.Fatalf("the worker did not end at call %d", call)
	}
}

// FR-023: a text, a lesson and a recording, and at the end the way to the page.
func TestAnAnswerArrivesOnTelegram(t *testing.T) {
	f := newFixture(t)
	c := newChats(f)
	admin := f.admin("مشرف تجريبي")
	lesson, _ := f.lessons()
	minute := 760
	question := c.answered(admin, Draft{Text: "[نص رد الشيخ]", VoiceID: c.spoken(), ItemID: &lesson, ItemAtSec: &minute})
	if n := c.deliver(); n != 1 {
		t.Fatalf("%d sendings", n)
	}
	c.want(question.ID, "sent, 0 failed")
	c.wantWays(question.ID, "telegram sent")
	got := c.got()
	if len(got) != 2 {
		t.Fatalf("the chat has %+v", got)
	}
	text, voice := got[0], got[1]
	if text.Kind != "text" || text.Button != "" || text.Text != "الرد على سؤالك "+question.Code+"\n\n[نص رد الشيخ]\n\nدرس ليه علاقة بسؤالك: درس تجريبي، من الدقيقة 12:40\n"+
		testOrigin+"/series/%D8%B3%D9%84%D8%B3%D9%84%D8%A9-%D8%AA%D8%AC%D8%B1%D9%8A%D8%A8%D9%8A%D8%A9/4" {
		t.Errorf("the text is %+v", text)
	}
	if voice.Kind != "voice" || voice.DurationSec != 108 || voice.Bytes != 104 || voice.Text != "رد صوتي على سؤالك "+question.Code || voice.Button != "افتح صفحة المتابعة" {
		t.Errorf("the recording is %+v", voice)
	}
	token, ours := strings.CutPrefix(voice.ButtonURL, testOrigin+"/ask/track/")
	if page, err := f.service.Track(f.ctx, token); !ours || err != nil || page.Code != question.Code || page.Delivery == nil || page.Delivery.Channel != ByTelegram || page.Delivery.State != DeliverySent {
		t.Errorf("the button opens %+v, %v", page, err)
	}
	var address, body string
	if err := f.pool.QueryRow(f.ctx, `SELECT email, body FROM questions WHERE id = $1::uuid`, question.ID).Scan(&address, &body); err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{address, body, "سائل تجريبي", question.ID, "voice/"} {
		if strings.Contains(fmt.Sprint(got), private) {
			t.Errorf("the chat has %q", private)
		}
	}
	if len(c.arrived) != 0 {
		t.Errorf("%d emails as well", len(c.arrived))
	}

	// 10,000 characters are several messages, and only the last one has the button.
	long := c.answered(admin, Draft{Text: strings.TrimSpace(strings.Repeat("كلمة ", 2000))})
	c.deliver()
	c.want(long.ID, "sent, 0 failed")
	pieces := c.got()[2:]
	if len(pieces) != 3 || pieces[0].Button != "" || pieces[1].Button != "" || pieces[2].Button == "" || !strings.HasPrefix(pieces[0].Text, "الرد على سؤالك "+long.Code+"\n\nكلمة") {
		t.Errorf("a long answer is %d messages", len(pieces))
	}
}

// FR-024, contracts/delivery.md: what each answer of Telegram leads to.
func TestWhatTelegramSays(t *testing.T) {
	f := newFixture(t)
	c := newChats(f)
	admin := f.admin("مشرف تجريبي")
	const other = int64(100000002)

	blocked := c.answered(admin, written("[نص رد الشيخ]"))
	c.order(telegramtest.Command{Do: "block", Chat: askersChat})
	c.deliver()
	c.wantWays(blocked.ID, "telegram failed chat_gone, email sent")
	if len(c.arrived) != 1 || !strings.Contains(c.arrived[0].text, "[نص رد الشيخ]") {
		t.Errorf("%d emails", len(c.arrived))
	}
	c.order(telegramtest.Command{Do: "reset"})
	c.meet(askersChat)

	unknown := c.answered(admin, written("[نص رد الشيخ]"))
	f.exec(`UPDATE questions SET telegram_chat_id = $2 WHERE id = $1::uuid`, unknown.ID, other)
	c.deliver()
	c.wantWays(unknown.ID, "telegram failed chat_gone, email sent")

	// Who forbids recordings gets the link.
	silent := c.answered(admin, Draft{Text: "[نص رد الشيخ]", VoiceID: c.spoken()})
	c.order(telegramtest.Command{Do: "refuse_voice", Chat: askersChat})
	c.deliver()
	c.wantWays(silent.ID, "telegram sent voice_refused")
	if got := c.got(); len(got) != 2 || got[1].Kind != "text" || got[1].Text != "رد صوتي على سؤالك "+silent.Code+". اسمعه في صفحة المتابعة." || got[1].Button == "" {
		t.Errorf("without recordings: %+v", got)
	}
	c.order(telegramtest.Command{Do: "reset"})
	c.meet(askersChat)

	slow := c.answered(admin, written("[نص رد الشيخ]"))
	c.order(telegramtest.Command{Do: "slow_down", Seconds: 17})
	c.deliver()
	c.want(slow.ID, "waiting, 0 failed, slow_down, in 17s")
	f.now = f.now.Add(17 * time.Second)
	c.deliver()
	c.want(slow.ID, "sent, 0 failed")
	if got := c.got(); len(got) != 1 {
		t.Errorf("slowed down: %+v", got)
	}

	// The token ended. After the last try the answer goes by email.
	c.order(telegramtest.Command{Do: "fail", Times: 4, Status: 401})
	noToken := c.answered(admin, written("[نص رد الشيخ]"))
	for _, state := range []string{"waiting, 1 failed, bot_refused, in 5m0s", "waiting, 2 failed, bot_refused, in 30m0s", "waiting, 3 failed, bot_refused, in 3h0m0s"} {
		c.deliver()
		c.want(noToken.ID, state)
		f.now = f.now.Add(3 * time.Hour)
	}
	c.deliver()
	c.wantWays(noToken.ID, "telegram failed bot_refused, email sent")

	// A message that Telegram does not understand would be refused again.
	c.order(telegramtest.Command{Do: "fail", Status: 400})
	refused := c.answered(admin, written("[نص رد الشيخ]"))
	c.deliver()
	c.wantWays(refused.ID, "telegram failed service, email sent")

	// The recording is not in the storage.
	lost := c.answered(admin, Draft{VoiceID: c.spoken()})
	for key := range f.stored {
		if strings.HasSuffix(key, "answer.ogg") {
			delete(f.stored, key)
		}
	}
	before := len(c.got())
	c.deliver()
	c.want(lost.ID, "waiting, 1 failed, service, in 5m0s")
	if len(c.got()) != before {
		t.Error("something arrived without the recording")
	}
	f.exec(`UPDATE answer_deliveries SET status = 'cancelled' WHERE status = 'waiting'`)

	c.away()
	away := c.answered(admin, written("[نص رد الشيخ]"))
	c.deliver()
	c.want(away.ID, "waiting, 1 failed, network, in 5m0s")
}

// FR-025: what nobody knows the end of is sent once more after half an hour, and
// never twice more.
func TestAPartWithoutAnEnd(t *testing.T) {
	f := newFixture(t)
	c := newChats(f)
	admin := f.admin("مشرف تجريبي")
	for name, order := range map[string]telegramtest.Command{
		"taken, and a 502":       {Do: "fail", Status: 502, Stored: true},
		"taken, and no answer":   {Do: "hang"},
		"not taken, and a 502":   {Do: "fail", Status: 502},
		"nothing that says what": {Do: "fail", Status: 307},
	} {
		c.order(telegramtest.Command{Do: "reset"})
		c.meet(askersChat)
		stored := 0
		if order.Stored || order.Do == "hang" {
			stored = 1
		}
		question := c.answered(admin, Draft{Text: "[نص رد الشيخ]", VoiceID: c.spoken()})
		c.order(order)
		c.deliver()
		c.want(question.ID, "waiting, 0 failed, unclear, in 30m0s")
		f.now = f.now.Add(30*time.Minute - time.Second)
		if n := c.deliver(); n != 0 || len(c.got()) != stored {
			t.Errorf("%s: %d messages before the half hour is over", name, len(c.got()))
		}
		f.now = f.now.Add(time.Second)
		c.deliver()
		c.want(question.ID, "sent, 0 failed")
		if got := c.got(); len(got) != stored+2 || got[len(got)-1].Kind != "voice" {
			t.Errorf("%s: %+v", name, got)
		}

		// The second time an admin decides, and no email repeats it all.
		again := c.answered(admin, Draft{Text: "[نص رد الشيخ]", VoiceID: c.spoken()})
		order.Times = 2
		c.order(order)
		c.deliver()
		f.now = f.now.Add(30 * time.Minute)
		c.deliver()
		c.wantWays(again.ID, "telegram failed unclear")
		f.now = f.now.Add(48 * time.Hour)
		if n := c.deliver(); n != 0 {
			t.Errorf("%s: it goes on by itself", name)
		}
	}
	if len(c.arrived) != 0 {
		t.Errorf("%d emails", len(c.arrived))
	}
}

// FR-025, SC-006: a worker that is killed anywhere, a hundred times each. What is
// missing is sent; a part that was on its way is there twice at most.
func TestAKilledWorkerOnTelegram(t *testing.T) {
	const each = 100
	f := newFixture(t)
	c := newChats(f)
	admin := f.admin("مشرف تجريبي")
	text := strings.TrimSpace(strings.Repeat("كلمة ", 1000)) // two pieces, and the recording
	for call := 1; call <= 3; call++ {
		for _, after := range []bool{false, true} {
			f.exec(`DELETE FROM questions`)
			c.order(telegramtest.Command{Do: "reset"})
			c.meet(askersChat)
			codes := map[string]bool{}
			for range each {
				codes[c.answered(admin, Draft{Text: text, VoiceID: c.spoken()}).Code] = true
				c.killAt(call, after)
			}
			if n := c.deliver(); n != 0 {
				t.Errorf("killed at %d: %d were taken from a worker that may be at work", call, n)
			}
			f.now = f.now.Add(lease)
			c.deliver()
			f.now = f.now.Add(againAfter)
			c.deliver()
			if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE status = 'sent' AND channel = 'telegram' AND parts_done = 3 AND repeated`); n != each {
				t.Errorf("killed at %d, after the call: %t: %d of %d are sent", call, after, n, each)
			}
			firsts, voices, buttons := 0, 0, 0
			for _, message := range c.got() {
				if strings.HasPrefix(message.Text, "الرد على سؤالك ") {
					firsts++
				}
				if message.Kind == "voice" {
					voices++
				}
				if message.Button != "" {
					buttons++
				}
			}
			twice := map[bool]int{false: 0, true: each}
			if want := each + map[bool]int{true: twice[after]}[call == 1]; firsts != want {
				t.Errorf("killed at %d, after the call: %t: %d first messages, want %d", call, after, firsts, want)
			}
			if want := each + map[bool]int{true: twice[after]}[call == 3]; voices != want || buttons != want {
				t.Errorf("killed at %d, after the call: %t: %d recordings with %d buttons, want %d", call, after, voices, buttons, want)
			}
			if want := 3*each + twice[after]; len(c.got()) != want {
				t.Errorf("killed at %d, after the call: %t: %d messages, want %d", call, after, len(c.got()), want)
			}
		}
	}
	if len(c.arrived) != 0 {
		t.Errorf("%d emails", len(c.arrived))
	}
}

// A worker that is told to stop ends the part at work, and the next one goes on at
// once. Killed between two parts, nobody repeats anything.
func TestAWorkerThatStopsBetweenTwoParts(t *testing.T) {
	f := newFixture(t)
	c := newChats(f)
	admin := f.admin("مشرف تجريبي")
	question := c.answered(admin, Draft{Text: "[نص رد الشيخ]", VoiceID: c.spoken()})
	c.courier.between = time.Hour
	ctx, stop := context.WithCancel(f.ctx)
	stop()
	// The stop comes after the row was taken: a stopped context cannot ask the database.
	next, found, err := c.courier.take(f.ctx, f.now, []string{"telegram"})
	if err != nil || !found {
		t.Fatal(found, err)
	}
	end, err := c.courier.bring(f.ctx, ctx.Done(), next)
	if err != nil || end.kind != leftOff {
		t.Fatalf("the end is %+v, %v", end, err)
	}
	if err := c.courier.close(f.ctx, next, end, f.now); err != nil {
		t.Fatal(err)
	}
	c.want(question.ID, "waiting, 0 failed, in 0s")
	c.courier.between = 0
	c.deliver()
	c.want(question.ID, "sent, 0 failed")
	if got := c.got(); len(got) != 2 || got[0].Kind != "text" || got[1].Kind != "voice" {
		t.Errorf("the chat has %+v", got)
	}

	// Killed there: the row says that nothing was on its way.
	killed := c.answered(admin, Draft{Text: "[نص رد الشيخ]", VoiceID: c.spoken()})
	f.exec(`UPDATE answer_deliveries SET status = 'sending', claim = gen_random_uuid(), claimed_until = $2, parts_done = 1 WHERE question_id = $1::uuid`, killed.ID, f.now)
	c.deliver()
	c.want(killed.ID, "waiting, 1 failed, timeout, in 5m0s")
	f.now = f.now.Add(5 * time.Minute)
	c.deliver()
	c.want(killed.ID, "sent, 1 failed")
	if got := c.got(); len(got) != 3 || got[2].Kind != "voice" {
		t.Errorf("the chat has %+v", got)
	}
}

// contracts/delivery.md, "Which way": decided again when there is no bot any more.
func TestTheBotIsTakenAwayMeanwhile(t *testing.T) {
	f := newFixture(t)
	c := newChats(f)
	admin := f.admin("مشرف تجريبي")
	for name, change := range map[string][2]string{
		"no token":           {`DELETE FROM service_checks`, `INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "alshimy_example_bot"}')`},
		"a token that ended": {`UPDATE service_checks SET detail = '{"error": "bot_refused"}'`, `UPDATE service_checks SET detail = '{"username": "alshimy_example_bot"}'`},
		"switched off":       {`UPDATE site_settings SET answers_by_telegram = false`, `UPDATE site_settings SET answers_by_telegram = true`},
	} {
		c.arrived = nil
		messages := len(c.got())
		question := c.answered(admin, written("[نص رد الشيخ]"))
		// One that waits for its next try as well.
		c.order(telegramtest.Command{Do: "fail", Status: 502})
		c.deliver()
		c.want(question.ID, "waiting, 0 failed, unclear, in 30m0s")
		f.exec(change[0])
		c.deliver()
		c.wantWays(question.ID, "email sent")
		if len(c.arrived) != 1 || len(c.got()) != messages {
			t.Errorf("%s: %d emails, %d messages", name, len(c.arrived), len(c.got())-messages)
		}
		f.exec(change[1])
	}

	// The worker itself has no bot.
	question := c.answered(admin, written("[نص رد الشيخ]"))
	c.courier.chats = nil
	c.deliver()
	c.wantWays(question.ID, "email sent")
}

// A changed answer stops the sending of the old one between two parts.
func TestAnAnswerThatChangesOnItsWay(t *testing.T) {
	f := newFixture(t)
	c := newChats(f)
	admin := f.admin("مشرف تجريبي")
	question := c.answered(admin, Draft{Text: "[الرد القديم]", VoiceID: c.spoken()})
	c.during = func() {
		c.during = nil
		f.saved(f.service.Change(f.ctx, admin, question.ID, question.Version, Draft{Text: "[الرد الجديد]", Visibility: ForAsker}, false))
	}
	c.deliver()
	c.wantWays(question.ID, "telegram cancelled, telegram sent")
	if got := c.got(); len(got) != 2 || !strings.HasSuffix(got[0].Text, "[الرد القديم]") || got[0].Button != "" || !strings.HasSuffix(got[1].Text, "[الرد الجديد]") || got[1].Button == "" {
		t.Errorf("the chat has %+v", got)
	}

	// The details of the asker go in the middle: nothing more is sent.
	gone := c.answered(admin, Draft{Text: "[نص رد الشيخ]", VoiceID: c.spoken()})
	c.during = func() {
		c.during = nil
		f.exec(`UPDATE questions SET email = NULL, name = NULL, telegram_chat_id = NULL, telegram_linked_at = NULL, start_hash = NULL, personal_deleted_at = now() WHERE id = $1::uuid`, gone.ID)
		f.exec(`UPDATE answer_deliveries SET status = 'cancelled', claim = NULL, claimed_until = NULL WHERE question_id = $1::uuid`, gone.ID)
	}
	c.deliver()
	c.wantWays(gone.ID, "telegram cancelled")
	if got := c.got(); len(got) != 3 {
		t.Errorf("the chat has %+v", got[2:])
	}
}

// A lesson that is hidden between two tries makes the text shorter. The recording
// after it is not lost.
func TestALessonThatIsHiddenBetweenTwoTries(t *testing.T) {
	f := newFixture(t)
	c := newChats(f)
	admin := f.admin("مشرف تجريبي")
	lesson, _ := f.lessons()
	question := c.answered(admin, Draft{Text: strings.Repeat("ن", 3400), VoiceID: c.spoken(), ItemID: &lesson})
	c.killAt(3, false)
	if got := c.got(); len(got) != 2 || !strings.Contains(got[1].Text, "درس تجريبي") {
		t.Fatalf("the chat has %d messages", len(got))
	}
	f.exec(`UPDATE items SET state = 'hidden', hidden_reason = 'manual' WHERE id = $1::uuid`, lesson)
	f.now = f.now.Add(lease)
	c.deliver()
	f.now = f.now.Add(againAfter)
	c.deliver()
	c.want(question.ID, "sent, 0 failed")
	if got := c.got(); len(got) != 3 || got[2].Kind != "voice" || got[2].Button == "" {
		t.Errorf("the chat has %+v", got)
	}
}
