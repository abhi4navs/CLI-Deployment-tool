package cmd

import (
	"fmt"
	"os"

	"deployer/api"
	"deployer/logger"

	"github.com/spf13/cobra"
)

var (
	port       int
	staticPath string
)

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Start the web dashboard",
	Long:  `Start a local web server to manage and monitor deployments via a professional UI.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		log := logger.New(verbose)

		if _, err := os.Stat(staticPath); os.IsNotExist(err) {
			return fmt.Errorf("static path '%s' not found: %w", staticPath, err)
		}

		apiServer := api.NewServer(port, cfgFile, staticPath, log, dryRun)
		return apiServer.Start()
	},
}

func init() {
	serverCmd.Flags().IntVarP(&port, "port", "p", 8080, "Port to run the dashboard on")
	serverCmd.Flags().StringVar(&staticPath, "static", "public", "Path to static web files")
	rootCmd.AddCommand(serverCmd)
}
