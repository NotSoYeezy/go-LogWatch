# LogWatch — Product Specification
> Self-hosted log aggregator + infrastructure monitoring SaaS  
> Spec version: 1.0 | Target: Claude Code / full-stack implementation

---

## 1. Product Overview

**LogWatch** is a self-hosted platform for log aggregation and infrastructure monitoring. The user deploys a single container (or docker-compose stack) on their own server, then connects agents from other machines. Data never leaves the customer's infrastructure.

### Business Goals
- Cheaper alternative to Datadog / Grafana Cloud / Sentry
- Zero vendor lock-in, full data ownership
- Simple onboarding: `docker run` and it works
- UI comparable to commercial solutions

### Technology Stack
| Layer | Technology |
|-------|-----------|
| Backend API | Go (Fiber or net/http) |
| Database | PostgreSQL (metadata) + ClickHouse (logs/metrics) |
| Cache / Queue | Redis |
| Frontend | React + TypeScript + Tailwind + shadcn/ui |
| Agent | Go (static binary, cross-platform) |
| Deployment | Docker Compose |
| Agent→Server communication | HTTP/2 or WebSocket |

---

## 2. System Architecture

```
┌─────────────────────────────────────────────────────┐
│                  USER INFRASTRUCTURE                │
│                                                     │
│  ┌──────────┐    ┌──────────┐    ┌──────────┐      │
│  │  Agent   │    │  Agent   │    │  Agent   │      │
│  │ (server1)│    │ (server2)│    │  (k8s)   │      │
│  └────┬─────┘    └────┬─────┘    └────┬─────┘      │
│       │               │               │             │
│       └───────────────┼───────────────┘             │
│                       │ HTTPS/WS                    │
│              ┌────────▼────────┐                    │
│              │   LogWatch      │                    │
│              │   Server        │                    │
│              │                 │                    │
│              │  ┌───────────┐  │                    │
│              │  │  API      │  │                    │
│              │  │  (Go)     │  │                    │
│              │  └─────┬─────┘  │                    │
│              │        │        │                    │
│              │  ┌─────┴──────┐ │                    │
│              │  │ClickHouse  │ │                    │
│              │  │PostgreSQL  │ │                    │
│              │  │  Redis     │ │                    │
│              │  └────────────┘ │                    │
│              │                 │                    │
│              │  ┌───────────┐  │                    │
│              │  │ Frontend  │  │                    │
│              │  │  (React)  │  │                    │
│              │  └───────────┘  │                    │
│              └─────────────────┘                    │
└─────────────────────────────────────────────────────┘
```

---

## 3. Functional Modules

### 3.1 Agent

The agent is a lightweight binary daemon installed on monitored machines.

#### 3.1.1 Log Collection
- Tail files from `/var/log/**` and custom paths (YAML config)
- Log rotation handling (inotify / polling fallback)
- Format parsing: syslog, JSON, nginx access log, apache, docker logs
- Auto-detection of format based on first lines of file
- Throughput limiting: max N lines/s (configurable throttle)
- Compression before sending (gzip)

#### 3.1.2 System Metrics Collection
- CPU (per-core + total, user/system/iowait/steal)
- RAM (used/free/cached/buffers/swap)
- Disk (I/O per device, read/write IOPS, latency, % used per partition)
- Network (bytes in/out per interface, packets, errors, drops)
- Load average (1m/5m/15m)
- Processes (top N processes by CPU/RAM, zombie count)
- CPU temperature (if available via `sensors`)

#### 3.1.3 Health Checks (outbound)
- HTTP/HTTPS endpoint check (status code, response time, SSL cert expiry)
- TCP port check
- Ping (ICMP)
- Custom command check (exit code)

#### 3.1.4 Agent Configuration
```yaml
# /etc/logwatch-agent/config.yaml
server:
  url: "https://logwatch.internal:4433"
  token: "agent-token-xyz"
  tls_verify: true
  retry_interval: 5s
  batch_size: 1000
  flush_interval: 2s

host:
  name: "web-server-01"
  tags:
    env: "production"
    region: "eu-west"

logs:
  - path: "/var/log/nginx/access.log"
    parser: "nginx_access"
    tags:
      service: "nginx"
  - path: "/var/log/app/*.log"
    parser: "json"
    multiline:
      pattern: '^\d{4}-\d{2}-\d{2}'  # new line = new timestamp
      max_lines: 100

metrics:
  interval: 10s
  collect:
    - cpu
    - memory
    - disk
    - network
    - processes

checks:
  - name: "API health"
    type: http
    url: "http://localhost:8080/health"
    interval: 30s
    timeout: 5s
    expected_status: 200
  - name: "PostgreSQL"
    type: tcp
    host: "localhost"
    port: 5432
    interval: 60s
```

