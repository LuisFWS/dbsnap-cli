package cli

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultSnapshotDirectoryUsesBackupsDB(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	directory, err := resolveSnapshotsDir("")

	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "BACKUPS_DB"), directory)
}
