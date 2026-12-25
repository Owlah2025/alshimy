package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/listening"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
)

type studentHandlers struct {
	students  *identity.Students
	listening *listening.Store
}

type studentNameRequest struct {
	Name string `json:"name"`
}

func (h *studentHandlers) profile(c *gin.Context) {
	profile, err := h.students.Profile(c.Request.Context(), signedInAccount(c))
	if err != nil {
		writeStudentProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

func (h *studentHandlers) rename(c *gin.Context) {
	profile, err := h.students.Rename(c.Request.Context(), signedInAccount(c),
		bound[studentNameRequest](c).Name, requestid.FromContext(c.Request.Context()))
	if err != nil {
		writeStudentProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

// series is «أكمل الاستماع» of «حسابي».
func (h *studentHandlers) series(c *gin.Context) {
	series, err := h.listening.Series(c.Request.Context(), signedInAccount(c))
	if err != nil {
		writeStudentProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": series})
}

func writeStudentProblem(c *gin.Context, err error) {
	var name identity.NameError
	switch {
	case errors.As(err, &name):
		writeProblem(c, nameProblem(name, "name"))
	case errors.Is(err, identity.ErrNameLocked):
		writeProblem(c, problem.NameLocked())
	case errors.Is(err, identity.ErrAccountNotFound):
		// The account ended between the door and here.
		writeProblem(c, problem.NotFound())
	default:
		writeProblem(c, problem.Internal(requestid.FromContext(c.Request.Context())))
	}
}

// nameProblem says what BR-A2 misses in a name, and not the name.
func nameProblem(refused identity.NameError, field string) problem.Problem {
	return problem.ValidationFailed().WithViolations(problem.Violation{
		Code: string(refused), Detail: "The full name does not fit.", Location: problem.LocationBody, Pointer: "#/" + field,
	})
}
