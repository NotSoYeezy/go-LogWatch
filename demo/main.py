"""
LogWatch Demo App
Simulates a multi-service e-commerce platform generating realistic logs, metrics, and health checks.
Uses the LogWatch Python SDK for all server communication.
"""

import argparse
import math
import random
import signal
import sys
import threading
import time
from datetime import datetime, timezone

# SDK imports — resolve both the installed container path (/sdk/python)
# and the local development path (../sdk/python relative to this file).
import sys, os
_sdk_paths = [
    "/sdk/python",                                                          # Docker container
    os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "sdk", "python"),  # local dev
]
for _p in _sdk_paths:
    if os.path.isdir(_p) and _p not in sys.path:
        sys.path.insert(0, _p)

from logwatch import AgentClient, LogWatchClient
from logwatch.exceptions import LogWatchError

# ── Configuration ─────────────────────────────────────────────────────────────

HOSTS = [
    {"name": "demo-web-01",    "token": "demo-token-web-01",    "tags": {"env": "production", "role": "web"}},
    {"name": "demo-web-02",    "token": "demo-token-web-02",    "tags": {"env": "production", "role": "web"}},
    {"name": "demo-worker-01", "token": "demo-token-worker-01", "tags": {"env": "production", "role": "worker"}},
]

SERVICES        = ["api-gateway", "order-service", "user-service", "payment-service", "inventory-service"]
WORKER_SERVICES = ["email-worker", "invoice-worker", "notification-worker", "analytics-worker"]

HTTP_PATHS = [
    ("GET",    "/api/products",        200, 18),
    ("GET",    "/api/products/{id}",   200, 12),
    ("POST",   "/api/orders",          201, 8),
    ("GET",    "/api/orders/{id}",     200, 10),
    ("GET",    "/api/users/me",        200, 15),
    ("PUT",    "/api/users/me",        200, 4),
    ("POST",   "/api/cart/items",      200, 9),
    ("DELETE", "/api/cart/items/{id}", 200, 5),
    ("POST",   "/api/auth/login",      200, 7),
    ("POST",   "/api/auth/logout",     200, 3),
    ("GET",    "/api/search",          200, 6),
    ("GET",    "/health",              200, 3),
]

DB_QUERIES = [
    ("SELECT", "products",  "WHERE category=? LIMIT 20",       12),
    ("SELECT", "orders",    "WHERE user_id=? ORDER BY ts DESC", 10),
    ("INSERT", "orders",    "",                                  6),
    ("UPDATE", "inventory", "SET stock=stock-1 WHERE id=?",     8),
    ("SELECT", "users",     "WHERE email=?",                    5),
    ("SELECT", "sessions",  "WHERE token=?",                    9),
    ("INSERT", "events",    "",                                  4),
    ("SELECT", "products",  "JOIN categories ON ...",           3),
]

PAYMENT_ERRORS = [
    "card_declined",
    "insufficient_funds",
    "expired_card",
    "invalid_cvv",
    "processing_error",
]

JOB_TYPES = [
    "order_confirmation",
    "shipping_notification",
    "invoice_generation",
    "weekly_digest",
    "cart_abandonment",
    "password_reset",
    "payment_receipt",
]

# Demo alert rules to create at startup (idempotent — skipped if already exist)
DEMO_ALERT_RULES = [
    {
        "name": "Payment service errors",
        "type": "log",
        "config": {"level": "ERROR", "q": "payment", "count": 5, "window_m": 5},
        "severity": "critical",
        "cooldown_s": 300,
    },
    {
        "name": "High CPU usage",
        "type": "metric",
        "config": {"metric_name": "cpu.usage_percent", "operator": ">", "threshold": 85, "window_m": 5, "aggregation": "avg"},
        "severity": "warning",
        "cooldown_s": 600,
    },
    {
        "name": "Dead host detected",
        "type": "host",
        "config": {},
        "severity": "critical",
        "cooldown_s": 120,
    },
    {
        "name": "Auth lockouts",
        "type": "log",
        "config": {"level": "ERROR", "q": "account locked", "count": 3, "window_m": 10},
        "severity": "warning",
        "cooldown_s": 600,
    },
]

shutdown_event = threading.Event()


