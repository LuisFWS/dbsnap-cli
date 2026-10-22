package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAppOptionsCommentsSurviveSaving(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	global := Global{Apps: Apps{Config: "vscode", Database: "dbx"}}
	for index := 0; index < 2; index++ {
		require.NoError(t, WriteGlobal(path, global))
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, 1, strings.Count(string(data), "Opções: vscode, cursor, zed"))
		require.Contains(t, string(data), "Opções: dbx (único suportado atualmente)")
		loaded, err := Load(path, "")
		require.NoError(t, err)
		require.Equal(t, global.Apps, loaded.Global.Apps)
		global = loaded.Global
	}
}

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

func TestProjectLoadsCustomCommands(t *testing.T) {
	projectPath := filepath.Join(t.TempDir(), ".dbsync.yml")
	require.NoError(t, os.WriteFile(projectPath, []byte("project: app\ncommands:\n  run-dev: npm run dev\n"), 0o600))

	effective, err := Load(filepath.Join(t.TempDir(), "config.yml"), projectPath)

	require.NoError(t, err)
	require.Equal(t, map[string]string{"run-dev": "npm run dev"}, effective.Commands)
}

func TestCommandPrecedenceUsesGlobalThenGlobalProjectThenProjectFile(t *testing.T) {
	directory := t.TempDir()
	globalPath := filepath.Join(directory, "config.yml")
	projectPath := filepath.Join(directory, ".dbsync.yml")
	require.NoError(t, os.WriteFile(globalPath, []byte("commands:\n  run-dev: npm run dev\n  test: npm test\nprojects:\n  app:\n    commands:\n      run-dev: yarn dev\n      lint: yarn lint\n"), 0o600))
	require.NoError(t, os.WriteFile(projectPath, []byte("project: app\ncommands:\n  run-dev: pnpm dev\n"), 0o600))

	effective, err := Load(globalPath, projectPath)

	require.NoError(t, err)
	require.Equal(t, map[string]string{
		"run-dev": "pnpm dev", "test": "npm test", "lint": "yarn lint",
	}, effective.Commands)
}

func TestConnectionPrecedenceUsesGlobalProjectThenProjectFile(t *testing.T) {
	directory := t.TempDir()
	globalPath := filepath.Join(directory, "config.yml")
	projectPath := filepath.Join(directory, ".dbsync.yml")
	require.NoError(t, os.WriteFile(globalPath, []byte("projects:\n  app:\n    connections:\n      production:\n        url: postgresql://global:secret@host/global_db\n      staging:\n        url: postgresql://global:secret@host/staging_db\n"), 0o600))
	require.NoError(t, os.WriteFile(projectPath, []byte("project: app\nconnections:\n  production:\n    url: op://Private/Project/database_url\n"), 0o600))

	effective, err := Load(globalPath, projectPath)

	require.NoError(t, err)
	require.Equal(t, "op://Private/Project/database_url", effective.Connections["production"].URL)
	require.Equal(t, "postgresql://global:secret@host/staging_db", effective.Connections["staging"].URL)
}

func TestProjectConnectionRejectsDirectURL(t *testing.T) {
	projectPath := filepath.Join(t.TempDir(), ".dbsync.yml")
	require.NoError(t, os.WriteFile(projectPath, []byte("project: app\nconnections:\n  production:\n    url: postgresql://user:secret@host/app\n"), 0o600))

	_, err := Load(filepath.Join(t.TempDir(), "config.yml"), projectPath)

	require.ErrorContains(t, err, "only op:// references")
	require.NotContains(t, err.Error(), "secret")
}

func TestProjectRejectsInvalidCustomCommandNames(t *testing.T) {
	projectPath := filepath.Join(t.TempDir(), ".dbsync.yml")
	require.NoError(t, os.WriteFile(projectPath, []byte("project: app\ncommands:\n  Run Dev: npm run dev\n"), 0o600))

	_, err := Load(filepath.Join(t.TempDir(), "config.yml"), projectPath)

	require.ErrorContains(t, err, "invalid project command")
}

