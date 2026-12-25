//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// said is what the bot answers, and where to.
type said struct {
	Method  string `json:"method"`
	Chat    int64  `json:"chat_id"`
	Text    string `json:"text"`
	Buttons struct {
		Rows [][]struct{ Text, URL string } `json:"inline_keyboard"`
	} `json:"reply_markup"`
}

func (s *askSite) write(chat int64, text string) said {
	s.Helper()
	encoded, _ := json.Marshal(text)
	return s.update(fmt.Sprintf(`{"update_id":1,"message":{"message_id":1,"from":{"id":%d,"first_name":"شخص تجريبي","username":"somebody_example"},"chat":{"id":%d,"type":"private"},"text":%s}}`, chat, chat, encoded))
}

func (s *askSite) update(body string) said {
	s.Helper()
	response := callWebhook(s.router, body, testWebhookSecret.Expose())
	if response.Code != http.StatusOK {
		s.Fatalf("the webhook answers %d %s", response.Code, response.Body)
	}
	var answer said
	if response.Body.Len() > 0 {
		if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil || answer.Method != "sendMessage" {
			s.Fatalf("the webhook answers %s", response.Body)
		}
	}
	return answer
}

// askedByTelegram asks a question whose asker wants the answer in the bot, and
// gives its number, the word of its start and its private page.
func (s *askSite) askedByTelegram(email string) (code, word, track string) {
	s.Helper()
	response := s.send(questionForm(map[string]any{"email": email, "channel": "telegram"}), nil)
	var receipt questionReceipt
	if err := json.Unmarshal(response.Body.Bytes(), &receipt); err != nil || response.Code != http.StatusCreated {
		s.Fatalf("asking: %d %s", response.Code, response.Body)
	}
	var id uuid.UUID
	if err := s.pool.QueryRow(context.Background(), `SELECT id FROM questions WHERE code = $1`, receipt.Code).Scan(&id); err != nil {
		s.Fatal(err)
	}
	return receipt.Code, s.links.Start(id), receipt.Track
}

func (s *askSite) run(statement string, values ...any) {
	s.Helper()
	if _, err := s.pool.Exec(context.Background(), statement, values...); err != nil {
		s.Fatalf("%s: %v", statement, err)
	}
}

// chatOf is the chat that a question knows, and 0 without one.
func (s *askSite) chatOf(code string) (chat int64) {
	s.Helper()
	if err := s.pool.QueryRow(context.Background(), `SELECT COALESCE(telegram_chat_id, 0) FROM questions WHERE code = $1 AND (telegram_chat_id IS NULL) = (telegram_linked_at IS NULL)`, code).Scan(&chat); err != nil {
		s.Fatal(err)
	}
	return chat
}

