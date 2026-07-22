package ui

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/stretchr/testify/require"
)

func TestBackNavigationFilterTreatsLeftAsBack(t *testing.T) {
	back := false
	filter := backNavigationFilter(&back)

	message := filter(nil, tea.KeyMsg{Type: tea.KeyLeft})

	require.True(t, back)
	require.Equal(t, tea.KeyCtrlC, message.(tea.KeyMsg).Type)
}

func TestBackNavigationFilterTreatsEscapeAsBack(t *testing.T) {
	back := false
	filter := backNavigationFilter(&back)

	message := filter(nil, tea.KeyMsg{Type: tea.KeyEsc})

	require.True(t, back)
	require.Equal(t, tea.KeyCtrlC, message.(tea.KeyMsg).Type)
}

func TestBackNavigationFilterPreservesControlCAsExit(t *testing.T) {
	back := false
	filter := backNavigationFilter(&back)
	original := tea.KeyMsg{Type: tea.KeyCtrlC}

	message := filter(nil, original)

	require.False(t, back)
	require.Equal(t, original, message)
}

func TestNormalizeFormErrorTreatsUserAbortAsExit(t *testing.T) {
	err := normalizeFormError(huh.ErrUserAborted)

	require.ErrorIs(t, err, ErrExit)
	require.False(t, errors.Is(err, ErrBack))
}