# ── Alert rule setup ───────────────────────────────────────────────────────────

def setup_alert_rules(client: LogWatchClient) -> None:
    """Create demo alert rules if they don't already exist."""
    try:
        existing = {r.name for r in client.list_alert_rules()}
    except LogWatchError as e:
        print(f"[demo] Could not fetch alert rules: {e}")
        return

    for rule in DEMO_ALERT_RULES:
        if rule["name"] in existing:
            print(f"[demo] Alert rule already exists: {rule['name']}")
            continue
        try:
            created = client.create_alert_rule(
                name=rule["name"],
                type=rule["type"],
                config=rule["config"],
                severity=rule["severity"],
                cooldown_s=rule["cooldown_s"],
            )
            print(f"[demo] Created alert rule: {created.name} ({created.id[:8]}…)")
        except LogWatchError as e:
            print(f"[demo] Could not create rule '{rule['name']}': {e}")


# ── Log generation ─────────────────────────────────────────────────────────────

def now_iso() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds").replace("+00:00", "Z")


def make_request_log(host_name: str) -> dict:
    method, path, base_status, _ = random.choices(HTTP_PATHS, weights=[w for *_, w in HTTP_PATHS])[0]
    path = path.replace("{id}", str(random.randint(1000, 9999)))
    ms = int(random.lognormvariate(4.0, 0.8))
    ms = min(ms, 8000)
    user_id = random.randint(1000, 99999)
    req_id = f"req-{random.randint(100000, 999999)}"

    status = base_status
    level = "INFO"
    extra = ""

    if ms > 1000:
        level = "WARN"
        extra = " [SLOW]"

    if random.random() < 0.03:
        status = random.choice([500, 502, 503])
        level = "ERROR"
        extra = " upstream_error=true"
    elif random.random() < 0.02:
        status = random.choice([400, 401, 403, 404, 429])
        level = "WARN"

    service = random.choice(["api-gateway", "user-service", "order-service"])
    message = f"{method} {path} {status} {ms}ms user_id={user_id} req_id={req_id}{extra}"

    return {
        "ts": now_iso(),
        "level": level,
        "source": service,
        "message": message,
        "parsed": {"method": method, "path": path, "status": status, "duration_ms": ms, "user_id": user_id},
        "tags": {"service": service, "env": "production"},
    }


def make_db_log(host_name: str) -> dict:
    op, table, clause, _ = random.choices(DB_QUERIES, weights=[w for *_, w in DB_QUERIES])[0]
    ms = int(random.lognormvariate(3.5, 0.9))
    ms = min(ms, 5000)
    rows = random.randint(0, 200) if op == "SELECT" else 1
    query_id = f"q{random.randint(10000, 99999)}"

    level = "DEBUG"
    if ms > 500:
        level = "WARN"
    if ms > 2000:
        level = "ERROR"

    message = f"{op} {table} {clause} rows={rows} {ms}ms query_id={query_id}"
    if level == "WARN":
        message = f"Slow query: {message}"
    elif level == "ERROR":
        message = f"Query timeout: {message}"

    service = random.choice(["order-service", "user-service", "inventory-service"])
    return {
        "ts": now_iso(),
        "level": level,
        "source": service,
        "message": message,
        "parsed": {"op": op, "table": table, "duration_ms": ms, "rows": rows},
        "tags": {"service": service, "component": "db", "env": "production"},
    }


def make_auth_log(host_name: str) -> dict:
    scenarios = [
        ("INFO",  "Login successful",       {"event": "login_ok"}),
        ("INFO",  "Login successful",       {"event": "login_ok"}),
        ("INFO",  "Login successful",       {"event": "login_ok"}),
        ("INFO",  "Token refreshed",        {"event": "token_refresh"}),
        ("WARN",  "Failed login attempt",   {"event": "login_fail"}),
        ("WARN",  "Failed login attempt",   {"event": "login_fail"}),
        ("ERROR", "Too many login attempts — account locked", {"event": "lockout"}),
        ("WARN",  "Login from new IP address", {"event": "new_ip"}),
    ]
    level, event, parsed = random.choice(scenarios)
    user_id = random.randint(1000, 99999)
    ip = f"{random.randint(1,254)}.{random.randint(1,254)}.{random.randint(1,254)}.{random.randint(1,254)}"
    message = f"{event} user_id={user_id} ip={ip}"

    return {
        "ts": now_iso(),
        "level": level,
        "source": "user-service",
        "message": message,
        "parsed": {**parsed, "user_id": user_id, "ip": ip},
        "tags": {"service": "user-service", "component": "auth", "env": "production"},
    }


