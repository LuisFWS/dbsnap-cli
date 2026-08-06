package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/stretchr/testify/require"
)

func TestDeleteMovesSnapshotAndMetadataToTrash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	record := saveTestSnapshot(t, filepath.Join(home, "BACKUPS_DB"), "app", "production", "app")
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	cwd := t.TempDir()
	runtime.Getwd = func() (string, error) { return cwd, nil }

	require.NoError(t, runtime.runDelete(record.Path, "", true))

	require.NoFileExists(t, record.Path)
	require.NoFileExists(t, record.MetadataPath)
	destination := filepath.Join(home, ".Trash", "dbs", filepath.Base(record.Path))
	require.FileExists(t, destination)
	require.FileExists(t, destination+".meta.json")
	require.Contains(t, output.String(), "Snapshot moved to Trash")
}

func TestDeleteAllSnapshotsMovesOnlyCurrentProjectToTrash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root, storeRoot := configuredLaravelProject(t)
	current := saveTestSnapshot(t, storeRoot, "mx2", "production", "mx2")
	other := saveTestSnapshot(t, storeRoot, "other", "production", "other")
	runtime := NewRuntime(strings.NewReader("y\n"), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runDeleteAll("mx2", false))

	require.NoFileExists(t, current.Path)
	require.FileExists(t, other.Path)
	require.FileExists(t, filepath.Join(home, ".Trash", "dbs", filepath.Base(current.Path)))
}

func TestDeleteAllRequiresExplicitProject(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	require.EqualError(t, runtime.runDeleteAll("", true), "--all requires --project to identify the exact deletion scope")
	require.NotNil(t, newDeleteCommand(runtime).Flags().Lookup("all"))
}

func TestOpenBackupFolderUsesConfiguredSnapshotDirectory(t *testing.T) {
	root, storeRoot := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.Choose = func(string, []ui.Choice) (string, error) { return interactiveBack, nil }
	runtime.RunOpen = func(command *exec.Cmd) error {
		require.Equal(t, []string{"open", storeRoot}, command.Args)
		return nil
	}

	require.NoError(t, runtime.interactiveOpenBackupFolder("mx2"))
}

func TestListFiltersSnapshotsByProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := filepath.Join(home, "BACKUPS_DB")
	appRecord := saveTestSnapshot(t, root, "app", "production", "app_db")
	otherRecord := saveTestSnapshot(t, root, "other", "production", "other_db")
	globalPath, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(globalPath, config.Global{Projects: map[string]config.Project{
		"app": {}, "other": {},
	}}))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	cwd := t.TempDir()
	runtime.Getwd = func() (string, error) { return cwd, nil }

	require.NoError(t, runtime.runList("app"))

	require.Contains(t, output.String(), appRecord.Path)
	require.NotContains(t, output.String(), otherRecord.Path)
	require.Contains(t, output.String(), "SNAPSHOTS · APP")
	require.Contains(t, output.String(), "1 snapshot found")
	require.Contains(t, output.String(), "Created")
	require.Contains(t, output.String(), "Project")
	require.Contains(t, output.String(), "Connection")
	require.Contains(t, output.String(), "production")
	require.Contains(t, output.String(), "Database")
	require.Contains(t, output.String(), "app_db")
	require.Contains(t, output.String(), "10 B")
	require.Contains(t, output.String(), "$ dbs restore "+shellArgument(appRecord.Path)+" --yes")
}

func TestHumanizeBytes(t *testing.T) {
	require.Equal(t, "790 B", humanizeBytes(790))
	require.Equal(t, "75.4 MB", humanizeBytes(79_085_773))
}

func TestSortSnapshotsNewestFirst(t *testing.T) {
	records := []snapshot.Record{
		{Path: "old.sql", Metadata: snapshot.Metadata{CreatedAt: time.Date(2026, 7, 22, 18, 24, 0, 0, time.UTC)}},
		{Path: "new.sql", Metadata: snapshot.Metadata{CreatedAt: time.Date(2026, 7, 22, 18, 55, 0, 0, time.UTC)}},
		{Path: "middle.sql", Metadata: snapshot.Metadata{CreatedAt: time.Date(2026, 7, 22, 18, 49, 0, 0, time.UTC)}},
	}

	sortSnapshotsNewestFirst(records)

	require.Equal(t, []string{"new.sql", "middle.sql", "old.sql"}, []string{records[0].Path, records[1].Path, records[2].Path})
}

func TestSnapshotChoiceLabelIdentifiesProjectConnectionAndDatabase(t *testing.T) {
	createdAt := time.Date(2026, 7, 22, 23, 54, 0, 0, time.UTC)
	record := snapshot.Record{Metadata: snapshot.Metadata{
		Project:   "crm-basic",
		Profile:   "production",
		Database:  "crm_basic",
		CreatedAt: createdAt,
	}}

	require.Equal(t,
		"crm-basic · production · crm_basic · "+createdAt.Local().Format("02/01 15:04"),
		snapshotChoiceLabel(record),
	)
}

func saveTestSnapshot(t *testing.T, root, projectIDValue, profile, database string) snapshot.Record {
	t.Helper()
	dump := filepath.Join(t.TempDir(), "dump.sql")
	require.NoError(t, os.WriteFile(dump, []byte("select 1;\n"), 0o600))
	store := snapshot.Store{Root: root, Now: func() time.Time {
		return time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)
	}}
	record, err := store.Save(dump, snapshot.Metadata{
		Project: projectIDValue, Profile: profile, Driver: connection.DriverPostgres, Database: database,
	})
	require.NoError(t, err)
	return record
}
