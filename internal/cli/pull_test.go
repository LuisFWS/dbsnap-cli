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

func TestPullRejectsMissingLocalConfigurationBeforeResolvingRemoteCredentials(t *testing.T) {
	runtime, _, _ := sshRuntime(t, "")
	root, err := runtime.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, ".env"), []byte("DB_CONNECTION=mysql\n"), 0o600))
	global, path, err := runtime.loadGlobalConfig()
	require.NoError(t, err)
	entry := global.Projects["mx2"]
	profile := entry.Connections["production"]
	profile.URL = "op://Private/database/url"
	entry.Connections["production"] = profile
	global.Projects["mx2"] = entry
	require.NoError(t, config.WriteGlobal(path, global))
	directory := t.TempDir()
	log := filepath.Join(directory, "credentials.log")
	t.Setenv("DBS_TEST_CREDENTIAL_LOG", log)
	t.Setenv("PATH", directory)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "op"), []byte("#!/bin/sh\nprintf resolved > \"$DBS_TEST_CREDENTIAL_LOG\"\nexit 1\n"), 0o700))

	err = runtime.runPull(context.Background(), "production", true, false, false, nil)

	require.ErrorContains(t, err, "local database requires DB_HOST and DB_DATABASE")
	require.NoFileExists(t, log)
}

func TestPullChecksMySQLLocalConnectionBeforeOpeningRemoteTunnel(t *testing.T) {
	for _, localReady := range []bool{false, true} {
		t.Run(map[bool]string{false: "unavailable", true: "ready"}[localReady], func(t *testing.T) {
			runtime, output, storeRoot := sshRuntime(t, "")
			directory := t.TempDir()
			log := filepath.Join(directory, "local-check.log")
			t.Setenv("DBS_TEST_LOCAL_LOG", log)
			t.Setenv("PATH", directory)
			script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$DBS_TEST_LOCAL_LOG\"\n"
			if !localReady {
				script += "exit 1\n"
			}
			require.NoError(t, os.WriteFile(filepath.Join(directory, "mysql"), []byte(script), 0o700))
			opened := false
			runtime.OpenTunnel = func(context.Context, connection.Connection) (connection.Connection, func(), error) {
				opened = true
				require.FileExists(t, log, "local connection must be checked before remote SSH")
				return connection.Connection{}, nil, errors.New("stop after local preflight")
			}

			err := runtime.runPull(context.Background(), "production", true, false, false, nil)

			if localReady {
				require.ErrorContains(t, err, "stop after local preflight")
			} else {
				require.ErrorContains(t, err, "local database")
				require.ErrorContains(t, err, "before pulling")
			}
			require.Equal(t, localReady, opened)
			data, readErr := os.ReadFile(log)
			require.NoError(t, readErr)
			require.Contains(t, string(data), "--host=127.0.0.1")
			require.Contains(t, string(data), "mx2")
			require.NotContains(t, string(data), "local-password")
			require.NotContains(t, output.String(), "local-password")
			records, listErr := (snapshot.Store{Root: storeRoot}).List()
			require.NoError(t, listErr)
			require.Empty(t, records)
		})
	}
}

func TestPullChecksPostgresLocalConnectionBeforeOpeningRemoteTunnel(t *testing.T) {
	for _, localReady := range []bool{false, true} {
		t.Run(map[bool]string{false: "unavailable", true: "ready"}[localReady], func(t *testing.T) {
			runtime, _, storeRoot := sshRuntime(t, "")
			root, err := runtime.Getwd()
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(root, ".env"), []byte("DB_CONNECTION=pgsql\nDB_HOST=127.0.0.1\nDB_DATABASE=mx2\n"), 0o600))
			global, path, err := runtime.loadGlobalConfig()
			require.NoError(t, err)
			entry := global.Projects["mx2"]
			profile := entry.Connections["production"]
			profile.URL = "postgres://user:secret@db.internal:5432/app"
			entry.Connections["production"] = profile
			global.Projects["mx2"] = entry
			directory := writeCLIFakePostgresToolchain(t, "99.4", "990003")
			global.Clients.Postgres = config.DatabaseClients{Mode: "host", BinDirs: []string{directory}}
			require.NoError(t, config.WriteGlobal(path, global))
			log := filepath.Join(t.TempDir(), "local-check.log")
			t.Setenv("DBS_TEST_LOCAL_LOG", log)
			t.Setenv("PATH", directory)
			script := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 'psql (PostgreSQL) 99.4'; exit; fi\nprintf '%s\\n' \"$@\" >> \"$DBS_TEST_LOCAL_LOG\"\n"
			if localReady {
				script += "echo 990003\n"
			} else {
				script += "exit 1\n"
			}
			require.NoError(t, os.WriteFile(filepath.Join(directory, "psql"), []byte(script), 0o700))
			opened := false
			runtime.OpenTunnel = func(context.Context, connection.Connection) (connection.Connection, func(), error) {
				opened = true
				require.FileExists(t, log, "local connection must be checked before remote SSH")
				return connection.Connection{}, nil, errors.New("stop after local preflight")
			}

			err = runtime.runPull(context.Background(), "production", true, false, false, nil)

			if localReady {
				require.ErrorContains(t, err, "stop after local preflight")
			} else {
				require.ErrorContains(t, err, "local database")
				require.ErrorContains(t, err, "before pulling")
			}
			require.Equal(t, localReady, opened)
			data, readErr := os.ReadFile(log)
			require.NoError(t, readErr)
			require.Contains(t, string(data), "--host=127.0.0.1")
			require.Contains(t, string(data), "--dbname=mx2")
			require.NotContains(t, string(data), "db.internal")
			records, listErr := (snapshot.Store{Root: storeRoot}).List()
			require.NoError(t, listErr)
			require.Empty(t, records)
		})
	}
}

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
