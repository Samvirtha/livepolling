package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"livepolling/backend/internal/db"
	"livepolling/backend/internal/redisx"
)

const (
	heartbeatEvery   = 15 * time.Second
	viewerTTLRefresh = 90 * time.Second
)

// Stream is the Server-Sent Events endpoint: GET /api/polls/:id/stream.
//
// Design note: there is no in-process hub. Each SSE connection holds its own
// Redis subscription to the poll's channel, so Redis pub/sub IS the fan-out
// layer. That keeps the API stateless — any replica can serve any client —
// and reconnects trivially: EventSource reconnects on its own, and every
// connection immediately receives a fresh snapshot event, so no state is
// lost during the gap.
func (h *Handlers) Stream(c *gin.Context) {
	poll, err := h.DB.GetPoll(c.Request.Context(), c.Param("id"))
	if err == db.ErrInvalidID || err == db.ErrNotFound {
		c.JSON(http.StatusNotFound, gin.H{"error": "poll not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load poll"})
		return
	}

	ctx := c.Request.Context()
	pollID := poll.ID.Hex()

	w := c.Writer
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no") // tell reverse proxies not to buffer
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		return
	}

	write := func(format string, args ...interface{}) bool {
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	// Subscribe BEFORE reading state: any event published from now on is
	// queued for us, so the snapshot below can't miss an update that races
	// with it (the classic subscribe-then-read pattern).
	sub := h.RDB.Subscribe(ctx, pollID)
	defer sub.Close()
	msgs := sub.Channel()

	// Count this viewer and tell everyone else watching.
	viewers, _ := h.RDB.IncrViewers(ctx, pollID)
	h.RDB.Publish(ctx, pollID, redisx.Event{Type: "viewers", Viewers: viewers})
	defer func() {
		// Use a fresh context: the request context is already cancelled here.
		bg := context.Background()
		if v, err := h.RDB.DecrViewers(bg, pollID); err == nil {
			h.RDB.Publish(bg, pollID, redisx.Event{Type: "viewers", Viewers: v})
		}
	}()

	// First event: full current state, so reconnecting clients repaint correctly.
	counts, cerr := h.RDB.GetCounts(ctx, pollID, h.DB)
	if cerr != nil {
		counts = map[string]int64{}
	}
	snap, _ := json.Marshal(redisx.Event{
		Type:    "snapshot",
		Counts:  counts,
		Total:   countsTotal(counts),
		Viewers: viewers,
	})
	if !write("data: %s\n\n", snap) {
		return
	}

	heartbeat := time.NewTicker(heartbeatEvery)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return // client disconnected (tab closed, network lost)
		case <-heartbeat.C:
			// SSE comment line: keeps proxies from idling out the stream and
			// refreshes the viewers TTL so dead backends can't leak slots.
			h.RDB.TouchViewers(ctx, pollID)
			if !write(": ping\n\n") {
				return
			}
		case msg, ok := <-msgs:
			if !ok {
				return // redis subscription died; EventSource will reconnect
			}
			if !write("data: %s\n\n", msg.Payload) {
				return
			}
		}
	}
}