def make_payment_log(host_name: str) -> dict:
    user_id = random.randint(1000, 99999)
    amount = round(random.uniform(5.99, 299.99), 2)
    order_id = f"ORD-{random.randint(10000, 99999)}"

    r = random.random()
    if r < 0.80:
        level = "INFO"
        message = f"Payment successful order_id={order_id} amount={amount} user_id={user_id} provider=stripe"
        parsed = {"event": "payment_ok", "order_id": order_id, "amount": amount, "user_id": user_id}
    elif r < 0.93:
        error = random.choice(PAYMENT_ERRORS)
        level = "WARN"
        message = f"Payment declined order_id={order_id} reason={error} amount={amount} user_id={user_id}"
        parsed = {"event": "payment_declined", "reason": error, "amount": amount}
    else:
        level = "ERROR"
        message = f"Payment gateway error order_id={order_id} provider=stripe amount={amount} retry=true"
        parsed = {"event": "payment_error", "order_id": order_id, "amount": amount}

    return {
        "ts": now_iso(),
        "level": level,
        "source": "payment-service",
        "message": message,
        "parsed": parsed,
        "tags": {"service": "payment-service", "env": "production"},
    }


def make_worker_log(host_name: str) -> dict:
    job = random.choice(JOB_TYPES)
    job_id = f"job-{random.randint(100000, 999999)}"
    ms = int(random.lognormvariate(5.5, 0.7))
    ms = min(ms, 30000)
    queue_depth = random.randint(0, 150)
    worker_svc = random.choice(WORKER_SERVICES)

    r = random.random()
    if r < 0.88:
        level = "INFO"
        message = f"Job completed job={job} job_id={job_id} duration={ms}ms queue_depth={queue_depth}"
    elif r < 0.96:
        level = "WARN"
        message = f"Job slow job={job} job_id={job_id} duration={ms}ms queue_depth={queue_depth} threshold=10000ms"
    else:
        level = "ERROR"
        message = f"Job failed job={job} job_id={job_id} duration={ms}ms error=timeout retrying=true"

    return {
        "ts": now_iso(),
        "level": level,
        "source": worker_svc,
        "message": message,
        "parsed": {"job": job, "job_id": job_id, "duration_ms": ms, "queue_depth": queue_depth},
        "tags": {"service": worker_svc, "component": "worker", "env": "production"},
    }


def make_system_log(host_name: str) -> dict:
    scenarios = [
        ("DEBUG", "GC pause 12ms heap_used=142MB heap_total=256MB"),
        ("DEBUG", "Cache hit ratio=0.94 keys=18432 evictions=12"),
        ("INFO",  "Health check passed latency=2ms"),
        ("INFO",  f"Config reloaded version={random.randint(10,99)}"),
        ("WARN",  f"Memory usage high rss={random.randint(400,700)}MB threshold=512MB"),
        ("WARN",  f"Connection pool near limit active={random.randint(90,99)}/100"),
        ("ERROR", "Redis connection lost — retrying in 2s"),
        ("INFO",  f"Deployment complete version=v1.{random.randint(0,9)}.{random.randint(0,20)}"),
    ]
    level, msg = random.choice(scenarios)
    service = random.choice(SERVICES)

    return {
        "ts": now_iso(),
        "level": level,
        "source": service,
        "message": msg,
        "parsed": {},
        "tags": {"service": service, "component": "system", "env": "production"},
    }


LOG_GENERATORS = [
    (make_request_log, 40),
    (make_db_log,      25),
    (make_payment_log, 10),
    (make_auth_log,     8),
    (make_worker_log,  12),
    (make_system_log,   5),
]
GEN_WEIGHTS = [w for _, w in LOG_GENERATORS]
GEN_FUNCS   = [f for f, _ in LOG_GENERATORS]


