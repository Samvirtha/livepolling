package middleware

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"livepolling/backend/internal/config"
	"livepolling/backend/internal/db"
	"livepolling/backend/internal/models"
	"livepolling/backend/internal/redisx"
)

const ctxPoll = "poll"

// PollFrom returns the poll stashed by OwnerOnly.
func PollFrom(c *gin.Context) *models.Poll {
	p, _ := c.Get(ctxPoll)
	pp, _ := p.(*models.Poll)
	return pp
}

// PollStore is the slice of the DB layer the owner middleware needs.
type PollStore interface {
	GetPoll(ctx context.Context, idHex string) (*models.Poll, error)
}

// OwnerOnly protects mutation endpoints: the poll must exist (404) and the
// authenticated user must be its owner (403). The loaded poll is stashed in
// the context so handlers don't re-query it.
func OwnerOnly(store PollStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		poll, err := store.GetPoll(c.Request.Context(), c.Param("id"))
		if err != nil {
			status := http.StatusNotFound
			if !errors.Is(err, db.ErrNotFound) {
				status = http.StatusBadRequest // invalid id format
			}
			c.AbortWithStatusJSON(status, gin.H{"error": "poll not found"})
			return
		}
		if poll.UserID.Hex() != UserID(c) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "you do not own this poll"})
			return
		}
		c.Set(ctxPoll, poll)
		c.Next()
	}
}

// VoteRateLimit throttles voting per IP using a Redis fixed window.
func VoteRateLimit(rdb *redisx.Client, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, retryAfter, _ := rdb.AllowVote(c.Request.Context(), c.ClientIP(), cfg.RateLimitPerMin, time.Minute)
		if !ok {
			secs := int(retryAfter.Seconds())
			if secs < 1 {
				secs = 1
			}
			c.Header("Retry-After", strconv.Itoa(secs))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many votes from this IP, slow down"})
			return
		}
		c.Next()
	}
}
