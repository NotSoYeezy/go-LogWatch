"""Unit tests for AgentClient."""

import responses as rsps_lib
from responses import RequestsMock

from logwatch import AgentClient


BASE = "http://logwatch.test"
TOKEN = "agent-secret-token"


def _make_agent() -> AgentClient:
    return AgentClient(BASE, token=TOKEN, host_name="web-01", tags={"env": "test"})


@rsps_lib.activate
def test_register_returns_host_id():
    rsps_lib.add(rsps_lib.POST, f"{BASE}/api/v1/agent/register", json={"host_id": "abc-123"})

    agent = _make_agent()
    host_id = agent.register()

    assert host_id == "abc-123"
    assert agent.host_id == "abc-123"
    agent.close()


@rsps_lib.activate
def test_register_sends_token_and_tags():
    rsps_lib.add(rsps_lib.POST, f"{BASE}/api/v1/agent/register", json={"host_id": "abc-123"})

    agent = _make_agent()
    agent.register()

    import json
    body = json.loads(rsps_lib.calls[0].request.body)
    assert body["name"] == "web-01"
    assert body["token"] == TOKEN
    assert body["tags"] == {"env": "test"}
    agent.close()


@rsps_lib.activate
def test_heartbeat():
    rsps_lib.add(rsps_lib.GET, f"{BASE}/api/v1/agent/heartbeat", status=200)

    agent = _make_agent()
    agent.heartbeat()  # should not raise

    assert len(rsps_lib.calls) == 1
    agent.close()


@rsps_lib.activate
def test_ingest_logs_sends_batch():
    rsps_lib.add(rsps_lib.POST, f"{BASE}/api/v1/ingest/logs", status=204)

    agent = _make_agent()
    agent.ingest_logs([
        {"ts": "2024-01-01T00:00:00Z", "level": "INFO", "source": "app", "message": "hello"},
    ])

    import json
    body = json.loads(rsps_lib.calls[0].request.body)
    assert body["host"] == "web-01"
    assert len(body["batch"]) == 1
    agent.close()


@rsps_lib.activate
def test_ingest_logs_empty_batch_skips_request():
    agent = _make_agent()
    agent.ingest_logs([])
    assert len(rsps_lib.calls) == 0
    agent.close()


@rsps_lib.activate
def test_ingest_metrics():
    rsps_lib.add(rsps_lib.POST, f"{BASE}/api/v1/ingest/metrics", status=204)

    agent = _make_agent()
    agent.ingest_metrics([{"name": "cpu.usage_percent", "value": 55.2}])

    import json
    body = json.loads(rsps_lib.calls[0].request.body)
    assert body["metrics"][0]["name"] == "cpu.usage_percent"
    agent.close()


@rsps_lib.activate
def test_ingest_checks():
    rsps_lib.add(rsps_lib.POST, f"{BASE}/api/v1/ingest/checks", status=204)

    agent = _make_agent()
    agent.ingest_checks([{"name": "Nginx", "status": "ok", "duration_ms": 5, "message": ""}])

    import json
    body = json.loads(rsps_lib.calls[0].request.body)
    assert body["checks"][0]["status"] == "ok"
    agent.close()