def generate_log(host_name: str) -> dict:
    fn = random.choices(GEN_FUNCS, weights=GEN_WEIGHTS)[0]
    return fn(host_name)


# ── Metrics generation ─────────────────────────────────────────────────────────

class HostMetricsState:
    """Tracks per-host metric state so values drift realistically over time."""

    def __init__(self, name: str):
        self.name = name
        self.t0 = time.time()
        is_worker = "worker" in name
        self.cpu_base = 8.0 if is_worker else 25.0
        self.mem_base_gb = 2.0 if is_worker else 4.0
        self.mem_total_gb = 8.0
        self.disk_used_gb = random.uniform(20, 60)
        self.disk_total_gb = 200.0
        self.net_bytes_sent = random.randint(0, 100_000_000)
        self.net_bytes_recv = random.randint(0, 200_000_000)
        self._incident = False
        self._incident_end = 0.0

    def _wave(self, period_s: float, amplitude: float) -> float:
        t = time.time() - self.t0
        return amplitude * math.sin(2 * math.pi * t / period_s)

    def sample(self) -> list:
        now = time.time()

        if not self._incident and random.random() < 0.003:
            self._incident = True
            self._incident_end = now + random.uniform(30, 90)
        if self._incident and now > self._incident_end:
            self._incident = False

        incident_cpu = random.uniform(40, 75) if self._incident else 0
        incident_mem = random.uniform(0.5, 1.5) if self._incident else 0

        cpu = (
            self.cpu_base
            + self._wave(3600, 15)
            + self._wave(120, 8)
            + random.gauss(0, 3)
            + incident_cpu
        )
        cpu = max(0.5, min(99.9, cpu))
        cores = [max(0.1, min(99.9, cpu + random.gauss(0, 5))) for _ in range(4)]

        mem_used_gb = (
            self.mem_base_gb
            + self._wave(1800, 0.5)
            + random.gauss(0, 0.1)
            + incident_mem
        )
        mem_used_gb = max(0.5, min(self.mem_total_gb - 0.2, mem_used_gb))
        mem_pct = 100 * mem_used_gb / self.mem_total_gb

        self.disk_used_gb += random.uniform(0, 0.005)
        disk_pct = 100 * self.disk_used_gb / self.disk_total_gb

        net_bw = random.uniform(500_000, 5_000_000) * (1 + incident_cpu / 50)
        self.net_bytes_sent += int(net_bw * 0.4)
        self.net_bytes_recv += int(net_bw)

        load1 = cpu / 25 + random.gauss(0, 0.1)
        load1 = max(0.0, load1)
        load5 = load1 * 0.9 + random.gauss(0, 0.05)

        return [
            {"name": "cpu.usage_percent",      "value": round(cpu, 2)},
            {"name": "cpu.core_usage_percent",  "value": round(cores[0], 2), "tags": {"core": "0"}},
            {"name": "cpu.core_usage_percent",  "value": round(cores[1], 2), "tags": {"core": "1"}},
            {"name": "cpu.core_usage_percent",  "value": round(cores[2], 2), "tags": {"core": "2"}},
            {"name": "cpu.core_usage_percent",  "value": round(cores[3], 2), "tags": {"core": "3"}},
            {"name": "mem.usage_percent",       "value": round(mem_pct, 2)},
            {"name": "mem.used_bytes",          "value": round(mem_used_gb * 1e9)},
            {"name": "mem.total_bytes",         "value": round(self.mem_total_gb * 1e9)},
            {"name": "mem.free_bytes",          "value": round((self.mem_total_gb - mem_used_gb) * 1e9)},
            {"name": "mem.swap_usage_percent",  "value": round(random.uniform(0, 5), 2)},
            {"name": "disk.usage_percent",      "value": round(disk_pct, 2),
             "tags": {"mount": "/", "device": "sda1"}},
            {"name": "disk.used_bytes",         "value": round(self.disk_used_gb * 1e9),
             "tags": {"mount": "/", "device": "sda1"}},
            {"name": "disk.free_bytes",         "value": round((self.disk_total_gb - self.disk_used_gb) * 1e9),
             "tags": {"mount": "/", "device": "sda1"}},
            {"name": "disk.read_bytes",         "value": random.randint(0, 5_000_000),
             "tags": {"device": "sda"}},
            {"name": "disk.write_bytes",        "value": random.randint(0, 8_000_000),
             "tags": {"device": "sda"}},
            {"name": "net.bytes_sent",          "value": self.net_bytes_sent,
             "tags": {"interface": "eth0"}},
            {"name": "net.bytes_recv",          "value": self.net_bytes_recv,
             "tags": {"interface": "eth0"}},
            {"name": "net.packets_sent",        "value": random.randint(500, 5000),
             "tags": {"interface": "eth0"}},
            {"name": "net.packets_recv",        "value": random.randint(800, 8000),
             "tags": {"interface": "eth0"}},
            {"name": "load.1m",                 "value": round(max(0.0, load1), 2)},
            {"name": "load.5m",                 "value": round(max(0.0, load5), 2)},
            {"name": "load.15m",                "value": round(max(0.0, load5 * 0.85), 2)},
            {"name": "process.count",           "value": random.randint(120, 200)},
            {"name": "process.zombie_count",    "value": random.choice([0, 0, 0, 1])},
        ]


