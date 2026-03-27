"""Unit tests for LogWatchClient using mocked HTTP responses."""

import pytest
import responses as rsps_lib
from responses import RequestsMock

from logwatch import LogWatchClient
from logwatch.exceptions import APIError, AuthError


BASE = "http://logwatch.test"
LOGIN_RESP = {
    "access_token": "test-access-token",
    "refresh_token": "test-refresh-token",
    "user": {"id": "u1", "email": "admin@test.local", "name": "Admin", "role": "admin",
             "disabled": False, "created_at": "2024-01-01T00:00:00Z", "last_login": None},
}


def _make_client(mocked: RequestsMock) -> LogWatchClient:
    mocked.add(rsps_lib.POST, f"{BASE}/api/v1/auth/login", json=LOGIN_RESP)
    return LogWatchClient(BASE, "admin@test.local", "changeme")


@rsps_lib.activate
def test_login_sets_token():
    rsps_lib.add(rsps_lib.POST, f"{BASE}/api/v1/auth/login", json=LOGIN_RESP)
    client = LogWatchClient(BASE, "admin@test.local", "changeme")
    assert client._access_token == "test-access-token"
    client.close()


@rsps_lib.activate
def test_search_logs_returns_result():
    client = _make_client(rsps_lib)
    rsps_lib.add(rsps_lib.GET, f"{BASE}/api/v1/logs/search", json={
        "logs": [
            {"ts": "2024-01-01T00:00:00Z", "host_id": "h1", "host_name": "web-01",
             "level": "ERROR", "source": "app", "message": "boom", "parsed": {}, "tags": {}},
        ],
        "total": 1,
        "has_more": False,
    })

    result = client.search_logs(level="ERROR")

    assert result.total == 1
    assert len(result.logs) == 1
    assert result.logs[0].message == "boom"
    assert result.logs[0].level == "ERROR"
    client.close()


@rsps_lib.activate
def test_search_logs_passes_filters():
    client = _make_client(rsps_lib)
    rsps_lib.add(rsps_lib.GET, f"{BASE}/api/v1/logs/search", json={"logs": [], "total": 0, "has_more": False})

    client.search_logs(q="error", host="web-01", level="ERROR", limit=10)

    req = rsps_lib.calls[1].request  # calls[0] is login
    assert "q=error" in req.url
    assert "host=web-01" in req.url
    assert "level=ERROR" in req.url
    assert "limit=10" in req.url
    client.close()


@rsps_lib.activate
def test_list_hosts():
    client = _make_client(rsps_lib)
    rsps_lib.add(rsps_lib.GET, f"{BASE}/api/v1/hosts", json={"hosts": [
        {"id": "h1", "name": "web-01", "status": "ACTIVE", "ip": "1.2.3.4",
         "agent_version": "1.0", "tags": {}, "last_seen": "2024-01-01T00:00:00Z",
         "created_at": "2024-01-01T00:00:00Z"},
    ]})

    hosts = client.list_hosts()

    assert len(hosts) == 1
    assert hosts[0].name == "web-01"
    assert hosts[0].status == "ACTIVE"
    client.close()


@rsps_lib.activate
def test_api_error_raises():
    client = _make_client(rsps_lib)
    rsps_lib.add(rsps_lib.GET, f"{BASE}/api/v1/hosts", status=500,
                 json={"error": {"code": "INTERNAL", "message": "db is exploding"}})

    with pytest.raises(APIError) as exc:
        client.list_hosts()

    assert exc.value.status_code == 500
    assert "db is exploding" in str(exc.value)
    client.close()


@rsps_lib.activate
def test_401_triggers_refresh_then_retry():
    rsps_lib.add(rsps_lib.POST, f"{BASE}/api/v1/auth/login", json=LOGIN_RESP)
    rsps_lib.add(rsps_lib.GET, f"{BASE}/api/v1/hosts", status=401,
                 json={"error": {"code": "UNAUTHORIZED", "message": "token expired"}})
    rsps_lib.add(rsps_lib.POST, f"{BASE}/api/v1/auth/refresh",
                 json={"access_token": "new-access-token"})
    rsps_lib.add(rsps_lib.GET, f"{BASE}/api/v1/hosts", json={"hosts": []})

    client = LogWatchClient(BASE, "admin@test.local", "changeme")
    hosts = client.list_hosts()

    assert hosts == []
    assert client._access_token == "new-access-token"
    client.close()
