package database

import (
	"context"
	"errors"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestMySQLPingUsesConfiguredDatabaseAndCredentials(t *testing.T) {
	for _, binary := range []string{"mariadb", "mysql"} {
		t.Run(binary, func(t *testing.T) {
			runner := &recordingRunner{}
			client := MySQLClient{Runner: runner, LookPath: func(name string) (string, error) {
				if name == binary {
					return name, nil
				}
				return "", errors.New("not installed")
			}}
			value := connection.Connection{
				Driver: connection.DriverMySQL, Host: "127.0.0.1", Port: "3307",
				Database: "app", Username: "user", Password: "secret",
			}
			if binary == "mariadb" {
				value.Driver = connection.DriverMariaDB
			}

			require.NoError(t, client.Ping(context.Background(), value))

			require.Len(t, runner.calls, 1)
			require.Equal(t, binary, runner.calls[0].name)
			require.Equal(t, []string{
				"--host=127.0.0.1", "--port=3307", "--user=user",
				"--connect-timeout=5", "--execute=DO 1", "app",
			}, runner.calls[0].args)
			require.Equal(t, []string{"MYSQL_PWD=secret"}, runner.calls[0].environment)
		})
	}
}

func TestMySQLPingPropagatesConnectionFailure(t *testing.T) {
	runner := &recordingRunner{failAt: 1}
	client := MySQLClient{Runner: runner, LookPath: func(name string) (string, error) { return name, nil }}
	value := connection.Connection{Driver: connection.DriverMySQL, Host: "localhost", Database: "app"}

	require.ErrorContains(t, client.Ping(context.Background(), value), "failed")
	require.Len(t, runner.calls, 1)
}

func TestMySQLPingRejectsMissingTools(t *testing.T) {
	runner := &recordingRunner{}
	client := MySQLClient{Runner: runner, LookPath: func(string) (string, error) { return "", errors.New("not installed") }}
	value := connection.Connection{Driver: connection.DriverMySQL, Host: "localhost", Database: "app"}

	require.ErrorContains(t, client.Ping(context.Background(), value), "neither mariadb nor mysql is installed")
	require.Empty(t, runner.calls)
}

func TestMariaDBDumpUsesRoutinesEventsTriggers(t *testing.T) {
	args := MySQLDumpArgs(connection.Connection{
		Driver: connection.DriverMariaDB, Host: "localhost", Port: "3306",
		Database: "app", Username: "user", Password: "secret",
	}, "/tmp/a.sql")

	require.Contains(t, args, "--routines")
	require.Contains(t, args, "--events")
	require.Contains(t, args, "--triggers")
	require.Contains(t, args, "--single-transaction")
	require.Contains(t, args, "--no-tablespaces")
	require.Contains(t, args, "--result-file=/tmp/a.sql")
	require.NotContains(t, args, "secret")
}

func TestMySQLResetQuotesDatabaseIdentifier(t *testing.T) {
	args := MySQLResetArgs(connection.Connection{
		Driver: connection.DriverMySQL, Host: "localhost", Database: "app`test", Password: "secret",
	})

	require.Contains(t, args, "--execute=DROP DATABASE IF EXISTS `app``test`; CREATE DATABASE `app``test`;")
	require.NotContains(t, args, "secret")
}
