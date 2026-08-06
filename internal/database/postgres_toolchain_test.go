package database

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestDiscoverPostgresToolchainsFindsEveryPathInstallation(t *testing.T) {
	version17 := writeFakePostgresToolchain(t, "17.6", "170006")
	version18 := writeFakePostgresToolchain(t, "18.4", "180004")
	t.Setenv("PATH", version17+string(os.PathListSeparator)+version18)

	toolchains, err := DiscoverPostgresToolchains(context.Background(), nil)

	require.NoError(t, err)
	require.Contains(t, toolchainMajors(toolchains), 17)
	require.Contains(t, toolchainMajors(toolchains), 18)
	selected, err := SelectPostgresToolchain(toolchains, 18)
	require.NoError(t, err)
	require.Equal(t, filepath.Clean(version18), filepath.Clean(selected.BinDir))
}

func TestConfiguredPostgresDirectoryHasPriorityForSameMajor(t *testing.T) {
	pathVersion := writeFakePostgresToolchain(t, "18.2", "180002")
	configured := writeFakePostgresToolchain(t, "18.4", "180004")
	t.Setenv("PATH", pathVersion)

	toolchains, err := DiscoverPostgresToolchains(context.Background(), []string{configured})

	require.NoError(t, err)
	selected, err := SelectPostgresToolchain(toolchains, 18)
	require.NoError(t, err)
	require.Equal(t, filepath.Clean(configured), filepath.Clean(selected.BinDir))
	require.True(t, selected.Configured)
}

func TestSelectPostgresToolchainRejectsDifferentMajor(t *testing.T) {
	_, err := SelectPostgresToolchain([]PostgresToolchain{{Major: 17}}, 18)

	require.EqualError(t, err, "PostgreSQL server 18 requires client tools from major version 18; installed complete versions: 17")
}

func TestQueryPostgresServerVersionUsesNewestAvailablePsql(t *testing.T) {
	directory := writeFakePostgresToolchain(t, "18.4", "180003")
	toolchain, ok := inspectPostgresToolchain(context.Background(), directory)
	require.True(t, ok)

	version, err := QueryPostgresServerVersion(context.Background(), connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Database: "app",
	}, []PostgresToolchain{toolchain})

	require.NoError(t, err)
	require.Equal(t, "18.3", version.Number)
	require.Equal(t, 18, version.Major)
}

func TestParsePostgresMajor(t *testing.T) {
	major, ok := ParsePostgresMajor("18.3")
	require.True(t, ok)
	require.Equal(t, 18, major)

	major, ok = ParsePostgresMajor("pg_dump (PostgreSQL) 17.6")
	require.True(t, ok)
	require.Equal(t, 17, major)
}

func writeFakePostgresToolchain(t *testing.T, clientVersion, serverVersionNumber string) string {
	t.Helper()
	directory := t.TempDir()
	writeExecutable(t, filepath.Join(directory, "pg_dump"), "#!/bin/sh\necho 'pg_dump (PostgreSQL) "+clientVersion+"'\n")
	writeExecutable(t, filepath.Join(directory, "pg_restore"), "#!/bin/sh\necho 'pg_restore (PostgreSQL) "+clientVersion+"'\n")
	writeExecutable(t, filepath.Join(directory, "psql"), "#!/bin/sh\ncase \"$*\" in\n  *--version*) echo 'psql (PostgreSQL) "+clientVersion+"' ;;\n  *) echo '"+serverVersionNumber+"' ;;\nesac\n")
	return directory
}

func writeExecutable(t *testing.T, path, contents string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o755))
}

func toolchainMajors(toolchains []PostgresToolchain) []int {
	result := make([]int, 0, len(toolchains))
	for _, toolchain := range toolchains {
		result = append(result, toolchain.Major)
	}
	return result
}
