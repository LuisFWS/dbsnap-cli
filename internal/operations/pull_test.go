package operations

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/stretchr/testify/require"
)

type fakeClient struct {
	dumpErr        error
	dumpCalls      int
	restoreCalls   int
	restoreOptions []database.RestoreOptions
	restoreErrors  []error
	restorePaths   []string
}

func (client *fakeClient) Ping(context.Context, connection.Connection) error {
	return nil
}

func (client *fakeClient) Dump(_ context.Context, _ connection.Connection, file string) error {
	client.dumpCalls++
	if client.dumpErr != nil {
		return client.dumpErr
	}
	return os.WriteFile(file, []byte("snapshot"), 0o600)
}

func (client *fakeClient) Restore(_ context.Context, _ connection.Connection, path string, options database.RestoreOptions) error {
	client.restoreCalls++
	client.restoreOptions = append(client.restoreOptions, options)
	client.restorePaths = append(client.restorePaths, path)
	if len(client.restoreErrors) >= client.restoreCalls {
		return client.restoreErrors[client.restoreCalls-1]
	}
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

func TestPullCanUseDifferentPostgresToolchainsForDumpAndRestore(t *testing.T) {
	dumpClient := &fakeClient{}
	restoreClient := &fakeClient{}
	engine := Engine{
		DumpClients: fakeFactory(dumpClient), RestoreClients: fakeFactory(restoreClient),
		Store: snapshot.Store{Root: t.TempDir()}, Metadata: snapshot.Metadata{ServerVersion: "17.6"},
	}
	databaseConnection := connection.Connection{Driver: connection.DriverPostgres, Host: "host", Database: "app"}

	_, err := engine.Pull(context.Background(), databaseConnection, databaseConnection, Policy{AssumeYes: true})

	require.NoError(t, err)
	require.Zero(t, dumpClient.restoreCalls)
	require.Equal(t, 1, restoreClient.restoreCalls)
	require.Equal(t, "17.6", restoreClient.restoreOptions[0].SourceServerVersion)
}

func TestPullRecoversPreviousLocalDatabaseWhenRestoreFails(t *testing.T) {
	dumpClient := &fakeClient{}
	restoreClient := &fakeClient{restoreErrors: []error{errors.New("incompatible SQL")}}
	safetyClient := &fakeClient{}
	engine := Engine{
		DumpClients: fakeFactory(dumpClient), RestoreClients: fakeFactory(restoreClient), SafetyClients: fakeFactory(safetyClient),
		Store:          snapshot.Store{Root: t.TempDir()},
		Metadata:       snapshot.Metadata{Project: "app", Profile: "production"},
		SafetyMetadata: snapshot.Metadata{Project: "app", Profile: "local-before-restore"},
	}
	value := connection.Connection{Driver: connection.DriverPostgres, Host: "localhost", Database: "app"}

	_, err := engine.Pull(context.Background(), value, value, Policy{AssumeYes: true})

	require.ErrorContains(t, err, "previous local database was recovered automatically")
	require.Equal(t, 1, restoreClient.restoreCalls)
	require.Equal(t, 1, safetyClient.dumpCalls)
	require.Equal(t, 1, safetyClient.restoreCalls)
	require.Contains(t, safetyClient.restorePaths[0], "local-before-restore")
}

type interruptedClient struct {
	fakeClient
	interrupt context.CancelFunc
}

func (client *interruptedClient) Restore(ctx context.Context, value connection.Connection, path string, options database.RestoreOptions) error {
	if client.restoreCalls == 0 {
		client.interrupt()
	}
	_ = client.fakeClient.Restore(ctx, value, path, options)
	return ctx.Err()
}

func TestPullRecoversLocalDatabaseAfterInterruption(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	client := &interruptedClient{interrupt: cancel}
	engine := Engine{Clients: fakeFactory(client), Store: snapshot.Store{Root: t.TempDir()}}
	value := connection.Connection{Driver: connection.DriverMySQL, Host: "localhost", Database: "app"}

	_, err := engine.Pull(ctx, value, value, Policy{AssumeYes: true})

	require.ErrorContains(t, err, "recovered automatically")
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 2, client.restoreCalls)
}
