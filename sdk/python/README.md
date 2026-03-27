# logwatch-sdk

Python SDK for the [LogWatch](https://github.com/your-org/logwatch) self-hosted log aggregation platform.

## Install

```bash
pip install logwatch-sdk              # sync only (uses requests)
pip install "logwatch-sdk[async]"     # also installs httpx for async support
```

Or from the repo:

```bash
pip install ./sdk/python
```

## Quick start

```python
from logwatch import LogWatchClient

with LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme") as client:
    result = client.search_logs(level="ERROR", limit=50)
    for log in result.logs:
        print(log.ts, log.message)
```

## Logging handler (Flask / Django / FastAPI)

Drop-in `logging.Handler` that ships records to LogWatch in the background:

```python
import logging
from logwatch import LogWatchClient, LogWatchHandler

client = LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme")
logging.getLogger().addHandler(LogWatchHandler(client, source="my-service"))

# Now any warning+ log is automatically shipped to LogWatch
logging.warning("Something happened")
```

## Async (FastAPI)

```python
from contextlib import asynccontextmanager
from fastapi import FastAPI
from logwatch import AsyncLogWatchClient

@asynccontextmanager
async def lifespan(app: FastAPI):
    async with AsyncLogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme") as client:
        app.state.lw = client
        yield

app = FastAPI(lifespan=lifespan)

@app.get("/logs")
async def get_logs(request):
    result = await request.app.state.lw.search_logs(level="ERROR")
    return {"total": result.total}
```

## Agent ingest

Push logs/metrics/checks from your own code using agent-token auth:

```python
from logwatch import AgentClient

agent = AgentClient("http://localhost:4433", token="my-token", host_name="web-01")
agent.register()

agent.ingest_logs([
    {"ts": "2024-01-01T00:00:00Z", "level": "ERROR", "source": "app", "message": "uh oh"},
])
agent.ingest_metrics([{"name": "cpu.usage_percent", "value": 42.5}])
agent.ingest_checks([{"name": "Database", "status": "ok", "duration_ms": 3, "message": ""}])
```

## API reference

| Class | Auth | Use for |
|---|---|---|
| `LogWatchClient` | JWT (email + password) | Querying logs, metrics, alerts, hosts |
| `AsyncLogWatchClient` | JWT (email + password) | Same, async/await |
| `AgentClient` | Agent token | Ingesting logs, metrics, health checks |
| `LogWatchHandler` | uses `LogWatchClient` | stdlib `logging` integration |

See [`examples.py`](examples.py) for complete Flask, FastAPI, and Django examples.

## Development

```bash
pip install -e ".[dev]"
pytest
ruff check logwatch/
mypy logwatch/
```
