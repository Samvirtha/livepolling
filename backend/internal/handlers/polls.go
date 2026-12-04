package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepolling/backend/internal/db"
	"livepolling/backend/internal/middleware"
	"livepolling/backend/internal/models"
	"livepolling/backend/internal/redisx"
	"livepolling/backend/internal/validation"
)

type createPollReq struct {
	Question  string     `json:"question"`
	Options   []string   `json:"options"`
	ExpiresAt *time.Time `json:"expires_at"` // optional ISO 8601
}

type resultsDTO struct {
	Counts map[string]int64 `json:"counts"`
	Total  int64            `json:"total"`
}

type pollResponse struct {
	ID        string          `json:"id"`
	Question  string          `json:"question"`
	Options   []models.Option `json:"options"`
	CreatedAt time.Time       `json:"created_at"`
	ExpiresAt *time.Time      `json:"expires_at"`
	Closed    bool            `json:"closed"`
	Results   *resultsDTO     `json:"results,omitempty"`
	Viewers   int64           `json:"viewers,omitempty"`
}

// Create makes a new poll. Auth required; every field is validated here,
// server-side, before Mongo sees anything.
func (h *Handlers) Create(c *gin.Context) {
	var req createPollReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}

	question, err := validation.ValidateQuestion(req.Question)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "question " + err.Error()})
		return
	}
	options, err := validation.CleanOptions(req.Options)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "options: " + err.Error()})
		return
	}
	if err := validation.ValidateExpiry(req.ExpiresAt, time.Now().UTC()); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "expiry: " + err.Error()})
		return
	}

	poll := &models.Poll{
		UserID:    idFromHex(middleware.UserID(c)),
		Question:  question,
		Options:   make([]models.Option, len(options)),
		ExpiresAt: req.ExpiresAt,
	}
	for i, label := range options {
		poll.Options[i] = models.Option{Index: i, Label: label}
	}
	if err := h.DB.InsertPoll(c.Request.Context(), poll); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create poll"})
		return
	}
	c.JSON(http.StatusCreated, pollToResponse(poll, nil))
}

// ListMine returns the owner's polls with vote counts from a single
// aggregation across all their polls (auth required).
func (h *Handlers) ListMine(c *gin.Context) {
	userID := idFromHex(middleware.UserID(c))
	polls, err := h.DB.PollsByOwner(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not list polls"})
		return
	}

	ids := make([]primitive.ObjectID, len(polls))
	for i, p := range polls {
		ids[i] = p.ID
	}
	counts, err := h.DB.CountsForPolls(c.Request.Context(), ids)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not compute results"})
		return
	}

	out := make([]pollResponse, 0, len(polls))
	for i := range polls {
		out = append(out, pollToResponse(&polls[i], stringKeys(counts[polls[i].ID.Hex()])))
	}
	c.JSON(http.StatusOK, gin.H{"polls": out})
}

// GetPoll returns one poll with live results. Public: the shared link must
// work for logged-out visitors.
func (h *Handlers) GetPoll(c *gin.Context) {
	poll, err := h.DB.GetPoll(c.Request.Context(), c.Param("id"))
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
	counts, err := h.RDB.GetCounts(c.Request.Context(), poll.ID.Hex(), h.DB)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not compute results"})
		return
	}
	resp := pollToResponse(poll, counts)
	resp.Viewers = h.RDB.GetViewers(c.Request.Context(), poll.ID.Hex())
	c.JSON(http.StatusOK, resp)
}

// Close closes a poll (owner only) and pushes the final results to viewers.
func (h *Handlers) Close(c *gin.Context) {
	poll := middleware.PollFrom(c)
	ctx := c.Request.Context()
	if err := h.DB.ClosePoll(ctx, poll.ID.Hex()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not close poll"})
		return
	}
	counts, _ := h.RDB.GetCounts(ctx, poll.ID.Hex(), h.DB)
	_ = h.RDB.Publish(ctx, poll.ID.Hex(), redisx.Event{
		Type:   "closed",
		Counts: counts,
		Total:  countsTotal(counts),
	})
	poll.Closed = true
	c.JSON(http.StatusOK, pollToResponse(poll, counts))
}

// Delete removes the poll and all its votes (owner only) and clears Redis.
func (h *Handlers) Delete(c *gin.Context) {
	poll := middleware.PollFrom(c)
	ctx := c.Request.Context()
	if err := h.DB.DeletePoll(ctx, poll.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not delete poll"})
		return
	}
	h.RDB.ClearPoll(ctx, poll.ID.Hex())
	_ = h.RDB.Publish(ctx, poll.ID.Hex(), redisx.Event{Type: "deleted"})
	c.Status(http.StatusNoContent)
}

// ExportCSV streams all votes as CSV (owner only). Voter ids are omitted on
// purpose: ballots stay anonymous in exports.
func (h *Handlers) ExportCSV(c *gin.Context) {
	poll := middleware.PollFrom(c)
	votes, err := h.DB.VotesForPoll(c.Request.Context(), poll.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not export votes"})
		return
	}
	labels := map[int]string{}
	for _, o := range poll.Options {
		labels[o.Index] = o.Label
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="poll-%s-votes.csv"`, poll.ID.Hex()))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{"option_index", "option_label", "voted_at"})
	for _, v := range votes {
		_ = w.Write([]string{
			fmt.Sprintf("%d", v.OptionIndex),
			labels[v.OptionIndex],
			v.CreatedAt.Format(time.RFC3339),
		})
	}
	w.Flush()
}

// Timeline returns per-minute vote buckets for the owner's chart.
func (h *Handlers) Timeline(c *gin.Context) {
	poll := middleware.PollFrom(c)
	points, err := h.DB.Timeline(c.Request.Context(), poll.ID.Hex())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not build timeline"})
		return
	}
	if points == nil {
		points = []db.TimelinePoint{}
	}
	c.JSON(http.StatusOK, gin.H{"timeline": points})
}

// --- helpers ---

// stringKeys converts int-keyed counts (from Mongo aggregation) to the
// string-keyed shape the API and Redis hashes use.
func stringKeys(counts map[int]int64) map[string]int64 {
	out := make(map[string]int64, len(counts))
	for idx, n := range counts {
		out[fmt.Sprintf("%d", idx)] = n
	}
	return out
}

func pollToResponse(p *models.Poll, counts map[string]int64) pollResponse {
	resp := pollResponse{
		ID:        p.ID.Hex(),
		Question:  p.Question,
		Options:   p.Options,
		CreatedAt: p.CreatedAt,
		ExpiresAt: p.ExpiresAt,
		Closed:    p.Closed,
	}
	if counts != nil {
		var total int64
		for _, n := range counts {
			total += n
		}
		resp.Results = &resultsDTO{Counts: counts, Total: total}
	}
	return resp
}
