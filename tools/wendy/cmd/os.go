package cmd

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

const (
	outDirName          = "out"
	hostnameMarkerDir   = "wendy"
	hostnameMarkerFile  = "hostname.txt"
	hostnameMarkerPerms = 0o644
)

type deviceSpec struct {
	ID          string
	Name        string
	Description string
	ImagePath   string
	FlashMethod string
	ScriptPath  string
}

func newOSCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "os",
		Short: "Build and flash WendyOS images",
	}
	cmd.AddCommand(newOSInstallCommand())
	return cmd
}

func newOSInstallCommand() *cobra.Command {
	var (
		rebuild       bool
		deviceID      string
		imagePath     string
		diskPath      string
		hostnameInput string
	)

	c := &cobra.Command{
		Use:          "install",
		Short:        "Interactively build and flash a WendyOS image",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			dev, err := selectDevice(cmd, deviceID)
			if err != nil {
				return err
			}
			if dev == nil {
				return errors.New("no device selected")
			}

			host, err := determineHostname(cmd, dev, hostnameInput)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Using hostname: %s\n", host)

			resolvedImage, err := resolveImage(ctx, cmd, dev, rebuild, imagePath, host)
			if err != nil {
				return err
			}

			switch dev.FlashMethod {
			case "dd":
				if runtime.GOOS == "windows" {
					return errors.New("USB flashing via dd is not supported on Windows")
				}
				if err := requireSudo(cmd); err != nil {
					return err
				}
				targetDrive, err := resolveDrive(cmd, diskPath)
				if err != nil {
					return err
				}
				return flashWithDD(ctx, cmd, resolvedImage, targetDrive.Path, host, dev.Name)
			case "script":
				return runFlashScript(ctx, cmd, dev.ScriptPath)
			default:
				return fmt.Errorf("unsupported flash method %q", dev.FlashMethod)
			}
		},
	}

	c.Flags().BoolVar(&rebuild, "rebuild", false, "force rebuild even if cached artifact exists")
	c.Flags().StringVar(&deviceID, "device", "", "device ID (pi0w2|pi5|orin-nano)")
	c.Flags().StringVar(&imagePath, "image", "", "override image path to flash")
	c.Flags().StringVar(&diskPath, "disk", "", "target disk (non-interactive)")
	c.Flags().StringVar(&hostnameInput, "hostname", "", "device hostname (non-interactive)")
	return c
}

func selectDevice(cmd *cobra.Command, deviceID string) (*deviceSpec, error) {
	items := deviceListItems()
	if deviceID != "" {
		for _, it := range items {
			if it.spec != nil && it.spec.ID == deviceID {
				return it.spec, nil
			}
		}
		return nil, fmt.Errorf("unknown device ID %q", deviceID)
	}
	model := newSelectionModel("Select target device", items)
	if err := runBubbleTea(cmd, model); err != nil {
		return nil, err
	}
	if model.err != nil {
		return nil, model.err
	}
	if model.choice < 0 || model.choice >= len(items) {
		return nil, errors.New("no device chosen")
	}
	return items[model.choice].spec, nil
}

func deviceListItems() []listItem {
	outDir := filepath.Join(projectRoot(), outDirName)
	checkExists := func(path string) bool {
		if path == "" {
			return false
		}
		_, err := os.Stat(filepath.Join(outDir, path))
		return err == nil
	}
	devs := []deviceSpec{
		{
			ID:          "pi0w2",
			Name:        "Raspberry Pi Zero 2 W",
			Description: "64-bit WendyOS image for Pi Zero 2 W",
			ImagePath:   "wendyos-image-raspberrypi0-2w-64.rootfs.wic.gz",
			FlashMethod: "dd",
		},
		{
			ID:          "pi5",
			Name:        "Raspberry Pi 5",
			Description: "Optimized WendyOS image for Pi 5",
			ImagePath:   "wendyos-image-raspberrypi5.rootfs.wic.gz",
			FlashMethod: "dd",
		},
		{
			ID:          "orin-nano",
			Name:        "Jetson Orin Nano",
			Description: "TegraFlash package with GPU access enabled",
			ImagePath:   "wendyos-image-jetson-orin-nano-devkit.rootfs.tegraflash.tar.gz",
			FlashMethod: "script",
			ScriptPath:  "flash-orin-nano.sh",
		},
	}
	items := make([]listItem, 0, len(devs))
	for i := range devs {
		d := devs[i]
		status := "not built"
		if checkExists(d.ImagePath) {
			status = "cached"
		}
		items = append(items, listItem{
			title:       fmt.Sprintf("%s (%s)", d.Name, d.ID),
			description: fmt.Sprintf("%s — %s", d.Description, status),
			spec:        &devs[i],
		})
	}
	return items
}

