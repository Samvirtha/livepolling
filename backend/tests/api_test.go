package tests

// Integration tests for the auth + vote flow. They require the local
// infrastructure from docker-compose (mongo + redis) and are skipped when
// it is not running, so `go test ./...` never fails on a cold machine.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"livepolling/backend/internal/config"
	"livepolling/backend/internal/db"
	"livepolling/backend/internal/handlers"
	"livepolling/backend/internal/redisx"
	"livepolling/backend/internal/routes"
)

const (
	testMongoDB  = "livepolling_test"
	testRedisURL = "redis://localhost:6379/1" // DB 1: isolated from dev data
)

type testEnv struct {
	router *gin.Engine
	db     *db.DB
	rdb    *redisx.Client
	cfg    *config.Config
}

func newTestEnv(t *testing.T, rateLimit int) *testEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mongoURI := getenv("MONGO_URI", "mongodb://localhost:27017")
	client, err := db.Connect(ctx, mongoURI)
	if err != nil {
		t.Skipf("skipping integration test: mongo not reachable (%v)", err)
	}
	database := db.New(testMongoDB, client)
	// Drop first, then create indexes: a drop removes indexes too, and
	// EnsureIndexes would fail building unique indexes over leftover dup rows.
	if err := database.Raw().Drop(ctx); err != nil {
		t.Fatalf("drop test db: %v", err)
	}
	if err := database.EnsureIndexes(ctx); err != nil {
		t.Fatalf("ensure indexes: %v", err)
	}

	rdb, err := redisx.New(getenv("REDIS_URL", testRedisURL))
	if err != nil {
		t.Skipf("skipping integration test: redis not reachable (%v)", err)
	}
	if err := rdb.Raw().FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("flush test redis: %v", err)
	}

	cfg := &config.Config{
		JWTSecret:       "test-secret",
		JWTExpire:       time.Hour,
		CORSOrigins:     []string{"http://localhost:5173"},
		RateLimitPerMin: rateLimit,
	}
	h := &handlers.Handlers{DB: database, RDB: rdb, Cfg: cfg}
	return &testEnv{router: routes.Setup(h, cfg, rdb), db: database, rdb: rdb, cfg: cfg}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func doJSON(t *testing.T, r *gin.Engine, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func signup(t *testing.T, r *gin.Engine, email string) string {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/auth/signup", "", map[string]string{
		"email":    email,
		"password": "supersecret1",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("signup %s: got %d: %s", email, w.Code, w.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode signup response: %v", err)
	}
	return out.Token
}

func createPoll(t *testing.T, r *gin.Engine, token string) string {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/polls", token, map[string]any{
		"question": "Integration test poll?",
		"options":  []string{"Alpha", "Beta", "Gamma"},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create poll: got %d: %s", w.Code, w.Body.String())
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode poll response: %v", err)
	}
	return out.ID
}

func TestCreatePoll_Unauthenticated401(t *testing.T) {
	env := newTestEnv(t, 1000)
	w := doJSON(t, env.router, http.MethodPost, "/api/polls", "", map[string]any{
		"question": "No auth?",
		"options":  []string{"A", "B"},
	})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 for unauthenticated create, got %d: %s", w.Code, w.Body.String())
	}
}

func TestVote_DuplicateVote409(t *testing.T) {
	env := newTestEnv(t, 1000)
	token := signup(t, env.router, fmt.Sprintf("dup-%d@test.io", time.Now().UnixNano()))
	pollID := createPoll(t, env.router, token)

	first := doJSON(t, env.router, http.MethodPost, "/api/polls/"+pollID+"/vote", "", map[string]any{
		"option_index": 1, "voter_id": "voter-dup-0001",
	})
	if first.Code != http.StatusCreated {
		t.Fatalf("first vote: want 201, got %d: %s", first.Code, first.Body.String())
	}
	second := doJSON(t, env.router, http.MethodPost, "/api/polls/"+pollID+"/vote", "", map[string]any{
		"option_index": 0, "voter_id": "voter-dup-0001",
	})
	if second.Code != http.StatusConflict {
		t.Fatalf("duplicate vote: want 409, got %d: %s", second.Code, second.Body.String())
	}
}

func TestVote_InvalidOption400(t *testing.T) {
	env := newTestEnv(t, 1000)
	token := signup(t, env.router, fmt.Sprintf("inv-%d@test.io", time.Now().UnixNano()))
	pollID := createPoll(t, env.router, token) // 3 options

	for _, idx := range []int{-1, 3, 99} {
		w := doJSON(t, env.router, http.MethodPost, "/api/polls/"+pollID+"/vote", "", map[string]any{
			"option_index": idx, "voter_id": "voter-inv-0001",
		})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("option %d: want 400, got %d: %s", idx, w.Code, w.Body.String())
		}
	}
}

