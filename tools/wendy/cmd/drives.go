package cmd

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

type drive struct {
	Path     string
	Info     string
	External bool
}

func discoverDrives(ctx context.Context, includeInternal bool) ([]drive, error) {
	switch runtime.GOOS {
	case "darwin":
		return discoverDrivesMac(ctx, includeInternal)
	case "linux":
		return discoverDrivesLinux(ctx, includeInternal)
	default:
		return nil, fmt.Errorf("drive discovery not supported on %s", runtime.GOOS)
	}
}

func discoverDrivesLinux(ctx context.Context, includeInternal bool) ([]drive, error) {
	cmd := exec.CommandContext(ctx, "lsblk", "-d", "-n", "-o", "NAME,SIZE,RM,MODEL", "-e", "7,11")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("lsblk failed: %w", err)
	}
	var drives []drive
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		name, size, removable := fields[0], fields[1], fields[2]
		model := ""
		if len(fields) > 3 {
			model = fields[3]
		}
		external := removable == "1"
		if !external && !includeInternal {
			continue
		}
		drives = append(drives, drive{
			Path:     fmt.Sprintf("/dev/%s", name),
			Info:     fmt.Sprintf("%s %s", size, model),
			External: external,
		})
	}
	return drives, nil
}

func discoverDrivesMac(ctx context.Context, includeInternal bool) ([]drive, error) {
	cmd := exec.CommandContext(ctx, "diskutil", "list")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("diskutil list failed: %w", err)
	}
	var drives []drive
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "/dev/disk") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		path := fields[0]
		external, err := diskutilIsExternal(ctx, path)
		if err != nil {
			// treat as internal if status unknown
			external = false
		}
		if !external && !includeInternal {
			continue
		}
		info := strings.TrimSpace(strings.TrimPrefix(line, path))
		drives = append(drives, drive{
			Path:     path,
			Info:     info,
			External: external,
		})
	}
	return drives, nil
}

func diskutilIsExternal(ctx context.Context, disk string) (bool, error) {
	cmd := exec.CommandContext(ctx, "diskutil", "info", disk)
	out, err := cmd.Output()
	if err != nil {
		return false, err
	}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "Device Location:") {
			return strings.Contains(line, "External"), nil
		}
		if strings.HasPrefix(line, "Internal:") {
			return strings.Contains(line, "No"), nil
		}
	}
	return false, nil
}
