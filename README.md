# LogWatch

> **⚠️ EXPERIMENTAL - This project is fully vibe-coded.**
> Built entirely through AI-assisted development as a fun side project for quick observability of personal backend projects.
> Not intended for production use. Expect rough edges, missing tests, and the occasional cursed architectural decision.

---

A self-hosted log aggregation and monitoring platform. Collects logs, metrics, and health-check results from your servers via a lightweight agent, stores everything in ClickHouse + PostgreSQL, and displays it in a React dashboard.

## What's inside

| Component | Stack |
|---|---|
| **Server** | Go + Fiber v2, PostgreSQL (pgx), ClickHouse, Redis |
| **Frontend** | React 18, TypeScript, Tailwind CSS, Recharts |
| **Agent** | Go, gopsutil |
| **SDK** | Python (sync + async) |
| **Demo** | Python — simulates a fake e-commerce platform |

## Features

- **Log Explorer** — full-text search, level/host/time filters, live SSE streaming
- **Metrics** — time-series charts for CPU, memory, disk, network, load
- **Hosts** — per-host status, sparklines, 30-min metric history
- **Alerts** — rule engine (log, metric, check, host rules) with cooldowns
- **Notifications** — email, Slack, Discord, webhook, PagerDuty, Telegram
- **Health checks** — HTTP, TCP, command checks with history
- **Degraded mode** — continues working (hosts + alerts) when ClickHouse is down

## Quick start

```bash
docker compose up -d
```

Open **http://localhost:4433** — login: `admin@logwatch.local` / `changeme`

The demo container starts automatically and populates the dashboard with fake e-commerce logs, metrics, and health checks within a few seconds.

## Development

```bash
# Backend + infra with hot-reload frontend
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d
# Frontend available at http://localhost:5173
```

## Python SDK

```bash
pip install requests   # or: pip install requests httpx  (for async)
```

```python
from logwatch import LogWatchClient, LogWatchHandler
import logging

# Query API
client = LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme")
errors = client.search_logs(level="ERROR", limit=50)

# Drop-in logging handler for Flask / Django / FastAPI
logging.getLogger().addHandler(LogWatchHandler(client, source="my-app"))
```

See [`sdk/python/examples.py`](sdk/python/examples.py) for Flask, FastAPI, and Django examples.

## Agent setup

```yaml
# agent.yaml
server_url: http://<logwatch-host>:4433
token: my-secret-token
name: web-server-01
tags:
  env: production

logs:
  - path: /var/log/nginx/access.log
    source: nginx

checks:
  - name: Nginx
    type: http
    url: http://localhost:80/healthz
    interval: 30s
```

```bash
cd agent && go build -o logwatch-agent . && ./logwatch-agent -config agent.yaml
```

Full usage guide: [`HOWTO.md`](HOWTO.md)
