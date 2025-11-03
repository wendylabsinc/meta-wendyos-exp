package cmd

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
	"golang.org/x/term"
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
			if !isTerminal(cmd.OutOrStdout()) {
				for _, d := range drives {
					external := "external"
					if !d.External {
						external = "internal"
					}
					fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\n", d.Path, external, d.Name, d.Info)
				}
				return nil
			}
			rows := make([]table.Row, 0, len(drives))
			for _, d := range drives {
				visibility := "external"
				if !d.External {
					visibility = "internal"
				}
				rows = append(rows, table.Row{d.Path, visibility, d.Name, d.Info})
			}
			model := newDiskTableModel(rows)
			if err := runBubbleTea(cmd, model); err != nil {
				return err
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&includeAll, "all", false, "include internal disks")
	return cmd
}

type diskTableModel struct {
	table table.Model
}

func newDiskTableModel(rows []table.Row) tea.Model {
	columns := []table.Column{
		{Title: "PATH", Width: 22},
		{Title: "TYPE", Width: 10},
		{Title: "NAME", Width: 24},
		{Title: "INFO", Width: 36},
	}
	t := table.New(
		table.WithColumns(columns),
		table.WithRows(rows),
		table.WithFocused(true),
		table.WithHeight(minInt(12, len(rows)+1)),
		table.WithStyles(tableStyles()),
	)
	return &diskTableModel{table: t}
}

func (m *diskTableModel) Init() tea.Cmd { return nil }

func (m *diskTableModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.table.SetWidth(msg.Width)
	}
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func (m *diskTableModel) View() string {
	return lipgloss.NewStyle().Margin(1).Render(m.table.View()) + "\n(q to exit)"
}

func tableStyles() table.Styles {
	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		BorderForeground(lipgloss.Color("240")).
		Bold(true)
	s.Selected = s.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)
	return s
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func isTerminal(w interface{}) bool {
	f, ok := w.(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}
