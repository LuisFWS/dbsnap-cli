package ui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInteractiveMenuShowsOrderedActionGroups(t *testing.T) {
	view := NewMenu().View()

	for _, label := range []string{
		"Snapshots", "Synchronize remote to local", "Connections", "Switch project", "Configure", "Run diagnostics",
	} {
		require.Contains(t, view, label)
	}
	require.Less(t, strings.Index(view, "Snapshots"), strings.Index(view, "Synchronize remote to local"))
}

func TestInteractiveMenuPrioritizesCurrentProjectConfiguration(t *testing.T) {
	view := NewMenuWithConfiguration("Project: app").View()

	require.Less(t, strings.Index(view, "Configure current project"), strings.Index(view, "Snapshots"))
}
