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
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\n", d.Hostname, d.Address, d.Interface, d.DeviceType)
			}
			return nil
		},
	}
}

type discoveredDevice struct {
	Hostname   string
	Address    string
	Interface  string
	DeviceType string
}

func discoverDevices(ctx context.Context) ([]discoveredDevice, error) {
	cmd := exec.CommandContext(ctx, "avahi-browse", "-rtp", "_wendyos._tcp")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("avahi-browse failed: %w", err)
	}
	var result []discoveredDevice
	scanner := bufio.NewScanner(bytes.NewReader(out))
	var current *discoveredDevice
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "="):
			if current != nil && current.Address != "" {
				result = append(result, *current)
			}
			current = &discoveredDevice{}
			if fields := strings.Split(line, ";"); len(fields) >= 2 {
				current.Interface = strings.TrimSpace(strings.TrimPrefix(fields[1], ":"))
			}
		case current != nil && strings.Contains(line, "hostname ="):
			host := strings.TrimSpace(strings.TrimPrefix(line, "\thostname = "))
			host = strings.Trim(host, "[]")
			host = strings.TrimSuffix(host, ".")
			current.Hostname = host
		case current != nil && strings.Contains(line, "address ="):
			addr := strings.TrimSpace(strings.TrimPrefix(line, "\taddress = "))
			addr = strings.Trim(addr, "[]")
			current.Address = addr
		case current != nil && strings.Contains(line, "txt ="):
			txt := strings.TrimSpace(strings.TrimPrefix(line, "\ttxt = "))
			txt = strings.TrimPrefix(txt, "[")
			txt = strings.TrimSuffix(txt, "]")
			if txt == "" {
				continue
			}
			entries := strings.Split(txt, "\",\"")
			for _, entry := range entries {
				entry = strings.Trim(entry, "\"")
				if strings.HasPrefix(entry, "device=") {
					current.DeviceType = strings.TrimPrefix(entry, "device=")
				}
			}
		}
	}
	if current != nil && current.Address != "" {
		result = append(result, *current)
	}
	return result, nil
}
