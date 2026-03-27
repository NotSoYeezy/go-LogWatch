"""
Agent-side client for pushing logs, metrics, and health-check results to LogWatch.

This client authenticates with a per-host token (not a JWT), matching the
protocol used by the LogWatch agent binary.

Usage::

    from logwatch import AgentClient

    agent = AgentClient(
        base_url="http://localhost:4433",
        token="my-secret-token",
        host_name="web-01",
        tags={"env": "production", "role": "web"},
    )
    agent.register()        # only needed once per host
    agent.heartbeat()       # call every ~30 s

    agent.ingest_logs([
        {"ts": "2024-01-01T00:00:00Z", "level": "ERROR",
         "source": "app", "message": "something broke"},
    ])
    agent.ingest_metrics([
        {"name": "cpu.usage_percent", "value": 42.5},
    ])
    agent.ingest_checks([
        {"name": "Database", "status": "ok", "duration_ms": 3, "message": ""},
    ])
"""

from __future__ import annotations

from typing import Any, Optional

try:
    import requests
except ImportError as e:
    raise ImportError(
        "logwatch-sdk requires 'requests'. Install it with: pip install requests"
    ) from e

from .exceptions import APIError, AuthError, DegradedError

__all__ = ["AgentClient"]


class AgentClient:
    """
    Client for the LogWatch agent ingest API.

    Parameters
    ----------
    base_url:   LogWatch server URL, e.g. ``"http://localhost:4433"``.
    token:      Pre-shared agent token (plain text — hashed server-side).
    host_name:  Display name of the host sending data.
    tags:       Optional static key/value tags stored with the host record.
    timeout:    Request timeout in seconds (default: 10).
    """

    def __init__(
        self,
        base_url: str,
        token: str,
        host_name: str,
        tags: Optional[dict[str, str]] = None,
        *,
        timeout: float = 10.0,
    ) -> None:
        self._base = base_url.rstrip("/")
        self._token = token
        self._host_name = host_name
        self._tags = tags or {}
        self._timeout = timeout
        self._host_id: Optional[str] = None

        self._session = requests.Session()
        self._session.headers.update({
            "Content-Type": "application/json",
            "Authorization": f"Bearer {token}",
        })

    # ── Properties ────────────────────────────────────────────────────────────

    @property
    def host_id(self) -> Optional[str]:
        """UUID assigned by the server after :meth:`register`."""
        return self._host_id

    @property
    def host_name(self) -> str:
        return self._host_name

    # ── Registration & heartbeat ──────────────────────────────────────────────

    def register(self) -> str:
        """
        Register this host with LogWatch (idempotent — safe to call on every startup).

        Returns the server-assigned host UUID.
        """
        resp = self._session.post(
            f"{self._base}/api/v1/agent/register",
            json={"name": self._host_name, "token": self._token, "tags": self._tags},
            timeout=self._timeout,
        )
        _raise_for_status(resp)
        self._host_id = resp.json().get("host_id", "")
        return self._host_id

    def heartbeat(self) -> None:
        """Send a heartbeat to keep the host status ACTIVE. Call every ~30 s."""
        resp = self._session.get(
            f"{self._base}/api/v1/agent/heartbeat",
            timeout=self._timeout,
        )
        _raise_for_status(resp)

    # ── Ingest ────────────────────────────────────────────────────────────────

    def ingest_logs(self, batch: list[dict[str, Any]]) -> None:
        """
        Send a batch of log entries.

        Each entry should be a dict with keys:
        ``ts`` (ISO-8601), ``level``, ``source``, ``message``,
        ``parsed`` (dict, optional), ``tags`` (dict, optional).
        """
        if not batch:
            return
        resp = self._session.post(
            f"{self._base}/api/v1/ingest/logs",
            json={"host": self._host_name, "batch": batch},
            timeout=self._timeout,
        )
        _raise_for_status(resp)

    def ingest_metrics(self, metrics: list[dict[str, Any]]) -> None:
        """
        Send a batch of metric data points.

        Each entry: ``{"name": "cpu.usage_percent", "value": 42.5, "tags": {...}}``.
        """
        if not metrics:
            return
        resp = self._session.post(
            f"{self._base}/api/v1/ingest/metrics",
            json={"host": self._host_name, "metrics": metrics},
            timeout=self._timeout,
        )
        _raise_for_status(resp)

    def ingest_checks(self, checks: list[dict[str, Any]]) -> None:
        """
        Send health-check results.

        Each entry: ``{"name": "Nginx", "status": "ok", "duration_ms": 5, "message": ""}``.
        ``status`` must be one of ``"ok"``, ``"warn"``, or ``"fail"``.
        """
        if not checks:
            return
        resp = self._session.post(
            f"{self._base}/api/v1/ingest/checks",
            json={"host": self._host_name, "checks": checks},
            timeout=self._timeout,
        )
        _raise_for_status(resp)

    # ── Context manager ───────────────────────────────────────────────────────

    def __enter__(self) -> "AgentClient":
        return self

    def __exit__(self, *_) -> None:
        self.close()

    def close(self) -> None:
        self._session.close()


# ── Helpers ───────────────────────────────────────────────────────────────────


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