func determineHostname(cmd *cobra.Command, dev *deviceSpec, override string) (string, error) {
	defaultHost, err := normalizeHostname(defaultHostnameForDevice(dev))
	if err != nil {
		return "", err
	}
	if override != "" {
		return normalizeHostname(override)
	}
	if !isTerminal(cmd.InOrStdin()) || !isTerminal(cmd.OutOrStdout()) {
		return defaultHost, nil
	}
	model := newHostnameModel(fmt.Sprintf("Set hostname for %s", dev.Name), defaultHost)
	if err := runBubbleTea(cmd, model); err != nil {
		return "", err
	}
	if model.err != nil {
		return "", model.err
	}
	value := strings.TrimSpace(model.value)
	if value == "" {
		return defaultHost, nil
	}
	return normalizeHostname(value)
}

func defaultHostnameForDevice(dev *deviceSpec) string {
	base := fmt.Sprintf("wendyos-%s", strings.ToLower(dev.ID))
	base = strings.ReplaceAll(base, "_", "-")
	base = strings.ReplaceAll(base, " ", "-")
	return base
}

func normalizeHostname(input string) (string, error) {
	host := strings.TrimSpace(input)
	if len(host) < 3 {
		return "", errors.New("hostname must be at least 3 characters")
	}
	if len(host) > 253 {
		return "", errors.New("hostname must be 253 characters or fewer")
	}
	for _, r := range host {
		if unicode.IsSpace(r) {
			return "", errors.New("hostname cannot contain whitespace")
		}
	}
	lowered := strings.ToLower(host)
	labels := strings.Split(lowered, ".")
	if len(labels) == 0 {
		return "", errors.New("invalid hostname")
	}
	for _, label := range labels {
		if len(label) == 0 {
			return "", errors.New("hostname labels cannot be empty")
		}
		if len(label) > 63 {
			return "", errors.New("hostname labels must be 63 characters or fewer")
		}
		for i, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return "", fmt.Errorf("invalid character %q in hostname", r)
			}
			if (i == 0 || i == len(label)-1) && r == '-' {
				return "", errors.New("hostname labels cannot start or end with a hyphen")
			}
		}
	}
	return lowered, nil
}

func resolveImage(ctx context.Context, cmd *cobra.Command, dev *deviceSpec, rebuild bool, override string, hostname string) (string, error) {
	if override != "" {
		path := override
		if !filepath.IsAbs(path) {
			path = filepath.Join(projectRoot(), path)
		}
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("image %s not found: %w", path, err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Using provided image: %s\n", path)
		if hostname != "" {
			fmt.Fprintf(cmd.ErrOrStderr(), "Warning: custom hostname %q is not applied when using a pre-built image override.\n", hostname)
		}
		return path, nil
	}
	outPath := filepath.Join(projectRoot(), outDirName, dev.ImagePath)
	metaPath := hostnameMetadataPath(dev.ID)
	hostMatchesCache := false
	if hostname != "" {
		if cached, err := readHostnameMetadata(metaPath); err == nil {
			if cached == hostname {
				hostMatchesCache = true
			}
		}
	}
	if _, err := os.Stat(outPath); err == nil && !rebuild {
		if hostMatchesCache {
			fmt.Fprintf(cmd.OutOrStdout(), "Using cached image: %s (hostname %s)\n", outPath, hostname)
			return outPath, nil
		}
		if hostname != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "Cached image found at %s, but hostname differs; rebuilding...\n", outPath)
			rebuild = true
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), "Using cached image: %s\n", outPath)
			return outPath, nil
		}
	}

	if !rebuild {
		// No cached image; fall through to build
		fmt.Fprintf(cmd.OutOrStdout(), "No cached image detected; building WendyOS for %s with hostname %s...\n", dev.Name, hostname)
	} else {
		fmt.Fprintf(cmd.OutOrStdout(), "Building WendyOS for %s with hostname %s...\n", dev.Name, hostname)
	}

	if err := runMake(ctx, cmd, dev.ID, hostname); err != nil {
		return "", err
	}
	if _, err := os.Stat(outPath); err != nil {
		return "", fmt.Errorf("expected image at %s after build", outPath)
	}
	if hostname != "" {
		if err := writeHostnameMetadata(metaPath, hostname); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "Warning: failed to persist hostname metadata: %v\n", err)
		}
	}
	return outPath, nil
}

