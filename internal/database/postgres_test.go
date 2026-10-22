package database

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestPostgresDumpUsesCustomFormat(t *testing.T) {
	args := PostgresDumpArgs(connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Port: "5432",
		Database: "app", Username: "user", Password: "secret",
	}, "/tmp/a.dump")

	require.Contains(t, args, "-Fc")
	require.Contains(t, args, "--no-owner")
	require.Contains(t, args, "--file=/tmp/a.dump")
	require.NotContains(t, args, "secret")
}

func TestRemotePostgresRestoreCleansDestinationAtomically(t *testing.T) {
	args := PostgresRestoreArgs(connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Database: "app",
	}, "/tmp/a.dump", RestoreOptions{})

	require.Contains(t, args, "--clean")
	require.Contains(t, args, "--if-exists")
	require.Contains(t, args, "--exit-on-error")
	require.Contains(t, args, "--single-transaction")
	require.NotContains(t, args, "postgresql://")
}

func TestLocalPostgresRestoreUsesEmptyDatabaseWithoutClean(t *testing.T) {
	args := PostgresRestoreArgs(connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Database: "app",
	}, "/tmp/a.dump", RestoreOptions{RecreateDatabase: true})

	require.NotContains(t, args, "--clean")
	require.NotContains(t, args, "--if-exists")
	require.Contains(t, args, "--exit-on-error")
	require.Contains(t, args, "--single-transaction")
}

func TestPostgresResetQuotesDatabaseAndOwner(t *testing.T) {
	args := PostgresResetArgs(connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Port: "5432",
		Database: `app"test`, Username: `user"name`, Password: "secret",
	})

	require.Contains(t, args, "--dbname=postgres")
	require.Contains(t, args, `--command=DROP DATABASE IF EXISTS "app""test" WITH (FORCE)`)
	require.Contains(t, args, `--command=CREATE DATABASE "app""test" OWNER "user""name"`)
	require.NotContains(t, args, "secret")
}

func TestPostgresResetUsesTemplateOneWhenTargetIsPostgres(t *testing.T) {
	args := PostgresResetArgs(connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Database: "postgres",
	})

	require.Contains(t, args, "--dbname=template1")
}

func TestPostgresLocalRestoreResetsBeforeAtomicRestore(t *testing.T) {
	runner := &recordingRunner{}
	client := PostgresClient{Runner: runner}
	destination := connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Database: "app", Username: "user",
	}

	err := client.Restore(context.Background(), destination, "/tmp/a.dump", RestoreOptions{RecreateDatabase: true})

	require.NoError(t, err)
	require.Len(t, runner.calls, 2)
	require.Equal(t, "psql", runner.calls[0].name)
	require.Equal(t, "pg_restore", runner.calls[1].name)
	require.NotContains(t, runner.calls[1].args, "--clean")
}

func TestPostgresLocalRestoreStopsWhenResetFails(t *testing.T) {
	runner := &recordingRunner{failAt: 1}
	client := PostgresClient{Runner: runner}
	destination := connection.Connection{Driver: connection.DriverPostgres, Host: "localhost", Database: "app"}

	err := client.Restore(context.Background(), destination, "/tmp/a.dump", RestoreOptions{RecreateDatabase: true})

	require.ErrorContains(t, err, `could not recreate local PostgreSQL database "app"`)
	require.Len(t, runner.calls, 1)
}

func TestPostgresRemoteRestoreNeverRecreatesDatabase(t *testing.T) {
	runner := &recordingRunner{}
	client := PostgresClient{Runner: runner}
	destination := connection.Connection{Driver: connection.DriverPostgres, Host: "remote", Database: "production"}

	err := client.Restore(context.Background(), destination, "/tmp/a.dump", RestoreOptions{})

	require.NoError(t, err)
	require.Len(t, runner.calls, 1)
	require.Equal(t, "pg_restore", runner.calls[0].name)
	require.Contains(t, runner.calls[0].args, "--clean")
}

func TestPostgresClientUsesResolvedToolchainPaths(t *testing.T) {
	runner := &recordingRunner{}
	client := PostgresClient{
		Runner: runner, PgDump: "/postgres/18/bin/pg_dump", PgRestore: "/postgres/18/bin/pg_restore", Psql: "/postgres/18/bin/psql",
	}
	value := connection.Connection{Driver: connection.DriverPostgres, Host: "localhost", Database: "app"}

	require.NoError(t, client.Dump(context.Background(), value, "/tmp/a.dump"))
	require.NoError(t, client.Restore(context.Background(), value, "/tmp/a.dump", RestoreOptions{RecreateDatabase: true}))

	require.Equal(t, "/postgres/18/bin/pg_dump", runner.calls[0].name)
	require.Equal(t, "/postgres/18/bin/psql", runner.calls[1].name)
	require.Equal(t, "/postgres/18/bin/pg_restore", runner.calls[2].name)
}

type runnerCall struct {
	name        string
	args        []string
	environment []string
}

type recordingRunner struct {
	calls  []runnerCall
	failAt int
}

func (runner *recordingRunner) Run(_ context.Context, name string, args, environment []string, _ io.Reader) error {
	runner.calls = append(runner.calls, runnerCall{name: name, args: append([]string(nil), args...), environment: append([]string(nil), environment...)})
	if runner.failAt == len(runner.calls) {
		return errors.New("failed")
	}
	return nil
}