#### 3.1.5 Edge Cases — Agent
| Situation | Behavior |
|-----------|----------|
| No connection to server | Buffer to local file (max 500MB), replay on reconnect |
| Server unavailable > 24h | Overwrite oldest buffered data (ring buffer) |
| Log file rotates during tail | Re-open file on inode change detection |
| Log file is deleted | Stop tail, report error to server |
| Log line > 64KB | Truncate with warning, preserve metadata |
| Very fast log (>50k lines/s) | Throttling + warning metric |
| Agent lacks permission to file | Skip file, report error to server |
| System clock changes (NTP) | Use monotonic clock for intervals, UTC for timestamps |
| Multi-line stack trace | Group by configured pattern (multiline) |
| Duplicates after agent restart | Deduplicate by offset + inode for 60s |

---

### 3.2 Server — Ingest API

#### Endpoints
```
POST /api/v1/ingest/logs       — batch of logs from agent
POST /api/v1/ingest/metrics    — batch of metrics
POST /api/v1/ingest/checks     — health check results
POST /api/v1/ingest/events     — events (deploy, restart, custom)
GET  /api/v1/agent/config      — fetch current config by agent
POST /api/v1/agent/register    — register new agent
GET  /api/v1/agent/heartbeat   — heartbeat (agent sends every 30s)
```

#### Log Payload Format
```json
{
  "host": "web-server-01",
  "batch": [
    {
      "ts": "2025-03-27T10:00:00.123Z",
      "level": "ERROR",
      "source": "/var/log/app/app.log",
      "message": "Connection refused to db:5432",
      "parsed": {
        "request_id": "abc123",
        "user_id": 42
      },
      "tags": { "service": "api", "env": "production" }
    }
  ]
}
```

#### Edge Cases — Ingest
| Situation | Behavior |
|-----------|----------|
| Unauthorized token | 401, count failed attempts |
| Token revoked | 403 |
| Payload > 10MB | 413, reject entire batch |
| Timestamp in the future (>5min) | Accept but replace ts with `now` + warning |
| Timestamp older than retention | Reject with 400 |
| Duplicate message_id in batch | Server-side deduplication |
| ClickHouse unavailable | Write to Redis fallback queue, replay on recovery |
| Burst > 100k lines/s | Rate limiting per token, 429 with Retry-After |
| Malformed JSON | 400 with error description |
| Missing `host` field | Fill from agent token |
| Null bytes in message | Sanitize before writing to ClickHouse |

---

### 3.3 Server — Query API

```
GET  /api/v1/logs/search           — search logs
GET  /api/v1/logs/stream           — SSE live log stream
GET  /api/v1/metrics/query         — query metrics (Prometheus-like)
GET  /api/v1/metrics/range         — metrics over time range
GET  /api/v1/hosts                 — list hosts
GET  /api/v1/hosts/:id/status      — host status (live/dead, latest metrics)
GET  /api/v1/checks/results        — health check result history
GET  /api/v1/events                — event timeline
```

#### Log Search Parameters
```
GET /api/v1/logs/search?
  q=ERROR connection refused    — fulltext search
  &host=web-server-01           — host filter
  &level=ERROR,WARN             — level filter
  &service=api                  — tag filter
  &from=2025-03-27T09:00:00Z    — time range start
  &to=2025-03-27T10:00:00Z      — time range end
  &limit=100                    — result count
  &offset=0                     — pagination
  &order=desc                   — sort order
  &source=/var/log/app*         — glob on source file
```

#### Edge Cases — Query
| Situation | Behavior |
|-----------|----------|
| Very wide time range (>30 days fulltext) | Warning + automatic limit to sampled results |
| Query with no filters on large dataset | Require at least 1 filter or explicit `?no_filter=true` |
| Regex search with catastrophic backtracking | 5s query timeout + error |
| Export of large range (>1M records) | Async job → polling → download CSV/NDJSON |
| Concurrent queries from one user (>10) | Queue with prioritization |
| Live stream on client reconnect | Resume from last seen_id |
| Live stream and server restarts | Client receives SSE `retry` hint, auto-reconnect |

