package ui

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInteractiveMenuShowsSevenActions(t *testing.T) {
	view := NewMenu().View()

	for _, label := range []string{
		"Synchronize remote to local", "Create snapshot", "Restore snapshot",
		"List snapshots", "Manage connections", "Configure DBS", "Run diagnostics",
	} {
		require.Contains(t, view, label)
	}
}
