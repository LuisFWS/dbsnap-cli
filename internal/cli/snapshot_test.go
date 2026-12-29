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
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/stretchr/testify/require"
)

type snapshotFakeClient struct{}

func (snapshotFakeClient) Ping(context.Context, connection.Connection) error {
	return nil
}

func (snapshotFakeClient) Dump(_ context.Context, _ connection.Connection, path string) error {
	return os.WriteFile(path, []byte("local snapshot"), 0o600)
}

func (snapshotFakeClient) Restore(context.Context, connection.Connection, string, database.RestoreOptions) error {
	return nil
}

func TestSnapshotCommandSupportsLocalSource(t *testing.T) {
	command := newSnapshotCommand(NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}))

	require.NotNil(t, command.Flags().Lookup("local"))
	require.NoError(t, command.Flags().Set("local", "true"))
	err := command.RunE(command, []string{"production"})
	require.EqualError(t, err, "--local cannot be combined with a connection profile")
}

func TestLocalSnapshotUsesDetectedProjectDatabase(t *testing.T) {
	root, storeRoot := configuredLaravelProject(t)
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.Clients = func(connection.Driver) (database.Client, error) { return snapshotFakeClient{}, nil }

	require.NoError(t, runtime.runLocalSnapshot(context.Background()))

	records, err := (snapshot.Store{Root: storeRoot}).List()
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, "mx2", records[0].Metadata.Project)
	require.Equal(t, "local", records[0].Metadata.Profile)
	require.Equal(t, "mx2", records[0].Metadata.Database)
	require.Contains(t, output.String(), "PLAN")
	require.Contains(t, output.String(), "read-only local snapshot")
	require.Contains(t, output.String(), "Snapshot saved:")
	require.NotContains(t, output.String(), "local-password")
}

func TestInteractiveSnapshotOffersLocalDatabaseFirst(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	var received []ui.Choice
	runtime.Choose = func(title string, choices []ui.Choice) (string, error) {
		require.Equal(t, "Select the snapshot source", title)
		received = choices
		return interactiveBack, nil
	}

	require.ErrorIs(t, runtime.interactiveCreateSnapshot(context.Background(), "mx2"), errInteractivePrevious)

	require.NotEmpty(t, received)
	require.Equal(t, interactiveLocal, received[0].Value)
	require.Contains(t, received[0].Label, "Current local database")
	require.Contains(t, received[0].Label, "mysql")
}

func configuredLaravelProject(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	storeRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(root, "artisan"), []byte("#!/usr/bin/env php\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".env"), []byte(strings.Join([]string{
		"DB_CONNECTION=mysql",
		"DB_HOST=127.0.0.1",
		"DB_PORT=3306",
		"DB_DATABASE=mx2",
		"DB_USERNAME=root",
		"DB_PASSWORD=local-password",
	}, "\n")+"\n"), 0o600))
	require.NoError(t, config.WriteProject(filepath.Join(root, ".dbsync.yml"), config.ProjectFile{Project: "mx2"}))
	global := config.Global{Projects: map[string]config.Project{"mx2": {Directory: root}}}
	global.Storage.SnapshotsDir = storeRoot
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, global))
	return root, storeRoot
}
