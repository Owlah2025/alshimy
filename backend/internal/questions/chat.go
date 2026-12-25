package questions

import (
	"context"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/Owlah2025/alshimy/backend/internal/email"
	"github.com/Owlah2025/alshimy/backend/internal/telegram"
)

// chatFile is a recorded answer as Telegram plays it, in the folder of its version.
const chatFile = "answer.ogg"

const (
	// pieceLimit is how much of an answer one message holds. Telegram takes 4,096
	// and counts as UTF-16 does.
	pieceLimit = 3500
	// betweenParts is a little more than the second that Telegram asks for between
	// two messages to one chat.
	betweenParts = 1100 * time.Millisecond
	// againAfter is when a part is sent once more of which nobody knows whether it
	// arrived. A short failure at Telegram is over by then.
	againAfter = 30 * time.Minute
)

// Messenger is the bot, as far as answers need it.
type Messenger interface {
	SendMessage(ctx context.Context, chat int64, text string, button *telegram.Button) error
	SendVoice(ctx context.Context, chat int64, voice telegram.Voice, button *telegram.Button) error
}

// Chats is how answers go out by Telegram.
type Chats struct {
	Bot        Messenger
	Recordings Recordings
	// PublicOrigin is the site, for the links in the messages.
	PublicOrigin string
}

// part is one message: a piece of the text, or the recording.
type part struct {
	text  string
	voice bool
}

// partsOf is an answer in the order in which it is sent. There is always one: who
// got nothing would not know that the page has something to say.
func partsOf(answer bringing, origin string) []part {
	blocks := []string{"الرد على سؤالك " + answer.code}
	if answer.text != "" {
		blocks = append(blocks, answer.text)
	}
	if answer.lesson != nil {
		lesson := "درس ليه علاقة بسؤالك: " + answer.lesson.Title
		if answer.lesson.AtSec != nil && *answer.lesson.AtSec > 0 {
			lesson += "، من الدقيقة " + email.Clock(*answer.lesson.AtSec)
		}
		blocks = append(blocks, lesson+"\n"+origin+pageOf(*answer.lesson))
	}
	var parts []part
	// The caption of a recording has the number, so one that is alone needs no text.
	if len(blocks) > 1 || answer.voiceSec == 0 {
		for _, piece := range pieces(strings.Join(blocks, "\n\n")) {
			parts = append(parts, part{text: piece})
		}
	}
	if answer.voiceSec > 0 {
		parts = append(parts, part{voice: true})
	}
	return parts
}

// pieces cuts a text where a reader would pause. The white space around a cut is
// left out, and nothing else.
func pieces(text string) []string {
	var cut []string
	for {
		text = strings.TrimSpace(text)
		end := within(text, pieceLimit)
		if end == len(text) {
			return append(cut, text)
		}
		at := pause(text[:end])
		cut = append(cut, strings.TrimSpace(text[:at]))
		text = text[at:]
	}
}

// within is how many bytes of a text fit into so many of Telegram's characters.
func within(text string, limit int) int {
	used := 0
	for at, letter := range text {
		if used += utf16.RuneLen(letter); used > limit {
			return at
		}
	}
	return len(text)
}

// pause finds the last good place to stop: an empty line, the end of a line or a
// sentence, a space. One in the first half would leave a message of a few words, so
// the next kind of place is better.
func pause(text string) int {
	half := len(text) / 2
	if at := strings.LastIndex(text, "\n\n"); at > half {
		return at
	}
	last, letter := 0, rune(0)
	for at, next := range text {
		if next == '\n' || (unicode.IsSpace(next) && strings.ContainsRune(".؟?!…", letter)) {
			last = at
		}
		letter = next
	}
	if last > half {
		return last
	}
	if at := strings.LastIndexFunc(text, unicode.IsSpace); at > half {
		return at
	}
	return len(text)
}

