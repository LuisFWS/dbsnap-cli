package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestSSHProfilesRoundTripAndProjectOverride(t *testing.T) {
	directory := t.TempDir()
	globalPath, projectPath := filepath.Join(directory, "config.yml"), filepath.Join(directory, ".dbsync.yml")
	profile := ConnectionProfile{URL: "postgres://user:secret@db.internal/app", SSH: &connection.SSHConfig{Host: "bastion", User: "deploy", Port: 2222, IdentityFile: "~/.ssh/key"}}
	require.NoError(t, WriteGlobal(globalPath, Global{Projects: map[string]Project{
		"app": {DefaultSource: "production", Connections: map[string]ConnectionProfile{"production": profile}},
	}}))
	require.NoError(t, WriteProject(projectPath, ProjectFile{Project: "app"}))
	effective, err := Load(globalPath, projectPath)
	require.NoError(t, err)
	require.Equal(t, profile, effective.Connections["production"])
	profile.URL = "op://Private/App/database_url"
	profile.SSH = &connection.SSHConfig{Host: "other-bastion", InternalHost: "app-db", Docker: true}
	require.NoError(t, WriteProject(projectPath, ProjectFile{Project: "app", Connections: map[string]ConnectionProfile{"production": profile}}))
	effective, err = Load(globalPath, projectPath)
	require.NoError(t, err)
	require.Equal(t, profile, effective.Connections["production"])
	profile.SSH = nil
	require.NoError(t, WriteProject(projectPath, ProjectFile{Project: "app", Connections: map[string]ConnectionProfile{"production": profile}}))
	effective, err = Load(globalPath, projectPath)
	require.NoError(t, err)
	require.Nil(t, effective.Connections["production"].SSH, "project override can explicitly use a direct connection")
}

func TestInvalidSSHFieldsAreRejectedWithoutValues(t *testing.T) {
	for _, fields := range []string{"host: ''", "host: bastion\n          port: 65536", "host: bastion\n          password: secret-ssh-password", "host: bastion\n          private_key: private-key-material"} {
		t.Run(fields, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yml")
			data := "projects:\n  app:\n    connections:\n      production:\n        url: postgres://user:secret-db-password@host/app\n        ssh:\n          " + fields + "\n"
			require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
			_, err := Load(path, "")
			require.Error(t, err)
			require.NotContains(t, err.Error(), "secret-")
			require.NotContains(t, err.Error(), "private-key-material")
		})
	}
}
