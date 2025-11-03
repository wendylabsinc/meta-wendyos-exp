package cmd

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const (
	outDirName = "out"
)

type deviceSpec struct {
	ID          string
	Name        string
	Description string
	ImagePath   string
	FlashMethod string // "dd" or "script"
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
		rebuild bool
	)

	c := &cobra.Command{
		Use:   "install",
		Short: "Interactively build and flash a WendyOS image",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			dev, err := pickDevice(cmd)
			if err != nil {
				return err
			}
			if dev == nil {
				return errors.New("no device selected")
			}

			if err := ensureImage(ctx, cmd, dev, rebuild); err != nil {
				return err
			}

			switch dev.FlashMethod {
			case "dd":
				if err := requireSudo(cmd); err != nil {
					return err
				}
				drive, err := pickDrive(cmd)
				if err != nil {
					return err
				}
				if drive == nil {
					return errors.New("no drive selected")
				}
				return flashWithDD(ctx, cmd, dev.ImagePath, drive.Path)
			case "script":
				return runFlashScript(ctx, cmd, dev.ScriptPath)
			default:
				return fmt.Errorf("unsupported flash method %q", dev.FlashMethod)
			}
		},
	}
	c.Flags().BoolVar(&rebuild, "rebuild", false, "force rebuild even if cached artifact exists")
	return c
}

func pickDevice(cmd *cobra.Command) (*deviceSpec, error) {
	items := deviceListItems()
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
			ImagePath:   "wendyos-pi0w2.img.gz",
			FlashMethod: "dd",
		},
		{
			ID:          "pi5",
			Name:        "Raspberry Pi 5",
			Description: "Optimized WendyOS image for Pi 5",
			ImagePath:   "wendyos-pi5.img.gz",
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
	for _, d := range devs {
		status := "not built"
		if checkExists(d.ImagePath) {
			status = "cached"
		}
		items = append(items, listItem{
			title:       fmt.Sprintf("%s (%s)", d.Name, d.ID),
			description: fmt.Sprintf("%s — %s", d.Description, status),
			spec:        &d,
		})
	}
	return items
}

