package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/humancheck"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
)

// questionBodyLimit fits 1,500 characters of four bytes, a name and an address.
const questionBodyLimit = 8 << 10

// trackingTokenHeader brings the token of a private link. It is never part of an
// address, because addresses are kept by programs on the way (FR-009).
const trackingTokenHeader = "X-Tracking-Token"

type questionService interface {
	Intake(ctx context.Context) (questions.Intake, error)
	Ask(ctx context.Context, input questions.Submission) (questions.Receipt, error)
	Similar(ctx context.Context, typed string) ([]questions.Similar, error)
	Track(ctx context.Context, token string) (questions.Tracked, error)
	Recording(ctx context.Context, token string) (io.ReadCloser, int64, error)
}

// QuestionFoundation is «اسأل الشيخ» for anybody, its inbox for the admins, and
// what Telegram calls (spec 006).
type QuestionFoundation struct {
	service questionService
	inbox   *questions.Service
	webhook telegramHandlers
}

// NewQuestionFoundation: the secret is what Telegram shows with its calls. Without
// one its route is not found.
func NewQuestionFoundation(service *questions.Service, bot *questions.Bot, webhookSecret config.Secret) (*QuestionFoundation, error) {
	if service == nil || bot == nil {
		return nil, errors.New("the service of the questions and the bot are required")
	}
	return &QuestionFoundation{service: service, inbox: service, webhook: telegramHandlers{bot: bot, secret: webhookSecret}}, nil
}

// hearing gives the bot the students too: one webhook hears both.
func (f QuestionFoundation) hearing(students studentBot) *QuestionFoundation {
	f.webhook.students = students
	return &f
}

// WithQuestionFoundation mounts the routes about questions. NewRouter asks for
// the anonymous boundary with them, whose form protection and human check stand
// before the form.
func WithQuestionFoundation(foundation *QuestionFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil || foundation.service == nil {
			return fmt.Errorf("complete question foundation is required")
		}
		if options.questions != nil {
			return fmt.Errorf("question foundation is already configured")
		}
		options.questions = foundation
		return nil
	}
}

func mountQuestionRoutes(v1 *gin.RouterGroup, foundation *QuestionFoundation, boundary *AdmissionFoundation) {
	h := &questionHandlers{service: foundation.service}
	publicRead(v1, "/ask", func(ctx context.Context, _ publicRequest) (questions.Intake, error) {
		return h.service.Intake(ctx)
	})
	v1.POST(
		"/questions",
		strictJSONMiddleware(func() any { return &questionRequest{} }, questionBodyLimit),
		boundary.security.requireAdmission(),
		boundary.humanCheck.require(humancheck.ActionAsk),
		boundary.requireRateDecisionOf(ratelimit.QuestionPolicy(), nil),
		noStore(),
		h.ask,
	)
	// A half-typed question is private. It comes in a body, because addresses are
	// kept by programs on the way (research R11).
	v1.POST(
		"/questions/similar",
		strictJSONMiddleware(func() any { return &similarRequest{} }, questionBodyLimit),
		boundary.security.requireAdmission(),
		boundary.requireRateDecisionOf(ratelimit.SimilarQuestionsPolicy(), nil),
		noStore(),
		h.similar,
	)
	mountTrackingRoutes(v1, h, boundary)
	v1.POST("/telegram/webhook", noStore(), foundation.webhook.webhook)
}

// mountTrackingRoutes mounts what a private link opens. The token is a secret and
// comes in a header, so these are not among the public reads, which get none. They
// have a sweep of their own (question_track_sweep_test.go).
func mountTrackingRoutes(v1 gin.IRouter, h *questionHandlers, boundary *AdmissionFoundation) {
	private := v1.Group("", boundary.requireRateDecisionOf(ratelimit.QuestionTrackPolicy(), nil), func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Header("X-Robots-Tag", "noindex, nofollow")
	})
	private.GET("/question-track", h.track)
	private.GET("/question-track/voice", h.recording)
}

type questionHandlers struct{ service questionService }

type questionRequest struct {
	RequestID  string  `json:"request_id"`
	Email      string  `json:"email"`
	Name       *string `json:"name"`
	CategoryID *string `json:"category_id"`
	Body       string  `json:"body"`
	Channel    string  `json:"channel"`
}

// questionReceipt holds the private link, so nobody may keep this answer.
type questionReceipt struct {
	Code      string `json:"code"`
	Track     string `json:"track"`
	LeftToday int    `json:"left_today"`
}

func (h *questionHandlers) ask(c *gin.Context) {
	request := bound[questionRequest](c)
	network, err := netip.ParseAddr(c.ClientIP())
	if err != nil {
		// Without an address the network's limit would count nobody.
		writeQuestionProblem(c, errors.New("the visitor has no address"))
		return
	}
	receipt, err := h.service.Ask(c.Request.Context(), questions.Submission{
		RequestID: request.RequestID, Email: request.Email, Name: request.Name, CategoryID: request.CategoryID,
		Body: request.Body, Channel: questions.Channel(request.Channel), Network: network,
	})
	if err != nil {
		writeQuestionProblem(c, err)
		return
	}
	status := http.StatusCreated
	if receipt.Repeated {
		status = http.StatusOK
	}
	c.JSON(status, questionReceipt{Code: receipt.Code, Track: receipt.Track, LeftToday: receipt.LeftToday})
}

type similarRequest struct {
	Text string `json:"text"`
}

func (h *questionHandlers) similar(c *gin.Context) {
	found, err := h.service.Similar(c.Request.Context(), bound[similarRequest](c).Text)
	if err != nil {
		writeQuestionProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"questions": found})
}

func (h *questionHandlers) track(c *gin.Context) {
	question, err := h.service.Track(c.Request.Context(), c.GetHeader(trackingTokenHeader))
	if err != nil {
		writeQuestionProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, question)
}

func (h *questionHandlers) recording(c *gin.Context) {
	file, size, err := h.service.Recording(c.Request.Context(), c.GetHeader(trackingTokenHeader))
	if err != nil {
		writeQuestionProblem(c, err)
		return
	}
	defer file.Close()
	c.DataFromReader(http.StatusOK, size, "audio/mpeg", file, nil)
}

// writeRefusedFields names every refused field of a form at once.
func writeRefusedFields(c *gin.Context, fields questions.FieldErrors) {
	violations := make([]problem.Violation, len(fields))
	for i, field := range fields {
		violations[i] = problem.Violation{Code: field.Code, Location: problem.LocationBody, Pointer: "#/" + field.Field}
	}
	writeProblem(c, problem.ValidationFailed().WithViolations(violations...))
}

func writeQuestionProblem(c *gin.Context, err error) {
	var fields questions.FieldErrors
	var closed *questions.ClosedError
	var limit *questions.LimitError
	switch {
	case errors.As(err, &fields):
		writeRefusedFields(c, fields)
	case errors.As(err, &closed):
		writeProblem(c, problem.IntakeClosed(closed.Message))
	case errors.As(err, &limit) && limit.Kind == questions.LimitEmail:
		writeProblem(c, problem.QuestionLimitEmail(limit.Limit))
	case errors.As(err, &limit):
		writeProblem(c, problem.QuestionLimitNetwork())
	case errors.Is(err, questions.ErrNoQuestion):
		writeProblem(c, problem.NotFound())
	case errors.Is(err, questions.ErrPressReused):
		writeProblem(c, problem.RequestIDReused())
	default:
		writeProblem(c, problem.Internal(requestid.FromContext(c.Request.Context())))
	}
}
