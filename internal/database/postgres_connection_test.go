package database

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestPostgresOperationsPreserveTLSWithoutSecretsInArguments(t *testing.T) {
	runner := &recordingRunner{}
	client := PostgresClient{Runner: runner}
	value := connection.Connection{
		Driver: connection.DriverPostgres, Host: "127.0.0.1", Port: "15432",
		OriginalHost: "database.example.com", Database: "app", Password: "synthetic-tls-canary",
		URLParams: "sslmode=verify-full&sslrootcert=%2Fcerts%2Froot.pem&connect_timeout=5",
	}
	require.NoError(t, client.Dump(context.Background(), value, "/tmp/a.dump"))
	require.NoError(t, client.Restore(context.Background(), value, "/tmp/a.dump", RestoreOptions{RecreateDatabase: true}))
	require.Len(t, runner.calls, 3)
	for _, call := range runner.calls {
		require.Contains(t, call.args, "--host=database.example.com")
		require.Contains(t, call.args, "--port=15432")
		require.Contains(t, call.environment, "PGHOSTADDR=127.0.0.1")
		require.Contains(t, call.environment, "PGSSLMODE=verify-full")
		require.Contains(t, call.environment, "PGSSLROOTCERT=/certs/root.pem")
		require.Contains(t, call.environment, "PGCONNECT_TIMEOUT=5")
		require.Contains(t, call.environment, "PGPASSWORD=synthetic-tls-canary")
		require.NotContains(t, strings.Join(call.args, " "), "canary")
	}
}

func TestPostgresInvalidOptionsStopBeforeAnyDatabaseCommand(t *testing.T) {
	for _, options := range []string{
		"sslmode=synthetic-invalid-canary", "sslmode=", "sslmode=require&sslmode=disable",
		"sslmode=%ZZ", "sslrootcert=%00", "password=synthetic-query-canary",
		"host=attacker.example", "sslmode=require&sslrootcert=system",
	} {
		t.Run(options, func(t *testing.T) {
			value := connection.Connection{Driver: connection.DriverPostgres, Host: "localhost", Database: "app", URLParams: options}
			runner := &recordingRunner{}
			client := PostgresClient{Runner: runner}
			for _, err := range []error{
				client.Dump(context.Background(), value, "/tmp/a.dump"),
				client.Restore(context.Background(), value, "/tmp/a.dump", RestoreOptions{RecreateDatabase: true}),
			} {
				require.Error(t, err)
				require.NotContains(t, err.Error(), "canary")
			}
			require.Empty(t, runner.calls)
			_, err := QueryPostgresServerVersion(context.Background(), value, nil)
			require.ErrorContains(t, err, "PostgreSQL")
			require.NotContains(t, err.Error(), "without psql")
			_, err = QueryPostgresServerVersionDocker(context.Background(), value, "/does-not-exist", "postgres:18-alpine")
			require.ErrorContains(t, err, "PostgreSQL")
			require.NotContains(t, err.Error(), "canary")
		})
	}
}

func TestPostgresPreflightPassesTLSWithHostAndDockerTools(t *testing.T) {
	directory := t.TempDir()
	client := filepath.Join(directory, "client")
	script := `#!/bin/sh
test "$PGSSLMODE" = verify-full || exit 10
test "$PGSSLROOTCERT" = system || exit 11
test "$PGPASSWORD" = synthetic-tls-canary || exit 12
for argument do
  case "$argument" in *canary*) exit 13 ;; esac
done
echo 180003
`
	require.NoError(t, os.WriteFile(client, []byte(script), 0o700))
	value := connection.Connection{
		Driver: connection.DriverPostgres, Host: "database.example.com", Database: "app",
		Password: "synthetic-tls-canary", URLParams: "sslrootcert=system",
	}
	version, err := QueryPostgresServerVersion(context.Background(), value, []PostgresToolchain{{Psql: client}})
	require.NoError(t, err)
	require.Equal(t, "18.3", version.Number)
	version, err = QueryPostgresServerVersionDocker(context.Background(), value, client, "postgres:18-alpine")
	require.NoError(t, err)
	require.Equal(t, "18.3", version.Number)
	environment, err := postgresEnvironment(value)
	require.NoError(t, err)
	args, err := dockerPostgresArgs("postgres:18-alpine", "psql", appendConnectionArgs(nil, value), environment)
	require.NoError(t, err)
	require.Contains(t, args, "PGSSLMODE")
	require.Contains(t, args, "PGSSLROOTCERT")
	require.NotContains(t, strings.Join(args, " "), "canary")
}

func TestPostgresTLSOptionsOverrideInheritedPolicy(t *testing.T) {
	t.Setenv("PGSSLMODE", "disable")
	t.Setenv("PGSSLROOTCERT", "")
	environment, err := postgresEnvironment(connection.Connection{URLParams: "sslmode=verify-full"})
	require.NoError(t, err)
	require.Contains(t, environment, "PGSSLMODE=verify-full")
	require.NotContains(t, environment, "PGSSLMODE=disable")
	t.Setenv("PGSSLMODE", "verify-full")
	environment, err = postgresEnvironment(connection.Connection{})
	require.NoError(t, err)
	require.Contains(t, environment, "PGSSLMODE=verify-full")
}

func TestPostgresDatabaseCannotOverrideConnectionPolicy(t *testing.T) {
	for _, database := range []string{"dbname=app sslmode=disable", "postgresql://attacker.example/app", "postgres://attacker.example/app"} {
		runner := &recordingRunner{}
		client := PostgresClient{Runner: runner}
		value := connection.Connection{Driver: connection.DriverPostgres, Host: "database.example.com", Database: database, URLParams: "sslmode=verify-full"}
		require.ErrorContains(t, client.Dump(context.Background(), value, "/tmp/a.dump"), "must not be a connection string")
		require.ErrorContains(t, client.Restore(context.Background(), value, "/tmp/a.dump", RestoreOptions{}), "must not be a connection string")
		require.Empty(t, runner.calls)
	}
}

func TestDockerRefusesUnsupportedCertificateAndHostnamePolicies(t *testing.T) {
	for _, key := range []string{"sslrootcert", "sslcert", "sslkey", "sslcrl"} {
		value := connection.Connection{Host: "database.example.com", URLParams: url.Values{key: {"/private/cert-canary"}}.Encode()}
		environment, err := postgresEnvironment(value)
		require.NoError(t, err)
		_, err = dockerPostgresArgs("postgres:18-alpine", "psql", appendConnectionArgs(nil, value), environment)
		require.ErrorContains(t, err, "require host client tools")
		require.NotContains(t, err.Error(), "cert-canary")
	}
	for _, value := range []connection.Connection{
		{Host: "127.0.0.1", OriginalHost: "database.example.com", URLParams: "sslmode=verify-full"},
		{Host: "localhost", URLParams: "sslrootcert=system"},
	} {
		environment, err := postgresEnvironment(value)
		require.NoError(t, err)
		_, err = dockerPostgresArgs("postgres:18-alpine", "psql", appendConnectionArgs(nil, value), environment)
		require.ErrorContains(t, err, "requires host client tools")
	}
	value := connection.Connection{Host: "127.0.0.1", OriginalHost: "database.example.com", URLParams: "sslmode=require"}
	environment, err := postgresEnvironment(value)
	require.NoError(t, err)
	args, err := dockerPostgresArgs("postgres:18-alpine", "psql", appendConnectionArgs(nil, value), environment)
	require.NoError(t, err)
	require.Contains(t, args, "--host=host.docker.internal")
	require.Contains(t, args, "PGSSLMODE")
	require.NotContains(t, args, "PGHOSTADDR")
}
