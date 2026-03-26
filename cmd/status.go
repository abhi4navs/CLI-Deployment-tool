package cmd

import (
	"context"
	"fmt"
	"time"

	"deployer/config"
	"deployer/health"
	"deployer/logger"

	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check the health status of configured services",
	Long:  `Run health checks against the configured endpoints without performing any deployment.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.LoadConfig(cfgFile)
		if err != nil {
			return fmt.Errorf("failed to load config: %w", err)
		}

		log := logger.New(verbose)
		log.Banner()
		log.Header("💓 SERVICE STATUS CHECK")

		if !cfg.HealthCheck.Enabled {
			log.Warn("", "No health checks configured")
			return nil
		}

		log.Info("", "Running %d health check(s) with %d retries (interval: %s)...",
			len(cfg.HealthCheck.Checks),
			cfg.HealthCheck.GetRetries(),
			cfg.HealthCheck.GetInterval(),
		)
		fmt.Println()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		results, err := health.RunChecks(ctx, cfg.HealthCheck)

		allPassed := true
		for _, r := range results {
			if r.Passed {
				log.Success("", "%s: %s", r.Name, r.Message)
			} else {
				log.Error("", "%s: %s", r.Name, r.Message)
				allPassed = false
			}
		}

		fmt.Println()
		if allPassed {
			log.Success("", "All health checks passed! ✓")
		} else {
			log.Error("", "Some health checks failed ✗")
			return fmt.Errorf("health checks failed")
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}
