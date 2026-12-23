package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/live"
)

// mountPromoRoutes mounts the announcements of the front page (spec 004, US6).
func mountPromoRoutes(admin *gin.RouterGroup, promos *live.Promos, boundary adminBoundary) {
	group := boundary.group(admin, "/promos", identity.CapContentManagement)
	group.GET("", func(c *gin.Context) {
		list, err := promos.List(c.Request.Context())
		answer(c, http.StatusOK, gin.H{"data": list}, err)
	})
	group.POST("", body[live.PromoInput](), func(c *gin.Context) {
		created, err := promos.Create(c.Request.Context(), contentActor(c), *bound[live.PromoInput](c))
		answer(c, http.StatusCreated, created, err)
	})
	group.PATCH("/:id", body[live.PromoInput](), withVersion(func(c *gin.Context, version int) {
		updated, err := promos.Update(c.Request.Context(), contentActor(c), c.Param("id"), version, *bound[live.PromoInput](c))
		answer(c, http.StatusOK, updated, err)
	}))
	group.DELETE("/:id", withVersion(func(c *gin.Context, version int) {
		answerEmpty(c, promos.Delete(c.Request.Context(), contentActor(c), c.Param("id"), version))
	}))
}
