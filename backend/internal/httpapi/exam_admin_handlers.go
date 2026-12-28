package httpapi

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
)

// ExamFoundation is the exams for the admins (spec 007). What a student gets of
// them is mounted under /me, with the boundary of students.
type ExamFoundation struct{ service *exams.Service }

func NewExamFoundation(service *exams.Service) (*ExamFoundation, error) {
	if service == nil {
		return nil, errors.New("the service of the exams is required")
	}
	return &ExamFoundation{service: service}, nil
}

// WithExamFoundation mounts the exams of the panel.
func WithExamFoundation(foundation *ExamFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil || foundation.service == nil {
			return fmt.Errorf("complete exam foundation is required")
		}
		if options.exams != nil {
			return fmt.Errorf("exam foundation is already configured")
		}
		options.exams = foundation
		return nil
	}
}

func mountExamAdminRoutes(admin *gin.RouterGroup, foundation *ExamFoundation, boundary adminBoundary) {
	h := &examAdminHandlers{service: foundation.service}
	ofSeries := boundary.group(admin, "/series/:id/exam", identity.CapContentManagement)
	ofSeries.GET("", h.ofSeries)
	ofSeries.POST("", h.create)
	desk := boundary.group(admin, "/exams", identity.CapContentManagement)
	desk.GET("", h.list)
	desk.PATCH("/:id", body[exams.SettingsInput](), withVersion(h.changeSettings))
	desk.DELETE("/:id", withVersion(h.remove))
	desk.PUT("/:id/questions/:qid", body[exams.Question](), withVersion(h.putQuestion))
	desk.DELETE("/:id/questions/:qid", withVersion(h.removeQuestion))
	desk.PUT("/:id/order", body[examOrderBody](), withVersion(h.reorder))
	desk.POST("/:id/publication", body[examPublicationBody](), withVersion(h.publish))
	desk.DELETE("/:id/publication", withVersion(h.close))
	desk.DELETE("/:id/draft", withVersion(h.discardDraft))
	desk.GET("/:id/attempts", h.attempts)
	desk.GET("/:id/attempts/file", h.results)
	boundary.group(admin, "/grading", identity.CapContentManagement).GET("", h.grading)
	attempts := boundary.group(admin, "/attempts", identity.CapContentManagement)
	attempts.GET("/:id", h.attempt)
	attempts.DELETE("/:id", withVersion(h.removeAttempt))
	attempts.PUT("/:id/scores", body[exams.Scoring](), withVersion(h.score))
	attempts.POST("/:id/release", body[attemptReleaseBody](), withVersion(h.release))
	attempts.POST("/:id/reopening", withVersion(h.reopen))
}

type examAdminHandlers struct{ service *exams.Service }

type examOrderBody struct {
	Questions []string `json:"questions"`
}

type examPublicationBody struct {
	As *string `json:"as"`
}

// attemptReleaseBody is what the page announces before the press (FR-039).
type attemptReleaseBody struct {
	Total *int `json:"total" binding:"required"`
}

func (h *examAdminHandlers) list(c *gin.Context) {
	list, err := h.service.List(c.Request.Context())
	answerExam(c, http.StatusOK, list, err)
}

// ofSeries is the exam of a series, or the series alone: the editor begins there.
func (h *examAdminHandlers) ofSeries(c *gin.Context) {
	exam, err := h.service.OfSeries(c.Request.Context(), c.Param("id"))
	if !errors.Is(err, content.ErrNotFound) {
		answerExam(c, http.StatusOK, exam, err)
		return
	}
	series, err := h.service.Series(c.Request.Context(), c.Param("id"))
	answerExam(c, http.StatusOK, gin.H{"exam": nil, "series": series}, err)
}

func (h *examAdminHandlers) create(c *gin.Context) {
	exam, err := h.service.Create(c.Request.Context(), contentActor(c), c.Param("id"))
	answerExam(c, http.StatusCreated, exam, err)
}

func (h *examAdminHandlers) changeSettings(c *gin.Context, version int) {
	exam, err := h.service.ChangeSettings(c.Request.Context(), contentActor(c), c.Param("id"), version, *bound[exams.SettingsInput](c))
	answerExam(c, http.StatusOK, exam, err)
}

