"""
LogWatch SDK — usage examples for Flask, FastAPI, and Django.
Run individual sections to try them out (requires a running LogWatch instance).
"""

# ── 0. Install ─────────────────────────────────────────────────────────────────
#   pip install logwatch-sdk          (sync, uses requests)
#   pip install logwatch-sdk[async]   (also installs httpx for async)

LOGWATCH_URL = "http://localhost:4433"
EMAIL = "admin@logwatch.local"
PASSWORD = "changeme"


# ── 1. Basic sync usage ────────────────────────────────────────────────────────

def basic_example():
    from logwatch import LogWatchClient

    with LogWatchClient(LOGWATCH_URL, EMAIL, PASSWORD) as client:

        # List hosts
        hosts = client.list_hosts()
        print("Hosts:", [h.name for h in hosts])

        # Search recent ERROR logs
        result = client.search_logs(level="ERROR", limit=20)
        print(f"Found {result.total} errors, showing {len(result.logs)}")
        for log in result.logs:
            print(f"  [{log.ts}] {log.host_name}: {log.message[:80]}")

        # Iterate ALL logs matching a query (auto-paginates)
        from datetime import datetime, timedelta, timezone
        yesterday = datetime.now(timezone.utc) - timedelta(days=1)
        for log in client.iter_logs(level="ERROR", from_=yesterday):
            print(log.message)

        # CPU metrics for the last hour
        from datetime import timedelta
        series = client.range_metrics(
            names="cpu.usage_percent",
            from_=datetime.now(timezone.utc) - timedelta(hours=1),
        )
        for s in series:
            vals = [p.value for p in s.points]
            if vals:
                print(f"{s.host_name} cpu avg: {sum(vals)/len(vals):.1f}%")

        # Create an alert rule
        rule = client.create_alert_rule(
            name="High error rate",
            type="log",
            config={"level": "ERROR", "count": 10, "window_m": 5},
            severity="critical",
            cooldown_s=600,
        )
        print("Created rule:", rule.id)

        # Check currently firing alerts
        alerts = client.list_alerts(status="firing")
        print("Firing alerts:", len(alerts))


# ── 2. Flask integration ───────────────────────────────────────────────────────

def flask_example():
    """
    Add LogWatch as a standard Python logging handler in Flask.
    All WARNING+ records are shipped to LogWatch automatically.
    """
    import logging
    from flask import Flask
    from logwatch import LogWatchClient, LogWatchHandler

    app = Flask(__name__)

    lw = LogWatchClient(LOGWATCH_URL, EMAIL, PASSWORD)
    handler = LogWatchHandler(
        lw,
        source="flask-app",
        level=logging.WARNING,
        extra_tags={"env": "production"},
    )
    app.logger.addHandler(handler)

    @app.route("/")
    def index():
        app.logger.warning("Someone visited /")
        return "Hello"

    # Direct API access via the client attached to the app
    app.extensions["logwatch"] = lw

    @app.route("/admin/logs")
    def admin_logs():
        result = lw.search_logs(level="ERROR", limit=50)
        return {"total": result.total, "logs": [l.message for l in result.logs]}


# ── 3. FastAPI integration (async) ─────────────────────────────────────────────

def fastapi_example():
    """
    Uses AsyncLogWatchClient with FastAPI's lifespan for clean startup/shutdown.
    Requires: pip install httpx fastapi uvicorn
    """
    from contextlib import asynccontextmanager
    from fastapi import FastAPI, Request
    from logwatch import AsyncLogWatchClient

    @asynccontextmanager
    async def lifespan(app: FastAPI):
        async with AsyncLogWatchClient(LOGWATCH_URL, EMAIL, PASSWORD) as client:
            app.state.lw = client
            yield

    app = FastAPI(lifespan=lifespan)

    @app.get("/logs")
    async def get_logs(request: Request, level: str = "ERROR", limit: int = 50):
        result = await request.app.state.lw.search_logs(level=level, limit=limit)
        return {"total": result.total, "logs": [l.message for l in result.logs]}

    @app.get("/alerts")
    async def get_alerts(request: Request):
        alerts = await request.app.state.lw.list_alerts()
        return [{"id": a.id, "rule": a.rule_name, "severity": a.severity} for a in alerts]


# ── 4. Django integration ──────────────────────────────────────────────────────

DJANGO_LOGGING_SETTINGS = {
    # Add this to your Django settings.py LOGGING dict.
    # Requires: pip install logwatch-sdk

    # First, build the client somewhere (e.g. apps.py AppConfig.ready()):
    #   from logwatch import LogWatchClient
    #   client = LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme")

    "version": 1,
    "disable_existing_loggers": False,
    "handlers": {
        "logwatch": {
            "class": "logwatch.LogWatchHandler",
            # Pass a pre-built client here (Django's LOGGING dict supports callables via '()')
            # In practice: wire it up in AppConfig.ready() and attach to root logger directly.
            "level": "WARNING",
        },
        "console": {
            "class": "logging.StreamHandler",
        },
    },
    "root": {
        "handlers": ["console", "logwatch"],
        "level": "WARNING",
    },
}

# Django AppConfig approach (myapp/apps.py):
DJANGO_APPCONFIG_EXAMPLE = """
import logging
from django.apps import AppConfig
from logwatch import LogWatchClient, LogWatchHandler

class MyAppConfig(AppConfig):
    name = "myapp"

    def ready(self):
        client = LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme")
        handler = LogWatchHandler(client, source="django", level=logging.WARNING)
        logging.getLogger().addHandler(handler)
"""


# ── 5. Live log streaming ──────────────────────────────────────────────────────

def streaming_example():
    """Print ERROR logs in real time (blocking)."""
    from logwatch import LogWatchClient

    with LogWatchClient(LOGWATCH_URL, EMAIL, PASSWORD) as client:
        print("Streaming ERROR logs (Ctrl-C to stop)...")
        for log in client.stream_logs(level="ERROR"):
            print(f"[{log.ts}] {log.host_name} | {log.message}")


if __name__ == "__main__":
    basic_example()
