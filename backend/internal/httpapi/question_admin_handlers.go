package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
)

// mountQuestionAdminRoutes mounts the inbox of the panel. Words of a private
// question are in no address of it: a search comes in a body (FR-039).
func mountQuestionAdminRoutes(admin *gin.RouterGroup, foundation *QuestionFoundation, boundary adminBoundary) {
	h := &questionAdminHandlers{inbox: foundation.inbox}
	desk := boundary.group(admin, "/questions", identity.CapContentManagement)
	desk.GET("", h.list)
	desk.POST("/search", body[questionSearchBody](), h.search)
	desk.POST("/close", body[closeQuestionsBody](), h.closeMany)
	desk.GET("/:id", h.read)
	desk.DELETE("/:id", withVersion(h.remove))
	desk.GET("/:id/voice", h.voice)
	desk.PUT("/:id/draft", body[answerBody](), withVersion(h.saveDraft))
	desk.POST("/:id/answer", body[answerBody](), withVersion(h.send))
	desk.PATCH("/:id/answer", body[changedAnswerBody](), withVersion(h.change))
	desk.POST("/:id/deliveries", withVersion(h.sendAgain))
	desk.PUT("/:id/category", body[questionCategoryBody](), withVersion(h.setCategory))
	desk.POST("/:id/reopen", withVersion(h.reopen))
	desk.PUT("/:id/publication", body[publicationBody](), withVersion(h.publish))
	desk.DELETE("/:id/publication", withVersion(h.unpublish))
	desk.PUT("/:id/featured", body[featuredBody](), withVersion(h.feature))
}

type questionAdminHandlers struct{ inbox *questions.Service }

type questionSearchBody struct {
	Query    string  `json:"q"`
	Category *string `json:"category"`
	Page     int     `json:"page"`
}

type closeQuestionsBody struct {
	Questions []content.VersionedID `json:"questions"`
	Reason    string                `json:"reason"`
}

type answerBody struct {
	Text       string  `json:"text"`
	VoiceID    *string `json:"voice_id"`
	ItemID     *string `json:"item_id"`
	ItemAtSec  *int    `json:"item_at_sec"`
	Visibility string  `json:"visibility"`
}

type changedAnswerBody struct {
	answerBody
	Resend bool `json:"resend"`
}

type questionCategoryBody struct {
	CategoryID *string `json:"category_id"`
}

type publicationBody struct {
	Title      string              `json:"title"`
	Body       string              `json:"body"`
	CategoryID *string             `json:"category_id"`
	Reviewed   bool                `json:"reviewed"`
	Despite    []questions.Finding `json:"despite"`
}

type featuredBody struct {
	Featured bool `json:"featured"`
}

func (b answerBody) draft() questions.Draft {
	return questions.Draft{Text: b.Text, VoiceID: b.VoiceID, ItemID: b.ItemID, ItemAtSec: b.ItemAtSec, Visibility: b.Visibility}
}

func (h *questionAdminHandlers) list(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	inbox, err := h.inbox.List(c.Request.Context(), c.GetString(ctxUserIDKey),
		questions.Tab(c.DefaultQuery("tab", string(questions.TabNew))), c.Query("category"), page)
	answerQuestion(c, inbox, err)
}

func (h *questionAdminHandlers) search(c *gin.Context) {
	request := bound[questionSearchBody](c)
	category := ""
	if request.Category != nil {
		category = *request.Category
	}
	inbox, err := h.inbox.Search(c.Request.Context(), c.GetString(ctxUserIDKey), request.Query, category, request.Page)
	answerQuestion(c, inbox, err)
}

