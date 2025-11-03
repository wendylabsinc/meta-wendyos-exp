package cmd

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func newDevicesCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "devices",
		Short: "Discover WendyOS devices on the local network",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Second)
			defer cancel()
			devs, err := discoverDevices(ctx)
			if err != nil {
				return err
			}
			if len(devs) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No WendyOS devices found via Avahi.")
				return nil
			}
			for _, d := range devs {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", d.Hostname, d.Address, d.Interface)
			}
			return nil
		},
	}
}

type discoveredDevice struct {
	Hostname  string
	Address   string
	Interface string
}

func discoverDevices(ctx context.Context) ([]discoveredDevice, error) {
	cmd := exec.CommandContext(ctx, "avahi-browse", "-rt", "_workstation._tcp")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("avahi-browse failed: %w", err)
	}
	var result []discoveredDevice
	scanner := bufio.NewScanner(bytes.NewReader(out))
	var current discoveredDevice
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "=") {
			current = discoveredDevice{}
			parts := strings.Fields(line)
			if len(parts) >= 7 {
				current.Interface = parts[3]
				current.Hostname = strings.TrimSuffix(parts[6], ".")
			}
			continue
		}
		if strings.Contains(line, "address =") {
			current.Address = strings.TrimSpace(strings.TrimPrefix(line, "\taddress = "))
			result = append(result, current)
		}
	}
	return result, nil
}
