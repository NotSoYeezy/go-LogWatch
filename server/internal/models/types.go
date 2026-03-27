package models

import (
	"encoding/json"
	"time"
)

type LogEntry struct {
	Ts       time.Time         `json:"ts"`
	HostID   string            `json:"host_id"`
	HostName string            `json:"host_name"`
	Level    string            `json:"level"`
	Source   string            `json:"source"`
	Message  string            `json:"message"`
	Parsed   string            `json:"parsed"`
	Tags     map[string]string `json:"tags"`
}

type RawLogEntry struct {
	Ts      time.Time         `json:"ts"`
	Level   string            `json:"level"`
	Source  string            `json:"source"`
	Message string            `json:"message"`
	Parsed  map[string]any    `json:"parsed"`
	Tags    map[string]string `json:"tags"`
}

type IngestBatch struct {
	Host  string        `json:"host"`
	Batch []RawLogEntry `json:"batch"`
}

type Host struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Status       string         `json:"status"`
	IP           string         `json:"ip"`
	AgentVersion string         `json:"agent_version"`
	Tags         map[string]any `json:"tags"`
	LastSeen     *time.Time     `json:"last_seen"`
	CreatedAt    time.Time      `json:"created_at"`
}

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Disabled  bool      `json:"disabled"`
	CreatedAt time.Time `json:"created_at"`
	LastLogin *time.Time `json:"last_login"`
}

type RegisterAgentRequest struct {
	Name  string         `json:"name"`
	Token string         `json:"token"`
	Tags  map[string]any `json:"tags"`
}

type RegisterAgentResponse struct {
	HostID string `json:"host_id"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         User   `json:"user"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type LogSearchResponse struct {
	Logs    []LogEntry `json:"logs"`
	Total   int        `json:"total"`
	HasMore bool       `json:"has_more"`
}

type LogSearchParams struct {
	Q      string
	Host   string
	Level  string
	Source string
	From   time.Time
	To     time.Time
	Limit  int
	Offset int
	Order  string
}

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ── Metrics ───────────────────────────────────────────────────────────────────

type RawMetric struct {
	Name  string            `json:"name"`
	Value float64           `json:"value"`
	Tags  map[string]string `json:"tags"`
}

type MetricIngestBatch struct {
	Host    string      `json:"host"`
	Metrics []RawMetric `json:"metrics"`
}

type MetricPoint struct {
	Ts       time.Time `json:"ts"`
	HostID   string    `json:"host_id"`
	HostName string    `json:"host_name"`
	Name     string    `json:"name"`
	Value    float64   `json:"value"`
}

type MetricQueryParams struct {
	Host  string
	Names []string // empty = all
	From  time.Time
	To    time.Time
	Step  string // "raw" | "5m" | "1h"
}

type MetricSeries struct {
	Name     string        `json:"name"`
	HostName string        `json:"host_name"`
	Points   []MetricPoint `json:"points"`
}

// ── Health Checks ─────────────────────────────────────────────────────────────

type RawCheckResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"`      // ok | warn | fail
	DurationMs uint32 `json:"duration_ms"`
	Message    string `json:"message"`
}

type CheckIngestBatch struct {
	Host   string           `json:"host"`
	Checks []RawCheckResult `json:"checks"`
}

type CheckResult struct {
	Ts         time.Time `json:"ts"`
	HostID     string    `json:"host_id"`
	HostName   string    `json:"host_name"`
	CheckName  string    `json:"check_name"`
	Status     string    `json:"status"`
	DurationMs uint32    `json:"duration_ms"`
	Message    string    `json:"message"`
}

// ── Alerts ────────────────────────────────────────────────────────────────────

// AlertRule is stored in PostgreSQL alert_rules table.
type AlertRule struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Type      string          `json:"type"`     // log | metric | check | host
	Config    json.RawMessage `json:"config"`   // flexible JSONB
	Severity  string          `json:"severity"` // info | warning | critical
	CooldownS int             `json:"cooldown_s"`
	Enabled   bool            `json:"enabled"`
	CreatedBy string          `json:"created_by"`
	CreatedAt time.Time       `json:"created_at"`
}

// Alert is an active or historical alert instance.
type Alert struct {
	ID         string          `json:"id"`
	RuleID     string          `json:"rule_id"`
	RuleName   string          `json:"rule_name"`
	Severity   string          `json:"severity"`
	Status     string          `json:"status"` // firing | resolved | silenced
	StartedAt  time.Time       `json:"started_at"`
	ResolvedAt *time.Time      `json:"resolved_at,omitempty"`
	Details    json.RawMessage `json:"details,omitempty"`
}

// ── Notification Channels ─────────────────────────────────────────────────────

type NotificationChannel struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Type      string          `json:"type"` // email | webhook | slack | discord | pagerduty | telegram
	Config    json.RawMessage `json:"config"`
	Enabled   bool            `json:"enabled"`
	CreatedAt time.Time       `json:"created_at"`
}

// ── Alert Rule Config types (embedded in AlertRule.Config) ────────────────────

type LogAlertConfig struct {
	Level    string            `json:"level,omitempty"` // comma-separated
	Hosts    []string          `json:"hosts,omitempty"`
	Q        string            `json:"q,omitempty"`
	Tags     map[string]string `json:"tags,omitempty"`
	Count    int               `json:"count"`     // threshold
	WindowM  int               `json:"window_m"`  // window in minutes
}

type MetricAlertConfig struct {
	MetricName string   `json:"metric_name"`
	Hosts      []string `json:"hosts,omitempty"`
	Operator   string   `json:"operator"` // > | < | >= | <=
	Threshold  float64  `json:"threshold"`
	WindowM    int      `json:"window_m"`
	Aggregation string  `json:"aggregation"` // avg | max | min
}

type CheckAlertConfig struct {
	CheckName string   `json:"check_name"`
	Hosts     []string `json:"hosts,omitempty"`
	FailN     int      `json:"fail_n"`  // fail N of last M
	OfLastM   int      `json:"of_last_m"`
}

// ── Notification payloads ─────────────────────────────────────────────────────

type EmailChannelConfig struct {
	To []string `json:"to"`
}

type WebhookChannelConfig struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}
