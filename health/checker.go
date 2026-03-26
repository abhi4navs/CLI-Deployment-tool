package health

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"deployer/config"
)

// CheckResult holds the result of a health check.
type CheckResult struct {
	Name    string
	Passed  bool
	Message string
}

// RunChecks runs all configured health checks with retry logic.
func RunChecks(ctx context.Context, healthCfg config.HealthCheck) ([]CheckResult, error) {
	if !healthCfg.Enabled {
		return nil, nil
	}

	retries := healthCfg.GetRetries()
	interval := healthCfg.GetInterval()
	var results []CheckResult

	for _, check := range healthCfg.Checks {
		var result CheckResult
		result.Name = check.Name

		var lastErr error
		for attempt := 1; attempt <= retries; attempt++ {
			select {
			case <-ctx.Done():
				return results, ctx.Err()
			default:
			}

			switch check.Type {
			case "http":
				lastErr = checkHTTP(ctx, check)
			case "tcp":
				lastErr = checkTCP(ctx, check)
			default:
				lastErr = fmt.Errorf("unknown health check type: %s", check.Type)
			}

			if lastErr == nil {
				result.Passed = true
				result.Message = fmt.Sprintf("passed on attempt %d/%d", attempt, retries)
				break
			}

			if attempt < retries {
				select {
				case <-time.After(interval):
				case <-ctx.Done():
					return results, ctx.Err()
				}
			}
		}

		if lastErr != nil {
			result.Passed = false
			result.Message = fmt.Sprintf("failed after %d attempts: %v", retries, lastErr)
		}

		results = append(results, result)
	}

	// Check if all passed
	for _, r := range results {
		if !r.Passed {
			return results, fmt.Errorf("health check '%s' failed: %s", r.Name, r.Message)
		}
	}

	return results, nil
}

// checkHTTP performs an HTTP health check.
func checkHTTP(ctx context.Context, check config.HealthCheckItem) error {
	timeout := parseTimeout(check.Timeout, 10*time.Second)

	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequestWithContext(ctx, "GET", check.Endpoint, nil)
	if err != nil {
		return fmt.Errorf("invalid endpoint URL: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	expectedStatus := check.ExpectedStatus
	if expectedStatus == 0 {
		expectedStatus = 200
	}

	if resp.StatusCode != expectedStatus {
		return fmt.Errorf("expected status %d, got %d", expectedStatus, resp.StatusCode)
	}

	return nil
}

// checkTCP performs a TCP connectivity health check.
func checkTCP(ctx context.Context, check config.HealthCheckItem) error {
	timeout := parseTimeout(check.Timeout, 5*time.Second)

	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", check.Endpoint)
	if err != nil {
		return fmt.Errorf("TCP connection failed to %s: %w", check.Endpoint, err)
	}
	conn.Close()
	return nil
}

// parseTimeout parses a duration string with a default fallback.
func parseTimeout(s string, defaultVal time.Duration) time.Duration {
	if s == "" {
		return defaultVal
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return defaultVal
	}
	return d
}
