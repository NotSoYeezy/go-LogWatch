"""
LogWatch Demo App
Simulates a multi-service e-commerce platform generating realistic logs.
"""

import argparse
import json
import random
import signal
import sys
import threading
import time
from datetime import datetime, timezone
from typing import Optional
import urllib.request
import urllib.error

# ── Configuration ─────────────────────────────────────────────────────────────

HOSTS = [
    {"name": "demo-web-01",    "token": "demo-token-web-01",    "tags": {"env": "production", "role": "web"}},
    {"name": "demo-web-02",    "token": "demo-token-web-02",    "tags": {"env": "production", "role": "web"}},
    {"name": "demo-worker-01", "token": "demo-token-worker-01", "tags": {"env": "production", "role": "worker"}},
]

SERVICES = ["api-gateway", "order-service", "user-service", "payment-service", "inventory-service"]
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

shutdown_event = threading.Event()


# ── HTTP helpers ───────────────────────────────────────────────────────────────

def http_post(url: str, payload: dict, token: Optional[str] = None) -> dict:
    data = json.dumps(payload).encode()
    req = urllib.request.Request(url, data=data, method="POST")
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", f"Bearer {token}")
    with urllib.request.urlopen(req, timeout=10) as resp:
        return json.loads(resp.read())


def http_get(url: str, token: str) -> None:
    req = urllib.request.Request(url, method="GET")
    req.add_header("Authorization", f"Bearer {token}")
    with urllib.request.urlopen(req, timeout=10):
        pass


# ── Registration ───────────────────────────────────────────────────────────────

def register_host(server: str, host: dict) -> bool:
    url = f"{server}/api/v1/agent/register"
    for attempt in range(1, 11):
        try:
            resp = http_post(url, {
                "name":  host["name"],
                "token": host["token"],
                "tags":  host["tags"],
            })
            print(f"[demo] Registered {host['name']} → host_id={resp.get('host_id', '?')}")
            return True
        except Exception as e:
            print(f"[demo] Register {host['name']} attempt {attempt}/10 failed: {e}")
            if shutdown_event.is_set():
                return False
            time.sleep(5)
    return False


# ── Log generation ─────────────────────────────────────────────────────────────

def now_iso() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds").replace("+00:00", "Z")


def make_request_log(host_name: str) -> dict:
    method, path, base_status, _ = random.choices(HTTP_PATHS, weights=[w for *_, w in HTTP_PATHS])[0]
    path = path.replace("{id}", str(random.randint(1000, 9999)))
    ms = int(random.lognormvariate(4.0, 0.8))  # mostly 20–300ms, occasional spikes
    ms = min(ms, 8000)
    user_id = random.randint(1000, 99999)
    req_id = f"req-{random.randint(100000, 999999)}"

    # Occasionally return errors
    status = base_status
    level = "INFO"
    extra = ""

    if ms > 1000:
        level = "WARN"
        extra = f" [SLOW]"

    if random.random() < 0.03:  # 3% 5xx errors
        status = random.choice([500, 502, 503])
        level = "ERROR"
        extra = " upstream_error=true"
    elif random.random() < 0.02:  # 2% 4xx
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
    if r < 0.80:  # 80% success
        level = "INFO"
        message = f"Payment successful order_id={order_id} amount={amount} user_id={user_id} provider=stripe"
        parsed = {"event": "payment_ok", "order_id": order_id, "amount": amount, "user_id": user_id}
    elif r < 0.93:  # 13% soft failure
        error = random.choice(PAYMENT_ERRORS)
        level = "WARN"
        message = f"Payment declined order_id={order_id} reason={error} amount={amount} user_id={user_id}"
        parsed = {"event": "payment_declined", "reason": error, "amount": amount}
    else:  # 7% hard error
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


# ── Host runner ────────────────────────────────────────────────────────────────

def run_host(server: str, host: dict, rate: float):
    """Generate and send logs for one host indefinitely."""
    name  = host["name"]
    token = host["token"]
    ingest_url   = f"{server}/api/v1/ingest/logs"
    heartbeat_url = f"{server}/api/v1/agent/heartbeat"

    batch_size    = max(1, int(rate * 2))   # ~2s worth of logs per batch
    sleep_between = batch_size / rate        # seconds between flushes

    last_heartbeat = 0.0

    print(f"[demo] {name}: generating {rate:.1f} logs/s in batches of {batch_size}")

    while not shutdown_event.is_set():
        # Heartbeat every 30s
        now = time.time()
        if now - last_heartbeat > 30:
            try:
                http_get(heartbeat_url, token)
                last_heartbeat = now
            except Exception as e:
                print(f"[demo] {name} heartbeat error: {e}")

        # Build batch
        batch = [generate_log(name) for _ in range(batch_size)]

        # Occasional error burst (simulates an incident)
        if random.random() < 0.02:
            burst = [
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
            ]
            batch.extend(burst)

        try:
            http_post(ingest_url, {"host": name, "batch": batch}, token)
        except Exception as e:
            print(f"[demo] {name} ingest error: {e}")

        shutdown_event.wait(sleep_between)

    print(f"[demo] {name}: stopped")


# ── Main ───────────────────────────────────────────────────────────────────────

def main():
    parser = argparse.ArgumentParser(description="LogWatch demo log generator")
    parser.add_argument("--server", default="http://logwatch:4433", help="LogWatch server URL")
    parser.add_argument("--rate",   type=float, default=3.0, help="Logs per second per host")
    args = parser.parse_args()

    print(f"[demo] LogWatch demo starting — server={args.server} rate={args.rate}/s per host")
    print(f"[demo] Registering {len(HOSTS)} demo hosts...")

    signal.signal(signal.SIGINT,  lambda *_: (shutdown_event.set(), print("\n[demo] Shutting down...")))
    signal.signal(signal.SIGTERM, lambda *_: (shutdown_event.set()))

    # Register all hosts (retry until server is up)
    for host in HOSTS:
        if not register_host(args.server, host):
            print(f"[demo] Failed to register {host['name']} — exiting")
            sys.exit(1)

    print(f"[demo] All hosts registered. Streaming logs... (Ctrl+C to stop)\n")

    threads = [
        threading.Thread(target=run_host, args=(args.server, host, args.rate), daemon=True)
        for host in HOSTS
    ]
    for t in threads:
        t.start()

    shutdown_event.wait()
    for t in threads:
        t.join(timeout=5)

    print("[demo] Done.")


if __name__ == "__main__":
    main()
