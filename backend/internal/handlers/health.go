package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Health reports dependency status so compose/monitoring can check readiness.
func (h *Handlers) Health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	mongoOK := h.DB.Raw().Client().Ping(ctx, nil) == nil
	redisOK := h.RDB.Raw().Ping(ctx).Err() == nil

	status := http.StatusOK
	if !mongoOK || !redisOK {
		status = http.StatusServiceUnavailable
	}
	c.JSON(status, gin.H{
		"status": "ok",
		"mongo":  mongoOK,
		"redis":  redisOK,
	})
}
