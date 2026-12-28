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

// The messages with a code or a link of an account (BR-T1). The third and last
// message of the site is the one about an answer: RenderAnswer.
const (
	TemplateVerifyEmailOTP = "student-email-verification-otp-v1"
	TemplatePasswordReset  = "account-password-reset-v1"
)

var eventTemplates = map[string]string{
	"identity.email_verification_code_requested": TemplateVerifyEmailOTP,
	"identity.password_reset_requested":          TemplatePasswordReset,
}

// DeliveryPayload is the decrypted delivery instruction.
//
// VerificationToken is the credential slot: for the reset template it is the
// bearer that goes in the URL fragment, and for the verification template it
// is the six-digit code that goes in the body. One field rather than two
// because the outbox ciphertext has one secret shape, and the template — not
// the payload — is what decides how that secret reaches the reader.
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
	Action  string
	Footer  string
}

// arabicTemplates holds interface copy only. None of it is the sheikh's
// words.
var arabicTemplates = map[string]localizedTemplate{
	// The code message carries no link and no action button on purpose. A code
	// the reader types into a page they already have open cannot be harvested
	// by a forwarded URL, and offering both a link and a code would put two
	// live credentials in one mailbox for one challenge.
	TemplateVerifyEmailOTP: {
		Subject: "رمز التحقق من بريدك الإلكتروني",
		Title:   "تحقق من عنوان بريدك الإلكتروني",
		Body:    "أدخل هذا الرمز في شاشة التحقق لإكمال إنشاء حسابك.",
		Footer:  "إذا لم تنشئ هذا الحساب، يمكنك تجاهل هذه الرسالة. لن يطلب منك أحد هذا الرمز أبدًا.",
	},
	TemplatePasswordReset: {
		Subject: "إعادة تعيين كلمة المرور",
		Title:   "أعد تعيين كلمة المرور",
		Body:    "استخدم هذا الرابط لاختيار كلمة مرور جديدة. يمكن استخدام الرابط مرة واحدة فقط.",
		Action:  "إعادة تعيين كلمة المرور",
		Footer:  "إذا لم تطلب إعادة التعيين، يمكنك تجاهل هذه الرسالة.",
	},
}

func (r *Renderer) Render(request RenderRequest) (Message, error) {
	copy, err := validateRenderRequest(request)
	if err != nil {
		return Message{}, err
	}
	actionURL, err := r.actionURL(request)
	if err != nil {
		return Message{}, err
	}
	expiry, err := renderExpiry(request)
	if err != nil {
		return Message{}, err
	}
	// The verification code is a rendered value, not a destination. Passing it
	// through the same slot as the action URL would eventually put it in an
	// href, which is exactly what the code flow exists to avoid.
	code := ""
	if request.Template == TemplateVerifyEmailOTP {
		code = request.Payload.VerificationToken
	}
	htmlBody, err := r.shell(messagePage{
		Preheader: preheaderFor(request.Template), Title: copy.Title, Body: copy.Body,
		Action: copy.Action, ActionURL: actionURL, Footer: copy.Footer,
		Expiry: expiry, ExpiryLabel: expiryLabelFor(code != ""), Code: code,
	})
	if err != nil {
		return Message{}, errors.New("transactional email HTML rendering failed")
	}
	return Message{
		From: r.from, Recipient: request.Payload.Destination, ReplyTo: r.replyTo,
		Subject: copy.Subject, Text: renderText(copy, actionURL, expiry, code, r.siteName),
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

// expiryLabelFor says what actually expires. A message with a code and a label
// reading "the link expires" tells the reader to look for a link that is not
// there.
func expiryLabelFor(hasCode bool) string {
	if hasCode {
		return "تنتهي صلاحية الرمز:"
	}
	return "تنتهي صلاحية الرابط:"
}

func renderText(copy localizedTemplate, actionURL, expiry, code, siteName string) string {
	text := copy.Title + "\n\n" + copy.Body
	if code != "" {
		text += "\n\n" + code
	}
	if expiry != "" {
		text += "\n\n" + expiryLabelFor(code != "") + " " + expiry
	}
	if actionURL != "" {
		text += "\n\n" + copy.Action + ": " + actionURL
	}
	text += "\n\n" + copy.Footer + "\n\n" + footerLabel(siteName)
	return text
}

func (r *Renderer) actionURL(request RenderRequest) (string, error) {
	token := request.Payload.VerificationToken
	switch request.Template {
	case TemplateVerifyEmailOTP:
		// No URL at all. The code is typed into the screen the Student already
		// has open, so this message carries nothing clickable that could be
		// forwarded or phished.
		if token == "" {
			return "", errors.New("verification code is missing")
		}
		return "", nil
	case TemplatePasswordReset:
		if token == "" {
			return "", errors.New("reset credential is missing")
		}
		return r.publicOrigin + "/auth/reset/confirm#token=" + url.QueryEscape(token), nil
	default:
		return "", errors.New("transactional email template is unsupported")
	}
}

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
