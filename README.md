# LivePolling

Create a poll → share the link → your audience votes → everyone watching sees
results update **live, with no refresh**.

Stack: **React (Vite) + TypeScript** frontend · **Go (Gin)** backend ·
**MongoDB** source of truth · **Redis** counters + pub/sub driving Server-Sent
Events.

---

## Architecture

```
                  ┌───────────────────────────────────────────────┐
   browser        │  React SPA (Vite)                             │
   ┌──────────┐   │  /login /dashboard                            │
   │ audience │───┼─▶ /p/:id  (vote + live results)               │
   └──────────┘   │  /p/:id/present (presenter mode)              │
        │  EventSource (SSE)             ▲ fetch (REST, JWT)       │
        ▼                                │                         │
┌───────────────────────────────────────────────────────────────┐
│  Go API (Gin)                                                 │
│  handlers: auth / polls / votes / stream(SSE)                 │
│  middleware: JWT auth · CORS · owner-only · per-IP rate limit │
│  validation: all input checked server-side                    │
└──────────┬─────────────────────────────┬──────────────────────┘
           │ votes (insert)              │ HINCRBY counters
           │ polls/users (CRUD)          │ INCR/DECR viewers
           ▼                             │ PUBLISH poll:events:<id>
┌──────────────────────┐        ┌───────────────────────────────┐
│ MongoDB              │        │ Redis                         │
│ users, polls, votes  │        │ live counters (poll:votes:*)  │
│ unique (poll,voter)  │        │ viewers (poll:viewers:*)      │
│ unique email         │        │ rate-limit windows            │
│ aggregation rebuild  │◀───────│ pub/sub per-poll channels     │
└──────────────────────┘        └───────────────────────────────┘
```

**How a vote flows:** `POST /api/polls/:id/vote` → validate → insert into
`votes` (the unique `(poll_id, voter_id)` index rejects double votes with a
duplicate-key error → HTTP 409) → `HINCRBY poll:votes:<id> <idx> 1` →
`PUBLISH poll:events:<id> {"type":"vote","counts":...,"total":...}` → every
open SSE connection receives the event and repaints its bars, typically in
under 100 ms.

**How live updates work:** there is no in-process hub. Each SSE connection
holds its own Redis subscription to that poll's channel — *Redis pub/sub is
the fan-out layer*. That keeps the API stateless (any replica can serve any
client) and makes reconnects trivial: `EventSource` reconnects on its own,
and every connection immediately receives a fresh `snapshot` event, so
nothing is lost across reconnect gaps. New events race with the snapshot?
The handler **subscribes first, then reads state, then emits the snapshot**
(subscribe-then-read), so no update can slip between the two.

