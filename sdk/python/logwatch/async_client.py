"""
Async LogWatch client powered by httpx.

Install the extra dependency::

    pip install logwatch-sdk[async]
    # or: pip install httpx

Usage with FastAPI::

    from contextlib import asynccontextmanager
    from fastapi import FastAPI
    from logwatch import AsyncLogWatchClient

    @asynccontextmanager
    async def lifespan(app: FastAPI):
        async with AsyncLogWatchClient(
            "http://localhost:4433", "admin@logwatch.local", "changeme"
        ) as client:
            app.state.logwatch = client
            yield

    app = FastAPI(lifespan=lifespan)

    @app.get("/example")
    async def example(request: Request):
        logs = await request.app.state.logwatch.search_logs(level="ERROR")
        return {"count": logs.total}
"""

from __future__ import annotations

import asyncio
from datetime import datetime, timezone
from typing import Any, AsyncIterator, Optional

try:
    import httpx
except ImportError as e:
    raise ImportError(
        "AsyncLogWatchClient requires 'httpx'. Install it with: pip install httpx"
    ) from e

from .exceptions import APIError, AuthError, DegradedError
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

__all__ = ["AsyncLogWatchClient"]


class AsyncLogWatchClient:
    """
    Async client for the LogWatch API.

    Parameters
    ----------
    base_url:   LogWatch server URL, e.g. ``"http://localhost:4433"``.
    email:      Dashboard user email.
    password:   Dashboard user password.
    timeout:    Default request timeout in seconds (default: 10).
    """

    def __init__(
        self,
        base_url: str,
        email: str,
        password: str,
        *,
        timeout: float = 10.0,
    ) -> None:
        self._base = base_url.rstrip("/")
        self._email = email
        self._password = password
        self._timeout = timeout
        self._access_token: Optional[str] = None
        self._refresh_token: Optional[str] = None
        self._client: Optional[httpx.AsyncClient] = None
        self._lock = asyncio.Lock()

    async def _ensure_client(self) -> httpx.AsyncClient:
        if self._client is None or self._client.is_closed:
            self._client = httpx.AsyncClient(timeout=self._timeout)
        return self._client

    async def _login(self) -> None:
        client = await self._ensure_client()
        resp = await client.post(
            f"{self._base}/api/v1/auth/login",
            json={"email": self._email, "password": self._password},
        )
        _raise_for_status(resp)
        data = resp.json()
        self._access_token = data["access_token"]
        self._refresh_token = data["refresh_token"]

    async def _refresh(self) -> None:
        client = await self._ensure_client()
        resp = await client.post(
            f"{self._base}/api/v1/auth/refresh",
            json={"refresh_token": self._refresh_token},
        )
        if resp.is_success:
            self._access_token = resp.json()["access_token"]
        else:
            await self._login()

    def _auth_headers(self) -> dict:
        return {"Authorization": f"Bearer {self._access_token}"}

    async def _request(self, method: str, path: str, **kwargs) -> httpx.Response:
        if self._access_token is None:
            await self._login()

        client = await self._ensure_client()
        url = f"{self._base}/api/v1{path}"
        resp = await client.request(method, url, headers=self._auth_headers(), **kwargs)

        if resp.status_code == 401:
            async with self._lock:
                await self._refresh()
            resp = await client.request(method, url, headers=self._auth_headers(), **kwargs)

        _raise_for_status(resp)
        return resp

    async def _get(self, path: str, params: Optional[dict] = None) -> Any:
        r = await self._request("GET", path, params=_clean(params))
        return r.json()

    async def _post(self, path: str, body: dict) -> Any:
        r = await self._request("POST", path, json=body)
        return r.json()

    async def _put(self, path: str, body: dict) -> Any:
        r = await self._request("PUT", path, json=body)
        return r.json() if r.content else None

    async def _delete(self, path: str) -> None:
        await self._request("DELETE", path)

    # ── Hosts ─────────────────────────────────────────────────────────────────

    async def list_hosts(self) -> list[Host]:
        data = await self._get("/hosts")
        return [Host.from_dict(h) for h in data.get("hosts", [])]

    # ── Logs ──────────────────────────────────────────────────────────────────

    async def search_logs(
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
        data = await self._get(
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

    async def stream_logs(
        self,
        *,
        host: Optional[str] = None,
        level: Optional[str] = None,
    ) -> AsyncIterator[LogEntry]:
        """
        Async generator that yields live log entries via SSE.

        Example::

            async for log in client.stream_logs(level="ERROR"):
                print(log.message)
        """
        import json

        if self._access_token is None:
            await self._login()

        url = f"{self._base}/api/v1/logs/stream"
        params = _clean({"host": host, "level": level})

        async with httpx.AsyncClient(timeout=None) as streaming_client:
            async with streaming_client.stream(
                "GET",
                url,
                params=params,
                headers={**self._auth_headers(), "Accept": "text/event-stream"},
            ) as resp:
                _raise_for_status(resp)
                async for line in resp.aiter_lines():
                    if line.startswith("data:"):
                        payload = line[5:].strip()
                        if payload:
                            try:
                                yield LogEntry.from_dict(json.loads(payload))
                            except Exception:
                                pass

    # ── Metrics ───────────────────────────────────────────────────────────────

    async def query_metrics(
        self,
        *,
        host: Optional[str] = None,
        names: Optional[str] = None,
        from_: Optional[datetime] = None,
        to: Optional[datetime] = None,
    ) -> list[MetricPoint]:
        data = await self._get(
            "/metrics/query",
            params={"host": host, "names": names, "from": _fmt_dt(from_), "to": _fmt_dt(to)},
        )
        return [MetricPoint.from_dict(p) for p in data.get("points") or []]

    async def range_metrics(
        self,
        *,
        host: Optional[str] = None,
        names: Optional[str] = None,
        from_: Optional[datetime] = None,
        to: Optional[datetime] = None,
        step: str = "raw",
    ) -> list[MetricSeries]:
        data = await self._get(
            "/metrics/range",
            params={"host": host, "names": names, "from": _fmt_dt(from_), "to": _fmt_dt(to), "step": step},
        )
        return [MetricSeries.from_dict(s) for s in data.get("series") or []]

    # ── Health Checks ─────────────────────────────────────────────────────────

    async def list_check_results(self, *, host_id: Optional[str] = None) -> list[CheckResult]:
        data = await self._get("/checks/results", params={"host_id": host_id})
        return [CheckResult.from_dict(r) for r in data.get("results") or []]

    async def get_check_history(
        self,
        host_id: str,
        *,
        check_name: Optional[str] = None,
        limit: int = 100,
    ) -> list[CheckResult]:
        data = await self._get(
            "/checks/history",
            params={"host_id": host_id, "check_name": check_name, "limit": limit},
        )
        return [CheckResult.from_dict(r) for r in data.get("results") or []]

    # ── Alerts ────────────────────────────────────────────────────────────────

    async def list_alerts(self, status: str = "firing") -> list[Alert]:
        data = await self._get("/alerts", params={"status": status})
        return [Alert.from_dict(a) for a in data.get("alerts") or []]

    async def list_alert_rules(self) -> list[AlertRule]:
        data = await self._get("/alerts/rules")
        return [AlertRule.from_dict(r) for r in data.get("rules") or []]

    async def create_alert_rule(
        self,
        *,
        name: str,
        type: str,
        config: dict,
        severity: str = "warning",
        cooldown_s: int = 900,
    ) -> AlertRule:
        data = await self._post(
            "/alerts/rules",
            {"name": name, "type": type, "config": config, "severity": severity, "cooldown_s": cooldown_s},
        )
        return AlertRule.from_dict(data)

    async def delete_alert_rule(self, rule_id: str) -> None:
        await self._delete(f"/alerts/rules/{rule_id}")

    # ── Notification Channels ─────────────────────────────────────────────────

    async def list_channels(self) -> list[NotificationChannel]:
        data = await self._get("/alerts/channels")
        return [NotificationChannel.from_dict(c) for c in data.get("channels") or []]

    async def create_channel(
        self,
        *,
        name: str,
        type: str,
        config: dict,
        enabled: bool = True,
    ) -> NotificationChannel:
        data = await self._post(
            "/alerts/channels",
            {"name": name, "type": type, "config": config, "enabled": enabled},
        )
        return NotificationChannel.from_dict(data)

    async def delete_channel(self, channel_id: str) -> None:
        await self._delete(f"/alerts/channels/{channel_id}")

    async def set_rule_channels(self, rule_id: str, channel_ids: list[str]) -> None:
        await self._put(f"/alerts/rules/{rule_id}/channels", {"channel_ids": channel_ids})

    # ── Context manager ───────────────────────────────────────────────────────

    async def __aenter__(self) -> "AsyncLogWatchClient":
        await self._login()
        return self

    async def __aexit__(self, *_) -> None:
        await self.close()

    async def close(self) -> None:
        if self._client and not self._client.is_closed:
            await self._client.aclose()


# ── Helpers ───────────────────────────────────────────────────────────────────


def _clean(params: Optional[dict]) -> Optional[dict]:
    if params is None:
        return None
    return {k: v for k, v in params.items() if v is not None}


def _fmt_dt(dt: Optional[datetime]) -> Optional[str]:
    if dt is None:
        return None
    if dt.tzinfo is None:
        dt = dt.replace(tzinfo=timezone.utc)
    return dt.isoformat()


def _raise_for_status(resp) -> None:
    if resp.is_success:
        return
    try:
        body = resp.json()
        err = body.get("error", {})
        msg = err.get("message", "")
        code = err.get("code", "")
    except Exception:
        msg = resp.text or ""
        code = ""

    if resp.status_code == 401:
        raise AuthError(msg)
    if code == "DEGRADED" or resp.status_code == 503:
        raise DegradedError(resp.status_code, msg, code)
    raise APIError(resp.status_code, msg, code)
