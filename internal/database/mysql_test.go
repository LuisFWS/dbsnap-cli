package database

import (
	"testing"

	"github.com/luisf/dbs/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestMariaDBDumpUsesRoutinesEventsTriggers(t *testing.T) {
	args := MySQLDumpArgs(connection.Connection{
		Driver: connection.DriverMariaDB, Host: "localhost", Port: "3306",
		Database: "app", Username: "user", Password: "secret",
	}, "/tmp/a.sql")

	require.Contains(t, args, "--routines")
	require.Contains(t, args, "--events")
	require.Contains(t, args, "--triggers")
	require.Contains(t, args, "--single-transaction")
	require.Contains(t, args, "--result-file=/tmp/a.sql")
	require.NotContains(t, args, "secret")
}
