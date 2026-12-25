package email

import (
	"bytes"
	"html/template"
)

// The message shell. Email clients only honour inline styles with literal
// colours, so the brand colours of DESIGN_SYSTEM.md §2.1 appear here as hex:
// navy-900 #13263D, navy-700 #1F3B5C, gold-500 #B8935A, gold-50 #F7F0E4,
// ivory #F6F4EF, sand-200 #E6E0D4, ink-900 #1A2230, ink-600 #4E5868.
var htmlMessageTemplate = template.Must(template.New("email").Parse(`<!doctype html>
<html lang="ar" dir="rtl">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width,initial-scale=1">
    <meta name="color-scheme" content="light">
    <meta name="supported-color-schemes" content="light">
    <title>{{.Title}}</title>
    <style>
      @media screen and (max-width: 620px) {
        .email-gutter { padding: 20px 10px !important; }
        .email-content { padding: 28px 22px !important; }
        .email-heading { font-size: 24px !important; }
      }
    </style>
  </head>
  <body style="margin:0;padding:0;background:#F6F4EF;color:#1A2230;font-family:Tahoma,Arial,'Segoe UI',sans-serif;direction:rtl;text-align:right;-webkit-text-size-adjust:100%;-ms-text-size-adjust:100%;">
    <div style="display:none!important;max-height:0;max-width:0;overflow:hidden;opacity:0;color:transparent;font-size:1px;line-height:1px;">
      {{.Preheader}}
    </div>
    <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" bgcolor="#F6F4EF" style="width:100%;border-collapse:collapse;background:#F6F4EF;">
      <tr>
        <td class="email-gutter" align="center" style="padding:36px 12px;">
          <table role="presentation" width="600" cellpadding="0" cellspacing="0" border="0" bgcolor="#ffffff" style="width:100%;max-width:600px;border-collapse:separate;background:#ffffff;border:1px solid #E6E0D4;border-radius:12px;overflow:hidden;">
            <tr>
              <td align="center" bgcolor="#13263D" style="padding:24px;background:#13263D;color:#ffffff;font-family:'Amiri','Times New Roman',serif;font-size:22px;font-weight:bold;line-height:1.5;">{{.SiteName}}</td>
            </tr>
            <tr>
              <td height="3" bgcolor="#B8935A" style="height:3px;line-height:3px;font-size:1px;background:#B8935A;">&nbsp;</td>
            </tr>
            <tr>
              <td class="email-content" align="right" bgcolor="#ffffff" style="padding:36px 42px 32px;background:#ffffff;text-align:right;">
                <h1 class="email-heading" style="margin:0 0 18px;color:#13263D;font-family:'Amiri','Times New Roman',serif;font-size:28px;font-weight:700;line-height:1.4;">{{.Title}}</h1>
                <p style="margin:0;color:#4E5868;font-size:16px;line-height:1.8;">{{.Body}}</p>
                {{- with .Answer}}{{if .Paragraphs}}
                <div style="margin:22px 0 0;padding:4px 18px 16px;background:#F6F4EF;border-right:3px solid #B8935A;border-radius:8px;">
                  {{- range .Paragraphs}}
                  <p style="margin:12px 0 0;color:#1A2230;font-size:17px;line-height:1.9;">{{range $line, $text := .}}{{if $line}}<br>{{end}}{{$text}}{{end}}</p>
                  {{- end}}
                </div>
                {{- end}}{{if .Voice}}
                <p style="margin:18px 0 0;color:#1A2230;font-size:16px;line-height:1.8;">{{.Voice}}</p>
                {{- end}}{{if .LessonTitle}}
                <p style="margin:18px 0 0;color:#1A2230;font-size:16px;line-height:1.8;">{{$.LessonLabel}} <a href="{{.LessonURL}}" style="color:#1F3B5C;font-weight:bold;">{{.LessonTitle}}</a>{{.LessonAt}}</p>
                {{- end}}{{end}}
                {{if .Code}}
                <table role="presentation" dir="ltr" align="center" cellpadding="0" cellspacing="0" border="0" style="margin:28px auto 24px;border-collapse:collapse;direction:ltr;">
                  <tr>
                    <td align="center" bgcolor="#F7F0E4" style="padding:15px 24px;background:#F7F0E4;border:1px solid #B8935A;border-radius:8px;">
                      <span dir="ltr" style="display:block;color:#13263D;font-family:'Courier New',Courier,monospace;font-size:32px;font-weight:bold;letter-spacing:8px;line-height:1.2;direction:ltr;unicode-bidi:isolate;">{{.Code}}</span>
                    </td>
                  </tr>
                </table>
                {{end}}
                {{if .Expiry}}
                <p style="margin:16px 0 24px;color:#4E5868;font-size:14px;line-height:1.7;"><strong>{{.ExpiryLabel}}</strong> <span dir="ltr" style="direction:ltr;unicode-bidi:isolate;">{{.Expiry}}</span></p>
                {{end}}
                {{if .ActionURL}}
                <table role="presentation" align="center" cellpadding="0" cellspacing="0" border="0" style="margin:26px auto 12px;border-collapse:collapse;">
                  <tr>
                    <td align="center" bgcolor="#1F3B5C" style="background:#1F3B5C;border-radius:8px;">
                      <a href="{{.ActionURL}}" style="display:inline-block;padding:14px 24px;color:#ffffff;font-size:16px;font-weight:bold;line-height:1.2;text-decoration:none;">{{.Action}}</a>
                    </td>
                  </tr>
                </table>
                {{end}}{{if .Answer}}
                <p dir="ltr" style="margin:0 0 20px;color:#4E5868;font-size:13px;line-height:1.6;text-align:center;word-break:break-all;direction:ltr;">{{.ActionURL}}</p>
                {{- end}}
                <p style="margin:0;padding-top:20px;border-top:1px solid #E6E0D4;color:#4E5868;font-size:14px;line-height:1.7;">{{.Footer}}</p>
              </td>
            </tr>
            <tr>
              <td align="center" bgcolor="#F6F4EF" style="padding:18px 24px;background:#F6F4EF;color:#4E5868;font-size:13px;line-height:1.6;text-align:center;">{{.FooterLabel}}</td>
            </tr>
          </table>
        </td>
      </tr>
    </table>
  </body>
</html>`))

// messagePage is what stands in the shell. A field without a value leaves nothing
// behind, not even an empty line.
type messagePage struct {
	Preheader                              string
	Title, Body, Action, ActionURL, Footer string
	Expiry, ExpiryLabel, Code              string
	Answer                                 *answerParts
}

func (r *Renderer) shell(page messagePage) (string, error) {
	var buffer bytes.Buffer
	if err := htmlMessageTemplate.Execute(&buffer, struct {
		messagePage
		SiteName, FooterLabel, LessonLabel string
	}{page, r.siteName, footerLabel(r.siteName), lessonLabel}); err != nil {
		return "", err
	}
	return buffer.String(), nil
}

func preheaderFor(templateContract string) string {
	if templateContract == TemplateVerifyEmailOTP {
		return "استخدم رمز التحقق لإكمال إعداد حسابك."
	}
	return "رسالة آلية تتعلق بأمان حسابك."
}

func footerLabel(siteName string) string {
	return "هذه رسالة آلية من " + siteName + "."
}