// FR-029: every line of the table "the bot gets" of contracts/delivery.md.
func TestWhatTheBotAnswers(t *testing.T) {
	site := newAskSite(t, freshHTTPAdmissionPool(t), fixtureHumanCheck(t))
	site.run(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username":"alshimy_example_bot"}')`)
	const (
		first, second = int64(100000001), int64(100000002)
		connected     = "تم الربط ✅ هيوصلك الرد هنا إن شاء الله"
		unknown       = "الرابط ده مش شغال. افتح صفحة متابعة السؤال ودوس «اربط تليجرام» تاني."
		askHere       = "البوت ده بيوصّل الردود بس. اسأل من هنا: https://alshimy.example/ask"
	)
	want := func(name string, got said, chat int64, text, button string) {
		t.Helper()
		address := ""
		if len(got.Buttons.Rows) > 0 {
			address = got.Buttons.Rows[0][0].URL
			if got.Buttons.Rows[0][0].Text != "افتح صفحة المتابعة" {
				t.Errorf("%s: the button says %s", name, got.Buttons.Rows[0][0].Text)
			}
		}
		if got.Chat != chat || got.Text != text || address != button {
			t.Errorf("%s: %+v", name, got)
		}
	}

	code, word, track := site.askedByTelegram("asker@example.com")
	want("a start", site.write(first, "/start "+word), first, connected, "")
	want("the same update again", site.write(first, "/start "+word), first, connected, "")
	want("the same word from another chat", site.write(second, "/start "+word), second, unknown, "")
	if chat := site.chatOf(code); chat != first {
		t.Errorf("the question knows the chat %d", chat)
	}
	for name, wrong := range map[string]string{
		"a word that nobody has": strings.Repeat("a", 32), "half of a word": word[:31], "a longer one": word + "a", "the link of the page": track,
		"two words": word + " " + word,
	} {
		want(name, site.write(first, "/start "+wrong), first, unknown, "")
	}
	want("a start alone", site.write(first, "/start"), first, askHere, "")
	want("a text", site.write(first, "سؤال تجريبي للبوت"), first, askHere, "")
	want("a word without a start", site.write(first, word), first, askHere, "")
	want("a picture", site.update(`{"update_id":2,"message":{"chat":{"id":100000001,"type":"private"},"photo":[{"file_id":"x"}],"caption":"سؤال تجريبي للبوت"}}`), first, askHere, "")
	want("a recording", site.update(`{"update_id":2,"message":{"chat":{"id":100000001,"type":"private"},"voice":{"file_id":"x"}}}`), first, askHere, "")
	for name, update := range map[string]string{
		"a group":           `{"update_id":3,"message":{"chat":{"id":-100,"type":"supergroup"},"text":"/start ` + word + `"}}`,
		"a channel":         `{"update_id":3,"channel_post":{"chat":{"id":-100,"type":"channel"},"text":"/start ` + word + `"}}`,
		"a changed message": `{"update_id":3,"edited_message":{"chat":{"id":100000001,"type":"private"},"text":"/start ` + word + `"}}`,
		"another update":    `{"update_id":3,"my_chat_member":{"chat":{"id":100000001,"type":"private"}}}`,
	} {
		want(name, site.update(update), 0, "", "")
	}

	// The button of a finished question opens its page, also after the key of the links
	// changed, and only in the chat that was first.
	page := func(track string) string { return "https://alshimy.example/ask/track/" + track }
	site.run(`UPDATE questions SET status = 'closed', close_reason = 'unclear', finished_at = now(), track_hash = decode(repeat('00', 32), 'hex') WHERE code = $1`, code)
	want("closed", site.write(first, "/start "+word), first, "السؤال ده اتقفل. التفاصيل هنا:", page(track))
	want("closed, from another chat", site.write(second, "/start "+word), second, unknown, "")
	var opens bool
	if err := site.pool.QueryRow(context.Background(), `SELECT track_hash = sha256(convert_to($2, 'UTF8')) FROM questions WHERE code = $1`, code, track).Scan(&opens); err != nil || !opens {
		t.Errorf("the button opens nothing: %v", err)
	}
	late, lateWord, lateTrack := site.askedByTelegram("late@example.com")
	site.run(`UPDATE questions SET status = 'closed', close_reason = 'unclear', finished_at = now() WHERE code = $1`, late)
	site.run(`UPDATE questions SET status = 'answered', close_reason = NULL WHERE code = $1`, late)
	want("answered before the first start", site.write(second, "/start "+lateWord), second, "الرد على سؤالك وصل. تقدر تشوفه هنا:", page(lateTrack))
	want("then from another chat", site.write(first, "/start "+lateWord), first, unknown, "")

	// Without the details of the asker nobody can be connected any more.
	site.run(`UPDATE questions SET email = NULL, name = NULL, telegram_chat_id = NULL, telegram_linked_at = NULL, start_hash = NULL, personal_deleted_at = now() WHERE code = $1`, late)
	want("the details are gone", site.write(second, "/start "+lateWord), second, unknown, "")
	site.run(`DELETE FROM questions WHERE code = $1`, code)
	want("deleted", site.write(first, "/start "+word), first, unknown, "")
}

// FR-028, FR-039: what somebody writes to the bot stands nowhere afterwards, and
// neither do the word of the start and the chat in the log.
func TestNothingThatIsWrittenToTheBotIsKept(t *testing.T) {
	site := newAskSite(t, freshHTTPAdmissionPool(t), fixtureHumanCheck(t))
	site.run(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username":"alshimy_example_bot"}')`)
	_, word, _ := site.askedByTelegram("asker@example.com")
	site.write(100000001, "كلام خاص للبوت")
	site.write(100000001, "/start كلام خاص للبوت")
	site.write(100000001, "/start "+word)
	callWebhook(site.router, `{"message":{"chat":{"id":100000001,"type":"private"},"text":"كلام خاص للبوت"}}`, "كلام خاص للبوت")

	for _, secret := range []string{"كلام خاص", "somebody_example", "شخص تجريبي", word} {
		if found := tablesWith(t, site.pool, secret); len(found) != 0 {
			t.Errorf("%q stands in %v", secret, found)
		}
	}
	if found := tablesWith(t, site.pool, "100000001"); len(found) != 1 || found[0] != "questions" {
		t.Errorf("the chat stands in %v", found)
	}
	log := site.log.String()
	for _, secret := range []string{"كلام", "somebody_example", "تجريبي", word, "100000001", testWebhookSecret.Expose()} {
		if strings.Contains(log, secret) {
			t.Errorf("the log has %q: %s", secret, log)
		}
	}
}

// tablesWith are the tables in which a text stands anywhere.
func tablesWith(t *testing.T, pool *pgxpool.Pool, text string) []string {
	t.Helper()
	ctx := context.Background()
	rows, err := pool.Query(ctx, `SELECT table_name::text FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var tables, found []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if rows.Err() != nil || len(tables) < 20 {
		t.Fatalf("%d tables, %v", len(tables), rows.Err())
	}
	for _, table := range tables {
		var there bool
		if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %q t WHERE position($1 in t::text) > 0)`, table), text).Scan(&there); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if there {
			found = append(found, table)
		}
	}
	return found
}

// Telegram calls again after a 503, and a start is not lost.
func TestAStartWhileTheDatabaseIsAway(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	site := newAskSite(t, pool, fixtureHumanCheck(t))
	pool.Close()
	response := callWebhook(site.router, `{"message":{"chat":{"id":100000001,"type":"private"},"text":"/start `+strings.Repeat("a", 32)+`"}}`, testWebhookSecret.Expose())
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "DEPENDENCY_UNAVAILABLE") {
		t.Errorf("the webhook answers %d %s", response.Code, response.Body)
	}
}
