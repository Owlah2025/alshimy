package email

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

// The two messages of an account, each with a code (BR-T1). The third and last
// message of the site is the one about an answer: RenderAnswer.
const (
	TemplateVerifyEmailOTP   = "student-email-verification-otp-v1"
	TemplatePasswordResetOTP = "account-password-reset-otp-v1"
)

var eventTemplates = map[string]string{
	"identity.email_verification_code_requested": TemplateVerifyEmailOTP,
	"identity.password_reset_requested":          TemplatePasswordResetOTP,
}

// DeliveryPayload is the decrypted delivery instruction.
//
// VerificationToken is the six-digit code of either message.
type DeliveryPayload struct {
	Destination       string    `json:"destination"`
	Locale            string    `json:"locale"`
	TemplateContract  string    `json:"template_contract"`
	VerificationToken string    `json:"verification_token"`
	ExpiresAt         time.Time `json:"expires_at"`
}

type RenderRequest struct {
	Event    outbox.Event
	Template string
	Locale   string
	Payload  DeliveryPayload
}

type RendererOptions struct {
	PublicOrigin string
	FromAddress  string
	// FromName is the sender name readers see. It comes from site
	// configuration (BR-G7), never from code.
	FromName string
	// SiteName is shown in the message header and footer; it also comes from
	// site configuration. When empty, FromName is used.
	SiteName string
	ReplyTo  string
}

type Renderer struct {
	publicOrigin string
	siteName     string
	from         string
	replyTo      string
}

func NewRenderer(options RendererOptions) (*Renderer, error) {
	origin, err := url.Parse(options.PublicOrigin)
	if err != nil || origin.Scheme == "" || origin.Host == "" || origin.User != nil ||
		origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		return nil, errors.New("transactional email public origin must be an absolute HTTP origin")
	}
	fromName := strings.TrimSpace(options.FromName)
	from := (&mail.Address{Name: fromName, Address: strings.TrimSpace(options.FromAddress)}).String()
	if _, err := mail.ParseAddress(from); err != nil || fromName == "" {
		return nil, errors.New("transactional email sender is invalid")
	}
	replyTo := strings.TrimSpace(options.ReplyTo)
	if replyTo != "" {
		parsed, err := mail.ParseAddress(replyTo)
		if err != nil || parsed.Address != replyTo {
			return nil, errors.New("transactional email reply-to is invalid")
		}
	}
	siteName := strings.TrimSpace(options.SiteName)
	if siteName == "" {
		siteName = fromName
	}
	return &Renderer{
		publicOrigin: options.PublicOrigin,
		siteName:     siteName,
		from:         from,
		replyTo:      replyTo,
	}, nil
}

type localizedTemplate struct {
	Subject string
	Title   string
	Body    string
	Footer  string
}

// arabicTemplates holds interface copy only. None of it is the sheikh's
// words.
//
// Neither message carries a link or a button, on purpose. A code the reader types
// into a page they already have open cannot be harvested by a forwarded URL. Nor
// does a subject carry the code: it shows on a locked phone.
var arabicTemplates = map[string]localizedTemplate{
	TemplateVerifyEmailOTP: {
		Subject: "كود تأكيد حسابك",
		Title:   "كود تأكيد حسابك",
		Body:    "اكتب الكود ده في صفحة التسجيل. صالح 10 دقائق.",
		Footer:  "لو مش إنت اللي بتعمل الحساب، سيب الرسالة ومتبعتش الكود لحد.",
	},
	TemplatePasswordResetOTP: {
		Subject: "كود استرجاع كلمة السر",
		Title:   "كود استرجاع كلمة السر",
		Body:    "اكتب الكود ده في صفحة الاسترجاع. صالح 10 دقائق.",
		Footer:  "لو مش إنت اللي طلبته، سيب الرسالة. كلمة السر زي ما هي، ومحدش يقدر يغيّرها من غير الكود. متبعتوش لحد.",
	},
}

func (r *Renderer) Render(request RenderRequest) (Message, error) {
	copy, err := validateRenderRequest(request)
	if err != nil {
		return Message{}, err
	}
	expiry, err := renderExpiry(request)
	if err != nil {
		return Message{}, err
	}
	code := request.Payload.VerificationToken
	if code == "" {
		return Message{}, errors.New("the code of a message is missing")
	}
	htmlBody, err := r.shell(messagePage{
		Preheader: preheaderFor(request.Template), Title: copy.Title, Body: copy.Body, Footer: copy.Footer,
		Expiry: expiry, ExpiryLabel: expiryLabel, Code: code,
	})
	if err != nil {
		return Message{}, errors.New("transactional email HTML rendering failed")
	}
	return Message{
		From: r.from, Recipient: request.Payload.Destination, ReplyTo: r.replyTo,
		Subject: copy.Subject, Text: strings.Join([]string{copy.Title, copy.Body, code, expiryLabel + " " + expiry, copy.Footer, footerLabel(r.siteName)}, "\n\n"),
		HTML: htmlBody,
	}, nil
}

func validateRenderRequest(request RenderRequest) (localizedTemplate, error) {
	expected, ok := eventTemplates[request.Event.Type]
	if !ok || expected != request.Template || request.Payload.TemplateContract != request.Template {
		return localizedTemplate{}, errors.New("transactional email event/template contract is unsupported")
	}
	if request.Locale != "ar" || request.Payload.Locale != request.Locale {
		return localizedTemplate{}, errors.New("transactional email locale is unsupported")
	}
	if strings.TrimSpace(request.Payload.Destination) == "" {
		return localizedTemplate{}, errors.New("transactional email destination is missing")
	}
	copy, ok := arabicTemplates[request.Template]
	if !ok {
		return localizedTemplate{}, errors.New("transactional email template is unavailable")
	}
	return copy, nil
}

