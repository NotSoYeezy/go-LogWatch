package alerting

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	chdriver "github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/logwatch/server/internal/ch"
	"github.com/logwatch/server/internal/db"
	"github.com/logwatch/server/internal/models"
	"github.com/logwatch/server/internal/notify"
)

// Engine evaluates alert rules on a fixed interval.
type Engine struct {
	alertStore *db.AlertStore
	hostStore  *db.HostStore
	chConn     chdriver.Conn
	smtp       notify.SMTPConfig
}

func NewEngine(alertStore *db.AlertStore, hostStore *db.HostStore, chConn chdriver.Conn, smtp notify.SMTPConfig) *Engine {
	return &Engine{alertStore: alertStore, hostStore: hostStore, chConn: chConn, smtp: smtp}
}

// Run evaluates all enabled rules every 30 seconds until ctx is cancelled.
func (e *Engine) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.evaluate(ctx)
		}
	}
}

func (e *Engine) evaluate(ctx context.Context) {
	rules, err := e.alertStore.ListEnabledRules(ctx)
	if err != nil {
		slog.Error("alert engine: list rules", "err", err)
		return
	}

	for _, rule := range rules {
		fired, details := e.evaluateRule(ctx, rule)
		if fired {
			alertID, err := e.alertStore.FireAlert(ctx, rule.ID, rule.CooldownS, details)
			if err != nil {
				slog.Error("alert engine: fire alert", "rule", rule.Name, "err", err)
				continue
			}
			if alertID == "" {
				continue // suppressed by cooldown
			}
			slog.Info("alert fired", "rule", rule.Name, "id", alertID)
			e.dispatchNotifications(ctx, rule, alertID)
		} else {
			// Resolve if it was firing
			if err := e.alertStore.ResolveAlert(ctx, rule.ID); err != nil {
				slog.Error("alert engine: resolve alert", "rule", rule.Name, "err", err)
			}
		}
	}
}

func (e *Engine) evaluateRule(ctx context.Context, rule models.AlertRule) (bool, json.RawMessage) {
	if e.chConn == nil && rule.Type != "host" {
		return false, nil
	}

	switch rule.Type {
	case "log":
		return e.evaluateLogRule(ctx, rule)
	case "metric":
		return e.evaluateMetricRule(ctx, rule)
	case "check":
		return e.evaluateCheckRule(ctx, rule)
	case "host":
		return e.evaluateHostRule(ctx, rule)
	}
	return false, nil
}

func (e *Engine) evaluateLogRule(ctx context.Context, rule models.AlertRule) (bool, json.RawMessage) {
	var cfg models.LogAlertConfig
	if err := json.Unmarshal(rule.Config, &cfg); err != nil {
		slog.Error("alert engine: parse log config", "rule", rule.Name, "err", err)
		return false, nil
	}

	count, err := ch.CountLogsInWindow(ctx, e.chConn, cfg.Level, cfg.Q, cfg.Hosts, cfg.WindowM)
	if err != nil {
		slog.Error("alert engine: count logs", "rule", rule.Name, "err", err)
		return false, nil
	}

	if count >= cfg.Count {
		details, _ := json.Marshal(map[string]any{"count": count, "threshold": cfg.Count, "window_m": cfg.WindowM})
		return true, details
	}
	return false, nil
}

func (e *Engine) evaluateMetricRule(ctx context.Context, rule models.AlertRule) (bool, json.RawMessage) {
	var cfg models.MetricAlertConfig
	if err := json.Unmarshal(rule.Config, &cfg); err != nil {
		slog.Error("alert engine: parse metric config", "rule", rule.Name, "err", err)
		return false, nil
	}

	hostPattern := ""
	if len(cfg.Hosts) > 0 {
		hostPattern = cfg.Hosts[0]
	}

	val, err := ch.CountMetricThreshold(ctx, e.chConn, cfg.MetricName, hostPattern, cfg.Aggregation, cfg.Operator, cfg.Threshold, cfg.WindowM)
	if err != nil {
		slog.Error("alert engine: metric threshold", "rule", rule.Name, "err", err)
		return false, nil
	}

	if val != 0 {
		details, _ := json.Marshal(map[string]any{"value": val, "threshold": cfg.Threshold, "metric": cfg.MetricName})
		return true, details
	}
	return false, nil
}

func (e *Engine) evaluateCheckRule(ctx context.Context, rule models.AlertRule) (bool, json.RawMessage) {
	var cfg models.CheckAlertConfig
	if err := json.Unmarshal(rule.Config, &cfg); err != nil {
		slog.Error("alert engine: parse check config", "rule", rule.Name, "err", err)
		return false, nil
	}

	failCount, err := ch.CountCheckFailures(ctx, e.chConn, cfg.CheckName, cfg.Hosts, cfg.OfLastM)
	if err != nil {
		slog.Error("alert engine: count check failures", "rule", rule.Name, "err", err)
		return false, nil
	}

	if failCount >= cfg.FailN {
		details, _ := json.Marshal(map[string]any{"fail_count": failCount, "fail_n": cfg.FailN, "check": cfg.CheckName})
		return true, details
	}
	return false, nil
}

func (e *Engine) evaluateHostRule(ctx context.Context, rule models.AlertRule) (bool, json.RawMessage) {
	hosts, err := e.hostStore.List(ctx)
	if err != nil {
		return false, nil
	}
	var deadHosts []string
	for _, h := range hosts {
		if h.Status == "DEAD" {
			deadHosts = append(deadHosts, h.Name)
		}
	}
	if len(deadHosts) > 0 {
		details, _ := json.Marshal(map[string]any{"dead_hosts": deadHosts})
		return true, details
	}
	return false, nil
}

func (e *Engine) dispatchNotifications(ctx context.Context, rule models.AlertRule, alertID string) {
	channels, err := e.alertStore.GetRuleChannels(ctx, rule.ID)
	if err != nil {
		slog.Error("alert engine: get channels", "rule", rule.Name, "err", err)
		return
	}

	alert := models.Alert{
		ID:        alertID,
		RuleID:    rule.ID,
		RuleName:  rule.Name,
		Severity:  rule.Severity,
		Status:    "firing",
		StartedAt: time.Now(),
	}

	for _, ch := range channels {
		notify.Dispatch(ctx, ch, rule, alert, e.smtp)
	}
}
