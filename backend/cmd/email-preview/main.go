// Command email-preview serves renderer-only transactional email fixtures.
//
// It is intentionally separate from the API and worker. The command refuses to
// run outside development, binds only to loopback, uses no database or sender,
// and is not built into either production runtime image.
package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/email"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

const (
	defaultListen       = "127.0.0.1:18081"
	defaultPublicOrigin = "http://localhost:3000"
	fixtureDestination  = "preview.student@example.invalid"
	fixtureCode         = "000000"
	fixtureResetToken   = "preview-reset-token"
)

var supportedLocales = []string{"ar"}

var supportedContracts = []string{
	email.TemplateVerifyEmailOTP,
	email.TemplatePasswordReset,
	answerContract,
}

// answerContract is the email about an answer (spec 006), which has no template
// contract of its own: it does not go through the outbox.
const answerContract = "answer"

func main() {
	if err := run(os.Args[1:], os.Getenv("APP_ENV")); err != nil {
		fmt.Fprintf(os.Stderr, "email-preview: %s\n", err)
		os.Exit(1)
	}
}

func run(args []string, appEnv string) error {
	if err := validatePreviewEnvironment(appEnv); err != nil {
		return err
	}
	flags := flag.NewFlagSet("email-preview", flag.ContinueOnError)
	listen := flags.String("listen", defaultListen, "loopback address for the preview server")
	publicOrigin := flags.String("public-origin", defaultPublicOrigin, "local public origin used for absolute assets and links")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected positional argument %q", flags.Arg(0))
	}
	if err := validateLoopbackAddress(*listen); err != nil {
		return err
	}
	renderer, err := email.NewRenderer(email.RendererOptions{
		PublicOrigin: *publicOrigin,
		FromAddress:  "preview@alshimy.invalid",
		FromName:     config.DefaultSiteName,
		SiteName:     config.DefaultSiteName,
		ReplyTo:      "support@alshimy.invalid",
	})
	if err != nil {
		return fmt.Errorf("building renderer: %w", err)
	}

	mux := http.NewServeMux()
	for _, contract := range supportedContracts {
		for _, locale := range supportedLocales {
			mux.HandleFunc("/email/"+contract+"/"+locale, previewHandler(renderer, contract, locale))
		}
	}
	for _, locale := range supportedLocales {
		mux.HandleFunc("/"+email.TemplateVerifyEmailOTP+"/"+locale, previewHandler(renderer, email.TemplateVerifyEmailOTP, locale))
	}
	server := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	for _, contract := range supportedContracts {
		fmt.Printf("email preview: http://%s/email/%s/ar\n", *listen, contract)
	}
	return server.ListenAndServe()
}

func validatePreviewEnvironment(appEnv string) error {
	if appEnv != "development" {
		return errors.New("APP_ENV=development is required; preview never runs in production")
	}
	return nil
}

func validateLoopbackAddress(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() || host != "127.0.0.1" {
		return errors.New("preview listen address must be 127.0.0.1 with a valid port")
	}
	return nil
}

func previewHandler(renderer *email.Renderer, contract, locale string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			writer.Header().Set("Allow", http.MethodGet)
			http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		message, err := renderFixture(renderer, contract, locale)
		if err != nil {
			http.Error(writer, "preview rendering failed", http.StatusInternalServerError)
			return
		}
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write([]byte(message.HTML))
	}
}

func renderFixture(renderer *email.Renderer, contract, locale string) (email.Message, error) {
	if contract == answerContract {
		return renderer.RenderAnswer(email.Answer{
			Recipient: fixtureDestination, Code: "Q-7K3M9", Page: "/ask/track/" + strings.Repeat("0", 43),
			Text: "[نص رد الشيخ، أول فقرة]\n[سطر تاني]\n\n[فقرة تانية]", VoiceSec: 185,
			Lesson: &email.LinkedLesson{Title: "درس تجريبي", Page: "/series/preview/4", AtSec: 760},
		})
	}
	request := email.RenderRequest{
		Event: outbox.Event{
			ID:          "preview-" + contract,
			AggregateID: "preview-account",
		},
		Template: contract,
		Locale:   locale,
		Payload: email.DeliveryPayload{
			Destination:      fixtureDestination,
			Locale:           locale,
			TemplateContract: contract,
			ExpiresAt:        time.Date(2030, time.January, 2, 15, 4, 0, 0, time.UTC),
		},
	}
	switch contract {
	case email.TemplateVerifyEmailOTP:
		request.Event.Type = "identity.email_verification_code_requested"
		request.Payload.VerificationToken = fixtureCode
	case email.TemplatePasswordReset:
		request.Event.Type = "identity.password_reset_requested"
		request.Payload.VerificationToken = fixtureResetToken
	default:
		return email.Message{}, fmt.Errorf("unsupported preview contract %q", contract)
	}
	return renderer.Render(request)
}
