package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRootCommandHasInteractiveDefault(t *testing.T) {
	cmd := NewRootCommand("test")
	cmd.SetArgs(nil)

	require.NoError(t, cmd.Execute())
}

func TestRootCommandRegistersPublicCommands(t *testing.T) {
	cmd := NewRootCommand("test")
	names := make(map[string]bool)
	for _, child := range cmd.Commands() {
		names[child.Name()] = true
	}

	for _, name := range []string{"init", "pull", "snapshot", "restore", "list", "delete", "connections", "config", "doctor"} {
		require.True(t, names[name], name)
	}
}
