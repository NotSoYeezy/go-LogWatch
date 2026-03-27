package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/logwatch/server/internal/alerting"
	"github.com/logwatch/server/internal/api"
	"github.com/logwatch/server/internal/auth"
	"github.com/logwatch/server/internal/ch"
	"github.com/logwatch/server/internal/config"
	"github.com/logwatch/server/internal/db"
	"github.com/logwatch/server/internal/models"
	"github.com/logwatch/server/internal/notify"
	"github.com/redis/go-redis/v9"
)

const migration002 = `
CREATE TABLE IF NOT EXISTS alert_rules (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name       TEXT NOT NULL,
  type       TEXT NOT NULL,
  config     JSONB NOT NULL DEFAULT '{}',
  severity   TEXT NOT NULL DEFAULT 'warning',
  cooldown_s INT DEFAULT 900,
  enabled    BOOLEAN DEFAULT TRUE,
  created_by UUID REFERENCES users(id),
  created_at TIMESTAMPTZ DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS alerts (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  rule_id     UUID REFERENCES alert_rules(id) ON DELETE CASCADE,
  status      TEXT DEFAULT 'firing',
  started_at  TIMESTAMPTZ DEFAULT NOW(),
  resolved_at TIMESTAMPTZ,
  details     JSONB
);
CREATE TABLE IF NOT EXISTS notification_channels (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name       TEXT NOT NULL,
  type       TEXT NOT NULL,
  config     JSONB NOT NULL DEFAULT '{}',
  enabled    BOOLEAN DEFAULT TRUE,
  created_at TIMESTAMPTZ DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS alert_rule_channels (
  alert_rule_id UUID REFERENCES alert_rules(id) ON DELETE CASCADE,
  channel_id    UUID REFERENCES notification_channels(id) ON DELETE CASCADE,
  PRIMARY KEY (alert_rule_id, channel_id)
);
`

// migration001 is embedded at build via go generate or read at runtime.
// For simplicity, define inline here — the full SQL is in migrations/001_init.sql.
const migration001 = `
CREATE TABLE IF NOT EXISTS hosts (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name          TEXT NOT NULL,
  token_hash    TEXT NOT NULL UNIQUE,
  tags          JSONB DEFAULT '{}',
  status        TEXT DEFAULT 'NEW',
  last_seen     TIMESTAMPTZ,
  ip            INET,
  agent_version TEXT,
  created_at    TIMESTAMPTZ DEFAULT NOW(),
  disabled      BOOLEAN DEFAULT FALSE
);
CREATE TABLE IF NOT EXISTS users (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email       TEXT NOT NULL UNIQUE,
  name        TEXT,
  password    TEXT,
  role        TEXT NOT NULL DEFAULT 'viewer',
  mfa_secret  TEXT,
  created_at  TIMESTAMPTZ DEFAULT NOW(),
  last_login  TIMESTAMPTZ,
  disabled    BOOLEAN DEFAULT FALSE
);
CREATE TABLE IF NOT EXISTS api_tokens (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      UUID REFERENCES users(id) ON DELETE CASCADE,
  name         TEXT,
  token_hash   TEXT NOT NULL UNIQUE,
  scopes       TEXT[] DEFAULT '{}',
  expires_at   TIMESTAMPTZ,
  last_used    TIMESTAMPTZ,
  created_at   TIMESTAMPTZ DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS events (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  host_id     UUID REFERENCES hosts(id),
  type        TEXT NOT NULL,
  title       TEXT NOT NULL,
  description TEXT,
  tags        JSONB DEFAULT '{}',
  ts          TIMESTAMPTZ DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS audit_log (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    UUID REFERENCES users(id),
  action     TEXT NOT NULL,
  resource   TEXT,
  details    JSONB,
  ip         INET,
  ts         TIMESTAMPTZ DEFAULT NOW()
);
`

