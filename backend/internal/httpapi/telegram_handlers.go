package httpapi

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
	"github.com/Owlah2025/alshimy/backend/internal/telegram"
)

// webhookBodyLimit fits the longest message with all that Telegram says about it.
const webhookBodyLimit = 64 << 10

type botService interface {
	Hear(ctx context.Context, heard telegram.Heard) (*telegram.Answer, error)
}

// studentBot answers what is about the account of a student, and says false for
// everything else (spec 007).
type studentBot interface {
	HearBot(ctx context.Context, heard telegram.Heard, requestID string) (*telegram.Answer, bool, error)
}

type telegramHandlers struct {
	bot    botService
	secret config.Secret
	// students is nil where no routes of students are mounted.
	students studentBot
}

func (h *telegramHandlers) hear(ctx context.Context, heard telegram.Heard) (*telegram.Answer, error) {
	if h.students != nil {
		if answer, ours, err := h.students.HearBot(ctx, heard, requestid.FromContext(ctx)); ours || err != nil {
			return answer, err
		}
	}
	return h.bot.Hear(ctx, heard)
}

// webhook takes what people write to the bot (FR-028). Only Telegram knows the
// secret, which stands before everything else, so there is no cookie, no form
// protection and no limiter here.
//
// Telegram repeats a call that got another answer than 200. So everything that was
// read gets one, also what means nothing to us, and only a database that is away
// does not.
func (h *telegramHandlers) webhook(c *gin.Context) {
	if h.secret.IsEmpty() || h.bot == nil {
		writeProblem(c, problem.NotFound())
		return
	}
	if !h.secret.EqualString(c.GetHeader(telegram.SecretHeader)) {
		writeProblem(c, problem.Unauthenticated())
		return
	}
	update, tooLarge, err := readBounded(c.Request.Body, webhookBodyLimit)
	switch {
	case tooLarge:
		writeProblem(c, problem.ContentTooLarge())
		return
	case err != nil:
		writeProblem(c, problem.Malformed())
		return
	}
	heard, ours := telegram.Hear(update)
	if !ours {
		c.Status(http.StatusOK)
		return
	}
	answer, err := h.hear(c.Request.Context(), heard)
	if err != nil {
		writeProblem(c, problem.DependencyUnavailable())
		return
	}
	c.JSON(http.StatusOK, answer)
}