func TestVote_ClosedPoll403(t *testing.T) {
	env := newTestEnv(t, 1000)
	token := signup(t, env.router, fmt.Sprintf("closed-%d@test.io", time.Now().UnixNano()))
	pollID := createPoll(t, env.router, token)

	w := doJSON(t, env.router, http.MethodPost, "/api/polls/"+pollID+"/close", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("close poll: want 200, got %d: %s", w.Code, w.Body.String())
	}

	vote := doJSON(t, env.router, http.MethodPost, "/api/polls/"+pollID+"/vote", "", map[string]any{
		"option_index": 0, "voter_id": "voter-closed-001",
	})
	if vote.Code != http.StatusForbidden {
		t.Fatalf("vote on closed poll: want 403, got %d: %s", vote.Code, vote.Body.String())
	}
}

func TestClosePoll_NotOwner403(t *testing.T) {
	env := newTestEnv(t, 1000)
	owner := signup(t, env.router, fmt.Sprintf("owner-%d@test.io", time.Now().UnixNano()))
	intruder := signup(t, env.router, fmt.Sprintf("intr-%d@test.io", time.Now().UnixNano()))
	pollID := createPoll(t, env.router, owner)

	w := doJSON(t, env.router, http.MethodPost, "/api/polls/"+pollID+"/close", intruder, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("non-owner close: want 403, got %d: %s", w.Code, w.Body.String())
	}
}

func TestVote_RateLimit429(t *testing.T) {
	env := newTestEnv(t, 3) // allow 3 votes per window
	token := signup(t, env.router, fmt.Sprintf("rate-%d@test.io", time.Now().UnixNano()))
	pollID := createPoll(t, env.router, token)

	var got429 bool
	for i := 0; i < 4; i++ {
		w := doJSON(t, env.router, http.MethodPost, "/api/polls/"+pollID+"/vote", "", map[string]any{
			"option_index": i % 3, "voter_id": fmt.Sprintf("voter-rate-%03d", i),
		})
		if w.Code == http.StatusTooManyRequests {
			got429 = true
			if w.Header().Get("Retry-After") == "" {
				t.Error("429 should include Retry-After header")
			}
			break
		}
	}
	if !got429 {
		t.Fatal("expected the 4th vote from the same IP to be rate limited (429)")
	}
}

func TestVote_CountsRebuildAfterRedisFlush(t *testing.T) {
	env := newTestEnv(t, 1000)
	token := signup(t, env.router, fmt.Sprintf("flush-%d@test.io", time.Now().UnixNano()))
	pollID := createPoll(t, env.router, token)

	for i := 0; i < 5; i++ {
		w := doJSON(t, env.router, http.MethodPost, "/api/polls/"+pollID+"/vote", "", map[string]any{
			"option_index": 2, "voter_id": fmt.Sprintf("voter-flush-%03d", i),
		})
		if w.Code != http.StatusCreated {
			t.Fatalf("vote %d: want 201, got %d: %s", i, w.Code, w.Body.String())
		}
	}

	// Simulate an ops accident: wipe Redis entirely.
	if err := env.rdb.Raw().FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("flushdb: %v", err)
	}

	w := doJSON(t, env.router, http.MethodGet, "/api/polls/"+pollID, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get poll after flush: want 200, got %d: %s", w.Code, w.Body.String())
	}
	var out struct {
		Results struct {
			Counts map[string]int64 `json:"counts"`
			Total  int64            `json:"total"`
		} `json:"results"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Results.Counts["2"] != 5 || out.Results.Total != 5 {
		t.Fatalf("counts should rebuild to {2:5}, got %v (total %d)", out.Results.Counts, out.Results.Total)
	}
}

func TestSignup_InvalidInputs(t *testing.T) {
	env := newTestEnv(t, 1000)
	cases := []struct {
		email, password, wantErr string
	}{
		{"not-an-email", "longenough1", "email"},
		{"ok@test.io", "short", "password"},
	}
	for i, c := range cases {
		w := doJSON(t, env.router, http.MethodPost, "/api/auth/signup", "", map[string]string{
			"email": c.email, "password": c.password,
		})
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), c.wantErr) {
			t.Errorf("case %d: want 400 mentioning %q, got %d: %s", i, c.wantErr, w.Code, w.Body.String())
		}
	}
}
