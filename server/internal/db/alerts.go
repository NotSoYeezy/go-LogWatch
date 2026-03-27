package db

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/logwatch/server/internal/models"
)

type AlertStore struct {
	pool *pgxpool.Pool
}

func NewAlertStore(pool *pgxpool.Pool) *AlertStore {
	return &AlertStore{pool: pool}
}

// ── Alert Rules ───────────────────────────────────────────────────────────────

func (s *AlertStore) ListRules(ctx context.Context) ([]models.AlertRule, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, type, config, severity, cooldown_s, enabled, COALESCE(created_by::text,''), created_at
		 FROM alert_rules ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []models.AlertRule
	for rows.Next() {
		var r models.AlertRule
		var configRaw []byte
		if err := rows.Scan(&r.ID, &r.Name, &r.Type, &configRaw, &r.Severity, &r.CooldownS, &r.Enabled, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Config = json.RawMessage(configRaw)
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

func (s *AlertStore) GetRule(ctx context.Context, id string) (*models.AlertRule, error) {
	var r models.AlertRule
	var configRaw []byte
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, type, config, severity, cooldown_s, enabled, COALESCE(created_by::text,''), created_at
		 FROM alert_rules WHERE id = $1`, id).
		Scan(&r.ID, &r.Name, &r.Type, &configRaw, &r.Severity, &r.CooldownS, &r.Enabled, &r.CreatedBy, &r.CreatedAt)
	if err != nil {
		return nil, err
	}
	r.Config = json.RawMessage(configRaw)
	return &r, nil
}

func (s *AlertStore) CreateRule(ctx context.Context, r *models.AlertRule) (string, error) {
	config, err := json.Marshal(r.Config)
	if err != nil {
		return "", err
	}
	var id string
	err = s.pool.QueryRow(ctx,
		`INSERT INTO alert_rules (name, type, config, severity, cooldown_s, enabled)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		r.Name, r.Type, config, r.Severity, r.CooldownS, r.Enabled).Scan(&id)
	return id, err
}

func (s *AlertStore) UpdateRule(ctx context.Context, r *models.AlertRule) error {
	config, err := json.Marshal(r.Config)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`UPDATE alert_rules SET name=$1, config=$2, severity=$3, cooldown_s=$4, enabled=$5 WHERE id=$6`,
		r.Name, config, r.Severity, r.CooldownS, r.Enabled, r.ID)
	return err
}

func (s *AlertStore) DeleteRule(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM alert_rules WHERE id = $1`, id)
	return err
}

func (s *AlertStore) ListEnabledRules(ctx context.Context) ([]models.AlertRule, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, type, config, severity, cooldown_s, enabled, COALESCE(created_by::text,''), created_at
		 FROM alert_rules WHERE enabled = true ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []models.AlertRule
	for rows.Next() {
		var r models.AlertRule
		var configRaw []byte
		if err := rows.Scan(&r.ID, &r.Name, &r.Type, &configRaw, &r.Severity, &r.CooldownS, &r.Enabled, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Config = json.RawMessage(configRaw)
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

// ── Alerts (instances) ────────────────────────────────────────────────────────

func (s *AlertStore) ListAlerts(ctx context.Context, status string) ([]models.Alert, error) {
	var args []any
	cond := ""
	if status != "" {
		cond = "WHERE a.status = $1"
		args = append(args, status)
	}
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT a.id, a.rule_id, COALESCE(r.name,''), COALESCE(r.severity,'warning'), a.status, a.started_at, a.resolved_at, a.details
		FROM alerts a LEFT JOIN alert_rules r ON r.id = a.rule_id
		%s ORDER BY a.started_at DESC LIMIT 200`, cond), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var alerts []models.Alert
	for rows.Next() {
		var a models.Alert
		var detailsRaw []byte
		if err := rows.Scan(&a.ID, &a.RuleID, &a.RuleName, &a.Severity, &a.Status, &a.StartedAt, &a.ResolvedAt, &detailsRaw); err != nil {
			return nil, err
		}
		if detailsRaw != nil {
			a.Details = json.RawMessage(detailsRaw)
		}
		alerts = append(alerts, a)
	}
	return alerts, rows.Err()
}

