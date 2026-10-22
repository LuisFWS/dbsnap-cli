package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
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
	require.NotNil(t, command.PersistentFlags().Lookup("project"))
}

func TestPrioritizeNameMovesCurrentProjectToFront(t *testing.T) {
	require.Equal(t, []string{"mx2", "alpha", "zeta"}, prioritizeName([]string{"alpha", "mx2", "zeta"}, "mx2"))
}

func TestConnectionsExplicitProjectBypassesInteractiveMenu(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	out := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), out, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	global, path, err := runtime.loadGlobalConfig()
	require.NoError(t, err)
	current := global.Projects["mx2"]
	current.Connections = map[string]config.ConnectionProfile{"current-profile": {URL: "mysql://user:secret@current-db/mx2"}}
	global.Projects["mx2"] = current
	global.Projects["other"] = config.Project{Connections: map[string]config.ConnectionProfile{"requested-profile": {URL: "mysql://user:secret@other-db/other"}}}
	require.NoError(t, config.WriteGlobal(path, global))
	runtime.Choose = func(string, []ui.Choice) (string, error) {
		t.Fatal("an explicit project must use the requested project's direct listing")
		return "", nil
	}
	command := newRootCommand("test", runtime)
	command.SetArgs([]string{"connections", "--project", "other"})
	require.NoError(t, command.Execute())
	require.Contains(t, out.String(), "requested-profile")
	require.NotContains(t, out.String(), "current-profile")
	command = newRootCommand("test", runtime)
	command.SetArgs([]string{"connections", "--project", "missing"})
	require.ErrorContains(t, command.Execute(), "project \"missing\" was not found")
}

func TestConnectionAddScopesToCurrentProjectAndSetsFirstAsDefault(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o600))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader("postgresql://user:secret@database.example.com:5432/app\n"), output, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	require.NoError(t, runtime.runInit())

	require.NoError(t, runtime.runConnectionAddScoped("production", "", connectionScopeGlobalProject))

	path, err := config.GlobalPath()
	require.NoError(t, err)
	effective, err := config.Load(path, filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	require.Empty(t, effective.Global.LegacyConnections)
	require.Contains(t, effective.Global.Projects[effective.ProjectID].Connections, "production")
	require.Equal(t, "production", effective.DefaultSource)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	output.Reset()
	require.NoError(t, runtime.runConnections(""))
	require.Contains(t, output.String(), "PROJECT")
	require.Contains(t, output.String(), effective.ProjectID)
	require.Contains(t, output.String(), "production")
	require.Contains(t, output.String(), "yes")
	require.NotContains(t, output.String(), "secret")
	require.NotContains(t, output.String(), "database.example.com")
}

func TestProjectFileConnectionOverridesGlobalAndRemovalRevealsGlobal(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader("postgresql://global:secret@host/global_db\nop://Private/Project/database_url\n"), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runConnectionAddScoped("production", "", connectionScopeGlobalProject))
	require.NoError(t, runtime.runConnectionAddScoped("production", "", connectionScopeProject))
	effective, err := config.Load("", filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	require.Equal(t, "op://Private/Project/database_url", effective.Connections["production"].URL)

	require.NoError(t, runtime.runConnectionRemoveScoped("production", "", connectionScopeProject, true))
	effective, err = config.Load("", filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	require.Equal(t, "postgresql://global:secret@host/global_db", effective.Connections["production"].URL)
}

func TestProjectFileConnectionCanBecomeDefaultSource(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader("op://Private/Staging/database_url\n"), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	require.NoError(t, runtime.runConnectionAddScoped("staging", "", connectionScopeProject))

	effective, err := config.Load("", filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	require.Equal(t, "staging", effective.DefaultSource)

	require.NoError(t, runtime.runConnectionRemoveScoped("staging", "", connectionScopeProject, true))
	effective, err = config.Load("", filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	require.Empty(t, effective.DefaultSource)
}

func TestConnectionAddSupportsProjectWithoutDirectory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := NewRuntime(strings.NewReader("postgresql://user:secret@host/app\n"), &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, runtime.runConnectionAddScoped("production", "logical-project", connectionScopeGlobalProject))

	path, err := config.GlobalPath()
	require.NoError(t, err)
	effective, err := config.Load(path, "")
	require.NoError(t, err)
	projectEntry := effective.Global.Projects["logical-project"]
	require.Empty(t, projectEntry.Directory)
	require.Equal(t, "production", projectEntry.DefaultSource)
	require.Contains(t, projectEntry.Connections, "production")
}

func TestConnectionListShowsSameProfileNameUnderDifferentProjects(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Projects: map[string]config.Project{
		"app-one": {DefaultSource: "production", Connections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://user:secret@one.example.com/app_one"},
		}},
		"app-two": {DefaultSource: "production", Connections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://user:secret@two.example.com/app_two"},
		}},
	}}))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})

	require.NoError(t, runtime.runConnections(""))

	require.Contains(t, output.String(), "app-one")
	require.Contains(t, output.String(), "app-two")
	require.Contains(t, output.String(), "app_one")
	require.Contains(t, output.String(), "app_two")
}

