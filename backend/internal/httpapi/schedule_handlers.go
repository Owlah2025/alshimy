package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/schedule"
)

// ScheduleFoundation is the weekly schedule that an admin keeps (spec 003, US7).
type ScheduleFoundation struct{ service *schedule.Service }

func NewScheduleFoundation(service *schedule.Service) (*ScheduleFoundation, error) {
	if service == nil {
		return nil, errors.New("schedule service is required")
	}
	return &ScheduleFoundation{service: service}, nil
}

// WithScheduleFoundation mounts the admin routes of the schedule. Its public
// side is read by the public foundation.
func WithScheduleFoundation(foundation *ScheduleFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil || foundation.service == nil {
			return fmt.Errorf("complete schedule foundation is required")
		}
		if options.schedule != nil {
			return fmt.Errorf("schedule foundation is already configured")
		}
		options.schedule = foundation
		return nil
	}
}

func mountScheduleRoutes(admin *gin.RouterGroup, foundation *ScheduleFoundation, boundary adminBoundary) {
	service := foundation.service
	entries := boundary.group(admin, "/schedule", identity.CapAdminOperations)
	entries.GET("", func(c *gin.Context) {
		list, err := service.List(c.Request.Context())
		answer(c, http.StatusOK, gin.H{"data": list}, err)
	})
	entries.POST("", body[schedule.Input](), func(c *gin.Context) {
		created, err := service.Create(c.Request.Context(), contentActor(c), *bound[schedule.Input](c))
		answer(c, http.StatusCreated, created, err)
	})
	entries.PATCH("/:id", body[schedule.Input](), withVersion(func(c *gin.Context, version int) {
		updated, err := service.Update(c.Request.Context(), contentActor(c), c.Param("id"), version, *bound[schedule.Input](c))
		answer(c, http.StatusOK, updated, err)
	}))
	entries.DELETE("/:id", withVersion(func(c *gin.Context, version int) {
		answerEmpty(c, service.Delete(c.Request.Context(), contentActor(c), c.Param("id"), version))
	}))
	entries.POST("/order", body[contentOrderBody](), func(c *gin.Context) {
		list, err := service.Order(c.Request.Context(), contentActor(c), bound[contentOrderBody](c).IDs)
		answer(c, http.StatusOK, gin.H{"data": list}, err)
	})
}
