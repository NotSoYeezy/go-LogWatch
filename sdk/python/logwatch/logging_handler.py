"""
Standard-library logging handler that ships records to LogWatch.

Usage (basic)::

    import logging
    from logwatch import LogWatchClient, LogWatchHandler

    client = LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme")
    handler = LogWatchHandler(client, source="my-service", batch_size=50)

    logging.getLogger().addHandler(handler)
    logging.getLogger().setLevel(logging.DEBUG)

Usage with Flask::

    from flask import Flask
    from logwatch import LogWatchClient, LogWatchHandler

    app = Flask(__name__)
    client = LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme")
    app.logger.addHandler(LogWatchHandler(client, source="flask"))

Usage with Django (settings.py)::

    LOGGING = {
        "handlers": {
            "logwatch": {
                "()": "logwatch.LogWatchHandler",
                "client": ...,  # pass a pre-built LogWatchClient
                "source": "django",
                "level": "WARNING",
            },
        },
        "root": {"handlers": ["logwatch"], "level": "WARNING"},
    }
"""

from __future__ import annotations

import logging
import queue
import threading
from datetime import datetime, timezone
from typing import TYPE_CHECKING, Any, Optional

if TYPE_CHECKING:
    from .client import LogWatchClient

__all__ = ["LogWatchHandler"]

# Map Python log levels → LogWatch levels
_LEVEL_MAP = {
    logging.DEBUG: "DEBUG",
    logging.INFO: "INFO",
    logging.WARNING: "WARN",
    logging.ERROR: "ERROR",
    logging.CRITICAL: "FATAL",
}


class LogWatchHandler(logging.Handler):
    """
    A :class:`logging.Handler` that buffers log records and flushes them
    to LogWatch in batches on a background thread.

    Parameters
    ----------
    client:
        An authenticated :class:`~logwatch.LogWatchClient` instance.
    source:
        Value placed in the ``source`` field of every log entry
        (e.g. ``"my-service"``).
    host_name:
        Optional host name override. Defaults to the local machine hostname.
    batch_size:
        Flush when the buffer reaches this many records (default: 100).
    flush_interval:
        Maximum seconds between flushes even if ``batch_size`` not reached
        (default: 5.0).
    extra_tags:
        Static key/value tags attached to every log entry.
    level:
        Minimum log level (default: ``logging.WARNING``).
    """

    def __init__(
        self,
        client: "LogWatchClient",
        *,
        source: str = "python",
        host_name: Optional[str] = None,
        batch_size: int = 100,
        flush_interval: float = 5.0,
        extra_tags: Optional[dict[str, str]] = None,
        level: int = logging.WARNING,
    ) -> None:
        super().__init__(level)
        self._client = client
        self._source = source
        self._host_name = host_name or _local_hostname()
        self._batch_size = batch_size
        self._flush_interval = flush_interval
        self._extra_tags = extra_tags or {}

        self._queue: queue.Queue[Optional[dict]] = queue.Queue()
        self._stop = threading.Event()
        self._thread = threading.Thread(target=self._worker, daemon=True, name="logwatch-handler")
        self._thread.start()

    # ── logging.Handler interface ─────────────────────────────────────────────

    def emit(self, record: logging.LogRecord) -> None:
        try:
            entry = self._record_to_entry(record)
            self._queue.put_nowait(entry)
        except Exception:
            self.handleError(record)

    def close(self) -> None:
        """Flush remaining records and stop the background thread."""
        self._stop.set()
        self._queue.put(None)  # sentinel
        self._thread.join(timeout=10)
        super().close()

    # ── Internal ──────────────────────────────────────────────────────────────

    def _record_to_entry(self, record: logging.LogRecord) -> dict[str, Any]:
        ts = datetime.fromtimestamp(record.created, tz=timezone.utc).isoformat()
        level = _LEVEL_MAP.get(record.levelno, "INFO")

        parsed: dict[str, Any] = {}
        if record.exc_info:
            import traceback
            parsed["exception"] = "".join(traceback.format_exception(*record.exc_info))
        if record.stack_info:
            parsed["stack_info"] = record.stack_info

        tags = dict(self._extra_tags)
        tags["logger"] = record.name
        tags["module"] = record.module
        tags["funcName"] = record.funcName

        return {
            "ts": ts,
            "level": level,
            "source": self._source,
            "message": self.format(record),
            "parsed": parsed,
            "tags": tags,
        }

    def _worker(self) -> None:
        buffer: list[dict] = []
        while True:
            try:
                timeout = self._flush_interval
                entry = self._queue.get(timeout=timeout)
                if entry is None:  # sentinel → flush and exit
                    if buffer:
                        self._flush(buffer)
                    break
                buffer.append(entry)
                if len(buffer) >= self._batch_size:
                    self._flush(buffer)
                    buffer = []
            except queue.Empty:
                if buffer:
                    self._flush(buffer)
                    buffer = []
                if self._stop.is_set():
                    break

    def _flush(self, batch: list[dict]) -> None:
        try:
            self._client._request(
                "POST",
                "/ingest/logs",
                json={"host": self._host_name, "batch": batch},
            )
        except Exception:
            # Never let logging errors propagate back into the application
            pass


def _local_hostname() -> str:
    import socket
    try:
        return socket.gethostname()
    except Exception:
        return "unknown"
