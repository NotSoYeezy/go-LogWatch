"""
LogWatch Python SDK
===================

Minimal, dependency-light SDK for the LogWatch log aggregation platform.

Quick start::

    from logwatch import LogWatchClient

    with LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme") as client:
        result = client.search_logs(level="ERROR", limit=50)
        for log in result.logs:
            print(log.ts, log.message)

Drop-in Python logging handler::

    import logging
    from logwatch import LogWatchClient, LogWatchHandler

    client = LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme")
    logging.getLogger().addHandler(LogWatchHandler(client, source="my-service"))
"""

from .agent_client import AgentClient
from .client import LogWatchClient
from .exceptions import APIError, AuthError, ConnectionError, DegradedError, LogWatchError
from .logging_handler import LogWatchHandler

# Async client is optional (requires httpx). Import lazily to avoid hard dependency.
try:
    from .async_client import AsyncLogWatchClient
except ImportError:
    pass  # httpx not installed
from .models import (
    Alert,
    AlertRule,
    CheckResult,
    Host,
    LogEntry,
    LogSearchResult,
    MetricPoint,
    MetricSeries,
    NotificationChannel,
)

__version__ = "0.1.0"
__all__ = [
    "LogWatchClient",
    "AsyncLogWatchClient",
    "AgentClient",
    "LogWatchHandler",
    # exceptions
    "LogWatchError",
    "AuthError",
    "APIError",
    "DegradedError",
    "ConnectionError",
    # models
    "Host",
    "LogEntry",
    "LogSearchResult",
    "MetricPoint",
    "MetricSeries",
    "CheckResult",
    "AlertRule",
    "Alert",
    "NotificationChannel",
]
