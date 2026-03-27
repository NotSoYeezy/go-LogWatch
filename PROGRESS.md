# LogWatch — Implementation Progress

> Reference: `logwatch-spec.md` for full specification
> Last updated: 2026-03-27
> Current state: **Phase 1 complete**

---

## What Is Implemented (Phase 1)

### Go Server (`server/`)

**Authentication**
- JWT issue/verify — 15 min access token + 7 day refresh token (`internal/auth/jwt.go`)
- bcrypt password hashing (cost 12) (`internal/db/users.go`)
- Agent token auth — SHA-256 hashed tokens stored in `hosts.token_hash` (`internal/auth/middleware.go`)
- SSE token fallback via `?token=` query param (EventSource can't set headers)
- Per-route middleware (not group-level) — avoids prefix collision between agent and JWT routes

**Ingest API** (`internal/api/ingest.go`)
- `POST /api/v1/agent/register` — public, stores SHA-256(token) in hosts table
- `GET  /api/v1/agent/heartbeat` — updates `last_seen`, sets status `ACTIVE`
- `POST /api/v1/ingest/logs` — validates ≤10k entries, sanitizes null bytes, fixes future timestamps (>5min → now), batch-inserts to ClickHouse; on CH failure pushes to Redis `ingest:fallback` queue

**Query API** (`internal/api/logs.go`)
- `GET /api/v1/logs/search` — filters: `q`, `host`, `level`, `source`, `from`, `to`, `limit`, `offset`, `order`; uses `positionCaseInsensitive` for full-text
- `GET /api/v1/logs/stream` — SSE, polls ClickHouse every 2s using timestamp cursor, flushes per-batch
- `GET /api/v1/hosts` — list all hosts with computed status

**Auth API** (`internal/api/auth.go`)
- `POST /api/v1/auth/login` — email + bcrypt, returns JWT pair
- `POST /api/v1/auth/refresh` — validates refresh token, issues new access token

**PostgreSQL** (`internal/db/`)
- Auto-migration at startup with advisory lock to prevent concurrent runs (`db/postgres.go`)
- Multi-statement SQL split per statement (pgx v5 extended protocol limitation)
- Seed admin user `admin@logwatch.local` / `changeme` on first boot
- Tables: `hosts`, `users`, `api_tokens`, `events`, `audit_log`, `schema_migrations`
- Background worker: updates host status (`ACTIVE` / `WARNING` / `DEAD`) every 30s

**ClickHouse** (`internal/ch/`)
- Bootstrap connect to `default` DB → `CREATE DATABASE IF NOT EXISTS` → reconnect to target DB
- Schema: `logs` table with `tokenbf_v1` full-text index, partitioned by day, `TTL toDateTime(ts) + INTERVAL 30 DAY`
- Also creates: `metrics`, `check_results` tables (unused in Phase 1, ready for Phase 2)
- Parameterized queries throughout — no string concatenation

**Redis**
- Fallback queue `ingest:fallback` — written to on ClickHouse failure
- Background replayer goroutine (simplified in Phase 1 — replays but doesn't re-resolve host_id)

**Infrastructure**
- Graceful shutdown on SIGINT/SIGTERM (10s timeout)
- Security headers: `X-Content-Type-Options`, `X-Frame-Options`, `X-XSS-Protection`, `Referrer-Policy`
- CORS configured from `BASE_URL` env var
- Body limit: 10MB

---

### Go Agent (`agent/`)

- YAML config parsing with defaults (`internal/config/config.go`)
- File tailing using `nxadm/tail` with inotify + re-open on rotation (`internal/tail/tailer.go`)
- Glob expansion for log paths (e.g. `/var/log/app/*.log`)
- Basic log level auto-detection from message text
- Gzip-compressed batch sends to `/api/v1/ingest/logs`
- Heartbeat goroutine every 30s
- Registration retry loop on startup until server is reachable
- Local 500MB ring buffer with oldest-half eviction (`internal/buffer/buffer.go`) — written but **not yet wired** into the main send loop (buffer.go exists, agent doesn't call it on failure yet)

---

### React Frontend (`frontend/`)

- Login page → JWT stored in Zustand (persisted to localStorage)
- Auto-refresh on 401 with retry, logout on refresh failure (`api/client.ts`)
- **Log Explorer** (`pages/LogExplorer.tsx`):
  - Search mode — paginated, 300ms debounced, AbortController cancellation
  - Live mode — SSE stream via `useLogStream`, 1000-entry ring cap, exponential backoff reconnect
  - Pause/Resume/Clear controls for live stream
- **LogFilters** — text search, level chips (ALL/DEBUG/INFO/WARN/ERROR/FATAL), host dropdown, time range presets (15m/1h/6h/24h/7d)
- **LogTable** — react-window virtualized list, colored level badges, click-to-expand rows
- **LogRow** — full message, pretty-printed parsed JSON, tag chips, copy-as-JSON
- Nginx serves SPA + proxies `/api/` to Go server (`nginx.conf`)

---

### Python Demo App (`demo/`)

- Registers 3 simulated hosts: `demo-web-01`, `demo-web-02`, `demo-worker-01`
- Generates ~9 logs/s across 6 scenario types: HTTP requests, DB queries, auth events, payments, background jobs, system events
- Realistic level distribution (~88% INFO, ~8% WARN, ~3% ERROR, ~0.1% FATAL)
- Random incident bursts (payment circuit breaker → FATAL)
- Heartbeat every 30s per host
- Flags: `--server`, `--rate`

---

### Docker Compose

- `docker-compose.yml` — production stack: `logwatch`, `frontend` (nginx), `postgres:16`, `clickhouse:24`, `redis:7`, `demo`
- `docker-compose.dev.yml` — dev overrides with hot-reload
- Health checks on all infrastructure services
- `.dockerignore` for frontend (excludes `node_modules`) and server

---

## Known Gaps / Tech Debt in Phase 1

| Area | Issue |
|---|---|
| Agent buffer | `buffer.go` implemented but not called on send failure — agent drops logs when server is unreachable |
| Agent multiline | Multiline config parsed but not applied during tailing |
| Agent format parsing | All logs sent as raw text; nginx/syslog/JSON parsers not implemented |
| Redis replayer | Fallback replayer pops from queue but can't re-resolve `host_id` (not stored in queue payload) |
| Rate limiting | Spec calls for 10k lines/s per token + 60 req/min for search — not implemented |
| Login brute force | No lockout after 5 failed attempts |
| Token expiry field | `api_tokens` table exists but tokens aren't checked during agent auth (agents use raw token hash, not api_tokens table) |
| Audit log | Table exists, nothing writes to it |
| SSE disconnect detection | Stream goroutine has no reliable client-disconnect signal in fasthttp; relies on flush error |
| Search full-text | Uses `positionCaseInsensitive` (substring), not the `tokenbf_v1` index (which requires `hasToken`) |

---

## Phase 2 — Metrics and Alerts

> Spec section: §3.2 (metrics ingest), §3.5 (alerts), §3.3 (metrics query API)

### Backend
- [ ] `POST /api/v1/ingest/metrics` — ingest `metrics` table (already created in ClickHouse)
- [ ] `POST /api/v1/ingest/checks` — ingest `check_results` table
- [ ] `GET  /api/v1/metrics/query` — instant metric query (latest value per host/name)
- [ ] `GET  /api/v1/metrics/range` — time-series query with rollup selection (raw / 5m / 1h)
- [ ] ClickHouse 5-minute rollup materialized view (`metrics_5m`) — already in spec SQL
- [ ] Alert engine — cron-based goroutine evaluating `alert_rules` rows
  - Log alert: count matching logs in window
  - Metric alert: threshold on aggregated metric
  - Host alert: transition to DEAD state
- [ ] Alert state machine: `firing` → `resolved`, cooldown, flap detection
- [ ] Notification dispatch: email (SMTP), webhook (HTTP POST)
- [ ] `POST /api/v1/alerts/rules` CRUD
- [ ] `GET  /api/v1/alerts` — active alert list

### Agent
- [ ] System metrics collection: CPU, RAM, disk, network, load average (`gopsutil` recommended)
- [ ] Process list: top-N by CPU/RAM, zombie count
- [ ] Health checks: HTTP, TCP, ping, custom command
- [ ] Wire `buffer.go` into send failure path

### Frontend
- [ ] Metrics Explorer page (`/metrics`) — time series charts (recharts or uplot)
- [ ] Host Detail page (`/hosts/:id`) — sparkline charts, process table, check list
- [ ] Alerts page (`/alerts`) — firing alerts list + rule management (`/alerts/rules`)
- [ ] Health Checks page (`/checks`)
- [ ] Notification channel config (`/settings/notifications`)

---

## Phase 3 — Dashboards and Polishing

> Spec section: §3.6 (dashboards), §3.7 (retention)

- [ ] Dashboard engine: JSONB config stored in `dashboards` table → rendered as React grid
- [ ] Widget types: line chart, area chart, stat, table, log stream, alert status
- [ ] Drag-and-drop grid layout (react-grid-layout)
- [ ] Template variables (`$host` filters whole dashboard)
- [ ] Auto-refresh (5s / 30s / 1min / 5min)
- [ ] Shareable links (public or token-protected)
- [ ] Prebuilt dashboards: System Overview, Log Explorer, Alerts Overview, Host Detail, HTTP Checks
- [ ] Retention management UI (`/settings` → retention section)
- [ ] Disk usage monitoring + auto-shrink DEBUG retention at 80% full
- [ ] Agent auto-update mechanism
- [ ] Log histogram (count per time bucket) above log table in explorer

---

## Phase 4 — Enterprise

> Spec section: §3.8 (auth), §8 (security), §12 (design decisions)

- [ ] SSO: OIDC/OAuth2 (Google, GitHub) — spec §3.8
- [ ] MFA: TOTP — spec §3.8
- [ ] Multi-tenancy: `org_id` column on all data tables
- [ ] API rate limiting per plan (token bucket, Redis-backed)
- [ ] Anomaly detection: statistical baseline deviation
- [ ] Export: async job → CSV/NDJSON download for large ranges (>1M rows)
- [ ] Self-monitoring: Prometheus `/metrics` endpoint with `logwatch_*` gauges/counters
- [ ] HSTS header (requires HTTPS termination to be in place first)
- [ ] Login brute force lockout (5 attempts → lockout + CAPTCHA/wait)
- [ ] Agent token rotation without downtime

---

## File Map (key files for future agents)

```
server/
  cmd/server/main.go              — entrypoint, wiring, migration SQL constants
  internal/api/router.go          — all routes + per-route middleware
  internal/api/auth.go            — login, refresh
  internal/api/ingest.go          — agent register, heartbeat, log ingest
  internal/api/logs.go            — log search, SSE stream, host list
  internal/auth/jwt.go            — JWT issue/verify
  internal/auth/middleware.go     — RequireJWT, RequireAgentToken
  internal/db/postgres.go         — migration runner (splits on ;)
  internal/db/hosts.go            — host register/heartbeat/list/status-update
  internal/db/users.go            — user lookup
  internal/ch/clickhouse.go       — connect (bootstrap → create DB → reconnect)
  internal/ch/ingest.go           — batch INSERT to ClickHouse
  internal/ch/query.go            — search + stream queries
  internal/models/types.go        — all shared structs

agent/
  cmd/agent/main.go               — entrypoint, register loop, goroutines
  internal/tail/tailer.go         — file tailing + glob
  internal/client/client.go       — HTTP client (register, heartbeat, sendBatch)
  internal/buffer/buffer.go       — ring buffer (implemented, not yet wired)

frontend/
  src/App.tsx                     — routing + ProtectedRoute
  src/pages/LogExplorer.tsx       — main log view (search + live modes)
  src/pages/Login.tsx             — login form
  src/components/logs/LogTable.tsx
  src/components/logs/LogFilters.tsx
  src/hooks/useLogs.ts            — react-query with debounce
  src/hooks/useLogStream.ts       — SSE with backoff reconnect
  src/api/client.ts               — fetch wrapper with JWT injection + refresh
  src/stores/auth.ts              — Zustand auth store

demo/
  main.py                         — Python log generator (no external deps)
```
