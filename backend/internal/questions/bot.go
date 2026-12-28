package questions

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/telegram"
)

// WebhookPath is where Telegram calls us.
const WebhookPath = "/api/v1/telegram/webhook"

// What the bot says (contracts/delivery.md, "The bot").
const (
	saysConnected = "تم الربط ✅ هيوصلك الرد هنا إن شاء الله"
	saysAnswered  = "الرد على سؤالك وصل. تقدر تشوفه هنا:"
	saysClosed    = "السؤال ده اتقفل. التفاصيل هنا:"
	saysUnknown   = "الرابط ده مش شغال. افتح صفحة متابعة السؤال ودوس «اربط تليجرام» تاني."
	saysAskHere   = "البوت ده بيوصّل الردود بس. اسأل من هنا: "
	openTheTrack  = "افتح صفحة المتابعة"
)

// Bot answers what people write to it. It has no token: its answers go out in the
// reply to Telegram's call (research R7).
type Bot struct {
	db     *pgxpool.Pool
	links  *Links
	origin string
}

func NewBot(db *pgxpool.Pool, links *Links, publicOrigin string) (*Bot, error) {
	if db == nil || links == nil || publicOrigin == "" {
		return nil, errors.New("questions: the bot needs a database, the key of the links and the address of the site")
	}
	return &Bot{db: db, links: links, origin: strings.TrimSuffix(publicOrigin, "/")}, nil
}

// Hear is the bot's answer to one message. Nothing of the message is kept.
func (b *Bot) Hear(ctx context.Context, heard telegram.Heard) (*telegram.Answer, error) {
	if !heard.Started || heard.Word == "" {
		return telegram.NewAnswer(heard.Chat, saysAskHere+b.origin+"/ask", nil), nil
	}
	return b.connect(ctx, heard.Chat, heard.Word)
}

// connect gives a question the chat in which its word was said first. The same
// chat may say it again; another one learns no more than about a word that nobody
// has (FR-029). A finished question is connected as well: only then the button to
// its private page goes to nobody but the first.
func (b *Bot) connect(ctx context.Context, chat int64, word string) (*telegram.Answer, error) {
	if !ValidStart(word) {
		return telegram.NewAnswer(chat, saysUnknown, nil), nil
	}
	var id uuid.UUID
	var status string
	var track []byte
	err := b.db.QueryRow(ctx, `
		UPDATE questions SET telegram_chat_id = $2, telegram_linked_at = COALESCE(telegram_linked_at, now())
		 WHERE start_hash = $1 AND COALESCE(telegram_chat_id, $2) = $2
		RETURNING id, status, track_hash`, Digest(word), chat).Scan(&id, &status, &track)
	if errors.Is(err, pgx.ErrNoRows) {
		return telegram.NewAnswer(chat, saysUnknown, nil), nil
	}
	if err != nil {
		return nil, failed("connecting a chat", err)
	}
	var says string
	switch status {
	case "answered":
		says = saysAnswered
	case "closed":
		says = saysClosed
	default:
		return telegram.NewAnswer(chat, saysConnected, nil), nil
	}
	token, err := openingLink(ctx, b.db, b.links, id, track)
	if err != nil {
		return nil, err
	}
	return telegram.NewAnswer(chat, says, trackButton(b.origin, token)), nil
}

// openingLink is the token of a question's private page. After a change of the key
// the computed one is not the stored one. It is sent, so it has to open the page,
// and the old one ends (research R4).
func openingLink(ctx context.Context, db *pgxpool.Pool, links *Links, question uuid.UUID, stored []byte) (string, error) {
	token := links.Track(question)
	if hash := Digest(token); !bytes.Equal(hash, stored) {
		if _, err := db.Exec(ctx, `UPDATE questions SET track_hash = $2 WHERE id = $1`, question, hash); err != nil {
			return "", failed("renewing a link", err)
		}
	}
	return token, nil
}

func trackButton(origin, token string) *telegram.Button {
	return &telegram.Button{Text: openTheTrack, URL: origin + trackPage(token)}
}

func trackPage(token string) string { return "/ask/track/" + token }

// webhookFails is the word of service_checks for "Telegram cannot reach us".
const webhookFails = "webhook"

// silentSince keeps the first moment of a fault while it goes on, for the board of
// the panel.
const silentSince = `CASE WHEN c.ok THEN now() ELSE COALESCE((c.detail->>'since')::timestamptz, c.checked_at) END`

// LookAfterBot asks Telegram who our bot is and whether it still calls us, sets
// what is missing, and writes down what it found (FR-030). Without a client there
// is no bot, and the site offers none. It says false when somebody should look
// again soon.
func LookAfterBot(ctx context.Context, db *pgxpool.Pool, client *telegram.Client, publicOrigin string) (bool, error) {
	if client == nil {
		if _, err := db.Exec(ctx, `DELETE FROM service_checks WHERE name = 'telegram'`); err != nil {
			return false, failed("taking the bot away", err)
		}
		return true, nil
	}
	username, err := client.Username(ctx)
	if err != nil {
		reason := telegram.ReasonOf(err)
		// The name is kept while Telegram is only out of reach. A token that is refused
		// has no bot any more, and answers go by email until there is another one.
		if _, err := db.Exec(ctx, `
			INSERT INTO service_checks AS c (name, ok, detail, checked_at)
			VALUES ('telegram', false, jsonb_build_object('error', $1::text, 'since', now()), now())
			ON CONFLICT (name) DO UPDATE SET ok = false, checked_at = now(),
			       detail = CASE WHEN $2 THEN '{}'::jsonb ELSE c.detail END || jsonb_build_object('error', $1::text, 'since', `+silentSince+`)`,
			string(reason), reason == telegram.BotRefused); err != nil {
			return false, failed("writing down the bot", err)
		}
		return false, nil
	}
	waiting, wrong := lookAtWebhook(ctx, client, strings.TrimSuffix(publicOrigin, "/")+WebhookPath)
	if _, err := db.Exec(ctx, `
		INSERT INTO service_checks AS c (name, ok, detail, checked_at)
		VALUES ('telegram', $1::text IS NULL, jsonb_build_object('username', $2::text, 'waiting', $3::int, 'error', $1::text)
		        || CASE WHEN $1::text IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('since', now()) END, now())
		ON CONFLICT (name) DO UPDATE SET ok = excluded.ok, checked_at = excluded.checked_at,
		       detail = excluded.detail || CASE WHEN excluded.ok THEN '{}'::jsonb ELSE jsonb_build_object('since', `+silentSince+`) END`,
		wrong, username, waiting); err != nil {
		return false, failed("writing down the bot", err)
	}
	return wrong == nil, nil
}

// lookAtWebhook gives how many messages wait at Telegram, and a word when
// something is wrong. It names our address again when Telegram has another one, and
// when it could not reach us: then it may show a secret that we do not know any more.
func lookAtWebhook(ctx context.Context, client *telegram.Client, address string) (waiting int, wrong *string) {
	word := func(reason string) *string { return &reason }
	webhook, err := client.Webhook(ctx)
	if err != nil {
		return 0, word(string(telegram.ReasonOf(err)))
	}
	troubled := !webhook.LastError.IsZero() && time.Since(webhook.LastError) < time.Hour
	if webhook.URL != address || troubled {
		if err := client.SetWebhook(ctx, address); err != nil {
			return webhook.Waiting, word(string(telegram.ReasonOf(err)))
		}
	}
	if webhook.URL == address && troubled {
		return webhook.Waiting, word(webhookFails)
	}
	return webhook.Waiting, nil
}