func hostnameMetadataPath(deviceID string) string {
	filename := fmt.Sprintf(".hostname-%s", strings.ReplaceAll(deviceID, string(os.PathSeparator), "_"))
	return filepath.Join(projectRoot(), outDirName, filename)
}

func readHostnameMetadata(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func writeHostnameMetadata(path, hostname string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(hostname+"\n"), 0o644)
}

func runMake(ctx context.Context, cmd *cobra.Command, deviceID, hostname string) error {
	makeCmd := exec.CommandContext(ctx, "make", "build", fmt.Sprintf("DEVICE=%s", deviceID))
	makeCmd.Dir = projectRoot()
	makeCmd.Stdout = cmd.OutOrStdout()
	makeCmd.Stderr = cmd.ErrOrStderr()
	env := os.Environ()
	if hostname != "" {
		env = append(env, fmt.Sprintf("WENDY_HOSTNAME=%s", hostname))
	}
	makeCmd.Env = env
	return makeCmd.Run()
}

func resolveDrive(cmd *cobra.Command, override string) (*drive, error) {
	if override != "" {
		if _, err := os.Stat(override); err != nil {
			return nil, fmt.Errorf("disk %s not accessible: %w", override, err)
		}
		return &drive{Path: override, Info: "(provided)"}, nil
	}
	ctx := cmd.Context()
	drives, err := discoverDrives(ctx, false)
	if err != nil {
		return nil, err
	}
	if len(drives) == 0 {
		showNoDrivesMessage(cmd)
		return nil, errors.New("no removable drives detected")
	}
	items := make([]listItem, 0, len(drives))
	for i := range drives {
		d := drives[i]
		items = append(items, listItem{
			title:       d.Path,
			description: d.Info,
			drive:       &drives[i],
		})
	}
	model := newSelectionModel("Select target drive (all data will be erased)", items)
	if err := runBubbleTea(cmd, model); err != nil {
		return nil, err
	}
	if model.err != nil {
		return nil, model.err
	}
	if model.choice < 0 || model.choice >= len(items) {
		return nil, errors.New("no drive selected")
	}
	return items[model.choice].drive, nil
}

func requireSudo(cmd *cobra.Command) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	if os.Geteuid() == 0 {
		return nil
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Requesting sudo privileges for device flashing...")
	sudo := exec.Command("sudo", "-v")
	sudo.Stdout = cmd.OutOrStdout()
	sudo.Stderr = cmd.ErrOrStderr()
	return sudo.Run()
}

