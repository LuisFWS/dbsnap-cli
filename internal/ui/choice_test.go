package ui

import (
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
