package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/LuisFWS/dbs/internal/ui"
	"github.com/stretchr/testify/require"
)

func TestInteractiveConnectionActionPrintsEquivalentDirectCommand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Projects: map[string]config.Project{
		"app": {DefaultSource: "production", Connections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://user:secret@host/app"},
		}},
	}}))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.activeProject = "app"
	runtime.Choose = chooseByTitle(map[string]string{
		"Connections":         "test",
		"Select a connection": "profile:production",
		"Next step":           interactiveBack,
	})

	require.NoError(t, runtime.runInteractiveAction(context.Background(), "connections"))

	require.Contains(t, output.String(), "$ dbs connections test production --project app")
	require.Contains(t, output.String(), "Connection app/production validated")
	require.Contains(t, output.String(), "app/production: valid postgres profile")
	require.NotContains(t, output.String(), "secret")
}

func TestInteractiveConfigMigratesLegacyConnectionAndPrintsCommand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{
		LegacyConnections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://user:secret@host/app"},
		},
		Projects: map[string]config.Project{"app": {}},
	}))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.activeProject = "app"
	runtime.Choose = chooseByTitle(map[string]string{
		"Configuration":                 "default-source",
		"Select the default connection": "profile:production",
		"Next step":                     interactiveBack,
	})

	require.NoError(t, runtime.runInteractiveAction(context.Background(), "config"))

	require.Contains(t, output.String(), "$ dbs config set default-source production --project app")
	require.Contains(t, output.String(), "Default connection for app set to production")
	effective, err := config.Load(path, "")
	require.NoError(t, err)
	require.Contains(t, effective.Global.Projects["app"].Connections, "production")
	require.NotContains(t, effective.Global.LegacyConnections, "production")
}

func TestAnnounceDirectCommandQuotesArgumentsForCopying(t *testing.T) {
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})

	runtime.announceDirectCommand("dbs", "config", "set", "snapshots-dir", "/tmp/My Backups")

	require.Contains(t, output.String(), "Equivalent direct command")
	require.Contains(t, output.String(), "$ dbs config set snapshots-dir '/tmp/My Backups'")
}

func TestInteractiveNextStepCanExitDBS(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Next step", title)
		require.Equal(t, "Back to main menu", choices[0].Label)
		require.Equal(t, "Exit DBS", choices[1].Label)
		return interactiveExit, nil
	}

	require.ErrorIs(t, runtime.interactiveNextStep(), errInteractiveExit)
}

func TestSnapshotMenuNamesItsBackDestination(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Snapshots", title)
		require.Equal(t, "← Back to main menu", choices[len(choices)-1].Label)
		return interactiveBack, nil
	}

	require.NoError(t, runtime.interactiveSnapshots(context.Background()))
}

func TestProjectSelectorPlacesCurrentProjectFirst(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, config.WriteProject(filepath.Join(root, ".dbsync.yml"), config.ProjectFile{Project: "mx2"}))
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Projects: map[string]config.Project{
		"alpha": {}, "mx2": {Directory: root}, "zeta": {},
	}}))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	var received []ui.Choice
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		received = choices
		return interactiveBack, nil
	}

	_, back, err := runtime.chooseProject("Select project", false)

	require.NoError(t, err)
	require.True(t, back)
	require.NotEmpty(t, received)
	require.Equal(t, "project:mx2", received[0].Value)
}

func TestProjectSelectorPlacesActiveProjectBeforeCurrentDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, config.WriteProject(filepath.Join(root, ".dbsync.yml"), config.ProjectFile{Project: "mx2"}))
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Projects: map[string]config.Project{
		"alpha": {}, "mx2": {Directory: root}, "zeta": {},
	}}))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.activeProject = "zeta"
	var received []ui.Choice
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		received = choices
		return interactiveBack, nil
	}

	_, back, err := runtime.chooseProject("Select project", false)

	require.NoError(t, err)
	require.True(t, back)
	require.Len(t, received, 4)
	require.Equal(t, "project:zeta", received[0].Value)
	require.Contains(t, received[0].Label, "active project")
	require.Equal(t, "project:mx2", received[1].Value)
	require.Contains(t, received[1].Label, "current directory")
}

func TestInteractiveSummaryShowsCurrentProjectData(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, config.WriteProject(filepath.Join(root, ".dbsync.yml"), config.ProjectFile{Project: "mx2"}))
	global := config.Global{Projects: map[string]config.Project{
		"mx2": {
			Directory:     root,
			DefaultSource: "production",
			Connections: map[string]config.ConnectionProfile{
				"production": {URL: "mysql://user:secret@host/mx2"},
			},
		},
	}}
	global.Storage.SnapshotsDir = t.TempDir()
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, global))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	summary := runtime.interactiveSummary()

	require.Contains(t, summary, "Active project: mx2 (current directory)")
	require.Contains(t, summary, "Directory: "+root)
	require.Contains(t, summary, "Default saved connection: production")
	require.Contains(t, summary, "Saved connections: production")
	require.Contains(t, summary, "Local database: unavailable")
	require.Contains(t, summary, "Snapshots: 0")
	require.Equal(t, "mx2", runtime.interactiveProjectName())
}

func TestInteractiveConfigurationIsPrioritizedOnlyUntilProjectIsInitialized(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o600))
	runtime := NewRuntime(strings.NewReader("postgresql://user:secret@host/app\n"), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.True(t, runtime.interactiveNeedsConfiguration())
	require.NoError(t, runtime.runInit())
	require.False(t, runtime.interactiveNeedsConfiguration())
}

func chooseByTitle(selections map[string]string) func(string, []ui.Choice) (string, error) {
	return func(title string, choices []ui.Choice) (string, error) {
		selected := selections[title]
		for _, choice := range choices {
			if choice.Value == selected {
				return selected, nil
			}
		}
		return "", filepath.ErrBadPattern
	}
}