**Why MongoDB is the source of truth:** Redis counters are a cache. If Redis
is flushed or a counter key is missing, the backend rebuilds it from Mongo
with an aggregation (`$match poll_id → $group option_index`) and re-seeds the
hash — verified live in [Load test](#load-test). Votes are never acknowledged
from the cache: the 201 only happens after the Mongo insert commits.

## Run it locally

Prereqs: Docker, Node 20+, Go 1.24+ (or just Docker for everything).

```bash
# 1. Full stack (mongo + redis + backend + nginx-served frontend)
docker compose up --build
#    app:      http://localhost:3000
#    api:      http://localhost:8080/api/health

# 2. Or dev mode with hot reload:
docker compose up -d mongo redis backend
cd frontend
cp .env.example .env.development        # set VITE_API_URL=http://localhost:8080
npm install && npm run dev              # http://localhost:5173
```

`cp .env.example .env` at the repo root to override compose env vars
(`JWT_SECRET`, `RATE_LIMIT_VOTES_PER_MIN`, …). No real secrets are committed.

### Environment variables (backend)

| Variable | Meaning | Default (dev) |
|---|---|---|
| `PORT` | HTTP port | `8080` |
| `MONGO_URI` | Mongo connection string | `mongodb://localhost:27017` |
| `MONGO_DB` | Database name | `livepolling` |
| `REDIS_URL` | `redis://` or `rediss://` (Upstash TLS) | `redis://localhost:6379` |
| `JWT_SECRET` | HS256 signing key (**required in prod**) | dev fallback + loud warning |
| `CORS_ORIGIN` | Comma-separated allow-list | localhost dev origins |
| `RATE_LIMIT_VOTES_PER_MIN` | Votes per IP per minute | `30` |

Frontend: `VITE_API_URL` (empty = same origin / proxied).

## API

| Method | Route | Auth | Notes |
|---|---|---|---|
| POST | `/api/auth/signup` | – | validates email + password (8–72), bcrypt, 409 on dup email |
| POST | `/api/auth/login` | – | same error for unknown email / wrong pw |
| GET | `/api/auth/me` | JWT | session rehydration |
| POST | `/api/polls` | JWT | question 3–200, 2–8 unique options 1–100, expiry ≤ 30 days |
| GET | `/api/polls` | JWT | owner's polls + counts (one aggregation) |
| GET | `/api/polls/:id` | – | public poll + live results |
| POST | `/api/polls/:id/vote` | – | public; rate-limited per IP; 409 on double vote |
| GET | `/api/polls/:id/stream` | – | SSE: `snapshot`/`vote`/`viewers`/`closed`/`deleted` events + 15 s heartbeats |
| POST | `/api/polls/:id/close` | owner | 403 for anyone else |
| DELETE | `/api/polls/:id` | owner | removes poll + votes + Redis keys |
| GET | `/api/polls/:id/votes.csv` | owner | CSV export (no voter ids — ballots stay anonymous) |
| GET | `/api/polls/:id/timeline` | owner | per-minute vote buckets for the chart |
| GET | `/api/health` | – | mongo + redis status |

## Tests

```bash
cd backend
go test ./...
```

- **Unit:** all validation rules (email, password bounds, question length,
  option count/length/uniqueness, expiry window, option index range).
- **Integration** (uses the compose mongo+redis; skipped if unreachable):
  duplicate vote → **409**, invalid option → **400**, closed poll → **403**,
  unauthenticated create → **401**, non-owner close → **403**, rate limit →
  **429**, and **counters rebuild correctly after a Redis FLUSHDB**.

Frontend: `npm run build` (strict TS compile) + `npm run lint`.

## Load test

```bash
cd backend
go run ./cmd/loadtest -base http://localhost:8080 -n 500 -c 50
```

Signs up a fresh user, creates a fresh poll, fires 500 votes with distinct
voter IDs at concurrency 50 (round-robin options so expected counts are
exact), then cross-checks Redis counters *and* the Mongo aggregation.

Actual output from this repo's docker-compose stack:

```
poll 6b1056f6cdb4b5278f3ef815 created with 3 options
sent 500 votes in 543ms (921 votes/sec), 500 accepted

expected -> actual:
  option 0: 167 -> 167 ✓
  option 1: 167 -> 167 ✓
  option 2: 166 -> 166 ✓
mongo aggregation total: 500 ✓ (matches Redis)

PASS: 500/500 votes counted, Redis == Mongo, totals exact
```

Resilience check run right after (same poll):

```
--- before flush:            {'counts': {'0': 167, '1': 167, '2': 166}, 'total': 500}
$ redis-cli FLUSHALL
--- after flush:             {'counts': {'0': 167, '1': 167, '2': 166}, 'total': 500}
```

The read after the flush triggered a rebuild from Mongo and re-seeded Redis.

## Key decisions (and why)

1. **SSE over WebSockets.** Updates are one-way server→client; SSE is simpler,
   plain HTTP, auto-reconnects in the browser, and passes proxies easily.
2. **Redis pub/sub as the fan-out hub, not an in-process registry.** No
   per-instance state to keep consistent; works across replicas on Render.
3. **One vote per voter enforced by the DB.** The app inserts and interprets
   the unique-index violation as 409 — race-proof under concurrency, which
   code-level "check then insert" is not.
4. **Counters in Redis (HINCRBY), truth in Mongo.** Fast O(1) writes for live
   updates; a missing key triggers aggregation-based rebuild, so a flushed
   Redis is an inconvenience, not data loss.
5. **Subscribe-then-snapshot on SSE connect.** Eliminates the gap where an
   update published between "read state" and "start listening" is lost.
6. **All input validated server-side** in one pure `validation` package —
   the client mirrors are only for fast feedback.
7. **bcrypt (cost 10) + HS256 JWT** with the signing method pinned; login
   returns the same error for unknown email and wrong password.
8. **Fixed-window rate limiting in Redis** on voting (INCR + EXPIRE), failing
   *open* if Redis is down so voting survives a cache outage.
9. **Anonymous voters** get a random id in localStorage; logged-in users are
   deduped by account id, and their vote works from any device.
10. **Hand-rolled SVG chart, hand-rolled CORS middleware** — the deps these
    replace would outweigh what they save.

## Known limitations (honest list)

- **Anonymous de-dup is per-browser** (localStorage): clearing storage,
  incognito, or another device = can vote again. Real one-person-one-vote
  needs email verification or an identity provider.
- **Same-user multiple identities:** a logged-out vote followed by a
  logged-in vote counts twice (different voter ids).
- **Rate limiting is per-IP**: offices/NATs share one public IP, so a strict
  limit could block legitimate voters; the default (30/min) is generous, and
  the limiter fails open when Redis is unavailable.
- **Viewers count can leak** if a backend dies before its cleanup runs.
  Mitigated with TTLs that self-heal and clamping at zero, but a hard kill
  can briefly show an inflated number until the TTL expires.
- **No pagination** on "my polls"; per-poll CSV export loads votes into
  memory (fine for thousands, not millions).
- **JWTs are stateless** — no revocation/logout server-side; logout just
  drops the token client-side. Tokens expire after 24 h.
- **No poll editing** after creation (by design — voters need stable options).
- Vote distribution per option uses fixed colors; >8 options is impossible,
  so the palette always suffices.

## Deploy guide (free tiers)

You will deploy four things: **MongoDB Atlas** (db), **Upstash** (redis),
**Render** (Go API), **Vercel** (SPA).

### 1. MongoDB Atlas (free M0)

1. Create an account at [mongodb.com/cloud/atlas](https://www.mongodb.com/cloud/atlas) → **Build a Database** → **M0 Free**.
2. Create a database user (save the password).
3. Network access → allow `0.0.0.0/0` (Render egress IPs aren't fixed on free plans).
4. **Connect → Drivers** → copy the URI:
   `mongodb+srv://<user>:<pass>@cluster0.xxxxx.mongodb.net/livepolling`

### 2. Upstash Redis (free tier)

1. [upstash.com](https://upstash.com) → **Create database** → pick a region near your Render region → **TLS** on.
2. Copy the `rediss://default:<password>@<host>.upstash.io:6379` endpoint.

### 3. Render (Go backend)

1. Push this repo to GitHub.
2. Render → **New → Web Service** → connect the repo.
3. Settings:
   - **Root directory:** `backend`
   - **Runtime:** Docker (uses `backend/Dockerfile`)
   - **Instance type:** Free
4. Environment variables:
   - `MONGO_URI` = your Atlas `mongodb+srv://…` URI
   - `MONGO_DB` = `livepolling`
   - `REDIS_URL` = your Upstash `rediss://…` URL
   - `JWT_SECRET` = `openssl rand -hex 32`
   - `CORS_ORIGIN` = `https://<your-app>.vercel.app` (add your Vercel URL here!)
   - `PORT` = `8080` (Render also injects its own; the app honors both)
5. Deploy. Note the service URL, e.g. `https://livepolling-api.onrender.com`.
6. Health check path: `/api/health`.

> Free Render instances sleep after inactivity; the first request wakes them
> (~30 s). Atlas M0 + Upstash free tier do not sleep.

### 4. Vercel (frontend)

1. Vercel → **Add New → Project** → import the same repo.
2. Settings:
   - **Root directory:** `frontend`
   - Framework preset: **Vite** (build `npm run build`, output `dist`)
3. Environment variables:
   - `VITE_API_URL` = `https://livepolling-api.onrender.com` (your Render URL, **no trailing slash**)
4. Deploy → note your URL `https://<app>.vercel.app`.
5. Go back to Render and make sure `CORS_ORIGIN` contains exactly this URL.

### 5. SPA rewrites (deep links like /p/:id)

Vercel needs to serve `index.html` for client-side routes. Add
`frontend/vercel.json`:

```json
{
  "rewrites": [{ "source": "/(.*)", "destination": "/index.html" }]
}
```

(The Docker/nginx path in this repo already does this via `try_files`.)

### 6. Verify

- `curl https://livepolling-api.onrender.com/api/health` → `{"mongo":true,"redis":true,...}`
- Sign up on the Vercel app, create a poll, open the share link on your phone,
  vote, and watch the desktop results move with no refresh.

### 7. SSE on PaaS — checklist

- Render supports streaming responses; nothing to enable.
- If you add Cloudflare or another CDN in front, disable buffering/caching for
  `/api/*/stream` (the backend already sends `X-Accel-Buffering: no` and
  `Cache-Control: no-cache`, plus 15 s heartbeats to keep proxies open).

## Repository layout

```
backend/
  cmd/server/         entrypoint, graceful shutdown
  cmd/loadtest/       500-vote concurrent load test
  internal/config/    env-based configuration
  internal/models/    User, Poll, Vote
  internal/db/        mongo connect, indexes, queries, aggregations
  internal/redisx/    counters, viewers, pub/sub, rate limit, rebuild
  internal/auth/      JWT issue/parse
  internal/middleware/ auth, CORS, owner-only, rate limit
  internal/handlers/  auth, polls, votes, SSE stream, health
  internal/validation/ pure input rules (unit tested)
  internal/routes/    route table
frontend/
  src/api/            typed fetch client + shared types
  src/context/        auth session
  src/hooks/          SSE stream hook
  src/components/     results bars, share/QR card, chart, poll rows
  src/pages/          Login, Dashboard, Poll (public), Presenter
  src/styles.css      design system (dark broadcast theme)
tests (backend/tests) HTTP-level integration tests
```