# ── Health checks generation ───────────────────────────────────────────────────

def make_checks(host_name: str) -> list:
    is_worker = "worker" in host_name
    checks = []

    api_ms = int(random.lognormvariate(2.5, 0.4))
    checks.append({
        "name": "API health",
        "status": "fail" if random.random() < 0.02 else "ok",
        "duration_ms": min(api_ms, 500),
        "message": "HTTP 200" if random.random() > 0.02 else "connection refused",
    })

    pg_ms = int(random.lognormvariate(2.0, 0.5))
    checks.append({
        "name": "PostgreSQL",
        "status": "ok" if random.random() > 0.01 else "fail",
        "duration_ms": min(pg_ms, 200),
        "message": "tcp connected to localhost:5432" if random.random() > 0.01 else "connection timeout",
    })

    redis_ms = int(random.lognormvariate(1.5, 0.3))
    checks.append({
        "name": "Redis",
        "status": "ok" if random.random() > 0.01 else "warn",
        "duration_ms": min(redis_ms, 100),
        "message": "tcp connected to localhost:6379",
    })

    if not is_worker:
        nginx_ms = int(random.lognormvariate(2.0, 0.3))
        checks.append({
            "name": "Nginx",
            "status": "ok",
            "duration_ms": min(nginx_ms, 100),
            "message": "HTTP 200",
        })
        ssl_ok = random.random() > 0.05
        checks.append({
            "name": "SSL cert",
            "status": "ok" if ssl_ok else "warn",
            "duration_ms": int(random.uniform(5, 20)),
            "message": "cert valid, expires in 42 days" if ssl_ok else "cert expires in 6 days",
        })
    else:
        ch_ms = int(random.lognormvariate(3.0, 0.5))
        checks.append({
            "name": "ClickHouse",
            "status": "ok" if random.random() > 0.02 else "fail",
            "duration_ms": min(ch_ms, 300),
            "message": "tcp connected to clickhouse:9000",
        })

    return checks


# ── Host runner ────────────────────────────────────────────────────────────────

