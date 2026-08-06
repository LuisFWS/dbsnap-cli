package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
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

func TestInteractiveEditConfigOpensGlobalFileInEditor(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Configuration", title)
		require.Contains(t, choices, ui.Choice{Label: "Open global configuration in editor", Value: "edit-config"})
		return "edit-config", nil
	}
	runtime.RunEditor = func(command *exec.Cmd) error {
		require.Equal(t, "code", filepath.Base(command.Path))
		require.Equal(t, []string{"code", "--wait", filepath.Join(configHome, "dbs", "config.yml")}, command.Args)
		return nil
	}

	require.NoError(t, runtime.runInteractiveAction(context.Background(), "config"))
}

func TestInteractiveEditConfigOpensProjectFileInEditor(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Configuration", title)
		require.Contains(t, choices, ui.Choice{Label: "Open project configuration in editor", Value: "edit-project-config"})
		require.Contains(t, choices, ui.Choice{Label: "Open global configuration in editor", Value: "edit-config"})
		require.Contains(t, choices, ui.Choice{Label: "Project · Set snapshot directory", Value: "project-snapshots-dir"})
		require.Contains(t, choices, ui.Choice{Label: "Global · Set default snapshot directory", Value: "snapshots-dir"})
		require.Contains(t, choices, ui.Choice{Label: "PostgreSQL · Set tools mode", Value: "postgres-tools-mode"})
		return "edit-project-config", nil
	}
	runtime.RunEditor = func(command *exec.Cmd) error {
		require.Equal(t, []string{"code", "--wait", filepath.Join(root, ".dbsync.yml")}, command.Args)
		return nil
	}

	require.NoError(t, runtime.runInteractiveAction(context.Background(), "config"))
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

	require.Contains(t, output.String(), "RESULT")
	require.Equal(t, "dbs config set snapshots-dir '/tmp/My Backups'", runtime.directCommand)
	require.Equal(t, "dbs config set --help", runtime.directCommandHelp)
	require.Contains(t, runtime.directCommandFlags, "-h, --help")
}

func TestAnnounceConfirmedDirectCommandIncludesDecision(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	runtime.announceConfirmedDirectCommand("dbs", "pull", "production", "--delete-after-restore")

	require.Equal(t, "dbs pull production --delete-after-restore --yes", runtime.directCommand)
	require.Contains(t, runtime.directCommandFlags, "-y, --yes")
	require.Contains(t, runtime.directCommandFlags, "    --delete-after-restore")
}

func TestAnnounceDirectCommandShowsInheritedFlagsAndHelp(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	runtime.announceDirectCommand("dbs", "connections", "list", "--project", "my-app")

	require.Equal(t, "dbs connections list --help", runtime.directCommandHelp)
	require.Contains(t, runtime.directCommandFlags, "    --project <value>")
	require.Contains(t, runtime.directCommandFlags, "-h, --help")
}

func TestAnnounceExternalCommandSkipsDBSHelpMetadata(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	runtime.announceDirectCommand("open", "/tmp/backups")

	require.Empty(t, runtime.directCommandHelp)
	require.Empty(t, runtime.directCommandFlags)
}

func TestInteractiveNextStepCanExitDBSnapCLI(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Next step", title)
		require.Equal(t, "Back to main menu", choices[0].Label)
		require.Equal(t, "Exit DBSnap CLI", choices[1].Label)
		return interactiveExit, nil
	}

	require.ErrorIs(t, runtime.interactiveNextStep(), errInteractiveExit)
}

func TestInteractiveNextStepOffersRepeatAndPreviousActions(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Next step", title)
		require.Equal(t, []string{
			"Delete another snapshot",
			"Back to snapshots",
			"Back to main menu",
			"Exit DBSnap CLI",
		}, []string{choices[0].Label, choices[1].Label, choices[2].Label, choices[3].Label})
		return interactiveRepeat, nil
	}

	err := runtime.interactiveNextStep(interactiveNextStepOptions{
		RepeatLabel: "Delete another snapshot", PreviousLabel: "Back to snapshots",
	})

	require.ErrorIs(t, err, errInteractiveRepeat)
}

func TestInteractiveNextStepCanRemoveTemporaryLocalBackup(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Next step", title)
		require.Equal(t, "Move temporary local backup to Trash", choices[0].Label)
		return interactiveRemoveSafetyBackup, nil
	}

	err := runtime.interactiveNextStep(interactiveNextStepOptions{OfferSafetyBackupRemoval: true})

	require.ErrorIs(t, err, errInteractiveRemoveSafetyBackup)
}

