package cli

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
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

func TestSectionCommandsOpenTheirInteractiveMenuWithoutArguments(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	for _, test := range []struct {
		args  []string
		title string
	}{
		{args: []string{"run"}, title: "Commands"},
		{args: []string{"commands"}, title: "Commands"},
		{args: []string{"connections"}, title: "Connections"},
		{args: []string{"config"}, title: "Configuration"},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
			runtime.Getwd = func() (string, error) { return root, nil }
			runtime.Choose = func(title string, _ []ui.Choice) (string, error) {
				require.Equal(t, test.title, title)
				return interactiveBack, nil
			}
			command := newRootCommand("test", runtime)
			command.SetArgs(test.args)

			require.NoError(t, command.Execute())
		})
	}
}

func TestRunWithoutNameStillFailsOutsideInteractiveTerminal(t *testing.T) {
	command := newRootCommand("test", NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}))
	command.SetArgs([]string{"run"})

	require.EqualError(t, command.Execute(), "accepts 1 arg(s), received 0")
}

func TestConfigOpenOpensGlobalConfiguration(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.RunEditor = func(command *exec.Cmd) error {
		require.Equal(t, []string{"code", "--wait", path}, command.Args)
		return nil
	}
	command := newRootCommand("test", runtime)
	command.SetArgs([]string{"config", "open"})

	require.NoError(t, command.Execute())
}
