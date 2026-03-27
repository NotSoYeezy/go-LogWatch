-- Hosts / agents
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

-- Users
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

-- API Tokens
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

-- Alert Rules
CREATE TABLE IF NOT EXISTS alert_rules (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name       TEXT NOT NULL,
  type       TEXT NOT NULL,
  config     JSONB NOT NULL,
  severity   TEXT NOT NULL DEFAULT 'warning',
  cooldown_s INT DEFAULT 900,
  enabled    BOOLEAN DEFAULT TRUE,
  created_by UUID REFERENCES users(id),
  created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Active Alerts
CREATE TABLE IF NOT EXISTS alerts (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  rule_id     UUID REFERENCES alert_rules(id),
  status      TEXT DEFAULT 'firing',
  started_at  TIMESTAMPTZ DEFAULT NOW(),
  resolved_at TIMESTAMPTZ,
  details     JSONB
);

-- Dashboards
CREATE TABLE IF NOT EXISTS dashboards (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name       TEXT NOT NULL,
  slug       TEXT UNIQUE,
  config     JSONB NOT NULL DEFAULT '{}',
  owner_id   UUID REFERENCES users(id),
  is_public  BOOLEAN DEFAULT FALSE,
  created_at TIMESTAMPTZ DEFAULT NOW(),
  updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Events
CREATE TABLE IF NOT EXISTS events (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  host_id     UUID REFERENCES hosts(id),
  type        TEXT NOT NULL,
  title       TEXT NOT NULL,
  description TEXT,
  tags        JSONB DEFAULT '{}',
  ts          TIMESTAMPTZ DEFAULT NOW()
);

-- Audit Log
CREATE TABLE IF NOT EXISTS audit_log (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    UUID REFERENCES users(id),
  action     TEXT NOT NULL,
  resource   TEXT,
  details    JSONB,
  ip         INET,
  ts         TIMESTAMPTZ DEFAULT NOW()
);

-- Migration tracking
CREATE TABLE IF NOT EXISTS schema_migrations (
  version    TEXT PRIMARY KEY,
  applied_at TIMESTAMPTZ DEFAULT NOW()
);
