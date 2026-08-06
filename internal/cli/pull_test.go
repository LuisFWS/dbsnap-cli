package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/stretchr/testify/require"
)

func TestPullCanMoveSnapshotToTrashAfterSuccessfulRestore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, storeRoot := configuredLaravelProject(t)
	configurePullSource(t, root)

	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.Clients = func(connection.Driver) (database.Client, error) { return snapshotFakeClient{}, nil }

	require.NoError(t, runtime.runPull(context.Background(), "production", true, true, false, nil))

	records, err := (snapshot.Store{Root: storeRoot}).List()
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, "local-before-restore", records[0].Metadata.Profile)
	trashEntries, err := os.ReadDir(filepath.Join(home, ".Trash", "dbs"))
	require.NoError(t, err)
	require.Len(t, trashEntries, 2)
	require.Contains(t, output.String(), "Snapshot restored and moved to Trash")
	require.Contains(t, output.String(), "Safety backup saved")
}

func TestPullReportsTemporaryLocalSafetyBackup(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	configurePullSource(t, root)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.Clients = func(connection.Driver) (database.Client, error) { return snapshotFakeClient{}, nil }
	var safety snapshot.Record

	require.NoError(t, runtime.runPull(context.Background(), "production", true, false, false, func(record snapshot.Record) {
		safety = record
	}))

	require.Equal(t, "local-before-restore", safety.Metadata.Profile)
	require.FileExists(t, safety.Path)
}

func TestPullCanMoveRemoteAndLocalBackupsToTrash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, storeRoot := configuredLaravelProject(t)
	configurePullSource(t, root)
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.Clients = func(connection.Driver) (database.Client, error) { return snapshotFakeClient{}, nil }

	require.NoError(t, runtime.runPull(context.Background(), "production", true, true, true, nil))

	records, err := (snapshot.Store{Root: storeRoot}).List()
	require.NoError(t, err)
	require.Empty(t, records)
	trashEntries, err := os.ReadDir(filepath.Join(home, ".Trash", "dbs"))
	require.NoError(t, err)
	require.Len(t, trashEntries, 4)
	require.Contains(t, output.String(), "Local safety backup moved to Trash")
}

func TestInteractivePullCanMoveTemporaryLocalBackupToTrash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, storeRoot := configuredLaravelProject(t)
	configurePullSource(t, root)

	runtime := NewRuntime(strings.NewReader("y\n"), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.Clients = func(connection.Driver) (database.Client, error) { return snapshotFakeClient{}, nil }
	nextStep := 0
	runtime.Choose = func(title string, _ []ui.Choice) (string, error) {
		switch title {
		case "Select the remote source":
			return "profile:production", nil
		case "After a successful restore":
			return "keep", nil
		case "Next step":
			nextStep++
			if nextStep == 1 {
				return interactiveRemoveSafetyBackup, nil
			}
			return interactiveBack, nil
		default:
			return "", errors.New("unexpected choice: " + title)
		}
	}

	require.NoError(t, runtime.interactivePull(context.Background()))

	records, err := (snapshot.Store{Root: storeRoot}).List()
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, "production", records[0].Metadata.Profile)
	trashEntries, err := os.ReadDir(filepath.Join(home, ".Trash", "dbs"))
	require.NoError(t, err)
	require.Len(t, trashEntries, 2)
}

func configurePullSource(t *testing.T, root string) {
	t.Helper()
	path, err := config.GlobalPath()
	require.NoError(t, err)
	effective, err := config.Load(path, filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	projectEntry := effective.Global.Projects["mx2"]
	projectEntry.Connections = map[string]config.ConnectionProfile{
		"production": {URL: "mysql://user:secret@remote.example/mx2"},
	}
	effective.Global.Projects["mx2"] = projectEntry
	require.NoError(t, config.WriteGlobal(path, effective.Global))
}

func TestRestoreAndPullExposeDeleteAfterRestoreFlag(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	require.NotNil(t, newPullCommand(runtime).Flags().Lookup("delete-after-restore"))
	require.NotNil(t, newPullCommand(runtime).Flags().Lookup("delete-local-backup-after-restore"))
	require.NotNil(t, newRestoreCommand(runtime).Flags().Lookup("delete-after-restore"))
}

func TestPullHelpShowsCleanupExamples(t *testing.T) {
	output := &bytes.Buffer{}
	command := newPullCommand(NewRuntime(strings.NewReader(""), output, &bytes.Buffer{}))
	command.SetOut(output)

	require.NoError(t, command.Help())
	require.Contains(t, output.String(), "dbs pull production --delete-after-restore --delete-local-backup-after-restore --yes")
}

func TestRestoreCanMoveExistingSnapshotToTrashAfterSuccess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, storeRoot := configuredLaravelProject(t)
	dump := filepath.Join(t.TempDir(), "snapshot.sql")
	require.NoError(t, os.WriteFile(dump, []byte("snapshot"), 0o600))
	record, err := (snapshot.Store{Root: storeRoot}).Save(dump, snapshot.Metadata{
		Project: "mx2", Profile: "local", Driver: connection.DriverMySQL, Database: "mx2",
	})
	require.NoError(t, err)

	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.Clients = func(connection.Driver) (database.Client, error) { return snapshotFakeClient{}, nil }

	require.NoError(t, runtime.runRestore(context.Background(), record.Path, "", "", true, true))

	require.NoFileExists(t, record.Path)
	require.FileExists(t, filepath.Join(home, ".Trash", "dbs", filepath.Base(record.Path)))
	require.Contains(t, output.String(), "Restore completed; snapshot moved to Trash")
}
