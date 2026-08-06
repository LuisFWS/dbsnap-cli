package project

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	connectionpkg "github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestDiscoverLaravelFromNestedDirectory(t *testing.T) {
	root := filepath.Join("..", "..", "tests", "fixtures", "laravel")
	context, err := Discover(filepath.Join(root, "app", "Jobs"))

	require.NoError(t, err)
	require.Equal(t, FrameworkLaravel, context.Framework)
	require.Equal(t, filepath.Clean(root), context.Root)
}

func TestResolveLaravelDefaultDB(t *testing.T) {
	context, err := Discover(filepath.Join("..", "..", "tests", "fixtures", "laravel"))
	require.NoError(t, err)

	connection, err := ResolveLocal(context, config.Local{})

	require.NoError(t, err)
	require.Equal(t, connectionpkg.DriverPostgres, connection.Driver)
	require.Equal(t, "laravel", connection.Database)
}

func TestResolvePrismaDatabaseURL(t *testing.T) {
	context, err := Discover(filepath.Join("..", "..", "tests", "fixtures", "prisma"))
	require.NoError(t, err)

	connection, err := ResolveLocal(context, config.Local{})

	require.NoError(t, err)
	require.Equal(t, connectionpkg.DriverPostgres, connection.Driver)
	require.Equal(t, "prisma", connection.Database)
}

func TestMissingLocalConnectionFailsBeforeOperation(t *testing.T) {
	context := Context{Framework: FrameworkUnknown, Env: map[string]string{}}

	_, err := ResolveLocal(context, config.Local{})

	require.Error(t, err)
	require.Contains(t, err.Error(), "local database")
}

func TestDiscoverKeepsNestedFrameworkAndParentProjectFile(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "apps", "api")
	require.NoError(t, os.MkdirAll(filepath.Join(app, "prisma"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".dbsync.yml"), []byte("project: monorepo\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(app, ".env"), []byte("DATABASE_URL=postgresql://user:password@localhost/app\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(app, "prisma", "schema.prisma"), []byte("datasource db {}\n"), 0o600))

	context, err := Discover(app)

	require.NoError(t, err)
	require.Equal(t, app, context.Root)
	require.Equal(t, filepath.Join(root, ".dbsync.yml"), context.ProjectFile)
}

func TestDotEnvSupportsInlineComments(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "artisan"), []byte("#!/usr/bin/env php\n"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".env"), []byte("DB_CONNECTION=pgsql\nDB_HOST=localhost # local\nDB_DATABASE=app\n"), 0o600))

	context, err := Discover(root)
	require.NoError(t, err)
	resolved, err := ResolveLocal(context, config.Local{})

	require.NoError(t, err)
	require.Equal(t, "localhost", resolved.Host)
}

func TestDiscoverPackageRootFromDatabaseURL(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".env"), []byte("DATABASE_URL=postgresql://user:password@localhost/app\n"), 0o600))

	context, err := Discover(root)
	require.NoError(t, err)
	resolved, err := ResolveLocal(context, config.Local{})

	require.NoError(t, err)
	require.Equal(t, connectionpkg.DriverPostgres, resolved.Driver)
}