func TestProjectRejectsRemoteURL(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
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

func TestProjectRejectsUnknownCredentialFieldsAndDSNValues(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	tests := []string{
		"password: secret\n",
		"remote_url: postgres://user:secret@host/app\n",
		"snapshots_dir: mysql://user:secret@host/app\n",
	}
	for _, contents := range tests {
		projectPath := filepath.Join(t.TempDir(), ".dbsync.yml")
		require.NoError(t, os.WriteFile(projectPath, []byte(contents), 0o600))

		_, err := Load("", projectPath)

		require.Error(t, err)
		require.NotContains(t, err.Error(), "secret")
	}
}

func TestLoadMergesGlobalProjectAndProjectOverrides(t *testing.T) {
	dir := t.TempDir()
	globalPath := filepath.Join(dir, "config.yml")
	projectPath := filepath.Join(dir, ".dbsync.yml")
	require.NoError(t, os.WriteFile(globalPath, []byte(`
storage:
  snapshots_dir: /tmp/all
projects:
  app:
    directory: /workspace/app
    default_source: production
    connections:
      production:
        url: postgresql://user:secret@host/app
    local:
      resolver: auto
      url_var: GLOBAL_DATABASE_URL
`), 0o600))
	require.NoError(t, os.WriteFile(projectPath, []byte(`
project: app
local:
  url_var: PROJECT_DATABASE_URL
`), 0o600))

	effective, err := Load(globalPath, projectPath)

	require.NoError(t, err)
	require.Equal(t, "production", effective.DefaultSource)
	require.Contains(t, effective.Connections, "production")
	require.Equal(t, "auto", effective.Local.Resolver)
	require.Equal(t, "PROJECT_DATABASE_URL", effective.Local.URLVar)
}

func TestLoadSupportsLegacyDefaultSourceUntilConnectionIsMigrated(t *testing.T) {
	dir := t.TempDir()
	globalPath := filepath.Join(dir, "config.yml")
	projectPath := filepath.Join(dir, ".dbsync.yml")
	require.NoError(t, os.WriteFile(globalPath, []byte(`
connections:
  production:
    url: postgresql://user:secret@host/app
projects:
  app:
    directory: `+dir+`
    default_source: production
`), 0o600))
	require.NoError(t, os.WriteFile(projectPath, []byte("project: app\n"), 0o600))

	effective, err := Load(globalPath, projectPath)

	require.NoError(t, err)
	require.Contains(t, effective.Connections, "production")
	require.Contains(t, effective.Global.LegacyConnections, "production")
}

func TestLoadMatchesGlobalProjectByDirectoryWithoutProjectFile(t *testing.T) {
	dir := t.TempDir()
	globalPath := filepath.Join(t.TempDir(), "config.yml")
	projectPath := filepath.Join(dir, ".dbsync.yml")
	require.NoError(t, os.WriteFile(globalPath, []byte("projects:\n  registered:\n    directory: "+dir+"\n    default_source: production\n"), 0o600))

	effective, err := Load(globalPath, projectPath)

	require.NoError(t, err)
	require.Equal(t, "registered", effective.ProjectID)
	require.Equal(t, "production", effective.DefaultSource)
}

func TestLoadAcceptsGlobalLocalAutoShorthand(t *testing.T) {
	globalPath := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(globalPath, []byte("projects:\n  app:\n    local: auto\n"), 0o600))

	effective, err := Load(globalPath, "")

	require.NoError(t, err)
	require.Equal(t, "auto", effective.Global.Projects["app"].Local.Resolver)
}

func TestGlobalPathRespectsXDGConfigHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	path, err := GlobalPath()

	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, "dbs", "config.yml"), path)
}

func TestGlobalPathDefaultsToDotConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", home)

	path, err := GlobalPath()

	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, ".config", "dbs", "config.yml"), path)
}

func TestLoadAcceptsPostgresClientDirectories(t *testing.T) {
	globalPath := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(globalPath, []byte("clients:\n  postgres:\n    bin_dirs:\n      - /opt/postgresql/18/bin\n"), 0o600))

	effective, err := Load(globalPath, "")

	require.NoError(t, err)
	require.Equal(t, []string{"/opt/postgresql/18/bin"}, effective.Global.Clients.Postgres.BinDirs)
}

func TestLoadAcceptsPostgresDockerClientMode(t *testing.T) {
	globalPath := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(globalPath, []byte("clients:\n  postgres:\n    mode: docker\n    docker_image: postgres:{major}-alpine\n"), 0o600))

	effective, err := Load(globalPath, "")

	require.NoError(t, err)
	require.Equal(t, "docker", effective.Global.Clients.Postgres.Mode)
	require.Equal(t, "postgres:{major}-alpine", effective.Global.Clients.Postgres.DockerImage)
}