func TestInteractiveRestoreRetentionCanMoveSnapshotToTrash(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "After a successful restore", title)
		require.Equal(t, "Keep snapshot", choices[0].Label)
		require.Equal(t, "Move snapshot to Trash", choices[1].Label)
		return "delete", nil
	}

	deleteAfterRestore, back, err := runtime.chooseRestoreRetention()

	require.NoError(t, err)
	require.True(t, deleteAfterRestore)
	require.False(t, back)
}

func TestInteractiveDeleteCanRepeatFromTheSnapshotSelector(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, storeRoot := configuredLaravelProject(t)
	store := snapshot.Store{Root: storeRoot}
	for index := 0; index < 2; index++ {
		dump := filepath.Join(t.TempDir(), "snapshot.sql")
		require.NoError(t, os.WriteFile(dump, []byte("snapshot"), 0o600))
		store.Now = func() time.Time {
			return time.Date(2026, 7, 22, 12, index, 0, 0, time.UTC)
		}
		_, err := store.Save(dump, snapshot.Metadata{
			Project: "mx2", Profile: "local", Driver: connection.DriverMySQL, Database: "mx2",
		})
		require.NoError(t, err)
	}

	runtime := NewRuntime(strings.NewReader("y\ny\n"), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.activeProject = "mx2"
	deleteSelections := 0
	nextSteps := 0
	snapshotMenus := 0
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		switch title {
		case "Snapshots":
			snapshotMenus++
			if snapshotMenus == 1 {
				return "delete", nil
			}
			return interactiveBack, nil
		case "Select the snapshot to move to Trash":
			deleteSelections++
			return choices[0].Value, nil
		case "Next step":
			nextSteps++
			if nextSteps == 1 {
				return interactiveRepeat, nil
			}
			return interactivePrevious, nil
		default:
			return "", filepath.ErrBadPattern
		}
	}

	require.NoError(t, runtime.interactiveSnapshots(context.Background()))
	require.Equal(t, 2, deleteSelections)
	records, err := store.List()
	require.NoError(t, err)
	require.Empty(t, records)
}

func TestChooseTreatsControlCAsGlobalExit(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Choose = func(string, []ui.Choice) (string, error) {
		return "", ui.ErrExit
	}

	_, err := runtime.choose("Snapshots", []ui.Choice{{Label: "List snapshots", Value: "list"}})

	require.ErrorIs(t, err, errInteractiveExit)
}

func TestPromptTreatsControlCAsGlobalExit(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.PromptValue = func(string) (string, error) {
		return "", ui.ErrExit
	}

	_, err := runtime.promptUI("Connection name")

	require.ErrorIs(t, err, errInteractiveExit)
}

func TestSnapshotMenuSeparatesAvailableRestoreDestinations(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	var labels []string
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Snapshots", title)
		for _, choice := range choices {
			labels = append(labels, choice.Label)
		}
		require.Equal(t, "← Back to main menu", choices[len(choices)-1].Label)
		return interactiveBack, nil
	}

	require.NoError(t, runtime.interactiveSnapshots(context.Background()))
	require.Contains(t, labels, "Restore to current local database")
	require.NotContains(t, labels, "Restore to saved connection")
	require.Contains(t, labels, "Delete all project snapshots")
	require.Contains(t, labels, "Open backup folder in Finder")
}

func TestSnapshotMenuOffersSavedConnectionRestoreSeparately(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	path, err := config.GlobalPath()
	require.NoError(t, err)
	effective, err := config.Load(path, "")
	require.NoError(t, err)
	projectEntry := effective.Global.Projects["mx2"]
	projectEntry.Connections = map[string]config.ConnectionProfile{
		"production": {URL: "mysql://user:secret@host/mx2"},
	}
	effective.Global.Projects["mx2"] = projectEntry
	require.NoError(t, config.WriteGlobal(path, effective.Global))

	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	var labels []string
	runtime.Choose = func(_ string, choices []ui.Choice) (string, error) {
		for _, choice := range choices {
			labels = append(labels, choice.Label)
		}
		return interactiveBack, nil
	}

	require.NoError(t, runtime.interactiveSnapshots(context.Background()))
	require.Contains(t, labels, "Restore to current local database")
	require.Contains(t, labels, "Restore to saved connection")
}

func TestSnapshotSourceBackReturnsToSnapshotMenu(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	var titles []string
	runtime.Choose = func(title string, _ []ui.Choice) (string, error) {
		titles = append(titles, title)
		switch len(titles) {
		case 1:
			return "create", nil
		case 2:
			return interactiveBack, nil
		default:
			return interactiveBack, nil
		}
	}

	require.NoError(t, runtime.interactiveSnapshots(context.Background()))
	require.Equal(t, []string{"Snapshots", "Select the snapshot source", "Snapshots"}, titles)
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
