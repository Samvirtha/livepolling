// Package routes wires middlewares and handlers to the URL table in one
// readable place.
package routes

import (
	"github.com/gin-gonic/gin"

	"livepoll/backend/internal/config"
	"livepoll/backend/internal/handlers"
	"livepoll/backend/internal/middleware"
	"livepoll/backend/internal/redisx"
)

func Setup(h *handlers.Handlers, cfg *config.Config, rdb *redisx.Client) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), gin.Logger())
	r.Use(middleware.CORS(cfg.CORSOrigins))

	r.GET("/api/health", h.Health)

	api := r.Group("/api")

	// --- auth ---
	authG := api.Group("/auth")
	authG.POST("/signup", h.Signup)
	authG.POST("/login", h.Login)
	authG.GET("/me", middleware.AuthRequired(cfg), h.Me)

	// --- polls ---
	polls := api.Group("/polls")
	polls.POST("", middleware.AuthRequired(cfg), h.Create)
	polls.GET("", middleware.AuthRequired(cfg), h.ListMine)
	polls.GET("/:id", h.GetPoll)                // public
	polls.GET("/:id/stream", h.Stream)          // public SSE
	polls.POST("/:id/vote", middleware.OptionalAuth(cfg), middleware.VoteRateLimit(rdb, cfg), h.Vote)

	// Owner-only management: JWT + ownership check on every route.
	owner := polls.Group("/:id", middleware.AuthRequired(cfg), middleware.OwnerOnly(h.DB))
	owner.POST("/close", h.Close)
	owner.GET("/votes.csv", h.ExportCSV)
	owner.GET("/timeline", h.Timeline)
	owner.DELETE("", h.Delete)

	return r
}
