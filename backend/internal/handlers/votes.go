package handlers

import (
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"

	"livepolling/backend/internal/db"
	"livepolling/backend/internal/middleware"
	"livepolling/backend/internal/models"
	"livepolling/backend/internal/redisx"
	"livepolling/backend/internal/validation"
)

// Anonymous voters identify themselves with a random id their browser
// generates and stores in localStorage. The DB's unique index is what
// actually enforces one vote per voter id.
var voterIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

type voteReq struct {
	OptionIndex *int   `json:"option_index"`
	VoterID     string `json:"voter_id"`
}

// Vote records one ballot and pushes the new totals to every SSE subscriber.
// Public endpoint, rate limited per IP by middleware.
func (h *Handlers) Vote(c *gin.Context) {
	ctx := c.Request.Context()

	var req voteReq
	if err := c.ShouldBindJSON(&req); err != nil || req.OptionIndex == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "option_index is required"})
		return
	}

	// Resolve voter identity: authenticated users dedupe by account id,
	// anonymous visitors by their browser-generated id.
	voterID := req.VoterID
	if uid := middleware.UserID(c); uid != "" {
		voterID = "u:" + uid
	} else if !voterIDRe.MatchString(voterID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "voter_id must be 8-64 chars of [A-Za-z0-9_-]"})
		return
	}

	poll, err := h.DB.GetPoll(ctx, c.Param("id"))
	if err == db.ErrInvalidID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid poll id"})
		return
	}
	if err == db.ErrNotFound {
		c.JSON(http.StatusNotFound, gin.H{"error": "poll not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load poll"})
		return
	}

	if poll.IsClosed(timeNowUTC()) {
		c.JSON(http.StatusForbidden, gin.H{"error": "this poll is closed"})
		return
	}

	if err := validation.ValidateOptionIndex(*req.OptionIndex, len(poll.Options)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Make sure counters exist BEFORE incrementing so a flushed Redis never
	// loses history: rebuild seeds the hash from Mongo, then HINCRBY adds this vote.
	if !h.RDB.HasCounts(ctx, poll.ID.Hex()) {
		if err := h.RDB.RebuildCounts(ctx, poll.ID.Hex(), h.DB); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not prepare counters"})
			return
		}
	}

	vote := &models.Vote{
		PollID:      poll.ID,
		OptionIndex: *req.OptionIndex,
		VoterID:     voterID,
	}
	if err := h.DB.InsertVote(ctx, vote); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "you have already voted in this poll"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not record vote"})
		return
	}

	if err := h.RDB.IncrVote(ctx, poll.ID.Hex(), *req.OptionIndex); err != nil {
		// Mongo has the vote; counters will be rebuilt on next read.
		// Don't fail the request for a cache problem.
		c.JSON(http.StatusCreated, gin.H{"accepted": true, "counts_rebuilding": true})
		return
	}
	counts, _ := h.RDB.GetCounts(ctx, poll.ID.Hex(), h.DB)

	_ = h.RDB.Publish(ctx, poll.ID.Hex(), redisx.Event{
		Type:   "vote",
		Counts: counts,
		Total:  countsTotal(counts),
	})

	c.JSON(http.StatusCreated, gin.H{
		"accepted":  true,
		"voted_for": *req.OptionIndex,
		"results":   gin.H{"counts": counts, "total": countsTotal(counts)},
	})
}
