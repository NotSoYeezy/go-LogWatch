# LogWatch — How To Use

## Overview

LogWatch is a self-hosted log aggregation and monitoring platform. It collects logs, metrics, and health-check results from your servers via a lightweight agent, stores them in ClickHouse, and displays everything in a React dashboard.

---

## 1. Quick Start

### Prerequisites

- Docker & Docker Compose
- Ports 4433 (server) and 5173 (frontend dev) available

### Start the stack

```bash
# Production (server + frontend bundled)
docker compose up -d

# Development (hot-reload frontend on :5173)
docker compose -f docker-compose.dev.yml up -d
```

Open **http://localhost:4433** (or **http://localhost:5173** in dev mode).

Default login: `admin@logwatch.local` / `changeme`

---

## 2. Registering a Host (Agent Setup)

The agent runs on every server you want to monitor.

### 2.1 Build the agent

```bash
cd agent
go build -o logwatch-agent .
```

### 2.2 Configure the agent

Create `agent.yaml` on the target server:

```yaml
server_url: http://<logwatch-host>:4433
token: my-secret-token-123          # any strong random string
name: web-server-01                 # display name in the UI
tags:
  env: production
  role: webserver

# Log files to tail
logs:
  - path: /var/log/nginx/access.log
    source: nginx
  - path: /var/log/app/app.log
    source: app

# Health checks (optional)
checks:
  - name: Nginx
    type: http
    url: http://localhost:80/healthz
    interval: 30s
    timeout: 5s
  - name: Database port
    type: tcp
    host: localhost:5432
    interval: 60s
  - name: Disk free
    type: command
    command: "df -h /"
    interval: 60s
```

### 2.3 Register the host

The agent registers itself on first run. Run it once to register, then keep it running:

```bash
./logwatch-agent -config agent.yaml
```

The host will appear on the **Hosts** page with status `ACTIVE`.

> **Token security**: The token is hashed (SHA-256) before storage. Keep it secret — anyone with the token can ingest data as that host.

---

## 3. Log Explorer

Navigate to **Logs** in the sidebar.

### Search mode

- **Search bar** — full-text search across log messages (case-insensitive)
- **Host dropdown** — filter logs to a single host
- **Level chips** — filter by severity: DEBUG, INFO, WARN, ERROR, FATAL
- **Time range buttons** — Last 15m / 1h / 6h / 24h / 7d
- **Prev / Next** — paginate through results (100 logs per page)

Click any log row to expand it and see the full message, parsed JSON fields, and tags.

### Live mode

Switch to **Live** to see logs streamed in real time via SSE.

- **Pause / Resume** — stop buffering new logs without disconnecting
- **Clear** — wipe the current buffer (max 1,000 events)

---

## 4. Hosts

Navigate to **Hosts** in the sidebar.

The list shows all registered agents with their current status:

| Status | Meaning |
|--------|---------|
| ACTIVE | Last heartbeat < 60 s ago |
| WARNING | Last heartbeat 60–300 s ago |
| DEAD | No heartbeat for > 5 min |
| NEW | Registered but never seen |
| DISABLED | Manually disabled |

Click a host name to open the **Host Detail** page, which shows:

- Live metric sparklines (CPU, Memory, Disk, Load)
- A 30-minute time-series chart for all collected metrics
- Latest health check results
- Host tags

---

## 5. Metrics Explorer

Navigate to **Metrics** in the sidebar.

Select a **host**, a **metric name**, and a **time range** to plot a time-series chart.

**Available built-in metrics** (collected automatically by the agent):

| Metric | Description |
|--------|-------------|
| `cpu.usage_percent` | Overall CPU utilisation % |
| `mem.usage_percent` | RAM usage % |
| `mem.used_bytes` | RAM used in bytes |
| `disk.usage_percent` | Root disk usage % |
| `load.1m` | 1-minute load average |
| `load.5m` | 5-minute load average |
| `net.bytes_sent` | Network bytes sent (cumulative) |
| `net.bytes_recv` | Network bytes received (cumulative) |

The summary table below the chart shows Min / Max / Avg / Latest for the selected window.

---

## 6. Alerts

Navigate to **Alerts** in the sidebar.

### 6.1 Active Alerts tab

Shows all currently **firing** alerts. Each card displays the rule name, severity badge, and how long ago it started.

### 6.2 Rules tab

Lists all alert rules. You can enable/disable or delete rules here.

