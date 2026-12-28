package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
)

// examHandlers are the exams of one student, under /me (contracts/http-api.md of
// spec 007). What they answer is built in exams/student_view.go and nowhere else.
type examHandlers struct{ exams *exams.Service }

// startRequest names the series by the slug of its page.
type startRequest struct {
	Series string `json:"series"`
}

// holderRequest has the holder that a page had before it was loaded again.
type holderRequest struct {
	After *string `json:"after"`
}

func (h *examHandlers) mine(c *gin.Context) {
	mine, err := h.exams.Mine(c.Request.Context(), signedInAccount(c))
	answerStudent(c, http.StatusOK, gin.H{"data": mine}, err)
}

func (h *examHandlers) mineAt(c *gin.Context) {
	mine, err := h.exams.MineAt(c.Request.Context(), signedInAccount(c), c.Param("slug"))
	answerStudent(c, http.StatusOK, mine, err)
}

func (h *examHandlers) start(c *gin.Context) {
	session := c.MustGet("authenticated_session").(identity.Session)
	id, created, err := h.exams.Start(c.Request.Context(), signedInAccount(c), bound[startRequest](c).Series, session.AbsoluteExpiresAt)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	answerStudent(c, status, gin.H{"id": id}, err)
}

func (h *examHandlers) attempt(c *gin.Context) {
	attempt, err := h.exams.Attempt(c.Request.Context(), signedInAccount(c), c.Param("id"))
	answerStudent(c, http.StatusOK, attempt, err)
}

func (h *examHandlers) open(c *gin.Context) {
	paper, err := h.exams.Open(c.Request.Context(), signedInAccount(c), c.Param("id"), bound[holderRequest](c).After)
	answerStudent(c, http.StatusOK, paper, err)
}

func (h *examHandlers) store(c *gin.Context) {
	stored, err := h.exams.Store(c.Request.Context(), signedInAccount(c), c.Param("id"), *bound[exams.Sheet](c))
	answerStudent(c, http.StatusOK, stored, err)
}

func (h *examHandlers) submit(c *gin.Context) {
	attempt, err := h.exams.Submit(c.Request.Context(), signedInAccount(c), c.Param("id"), *bound[exams.Sheet](c))
	answerStudent(c, http.StatusOK, attempt, err)
}

func answerStudent(c *gin.Context, status int, value any, err error) {
	if err != nil {
		writeStudentProblem(c, err)
		return
	}
	c.JSON(status, value)
}

func writeAttemptProblem(c *gin.Context, err error) {
	switch {
	case errors.Is(err, exams.ErrNoStudent):
		// The account ended between the door and here.
		writeProblem(c, problem.NotFound())
	case errors.Is(err, exams.ErrExamClosed):
		writeProblem(c, problem.ExamClosed())
	case errors.Is(err, exams.ErrAwaitingGrading):
		writeProblem(c, problem.AwaitingGrading())
	case errors.Is(err, exams.ErrAlreadyPassed):
		writeProblem(c, problem.AlreadyPassed())
	case errors.Is(err, exams.ErrNoAttemptsLeft):
		writeProblem(c, problem.NoAttemptsLeft())
	case errors.Is(err, exams.ErrNameIncomplete):
		writeProblem(c, problem.NameIncomplete())
	case errors.Is(err, exams.ErrSignInAgain):
		writeProblem(c, problem.SignInAgain())
	case errors.Is(err, exams.ErrHeldElsewhere):
		writeProblem(c, problem.HeldElsewhere())
	case errors.Is(err, exams.ErrSubmitted):
		writeProblem(c, problem.AttemptSubmitted())
	default:
		writeContentProblem(c, err)
	}
}
