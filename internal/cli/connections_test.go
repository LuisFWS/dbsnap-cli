package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/stretchr/testify/require"
)

func TestConnectionsCommandRegistersManagementSubcommands(t *testing.T) {
	command := newConnectionsCommand(NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}))
	names := make(map[string]bool)
	for _, child := range command.Commands() {
		names[child.Name()] = true
	}

	for _, name := range []string{"list", "add", "edit", "remove", "test"} {
		require.True(t, names[name], name)
	}
}

func TestConnectionAddAndListMasksDirectURL(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader("postgresql://user:secret@database.example.com:5432/app\n"), output, &bytes.Buffer{})

	require.NoError(t, runtime.runConnectionAdd("production"))

	path, err := config.GlobalPath()
	require.NoError(t, err)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	output.Reset()
	require.NoError(t, runtime.runConnections())
	require.Contains(t, output.String(), "production")
	require.Contains(t, output.String(), "postgres")
	require.NotContains(t, output.String(), "secret")
	require.NotContains(t, output.String(), "database.example.com")
}

func TestConnectionListDoesNotResolveOnePasswordReference(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "dbs", "config.yml")
	global := config.Global{Connections: map[string]config.ConnectionProfile{
		"production": {URL: "op://Private/Production/database_url"},
	}}
	require.NoError(t, config.WriteGlobal(path, global))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})

	require.NoError(t, runtime.runConnections())

	require.Contains(t, output.String(), "production")
	require.Contains(t, output.String(), "1password")
	require.NotContains(t, output.String(), "Private/Production")
}

func TestConfigSetGlobalSnapshotsDirectory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, runtime.runConfigSet("snapshots-dir", "/tmp/dbs-snapshots"))

	path, err := config.GlobalPath()
	require.NoError(t, err)
	effective, err := config.Load(path, "")
	require.NoError(t, err)
	require.Equal(t, "/tmp/dbs-snapshots", effective.Global.Storage.SnapshotsDir)
}

func TestConfigSetProjectSnapshotsDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o600))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runConfigSet("project-snapshots-dir", "/tmp/project-snapshots"))

	projectPath := filepath.Join(root, ".dbsync.yml")
	contents, err := os.ReadFile(projectPath)
	require.NoError(t, err)
	require.Contains(t, string(contents), "snapshots_dir: /tmp/project-snapshots")
	require.NotContains(t, string(contents), "local: null")
}

func TestConfigSetProjectDefaultSource(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o600))
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Connections: map[string]config.ConnectionProfile{
		"production": {URL: "postgresql://user:secret@host/app"},
	}}))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runConfigSet("default-source", "production"))

	effective, err := config.Load(path, filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	require.Equal(t, "production", effective.DefaultSource)
}

func TestConnectionRemoveWithYesDeletesProfile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Connections: map[string]config.ConnectionProfile{
		"production": {URL: "postgresql://user:secret@host/app"},
	}}))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, runtime.runConnectionRemove("production", true))

	effective, err := config.Load(path, "")
	require.NoError(t, err)
	require.NotContains(t, effective.Global.Connections, "production")
}
