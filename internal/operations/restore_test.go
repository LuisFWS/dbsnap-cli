package operations

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/stretchr/testify/require"
)

func TestRemoteRestoreNeedsExplicitToAndTypedDatabase(t *testing.T) {
	record := savedRecord(t)
	client := &fakeClient{}
	engine := Engine{Clients: fakeFactory(client), Store: snapshot.Store{Root: t.TempDir()}}
	destination := connection.Connection{Driver: connection.DriverPostgres, Host: "remote", Database: "production"}

	err := engine.Restore(context.Background(), record.Path, destination, RestoreOptions{Remote: true}, Policy{})
	require.Error(t, err)

	err = engine.Restore(context.Background(), record.Path, destination, RestoreOptions{Remote: true, ToProfile: "prod"}, Policy{
		Confirm:    func(string) (bool, error) { return true, nil },
		PromptText: func(string) (string, error) { return "wrong", nil },
	})
	require.Error(t, err)
	require.Zero(t, client.restoreCalls)
}

func TestAssumeYesCannotBypassRemoteGates(t *testing.T) {
	record := savedRecord(t)
	client := &fakeClient{}
	engine := Engine{Clients: fakeFactory(client), Store: snapshot.Store{Root: t.TempDir()}}
	destination := connection.Connection{Driver: connection.DriverPostgres, Host: "remote", Database: "production"}
	confirmCalls := 0
	promptCalls := 0

	err := engine.Restore(context.Background(), record.Path, destination, RestoreOptions{Remote: true, ToProfile: "prod"}, Policy{
		AssumeYes:  true,
		Confirm:    func(string) (bool, error) { confirmCalls++; return true, nil },
		PromptText: func(string) (string, error) { promptCalls++; return "production", nil },
	})

	require.NoError(t, err)
	require.Equal(t, 1, confirmCalls)
	require.Equal(t, 1, promptCalls)
	require.Equal(t, 1, client.restoreCalls)
	require.Len(t, client.restoreOptions, 1)
	require.False(t, client.restoreOptions[0].RecreateDatabase)
}

func TestLocalRestoreRecreatesDatabaseOnlyAfterConfirmation(t *testing.T) {
	record := savedRecord(t)
	client := &fakeClient{}
	engine := Engine{Clients: fakeFactory(client), Store: snapshot.Store{Root: t.TempDir()}}
	destination := connection.Connection{Driver: connection.DriverPostgres, Host: "localhost", Database: "app"}

	prompt := ""
	err := engine.Restore(context.Background(), record.Path, destination, RestoreOptions{}, Policy{
		Confirm: func(message string) (bool, error) { prompt = message; return false, nil },
	})
	require.EqualError(t, err, "local restore was cancelled")
	require.Contains(t, prompt, "safety backup")
	require.Contains(t, prompt, "recreate")
	require.Zero(t, client.restoreCalls)

	err = engine.Restore(context.Background(), record.Path, destination, RestoreOptions{}, Policy{
		Confirm: func(string) (bool, error) { return true, nil },
	})
	require.NoError(t, err)
	require.Equal(t, 1, client.restoreCalls)
	require.True(t, client.restoreOptions[0].RecreateDatabase)
}

func TestLocalRestoreRecoversSafetyBackupAfterFailure(t *testing.T) {
	record := savedRecord(t)
	restoreClient := &fakeClient{restoreErrors: []error{errors.New("restore failed")}}
	safetyClient := &fakeClient{}
	created := snapshot.Record{}
	engine := Engine{
		RestoreClients: fakeFactory(restoreClient), SafetyClients: fakeFactory(safetyClient),
		Store:          snapshot.Store{Root: t.TempDir()},
		SafetyMetadata: snapshot.Metadata{Project: "app", Profile: "local-before-restore"},
		OnSafetyBackup: func(record snapshot.Record) { created = record },
	}
	destination := connection.Connection{Driver: connection.DriverPostgres, Host: "localhost", Database: "app"}

	err := engine.Restore(context.Background(), record.Path, destination, RestoreOptions{}, Policy{AssumeYes: true})

	require.ErrorContains(t, err, "previous local database was recovered automatically")
	require.NotEmpty(t, created.Path)
	require.FileExists(t, created.Path)
	require.Equal(t, 1, restoreClient.restoreCalls)
	require.Equal(t, 1, safetyClient.dumpCalls)
	require.Equal(t, created.Path, safetyClient.restorePaths[0])
}

func savedRecord(t *testing.T) snapshot.Record {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "temporary.dump")
	require.NoError(t, os.WriteFile(file, []byte("snapshot"), 0o600))
	record, err := (snapshot.Store{Root: filepath.Join(dir, "store")}).Save(file, snapshot.Metadata{
		Driver: connection.DriverPostgres, Database: "app", Profile: "production",
	})
	require.NoError(t, err)
	return record
}
