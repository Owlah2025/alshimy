package telegram

import (
	"encoding/json"
	"testing"
)

func TestWhatTheBotHears(t *testing.T) {
	private := func(message string) string {
		return `{"update_id":1,"message":{"message_id":2,"chat":{"id":100000001,"type":"private"}` + message + `}}`
	}
	for name, test := range map[string]struct {
		update string
		want   Heard
		ours   bool
	}{
		"a start with a word":          {private(`,"text":"/start abc-_9"`), Heard{Chat: 100000001, Started: true, Word: "abc-_9"}, true},
		"a start alone":                {private(`,"text":"/start"`), Heard{Chat: 100000001, Started: true}, true},
		"a start and nothing after it": {private(`,"text":"/start  "`), Heard{Chat: 100000001, Started: true}, true},
		"another word":                 {private(`,"text":"/started abc"`), Heard{Chat: 100000001}, true},
		"a text":                       {private(`,"text":"سؤال تجريبي"`), Heard{Chat: 100000001}, true},
		"a picture":                    {private(`,"photo":[{"file_id":"x"}],"caption":"/start abc"`), Heard{Chat: 100000001}, true},
		"a group":                      {`{"message":{"chat":{"id":-5,"type":"group"},"text":"/start abc"}}`, Heard{}, false},
		"a group that says private":    {`{"message":{"chat":{"id":-5,"type":"private"},"text":"/start abc"}}`, Heard{}, false},
		"a channel":                    {`{"channel_post":{"chat":{"id":-6,"type":"channel"},"text":"/start abc"}}`, Heard{}, false},
		"a changed message":            {`{"edited_message":{"chat":{"id":7,"type":"private"},"text":"/start abc"}}`, Heard{}, false},
		"a button":                     {`{"callback_query":{"id":"1"}}`, Heard{}, false},
		"no update":                    {`[]`, Heard{}, false},
		"half of one":                  {private(`,"text":"/start abc"`)[:40], Heard{}, false},
		"nothing":                      {``, Heard{}, false},
	} {
		if got, ours := Hear([]byte(test.update)); got != test.want || ours != test.ours {
			t.Errorf("%s: %+v, %t", name, got, ours)
		}
	}
}

func TestAnAnswerInTheReply(t *testing.T) {
	got, err := json.Marshal(NewAnswer(7, "نص", &Button{Text: "افتح", URL: "https://site.example/x"}))
	want := `{"method":"sendMessage","chat_id":7,"text":"نص","link_preview_options":{"is_disabled":true},"reply_markup":{"inline_keyboard":[[{"text":"افتح","url":"https://site.example/x"}]]}}`
	if err != nil || string(got) != want {
		t.Errorf("%s, %v", got, err)
	}
	if got, _ = json.Marshal(NewAnswer(7, "نص", nil)); string(got) != `{"method":"sendMessage","chat_id":7,"text":"نص","link_preview_options":{"is_disabled":true}}` {
		t.Errorf("without a button: %s", got)
	}
}
