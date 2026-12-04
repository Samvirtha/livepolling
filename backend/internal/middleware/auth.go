// Package middleware holds Gin middlewares: auth, CORS, ownership and rate limiting.
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"livepolling/backend/internal/auth"
	"livepolling/backend/internal/config"
)

const (
	ctxUserID = "userID"
	ctxEmail  = "email"
)

// UserID returns the authenticated user id set by the auth middlewares.
func UserID(c *gin.Context) string { return c.GetString(ctxUserID) }

// bearerToken extracts a Bearer token from the Authorization header.
func bearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if h == "" || !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(h, "Bearer ")
}

// AuthRequired rejects requests without a valid JWT (401).
func AuthRequired(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, err := auth.ParseToken(bearerToken(c), cfg)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		c.Set(ctxUserID, claims.UserID)
		c.Set(ctxEmail, claims.Email)
		c.Next()
	}
}

// OptionalAuth attaches identity when a valid token is present but never
// rejects the request — the public poll page works for logged-out visitors.
func OptionalAuth(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if claims, err := auth.ParseToken(bearerToken(c), cfg); err == nil {
			c.Set(ctxUserID, claims.UserID)
			c.Set(ctxEmail, claims.Email)
		}
		c.Next()
	}
}
