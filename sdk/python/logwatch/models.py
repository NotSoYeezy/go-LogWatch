from __future__ import annotations

from dataclasses import dataclass, field
from datetime import datetime
from typing import Any, Optional


@dataclass
class Host:
    id: str
    name: str
    status: str
    ip: str
    agent_version: str
    tags: dict[str, str]
    last_seen: Optional[datetime]
    created_at: datetime

    @classmethod
    def from_dict(cls, d: dict) -> "Host":
        return cls(
            id=d["id"],
            name=d["name"],
            status=d["status"],
            ip=d.get("ip", ""),
            agent_version=d.get("agent_version", ""),
            tags=d.get("tags") or {},
            last_seen=_parse_dt(d.get("last_seen")),
            created_at=_parse_dt(d["created_at"]),
        )


@dataclass
class LogEntry:
    ts: datetime
    host_id: str
    host_name: str
    level: str
    source: str
    message: str
    parsed: dict[str, Any]
    tags: dict[str, str]

    @classmethod
    def from_dict(cls, d: dict) -> "LogEntry":
        import json as _json
        parsed = d.get("parsed") or {}
        if isinstance(parsed, str):
            try:
                parsed = _json.loads(parsed)
            except Exception:
                parsed = {}
        return cls(
            ts=_parse_dt(d["ts"]),
            host_id=d.get("host_id", ""),
            host_name=d.get("host_name", ""),
            level=d.get("level", ""),
            source=d.get("source", ""),
            message=d.get("message", ""),
            parsed=parsed,
            tags=d.get("tags") or {},
        )


@dataclass
class LogSearchResult:
    logs: list[LogEntry]
    total: int
    has_more: bool


@dataclass
class MetricPoint:
    ts: datetime
    host_id: str
    host_name: str
    name: str
    value: float

    @classmethod
    def from_dict(cls, d: dict) -> "MetricPoint":
        return cls(
            ts=_parse_dt(d["ts"]),
            host_id=d.get("host_id", ""),
            host_name=d.get("host_name", ""),
            name=d.get("name", ""),
            value=float(d.get("value", 0)),
        )


@dataclass
class MetricSeries:
    name: str
    host_name: str
    points: list[MetricPoint]

    @classmethod
    def from_dict(cls, d: dict) -> "MetricSeries":
        return cls(
            name=d["name"],
            host_name=d.get("host_name", ""),
            points=[MetricPoint.from_dict(p) for p in d.get("points", [])],
        )


@dataclass
class CheckResult:
    ts: datetime
    host_id: str
    host_name: str
    check_name: str
    status: str
    duration_ms: int
    message: str

    @classmethod
    def from_dict(cls, d: dict) -> "CheckResult":
        return cls(
            ts=_parse_dt(d["ts"]),
            host_id=d.get("host_id", ""),
            host_name=d.get("host_name", ""),
            check_name=d.get("check_name", ""),
            status=d.get("status", ""),
            duration_ms=int(d.get("duration_ms", 0)),
            message=d.get("message", ""),
        )


@dataclass
class AlertRule:
    id: str
    name: str
    type: str
    config: dict[str, Any]
    severity: str
    cooldown_s: int
    enabled: bool
    created_by: str
    created_at: datetime

    @classmethod
    def from_dict(cls, d: dict) -> "AlertRule":
        return cls(
            id=d["id"],
            name=d["name"],
            type=d["type"],
            config=d.get("config") or {},
            severity=d.get("severity", "warning"),
            cooldown_s=int(d.get("cooldown_s", 900)),
            enabled=bool(d.get("enabled", True)),
            created_by=d.get("created_by", ""),
            created_at=_parse_dt(d["created_at"]),
        )


@dataclass
class Alert:
    id: str
    rule_id: str
    rule_name: str
    severity: str
    status: str
    started_at: datetime
    resolved_at: Optional[datetime]
    details: dict[str, Any]

    @classmethod
    def from_dict(cls, d: dict) -> "Alert":
        return cls(
            id=d["id"],
            rule_id=d.get("rule_id", ""),
            rule_name=d.get("rule_name", ""),
            severity=d.get("severity", "warning"),
            status=d.get("status", "firing"),
            started_at=_parse_dt(d["started_at"]),
            resolved_at=_parse_dt(d.get("resolved_at")),
            details=d.get("details") or {},
        )


@dataclass
class NotificationChannel:
    id: str
    name: str
    type: str
    config: dict[str, Any]
    enabled: bool
    created_at: datetime

    @classmethod
    def from_dict(cls, d: dict) -> "NotificationChannel":
        return cls(
            id=d["id"],
            name=d["name"],
            type=d["type"],
            config=d.get("config") or {},
            enabled=bool(d.get("enabled", True)),
            created_at=_parse_dt(d["created_at"]),
        )


def _parse_dt(value: Any) -> Optional[datetime]:
    if not value:
        return None
    if isinstance(value, datetime):
        return value
    from datetime import timezone
    try:
        # Python 3.11+ handles Z natively; for older versions strip and replace
        s = str(value)
        if s.endswith("Z"):
            s = s[:-1] + "+00:00"
        return datetime.fromisoformat(s)
    except Exception:
        return None
