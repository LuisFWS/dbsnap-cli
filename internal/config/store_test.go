package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProjectOverridesGlobalSnapshotsDir(t *testing.T) {
	dir := t.TempDir()
	globalPath := filepath.Join(dir, "config.yml")
	projectPath := filepath.Join(dir, ".dbsync.yml")
	require.NoError(t, os.WriteFile(globalPath, []byte("storage:\n  snapshots_dir: /tmp/all\n"), 0o600))
	require.NoError(t, os.WriteFile(projectPath, []byte("project: app\nsnapshots_dir: /tmp/one\n"), 0o600))

	effective, err := Load(globalPath, projectPath)

	require.NoError(t, err)
	require.Equal(t, "/tmp/one", effective.SnapshotsDir)
}

func TestProjectRejectsRemoteURL(t *testing.T) {
	projectPath := filepath.Join(t.TempDir(), ".dbsync.yml")
	require.NoError(t, os.WriteFile(projectPath, []byte("url: postgres://user:secret@host/app\n"), 0o600))

	_, err := Load("", projectPath)

	require.Error(t, err)
}

func TestGlobalConfigModeIs0600(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, WriteGlobal(path, Global{}))

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}
