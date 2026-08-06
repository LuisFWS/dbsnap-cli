package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRootCommandHasInteractiveDefault(t *testing.T) {
	cmd := NewRootCommand("test")
	cmd.SetArgs(nil)

	require.NoError(t, cmd.Execute())
}

func TestHelpShowsExamplesAndFlagsForProjectCommands(t *testing.T) {
	output := &bytes.Buffer{}
	cmd := newRootCommand("test", NewRuntime(nil, output, output))
	cmd.SetArgs([]string{"run", "--help"})

	require.NoError(t, cmd.Execute())
	require.Contains(t, output.String(), "dbs run sync")
	require.Contains(t, output.String(), "--yes")

	output.Reset()
	cmd = newRootCommand("test", NewRuntime(nil, output, output))
	cmd.SetArgs([]string{"connections", "list", "--help"})
	require.NoError(t, cmd.Execute())
	require.Contains(t, output.String(), "dbs connections list --project my-app")
	require.Contains(t, output.String(), "--project")
}

func TestRootCommandRegistersPublicCommands(t *testing.T) {
	cmd := NewRootCommand("test")
	names := make(map[string]bool)
	for _, child := range cmd.Commands() {
		names[child.Name()] = true
	}

	for _, name := range []string{"init", "pull", "snapshot", "restore", "list", "delete", "run", "commands", "connections", "config", "doctor"} {
		require.True(t, names[name], name)
	}
}
