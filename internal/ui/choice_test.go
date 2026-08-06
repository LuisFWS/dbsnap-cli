package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/require"
)

func TestChoiceMenuMatchesMainMenuLayout(t *testing.T) {
	view := newChoiceMenu("Snapshots", []Choice{
		{Label: "List snapshots", Value: "list"},
		{Label: "Create snapshot", Value: "create"},
	}).View()

	require.Contains(t, view, "SNAPSHOTS")
	require.Contains(t, view, "╭")
	require.Contains(t, view, "● List snapshots")
	require.Contains(t, view, "←/esc back")
	require.NotContains(t, view, "/ filter")
}

func TestChoiceMenuIncludesMarkerAndPaddingWhenSizingLongItems(t *testing.T) {
	label := "Current local database — postgres lo…st/crm_basic"
	view := newChoiceMenu("Select the snapshot source", []Choice{{Label: label, Value: "local"}}).View()

	require.Contains(t, view, "● "+label)
}

func TestChoiceMenuDisplaysNoteBelowMenuAndAboveShortcuts(t *testing.T) {
	note := CommandMessage("dbs connections list --project crm-basic", "dbs connections list --help", []string{"-h, --help", "--project <value>"})
	menu, _ := newChoiceMenuWithNote("Next step", []Choice{{Label: "Back to main menu", Value: "back"}}, note).
		Update(tea.WindowSizeMsg{Width: 80})
	view := menu.(choiceMenu).View()
	divider := strings.Repeat("─", 79)

	require.Contains(t, view, divider)
	require.Less(t, strings.Index(view, "Back to main menu"), strings.Index(view, divider))
	require.Less(t, strings.Index(view, divider), strings.Index(view, "Equivalent direct command"))
	require.Less(t, strings.Index(view, "Equivalent direct command"), strings.Index(view, "↑/↓ navigate"))
	require.Contains(t, view, "Available flags")
	require.Contains(t, view, "--project <value>")
	require.Contains(t, view, "$ dbs connections list --help")
}

func TestChoiceMenuTreatsLeftAsBack(t *testing.T) {
	updated, command := newChoiceMenu("Snapshots", []Choice{{Label: "List", Value: "list"}}).
		Update(tea.KeyMsg{Type: tea.KeyLeft})
	menu := updated.(choiceMenu)

	require.True(t, menu.back)
	require.False(t, menu.exit)
	require.NotNil(t, command)
}

func TestChoiceMenuTreatsEscapeAsBack(t *testing.T) {
	updated, _ := newChoiceMenu("Snapshots", []Choice{{Label: "List", Value: "list"}}).
		Update(tea.KeyMsg{Type: tea.KeyEsc})

	require.True(t, updated.(choiceMenu).back)
}

func TestChoiceMenuTreatsControlCAsExit(t *testing.T) {
	updated, command := newChoiceMenu("Snapshots", []Choice{{Label: "List", Value: "list"}}).
		Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	menu := updated.(choiceMenu)

	require.True(t, menu.exit)
	require.False(t, menu.back)
	require.NotNil(t, command)
}

func TestChoiceMenuMovesAndSubmitsSelectedValue(t *testing.T) {
	menu := newChoiceMenu("Snapshots", []Choice{
		{Label: "List", Value: "list"},
		{Label: "Create", Value: "create"},
	})
	updated, _ := menu.Update(tea.KeyMsg{Type: tea.KeyDown})
	updated, command := updated.(choiceMenu).Update(tea.KeyMsg{Type: tea.KeyEnter})
	completed := updated.(choiceMenu)

	require.True(t, completed.submitted)
	require.Equal(t, "create", completed.selected)
	require.NotNil(t, command)
}
