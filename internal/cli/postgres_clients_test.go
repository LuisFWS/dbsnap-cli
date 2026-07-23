package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/LuisFWS/dbs/internal/connection"
	"github.com/LuisFWS/dbs/internal/database"
	"github.com/LuisFWS/dbs/internal/snapshot"
	"github.com/stretchr/testify/require"
)

func TestPostgresRestoreBlocksNewerSnapshotIntoOlderDestination(t *testing.T) {
	record := snapshot.Record{Metadata: snapshot.Metadata{ServerVersion: "18.3"}}

	err := validatePostgresRestoreCompatibility(record, database.PostgresServerVersion{Number: "17.6", Major: 17})

	require.EqualError(t, err, "unsafe PostgreSQL restore blocked: snapshot source is major version 18 but destination is major version 17; use a destination on PostgreSQL 18 or newer")
}

func TestPostgresRestoreAcceptsSameOrNewerDestination(t *testing.T) {
	record := snapshot.Record{Metadata: snapshot.Metadata{ServerVersion: "17.6"}}

	require.NoError(t, validatePostgresRestoreCompatibility(record, database.PostgresServerVersion{Number: "17.7", Major: 17}))
	require.NoError(t, validatePostgresRestoreCompatibility(record, database.PostgresServerVersion{Number: "18.3", Major: 18}))
}

func TestPreparePostgresSelectsExactMajorWithoutUsingPathDefault(t *testing.T) {
	version17 := writeCLIFakePostgresToolchain(t, "17.6", "170006")
	version18 := writeCLIFakePostgresToolchain(t, "18.4", "180003")
	t.Setenv("PATH", version17)
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	effective := config.Effective{}
	effective.Global.Clients.Postgres.BinDirs = []string{version18, version17}

	prepared, err := runtime.preparePostgres(context.Background(), effective, connection.Connection{
		Driver: connection.DriverPostgres, Host: "production.invalid", Database: "app",
	}, "pg_dump")

	require.NoError(t, err)
	require.Equal(t, 18, prepared.Server.Major)
	require.Equal(t, filepath.Join(version18, "pg_dump"), prepared.Tools.PgDump)
	require.Contains(t, output.String(), "compatibility: ok")
	require.Contains(t, output.String(), version18)
}

func writeCLIFakePostgresToolchain(t *testing.T, clientVersion, serverVersionNumber string) string {
	t.Helper()
	directory := t.TempDir()
	files := map[string]string{
		"pg_dump":    "#!/bin/sh\necho 'pg_dump (PostgreSQL) " + clientVersion + "'\n",
		"pg_restore": "#!/bin/sh\necho 'pg_restore (PostgreSQL) " + clientVersion + "'\n",
		"psql":       "#!/bin/sh\necho '" + serverVersionNumber + "'\n",
	}
	for name, contents := range files {
		require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o755))
	}
	return directory
}
