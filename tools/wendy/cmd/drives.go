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
    Name     string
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
        label := strings.TrimSpace(model)
        if label == "" {
            label = name
        }
        drives = append(drives, drive{
            Path:     fmt.Sprintf("/dev/%s", name),
            Name:     label,
            Info:     size,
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
        status, err := diskutilInfo(ctx, path)
        if err != nil {
            // treat as internal if status unknown
            status.External = false
        }
        if !status.External && !includeInternal {
            continue
        }
        drives = append(drives, drive{
            Path:     path,
            Name:     status.Name,
            Info:     status.Size,
            External: status.External,
        })
    }
    return drives, nil
}

type diskutilStatus struct {
    External bool
    Name     string
    Size     string
}

func diskutilInfo(ctx context.Context, disk string) (diskutilStatus, error) {
    cmd := exec.CommandContext(ctx, "diskutil", "info", disk)
    out, err := cmd.Output()
    if err != nil {
        return diskutilStatus{}, err
    }
    status := diskutilStatus{}
    scanner := bufio.NewScanner(bytes.NewReader(out))
    for scanner.Scan() {
        line := strings.TrimSpace(scanner.Text())
        if strings.HasPrefix(line, "Device Location:") {
            loc := strings.TrimSpace(strings.TrimPrefix(line, "Device Location:"))
            switch {
            case strings.Contains(loc, "External"):
                status.External = true
            case strings.Contains(loc, "Internal"), strings.Contains(loc, "Virtual"):
                status.External = false
            }
        }
        if strings.HasPrefix(line, "Internal:") {
            status.External = strings.Contains(line, "No")
        }
        if strings.HasPrefix(line, "Device / Media Name:") {
            status.Name = strings.TrimSpace(strings.TrimPrefix(line, "Device / Media Name:"))
        }
        if strings.HasPrefix(line, "Disk Size:") {
            status.Size = strings.TrimSpace(strings.TrimPrefix(line, "Disk Size:"))
        }
    }
    if status.Name == "" {
        status.Name = disk
    }
    if status.Size == "" {
        status.Size = ""
    }
    return status, nil
}