// FireAlert creates a new firing alert, respecting cooldown.
// Returns the new alert ID if created, "" if suppressed by cooldown.
func (s *AlertStore) FireAlert(ctx context.Context, ruleID string, cooldownS int, details json.RawMessage) (string, error) {
	// Check cooldown: is there a firing or recently resolved alert?
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM alerts
		 WHERE rule_id = $1 AND status = 'firing'`, ruleID).Scan(&count)
	if err != nil {
		return "", err
	}
	if count > 0 {
		return "", nil // already firing
	}

	// Check cooldown window for recently resolved
	err = s.pool.QueryRow(ctx,
		`SELECT count(*) FROM alerts
		 WHERE rule_id = $1 AND resolved_at > NOW() - ($2 * interval '1 second')`, ruleID, cooldownS).Scan(&count)
	if err != nil {
		return "", err
	}
	if count > 0 {
		return "", nil // in cooldown
	}

	var id string
	err = s.pool.QueryRow(ctx,
		`INSERT INTO alerts (rule_id, details) VALUES ($1, $2) RETURNING id`,
		ruleID, []byte(details)).Scan(&id)
	return id, err
}

// ResolveAlert marks alerts for a rule as resolved if they were firing.
func (s *AlertStore) ResolveAlert(ctx context.Context, ruleID string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE alerts SET status='resolved', resolved_at=NOW()
		 WHERE rule_id = $1 AND status = 'firing'`, ruleID)
	return err
}

// ── Notification Channels ─────────────────────────────────────────────────────

func (s *AlertStore) ListChannels(ctx context.Context) ([]models.NotificationChannel, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, type, config, enabled, created_at FROM notification_channels ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var channels []models.NotificationChannel
	for rows.Next() {
		var ch models.NotificationChannel
		var configRaw []byte
		if err := rows.Scan(&ch.ID, &ch.Name, &ch.Type, &configRaw, &ch.Enabled, &ch.CreatedAt); err != nil {
			return nil, err
		}
		ch.Config = json.RawMessage(configRaw)
		channels = append(channels, ch)
	}
	return channels, rows.Err()
}

func (s *AlertStore) CreateChannel(ctx context.Context, ch *models.NotificationChannel) (string, error) {
	config, err := json.Marshal(ch.Config)
	if err != nil {
		return "", err
	}
	var id string
	err = s.pool.QueryRow(ctx,
		`INSERT INTO notification_channels (name, type, config, enabled)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		ch.Name, ch.Type, config, ch.Enabled).Scan(&id)
	return id, err
}

func (s *AlertStore) DeleteChannel(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM notification_channels WHERE id = $1`, id)
	return err
}

// GetRuleChannels returns notification channels linked to a rule.
func (s *AlertStore) GetRuleChannels(ctx context.Context, ruleID string) ([]models.NotificationChannel, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT nc.id, nc.name, nc.type, nc.config, nc.enabled, nc.created_at
		 FROM notification_channels nc
		 JOIN alert_rule_channels arc ON arc.channel_id = nc.id
		 WHERE arc.alert_rule_id = $1 AND nc.enabled = true`, ruleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var channels []models.NotificationChannel
	for rows.Next() {
		var ch models.NotificationChannel
		var configRaw []byte
		if err := rows.Scan(&ch.ID, &ch.Name, &ch.Type, &configRaw, &ch.Enabled, &ch.CreatedAt); err != nil {
			return nil, err
		}
		ch.Config = json.RawMessage(configRaw)
		channels = append(channels, ch)
	}
	return channels, rows.Err()
}

func (s *AlertStore) SetRuleChannels(ctx context.Context, ruleID string, channelIDs []string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if _, err := tx.Exec(ctx, `DELETE FROM alert_rule_channels WHERE alert_rule_id = $1`, ruleID); err != nil {
		return err
	}
	for _, cid := range channelIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO alert_rule_channels (alert_rule_id, channel_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, ruleID, cid); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
