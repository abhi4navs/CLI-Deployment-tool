package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"deployer/config"
	"deployer/logger"
	"deployer/pipeline"

	"github.com/spf13/cobra"
)

var deployCmd = &cobra.Command{
	Use:   "deploy",
	Short: "Run the deployment pipeline",
	Long: `Execute the full deployment pipeline as defined in the config file.

This runs all phases in order:
  1. Connect to all servers via SSH
  2. Run pre-deploy steps
  3. Run deploy steps
  4. Run health checks
  5. Run post-deploy steps

If any phase fails, automatic rollback is triggered on affected servers.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.LoadConfig(cfgFile)
		if err != nil {
			return fmt.Errorf("failed to load config: %w", err)
		}

		log := logger.New(verbose)

		// Set up context with cancellation on SIGINT/SIGTERM
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			sig := <-sigChan
			log.Warn("", "Received signal %v — initiating graceful shutdown...", sig)
			cancel()
		}()

		p := pipeline.NewPipeline(cfg, log, dryRun)
		if err := p.Execute(ctx); err != nil {
			return err
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(deployCmd)
}
