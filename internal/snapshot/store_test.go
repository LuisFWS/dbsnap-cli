package snapshot

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestSnapshotMetadataContainsChecksumNotPassword(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "temporary.dump")
	require.NoError(t, os.WriteFile(source, []byte("fixture dump"), 0o600))
	store := Store{Root: filepath.Join(dir, "snapshots"), Now: func() time.Time {
		return time.Date(2026, 7, 22, 12, 30, 0, 0, time.UTC)
	}}

	record, err := store.Save(source, Metadata{
		Driver: connection.DriverPostgres, Host: "db…host", Database: "app",
		Project: "my-app", Profile: "production", ClientVersion: "pg_dump 17",
		ClientPath: "/postgres/17/bin/pg_dump", ServerVersion: "17.6", DumpFormat: "custom",
	})

	require.NoError(t, err)
	require.Equal(t, "20260722-123000--my-app--production--app.dump", filepath.Base(record.Path))
	require.Len(t, record.Metadata.Checksum, 64)
	require.Equal(t, int64(len("fixture dump")), record.Metadata.Size)
	data, err := os.ReadFile(record.MetadataPath)
	require.NoError(t, err)
	require.NotContains(t, string(data), "secret")
	require.Contains(t, string(data), record.Metadata.Checksum)
	require.Contains(t, string(data), `"source_server_version": "17.6"`)
	require.Contains(t, string(data), `"client_path": "/postgres/17/bin/pg_dump"`)
}

func TestSnapshotRejectsEmptyDump(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "empty.sql")
	require.NoError(t, os.WriteFile(source, nil, 0o600))

	_, err := (Store{Root: filepath.Join(dir, "snapshots")}).Save(source, Metadata{
		Driver: connection.DriverMySQL, Database: "app", Profile: "production",
	})

	require.Error(t, err)
}

func TestLoadRejectsSnapshotWithChecksumMismatch(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "temporary.dump")
	require.NoError(t, os.WriteFile(source, []byte("original"), 0o600))
	store := Store{Root: filepath.Join(dir, "snapshots")}
	record, err := store.Save(source, Metadata{
		Driver: connection.DriverPostgres, Database: "app", Profile: "production",
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(record.Path, []byte("tampered"), 0o600))

	_, err = Load(record.Path)

	require.Error(t, err)
	require.Contains(t, err.Error(), "checksum")
}
