package main

import (
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	agentclient "github.com/logwatch/agent/internal/client"
	"github.com/logwatch/agent/internal/config"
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
	go runBatchSender(tailer, client, cfg)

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

func runBatchSender(tailer *tail.Tailer, client *agentclient.Client, cfg *config.Config) {
	batch := make([]agentclient.LogEntry, 0, cfg.Server.BatchSize)
	ticker := time.NewTicker(cfg.Server.FlushInterval)
	defer ticker.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}
		toSend := batch
		batch = make([]agentclient.LogEntry, 0, cfg.Server.BatchSize)

		if err := client.SendBatch(cfg.Host.Name, toSend); err != nil {
			slog.Error("send batch", "err", err, "count", len(toSend))
			// TODO: buffer locally on failure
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