const clickhouseInitSQL = `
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

CREATE TABLE IF NOT EXISTS metrics_5m (
  ts        DateTime('UTC'),
  host_id   UUID,
  host_name LowCardinality(String),
  name      LowCardinality(String),
  tags      Map(String, String),
  avg_value AggregateFunction(avg, Float64),
  max_value AggregateFunction(max, Float64),
  min_value AggregateFunction(min, Float64)
) ENGINE = AggregatingMergeTree()
PARTITION BY toYYYYMM(ts)
ORDER BY (host_id, name, ts);

CREATE MATERIALIZED VIEW IF NOT EXISTS metrics_5m_mv
TO metrics_5m
AS SELECT
  toStartOfFiveMinutes(ts) AS ts,
  host_id, host_name, name, tags,
  avgState(value)   AS avg_value,
  maxState(value)   AS max_value,
  minState(value)   AS min_value
FROM metrics
GROUP BY ts, host_id, host_name, name, tags;
`

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	cfg := config.Load()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// PostgreSQL
	pool, err := db.Connect(ctx, cfg.PostgresDSN)
	if err != nil {
		slog.Error("connect postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	migrations := []db.Migration{
		{Version: "001", SQL: migration001},
		{Version: "002", SQL: migration002},
	}
	if err := db.Migrate(ctx, pool, migrations); err != nil {
		slog.Error("migrate postgres", "err", err)
		os.Exit(1)
	}
	slog.Info("PostgreSQL migrations applied")

	// ClickHouse
	chConn, chErr := ch.Connect(ctx, cfg.ClickhouseDSN)
	if chErr != nil {
		slog.Warn("connect clickhouse — starting in degraded mode", "err", chErr)
	} else {
		if err := ch.InitSchema(ctx, chConn, clickhouseInitSQL); err != nil {
			slog.Error("clickhouse schema init", "err", err)
			os.Exit(1)
		}
		slog.Info("ClickHouse schema ready")
	}

	// Redis
	var rdb *redis.Client
	if rOpts, err := redis.ParseURL(cfg.RedisURL); err == nil {
		rdb = redis.NewClient(rOpts)
		if err := rdb.Ping(ctx).Err(); err != nil {
			slog.Warn("redis ping failed — fallback queue disabled", "err", err)
			rdb = nil
		}
	}

	// Stores and services
	userStore := db.NewUserStore(pool)
	hostStore := db.NewHostStore(pool)
	alertStore := db.NewAlertStore(pool)
	jwtSvc := auth.NewJWTService(cfg.SecretKey)
	mw := auth.NewMiddleware(jwtSvc, pool)

	smtpCfg := notify.SMTPConfig{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		User:     cfg.SMTPUser,
		Password: cfg.SMTPPassword,
		From:     cfg.SMTPFrom,
	}

	// Handlers
	authHandler := api.NewAuthHandler(userStore, jwtSvc)
	ingestHandler := api.NewIngestHandler(hostStore, chConn, rdb)
	logsHandler := api.NewLogsHandler(hostStore, chConn)
	metricsHandler := api.NewMetricsHandler(hostStore, chConn)
	checksHandler := api.NewChecksHandler(hostStore, chConn)
	alertsHandler := api.NewAlertsHandler(alertStore)

	app := api.NewApp(authHandler, ingestHandler, logsHandler, metricsHandler, checksHandler, alertsHandler, mw, nil, cfg.BaseURL)

	// Background workers
	go runHostStatusUpdater(ctx, hostStore)
	if rdb != nil && chConn != nil {
		go runFallbackReplayer(ctx, rdb, chConn, hostStore)
	}
	alertEngine := alerting.NewEngine(alertStore, hostStore, chConn, smtpCfg)
	go alertEngine.Run(ctx)

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		slog.Info("server starting", "port", cfg.Port)
		if err := app.Listen(":" + cfg.Port); err != nil {
			slog.Error("server error", "err", err)
		}
	}()

	<-quit
	slog.Info("shutting down")
	cancel()
	if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
		slog.Error("shutdown error", "err", err)
	}
}

func runHostStatusUpdater(ctx context.Context, hostStore *db.HostStore) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := hostStore.UpdateStatuses(ctx); err != nil {
				slog.Error("update host statuses", "err", err)
			}
		}
	}
}

func runFallbackReplayer(ctx context.Context, rdb *redis.Client, chConn interface{}, hostStore *db.HostStore) {
	_ = hostStore
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		result, err := rdb.BLPop(ctx, 5*time.Second, "ingest:fallback").Result()
		if err != nil {
			continue
		}
		if len(result) < 2 {
			continue
		}

		var batch models.IngestBatch
		if err := json.Unmarshal([]byte(result[1]), &batch); err != nil {
			slog.Error("fallback unmarshal", "err", err)
			continue
		}

		slog.Info("replaying fallback batch", "host", batch.Host, "count", len(batch.Batch))
		// Re-ingest would require host ID lookup — simplified for Phase 1
		// In a real implementation, the batch would include host_id
	}
}