func flashWithDD(ctx context.Context, cmd *cobra.Command, imagePath, targetDevice, hostname, deviceName string) error {
	fullPath := imagePath
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(projectRoot(), outDirName, imagePath)
	}
	if _, err := os.Stat(fullPath); err != nil {
		return fmt.Errorf("image not found: %s", fullPath)
	}
	if err := prepareDrive(ctx, cmd, targetDevice); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: failed to prepare drive %s (%v)\n", targetDevice, err)
	}
	total, err := uncompressedSize(fullPath)
	if err != nil {
		return err
	}
	ddCmd := fmt.Sprintf("sudo dd of=%s bs=4M conv=fsync status=progress", shellQuote(targetDevice))
	var execCmd *exec.Cmd
	if strings.HasSuffix(fullPath, ".gz") {
		execCmd = exec.CommandContext(ctx, "bash", "-lc", fmt.Sprintf("gzip -dc %s | %s", shellQuote(fullPath), ddCmd))
	} else {
		execCmd = exec.CommandContext(ctx, "bash", "-lc", fmt.Sprintf("%s if=%s", ddCmd, shellQuote(fullPath)))
	}

	stderrPipe, err := execCmd.StderrPipe()
	if err != nil {
		return err
	}
	stdout, err := execCmd.StdoutPipe()
	if err != nil {
		return err
	}

	if err := execCmd.Start(); err != nil {
		return err
	}

	var stderrBuf bytes.Buffer
	stderr := io.TeeReader(stderrPipe, &stderrBuf)

	updateCh := make(chan tea.Msg)
	go readDDOutput(stderr, updateCh, total)
	go drain(stdout)

	model := newFlashModel(total, updateCh)
	if err := runBubbleTea(cmd, model); err != nil {
		return err
	}
	if model.err != nil {
		return model.err
	}

	if err := execCmd.Wait(); err != nil {
		msg := strings.TrimSpace(stderrBuf.String())
		if msg != "" {
			return fmt.Errorf("%v: %s", err, msg)
		}
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Syncing filesystem...")
	if err := exec.CommandContext(ctx, "sync").Run(); err != nil {
		return err
	}

	if err := injectHostnameMarker(ctx, cmd, targetDevice, hostname); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: failed to stage hostname for first boot: %v\n", err)
	}

	if err := ejectDrive(ctx, cmd, targetDevice); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: failed to eject drive: %v\n", err)
	} else {
		fmt.Fprintf(cmd.OutOrStdout(), "Disk is ejected. Ready for putting it in your %s! 🎉\n", deviceName)
	}

	return nil
}

