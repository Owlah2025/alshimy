package email

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

var writeCodes = flag.Bool("write-codes", false, "write the two emails with codes into testdata")

// The answers got a second kind of content in the same shell (spec 006, T041).
// The two emails with codes stay as spec 007 left them, byte for byte.
func TestTheEmailsWithCodesAreAsTheyWere(t *testing.T) {
	renderer := testRenderer(t)
	for eventType, template := range eventTemplates {
		message, err := renderer.Render(RenderRequest{
			Event: outbox.Event{ID: "event", Type: eventType}, Template: template, Locale: "ar",
			Payload: DeliveryPayload{
				Destination: "student@example.com", Locale: "ar", TemplateContract: template,
				VerificationToken: "482913", ExpiresAt: time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC),
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Join([]string{message.From, message.Recipient, message.ReplyTo, message.Subject, message.Text, message.HTML}, "\n----\n")
		file := filepath.Join("testdata", template+".golden")
		if *writeCodes {
			if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s changed:\n%s", template, got)
		}
	}
}

func written() Answer {
	return Answer{
		Recipient: "asker@example.com", Code: "Q-7K3M9", Page: "/ask/track/" + strings.Repeat("a", 43),
		Text: "[نص رد الشيخ]\nسطر تاني\n\nفقرة تانية",
	}
}

func rendered(t *testing.T, answer Answer) Message {
	t.Helper()
	message, err := testRenderer(t).RenderAnswer(answer)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateMessage(message); err != nil {
		t.Fatal(err)
	}
	return message
}

// FR-027: what the email of an answer holds.
func TestAnAnswerInAnEmail(t *testing.T) {
	answer := written()
	answer.VoiceSec, answer.Lesson = 185, &LinkedLesson{Title: "درس تجريبي", Page: "/series/x/4", AtSec: 760}
	message := rendered(t, answer)
	link := "https://alshimy.example/ask/track/" + strings.Repeat("a", 43)

	if message.Subject != "وصل الرد على سؤالك Q-7K3M9" || message.Recipient != "asker@example.com" ||
		message.From == "" || message.ReplyTo != "support@alshimy.example" || message.HighPriority {
		t.Errorf("%+v", message)
	}
	want := `وصل الرد على سؤالك

رقم السؤال: Q-7K3M9

[نص رد الشيخ]
سطر تاني

فقرة تانية

فيه كمان رد صوتي (3:05).

درس ليه علاقة بسؤالك: درس تجريبي، من الدقيقة 12:40
https://alshimy.example/series/x/4

افتح الرد: ` + link + `

الرابط ده خاص بيك، احفظه.

هذه رسالة آلية من موقع الشيخ.`
	if message.Text != want {
		t.Errorf("the text is\n%s\nand not\n%s", message.Text, want)
	}
	for _, part := range []string{
		`lang="ar" dir="rtl"`, "موقع الشيخ", "وصل الرد على سؤالك", "Q-7K3M9", "[نص رد الشيخ]<br>سطر تاني</p>", "فقرة تانية</p>",
		"فيه كمان رد صوتي (3:05).", `<a href="https://alshimy.example/series/x/4"`, "درس تجريبي", "من الدقيقة 12:40",
		`<a href="` + link + `"`, "افتح الرد</a>", ">" + link + "<", "الرابط ده خاص بيك، احفظه.",
	} {
		if !strings.Contains(message.HTML, part) {
			t.Errorf("the page of the email has no %s", part)
		}
	}
	for _, foreign := range []string{"تنتهي صلاحية", "أمان حسابك", "رمز", "<img", "http://"} {
		if strings.Contains(message.HTML, foreign) || strings.Contains(message.Text, foreign) {
			t.Errorf("the email of an answer has %q", foreign)
		}
	}
}

// BR-T3: a long answer is read on the page, whole.
func TestALongAnswerIsNotInTheEmail(t *testing.T) {
	const instead = "الرد طويل، هتلاقيه كله في صفحة المتابعة."
	for length, whole := range map[int]bool{1000: true, 1001: false} {
		answer := written()
		answer.Text = strings.Repeat("ن", length)
		message := rendered(t, answer)
		for name, text := range map[string]string{"text": message.Text, "page": message.HTML} {
			if strings.Contains(text, "ننننن") != whole || strings.Contains(text, instead) == whole {
				t.Errorf("%d characters in the %s of the email: whole is not %t", length, name, whole)
			}
		}
	}
}

func TestAnAnswerWithoutText(t *testing.T) {
	answer := written()
	answer.Text, answer.VoiceSec = "", 3725
	message := rendered(t, answer)
	if !strings.Contains(message.Text, "Q-7K3M9\n\nالرد صوتي (1:02:05). اسمعه في صفحة المتابعة.\n\nافتح الرد:") {
		t.Errorf("a recording alone: %s", message.Text)
	}
	answer.VoiceSec, answer.Lesson = 0, &LinkedLesson{Title: "درس تجريبي", Page: "/lectures/y"}
	message = rendered(t, answer)
	if !strings.Contains(message.Text, "Q-7K3M9\n\nدرس ليه علاقة بسؤالك: درس تجريبي\nhttps://alshimy.example/lectures/y\n\nافتح الرد:") {
		t.Errorf("a lesson alone: %s", message.Text)
	}
	if strings.Contains(message.HTML, "صوتي") || strings.Contains(message.HTML, "من الدقيقة") {
		t.Errorf("a lesson alone has more: %s", message.HTML)
	}
}

// What an admin typed is text: no tag, and no link that we made.
func TestTheTextOfAnAnswerIsEscaped(t *testing.T) {
	answer := written()
	answer.Text = `<b>نص</b> https://example.com/a?b=1&c="2"`
	answer.Lesson = &LinkedLesson{Title: "<i>درس</i>", Page: "/lectures/y"}
	message := rendered(t, answer)
	if strings.Contains(message.HTML, "<b>") || strings.Contains(message.HTML, "<i>") || !strings.Contains(message.HTML, "&lt;b&gt;نص&lt;/b&gt;") {
		t.Errorf("a tag got through: %s", message.HTML)
	}
	if strings.Contains(message.HTML, `href="https://example.com`) || strings.Count(message.HTML, "<a ") != 2 {
		t.Error("an address in the answer became a link")
	}
	if !strings.Contains(message.Text, answer.Text) {
		t.Error("the text part changed what was typed")
	}
}

func TestAnIncompleteAnswerIsNotSent(t *testing.T) {
	for name, spoil := range map[string]func(*Answer){
		"no recipient":        func(a *Answer) { a.Recipient = "" },
		"no number":           func(a *Answer) { a.Code = " " },
		"a number of 2 lines": func(a *Answer) { a.Code = "Q-7K3M9\r\nBcc: x" },
		"no page":             func(a *Answer) { a.Page = "" },
		"the page of another": func(a *Answer) { a.Page = "https://example.com/ask/track/x" },
	} {
		answer := written()
		spoil(&answer)
		if message, err := testRenderer(t).RenderAnswer(answer); err == nil {
			t.Errorf("%s: %+v", name, message)
		}
	}
}
