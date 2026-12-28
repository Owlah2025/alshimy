package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/telegram"
)

// telegramLinkLife is how long the link that connects a chat works (BR-A5).
const telegramLinkLife = 10 * time.Minute

// studentStart stands before the token in the word of the bot's link. The words of
// questions have 32 signs and this one 35, so nobody has to look anywhere to know
// which one it is (spec 007, research R14).
const studentStart = "me_"

var studentToken = regexp.MustCompile(`\A[A-Za-z0-9_-]{32}\z`)

// What the bot says to a student (contracts/attempts.md, "The message").
const (
	saysConnected = "تم الربط ✅ نتايج اختباراتك هتوصلك هنا"
	saysUnknown   = "الرابط ده مش شغال. افتح حسابي ودوس «اربط تليجرام» تاني."
)

// ErrTelegramOff: there is no bot, or the admins have it switched off.
var ErrTelegramOff = errors.New("the site has no bot")

// TelegramLink opens the bot with a word that connects the chat to the account.
type TelegramLink struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// NewTelegramLink makes the one link of a student that works, once and for ten
// minutes; an earlier one ends. The database has only its hash.
func (s *Students) NewTelegramLink(ctx context.Context, accountID string) (TelegramLink, error) {
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return TelegramLink{}, errors.New("no random numbers for a link")
	}
	token := base64.RawURLEncoding.EncodeToString(random)
	link := TelegramLink{ExpiresAt: s.now().Add(telegramLinkLife).UTC().Truncate(time.Second)}
	var bot *string
	var made bool
	err := s.db.QueryRow(ctx, `
		WITH bot AS (SELECT `+telegram.BotName+` AS name FROM site_settings WHERE id = 1),
		     made AS (UPDATE accounts SET telegram_link_hash = $2, telegram_link_expires_at = $3
		               WHERE id = $1::uuid AND role = 'STUDENT' AND status = 'ACTIVE' AND (SELECT name FROM bot) IS NOT NULL RETURNING id)
		SELECT (SELECT name FROM bot), EXISTS (SELECT 1 FROM made)`, accountID, hashOfToken(token), link.ExpiresAt).Scan(&bot, &made)
	switch {
	case err != nil:
		return TelegramLink{}, unnamed("making a link of the bot", err)
	case bot == nil:
		return TelegramLink{}, ErrTelegramOff
	case !made:
		return TelegramLink{}, ErrAccountNotFound
	}
	link.URL = "https://t.me/" + *bot + "?start=" + studentStart + token
	return link, nil
}

func hashOfToken(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

// HearBot answers a start with the word of a student. It says false for everything
// else, which is about questions.
func (s *Students) HearBot(ctx context.Context, heard telegram.Heard, requestID string) (*telegram.Answer, bool, error) {
	token, ours := strings.CutPrefix(heard.Word, studentStart)
	if !heard.Started || !ours {
		return nil, false, nil
	}
	connected, err := s.connect(ctx, token, heard.Chat, requestID)
	if err != nil {
		return nil, true, err
	}
	says := saysUnknown
	if connected {
		says = saysConnected
	}
	return telegram.NewAnswer(heard.Chat, says, nil), true, nil
}

// connect uses a link up. Of several chats that use it at once the first one gets
// it, and the others learn no more than about a word that nobody has.
func (s *Students) connect(ctx context.Context, token string, chat int64, requestID string) (bool, error) {
	if !studentToken.MatchString(token) {
		return false, nil
	}
	connected := false
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var accountID string
		var revision int
		err := tx.QueryRow(ctx, `
			UPDATE accounts SET telegram_chat_id = $2, telegram_linked_at = $3, telegram_dropped_at = NULL,
			       telegram_link_hash = NULL, telegram_link_expires_at = NULL
			 WHERE telegram_link_hash = $1 AND telegram_link_expires_at > $3 AND role = 'STUDENT' AND status = 'ACTIVE'
			RETURNING id::text, revision`, hashOfToken(token), chat, s.now().UTC()).Scan(&accountID, &revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		connected = true
		return appendIdentitySecurityEvent(ctx, tx, securityEventAppend{
			eventType: "TELEGRAM_LINKED", accountID: accountID, revision: revision, requestID: requestID, evidence: map[string]any{"by": "student"},
		})
	})
	if err != nil {
		return false, unnamed("connecting a chat", err)
	}
	return connected, nil
}

// DisconnectTelegram forgets the chat of a student, and a link that still waits.
func (s *Students) DisconnectTelegram(ctx context.Context, accountID, requestID string) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var had bool
		var revision int
		err := tx.QueryRow(ctx, `
			UPDATE accounts a SET telegram_chat_id = NULL, telegram_linked_at = NULL, telegram_dropped_at = NULL,
			       telegram_link_hash = NULL, telegram_link_expires_at = NULL
			  FROM (SELECT id, telegram_chat_id IS NOT NULL AS had FROM accounts
			         WHERE id = $1::uuid AND role = 'STUDENT' AND status = 'ACTIVE' FOR UPDATE) before
			 WHERE a.id = before.id RETURNING before.had, a.revision`, accountID).Scan(&had, &revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAccountNotFound
		}
		if err != nil || !had {
			return err
		}
		return appendUnlinked(ctx, tx, accountID, revision, requestID, "student")
	})
	if errors.Is(err, ErrAccountNotFound) {
		return ErrAccountNotFound
	}
	if err != nil {
		return unnamed("disconnecting a chat", err)
	}
	return nil
}

// DropChat ends a connection because Telegram does not take messages for the chat
// any more. One that the student made meanwhile stays.
func DropChat(ctx context.Context, tx pgx.Tx, accountID string, chat int64, now time.Time) error {
	var revision int
	err := tx.QueryRow(ctx, `
		UPDATE accounts SET telegram_chat_id = NULL, telegram_linked_at = NULL, telegram_dropped_at = $3
		 WHERE id = $1::uuid AND telegram_chat_id = $2 RETURNING revision`, accountID, chat, now.UTC()).Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err == nil {
		err = appendUnlinked(ctx, tx, accountID, revision, "worker", "telegram")
	}
	if err != nil {
		return unnamed("ending a connection", err)
	}
	return nil
}

func appendUnlinked(ctx context.Context, tx pgx.Tx, accountID string, revision int, requestID, by string) error {
	return appendIdentitySecurityEvent(ctx, tx, securityEventAppend{
		eventType: "TELEGRAM_UNLINKED", accountID: accountID, revision: revision, requestID: requestID, evidence: map[string]any{"by": by},
	})
}

// CleanTelegramLinks deletes the hashes of links whose time is over.
func CleanTelegramLinks(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	if _, err := pool.Exec(ctx, `UPDATE accounts SET telegram_link_hash = NULL, telegram_link_expires_at = NULL WHERE telegram_link_expires_at <= $1`, now.UTC()); err != nil {
		return unnamed("deleting old links of the bot", err)
	}
	return nil
}