// byTelegram sends what is missing of an answer, part after part. Telegram does not
// recognise a repeated call, so the row says before each part that it was begun, and
// afterwards that it is done (FR-025).
func (c *Courier) byTelegram(ctx context.Context, stopping <-chan struct{}, next sending, answer bringing) (outcome, error) {
	if answer.chat == 0 {
		return outcome{kind: refusedForGood, reason: reasonChatGone}, nil
	}
	voice := telegram.Voice{DurationSec: answer.voiceSec, Caption: "رد صوتي على سؤالك " + answer.code}
	if answer.voiceSec > 0 {
		var err error
		if voice.Content, err = c.chatRecording(ctx, answer.voiceFolder); err != nil {
			return outcome{kind: tryFailed, reason: reasonService}, nil
		}
	}
	parts := partsOf(answer, c.chats.PublicOrigin)
	// The last part ends the sending in one step, so it is always missing here, also
	// when the text has fewer pieces than at the try before: a lesson can be hidden
	// meanwhile.
	for at := min(next.done, len(parts)-1); ; at++ {
		if ours, err := c.mark(ctx, next, `part_begun_at = now()`); err != nil || !ours {
			return outcome{kind: takenAway}, err
		}
		last := at == len(parts)-1
		var button *telegram.Button
		if last {
			button = trackButton(c.chats.PublicOrigin, answer.track)
		}
		end := outcome{kind: delivered}
		if parts[at].voice {
			end = c.speak(ctx, answer, voice, button)
		} else if err := c.chats.Bot.SendMessage(ctx, answer.chat, parts[at].text, button); err != nil {
			end = chatOutcome(err)
		}
		if last || end.kind != delivered {
			return end, nil
		}
		if ours, err := c.mark(ctx, next, `parts_done = parts_done + 1, part_begun_at = NULL`); err != nil || !ours {
			return outcome{kind: takenAway}, err
		}
		select {
		case <-stopping:
			return outcome{kind: leftOff}, nil
		case <-time.After(c.between):
		}
	}
}

// speak sends the recording. Who forbids recordings in the settings of Telegram gets
// a line with the link in its place.
func (c *Courier) speak(ctx context.Context, answer bringing, voice telegram.Voice, button *telegram.Button) outcome {
	err := c.chats.Bot.SendVoice(ctx, answer.chat, voice, button)
	if err == nil {
		return outcome{kind: delivered}
	}
	if telegram.ReasonOf(err) != telegram.VoiceRefused {
		return chatOutcome(err)
	}
	if err := c.chats.Bot.SendMessage(ctx, answer.chat, voice.Caption+". اسمعه في صفحة المتابعة.", button); err != nil {
		return chatOutcome(err)
	}
	return outcome{kind: delivered, reason: reasonVoiceRefused}
}

// chatOutcome is what an answer of Telegram means for the sending.
func chatOutcome(err error) outcome {
	switch telegram.ReasonOf(err) {
	case telegram.Network:
		return outcome{kind: tryFailed, reason: reasonNetwork}
	case telegram.SlowDown:
		return outcome{kind: slowedDown, reason: reasonSlowDown, after: telegram.RetryAfter(err)}
	case telegram.ChatGone:
		return outcome{kind: refusedForGood, reason: reasonChatGone}
	case telegram.BotRefused:
		return outcome{kind: tryFailed, reason: reasonBotRefused}
	case telegram.Unclear:
		return outcome{kind: unclear, reason: reasonUnclear}
	default:
		// The message itself is refused, and would be again. The email still goes.
		return outcome{kind: refusedForGood, reason: reasonService}
	}
}

func (c *Courier) chatRecording(ctx context.Context, folder string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	file, _, err := c.chats.Recordings.OpenObject(ctx, folder+chatFile)
	if err != nil {
		return nil, failed("opening a recording", err)
	}
	defer file.Close()
	// One byte more than allowed is refused by the client, which then sends the link.
	content, err := io.ReadAll(io.LimitReader(file, telegram.MaxVoiceBytes+1))
	if err != nil {
		return nil, failed("reading a recording", err)
	}
	return content, nil
}

// mark writes how far a sending is, and says whether it is still ours.
func (c *Courier) mark(ctx context.Context, held sending, change string) (bool, error) {
	marked, err := c.db.Exec(ctx, `UPDATE answer_deliveries SET `+change+` WHERE id = $1 AND claim = $2`, held.id, held.claim)
	if err != nil {
		return false, failed("writing down a part", err)
	}
	return marked.RowsAffected() == 1, nil
}

// botOpen says whether something waits for the bot and it can go out. What waits
// while there is no bot, or while the admins switched it off, goes by email instead.
func (c *Courier) botOpen(ctx context.Context, now time.Time) (bool, error) {
	var waiting, open bool
	if err := c.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM answer_deliveries WHERE status = 'waiting' AND channel = 'telegram'), `+botName+` IS NOT NULL
		  FROM site_settings WHERE id = 1`).Scan(&waiting, &open); err != nil {
		return false, failed("looking for the bot", err)
	}
	if !waiting || (open && c.chats != nil) {
		return waiting, nil
	}
	if _, err := c.db.Exec(ctx, `
		UPDATE answer_deliveries
		   SET channel = 'email', attempts = 0, reason = NULL, next_attempt_at = LEAST(next_attempt_at, $1),
		       parts_done = 0, part_begun_at = NULL, repeated = false
		 WHERE status = 'waiting' AND channel = 'telegram'`, now); err != nil {
		return false, failed("sending by email instead", err)
	}
	return false, nil
}
