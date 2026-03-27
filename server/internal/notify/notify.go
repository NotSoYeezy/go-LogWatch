package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"github.com/logwatch/server/internal/models"
)

// Dispatch sends an alert notification to a channel.
func Dispatch(ctx context.Context, ch models.NotificationChannel, rule models.AlertRule, alert models.Alert, smtpCfg SMTPConfig) {
	switch ch.Type {
	case "email":
		if err := sendEmail(ch, rule, alert, smtpCfg); err != nil {
			slog.Error("notify email", "channel", ch.Name, "err", err)
		}
	case "webhook", "slack", "discord":
		if err := sendWebhook(ctx, ch, rule, alert); err != nil {
			slog.Error("notify webhook", "channel", ch.Name, "err", err)
		}
	default:
		slog.Warn("unknown notification channel type", "type", ch.Type)
	}
}

// SMTPConfig holds SMTP connection settings.
type SMTPConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string
}

func sendEmail(ch models.NotificationChannel, rule models.AlertRule, alert models.Alert, cfg SMTPConfig) error {
	if cfg.Host == "" {
		return fmt.Errorf("SMTP not configured")
	}

	var emailCfg models.EmailChannelConfig
	if err := json.Unmarshal(ch.Config, &emailCfg); err != nil {
		return fmt.Errorf("parse email config: %w", err)
	}
	if len(emailCfg.To) == 0 {
		return fmt.Errorf("no recipients configured")
	}

	subject := fmt.Sprintf("[LogWatch %s] Alert: %s", strings.ToUpper(rule.Severity), rule.Name)
	body := fmt.Sprintf(
		"Alert: %s\nSeverity: %s\nType: %s\nStatus: %s\nFired at: %s\n",
		rule.Name, rule.Severity, rule.Type, alert.Status, alert.StartedAt.Format(time.RFC3339),
	)

	msg := []byte(fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\n%s",
		cfg.From, strings.Join(emailCfg.To, ","), subject, body,
	))

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	var auth smtp.Auth
	if cfg.User != "" {
		auth = smtp.PlainAuth("", cfg.User, cfg.Password, cfg.Host)
	}

	// Use TLS if port is 465, otherwise plain/STARTTLS
	if cfg.Port == 465 {
		tlsCfg := &tls.Config{ServerName: cfg.Host} //nolint:gosec
		conn, err := tls.Dial("tcp", addr, tlsCfg)
		if err != nil {
			return err
		}
		client, err := smtp.NewClient(conn, cfg.Host)
		if err != nil {
			return err
		}
		defer client.Close()
		if auth != nil {
			if err := client.Auth(auth); err != nil {
				return err
			}
		}
		if err := client.Mail(cfg.From); err != nil {
			return err
		}
		for _, to := range emailCfg.To {
			if err := client.Rcpt(to); err != nil {
				return err
			}
		}
		w, err := client.Data()
		if err != nil {
			return err
		}
		if _, err = w.Write(msg); err != nil {
			return err
		}
		return w.Close()
	}

	return smtp.SendMail(addr, auth, cfg.From, emailCfg.To, msg)
}

type webhookPayload struct {
	AlertID   string `json:"alert_id"`
	RuleName  string `json:"rule_name"`
	Severity  string `json:"severity"`
	Status    string `json:"status"`
	StartedAt string `json:"started_at"`
	Text      string `json:"text"` // Slack/Discord compatible
}

func sendWebhook(ctx context.Context, ch models.NotificationChannel, rule models.AlertRule, alert models.Alert) error {
	var webhookCfg models.WebhookChannelConfig
	if err := json.Unmarshal(ch.Config, &webhookCfg); err != nil {
		return fmt.Errorf("parse webhook config: %w", err)
	}
	if webhookCfg.URL == "" {
		return fmt.Errorf("webhook URL not configured")
	}

	payload := webhookPayload{
		AlertID:   alert.ID,
		RuleName:  rule.Name,
		Severity:  rule.Severity,
		Status:    alert.Status,
		StartedAt: alert.StartedAt.Format(time.RFC3339),
		Text:      fmt.Sprintf("[LogWatch] *%s* alert: %s (%s)", strings.ToUpper(rule.Severity), rule.Name, alert.Status),
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", webhookCfg.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range webhookCfg.Headers {
		req.Header.Set(k, v)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.ReadAll(resp.Body) //nolint:errcheck

	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}
