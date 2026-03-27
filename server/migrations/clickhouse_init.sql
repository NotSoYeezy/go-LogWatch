CREATE TABLE IF NOT EXISTS logs (
  ts        DateTime64(3, 'UTC'),
  host_id   UUID,
  host_name LowCardinality(String),
  level     LowCardinality(String),
  source    String,
  message   String,
  parsed    String,
  tags      Map(String, String),
  INDEX msg_idx message TYPE tokenbf_v1(32768, 3, 0) GRANULARITY 4
) ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(ts)
ORDER BY (host_id, ts)
TTL toDateTime(ts) + INTERVAL 30 DAY;

CREATE TABLE IF NOT EXISTS metrics (
  ts        DateTime64(3, 'UTC'),
  host_id   UUID,
  host_name LowCardinality(String),
  name      LowCardinality(String),
  value     Float64,
  tags      Map(String, String)
) ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(ts)
ORDER BY (host_id, name, ts)
TTL toDateTime(ts) + INTERVAL 7 DAY;

CREATE TABLE IF NOT EXISTS check_results (
  ts          DateTime64(3, 'UTC'),
  host_id     UUID,
  check_name  LowCardinality(String),
  status      LowCardinality(String),
  duration_ms UInt32,
  message     String
) ENGINE = MergeTree()
PARTITION BY toYYYYMM(ts)
ORDER BY (host_id, check_name, ts)
TTL toDateTime(ts) + INTERVAL 90 DAY;
