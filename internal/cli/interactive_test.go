package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/LuisFWS/dbs/internal/ui"
	"github.com/stretchr/testify/require"
)

func TestInteractiveConnectionActionPrintsEquivalentDirectCommand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{Projects: map[string]config.Project{
		"app": {DefaultSource: "production", Connections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://user:secret@host/app"},
		}},
	}}))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.Choose = chooseByTitle(map[string]string{
		"Connections":                   "test",
		"Select the connection project": "project:app",
		"Select a connection":           "profile:production",
	})

	require.NoError(t, runtime.runInteractiveAction(context.Background(), "connections"))

	require.Contains(t, output.String(), "Direct command: dbs connections test production --project app")
	require.Contains(t, output.String(), "app/production: valid postgres profile")
	require.NotContains(t, output.String(), "secret")
}

func TestInteractiveConfigMigratesLegacyConnectionAndPrintsCommand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.GlobalPath()
	require.NoError(t, err)
	require.NoError(t, config.WriteGlobal(path, config.Global{
		LegacyConnections: map[string]config.ConnectionProfile{
			"production": {URL: "postgresql://user:secret@host/app"},
		},
		Projects: map[string]config.Project{"app": {}},
	}))
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
	runtime.Choose = chooseByTitle(map[string]string{
		"Configuration":                 "default-source",
		"Select the project":            "project:app",
		"Select the default connection": "profile:production",
	})

	require.NoError(t, runtime.runInteractiveAction(context.Background(), "config"))

	require.Contains(t, output.String(), "Direct command: dbs config set default-source production --project app")
	effective, err := config.Load(path, "")
	require.NoError(t, err)
	require.Contains(t, effective.Global.Projects["app"].Connections, "production")
	require.NotContains(t, effective.Global.LegacyConnections, "production")
}

func TestAnnounceDirectCommandQuotesArgumentsForCopying(t *testing.T) {
	output := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})

	runtime.announceDirectCommand("dbs", "config", "set", "snapshots-dir", "/tmp/My Backups")

	require.Equal(t, "\nDirect command: dbs config set snapshots-dir '/tmp/My Backups'\n\n", output.String())
}

func chooseByTitle(selections map[string]string) func(string, []ui.Choice) (string, error) {
	return func(title string, choices []ui.Choice) (string, error) {
		selected := selections[title]
		for _, choice := range choices {
			if choice.Value == selected {
				return selected, nil
			}
		}
		return "", filepath.ErrBadPattern
	}
}
