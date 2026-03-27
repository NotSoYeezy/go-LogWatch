package main

import (
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	agentclient "github.com/logwatch/agent/internal/client"
	"github.com/logwatch/agent/internal/buffer"
	"github.com/logwatch/agent/internal/checks"
	"github.com/logwatch/agent/internal/config"
	"github.com/logwatch/agent/internal/metrics"
	"github.com/logwatch/agent/internal/tail"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	configPath := flag.String("config", "/etc/logwatch-agent/config.yaml", "config file path")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}

	client := agentclient.New(cfg.Server.URL, cfg.Server.Token, cfg.Server.TLSVerify)

	// Register with server (retry until success)
	var hostID string
	for {
		resp, err := client.Register(cfg.Host.Name, cfg.Host.Tags)
		if err != nil {
			slog.Error("register with server", "err", err, "retry_in", cfg.Server.RetryInterval)
			time.Sleep(cfg.Server.RetryInterval)
			continue
		}
		hostID = resp.HostID
		slog.Info("registered with server", "host_id", hostID, "host", cfg.Host.Name)
		break
	}

	// Local buffer for offline resilience
	bufPath := filepath.Join(os.TempDir(), "logwatch-agent-buffer.ndjson")
	buf, bufErr := buffer.New(bufPath)
	if bufErr != nil {
		slog.Warn("local buffer unavailable", "err", bufErr)
		buf = nil
	}

	// Start file tailers
	tailer := tail.New(10000)
	for _, logCfg := range cfg.Logs {
		if err := tailer.AddGlob(logCfg.Path, mergeTagsStr(cfg.Host.Tags, logCfg.Tags)); err != nil {
			slog.Error("add log path", "path", logCfg.Path, "err", err)
		}
	}

	// Batch collector goroutine
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go runHeartbeat(client, cfg.Server.RetryInterval)
	go runBatchSender(tailer, client, cfg, buf)

	// Start metrics collection if configured
	metricsInterval := cfg.Metrics.Interval
	if metricsInterval == 0 {
		metricsInterval = 10 * time.Second
	}
	if len(cfg.Metrics.Collect) > 0 || cfg.Metrics.Interval > 0 {
		go runMetricsSender(client, cfg.Host.Name, metricsInterval)
	}

	// Start health checks if configured
	for _, checkCfg := range cfg.Checks {
		go runCheck(client, cfg.Host.Name, checkCfg)
	}

	<-quit
	slog.Info("agent shutting down")
	tailer.Stop()
}

func runHeartbeat(client *agentclient.Client, interval time.Duration) {
	if interval < 30*time.Second {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		if err := client.Heartbeat(); err != nil {
			slog.Error("heartbeat", "err", err)
		}
	}
}

func runBatchSender(tailer *tail.Tailer, client *agentclient.Client, cfg *config.Config, buf *buffer.Buffer) {
	batch := make([]agentclient.LogEntry, 0, cfg.Server.BatchSize)
	ticker := time.NewTicker(cfg.Server.FlushInterval)
	defer ticker.Stop()

	// Try to replay buffered entries from previous offline period.
	if buf != nil {
		go replayBuffer(buf, client, cfg.Host.Name)
	}

	flush := func() {
		if len(batch) == 0 {
			return
		}
		toSend := batch
		batch = make([]agentclient.LogEntry, 0, cfg.Server.BatchSize)

		if err := client.SendBatch(cfg.Host.Name, toSend); err != nil {
			slog.Error("send batch", "err", err, "count", len(toSend))
			if buf != nil {
				payload := agentclient.IngestPayload{Host: cfg.Host.Name, Batch: toSend}
				if werr := buf.Write(payload); werr != nil {
					slog.Error("buffer write", "err", werr)
				}
			}
		} else {
			slog.Debug("sent batch", "count", len(toSend))
		}
	}

	for {
		select {
		case line, ok := <-tailer.Lines():
			if !ok {
				flush()
				return
			}
			entry := agentclient.LogEntry{
				Ts:      line.Ts,
				Level:   detectLevel(line.Text),
				Source:  line.Source,
				Message: line.Text,
				Tags:    line.Tags,
			}
			batch = append(batch, entry)
			if len(batch) >= cfg.Server.BatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

// detectLevel tries to infer log level from common patterns.
func detectLevel(text string) string {
	for _, level := range []string{"FATAL", "ERROR", "WARN", "WARNING", "INFO", "DEBUG", "TRACE"} {
		for i := 0; i < len(text)-len(level)+1; i++ {
			match := true
			for j := 0; j < len(level); j++ {
				c := text[i+j]
				if c >= 'a' && c <= 'z' {
					c -= 32
				}
				if c != level[j] {
					match = false
					break
				}
			}
			if match {
				if level == "WARNING" {
					return "WARN"
				}
				return level
			}
		}
	}
	return "INFO"
}

func replayBuffer(buf *buffer.Buffer, client *agentclient.Client, hostName string) {
	var items []json.RawMessage
	if err := buf.ReadAll(&items); err != nil || len(items) == 0 {
		return
	}
	slog.Info("replaying buffered batches", "count", len(items))
	for _, raw := range items {
		var payload agentclient.IngestPayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			continue
		}
		if err := client.SendBatch(hostName, payload.Batch); err != nil {
			slog.Error("replay batch failed", "err", err)
			return // stop replaying; leave buffer intact
		}
	}
	if err := buf.Clear(); err != nil {
		slog.Error("clear buffer", "err", err)
	}
}

func runMetricsSender(client *agentclient.Client, hostName string, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		collected := metrics.Collect()
		entries := make([]agentclient.MetricEntry, 0, len(collected))
		for _, m := range collected {
			entries = append(entries, agentclient.MetricEntry{
				Name:  m.Name,
				Value: m.Value,
				Tags:  m.Tags,
			})
		}
		if err := client.SendMetrics(hostName, entries); err != nil {
			slog.Error("send metrics", "err", err)
		} else {
			slog.Debug("sent metrics", "count", len(entries))
		}
	}
}

func runCheck(client *agentclient.Client, hostName string, checkCfg config.CheckConfig) {
	interval := checkCfg.Interval
	if interval == 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	cfg := checks.Config{
		Name:           checkCfg.Name,
		Type:           checkCfg.Type,
		URL:            checkCfg.URL,
		Host:           checkCfg.Host,
		Port:           checkCfg.Port,
		Command:        checkCfg.Command,
		Timeout:        checkCfg.Timeout,
		ExpectedStatus: checkCfg.ExpectedStatus,
		Method:         checkCfg.Method,
	}

	for range ticker.C {
		result := checks.Run(cfg)
		entry := agentclient.CheckResultEntry{
			Name:       result.Name,
			Status:     result.Status,
			DurationMs: result.DurationMs,
			Message:    result.Message,
		}
		if err := client.SendChecks(hostName, []agentclient.CheckResultEntry{entry}); err != nil {
			slog.Error("send check", "name", checkCfg.Name, "err", err)
		}
	}
}

func mergeTagsStr(a, b map[string]string) map[string]string {
	result := make(map[string]string, len(a)+len(b))
	for k, v := range a {
		result[k] = v
	}
	for k, v := range b {
		result[k] = v
	}
	return result
}