func (h *questionAdminHandlers) closeMany(c *gin.Context) {
	request := bound[closeQuestionsBody](c)
	if err := h.inbox.Close(c.Request.Context(), contentActor(c), request.Questions, request.Reason); err != nil {
		writeQuestionAdminProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *questionAdminHandlers) read(c *gin.Context) {
	question, err := h.inbox.Get(c.Request.Context(), c.GetString(ctxUserIDKey), c.Param("id"))
	answerQuestion(c, question, err)
}

func (h *questionAdminHandlers) remove(c *gin.Context, version int) {
	if err := h.inbox.Delete(c.Request.Context(), contentActor(c), c.Param("id"), version); err != nil {
		writeQuestionAdminProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *questionAdminHandlers) voice(c *gin.Context) {
	file, size, err := h.inbox.VoiceOf(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeQuestionAdminProblem(c, err)
		return
	}
	defer file.Close()
	c.DataFromReader(http.StatusOK, size, "audio/mpeg", file, nil)
}

func (h *questionAdminHandlers) saveDraft(c *gin.Context, version int) {
	question, err := h.inbox.SaveDraft(c.Request.Context(), contentActor(c), c.Param("id"), version, bound[answerBody](c).draft())
	answerQuestion(c, question, err)
}

func (h *questionAdminHandlers) send(c *gin.Context, version int) {
	question, err := h.inbox.Send(c.Request.Context(), contentActor(c), c.Param("id"), version, bound[answerBody](c).draft())
	answerQuestion(c, question, err)
}

func (h *questionAdminHandlers) change(c *gin.Context, version int) {
	request := bound[changedAnswerBody](c)
	question, err := h.inbox.Change(c.Request.Context(), contentActor(c), c.Param("id"), version, request.draft(), request.Resend)
	answerQuestion(c, question, err)
}

func (h *questionAdminHandlers) sendAgain(c *gin.Context, version int) {
	question, err := h.inbox.SendAgain(c.Request.Context(), contentActor(c), c.Param("id"), version)
	answerQuestion(c, question, err)
}

func (h *questionAdminHandlers) setCategory(c *gin.Context, version int) {
	question, err := h.inbox.SetCategory(c.Request.Context(), contentActor(c), c.Param("id"), version, bound[questionCategoryBody](c).CategoryID)
	answerQuestion(c, question, err)
}

func (h *questionAdminHandlers) reopen(c *gin.Context, version int) {
	question, err := h.inbox.Reopen(c.Request.Context(), contentActor(c), c.Param("id"), version)
	answerQuestion(c, question, err)
}

func (h *questionAdminHandlers) publish(c *gin.Context, version int) {
	request := bound[publicationBody](c)
	question, err := h.inbox.Publish(c.Request.Context(), contentActor(c), c.Param("id"), version,
		questions.Wording{Title: request.Title, Body: request.Body, CategoryID: request.CategoryID}, request.Reviewed, request.Despite)
	answerQuestion(c, question, err)
}

func (h *questionAdminHandlers) unpublish(c *gin.Context, version int) {
	question, err := h.inbox.Unpublish(c.Request.Context(), contentActor(c), c.Param("id"), version)
	answerQuestion(c, question, err)
}

func (h *questionAdminHandlers) feature(c *gin.Context, version int) {
	question, err := h.inbox.Feature(c.Request.Context(), contentActor(c), c.Param("id"), version, bound[featuredBody](c).Featured)
	answerQuestion(c, question, err)
}

func answerQuestion(c *gin.Context, value any, err error) {
	if err != nil {
		writeQuestionAdminProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, value)
}

func writeQuestionAdminProblem(c *gin.Context, err error) {
	var fields questions.FieldErrors
	var personal *questions.PersonalDetailsError
	switch {
	case errors.As(err, &fields):
		writeRefusedFields(c, fields)
	case errors.Is(err, questions.ErrAnswerEmpty):
		writeProblem(c, problem.AnswerEmpty())
	case errors.Is(err, questions.ErrPrivateStays):
		writeProblem(c, problem.PrivateStaysPrivate())
	case errors.Is(err, questions.ErrAnswerPrivate):
		writeProblem(c, problem.AnswerIsPrivate())
	case errors.Is(err, questions.ErrNotReviewed):
		writeProblem(c, problem.NotReviewed())
	case errors.As(err, &personal):
		writeProblem(c, problem.PersonalDetailsFound(personal.Findings))
	default:
		writeContentProblem(c, err)
	}
}
