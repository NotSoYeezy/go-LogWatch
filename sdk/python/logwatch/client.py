"""
LogWatch Python SDK — synchronous client.

Usage::

    from logwatch import LogWatchClient

    client = LogWatchClient("http://localhost:4433", "admin@logwatch.local", "changeme")
    logs = client.search_logs(q="error", level="ERROR", limit=50)
    for log in logs.logs:
        print(log.ts, log.message)
"""

from __future__ import annotations

import threading
import time
from datetime import datetime, timezone
from typing import Any, Generator, Iterator, Optional

try:
    import requests
except ImportError as e:
    raise ImportError(
        "logwatch-sdk requires 'requests'. Install it with: pip install requests"
    ) from e

from .exceptions import APIError, AuthError, DegradedError, LogWatchError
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

__all__ = ["LogWatchClient"]

_UNSET = object()


class LogWatchClient:
    """
    Synchronous client for the LogWatch API.

    Parameters
    ----------
    base_url:
        LogWatch server URL, e.g. ``"http://localhost:4433"``.
    email:
        Admin / dashboard user email.
    password:
        Dashboard user password.
    timeout:
        Default request timeout in seconds (default: 10).
    auto_refresh:
        Automatically refresh the JWT access token when it expires (default: True).
    """

    def __init__(
        self,
        base_url: str,
        email: str,
        password: str,
        *,
        timeout: float = 10.0,
        auto_refresh: bool = True,
    ) -> None:
        self._base = base_url.rstrip("/")
        self._email = email
        self._password = password
        self._timeout = timeout
        self._auto_refresh = auto_refresh

        self._access_token: Optional[str] = None
        self._refresh_token: Optional[str] = None
        self._lock = threading.Lock()

        self._session = requests.Session()
        self._session.headers.update({"Content-Type": "application/json"})

        self._login()

    # ── Auth ──────────────────────────────────────────────────────────────────

    def _login(self) -> None:
        resp = self._session.post(
            f"{self._base}/api/v1/auth/login",
            json={"email": self._email, "password": self._password},
            timeout=self._timeout,
        )
        _raise_for_status(resp)
        data = resp.json()
        self._access_token = data["access_token"]
        self._refresh_token = data["refresh_token"]
        self._session.headers.update({"Authorization": f"Bearer {self._access_token}"})

    def _refresh(self) -> None:
        resp = self._session.post(
            f"{self._base}/api/v1/auth/refresh",
            json={"refresh_token": self._refresh_token},
            timeout=self._timeout,
        )
        if not resp.ok:
            # Refresh token expired — re-login
            self._login()
            return
        self._access_token = resp.json()["access_token"]
        self._session.headers.update({"Authorization": f"Bearer {self._access_token}"})

    def _request(self, method: str, path: str, **kwargs) -> requests.Response:
        url = f"{self._base}/api/v1{path}"
        kwargs.setdefault("timeout", self._timeout)
        resp = self._session.request(method, url, **kwargs)

        if resp.status_code == 401 and self._auto_refresh:
            with self._lock:
                self._refresh()
            resp = self._session.request(method, url, **kwargs)

        _raise_for_status(resp)
        return resp

    def _get(self, path: str, params: Optional[dict] = None) -> Any:
        return self._request("GET", path, params=_clean(params)).json()

    def _post(self, path: str, body: dict) -> Any:
        return self._request("POST", path, json=body).json()

    def _put(self, path: str, body: dict) -> Any:
        r = self._request("PUT", path, json=body)
        return r.json() if r.content else None

    def _delete(self, path: str) -> None:
        self._request("DELETE", path)

    # ── Hosts ─────────────────────────────────────────────────────────────────

    def list_hosts(self) -> list[Host]:
        """Return all registered hosts."""
        data = self._get("/hosts")
        return [Host.from_dict(h) for h in data.get("hosts", [])]

    # ── Logs ──────────────────────────────────────────────────────────────────

    def search_logs(
        self,
        *,
        q: Optional[str] = None,
        host: Optional[str] = None,
        level: Optional[str] = None,
        source: Optional[str] = None,
        from_: Optional[datetime] = None,
        to: Optional[datetime] = None,
        limit: int = 100,
        offset: int = 0,
        order: str = "desc",
    ) -> LogSearchResult:
        """
        Search stored logs.

        Parameters
        ----------
        q:       Full-text search string.
        host:    Filter by host name.
        level:   Filter by level: DEBUG, INFO, WARN, ERROR, FATAL.
        source:  Filter by log source.
        from_:   Start of time range (datetime, UTC).
        to:      End of time range (datetime, UTC).
        limit:   Page size (max 10 000).
        offset:  Pagination offset.
        order:   ``"asc"`` or ``"desc"``.
        """
        data = self._get(
            "/logs/search",
            params={
                "q": q,
                "host": host,
                "level": level,
                "source": source,
                "from": _fmt_dt(from_),
                "to": _fmt_dt(to),
                "limit": limit,
                "offset": offset,
                "order": order,
            },
        )
        return LogSearchResult(
            logs=[LogEntry.from_dict(l) for l in data.get("logs") or []],
            total=data.get("total", 0),
            has_more=data.get("has_more", False),
        )

    def iter_logs(
        self,
        *,
        q: Optional[str] = None,
        host: Optional[str] = None,
        level: Optional[str] = None,
        from_: Optional[datetime] = None,
        to: Optional[datetime] = None,
        page_size: int = 100,
    ) -> Generator[LogEntry, None, None]:
        """
        Iterate over *all* matching logs, handling pagination automatically.

        Example::

            for log in client.iter_logs(level="ERROR", from_=yesterday):
                process(log)
        """
        offset = 0
        while True:
            result = self.search_logs(
                q=q,
                host=host,
                level=level,
                from_=from_,
                to=to,
                limit=page_size,
                offset=offset,
            )
            yield from result.logs
            if not result.has_more:
                break
            offset += page_size

    def stream_logs(
        self,
        *,
        host: Optional[str] = None,
        level: Optional[str] = None,
    ) -> Iterator[LogEntry]:
        """
        Stream live log entries via SSE (Server-Sent Events).

        Yields :class:`~logwatch.models.LogEntry` objects as they arrive.
        The iterator blocks until the connection is closed or an error occurs.

        Example::

            for log in client.stream_logs(level="ERROR"):
                print(log.message)
        """
        import json

        url = f"{self._base}/api/v1/logs/stream"
        params = _clean({"host": host, "level": level})

        resp = self._session.get(
            url,
            params=params,
            stream=True,
            timeout=None,  # streaming — no read timeout
            headers={"Accept": "text/event-stream"},
        )
        _raise_for_status(resp)

        for raw_line in resp.iter_lines(decode_unicode=True):
            if not raw_line:
                continue
            if raw_line.startswith("data:"):
                payload = raw_line[5:].strip()
                if payload:
                    try:
                        yield LogEntry.from_dict(json.loads(payload))
                    except Exception:
                        pass

    # ── Metrics ───────────────────────────────────────────────────────────────

    def query_metrics(
        self,
        *,
        host: Optional[str] = None,
        names: Optional[str] = None,
        from_: Optional[datetime] = None,
        to: Optional[datetime] = None,
    ) -> list[MetricPoint]:
        """Return raw metric data points."""
        data = self._get(
            "/metrics/query",
            params={
                "host": host,
                "names": names,
                "from": _fmt_dt(from_),
                "to": _fmt_dt(to),
            },
        )
        return [MetricPoint.from_dict(p) for p in data.get("points") or []]

    def range_metrics(
        self,
        *,
        host: Optional[str] = None,
        names: Optional[str] = None,
        from_: Optional[datetime] = None,
        to: Optional[datetime] = None,
        step: str = "raw",
    ) -> list[MetricSeries]:
        """
        Return metric data grouped into named series.

        Parameters
        ----------
        names: Comma-separated metric names, e.g. ``"cpu.usage_percent,mem.usage_percent"``.
        step:  Aggregation bucket: ``"raw"``, ``"5m"``, or ``"1h"``.
        """
        data = self._get(
            "/metrics/range",
            params={
                "host": host,
                "names": names,
                "from": _fmt_dt(from_),
                "to": _fmt_dt(to),
                "step": step,
            },
        )
        return [MetricSeries.from_dict(s) for s in data.get("series") or []]

    # ── Health Checks ─────────────────────────────────────────────────────────

    def list_check_results(self, *, host_id: Optional[str] = None) -> list[CheckResult]:
        """Return the latest check result for every check across all hosts."""
        data = self._get("/checks/results", params={"host_id": host_id})
        return [CheckResult.from_dict(r) for r in data.get("results") or []]

    def get_check_history(
        self,
        host_id: str,
        *,
        check_name: Optional[str] = None,
        limit: int = 100,
    ) -> list[CheckResult]:
        """Return the history of check results for a given host."""
        data = self._get(
            "/checks/history",
            params={"host_id": host_id, "check_name": check_name, "limit": limit},
        )
        return [CheckResult.from_dict(r) for r in data.get("results") or []]

    # ── Alerts ────────────────────────────────────────────────────────────────

    def list_alerts(self, status: str = "firing") -> list[Alert]:
        """
        Return alerts filtered by status.

        Parameters
        ----------
        status: ``"firing"``, ``"resolved"``, or ``"all"``.
        """
        data = self._get("/alerts", params={"status": status})
        return [Alert.from_dict(a) for a in data.get("alerts") or []]

    def list_alert_rules(self) -> list[AlertRule]:
        """Return all configured alert rules."""
        data = self._get("/alerts/rules")
        return [AlertRule.from_dict(r) for r in data.get("rules") or []]

    def create_alert_rule(
        self,
        *,
        name: str,
        type: str,
        config: dict,
        severity: str = "warning",
        cooldown_s: int = 900,
    ) -> AlertRule:
        """
        Create a new alert rule.

        Parameters
        ----------
        type:       ``"log"``, ``"metric"``, ``"check"``, or ``"host"``.
        config:     Type-specific JSON config (see HOWTO.md for schemas).
        severity:   ``"info"``, ``"warning"``, or ``"critical"``.
        cooldown_s: Seconds to wait before re-firing after resolution.
        """
        data = self._post(
            "/alerts/rules",
            {"name": name, "type": type, "config": config, "severity": severity, "cooldown_s": cooldown_s},
        )
        return AlertRule.from_dict(data)

    def update_alert_rule(self, rule_id: str, **fields) -> AlertRule:
        """Update fields of an existing alert rule by ID."""
        data = self._put(f"/alerts/rules/{rule_id}", fields)
        return AlertRule.from_dict(data)

    def delete_alert_rule(self, rule_id: str) -> None:
        """Delete an alert rule."""
        self._delete(f"/alerts/rules/{rule_id}")

    # ── Notification Channels ─────────────────────────────────────────────────

    def list_channels(self) -> list[NotificationChannel]:
        """Return all configured notification channels."""
        data = self._get("/alerts/channels")
        return [NotificationChannel.from_dict(c) for c in data.get("channels") or []]

    def create_channel(
        self,
        *,
        name: str,
        type: str,
        config: dict,
        enabled: bool = True,
    ) -> NotificationChannel:
        """
        Create a notification channel.

        Parameters
        ----------
        type:   ``"email"``, ``"webhook"``, ``"slack"``, ``"discord"``,
                ``"pagerduty"``, or ``"telegram"``.
        config: Type-specific config dict (see HOWTO.md).
        """
        data = self._post(
            "/alerts/channels",
            {"name": name, "type": type, "config": config, "enabled": enabled},
        )
        return NotificationChannel.from_dict(data)

    def delete_channel(self, channel_id: str) -> None:
        """Delete a notification channel."""
        self._delete(f"/alerts/channels/{channel_id}")

    def set_rule_channels(self, rule_id: str, channel_ids: list[str]) -> None:
        """Link notification channels to an alert rule (replaces existing links)."""
        self._put(f"/alerts/rules/{rule_id}/channels", {"channel_ids": channel_ids})

    # ── Context manager ───────────────────────────────────────────────────────

    def __enter__(self) -> "LogWatchClient":
        return self

    def __exit__(self, *_) -> None:
        self._session.close()

    def close(self) -> None:
        """Close the underlying HTTP session."""
        self._session.close()


# ── Helpers ───────────────────────────────────────────────────────────────────


def _clean(params: Optional[dict]) -> Optional[dict]:
    """Remove None values from a params dict."""
    if params is None:
        return None
    return {k: v for k, v in params.items() if v is not None}


def _fmt_dt(dt: Optional[datetime]) -> Optional[str]:
    if dt is None:
        return None
    if dt.tzinfo is None:
        dt = dt.replace(tzinfo=timezone.utc)
    return dt.isoformat()


def _raise_for_status(resp: requests.Response) -> None:
    if resp.ok:
        return
    try:
        body = resp.json()
        err = body.get("error", {})
        msg = err.get("message", resp.text)
        code = err.get("code", "")
    except Exception:
        msg = resp.text or resp.reason
        code = ""

    if resp.status_code == 401:
        raise AuthError(msg)
    if code == "DEGRADED" or resp.status_code == 503:
        raise DegradedError(resp.status_code, msg, code)
    raise APIError(resp.status_code, msg, code)
