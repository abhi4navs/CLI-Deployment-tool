package cmd

import (
	"fmt"

	"deployer/config"
	"deployer/logger"

	"github.com/spf13/cobra"
)

var validateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Validate the deployment config file",
	Long:  `Parse and validate the deployment configuration file without executing any commands.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		log := logger.New(verbose)
		log.Info("", "Validating config file: %s", cfgFile)

		cfg, err := config.LoadConfig(cfgFile)
		if err != nil {
			log.Error("", "Validation failed: %v", err)
			return err
		}

		log.Success("", "Configuration is valid!")
		fmt.Println()
		log.Info("", "Deployment:   %s", cfg.Name)
		if cfg.Description != "" {
			log.Info("", "Description:  %s", cfg.Description)
		}
		log.Info("", "Servers:      %d", len(cfg.Servers))
		for _, s := range cfg.Servers {
			name := s.Name
			if name == "" {
				name = s.Host
			}
			authType := "key"
			if s.KeyPath == "" {
				authType = "password"
			}
			log.Info("", "  • %s (%s@%s:%d) [auth: %s]", name, s.User, s.Host, s.GetPort(), authType)
		}
		log.Info("", "Pre-deploy:   %d steps", len(cfg.PreDeploy))
		log.Info("", "Deploy:       %d steps", len(cfg.Deploy))
		log.Info("", "Post-deploy:  %d steps", len(cfg.PostDeploy))
		log.Info("", "Health checks: enabled=%v", cfg.HealthCheck.Enabled)
		if cfg.HealthCheck.Enabled {
			for _, c := range cfg.HealthCheck.Checks {
				log.Info("", "  • %s (%s → %s)", c.Name, c.Type, c.Endpoint)
			}
		}
		log.Info("", "Rollback:     %d steps", len(cfg.Rollback))
		fmt.Println()

		return nil
	},
}

func init() {
	rootCmd.AddCommand(validateCmd)
}