---

### 3.4 Host and Agent Management

#### Host States
```
ACTIVE    — agent connected, heartbeat < 60s ago
WARNING   — heartbeat 60–300s ago
DEAD      — heartbeat > 300s ago
DISABLED  — manually disabled
NEW       — registered, awaiting approval (if approval mode enabled)
```

#### Edge Cases — Hosts
| Situation | Behavior |
|-----------|----------|
| Host changes IP | Identify by token, update IP |
| Two agents with same token | Second gets 409, alert in UI |
| Host rebooting (brief DEAD) | Alert after configurable delay (default 5min) |
| Hostname change | New host in system, old marked DEAD |
| Agent upgrade while running | Graceful shutdown, re-register on start |

---

### 3.5 Alerts

#### Alert Types
- **Log alert** — rule based on log pattern (regex, level, count/time)
- **Metric alert** — threshold on a metric (CPU > 90% for 5min)
- **Check alert** — health check fail (N of last M checks failed)
- **Host alert** — host transitions to DEAD state
- **Anomaly alert** — deviation from baseline (optional, advanced)

#### Alert Rule Configuration
```json
{
  "name": "High error rate",
  "type": "log",
  "query": {
    "level": ["ERROR"],
    "hosts": ["web-*"],
    "q": "connection refused"
  },
  "condition": {
    "aggregation": "count",
    "operator": ">",
    "threshold": 10,
    "window_minutes": 5
  },
  "severity": "critical",
  "cooldown_minutes": 15,
  "notifications": [
    { "type": "email", "to": ["admin@example.com"] },
    { "type": "webhook", "url": "https://hooks.slack.com/..." },
    { "type": "pagerduty", "key": "..." }
  ]
}
```

#### Notification Channels
- Email (user-configured SMTP)
- Webhook (generic HTTP POST)
- Slack (via webhook)
- Discord (via webhook)
- PagerDuty
- Telegram Bot

#### Edge Cases — Alerts
| Situation | Behavior |
|-----------|----------|
| Alert triggers during ingest downtime | Evaluate after data is restored from queue |
| Flapping (alert on/off every minute) | Cooldown + flap detection (3min stabilization) |
| Webhook unavailable | Retry with exponential backoff (5x), then dead letter queue |
| Email SMTP timeout | Async send, retry 3x, then error in UI |
| Alert rule with invalid regex | Validate on save, 400 with description |
| Many alerts at once (storm) | Group alerts by rule, digest instead of flood |
| Alert on dead host | Alert stays active, not evaluated against new data |
| Threshold changed during active alert | Immediate re-evaluation |
| Rule deleted with active alert | Auto-resolve the alert |

---

### 3.6 Dashboards

#### Features
- Create custom dashboards with widgets
- Widget types: line chart, area chart, stat (single value), table, log stream, heatmap, alert status
- Grid layout (drag & drop)
- Template variables (e.g. `$host` filtering the whole dashboard)
- Auto-refresh (5s / 30s / 1min / 5min / off)
- Time range: last 15min / 1h / 6h / 24h / 7d / 30d / custom
- Shareable link (public or token-protected)
- Export to PNG (headless browser screenshot or server-side canvas)

#### Prebuilt Dashboards
- System Overview (CPU/RAM/Disk for all hosts)
- Log Explorer (live stream + search)
- Alerts Overview
- Host Detail (metrics for a specific host)
- HTTP Checks Overview

---

### 3.7 Retention and Data Management

#### Retention Policies (configurable)
```yaml
retention:
  logs:
    default: 30d
    by_level:
      ERROR: 90d
      DEBUG: 7d
    by_tag:
      env=production: 90d
      env=staging: 14d
  metrics:
    raw: 7d           # full resolution (10s)
    5min_rollup: 30d  # downsampled to 5min avg
    1h_rollup: 1y     # downsampled to 1h avg
  checks: 90d
```