### 6.3 Creating an alert rule

Click **+ New Rule** and fill in:

- **Name** — human-readable label
- **Type** — one of: `log`, `metric`, `check`, `host`
- **Severity** — `info`, `warning`, or `critical`
- **Cooldown** — minutes to wait before re-firing after resolution
- **Config (JSON)** — type-specific configuration (see below)

#### Rule type: `log`

Fires when a minimum number of matching log entries appear in a time window.

```json
{
  "level": "ERROR",
  "q": "database connection",
  "hosts": ["web-server-01"],
  "count": 10,
  "window_m": 5
}
```

| Field | Description |
|-------|-------------|
| `level` | Log level to match (empty = any) |
| `q` | Substring to search in message (empty = any) |
| `hosts` | Restrict to specific hosts (empty = all) |
| `count` | Minimum number of matches to fire |
| `window_m` | Time window in minutes |

#### Rule type: `metric`

Fires when a metric aggregate crosses a threshold.

```json
{
  "metric_name": "cpu.usage_percent",
  "operator": ">",
  "threshold": 90,
  "window_m": 5,
  "aggregation": "avg",
  "hosts": ["web-server-01"]
}
```

| Field | Description |
|-------|-------------|
| `metric_name` | Metric to evaluate |
| `operator` | `>`, `>=`, `<`, `<=` |
| `threshold` | Numeric threshold |
| `window_m` | Time window in minutes |
| `aggregation` | `avg`, `max`, or `min` |
| `hosts` | Regex pattern to filter hosts (empty = all) |

#### Rule type: `check`

Fires when a health check fails N times in the last M checks.

```json
{
  "check_name": "Nginx",
  "hosts": [],
  "fail_n": 3,
  "of_last_m": 5
}
```

| Field | Description |
|-------|-------------|
| `check_name` | Exact check name from agent config |
| `hosts` | Host IDs to restrict to (empty = all) |
| `fail_n` | Minimum failures to fire |
| `of_last_m` | Look at the last N check results |

#### Rule type: `host`

Fires when any registered host has status `DEAD`. No config needed:

```json
{}
```

---

## 7. Health Checks

Navigate to **Checks** in the sidebar to see the latest result for every check across all hosts.

Check statuses:

| Status | Meaning |
|--------|---------|
| `ok` | Check passed |
| `warn` | Check returned a warning condition |
| `fail` | Check failed |

---

## 8. Notification Channels

Navigate to **Settings → Notifications** to configure where alerts are sent.

**Supported channel types:**

| Type | Required config fields |
|------|------------------------|
| `email` | `to`, `subject` (SMTP configured via env vars) |
| `webhook` | `url` |
| `slack` | `webhook_url` |
| `discord` | `webhook_url` |
| `pagerduty` | `routing_key` |
| `telegram` | `bot_token`, `chat_id` |

After creating a channel, go to **Alerts → Rules**, open a rule's edit page, and link the channel to the rule.

**SMTP environment variables** (set in Docker Compose or your environment):

```
SMTP_HOST=smtp.example.com
SMTP_PORT=587
SMTP_USER=alerts@example.com
SMTP_PASSWORD=secret
SMTP_FROM=alerts@example.com
```

---

## 9. Degraded Mode

If ClickHouse is unavailable at startup, the server runs in **degraded mode**:

- Log search and live streaming are disabled
- Metric queries are disabled
- Health check results are disabled
- `host`-type alert rules still fire (they only use PostgreSQL)
- Host registration, heartbeats, and the Hosts list still work

The frontend will show `503 Service Unavailable` errors for log/metric features when in degraded mode.

---

## 10. Troubleshooting

### Host shows as DEAD immediately

The agent is not sending heartbeats. Check that:
1. The agent process is running
2. `server_url` in `agent.yaml` is reachable from the agent host
3. The token matches what was used during registration

### No logs / metrics appearing

1. Confirm ClickHouse is running: `docker compose ps`
2. Check the agent logs for connection errors
3. Ensure the agent is tailing files that actually exist and are being written to

### Alerts not firing

1. Check the rule config JSON is valid for the rule type
2. The alert engine evaluates every 30 seconds — wait at least one cycle
3. Verify data exists: search for matching logs / check the Metrics Explorer
4. `check`-type rules require the agent to have checks configured

### Frontend shows "log storage unavailable"

ClickHouse is down or not yet ready. Run `docker compose restart clickhouse` and wait ~10 seconds.
