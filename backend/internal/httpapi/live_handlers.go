package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
)

// LiveFoundation is the top of the front page as the admins keep it: the live
// stream and the announcements (spec 004, US3, US4, US6).
type LiveFoundation struct {
	service *live.Service
	promos  *live.Promos
}

func NewLiveFoundation(service *live.Service, promos *live.Promos) (*LiveFoundation, error) {
	if service == nil || promos == nil {
		return nil, errors.New("the live service and the announcements are required")
	}
	return &LiveFoundation{service: service, promos: promos}, nil
}

// WithLiveFoundation mounts the admin routes of the live screen. Their public
// side is read by the public foundation.
func WithLiveFoundation(foundation *LiveFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil || foundation.service == nil || foundation.promos == nil {
			return fmt.Errorf("complete live foundation is required")
		}
		if options.live != nil {
			return fmt.Errorf("live foundation is already configured")
		}
		options.live = foundation
		return nil
	}
}

func mountLiveRoutes(admin *gin.RouterGroup, foundation *LiveFoundation, boundary adminBoundary) {
	service := foundation.service
	screen := boundary.group(admin, "/live", identity.CapContentManagement)
	screen.GET("", func(c *gin.Context) {
		status, err := service.Status(c.Request.Context())
		answer(c, http.StatusOK, status, err)
	})
	screen.POST("/previews", body[live.ManualInput](), func(c *gin.Context) {
		preview, err := service.Preview(*bound[live.ManualInput](c))
		answer(c, http.StatusOK, preview, err)
	})
	screen.POST("/manual", body[live.ManualInput](), func(c *gin.Context) {
		started, err := service.Start(c.Request.Context(), contentActor(c), *bound[live.ManualInput](c))
		answer(c, http.StatusCreated, started, err)
	})
	// Stopping changes nothing that another admin could lose, so it asks for no
	// version; the answer is the whole screen as it is now.
	screen.POST("/manual/:id/stop", func(c *gin.Context) {
		if err := service.Stop(c.Request.Context(), contentActor(c), c.Param("id")); err != nil {
			writeContentProblem(c, err)
			return
		}
		status, err := service.Status(c.Request.Context())
		answer(c, http.StatusOK, status, err)
	})
	mountPromoRoutes(admin, foundation.promos, boundary)
}

// writeLiveProblem is false for an error that has nothing to do with a stream.
func writeLiveProblem(c *gin.Context, err error) bool {
	var on *live.AlreadyOnError
	if !errors.As(err, &on) {
		return false
	}
	writeProblem(c, problem.LiveAlreadyOn(on.On))
	return true
}

// liveAnswer is the whole answer of GET /live. A page that is open asks for it
// every 30 seconds.
type liveAnswer struct {
	Live *live.Stream `json:"live"`
}

func mountPublicLive(v1 *gin.RouterGroup, service *live.Service) {
	publicRead(v1, "/live", func(ctx context.Context, _ publicRequest) (liveAnswer, error) {
		stream, err := service.Current(ctx)
		return liveAnswer{Live: stream}, err
	})
}
