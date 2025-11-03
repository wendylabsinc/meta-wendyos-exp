package cmd

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

func newDisksCommand() *cobra.Command {
	disksCmd := &cobra.Command{
		Use:   "disks",
		Short: "List removable disks on the host",
	}
	disksCmd.AddCommand(newDisksListCommand())
	return disksCmd
}

func newDisksListCommand() *cobra.Command {
	var includeAll bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List detected disks",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Second)
			defer cancel()
			drives, err := discoverDrives(ctx, includeAll)
			if err != nil {
				return err
			}
			if len(drives) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No drives detected.")
				return nil
			}
			for _, d := range drives {
				external := "external"
				if !d.External {
					external = "internal"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", d.Path, external, d.Info)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&includeAll, "all", false, "include internal disks")
	return cmd
}
