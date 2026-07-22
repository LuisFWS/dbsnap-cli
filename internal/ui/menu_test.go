package ui

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInteractiveMenuShowsSevenActions(t *testing.T) {
	view := NewMenu().View()

	for _, label := range []string{
		"Synchronize remote to local", "Create snapshot", "Restore snapshot",
		"List snapshots", "View connections", "Configure project", "Run diagnostics",
	} {
		require.Contains(t, view, label)
	}
}