func TestConnectionListDoesNotResolveOnePasswordReference(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Projects: map[string]config.Project{
		"app": {DefaultSource: "production", Connections: map[string]config.ConnectionProfile{
			"production": {URL: "op://Private/Production/database_url"},
		}},
	}}))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})

	require.NoError(t, runtime.runConnections(""))

	require.Contains(t, output.String(), "app")
	require.Contains(t, output.String(), "production")
	require.Contains(t, output.String(), "1Password")
	require.NotContains(t, output.String(), "Private/Production")
}

func TestProjectConnectionScopeWarnsAboutVersionControl(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader("op://Private/Staging/database_url\n"), output, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runConnectionAddScoped("staging", "", connectionScopeProject))

	require.Contains(t, output.String(), ".dbsync.yml may be version-controlled")
	require.Contains(t, output.String(), "only op:// references")
}

func TestProjectConnectionScopeRejectsDirectURL(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader("postgresql://user:secret@host/app\n"), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	err := runtime.runConnectionAddScoped("staging", "", connectionScopeProject)

	require.ErrorContains(t, err, "only op:// references")
	require.NotContains(t, err.Error(), "secret")
}

func TestConnectionListContinuesPastInvalidRegisteredProject(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	invalidDirectory := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(invalidDirectory, ".dbsync.yml"), []byte("unsupported: true\n"), 0o600))
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Projects: map[string]config.Project{
		"broken": {Directory: invalidDirectory},
		"valid": {Connections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://user:secret@host/app"},
		}},
	}}))
	output := &bytes.Buffer{}
	errorsOutput := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, errorsOutput)

	require.NoError(t, runtime.runConnections(""))
	require.Contains(t, output.String(), "production")
	require.Contains(t, errorsOutput.String(), "Project broken: unavailable")
	require.Error(t, runtime.runConnections("broken"))
}

func TestConnectionListDoesNotDuplicateLegacyDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{
		LegacyConnections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://user:secret@host/app"},
		},
		Projects: map[string]config.Project{"app": {DefaultSource: "production"}},
	}))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})

	require.NoError(t, runtime.runConnections(""))
	require.Equal(t, 1, strings.Count(output.String(), "production"))
	require.Contains(t, output.String(), "legacy global")

	output.Reset()
	require.NoError(t, runtime.runConnections("app"))
	require.Contains(t, output.String(), "production")
	require.Contains(t, output.String(), "legacy global")
	require.Contains(t, output.String(), "yes")
}

func TestConfigSetGlobalSnapshotsDirectory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, runtime.runConfigSet("snapshots-dir", "/tmp/dbs-snapshots", ""))

	path, err := config.GlobalPath()
	require.NoError(t, err)
	effective, err := config.Load(path, "")
	require.NoError(t, err)
	require.Equal(t, "/tmp/dbs-snapshots", effective.Global.Storage.SnapshotsDir)
}

func TestConfigSetPostgresClientDirectories(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	value := "/postgres/18/bin" + string(os.PathListSeparator) + "/postgres/17/bin"

	require.NoError(t, runtime.runConfigSet("postgres-bin-dirs", value, ""))

	path, err := config.GlobalPath()
	require.NoError(t, err)
	effective, err := config.Load(path, "")
	require.NoError(t, err)
	require.Equal(t, []string{"/postgres/18/bin", "/postgres/17/bin"}, effective.Global.Clients.Postgres.BinDirs)
}

