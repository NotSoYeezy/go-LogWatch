package checks

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// Config describes a single health check.
type Config struct {
	Name     string        `yaml:"name"`
	Type     string        `yaml:"type"`     // http | tcp | ping | command
	URL      string        `yaml:"url"`      // http checks
	Host     string        `yaml:"host"`     // tcp/ping checks
	Port     int           `yaml:"port"`     // tcp checks
	Command  string        `yaml:"command"`  // command checks
	Interval time.Duration `yaml:"interval"` // default 30s
	Timeout  time.Duration `yaml:"timeout"`  // default 5s
	// HTTP-specific
	ExpectedStatus int    `yaml:"expected_status"`
	Method         string `yaml:"method"`
}

// Result is the outcome of a check execution.
type Result struct {
	Name       string
	Status     string // ok | warn | fail
	DurationMs uint32
	Message    string
}

// Run executes a single check and returns its result.
func Run(cfg Config) Result {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 5 * time.Second
	}

	start := time.Now()
	var status, message string

	switch cfg.Type {
	case "http":
		status, message = runHTTP(cfg, timeout)
	case "tcp":
		status, message = runTCP(cfg, timeout)
	case "ping":
		status, message = runPing(cfg, timeout)
	case "command":
		status, message = runCommand(cfg, timeout)
	default:
		status, message = "fail", fmt.Sprintf("unknown check type: %s", cfg.Type)
	}

	return Result{
		Name:       cfg.Name,
		Status:     status,
		DurationMs: uint32(time.Since(start).Milliseconds()),
		Message:    message,
	}
}

func runHTTP(cfg Config, timeout time.Duration) (string, string) {
	method := cfg.Method
	if method == "" {
		method = "GET"
	}

	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: false}, //nolint:gosec
		},
	}

	req, err := http.NewRequestWithContext(context.Background(), method, cfg.URL, nil)
	if err != nil {
		return "fail", fmt.Sprintf("build request: %s", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "fail", fmt.Sprintf("request failed: %s", err)
	}
	defer resp.Body.Close()

	expected := cfg.ExpectedStatus
	if expected == 0 {
		expected = 200
	}

	if resp.StatusCode == expected {
		return "ok", fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode >= 500 {
		return "fail", fmt.Sprintf("HTTP %d (expected %d)", resp.StatusCode, expected)
	}
	return "warn", fmt.Sprintf("HTTP %d (expected %d)", resp.StatusCode, expected)
}

func runTCP(cfg Config, timeout time.Duration) (string, string) {
	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return "fail", fmt.Sprintf("tcp connect failed: %s", err)
	}
	conn.Close()
	return "ok", fmt.Sprintf("tcp connected to %s", addr)
}

func runPing(cfg Config, timeout time.Duration) (string, string) {
	// Use TCP port 7 (echo) as a fallback since raw ICMP requires root.
	// If that fails, try a DNS lookup to at least verify the host is reachable.
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:80", cfg.Host), timeout)
	if err == nil {
		conn.Close()
		return "ok", fmt.Sprintf("host %s reachable (port 80)", cfg.Host)
	}

	// Try DNS
	if _, err := net.LookupHost(cfg.Host); err == nil {
		return "warn", fmt.Sprintf("host %s resolves but port 80 refused", cfg.Host)
	}

	return "fail", fmt.Sprintf("host %s unreachable: %s", cfg.Host, err)
}

func runCommand(cfg Config, timeout time.Duration) (string, string) {
	parts := strings.Fields(cfg.Command)
	if len(parts) == 0 {
		return "fail", "empty command"
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, parts[0], parts[1:]...) //nolint:gosec
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if msg == "" {
		msg = "(no output)"
	}

	if err != nil {
		return "fail", fmt.Sprintf("exit error: %s — %s", err, msg)
	}
	return "ok", msg
}