func ensureImage(ctx context.Context, cmd *cobra.Command, dev *deviceSpec, rebuild bool) error {
	outPath := filepath.Join(projectRoot(), outDirName, dev.ImagePath)
	_, err := os.Stat(outPath)
	if err == nil && !rebuild {
		fmt.Fprintf(cmd.OutOrStdout(), "Using cached image: %s\n", outPath)
		return nil
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Building WendyOS for %s...\n", dev.Name)
	return runMake(ctx, cmd, dev.ID)
}

func runMake(ctx context.Context, cmd *cobra.Command, deviceID string) error {
	makeCmd := exec.CommandContext(ctx, "make", "build", fmt.Sprintf("DEVICE=%s", deviceID))
	makeCmd.Dir = projectRoot()
	makeCmd.Stdout = cmd.OutOrStdout()
	makeCmd.Stderr = cmd.ErrOrStderr()
	return makeCmd.Run()
}

type drive struct {
	Path string
	Info string
}

func pickDrive(cmd *cobra.Command) (*drive, error) {
	drives, err := discoverDrives(cmd.Context())
	if err != nil {
		return nil, err
	}
	if len(drives) == 0 {
		return nil, errors.New("no removable drives detected")
	}
	items := make([]listItem, 0, len(drives))
	for _, d := range drives {
		items = append(items, listItem{
			title:       d.Path,
			description: d.Info,
			drive:       &d,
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

func discoverDrives(ctx context.Context) ([]drive, error) {
	switch runtime.GOOS {
	case "darwin":
		return discoverDrivesMac(ctx)
	case "linux":
		return discoverDrivesLinux(ctx)
	default:
		return nil, fmt.Errorf("drive discovery not implemented for %s", runtime.GOOS)
	}
}

func discoverDrivesLinux(ctx context.Context) ([]drive, error) {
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
		if removable != "1" {
			continue
		}
		drives = append(drives, drive{
			Path: fmt.Sprintf("/dev/%s", name),
			Info: fmt.Sprintf("%s %s", size, model),
		})
	}
	return drives, nil
}

func discoverDrivesMac(ctx context.Context) ([]drive, error) {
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
		drives = append(drives, drive{
			Path: path,
			Info: strings.TrimSpace(strings.TrimPrefix(line, path)),
		})
	}
	return drives, nil
}

func requireSudo(cmd *cobra.Command) error {
	if os.Geteuid() == 0 {
		return nil
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Requesting sudo privileges for device flashing...")
	ask := exec.Command("sudo", "-v")
	ask.Stdout = cmd.OutOrStdout()
	ask.Stderr = cmd.ErrOrStderr()
	return ask.Run()
}

func flashWithDD(ctx context.Context, cmd *cobra.Command, imagePath, targetDevice string) error {
	fullPath := filepath.Join(projectRoot(), outDirName, imagePath)
	if _, err := os.Stat(fullPath); err != nil {
		return fmt.Errorf("image not found: %s", fullPath)
	}
	total, err := uncompressedSize(fullPath)
	if err != nil {
		return err
	}
	ddCmd := fmt.Sprintf("sudo dd of=%s bs=4M conv=fsync status=progress", quote(targetDevice))
	var execCmd *exec.Cmd
	if strings.HasSuffix(imagePath, ".gz") {
		cmdLine := fmt.Sprintf("gzip -dc %s | %s", quote(fullPath), ddCmd)
		execCmd = exec.CommandContext(ctx, "bash", "-lc", cmdLine)
	} else {
		cmdLine := fmt.Sprintf("%s if=%s", ddCmd, quote(fullPath))
		execCmd = exec.CommandContext(ctx, "bash", "-lc", cmdLine)
	}

	stderr, err := execCmd.StderrPipe()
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

	updateCh := make(chan tea.Msg)
	go readDDOutput(stderr, updateCh, total)
	go drain(stdout) // dd writes progress to stderr, but also prints summary to stdout

	model := newFlashModel(total, updateCh)
	if err := runBubbleTea(cmd, model); err != nil {
		return err
	}
	if model.err != nil {
		return model.err
	}

	if err := execCmd.Wait(); err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Syncing filesystem...")
	syncCmd := exec.CommandContext(ctx, "sync")
	return syncCmd.Run()
}

func runFlashScript(ctx context.Context, cmd *cobra.Command, script string) error {
	full := filepath.Join(projectRoot(), outDirName, script)
	if _, err := os.Stat(full); err != nil {
		return fmt.Errorf("flash script not found: %s", full)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Running Jetson flash helper: %s\n", full)
	flash := exec.CommandContext(ctx, "bash", full)
	flash.Dir = filepath.Join(projectRoot(), outDirName)
	flash.Stdout = cmd.OutOrStdout()
	flash.Stderr = cmd.ErrOrStderr()
	return flash.Run()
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
	return &selectionModel{
		list:   m,
		choice: -1,
	}
}

func (m *selectionModel) Init() tea.Cmd {
	return nil
}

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
	_, err := program.Run()
	if err != nil {
		return err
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
	return &flashModel{
		total:    float64(total),
		progress: p,
		updates:  updates,
	}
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
		m.done = true
		cmd := m.progress.SetPercent(1)
		return m, tea.Batch(cmd, tea.Quit)
	default:
		return m, waitForUpdate(m.updates)
	}
}

func (m *flashModel) View() string {
	builder := strings.Builder{}
	builder.WriteString(lipgloss.NewStyle().Bold(true).Render("Flashing image...\n"))
	if m.total > 0 {
		builder.WriteString(fmt.Sprintf("Written %.2f / %.2f MiB\n", m.current/1024/1024, m.total/1024/1024))
	} else {
		builder.WriteString(fmt.Sprintf("Written %.2f MiB\n", m.current/1024/1024))
	}
	builder.WriteString(m.progress.View())
	builder.WriteString("\nPress Ctrl+C to cancel.")
	return builder.String()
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
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if value, err := strconv.ParseFloat(line, 64); err == nil {
			ch <- progressMsg{bytesWritten: value}
			continue
		}
		// lines like "1234567 bytes (12 MB, ...)"
		if fields := strings.Fields(line); len(fields) > 0 {
			if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
				ch <- progressMsg{bytesWritten: v}
			}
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

func uncompressedSize(path string) (int64, error) {
	if strings.HasSuffix(path, ".gz") {
		cmd := exec.Command("gzip", "-l", path)
		out, err := cmd.Output()
		if err != nil {
			return 0, fmt.Errorf("gzip -l failed: %w", err)
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) < 2 {
			return 0, errors.New("unexpected gzip -l output")
		}
		fields := strings.Fields(lines[1])
		if len(fields) < 2 {
			return 0, errors.New("unexpected gzip -l output")
		}
		value, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return 0, err
		}
		return value, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func quote(s string) string {
	return fmt.Sprintf("'%s'", strings.ReplaceAll(s, "'", "'\\''"))
}
