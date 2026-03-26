package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config represents the full deployment configuration.
type Config struct {
	Name        string       `yaml:"name"`
	Description string       `yaml:"description"`
	Servers     []Server     `yaml:"servers"`
	PreDeploy   []DeployStep `yaml:"pre_deploy"`
	Deploy      []DeployStep `yaml:"deploy"`
	PostDeploy  []DeployStep `yaml:"post_deploy"`
	HealthCheck HealthCheck  `yaml:"health_check"`
	Rollback    []DeployStep `yaml:"rollback"`
}

// Server represents a remote server target.
type Server struct {
	Name       string `yaml:"name"`
	Host       string `yaml:"host"`
	Port       int    `yaml:"port"`
	User       string `yaml:"user"`
	KeyPath    string `yaml:"key_path"`
	Password   string `yaml:"password"`
	Tags       []string `yaml:"tags"`
}

// DeployStep represents a single command to run on servers.
type DeployStep struct {
	Name        string   `yaml:"name"`
	Command     string   `yaml:"command"`
	Timeout     string   `yaml:"timeout"`
	ContinueOn  string   `yaml:"continue_on"` // "success" (default) or "always"
	Tags        []string `yaml:"tags"`         // target specific server tags
}

// HealthCheck defines how to verify service health after deploy.
type HealthCheck struct {
	Enabled  bool              `yaml:"enabled"`
	Checks   []HealthCheckItem `yaml:"checks"`
	Retries  int               `yaml:"retries"`
	Interval string            `yaml:"interval"`
}

// HealthCheckItem is a single health check endpoint.
type HealthCheckItem struct {
	Name           string `yaml:"name"`
	Type           string `yaml:"type"`           // "http" or "tcp"
	Endpoint       string `yaml:"endpoint"`       // URL for HTTP, host:port for TCP
	ExpectedStatus int    `yaml:"expected_status"` // HTTP status code
	Timeout        string `yaml:"timeout"`
}

// GetPort returns the server port, defaulting to 22.
func (s *Server) GetPort() int {
	if s.Port == 0 {
		return 22
	}
	return s.Port
}

// GetTimeout parses the timeout string into a duration, returns default if not set.
func (s *DeployStep) GetTimeout() time.Duration {
	if s.Timeout == "" {
		return 5 * time.Minute
	}
	d, err := time.ParseDuration(s.Timeout)
	if err != nil {
		return 5 * time.Minute
	}
	return d
}

// GetInterval parses the health check interval.
func (h *HealthCheck) GetInterval() time.Duration {
	if h.Interval == "" {
		return 5 * time.Second
	}
	d, err := time.ParseDuration(h.Interval)
	if err != nil {
		return 5 * time.Second
	}
	return d
}

// GetRetries returns number of retries, defaulting to 3.
func (h *HealthCheck) GetRetries() int {
	if h.Retries == 0 {
		return 3
	}
	return h.Retries
}

// LoadConfig reads and parses a YAML deployment config file.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file %s: %w", path, err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return &cfg, nil
}

// Validate checks the config for required fields and consistency.
func (c *Config) Validate() error {
	if c.Name == "" {
		return fmt.Errorf("deployment name is required")
	}
	if len(c.Servers) == 0 {
		return fmt.Errorf("at least one server is required")
	}
	for i, s := range c.Servers {
		if s.Host == "" {
			return fmt.Errorf("server[%d]: host is required", i)
		}
		if s.User == "" {
			return fmt.Errorf("server[%d] (%s): user is required", i, s.Host)
		}
		if s.KeyPath == "" && s.Password == "" {
			return fmt.Errorf("server[%d] (%s): either key_path or password is required", i, s.Host)
		}
	}
	if len(c.Deploy) == 0 {
		return fmt.Errorf("at least one deploy step is required")
	}
	for i, step := range c.Deploy {
		if step.Command == "" {
			return fmt.Errorf("deploy step[%d]: command is required", i)
		}
	}
	return nil
}
