package cli

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/stretchr/testify/require"
)

func TestProjectCommandNameValidation(t *testing.T) {
	for _, name := range []string{"run-dev", "test_coverage", "build2"} {
		require.NoError(t, config.ValidateCommandName(name))
	}
	for _, name := range []string{"Run Dev", "run.dev", "ação", ""} {
		require.Error(t, config.ValidateCommandName(name))
	}
}

func TestCommandsCommandRegistersDirectManagementSubcommands(t *testing.T) {
	command := newCommandsCommand(NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}))
	require.NotNil(t, command.Commands()[0].Flags().Lookup("scope"))
	require.NotNil(t, command.Commands()[1].Flags().Lookup("scope"))
	require.NotNil(t, command.Commands()[1].Flags().Lookup("yes"))
}

func TestCommandsAddDirectCommandPromptsAndSaves(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.PromptValue = func(string) (string, error) { return "npm run dev", nil }
	command := newRootCommand("test", runtime)
	command.SetArgs([]string{"commands", "add", "run-dev", "--scope", "project"})

	require.NoError(t, command.Execute())
	effective, err := config.Load("", root+"/.dbsync.yml")
	require.NoError(t, err)
	require.Equal(t, "npm run dev", effective.Commands["run-dev"])
}

func TestProjectCommandsCanBeAddedAndRemoved(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runAddCommand("run-dev", "npm run dev", commandScopeProject))
	effective, err := config.Load("", root+"/.dbsync.yml")
	require.NoError(t, err)
	require.Equal(t, "npm run dev", effective.Commands["run-dev"])

	require.NoError(t, runtime.runRemoveCommand("run-dev", commandScopeProject, true))
	effective, err = config.Load("", root+"/.dbsync.yml")
	require.NoError(t, err)
	require.NotContains(t, effective.Commands, "run-dev")
}

func TestRemovingOverridesRevealsNextCommandLevel(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	require.NoError(t, runtime.runAddCommand("run-dev", "npm run dev", commandScopeGlobal))
	require.NoError(t, runtime.runAddCommand("run-dev", "yarn dev", commandScopeGlobalProject))
	require.NoError(t, runtime.runAddCommand("run-dev", "pnpm dev", commandScopeProject))

	effective, err := config.Load("", root+"/.dbsync.yml")
	require.NoError(t, err)
	require.Equal(t, "pnpm dev", effective.Commands["run-dev"])

	require.NoError(t, runtime.runRemoveCommand("run-dev", commandScopeProject, true))
	effective, err = config.Load("", root+"/.dbsync.yml")
	require.NoError(t, err)
	require.Equal(t, "yarn dev", effective.Commands["run-dev"])

	require.NoError(t, runtime.runRemoveCommand("run-dev", commandScopeGlobalProject, true))
	effective, err = config.Load("", root+"/.dbsync.yml")
	require.NoError(t, err)
	require.Equal(t, "npm run dev", effective.Commands["run-dev"])
}

func TestProjectCommandRunsInProjectRootAfterConfirmation(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader("y\n"), output, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	require.NoError(t, runtime.runAddCommand("run-dev", "npm run dev", commandScopeProject))
	runtime.RunProjectCommand = func(command *exec.Cmd) error {
		require.Equal(t, root, command.Dir)
		require.Equal(t, []string{"/bin/sh", "-c", "npm run dev"}, command.Args)
		return nil
	}

	require.NoError(t, runtime.runProjectCommand(context.Background(), "run-dev", false))
	require.Contains(t, output.String(), "$ npm run dev")
}

func TestInteractiveCommandsRunsConfiguredCommand(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader("y\n"), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	require.NoError(t, runtime.runAddCommand("run-dev", "npm run dev", commandScopeProject))
	ran := false
	runtime.RunProjectCommand = func(*exec.Cmd) error { ran = true; return nil }
	commandMenus := 0
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		switch title {
		case "Commands":
			require.Contains(t, choices, ui.Choice{Label: "run-dev (project file)", Value: "run:run-dev"})
			commandMenus++
			if commandMenus == 1 {
				return "run:run-dev", nil
			}
			return interactiveBack, nil
		case "Next step":
			return interactivePrevious, nil
		default:
			return "", errors.New("unexpected choice: " + title)
		}
	}

	require.NoError(t, runtime.interactiveCommands(context.Background()))
	require.True(t, ran)
}

func TestInteractiveCommandsRejectsActiveProjectMismatch(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	global, path, err := runtime.loadGlobalConfig()
	require.NoError(t, err)
	global.Projects["other-project"] = config.Project{}
	require.NoError(t, config.WriteGlobal(path, global))
	runtime.activeProject = "other-project"

	err = runtime.interactiveCommands(context.Background())

	require.ErrorContains(t, err, "switch back before running project commands")
}

func TestInteractiveAddCommandCanSaveGlobally(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	values := []string{"shared-test", "npm test"}
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.PromptValue = func(string) (string, error) {
		value := values[0]
		values = values[1:]
		return value, nil
	}
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		if title == "Save command in" {
			require.Contains(t, choices, ui.Choice{Label: "Current project (.dbsync.yml)", Value: commandScopeProject})
			require.Contains(t, choices, ui.Choice{Label: "Current project in global configuration (config.yml)", Value: commandScopeGlobalProject})
			require.Contains(t, choices, ui.Choice{Label: "Global for all projects (config.yml)", Value: commandScopeGlobal})
			return commandScopeGlobal, nil
		}
		return interactiveBack, nil
	}

	require.NoError(t, runtime.interactiveAddProjectCommand())
	effective, err := config.Load("", root+"/.dbsync.yml")
	require.NoError(t, err)
	require.Equal(t, "npm test", effective.Global.Commands["shared-test"])
	require.Contains(t, output.String(), "$ dbs commands add shared-test --scope global")
}

func TestInteractiveRemoveCommandShowsStoredScopes(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	require.NoError(t, runtime.runAddCommand("run-dev", "npm run dev", commandScopeGlobal))
	require.NoError(t, runtime.runAddCommand("run-dev", "yarn dev", commandScopeGlobalProject))
	require.NoError(t, runtime.runAddCommand("run-dev", "pnpm dev", commandScopeProject))
	env, err := runtime.load(true)
	require.NoError(t, err)
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Select command to remove", title)
		require.Contains(t, choices, ui.Choice{Label: "run-dev (project file)", Value: "project:run-dev"})
		require.Contains(t, choices, ui.Choice{Label: "run-dev (project in global config)", Value: "project-global:run-dev"})
		require.Contains(t, choices, ui.Choice{Label: "run-dev (global)", Value: "global:run-dev"})
		return interactiveBack, nil
	}

	require.ErrorIs(t, runtime.interactiveRemoveProjectCommand(env), errInteractivePrevious)
}