func (h *examAdminHandlers) remove(c *gin.Context, version int) {
	if err := h.service.Delete(c.Request.Context(), contentActor(c), c.Param("id"), version); err != nil {
		writeExamProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *examAdminHandlers) putQuestion(c *gin.Context, version int) {
	question := *bound[exams.Question](c)
	if question.ID != c.Param("qid") {
		writeExamProblem(c, &content.FieldError{Field: "id", Code: content.CodeInvalid})
		return
	}
	exam, err := h.service.PutQuestion(c.Request.Context(), contentActor(c), c.Param("id"), version, question)
	answerExam(c, http.StatusOK, exam, err)
}

func (h *examAdminHandlers) removeQuestion(c *gin.Context, version int) {
	exam, err := h.service.RemoveQuestion(c.Request.Context(), contentActor(c), c.Param("id"), version, c.Param("qid"))
	answerExam(c, http.StatusOK, exam, err)
}

func (h *examAdminHandlers) reorder(c *gin.Context, version int) {
	exam, err := h.service.Reorder(c.Request.Context(), contentActor(c), c.Param("id"), version, bound[examOrderBody](c).Questions)
	answerExam(c, http.StatusOK, exam, err)
}

func (h *examAdminHandlers) publish(c *gin.Context, version int) {
	as := ""
	if wanted := bound[examPublicationBody](c).As; wanted != nil {
		as = *wanted
	}
	exam, err := h.service.Publish(c.Request.Context(), contentActor(c), c.Param("id"), version, as)
	answerExam(c, http.StatusOK, exam, err)
}

func (h *examAdminHandlers) close(c *gin.Context, version int) {
	exam, err := h.service.Close(c.Request.Context(), contentActor(c), c.Param("id"), version)
	answerExam(c, http.StatusOK, exam, err)
}

func (h *examAdminHandlers) discardDraft(c *gin.Context, version int) {
	exam, err := h.service.DiscardDraft(c.Request.Context(), contentActor(c), c.Param("id"), version)
	answerExam(c, http.StatusOK, exam, err)
}

func (h *examAdminHandlers) attempts(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	list, err := h.service.Attempts(c.Request.Context(), c.GetString(ctxUserIDKey), c.Param("id"), c.Query("state"), page)
	answerExam(c, http.StatusOK, list, err)
}

// results is the file of an exam, sent while it is read. A file that broke in the
// middle ends the connection, so that no browser keeps it as a whole one.
func (h *examAdminHandlers) results(c *gin.Context) {
	begun := false
	err := h.service.WriteResults(c.Request.Context(), contentActor(c), c.Param("id"), func() io.Writer {
		begun = true
		c.Header("Content-Type", "text/csv; charset=utf-8")
		// The title of the series in a header would need care that nobody needs (research R15).
		c.Header("Content-Disposition", `attachment; filename="exam-results.csv"`)
		c.Status(http.StatusOK)
		return c.Writer
	})
	switch {
	case err != nil && begun:
		panic(http.ErrAbortHandler)
	case err != nil:
		writeExamProblem(c, err)
	}
}

func (h *examAdminHandlers) removeAttempt(c *gin.Context, version int) {
	if err := h.service.DeleteAttempt(c.Request.Context(), contentActor(c), c.Param("id"), version); err != nil {
		writeExamProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *examAdminHandlers) grading(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	list, err := h.service.Grading(c.Request.Context(), c.GetString(ctxUserIDKey), page)
	answerExam(c, http.StatusOK, list, err)
}

func (h *examAdminHandlers) attempt(c *gin.Context) {
	whole, err := h.service.Whole(c.Request.Context(), c.GetString(ctxUserIDKey), c.Param("id"))
	answerExam(c, http.StatusOK, whole, err)
}

func (h *examAdminHandlers) score(c *gin.Context, version int) {
	whole, err := h.service.Score(c.Request.Context(), contentActor(c), c.Param("id"), version, *bound[exams.Scoring](c))
	answerExam(c, http.StatusOK, whole, err)
}

func (h *examAdminHandlers) release(c *gin.Context, version int) {
	whole, err := h.service.Release(c.Request.Context(), contentActor(c), c.Param("id"), version, *bound[attemptReleaseBody](c).Total)
	answerExam(c, http.StatusOK, whole, err)
}

func (h *examAdminHandlers) reopen(c *gin.Context, version int) {
	whole, err := h.service.Reopen(c.Request.Context(), contentActor(c), c.Param("id"), version)
	answerExam(c, http.StatusOK, whole, err)
}

func answerExam(c *gin.Context, status int, value any, err error) {
	if err != nil {
		writeExamProblem(c, err)
		return
	}
	c.JSON(status, value)
}

func writeExamProblem(c *gin.Context, err error) {
	var incomplete *exams.IncompleteError
	var running *exams.RunningError
	switch {
	case errors.As(err, &incomplete):
		writeProblem(c, problem.ExamIncomplete(incomplete.Missing))
	case errors.Is(err, exams.ErrExamExists):
		writeProblem(c, problem.ExamExists())
	case errors.Is(err, exams.ErrHasAttempts):
		writeProblem(c, problem.ExamHasAttempts())
	case errors.Is(err, exams.ErrChoosePublishing):
		writeProblem(c, problem.ChoosePublishing())
	case errors.As(err, &running):
		writeProblem(c, problem.StillRunning(running.Ends))
	case errors.Is(err, exams.ErrOwnAttempt):
		writeProblem(c, problem.OwnAttempt())
	case errors.Is(err, exams.ErrNotAllScored):
		writeProblem(c, problem.NotAllScored())
	case errors.Is(err, exams.ErrTotalChanged):
		writeProblem(c, problem.TotalChanged())
	case errors.Is(err, exams.ErrNothingToGrade):
		writeProblem(c, problem.NothingToGrade())
	case errors.Is(err, exams.ErrAnotherAttemptOpen):
		writeProblem(c, problem.AnotherAttemptOpen())
	default:
		writeContentProblem(c, err)
	}
}
