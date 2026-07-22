package database

import (
	"testing"

	"github.com/LuisFWS/dbs/internal/connection"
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

func TestPostgresRestoreCleansDestination(t *testing.T) {
	args := PostgresRestoreArgs(connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Database: "app",
	}, "/tmp/a.dump")

	require.Contains(t, args, "--clean")
	require.Contains(t, args, "--if-exists")
	require.NotContains(t, args, "postgresql://")
}
