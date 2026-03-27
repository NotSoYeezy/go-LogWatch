package client

import (
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	serverURL  string
	agentToken string
	httpClient *http.Client
}

type LogEntry struct {
	Ts      time.Time         `json:"ts"`
	Level   string            `json:"level"`
	Source  string            `json:"source"`
	Message string            `json:"message"`
	Tags    map[string]string `json:"tags"`
}

type IngestPayload struct {
	Host  string     `json:"host"`
	Batch []LogEntry `json:"batch"`
}

type RegisterRequest struct {
	Name  string            `json:"name"`
	Token string            `json:"token"`
	Tags  map[string]string `json:"tags"`
}

type RegisterResponse struct {
	HostID string `json:"host_id"`
}

func New(serverURL, agentToken string, tlsVerify bool) *Client {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: !tlsVerify, //nolint:gosec
		},
	}
	return &Client{
		serverURL:  serverURL,
		agentToken: agentToken,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
	}
}

func (c *Client) Register(hostName string, tags map[string]string) (*RegisterResponse, error) {
	body, _ := json.Marshal(RegisterRequest{
		Name:  hostName,
		Token: c.agentToken,
		Tags:  tags,
	})

	resp, err := c.doRequest("POST", "/api/v1/agent/register", "", body)
	if err != nil {
		return nil, err
	}

	var result RegisterResponse
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("parse register response: %w", err)
	}
	return &result, nil
}

func (c *Client) Heartbeat() error {
	_, err := c.doRequest("GET", "/api/v1/agent/heartbeat", c.agentToken, nil)
	return err
}

func (c *Client) SendBatch(hostName string, entries []LogEntry) error {
	payload := IngestPayload{Host: hostName, Batch: entries}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(body); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}

	req, err := http.NewRequest("POST", c.serverURL+"/api/v1/ingest/logs", &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Authorization", "Bearer "+c.agentToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.ReadAll(resp.Body) //nolint:errcheck

	if resp.StatusCode >= 400 {
		return fmt.Errorf("server returned %d", resp.StatusCode)
	}
	return nil
}

type MetricEntry struct {
	Name  string            `json:"name"`
	Value float64           `json:"value"`
	Tags  map[string]string `json:"tags,omitempty"`
}

type MetricsPayload struct {
	Host    string        `json:"host"`
	Metrics []MetricEntry `json:"metrics"`
}

func (c *Client) SendMetrics(hostName string, metrics []MetricEntry) error {
	payload := MetricsPayload{Host: hostName, Metrics: metrics}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = c.doRequest("POST", "/api/v1/ingest/metrics", c.agentToken, body)
	return err
}

type CheckResultEntry struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMs uint32 `json:"duration_ms"`
	Message    string `json:"message"`
}

type ChecksPayload struct {
	Host   string             `json:"host"`
	Checks []CheckResultEntry `json:"checks"`
}

func (c *Client) SendChecks(hostName string, checks []CheckResultEntry) error {
	payload := ChecksPayload{Host: hostName, Checks: checks}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = c.doRequest("POST", "/api/v1/ingest/checks", c.agentToken, body)
	return err
}

func (c *Client) doRequest(method, path, token string, body []byte) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequest(method, c.serverURL+path, bodyReader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, data)
	}
	return data, nil
}
