package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/listening"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
)

type studentHandlers struct {
	students  *identity.Students
	listening *listening.Store
	fresh     time.Duration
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

// delete deletes the account of the student, whose cookie goes with it (BR-D2).
func (h *studentHandlers) delete(c *gin.Context) {
	if err := h.students.DeleteOwn(c.Request.Context(), signedInAction(c, h.fresh)); err != nil {
		writeStudentProblem(c, err)
		return
	}
	auth.ClearSessionCookie(c.Writer)
	c.Status(http.StatusNoContent)
}

// telegramLink gives a student the link that connects the bot (BR-A5).
func (h *studentHandlers) telegramLink(c *gin.Context) {
	link, err := h.students.NewTelegramLink(c.Request.Context(), signedInAccount(c))
	if err != nil {
		writeStudentProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, link)
}

func (h *studentHandlers) disconnectTelegram(c *gin.Context) {
	if err := h.students.DisconnectTelegram(c.Request.Context(), signedInAccount(c), requestid.FromContext(c.Request.Context())); err != nil {
		writeStudentProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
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

type listeningRequest struct {
	Changes []listening.Change `json:"changes"`
}

// places is what the account knows, for a device that has just been signed in.
func (h *studentHandlers) places(c *gin.Context) {
	places, err := h.listening.Places(c.Request.Context(), signedInAccount(c))
	if err != nil {
		writeStudentProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": places})
}

func (h *studentHandlers) listen(c *gin.Context) {
	if err := h.listening.Write(c.Request.Context(), signedInAccount(c), bound[listeningRequest](c).Changes); err != nil {
		writeStudentProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeStudentProblem(c *gin.Context, err error) {
	var name identity.NameError
	switch {
	case errors.As(err, &name):
		writeProblem(c, nameProblem(name, "name"))
	case errors.Is(err, identity.ErrNameLocked):
		writeProblem(c, problem.NameLocked())
	case errors.Is(err, identity.ErrRecentAuthRequired):
		writeProblem(c, problem.RecentAuthenticationRequired())
	case errors.Is(err, identity.ErrTelegramOff):
		writeProblem(c, problem.TelegramOff())
	case errors.Is(err, listening.ErrChanges):
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "INVALID_VALUE", Detail: "The changes do not fit.", Location: problem.LocationBody, Pointer: "#/changes",
		}))
	case errors.Is(err, identity.ErrAccountNotFound), errors.Is(err, listening.ErrNoStudent):
		// The account ended between the door and here.
		writeProblem(c, problem.NotFound())
	default:
		writeAttemptProblem(c, err)
	}
}

// nameProblem says what BR-A2 misses in a name, and not the name.
func nameProblem(refused identity.NameError, field string) problem.Problem {
	return problem.ValidationFailed().WithViolations(problem.Violation{
		Code: string(refused), Detail: "The full name does not fit.", Location: problem.LocationBody, Pointer: "#/" + field,
	})
}