def run_host(agent: AgentClient, rate: float):
    """Generate and send logs, metrics, and checks for one host indefinitely."""
    name = agent.host_name
    batch_size    = max(1, int(rate * 2))
    sleep_between = batch_size / rate

    last_heartbeat = 0.0
    last_metrics   = 0.0
    last_checks    = 0.0

    metrics_state = HostMetricsState(name)

    print(f"[demo] {name}: logs={rate:.1f}/s  metrics=every 10s  checks=every 30s")

    while not shutdown_event.is_set():
        now = time.time()

        # ── Heartbeat every 30s ──
        if now - last_heartbeat > 30:
            try:
                agent.heartbeat()
                last_heartbeat = now
            except LogWatchError as e:
                print(f"[demo] {name} heartbeat error: {e}")

        # ── Metrics every 10s ──
        if now - last_metrics >= 10:
            try:
                agent.ingest_metrics(metrics_state.sample())
                last_metrics = now
            except LogWatchError as e:
                print(f"[demo] {name} metrics error: {e}")

        # ── Checks every 30s ──
        if now - last_checks >= 30:
            try:
                agent.ingest_checks(make_checks(name))
                last_checks = now
            except LogWatchError as e:
                print(f"[demo] {name} checks error: {e}")

        # ── Log batch ──
        batch = [generate_log(name) for _ in range(batch_size)]

        # Occasional payment error burst (triggers the "Payment service errors" alert)
        if random.random() < 0.02:
            batch.extend([
                {
                    "ts": now_iso(),
                    "level": "ERROR",
                    "source": "payment-service",
                    "message": f"Stripe API timeout — circuit breaker open after {random.randint(3,10)} failures",
                    "parsed": {"event": "circuit_breaker_open", "failures": random.randint(3, 10)},
                    "tags": {"service": "payment-service", "alert": "true", "env": "production"},
                },
                {
                    "ts": now_iso(),
                    "level": "FATAL",
                    "source": "payment-service",
                    "message": "Payment service degraded — all transactions failing, ops notified",
                    "parsed": {"event": "service_degraded"},
                    "tags": {"service": "payment-service", "alert": "true", "env": "production"},
                },
            ])

        try:
            agent.ingest_logs(batch)
        except LogWatchError as e:
            print(f"[demo] {name} ingest error: {e}")

        shutdown_event.wait(sleep_between)

    print(f"[demo] {name}: stopped")


# ── Main ───────────────────────────────────────────────────────────────────────

def main():
    parser = argparse.ArgumentParser(description="LogWatch demo log + metrics + checks generator")
    parser.add_argument("--server",   default="http://logwatch:4433", help="LogWatch server URL")
    parser.add_argument("--rate",     type=float, default=3.0, help="Logs per second per host")
    parser.add_argument("--email",    default="admin@logwatch.local", help="Dashboard user email")
    parser.add_argument("--password", default="changeme", help="Dashboard user password")
    args = parser.parse_args()

    print(f"[demo] LogWatch demo starting — server={args.server} rate={args.rate}/s per host")

    signal.signal(signal.SIGINT,  lambda *_: (shutdown_event.set(), print("\n[demo] Shutting down...")))
    signal.signal(signal.SIGTERM, lambda *_: shutdown_event.set())

    # ── Register all agent hosts ──────────────────────────────────────────────
    agents: list[AgentClient] = []
    print(f"[demo] Registering {len(HOSTS)} demo hosts...")
    for host_cfg in HOSTS:
        agent = AgentClient(
            base_url=args.server,
            token=host_cfg["token"],
            host_name=host_cfg["name"],
            tags=host_cfg["tags"],
        )
        for attempt in range(1, 11):
            try:
                host_id = agent.register()
                print(f"[demo] Registered {host_cfg['name']} → host_id={host_id[:8]}…")
                break
            except LogWatchError as e:
                print(f"[demo] Register {host_cfg['name']} attempt {attempt}/10 failed: {e}")
                if shutdown_event.is_set():
                    sys.exit(0)
                time.sleep(5)
        else:
            print(f"[demo] Failed to register {host_cfg['name']} — exiting")
            sys.exit(1)
        agents.append(agent)

    # ── Set up demo alert rules via dashboard client ──────────────────────────
    print(f"[demo] Connecting as dashboard user to set up alert rules...")
    try:
        dashboard = LogWatchClient(args.server, args.email, args.password)
        setup_alert_rules(dashboard)
        dashboard.close()
    except LogWatchError as e:
        print(f"[demo] Could not connect as dashboard user: {e}")
        print(f"[demo] Alert rules not created — continuing anyway")

    # ── Start host threads ────────────────────────────────────────────────────
    print(f"[demo] All hosts registered. Streaming logs + metrics + checks... (Ctrl+C to stop)\n")
    threads = [
        threading.Thread(target=run_host, args=(agent, args.rate), daemon=True)
        for agent in agents
    ]
    for t in threads:
        t.start()

    shutdown_event.wait()
    for t in threads:
        t.join(timeout=5)
    for agent in agents:
        agent.close()

    print("[demo] Done.")


if __name__ == "__main__":
    main()