#### Edge Cases — Retention
| Situation | Behavior |
|-----------|----------|
| Disk usage > 80% | Alert + auto-shorten DEBUG retention to 1d |
| Disk usage > 95% | Critical alert + pause ingest with fallback message |
| Manual data deletion | Soft-delete + hard-delete after 24h (reversible) |
| Retention policy shortened | Async cleanup job, does not block ingest |
| ClickHouse partition full | Alert, auto-drop oldest partition if space < 5% |

---

### 3.8 Users and Authorization

#### Roles
| Role | Permissions |
|------|-------------|
| `admin` | Everything, user management, system configuration |
| `editor` | Create dashboards, alert rules, manage agents |
| `viewer` | Read-only access to logs, metrics, dashboards |
| `agent` | Ingest only (used by agents, not humans) |

#### Authentication
- Local (username + bcrypt password)
- SSO: OIDC/OAuth2 (optional, e.g. Google, GitHub)
- API tokens (per-user, optional IP whitelist and expiry)
- MFA (TOTP) — optional

#### Edge Cases — Auth
| Situation | Behavior |
|-----------|----------|
| Login brute force | Lockout after 5 failed attempts, CAPTCHA or wait |
| Expired token | 401 with `expired: true` field |
| User deleted with active session | Immediate session revocation |
| Password change | Revoke all existing sessions |
| OIDC provider unavailable | Fallback to local login (if local account exists) |

---

### 3.9 System Configuration (Admin)

```yaml
# Available via UI or /etc/logwatch/server.yaml
server:
  listen: "0.0.0.0:4433"
  base_url: "https://logwatch.example.com"
  secret_key: "..."  # JWT signing key

database:
  postgres_dsn: "postgres://user:pass@localhost/logwatch"
  clickhouse_dsn: "clickhouse://localhost:9000/logwatch"
  redis_url: "redis://localhost:6379"

storage:
  max_disk_gb: 100
  data_dir: "/var/lib/logwatch"

smtp:
  host: "smtp.example.com"
  port: 587
  user: "alerts@example.com"
  password: "..."
  from: "LogWatch <alerts@example.com>"
  tls: starttls

agent_approval:
  mode: "auto"  # auto | manual (manual requires UI approval)

limits:
  max_hosts: 0               # 0 = unlimited
  max_log_retention_days: 365
  ingest_rate_per_token: 10000  # lines/s
```

---

## 4. Database Schema

### PostgreSQL (metadata)

```sql
-- Hosts / agents
CREATE TABLE hosts (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name          TEXT NOT NULL,
  token_hash    TEXT NOT NULL UNIQUE,
  tags          JSONB DEFAULT '{}',
  status        TEXT DEFAULT 'NEW',
  last_seen     TIMESTAMPTZ,
  ip            INET,
  agent_version TEXT,
  created_at    TIMESTAMPTZ DEFAULT NOW(),
  disabled      BOOLEAN DEFAULT FALSE
);

-- Users
CREATE TABLE users (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email       TEXT NOT NULL UNIQUE,
  name        TEXT,
  password    TEXT,  -- bcrypt, NULL if SSO-only
  role        TEXT NOT NULL DEFAULT 'viewer',
  mfa_secret  TEXT,
  created_at  TIMESTAMPTZ DEFAULT NOW(),
  last_login  TIMESTAMPTZ,
  disabled    BOOLEAN DEFAULT FALSE
);

-- API Tokens
CREATE TABLE api_tokens (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      UUID REFERENCES users(id) ON DELETE CASCADE,
  name         TEXT,
  token_hash   TEXT NOT NULL UNIQUE,
  scopes       TEXT[] DEFAULT '{}',
  expires_at   TIMESTAMPTZ,
  ip_whitelist INET[],
  last_used    TIMESTAMPTZ,
  created_at   TIMESTAMPTZ DEFAULT NOW()
);

-- Alert Rules
CREATE TABLE alert_rules (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name       TEXT NOT NULL,
  type       TEXT NOT NULL,  -- log | metric | check | host
  config     JSONB NOT NULL,
  severity   TEXT NOT NULL DEFAULT 'warning',
  cooldown_s INT DEFAULT 900,
  enabled    BOOLEAN DEFAULT TRUE,
  created_by UUID REFERENCES users(id),
  created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Active Alerts
CREATE TABLE alerts (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  rule_id     UUID REFERENCES alert_rules(id),
  status      TEXT DEFAULT 'firing',  -- firing | resolved | silenced
  started_at  TIMESTAMPTZ DEFAULT NOW(),
  resolved_at TIMESTAMPTZ,
  details     JSONB
);

-- Dashboards
CREATE TABLE dashboards (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name       TEXT NOT NULL,
  slug       TEXT UNIQUE,
  config     JSONB NOT NULL,
  owner_id   UUID REFERENCES users(id),
  is_public  BOOLEAN DEFAULT FALSE,
  created_at TIMESTAMPTZ DEFAULT NOW(),
  updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Events (deploy markers, etc.)
CREATE TABLE events (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  host_id     UUID REFERENCES hosts(id),
  type        TEXT NOT NULL,
  title       TEXT NOT NULL,
  description TEXT,
  tags        JSONB DEFAULT '{}',
  ts          TIMESTAMPTZ DEFAULT NOW()
);

-- Audit Log
CREATE TABLE audit_log (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    UUID REFERENCES users(id),
  action     TEXT NOT NULL,
  resource   TEXT,
  details    JSONB,
  ip         INET,
  ts         TIMESTAMPTZ DEFAULT NOW()
);
```

