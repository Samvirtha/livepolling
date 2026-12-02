// Package redisx owns everything Redis: live per-poll counters, the
// pub/sub channel that drives SSE updates, the viewers counter, and
// per-IP rate limiting. Redis is a cache/counter layer, never the source
// of truth — every counter here can be rebuilt from MongoDB.
package redisx

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// CountSource is the only thing redisx needs from MongoDB: per-option vote
// counts for one poll. Defined as an interface so redisx stays decoupled
// from the Mongo driver (and so tests can stub it).
type CountSource interface {
	CountsByPoll(ctx context.Context, pollID string) (map[int]int64, error)
}

type Client struct {
	rdb *redis.Client
}

func New(url string) (*Client, error) {
	// ParseURL supports redis:// and rediss:// (TLS, e.g. Upstash) including
	// credentials and a database suffix like redis://host:6379/1.
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("redis: bad REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis: %w", err)
	}
	return &Client{rdb: rdb}, nil
}

func (c *Client) Close() error { return c.rdb.Close() }

func (c *Client) Raw() *redis.Client { return c.rdb }

func votesKey(pollID string) string   { return "poll:votes:" + pollID }
func viewersKey(pollID string) string { return "poll:viewers:" + pollID }

// Channel returns the pub/sub channel name for a poll. One channel per poll
// keeps fan-out scoped: clients of poll A never receive poll B traffic.
func Channel(pollID string) string { return "poll:events:" + pollID }

// Event is the JSON payload published to a poll channel and forwarded
// verbatim to every SSE client.
type Event struct {
	Type    string           `json:"type"` // snapshot | vote | viewers | closed | deleted
	Counts  map[string]int64 `json:"counts,omitempty"`
	Total   int64            `json:"total,omitempty"`
	Viewers int64            `json:"viewers,omitempty"`
}

// --- vote counters ---

// HasCounts reports whether a cached counter hash exists for the poll.
func (c *Client) HasCounts(ctx context.Context, pollID string) bool {
	n, err := c.rdb.Exists(ctx, votesKey(pollID)).Result()
	return err == nil && n > 0
}

// IncrVote atomically bumps a live counter (HINCRBY).
func (c *Client) IncrVote(ctx context.Context, pollID string, optionIndex int) error {
	return c.rdb.HIncrBy(ctx, votesKey(pollID), strconv.Itoa(optionIndex), 1).Err()
}

// RebuildCounts seeds the Redis hash from MongoDB via aggregation. Called
// whenever the hash is missing (first read after deploy, or after a FLUSHALL),
// so the numbers shown always converge back to Mongo's truth.
func (c *Client) RebuildCounts(ctx context.Context, pollID string, src CountSource) error {
	counts, err := src.CountsByPoll(ctx, pollID)
	if err != nil {
		return err
	}
	fields := make(map[string]interface{}, len(counts))
	for idx, n := range counts {
		fields[strconv.Itoa(idx)] = n
	}
	if len(fields) == 0 {
		// No votes yet: cache an explicit zero so we don't re-aggregate on
		// every read. HINCRBY will grow it normally afterwards.
		fields["0"] = int64(0)
	}
	return c.rdb.HSet(ctx, votesKey(pollID), fields).Err()
}

// GetCounts returns the cached counters, falling back to a Mongo rebuild.
func (c *Client) GetCounts(ctx context.Context, pollID string, src CountSource) (map[string]int64, error) {
	if !c.HasCounts(ctx, pollID) {
		if err := c.RebuildCounts(ctx, pollID, src); err != nil {
			return nil, err
		}
	}
	m, err := c.rdb.HGetAll(ctx, votesKey(pollID)).Result()
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(m))
	for k, v := range m {
		n, _ := strconv.ParseInt(v, 10, 64)
		out[k] = n
	}
	return out, nil
}

// --- pub/sub ---

func (c *Client) Publish(ctx context.Context, pollID string, ev Event) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return c.rdb.Publish(ctx, Channel(pollID), b).Err()
}

// Subscribe returns the pub/sub message channel for one poll.
func (c *Client) Subscribe(ctx context.Context, pollID string) *redis.PubSub {
	return c.rdb.Subscribe(ctx, Channel(pollID))
}

// --- viewers ---

// IncrViewers bumps the live "watching now" count and refreshes its TTL so
// the counter self-heals if a backend dies without running its deferred DECR.
func (c *Client) IncrViewers(ctx context.Context, pollID string) (int64, error) {
	v, err := c.rdb.Incr(ctx, viewersKey(pollID)).Result()
	if err != nil {
		return 0, err
	}
	c.rdb.Expire(ctx, viewersKey(pollID), 90*time.Second)
	return v, nil
}

// DecrViewers releases a viewer slot; the counter is clamped at zero.
func (c *Client) DecrViewers(ctx context.Context, pollID string) (int64, error) {
	v, err := c.rdb.Decr(ctx, viewersKey(pollID)).Result()
	if err != nil {
		return 0, err
	}
	if v <= 0 {
		c.rdb.Del(ctx, viewersKey(pollID))
		return 0, nil
	}
	return v, nil
}

func (c *Client) GetViewers(ctx context.Context, pollID string) int64 {
	v, err := c.rdb.Get(ctx, viewersKey(pollID)).Int64()
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// TouchViewers refreshes the TTL while a stream is still connected (called
// from the SSE heartbeat).
func (c *Client) TouchViewers(ctx context.Context, pollID string) {
	c.rdb.Expire(ctx, viewersKey(pollID), 90*time.Second)
}

// --- rate limiting ---

// AllowVote implements a fixed-window per-IP limiter: INCR then EXPIRE on the
// first hit of the window. Cheap, atomic, and good enough for vote spam.
// If Redis itself is down it fails open so voting keeps working.
func (c *Client) AllowVote(ctx context.Context, ip string, limit int, window time.Duration) (bool, time.Duration, error) {
	key := "ratelimit:vote:" + ip
	n, err := c.rdb.Incr(ctx, key).Result()
	if err != nil {
		return true, 0, err
	}
	if n == 1 {
		c.rdb.Expire(ctx, key, window)
	}
	if n > int64(limit) {
		ttl, _ := c.rdb.TTL(ctx, key).Result()
		return false, ttl, nil
	}
	return true, 0, nil
}

// ClearPoll deletes all Redis state for a poll (used on poll deletion).
func (c *Client) ClearPoll(ctx context.Context, pollID string) {
	c.rdb.Del(ctx, votesKey(pollID), viewersKey(pollID))
}
