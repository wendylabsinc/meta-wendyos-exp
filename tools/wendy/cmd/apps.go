package cmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/wendylabsinc/wendyos/tools/api/agentpb"
	"google.golang.org/grpc"
)

func newAppsCommand() *cobra.Command {
	appCmd := &cobra.Command{
		Use:   "apps",
		Short: "Manage applications on a WendyOS device",
	}
	appCmd.AddCommand(newAppsDeployCommand())
	appCmd.AddCommand(newAppsListCommand())
	appCmd.AddCommand(newAppsControlCommand("stop", agentpb.ActionStop))
	appCmd.AddCommand(newAppsControlCommand("restart", agentpb.ActionRestart))
	appCmd.AddCommand(newAppsControlCommand("delete", agentpb.ActionDelete))
	return appCmd
}

func newAppsDeployCommand() *cobra.Command {
	var (
		appID string
		image string
		args  []string
		envs  []string
		force bool
	)

	cmd := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy or redeploy an application container",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if appID == "" || image == "" {
				return fmt.Errorf("--app-id and --image are required")
			}
			envMap := make(map[string]string)
			for _, kv := range envs {
				parts := strings.SplitN(kv, "=", 2)
				if len(parts) != 2 {
					return fmt.Errorf("invalid env %q (want key=value)", kv)
				}
				envMap[parts[0]] = parts[1]
			}
			req := &agentpb.DeployAppRequest{
				Spec: &agentpb.AppSpec{
					AppID: appID,
					Image: image,
					Args:  args,
					Env:   envMap,
				},
				ForceRestart: force,
			}
			return withAgent(cmd, func(client agentpb.WendyAgentClient) error {
				ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Minute)
				defer cancel()
				resp, err := client.DeployApp(ctx, req)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "App %s deployed (%s)\n", resp.AppID, resp.Status)
				return nil
			})
		},
	}

	cmd.Flags().StringVar(&appID, "app-id", "", "application identifier")
	cmd.Flags().StringVar(&image, "image", "", "container image reference")
	cmd.Flags().StringArrayVar(&args, "arg", nil, "additional argument for the container (repeatable)")
	cmd.Flags().StringArrayVar(&envs, "env", nil, "environment variable key=value (repeatable)")
	cmd.Flags().BoolVar(&force, "force-restart", true, "stop existing container before deploying")
	return cmd
}

func newAppsListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List application containers managed by wendy-agent",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withAgent(cmd, func(client agentpb.WendyAgentClient) error {
				ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Second)
				defer cancel()
				resp, err := client.GetApps(ctx, &agentpb.GetAppsRequest{})
				if err != nil {
					return err
				}
				if len(resp.Apps) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "No applications deployed.")
					return nil
				}
				for _, app := range resp.Apps {
					fmt.Fprintf(cmd.OutOrStdout(), "%-20s %-40s %-12s %s\n", app.AppID, app.Image, app.Status, app.ContainerID)
				}
				return nil
			})
		},
	}
}

func newAppsControlCommand(name string, action agentpb.ControlAction) *cobra.Command {
	var appID string
	return &cobra.Command{
		Use:   name,
		Short: fmt.Sprintf("%s an application container", strings.Title(name)),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if appID == "" {
				return fmt.Errorf("--app-id is required")
			}
			req := &agentpb.ControlAppRequest{
				AppID:  appID,
				Action: action,
			}
			return withAgent(cmd, func(client agentpb.WendyAgentClient) error {
				ctx, cancel := context.WithTimeout(cmd.Context(), 30*time.Second)
				defer cancel()
				resp, err := client.ControlApp(ctx, req)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "App %s -> %s\n", resp.AppID, resp.Status)
				return nil
			})
		},
		Args: cobra.NoArgs,
	}
}

func newHostnameCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "hostname [new-hostname]",
		Short: "Update a WendyOS device hostname via wendy-agent",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			newName := strings.TrimSpace(args[0])
			if newName == "" {
				return fmt.Errorf("hostname cannot be empty")
			}
			return withAgent(cmd, func(client agentpb.WendyAgentClient) error {
				ctx, cancel := context.WithTimeout(cmd.Context(), 30*time.Second)
				defer cancel()
				resp, err := client.UpdateHostname(ctx, &agentpb.UpdateHostnameRequest{Hostname: newName})
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Hostname updated to %s\n", resp.Hostname)
				return nil
			})
		},
	}
}

func withAgent(cmd *cobra.Command, fn func(agentpb.WendyAgentClient) error) error {
	addr := flagAgentAddr
	if flagVerbose {
		fmt.Fprintf(cmd.ErrOrStderr(), "Connecting to agent at %s\n", addr)
	}
	opts := agentpb.DialOptions()
	conn, err := grpc.Dial(addr, opts...)
	if err != nil {
		return fmt.Errorf("dial agent: %w", err)
	}
	defer conn.Close()
	client := agentpb.NewWendyAgentClient(conn)
	return fn(client)
}