func renderExpiry(request RenderRequest) (string, error) {
	if request.Payload.ExpiresAt.IsZero() {
		return "", errors.New("transactional email expiry is missing")
	}
	return request.Payload.ExpiresAt.UTC().Format("2006-01-02 15:04 UTC"), nil
}

const expiryLabel = "تنتهي صلاحية الرمز:"

// longestAnswer is how much of an answer an email repeats (BR-N8).
const longestAnswer = 1000

// Answer is what the email about an answered question says (spec 006, BR-T3). It
// has no place for the question, the name of the asker or the file of a recording.
type Answer struct {
	Recipient string
	Code      string
	// Text is the whole written answer, or empty.
	Text string
	// VoiceSec is how long the recording is, and 0 without one.
	VoiceSec int
	Lesson   *LinkedLesson
	// Page is the path of the private page.
	Page string
}

// LinkedLesson is a lesson or lecture of the site that belongs to an answer.
type LinkedLesson struct {
	Title string
	Page  string
	// AtSec is where to begin, and 0 for the beginning.
	AtSec int
}

// Interface words. None of them is an answer.
const (
	lessonLabel   = "درس ليه علاقة بسؤالك:"
	answerTitle   = "وصل الرد على سؤالك"
	answerPreview = "تقدر تشوف الرد كله في صفحة متابعة سؤالك."
	answerIsLong  = "الرد طويل، هتلاقيه كله في صفحة المتابعة."
	answerAction  = "افتح الرد"
	answerFooter  = "الرابط ده خاص بيك، احفظه."
)

// RenderAnswer makes the email about an answer, in the shell of the others.
func (r *Renderer) RenderAnswer(answer Answer) (Message, error) {
	switch {
	case !ValidBareMailbox(answer.Recipient):
		return Message{}, errors.New("transactional email destination is missing")
	case strings.TrimSpace(answer.Code) == "" || strings.ContainsAny(answer.Code, "\r\n\x00"):
		return Message{}, errors.New("the email about an answer needs the number of the question")
	case !strings.HasPrefix(answer.Page, "/ask/track/"):
		return Message{}, errors.New("the email about an answer needs the page of the question")
	}
	parts := r.answerParts(answer)
	page := messagePage{
		Preheader: answerPreview, Title: answerTitle, Body: "رقم السؤال: " + answer.Code,
		Action: answerAction, ActionURL: r.publicOrigin + answer.Page, Footer: answerFooter, Answer: &parts,
	}
	htmlBody, err := r.shell(page)
	if err != nil {
		return Message{}, errors.New("transactional email HTML rendering failed")
	}
	return Message{
		From: r.from, Recipient: answer.Recipient, ReplyTo: r.replyTo, Subject: answerTitle + " " + answer.Code,
		Text: r.answerText(page), HTML: htmlBody,
	}, nil
}

// answerParts are the parts of an answer as the email shows them.
type answerParts struct {
	// Paragraphs hold their lines.
	Paragraphs            [][]string
	Voice                 string
	LessonTitle, LessonAt string
	LessonURL             string
}

func (r *Renderer) answerParts(answer Answer) answerParts {
	var parts answerParts
	switch {
	case utf8.RuneCountInString(answer.Text) > longestAnswer:
		parts.Paragraphs = [][]string{{answerIsLong}}
	case answer.Text != "":
		for _, paragraph := range strings.Split(answer.Text, "\n\n") {
			parts.Paragraphs = append(parts.Paragraphs, strings.Split(paragraph, "\n"))
		}
	}
	switch {
	case answer.VoiceSec > 0 && answer.Text == "":
		parts.Voice = "الرد صوتي (" + Clock(answer.VoiceSec) + "). اسمعه في صفحة المتابعة."
	case answer.VoiceSec > 0:
		parts.Voice = "فيه كمان رد صوتي (" + Clock(answer.VoiceSec) + ")."
	}
	if answer.Lesson != nil {
		parts.LessonTitle, parts.LessonURL = answer.Lesson.Title, r.publicOrigin+answer.Lesson.Page
		if answer.Lesson.AtSec > 0 {
			parts.LessonAt = "، من الدقيقة " + Clock(answer.Lesson.AtSec)
		}
	}
	return parts
}

func (r *Renderer) answerText(page messagePage) string {
	blocks := []string{page.Title, page.Body}
	for _, lines := range page.Answer.Paragraphs {
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	if page.Answer.Voice != "" {
		blocks = append(blocks, page.Answer.Voice)
	}
	if page.Answer.LessonTitle != "" {
		blocks = append(blocks, lessonLabel+" "+page.Answer.LessonTitle+page.Answer.LessonAt+"\n"+page.Answer.LessonURL)
	}
	return strings.Join(append(blocks, page.Action+": "+page.ActionURL, page.Footer, footerLabel(r.siteName)), "\n\n")
}

// Clock is a length or a place as the site writes it: 3:05, 1:02:05.
func Clock(seconds int) string {
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%d:%02d", minutes, seconds%60)
	}
	return fmt.Sprintf("%d:%02d:%02d", minutes/60, minutes%60, seconds%60)
}
