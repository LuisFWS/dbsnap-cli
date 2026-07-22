package project

import (
	"path/filepath"
	"testing"

	"github.com/luisf/dbs/internal/config"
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
	require.Equal(t, "postgres", connection.Driver)
	require.Equal(t, "laravel", connection.Database)
}

func TestResolvePrismaDatabaseURL(t *testing.T) {
	context, err := Discover(filepath.Join("..", "..", "tests", "fixtures", "prisma"))
	require.NoError(t, err)

	connection, err := ResolveLocal(context, config.Local{})

	require.NoError(t, err)
	require.Equal(t, "postgres", connection.Driver)
	require.Equal(t, "prisma", connection.Database)
}

func TestMissingLocalConnectionFailsBeforeOperation(t *testing.T) {
	context := Context{Framework: FrameworkUnknown, Env: map[string]string{}}

	_, err := ResolveLocal(context, config.Local{})

	require.Error(t, err)
	require.Contains(t, err.Error(), "local database")
}
