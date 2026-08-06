package database

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestDockerPostgresArgsMapsLocalHostAndSnapshot(t *testing.T) {
	args, err := dockerPostgresArgs("postgres:18-alpine", "pg_restore", []string{
		"--host=localhost", "--dbname=app", "/tmp/backups/app.dump",
	}, []string{"PGPASSWORD=secret"})

	require.NoError(t, err)
	require.Contains(t, args, "--env")
	require.Contains(t, args, "PGPASSWORD")
	require.NotContains(t, args, "PGPASSWORD=secret")
	require.Contains(t, args, "/tmp/backups:/backups:ro")
	require.Contains(t, args, "--host=host.docker.internal")
	require.Contains(t, args, "/backups/app.dump")
}

func TestDockerPostgresArgsMapsDumpDestination(t *testing.T) {
	args, err := dockerPostgresArgs("postgres:18-alpine", "pg_dump", []string{
		"--host=127.0.0.1", "--file=/tmp/backups/app.dump", "app",
	}, nil)

	require.NoError(t, err)
	require.Contains(t, args, "--host=host.docker.internal")
	require.Contains(t, args, "--file=/backups/app.dump")
	require.Contains(t, args, "/tmp/backups:/backups")
	require.NotContains(t, args, "/tmp/backups:/backups:ro")
}

func TestInspectAndQueryDockerPostgres(t *testing.T) {
	docker := filepath.Join(t.TempDir(), "docker")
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

	toolchain, err := InspectDockerPostgresToolchain(context.Background(), docker, "postgres:18-alpine")
	require.NoError(t, err)
	require.Equal(t, 18, toolchain.Major)

	server, err := QueryPostgresServerVersionDocker(context.Background(), connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Database: "app",
	}, docker, "postgres:18-alpine")
	require.NoError(t, err)
	require.Equal(t, "17.9", server.Number)
}