### ClickHouse (logs and metrics)

```sql
-- Logs table
CREATE TABLE logs (
  ts        DateTime64(3, 'UTC'),
  host_id   UUID,
  host_name LowCardinality(String),
  level     LowCardinality(String),
  source    String,
  message   String,
  parsed    String,   -- JSON as String
  tags      Map(String, String),
  INDEX msg_idx message TYPE tokenbf_v1(32768, 3, 0) GRANULARITY 4
) ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(ts)
ORDER BY (host_id, ts)
TTL ts + INTERVAL 30 DAY;

-- Metrics table
CREATE TABLE metrics (
  ts        DateTime64(3, 'UTC'),
  host_id   UUID,
  host_name LowCardinality(String),
  name      LowCardinality(String),
  value     Float64,
  tags      Map(String, String)
) ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(ts)
ORDER BY (host_id, name, ts)
TTL ts + INTERVAL 7 DAY;

-- 5-minute rollup materialized view
CREATE MATERIALIZED VIEW metrics_5m
ENGINE = AggregatingMergeTree()
PARTITION BY toYYYYMM(ts)
ORDER BY (host_id, name, ts)
AS SELECT
  toStartOfFiveMinutes(ts) AS ts,
  host_id, host_name, name, tags,
  avgState(value)   AS avg_value,
  maxState(value)   AS max_value,
  minState(value)   AS min_value
FROM metrics
GROUP BY ts, host_id, host_name, name, tags;

-- Health check results
CREATE TABLE check_results (
  ts          DateTime64(3, 'UTC'),
  host_id     UUID,
  check_name  LowCardinality(String),
  status      LowCardinality(String),  -- ok | warn | fail
  duration_ms UInt32,
  message     String
) ENGINE = MergeTree()
PARTITION BY toYYYYMM(ts)
ORDER BY (host_id, check_name, ts)
TTL ts + INTERVAL 90 DAY;
```

---

## 5. Frontend — Views

### 5.1 Routing
```
/                        → redirect to /dashboard or /login
/login                   → login page
/dashboard               → dashboard list
/dashboard/:slug         → specific dashboard
/logs                    → Log Explorer
/metrics                 → Metrics Explorer
/hosts                   → host list
/hosts/:id               → host detail
/alerts                  → active alerts list
/alerts/rules            → alert rule management
/checks                  → health check results
/settings                → system settings (admin)
/settings/users          → user management
/settings/agents         → agent / token management
/settings/notifications  → notification channel configuration
```

### 5.2 Log Explorer
- Search bar with autocomplete (host, level, source, tags)
- Timeline histogram (log count per 1min/5min/1h)
- Log table with infinite scroll or pagination
- Click on log → expand details + parsed JSON
- Live mode (SSE stream) with pause button
- Level filters (DEBUG/INFO/WARN/ERROR/FATAL) — color-coded
- Quick filter: click on a value in a log entry adds that filter
- Copy log as JSON / raw text
- Time range: presets + custom datetime picker