func TestConfigSetPostgresToolsModeAndDockerImage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, runtime.runConfigSet("postgres-tools-mode", "docker", ""))
	require.NoError(t, runtime.runConfigSet("postgres-docker-image", "postgres:{major}-alpine", ""))

	path, err := config.GlobalPath()
	require.NoError(t, err)
	effective, err := config.Load(path, "")
	require.NoError(t, err)
	require.Equal(t, "docker", effective.Global.Clients.Postgres.Mode)
	require.Equal(t, "postgres:{major}-alpine", effective.Global.Clients.Postgres.DockerImage)
}

func TestConfigSetProjectSnapshotsDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o600))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runConfigSet("project-snapshots-dir", "/tmp/project-snapshots", ""))

	projectPath := filepath.Join(root, ".dbsync.yml")
	contents, err := os.ReadFile(projectPath)
	require.NoError(t, err)
	require.Contains(t, string(contents), "snapshots_dir: /tmp/project-snapshots")
	require.NotContains(t, string(contents), "local: null")
}

func TestConfigSetProjectLocalURLVariable(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o600))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runConfigSet("local-url-var", "POSTGRES_URL", ""))

	effective, err := config.Load("", filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	require.NotNil(t, effective.Project.Local)
	require.Equal(t, "POSTGRES_URL", effective.Project.Local.URLVar)
}

func TestConfigSetProjectDefaultSourceMigratesLegacyConnection(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o600))
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{
		LegacyConnections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://user:secret@host/app"},
		},
		Projects: map[string]config.Project{
			"crm-basic": {Directory: root},
		},
	}))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runConfigSet("default-source", "production", ""))

	effective, err := config.Load(path, filepath.Join(root, ".dbsync.yml"))
	require.NoError(t, err)
	require.Equal(t, "production", effective.DefaultSource)
	require.Contains(t, effective.Global.Projects["crm-basic"].Connections, "production")
	require.NotContains(t, effective.Global.LegacyConnections, "production")
}

func TestConfigSetDefaultSourceSupportsProjectWithoutDirectory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Projects: map[string]config.Project{
		"logical-project": {Connections: map[string]config.ConnectionProfile{
			"staging": {URL: "postgresql://user:secret@host/app"},
		}},
	}}))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, runtime.runConfigSet("default-source", "staging", "logical-project"))

	effective, err := config.Load(path, "")
	require.NoError(t, err)
	require.Equal(t, "staging", effective.Global.Projects["logical-project"].DefaultSource)
}

func TestConfigSetDefaultSourceDoesNotDeleteUnrelatedLegacyProfile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{
		LegacyConnections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://legacy:secret@legacy-host/legacy"},
		},
		Projects: map[string]config.Project{
			"app": {Connections: map[string]config.ConnectionProfile{
				"production": {URL: "postgresql://app:secret@app-host/app"},
			}},
		},
	}))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, runtime.runConfigSet("default-source", "production", "app"))

	effective, err := config.Load(path, "")
	require.NoError(t, err)
	require.Contains(t, effective.Global.LegacyConnections, "production")
}

func TestConnectionRemoveWithYesDeletesOnlyProjectProfileAndClearsDefault(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte("{}\n"), 0o600))
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Projects: map[string]config.Project{
		"crm-basic": {
			Directory: root, DefaultSource: "production",
			Connections: map[string]config.ConnectionProfile{
				"production": {URL: "postgresql://user:secret@host/app"},
			},
		},
	}}))
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }

	require.NoError(t, runtime.runConnectionRemoveScoped("production", "", connectionScopeGlobalProject, true))

	effective, err := config.Load(path, "")
	require.NoError(t, err)
	projectEntry := effective.Global.Projects["crm-basic"]
	require.NotContains(t, projectEntry.Connections, "production")
	require.Empty(t, projectEntry.DefaultSource)
}

func TestSnapshotCommandAllowsProjectDefaultProfile(t *testing.T) {
	command := newSnapshotCommand(NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}))

	require.NoError(t, command.Args(command, []string{}))
	require.NotNil(t, command.Flags().Lookup("project"))
}
