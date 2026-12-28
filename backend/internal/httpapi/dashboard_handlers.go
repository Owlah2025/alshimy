package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/dashboard"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

// DashboardFoundation is what the panel says at a glance (spec 006, US9).
type DashboardFoundation struct{ service *dashboard.Service }

func NewDashboardFoundation(service *dashboard.Service) (*DashboardFoundation, error) {
	if service == nil {
		return nil, errors.New("the dashboard service is required")
	}
	return &DashboardFoundation{service: service}, nil
}

func WithDashboardFoundation(foundation *DashboardFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil || foundation.service == nil {
			return fmt.Errorf("complete dashboard foundation is required")
		}
		if options.dashboard != nil {
			return fmt.Errorf("dashboard foundation is already configured")
		}
		options.dashboard = foundation
		return nil
	}
}

// mountDashboardRoutes mounts reads that pages of the panel ask again by
// themselves. Each is in auth.AskedByItself, so that a panel that is left open
// does not keep its session alive.
func mountDashboardRoutes(admin *gin.RouterGroup, foundation *DashboardFoundation, boundary adminBoundary) {
	boundary.group(admin, "/attention", identity.CapContentManagement).GET("", func(c *gin.Context) {
		waiting, err := foundation.service.Attention(c.Request.Context())
		answer(c, http.StatusOK, waiting, err)
	})
	boundary.group(admin, "/dashboard", identity.CapContentManagement).GET("", func(c *gin.Context) {
		board, err := foundation.service.Board(c.Request.Context(), c.GetString(ctxUserIDKey))
		answer(c, http.StatusOK, board, err)
	})
}

type playRequest struct {
	ItemID string `json:"item_id"`
}

const playBodyLimit = 256

// mountPlays mounts what a page says when a lesson begins to play. It takes no
// cookie, and nothing about the listener is stored (BR-D3). A lesson that visitors
// do not see gets the same answer as any other.
func mountPlays(v1 *gin.RouterGroup, foundation *DashboardFoundation, boundary *AdmissionFoundation) {
	v1.POST(
		"/plays",
		boundary.security.requireOwnPage(),
		boundary.requireRateDecisionOf(ratelimit.PlaysPolicy(), nil),
		strictJSONMiddleware(func() any { return &playRequest{} }, playBodyLimit),
		func(c *gin.Context) {
			answerEmpty(c, foundation.service.CountPlay(c.Request.Context(), bound[playRequest](c).ItemID))
		},
	)
}