func injectHostnameMarker(ctx context.Context, cmd *cobra.Command, devicePath, hostname string) error {
	if hostname == "" {
		return nil
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Staging hostname for first boot...")
	switch runtime.GOOS {
	case "darwin":
		return injectHostnameDarwin(ctx, devicePath, hostname)
	case "linux":
		return injectHostnameLinux(ctx, devicePath, hostname)
	default:
		return fmt.Errorf("hostname staging unsupported on %s", runtime.GOOS)
	}
}

func injectHostnameDarwin(ctx context.Context, devicePath, hostname string) error {
	partition, err := findDarwinBootPartition(ctx, devicePath)
	if err != nil {
		return err
	}
	mountPoint, alreadyMounted, err := ensureDarwinMount(ctx, partition)
	if err != nil {
		return err
	}
	if !alreadyMounted {
		defer exec.CommandContext(ctx, "sudo", "diskutil", "unmount", partition).Run()
	}
	if err := stageHostnameAtPath(mountPoint, hostname); err != nil {
		return err
	}
	if !alreadyMounted {
		if out, err := exec.CommandContext(ctx, "sudo", "diskutil", "unmount", partition).CombinedOutput(); err != nil {
			return fmt.Errorf("diskutil unmount %s: %v: %s", partition, err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func findDarwinBootPartition(ctx context.Context, devicePath string) (string, error) {
	out, err := exec.CommandContext(ctx, "diskutil", "list", devicePath).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("diskutil list %s: %v: %s", devicePath, err, strings.TrimSpace(string(out)))
	}
	re := regexp.MustCompile(`disk[0-9]+s[0-9]+`)
	matches := re.FindAllString(string(out), -1)
	if len(matches) == 0 {
		return "", fmt.Errorf("no partitions detected on %s", devicePath)
	}
	base := strings.TrimPrefix(devicePath, "/dev/")
	base = strings.TrimPrefix(base, "r")
	for _, m := range matches {
		if strings.HasPrefix(m, base) && strings.HasSuffix(m, "s1") {
			return "/dev/" + m, nil
		}
	}
	for _, m := range matches {
		if strings.HasPrefix(m, base) {
			return "/dev/" + m, nil
		}
	}
	return "/dev/" + matches[0], nil
}

func ensureDarwinMount(ctx context.Context, partition string) (string, bool, error) {
	mountPoint, err := darwinMountPoint(ctx, partition)
	if err != nil {
		return "", false, err
	}
	if mountPoint != "" {
		return mountPoint, true, nil
	}
	if out, err := exec.CommandContext(ctx, "sudo", "diskutil", "mount", partition).CombinedOutput(); err != nil {
		return "", false, fmt.Errorf("diskutil mount %s: %v: %s", partition, err, strings.TrimSpace(string(out)))
	}
	mountPoint, err = darwinMountPoint(ctx, partition)
	if err != nil {
		return "", false, err
	}
	if mountPoint == "" {
		return "", false, fmt.Errorf("diskutil mount %s succeeded but mount point unavailable", partition)
	}
	return mountPoint, false, nil
}

func darwinMountPoint(ctx context.Context, partition string) (string, error) {
	out, err := exec.CommandContext(ctx, "diskutil", "info", partition).Output()
	if err != nil {
		return "", err
	}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "Mount Point:") {
			mp := strings.TrimSpace(strings.TrimPrefix(line, "Mount Point:"))
			if mp == "" || mp == "Not mounted" || mp == "-" || mp == "(null)" {
				return "", nil
			}
			return mp, nil
		}
	}
	return "", nil
}

func injectHostnameLinux(ctx context.Context, devicePath, hostname string) error {
	partition, err := findLinuxBootPartition(ctx, devicePath)
	if err != nil {
		return err
	}
	mountPoint, err := os.MkdirTemp("", "wendy-hostname-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(mountPoint)

	if out, err := exec.CommandContext(ctx, "sudo", "mount", partition, mountPoint).CombinedOutput(); err != nil {
		return fmt.Errorf("mount %s: %v: %s", partition, err, strings.TrimSpace(string(out)))
	}
	defer exec.CommandContext(ctx, "sudo", "umount", mountPoint).Run()

	if err := stageHostnameAtPath(mountPoint, hostname); err != nil {
		return err
	}
	if out, err := exec.CommandContext(ctx, "sudo", "sync").CombinedOutput(); err != nil {
		return fmt.Errorf("sync failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func findLinuxBootPartition(ctx context.Context, devicePath string) (string, error) {
	out, err := exec.CommandContext(ctx, "lsblk", "-ln", "-o", "PATH,TYPE", devicePath).Output()
	if err != nil {
		return "", fmt.Errorf("lsblk %s: %v", devicePath, err)
	}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		if fields[1] == "part" {
			return fields[0], nil
		}
	}
	base := filepath.Base(devicePath)
	var candidate string
	switch {
	case strings.HasPrefix(base, "mmcblk"), strings.HasPrefix(base, "nvme"):
		candidate = devicePath + "p1"
	default:
		candidate = devicePath + "1"
	}
	if _, err := os.Stat(candidate); err == nil {
		return candidate, nil
	}
	return "", fmt.Errorf("unable to locate boot partition for %s", devicePath)
}

func stageHostnameAtPath(basePath, hostname string) error {
	targetDir := filepath.Join(basePath, hostnameMarkerDir)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	markerPath := filepath.Join(targetDir, hostnameMarkerFile)
	return os.WriteFile(markerPath, []byte(hostname+"\n"), hostnameMarkerPerms)
}

func runFlashScript(ctx context.Context, cmd *cobra.Command, script string) error {
	full := script
	if !filepath.IsAbs(full) {
		full = filepath.Join(projectRoot(), outDirName, script)
	}
	if _, err := os.Stat(full); err != nil {
		return fmt.Errorf("flash script not found: %s", full)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Running Jetson flash helper: %s\n", full)
	flash := exec.CommandContext(ctx, "bash", full)
	flash.Dir = projectRoot()
	flash.Stdout = cmd.OutOrStdout()
	flash.Stderr = cmd.ErrOrStderr()
	return flash.Run()
}

func prepareDrive(ctx context.Context, cmd *cobra.Command, drive string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.CommandContext(ctx, "sudo", "diskutil", "unmountDisk", drive).Run()
	case "linux":
		if err := exec.CommandContext(ctx, "sudo", "umount", drive).Run(); err == nil {
			return nil
		}
		return exec.CommandContext(ctx, "sudo", "umount", drive+"*").Run()
	default:
		return nil
	}
}

func ejectDrive(ctx context.Context, cmd *cobra.Command, drive string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.CommandContext(ctx, "sudo", "diskutil", "eject", drive).Run()
	case "linux":
		// Try udisksctl first, fallback to eject
		if err := exec.CommandContext(ctx, "sudo", "udisksctl", "power-off", "-b", drive).Run(); err == nil {
			return nil
		}
		return exec.CommandContext(ctx, "sudo", "eject", drive).Run()
	default:
		fmt.Fprintf(cmd.OutOrStdout(), "Please safely remove %s manually.\n", drive)
		return nil
	}
}

func showNoDrivesMessage(cmd *cobra.Command) {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("208"))
	textStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	fmt.Fprintln(cmd.OutOrStdout())
	fmt.Fprintln(cmd.OutOrStdout(), titleStyle.Render("No removable drives detected"))
	fmt.Fprintln(cmd.OutOrStdout())
	fmt.Fprintln(cmd.OutOrStdout(), textStyle.Render("Please insert an SD card or USB drive and try again."))
	fmt.Fprintln(cmd.OutOrStdout(), textStyle.Render("You can also specify a disk manually with --disk /dev/sdX"))
	fmt.Fprintln(cmd.OutOrStdout())
}

// ---------- Bubble Tea helpers ----------

type listItem struct {
	title       string
	description string
	spec        *deviceSpec
	drive       *drive
}

func (i listItem) Title() string       { return i.title }
func (i listItem) Description() string { return i.description }
func (i listItem) FilterValue() string { return i.title }

type selectionModel struct {
	list   list.Model
	choice int
	err    error
	ready  bool
}

func newSelectionModel(title string, items []listItem) *selectionModel {
	delegate := list.NewDefaultDelegate()
	m := list.New([]list.Item{}, delegate, 0, 0)
	m.Title = title
	for _, it := range items {
		m.InsertItem(len(m.Items()), it)
	}
	return &selectionModel{list: m, choice: -1}
}

func (m *selectionModel) Init() tea.Cmd { return nil }

func (m *selectionModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.list.SetSize(msg.Width, msg.Height-2)
		m.ready = true
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			if it, ok := m.list.SelectedItem().(listItem); ok {
				if it.spec != nil || it.drive != nil {
					m.choice = m.list.Index()
					return m, tea.Quit
				}
			}
		case "ctrl+c", "esc":
			m.err = errors.New("selection cancelled")
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m *selectionModel) View() string {
	if !m.ready {
		return "\n  Loading..."
	}
	return m.list.View()
}

type hostnameModel struct {
	prompt       string
	input        textinput.Model
	value        string
	defaultValue string
	err          error
}

func newHostnameModel(prompt, initial string) *hostnameModel {
	ti := textinput.New()
	ti.Placeholder = initial
	ti.SetValue(initial)
	ti.CursorEnd()
	ti.CharLimit = 253
	ti.Prompt = ""
	ti.Width = maxInt(len(initial)+4, 24)
	return &hostnameModel{
		prompt:       prompt,
		input:        ti,
		value:        initial,
		defaultValue: initial,
	}
}

func (m *hostnameModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m *hostnameModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			m.value = strings.TrimSpace(m.input.Value())
			if m.value == "" {
				m.value = m.defaultValue
			}
			return m, tea.Quit
		case "ctrl+c", "esc":
			m.err = errors.New("hostname selection cancelled")
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *hostnameModel) View() string {
	title := lipgloss.NewStyle().Bold(true).Render(m.prompt)
	help := lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render("(enter to confirm, esc to cancel)")
	return fmt.Sprintf("\n%s\n\n%s\n\n%s\n", title, m.input.View(), help)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func runBubbleTea(cmd *cobra.Command, model tea.Model) error {
	program := tea.NewProgram(model)
	if _, err := program.Run(); err != nil {
		if errors.Is(err, tea.ErrProgramKilled) {
			return fmt.Errorf("operation cancelled")
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: interactive mode failed (%v). Falling back to non-interactive output.\n", err)
	}
	return nil
}

// ---------- Flash progress ----------

type progressMsg struct {
	bytesWritten float64
}

type progressErrMsg struct {
	err error
}

type progressDoneMsg struct{}

type flashModel struct {
	total    float64
	progress progress.Model
	current  float64
	updates  <-chan tea.Msg
	done     bool
	err      error
}

func newFlashModel(total int64, updates <-chan tea.Msg) *flashModel {
	p := progress.New(progress.WithDefaultGradient())
	return &flashModel{total: float64(total), progress: p, updates: updates}
}

func (m *flashModel) Init() tea.Cmd {
	return waitForUpdate(m.updates)
}

func (m *flashModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case progressMsg:
		m.current = msg.bytesWritten
		cmds := []tea.Cmd{}
		if m.total > 0 {
			percent := m.current / m.total
			if percent > 1 {
				percent = 1
			}
			cmds = append(cmds, m.progress.SetPercent(percent))
		}
		cmds = append(cmds, waitForUpdate(m.updates))
		return m, tea.Batch(cmds...)
	case progressErrMsg:
		m.err = msg.err
		return m, tea.Quit
	case progressDoneMsg:
		cmd := m.progress.SetPercent(1)
		return m, tea.Batch(cmd, tea.Quit)
	case progress.FrameMsg:
		progressModel, cmd := m.progress.Update(msg)
		m.progress = progressModel.(progress.Model)
		return m, cmd
	default:
		return m, waitForUpdate(m.updates)
	}
}

func (m *flashModel) View() string {
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Render("Flashing image...\n"))
	if m.total > 0 {
		b.WriteString(fmt.Sprintf("Written %.2f / %.2f MiB\n", m.current/1024/1024, m.total/1024/1024))
	} else {
		b.WriteString(fmt.Sprintf("Written %.2f MiB\n", m.current/1024/1024))
	}
	b.WriteString(m.progress.View())
	b.WriteString("\nPress Ctrl+C to cancel.")
	return b.String()
}

func waitForUpdate(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return progressDoneMsg{}
		}
		return msg
	}
}