### 5.3 Host Detail
- Host status (color indicator, time since last heartbeat)
- Real-time metrics: CPU, RAM, Disk, Network (sparkline charts)
- Top-10 process table
- Health check list with status
- Log timeline for this host
- Agent info (version, uptime, config)

### 5.4 Edge Cases — Frontend
| Situation | Behavior |
|-----------|----------|
| Server unavailable | Toast error, graceful degradation (stale data from cache) |
| Live SSE stream disconnected | Auto-reconnect with exponential backoff, indicator in UI |
| Very long log line | Truncate with "expand" button |
| Many hosts (>1000) | Virtualized list, lazy loading |
| Dashboard with many widgets (>20) | Lazy load widgets outside viewport |
| User rapidly changes time range | 300ms debounce + cancel previous request |
| No data in selected time range | Empty state with suggestion to widen the range |
| Widget config error | Widget shows error state, does not crash dashboard |

---

## 6. API — Full Specification

### Authentication
All endpoints (except `/api/v1/ingest/*` and `/api/v1/auth/*`) require:
```
Authorization: Bearer <jwt_or_api_token>
```

### Common Error Response Format
```json
{
  "error": {
    "code": "RATE_LIMITED",
    "message": "Too many requests",
    "details": { "retry_after": 30 }
  }
}
```

