package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/stretchr/testify/require"
)

func TestPullCanMoveSnapshotToTrashAfterSuccessfulRestore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, storeRoot := configuredLaravelProject(t)
	path, err := config.GlobalPath()
	require.NoError(t, err)
	effective, err := config.Load(path, filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	projectEntry := effective.Global.Projects["mx2"]
	projectEntry.DefaultSource = "production"
	projectEntry.Connections = map[string]config.ConnectionProfile{
		"production": {URL: "mysql://user:secret@remote.example/mx2"},
	}
	effective.Global.Projects["mx2"] = projectEntry
	require.NoError(t, config.WriteGlobal(path, effective.Global))

	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.Clients = func(connection.Driver) (database.Client, error) { return snapshotFakeClient{}, nil }

	require.NoError(t, runtime.runPull(context.Background(), "production", true, true))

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

func TestRestoreAndPullExposeDeleteAfterRestoreFlag(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	require.NotNil(t, newPullCommand(runtime).Flags().Lookup("delete-after-restore"))
	require.NotNil(t, newRestoreCommand(runtime).Flags().Lookup("delete-after-restore"))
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
