package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/stretchr/testify/require"
)

func TestSnapshotPostgresMajorPrefersDumpClientVersion(t *testing.T) {
	record := snapshot.Record{Metadata: snapshot.Metadata{
		ServerVersion: "18.3", ClientVersion: "pg_dump (PostgreSQL) 18.4",
	}}

	require.Equal(t, 18, snapshotPostgresMajor(record))
}

func TestPreparePostgresSelectsExactMajorWithoutUsingPathDefault(t *testing.T) {
	version17 := writeCLIFakePostgresToolchain(t, "17.6", "170006")
	version18 := writeCLIFakePostgresToolchain(t, "18.4", "180003")
	t.Setenv("PATH", version17)
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	effective := config.Effective{}
	effective.Global.Clients.Postgres.BinDirs = []string{version18, version17}

	prepared, err := runtime.preparePostgresDump(context.Background(), effective, connection.Connection{
		Driver: connection.DriverPostgres, Host: "production.invalid", Database: "app",
	})

	require.NoError(t, err)
	require.Equal(t, 18, prepared.Server.Major)
	require.Equal(t, filepath.Join(version18, "pg_dump"), prepared.Tools.PgDump)
	require.Contains(t, output.String(), "compatibility: executable")
	require.Contains(t, output.String(), version18)
}

func TestPreparePostgresRestoreUsesDumpMajorAgainstOlderDestination(t *testing.T) {
	version17 := writeCLIFakePostgresToolchain(t, "17.9", "170009")
	version18 := writeCLIFakePostgresToolchain(t, "18.4", "170009")
	t.Setenv("PATH", version17)
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	effective := config.Effective{}
	effective.Global.Clients.Postgres.BinDirs = []string{version18, version17}
	record := snapshot.Record{Metadata: snapshot.Metadata{
		ServerVersion: "18.3", ClientVersion: "pg_dump (PostgreSQL) 18.4",
	}}

	prepared, err := runtime.preparePostgresRestore(context.Background(), effective, connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Database: "app",
	}, record)

	require.NoError(t, err)
	require.Equal(t, 17, prepared.Server.Major)
	require.Equal(t, 18, prepared.Tools.Major)
	require.Equal(t, filepath.Join(version18, "pg_restore"), prepared.Tools.PgRestore)
	require.NotContains(t, output.String(), "automatic local backup")
	require.NotContains(t, output.String(), "blocked")
}

func TestPostgresToolsModeAndDockerImage(t *testing.T) {
	mode, err := postgresToolsMode("")
	require.NoError(t, err)
	require.Equal(t, "auto", mode)
	require.Equal(t, "postgres:18-alpine", postgresDockerImage("", 18))
	require.Equal(t, "postgres:{major}-alpine", postgresDockerImagePattern(""))
	require.Equal(t, "custom/postgres:17", postgresDockerImage("custom/postgres:{major}", 17))
}

func TestLegacyPostgresRestoreUsesNewestAvailableClient(t *testing.T) {
	toolchains := []database.PostgresToolchain{{Major: 17}, {Major: 18}}

	require.Equal(t, 18, legacyPostgresRestoreMajor(toolchains, 17, "auto"))
	require.Equal(t, 17, legacyPostgresRestoreMajor([]database.PostgresToolchain{{Major: 17}}, 16, "host"))
	require.Equal(t, 18, legacyPostgresRestoreMajor(nil, 17, "docker"))
}

func TestLocalRestorePrintsRecoveryPromiseForDowngrade(t *testing.T) {
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	record := snapshot.Record{Metadata: snapshot.Metadata{ServerVersion: "18.3"}}

	runtime.printLocalPostgresCompatibilityWarning(record, database.PostgresServerVersion{Major: 17})
	require.Contains(t, output.String(), "automatic local backup and recovery")
}

func TestPreparePostgresRestoreFallsBackToDockerImage(t *testing.T) {
	directory := t.TempDir()
	docker := filepath.Join(directory, "docker")
	script := `#!/bin/sh
case "$*" in
  *"pg_dump --version"*) echo 'pg_dump (PostgreSQL) 18.4' ;;
  *"pg_restore --version"*) echo 'pg_restore (PostgreSQL) 18.4' ;;
  *"psql --version"*) echo 'psql (PostgreSQL) 18.4' ;;
  *"SHOW server_version_num"*) echo '170009' ;;
  *) exit 1 ;;
esac
`
	require.NoError(t, os.WriteFile(docker, []byte(script), 0o755))
	t.Setenv("PATH", directory)
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	effective := config.Effective{}
	effective.Global.Clients.Postgres.Mode = "docker"
	record := snapshot.Record{Metadata: snapshot.Metadata{
		ServerVersion: "18.3", ClientVersion: "pg_dump (PostgreSQL) 18.4",
	}}

	prepared, err := runtime.preparePostgresRestore(context.Background(), effective, connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Database: "app",
	}, record)

	require.NoError(t, err)
	require.Equal(t, "docker", prepared.Mode)
	require.Equal(t, "postgres:18-alpine", prepared.Image)
	require.Contains(t, output.String(), "Docker image postgres:18-alpine")
}

func writeCLIFakePostgresToolchain(t *testing.T, clientVersion, serverVersionNumber string) string {
	t.Helper()
	directory := t.TempDir()
	files := map[string]string{
		"pg_dump":    "#!/bin/sh\necho 'pg_dump (PostgreSQL) " + clientVersion + "'\n",
		"pg_restore": "#!/bin/sh\necho 'pg_restore (PostgreSQL) " + clientVersion + "'\n",
		"psql":       "#!/bin/sh\ncase \"$*\" in\n  *--version*) echo 'psql (PostgreSQL) " + clientVersion + "' ;;\n  *) echo '" + serverVersionNumber + "' ;;\nesac\n",
	}
	for name, contents := range files {
		require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o755))
	}
	return directory
}
