package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	cfgFile string
	verbose bool
	dryRun  bool
)

// rootCmd represents the base command.
var rootCmd = &cobra.Command{
	Use:   "deployer",
	Short: "Automated CLI deployment tool",
	Long: `Deployer is a command-line tool that automates deployment tasks.

It connects to remote servers via SSH, runs deployment commands 
concurrently, checks service health, and automatically rolls back 
on failure.

Features:
  • Parallel deployments across multiple servers
  • SSH key-based and password authentication
  • Pre-deploy, deploy, and post-deploy phases
  • HTTP and TCP health checks with retries
  • Automatic rollback on failure
  • Dry-run mode for safe previewing
  • Tag-based server targeting`,
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&cfgFile, "config", "c", "deploy.yaml", "Path to deployment config file")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Enable verbose output")
	rootCmd.PersistentFlags().BoolVar(&dryRun, "dry-run", false, "Preview commands without executing")
}
