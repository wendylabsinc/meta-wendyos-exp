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
	"runtime"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

const (
	outDirName = "out"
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
		rebuild   bool
		deviceID  string
		imagePath string
		diskPath  string
	)

	c := &cobra.Command{
		Use:   "install",
		Short: "Interactively build and flash a WendyOS image",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			dev, err := selectDevice(cmd, deviceID)
			if err != nil {
				return err
			}
			if dev == nil {
				return errors.New("no device selected")
			}

			resolvedImage, err := resolveImage(ctx, cmd, dev, rebuild, imagePath)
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
				return flashWithDD(ctx, cmd, resolvedImage, targetDrive.Path)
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

func resolveImage(ctx context.Context, cmd *cobra.Command, dev *deviceSpec, rebuild bool, override string) (string, error) {
	if override != "" {
		path := override
		if !filepath.IsAbs(path) {
			path = filepath.Join(projectRoot(), path)
		}
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("image %s not found: %w", path, err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Using provided image: %s\n", path)
		return path, nil
	}
	outPath := filepath.Join(projectRoot(), outDirName, dev.ImagePath)
	if _, err := os.Stat(outPath); err == nil && !rebuild {
		fmt.Fprintf(cmd.OutOrStdout(), "Using cached image: %s\n", outPath)
		return outPath, nil
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Building WendyOS for %s...\n", dev.Name)
	if err := runMake(ctx, cmd, dev.ID); err != nil {
		return "", err
	}
	if _, err := os.Stat(outPath); err != nil {
		return "", fmt.Errorf("expected image at %s after build", outPath)
	}
	return outPath, nil
}

func runMake(ctx context.Context, cmd *cobra.Command, deviceID string) error {
	makeCmd := exec.CommandContext(ctx, "make", "build", fmt.Sprintf("DEVICE=%s", deviceID))
	makeCmd.Dir = projectRoot()
	makeCmd.Stdout = cmd.OutOrStdout()
	makeCmd.Stderr = cmd.ErrOrStderr()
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

func flashWithDD(ctx context.Context, cmd *cobra.Command, imagePath, targetDevice string) error {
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

	if err := ejectDrive(ctx, cmd, targetDevice); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: failed to eject drive: %v\n", err)
	}

	return nil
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
