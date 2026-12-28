package telegram

import (
	"encoding/json"
	"strings"
)

// SecretHeader brings what SetWebhook told Telegram to show with every call.
const SecretHeader = "X-Telegram-Bot-Api-Secret-Token"

// Heard is that a person wrote to the bot, in a chat with nobody else. What they
// wrote is not in it: the bot reads it only to see whether it is a start.
type Heard struct {
	Chat int64
	// Started: the person pressed Start. Word is what stood in the link that opened
	// the bot, and empty without one.
	Started bool
	Word    string
}

// Hear reads what Telegram sent to the webhook. It says false for everything that
// gets no answer: a group, a channel, a changed message, or no update at all.
func Hear(update []byte) (Heard, bool) {
	var sent struct {
		Message *struct {
			Text string `json:"text"`
			Chat struct {
				ID   int64  `json:"id"`
				Type string `json:"type"`
			} `json:"chat"`
		} `json:"message"`
	}
	if json.Unmarshal(update, &sent) != nil || sent.Message == nil || sent.Message.Chat.Type != "private" || sent.Message.Chat.ID <= 0 {
		return Heard{}, false
	}
	heard := Heard{Chat: sent.Message.Chat.ID}
	if rest, start := strings.CutPrefix(sent.Message.Text, "/start"); start && (rest == "" || rest[0] == ' ') {
		heard.Started, heard.Word = true, strings.TrimSpace(rest)
	}
	return heard, true
}

// Answer is a message in the reply to Telegram's own call. It needs no token, so
// a program without one can speak (research R7).
type Answer struct {
	Method string `json:"method"`
	message
}

func NewAnswer(chat int64, text string, button *Button) *Answer {
	return &Answer{Method: "sendMessage", message: newMessage(chat, text, button)}
}
