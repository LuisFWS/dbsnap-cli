package operations

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/LuisFWS/dbs/internal/connection"
	"github.com/LuisFWS/dbs/internal/database"
	"github.com/LuisFWS/dbs/internal/snapshot"
	"github.com/stretchr/testify/require"
)

type fakeClient struct {
	dumpErr        error
	restoreCalls   int
	restoreOptions []database.RestoreOptions
}

func (client *fakeClient) Dump(_ context.Context, _ connection.Connection, file string) error {
	if client.dumpErr != nil {
		return client.dumpErr
	}
	return os.WriteFile(file, []byte("snapshot"), 0o600)
}

func (client *fakeClient) Restore(_ context.Context, _ connection.Connection, _ string, options database.RestoreOptions) error {
	client.restoreCalls++
	client.restoreOptions = append(client.restoreOptions, options)
	return nil
}

func fakeFactory(client database.Client) ClientFactory {
	return func(connection.Driver) (database.Client, error) { return client, nil }
}

func TestPullNeverRestoresIfDumpFails(t *testing.T) {
	client := &fakeClient{dumpErr: errors.New("dump failed")}
	engine := Engine{Clients: fakeFactory(client), Store: snapshot.Store{Root: t.TempDir()}}
	databaseConnection := connection.Connection{Driver: connection.DriverPostgres, Host: "host", Database: "app"}

	_, err := engine.Pull(context.Background(), databaseConnection, databaseConnection, Policy{AssumeYes: true})

	require.Error(t, err)
	require.Zero(t, client.restoreCalls)
}

func TestPullRecreatesLocalDatabaseBeforeRestore(t *testing.T) {
	client := &fakeClient{}
	engine := Engine{Clients: fakeFactory(client), Store: snapshot.Store{Root: t.TempDir()}}
	databaseConnection := connection.Connection{Driver: connection.DriverPostgres, Host: "host", Database: "app"}

	_, err := engine.Pull(context.Background(), databaseConnection, databaseConnection, Policy{AssumeYes: true})

	require.NoError(t, err)
	require.Len(t, client.restoreOptions, 1)
	require.True(t, client.restoreOptions[0].RecreateDatabase)
}
