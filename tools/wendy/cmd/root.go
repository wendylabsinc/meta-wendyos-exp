package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

const (
	defaultAgentAddr = "wendyos-device.local:7443"
)

var (
	rootCmd = &cobra.Command{
		Use:   "wendy",
		Short: "Wendy developer toolkit",
		Long:  "Wendy CLI helps you build, flash, and manage applications on WendyOS devices.",
	}

	flagAgentAddr string
	flagVerbose   bool
)

func init() {
	rootCmd.PersistentFlags().StringVar(&flagAgentAddr, "agent", defaultAgentAddr, "wendy-agent address (host:port)")
	rootCmd.PersistentFlags().BoolVarP(&flagVerbose, "verbose", "v", false, "enable verbose logging")

	rootCmd.AddCommand(newOSCommand())
	rootCmd.AddCommand(newDisksCommand())
	rootCmd.AddCommand(newDevicesCommand())
	rootCmd.AddCommand(newAppsCommand())
	rootCmd.AddCommand(newHostnameCommand())
	rootCmd.AddCommand(versionCmd())
}

// Execute runs the CLI.
func Execute() error {
	return rootCmd.Execute()
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print CLI version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "Wendy CLI version %s\n", version())
		},
	}
}

func version() string {
	if v := os.Getenv("WENDY_VERSION"); v != "" {
		return v
	}
	return "0.1.0"
}
