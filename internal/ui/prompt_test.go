package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/stretchr/testify/require"
)

func TestBackableSelectTreatsLeftAsBack(t *testing.T) {
	model := &backableSelect{form: huh.NewForm(huh.NewGroup(huh.NewSelect[string]()))}

	updated, command := model.Update(tea.KeyMsg{Type: tea.KeyLeft})

	require.True(t, updated.(*backableSelect).back)
	require.NotNil(t, command)
}

func TestBackableSelectTreatsEscapeAsBack(t *testing.T) {
	model := &backableSelect{form: huh.NewForm(huh.NewGroup(huh.NewSelect[string]()))}

	updated, command := model.Update(tea.KeyMsg{Type: tea.KeyEsc})

	require.True(t, updated.(*backableSelect).back)
	require.NotNil(t, command)
}
