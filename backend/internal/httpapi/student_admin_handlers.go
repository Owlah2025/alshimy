package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
)

// studentAdminHandlers are the students as the admins see them (spec 007, US10).
// The words of a search are in the body, because an address of the API is written
// down on the way (FR-046).
type studentAdminHandlers struct {
	students *identity.Students
	exams    *exams.Service
	fresh    time.Duration
}

func mountStudentAdminRoutes(admin *gin.RouterGroup, foundation *StudentFoundation, boundary adminBoundary) {
	h := &studentAdminHandlers{students: foundation.students, exams: foundation.exams, fresh: foundation.fresh}
	students := boundary.group(admin, "/students", identity.CapSecurityOperations)
	students.POST("/search", body[studentSearchBody](), h.search)
	students.GET("/:id", h.read)
	students.DELETE("/:id", withVersion(h.delete))
	students.PATCH("/:id", body[studentNameRequest](), withVersion(h.rename))
	students.POST("/:id/suspension", body[suspensionBody](), withVersion(h.suspend))
	students.DELETE("/:id/suspension", withVersion(h.reinstate))
}

type studentSearchBody struct {
	Query string  `json:"q"`
	State *string `json:"state"`
	Page  int     `json:"page"`
}

type suspensionBody struct {
	Reason string `json:"reason"`
}

func (h *studentAdminHandlers) search(c *gin.Context) {
	request := bound[studentSearchBody](c)
	state := ""
	if request.State != nil {
		if state = *request.State; state != identity.StudentActive && state != identity.StudentSuspended {
			writeProblem(c, invalidIn("state"))
			return
		}
	}
	list, err := h.students.Search(c.Request.Context(), request.Query, state, request.Page)
	if err != nil {
		writeStudentAdminProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// wholeStudent is an account with its exams.
type wholeStudent struct {
	identity.StudentAccount
	Exams []exams.StudentExam `json:"exams"`
}

func (h *studentAdminHandlers) read(c *gin.Context) {
	if id, ok := studentID(c); ok {
		account, err := h.students.Account(c.Request.Context(), id)
		h.answer(c, account, err)
	}
}

func (h *studentAdminHandlers) rename(c *gin.Context, version int) {
	if id, ok := studentID(c); ok {
		account, err := h.students.RenameByAdmin(c.Request.Context(), h.by(c), id, version, bound[studentNameRequest](c).Name)
		h.answer(c, account, err)
	}
}

func (h *studentAdminHandlers) suspend(c *gin.Context, version int) {
	if id, ok := studentID(c); ok {
		account, err := h.students.Suspend(c.Request.Context(), h.by(c), id, version, bound[suspensionBody](c).Reason)
		h.answer(c, account, err)
	}
}

func (h *studentAdminHandlers) reinstate(c *gin.Context, version int) {
	if id, ok := studentID(c); ok {
		account, err := h.students.Reinstate(c.Request.Context(), h.by(c), id, version)
		h.answer(c, account, err)
	}
}

func (h *studentAdminHandlers) delete(c *gin.Context, version int) {
	id, ok := studentID(c)
	if !ok {
		return
	}
	if err := h.students.DeleteByAdmin(c.Request.Context(), h.by(c), id, version); err != nil {
		writeStudentAdminProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// answer is the student after a change, with the exams beside it.
func (h *studentAdminHandlers) answer(c *gin.Context, account identity.StudentAccount, err error) {
	whole := wholeStudent{StudentAccount: account}
	if err == nil {
		whole.Exams, err = h.exams.OfStudent(c.Request.Context(), c.GetString(ctxUserIDKey), account.ID)
	}
	if err != nil {
		writeStudentAdminProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, whole)
}

// studentID is the id in the path, or the answer that there is no such student.
func studentID(c *gin.Context) (string, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeProblem(c, problem.NotFound())
		return "", false
	}
	return id.String(), true
}

func (h *studentAdminHandlers) by(c *gin.Context) identity.AdminAction {
	return signedInAction(c, h.fresh)
}

// signedInAction is who is signed in, with the session that has to be fresh.
func signedInAction(c *gin.Context, fresh time.Duration) identity.AdminAction {
	principal, _ := principalFrom(c)
	return identity.AdminAction{
		Principal: principal, Session: c.MustGet("authenticated_session").(identity.Session), Fresh: fresh,
		RequestID: requestid.FromContext(c.Request.Context()),
	}
}

func invalidIn(field string) problem.Problem {
	return problem.ValidationFailed().WithViolations(problem.Violation{Code: "INVALID_VALUE", Location: problem.LocationBody, Pointer: "#/" + field})
}

func writeStudentAdminProblem(c *gin.Context, err error) {
	var name identity.NameError
	switch {
	case errors.As(err, &name):
		writeProblem(c, nameProblem(name, "name"))
	case errors.Is(err, identity.ErrAccountNotFound):
		writeProblem(c, problem.NotFound())
	case errors.Is(err, identity.ErrAccountChanged):
		writeProblem(c, problem.EditConflict())
	case errors.Is(err, identity.ErrUnknownReason):
		writeProblem(c, invalidIn("reason"))
	case errors.Is(err, identity.ErrRecentAuthRequired):
		writeProblem(c, problem.RecentAuthenticationRequired())
	case errors.Is(err, identity.ErrUnauthorized):
		writeProblem(c, problem.NotAuthorized())
	default:
		writeContentProblem(c, err)
	}
}
