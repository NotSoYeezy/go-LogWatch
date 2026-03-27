package config

import (
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server  ServerConfig  `yaml:"server"`
	Host    HostConfig    `yaml:"host"`
	Logs    []LogConfig   `yaml:"logs"`
	Metrics MetricsConfig `yaml:"metrics"`
	Checks  []CheckConfig `yaml:"checks"`
}

type ServerConfig struct {
	URL           string        `yaml:"url"`
	Token         string        `yaml:"token"`
	TLSVerify     bool          `yaml:"tls_verify"`
	RetryInterval time.Duration `yaml:"retry_interval"`
	BatchSize     int           `yaml:"batch_size"`
	FlushInterval time.Duration `yaml:"flush_interval"`
}

type HostConfig struct {
	Name string            `yaml:"name"`
	Tags map[string]string `yaml:"tags"`
}

type LogConfig struct {
	Path      string            `yaml:"path"`
	Parser    string            `yaml:"parser"`
	Tags      map[string]string `yaml:"tags"`
	Multiline *MultilineConfig  `yaml:"multiline"`
}

type MultilineConfig struct {
	Pattern  string `yaml:"pattern"`
	MaxLines int    `yaml:"max_lines"`
}

type MetricsConfig struct {
	Interval time.Duration `yaml:"interval"`
	Collect  []string      `yaml:"collect"`
}

type CheckConfig struct {
	Name           string        `yaml:"name"`
	Type           string        `yaml:"type"`
	URL            string        `yaml:"url"`
	Host           string        `yaml:"host"`
	Port           int           `yaml:"port"`
	Command        string        `yaml:"command"`
	Interval       time.Duration `yaml:"interval"`
	Timeout        time.Duration `yaml:"timeout"`
	ExpectedStatus int           `yaml:"expected_status"`
	Method         string        `yaml:"method"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	// Set defaults
	cfg.Server.RetryInterval = 5 * time.Second
	cfg.Server.BatchSize = 1000
	cfg.Server.FlushInterval = 2 * time.Second
	cfg.Server.TLSVerify = true

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	if cfg.Server.RetryInterval == 0 {
		cfg.Server.RetryInterval = 5 * time.Second
	}
	if cfg.Server.BatchSize == 0 {
		cfg.Server.BatchSize = 1000
	}
	if cfg.Server.FlushInterval == 0 {
		cfg.Server.FlushInterval = 2 * time.Second
	}

	return &cfg, nil
}