### Rate Limiting
| Endpoint | Limit |
|----------|-------|
| POST /ingest/* | 10k lines/s per token |
| GET /logs/search | 60 req/min per user |
| GET /logs/stream | 10 concurrent streams per user |
| POST /auth/login | 10 req/min per IP |
| GET /metrics/* | 120 req/min per user |

---

## 7. Deployment

### docker-compose.yml (minimal)
```yaml
version: '3.8'
services:
  logwatch:
    image: logwatch/server:latest
    ports:
      - "4433:4433"
    environment:
      - POSTGRES_DSN=postgres://logwatch:secret@postgres/logwatch
      - CLICKHOUSE_DSN=clickhouse://clickhouse:9000/logwatch
      - REDIS_URL=redis://redis:6379
      - SECRET_KEY=change-me-in-production
      - BASE_URL=https://logwatch.example.com
    volumes:
      - logwatch-data:/var/lib/logwatch
    depends_on:
      - postgres
      - clickhouse
      - redis

  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_DB: logwatch
      POSTGRES_USER: logwatch
      POSTGRES_PASSWORD: secret
    volumes:
      - postgres-data:/var/lib/postgresql/data

  clickhouse:
    image: clickhouse/clickhouse-server:24
    volumes:
      - clickhouse-data:/var/lib/clickhouse

  redis:
    image: redis:7-alpine
    volumes:
      - redis-data:/data

volumes:
  logwatch-data:
  postgres-data:
  clickhouse-data:
  redis-data:
```

### Agent Installation
```bash
# Linux x86_64
curl -sSL https://logwatch.example.com/install-agent.sh | bash -s -- \
  --server https://logwatch.example.com \
  --token YOUR_AGENT_TOKEN

# Or manually
wget https://logwatch.example.com/agent/linux-amd64/logwatch-agent
chmod +x logwatch-agent
./logwatch-agent --config /etc/logwatch-agent/config.yaml
```

### Edge Cases — Deployment
| Situation | Behavior |
|-----------|----------|
| First DB migration on start | Automatic `db migrate up` with advisory lock |
| Migration fails | Rollback, server does not start, error logged |
| Server upgrade (new version) | Backward-compatible DB migrations, rolling restart possible |
| ClickHouse unavailable on start | Start in degraded mode (PostgreSQL only), alerts + logs disabled |
| Disk full | Graceful shutdown with message, no data corruption |

---

## 8. Security

### Protections
- TLS required for agent→server communication (self-signed cert acceptable in LAN)
- Agent tokens: SHA-256 hash in DB, never stored plain text
- Passwords: bcrypt cost 12
- JWT: short TTL (15min access + 7d refresh)
- SQL injection: prepared statements everywhere
- ClickHouse queries: parameterized, never string concatenation
- CORS: only configured BASE_URL origin
- CSP headers on UI
- Security headers: HSTS, X-Frame-Options, X-Content-Type-Options
- Audit log: every admin action recorded in `audit_log` table
- Agent token rotation: generate new token without downtime

### Data Isolation
- Multi-tenancy: data isolated by `org_id` per organization (if multi-tenant)
- Agent can only ingest, cannot read other agents' data
- Viewer cannot modify alert rule configuration

---

## 9. Self-Monitoring

> LogWatch monitors itself

Built-in metrics exported at `/metrics` (Prometheus format):
```
logwatch_ingest_lines_total
logwatch_ingest_errors_total
logwatch_query_duration_seconds
logwatch_active_hosts
logwatch_active_alerts
logwatch_disk_usage_bytes
logwatch_clickhouse_write_latency_seconds
logwatch_redis_queue_depth
```

---

## 10. Implementation Phases (MVP → Full)

### Phase 1 — MVP (standalone, working)
- [ ] Go server: ingest API + query API (logs only)
- [ ] ClickHouse schema + basic write/read
- [ ] Agent: file tailing, sending to server
- [ ] React UI: Log Explorer (search, live stream)
- [ ] Docker Compose stack
- [ ] Basic authentication (JWT)

### Phase 2 — Metrics and Alerts
- [ ] Agent: system metrics collection
- [ ] Metrics API + rollup Materialized View in ClickHouse
- [ ] Alert engine (cron-based rule evaluation)
- [ ] Notifications: email + webhook
- [ ] UI: Metrics Explorer, Host Detail, Alerts

### Phase 3 — Dashboards and Polishing
- [ ] Dashboard engine (JSONB config → React widgets)
- [ ] Health checks in agent
- [ ] Prebuilt dashboards
- [ ] Retention management UI
- [ ] Agent auto-update mechanism

### Phase 4 — Enterprise
- [ ] SSO (OIDC/OAuth2)
- [ ] Multi-tenancy / Organizations
- [ ] Anomaly detection (statistical baseline)
- [ ] API rate limiting per plan
- [ ] Billing hooks (if SaaS hosted)

---

## 11. Project Structure (suggested)

```
logwatch/
├── server/                  # Go backend
│   ├── cmd/
│   │   └── server/main.go
│   ├── internal/
│   │   ├── api/             # HTTP handlers
│   │   │   ├── ingest.go
│   │   │   ├── logs.go
│   │   │   ├── metrics.go
│   │   │   ├── hosts.go
│   │   │   └── alerts.go
│   │   ├── auth/            # JWT, tokens
│   │   ├── db/              # PostgreSQL queries
│   │   ├── ch/              # ClickHouse queries
│   │   ├── alerting/        # Alert engine
│   │   ├── notify/          # Notification channels
│   │   └── models/          # Shared structs
│   ├── migrations/          # SQL migrations
│   └── go.mod
│
├── agent/                   # Go agent
│   ├── cmd/
│   │   └── agent/main.go
│   ├── internal/
│   │   ├── tail/            # Log file tailing
│   │   ├── metrics/         # System metrics collectors
│   │   ├── checks/          # Health checks
│   │   ├── buffer/          # Local buffer when offline
│   │   └── client/          # HTTP client to server
│   └── go.mod
│
├── frontend/                # React app
│   ├── src/
│   │   ├── pages/
│   │   ├── components/
│   │   │   ├── logs/
│   │   │   ├── metrics/
│   │   │   ├── alerts/
│   │   │   └── dashboard/
│   │   ├── api/             # API client (fetch/axios)
│   │   ├── stores/          # Zustand / Jotai
│   │   └── hooks/
│   ├── package.json
│   └── vite.config.ts
│
├── docker-compose.yml
├── docker-compose.dev.yml
└── README.md
```

---

## 12. Design Decisions and Rationale

| Decision | Rationale |
|----------|-----------|
| ClickHouse instead of PostgreSQL for logs | 10–100x faster queries on large log datasets, excellent compression |
| Redis as fallback queue | Simple, battle-tested queue; RDB/AOF persistence |
| Go for agent | Static binary, minimal dependencies, low memory, cross-compile |
| SSE instead of WebSocket for live logs | Simpler, HTTP/2 friendly, sufficient for read-only stream |
| JSONB in PostgreSQL for config | Flexibility without migrations when alert/dashboard schemas change |
| Materialized Views in ClickHouse | Automatic downsampling without an external scheduler |
| bcrypt instead of argon2 | Better compatibility, sufficient for this scale |
| Monorepo structure | Shared types between server and tooling, easier CI setup |