func readDDOutput(r io.Reader, ch chan<- tea.Msg, total int64) {
	defer close(ch)
	scanner := bufio.NewScanner(r)
	scanner.Split(splitProgressLines)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if value, err := strconv.ParseFloat(line, 64); err == nil {
			ch <- progressMsg{bytesWritten: value}
			continue
		}
		if value := parseLeadingNumber(line); value >= 0 {
			ch <- progressMsg{bytesWritten: value}
		}
	}
	if err := scanner.Err(); err != nil {
		ch <- progressErrMsg{err: err}
	}
}

func drain(r io.Reader) {
	_, _ = io.Copy(io.Discard, r)
}

// ---------- Helpers ----------

func splitProgressLines(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, b := range data {
		if b == '\n' || b == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func parseLeadingNumber(line string) float64 {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return -1
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return -1
	}
	return value
}

func projectRoot() string {
	if env := os.Getenv("WENDY_REPO_ROOT"); env != "" {
		return env
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	path := cwd
	for i := 0; i < 6; i++ {
		if info, err := os.Stat(filepath.Join(path, "Makefile")); err == nil && !info.IsDir() {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
	}
	return cwd
}

func shellQuote(s string) string {
	return fmt.Sprintf("'%s'", strings.ReplaceAll(s, "'", "'\\''"))
}
