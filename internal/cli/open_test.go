package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/stretchr/testify/require"
)

func TestOpenConfigEditorsAndOverride(t *testing.T) {
	for _, editor := range []string{"vscode", "cursor", "zed"} {
		for _, prefix := range [][]string{{"open", "config"}, {"config", "open"}} {
			t.Run(editor+strings.Join(prefix, "/"), func(t *testing.T) {
				root, _ := configuredLaravelProject(t)
				runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
				runtime.Getwd = func() (string, error) { return root, nil }
				require.NoError(t, runtime.runConfigSet("config-app", "cursor", ""))
				path, err := config.GlobalPath()
				require.NoError(t, err)
				wantExecutable := editor
				if editor == "vscode" {
					wantExecutable = "code"
				}
				ran := false
				runtime.RunEditor = func(command *exec.Cmd) error {
					ran = true
					require.Equal(t, []string{wantExecutable, "--wait", path}, command.Args)
					return nil
				}
				command := newRootCommand("test", runtime)
				command.SetArgs(append(prefix, "--app", editor))
				require.NoError(t, command.Execute())
				require.True(t, ran)
				loaded, err := config.Load("", "")
				require.NoError(t, err)
				require.Equal(t, "cursor", loaded.Global.Apps.Config)
				runtime.RunEditor = func(command *exec.Cmd) error {
					require.Equal(t, "cursor", command.Args[0])
					require.Equal(t, filepath.Join(root, ".dbsync.yml"), command.Args[2])
					return nil
				}
				require.NoError(t, runtime.editProjectConfig())
			})
		}
	}
}

func TestOpenDatabaseSelectionAndEncoding(t *testing.T) {
	for _, profile := range []string{"", "staging"} {
		t.Run("connection="+profile, func(t *testing.T) {
			root, _ := configuredLaravelProject(t)
			output := &bytes.Buffer{}
			runtime := NewRuntime(strings.NewReader(""), output, &bytes.Buffer{})
			runtime.Getwd = func() (string, error) { return root, nil }
			global, path, err := runtime.loadGlobalConfig()
			require.NoError(t, err)
			entry := global.Projects["mx2"]
			entry.DefaultSource = "staging"
			entry.Connections = map[string]config.ConnectionProfile{"staging": {URL: "postgresql://user:secret%26%2B%3D%27@[::1]:5433/db%20name?sslmode=require"}}
			global.Projects["mx2"] = entry
			require.NoError(t, config.WriteGlobal(path, global))
			ran := false
			runtime.RunOpen = func(command *exec.Cmd) error {
				if command.Args[0] == "pgrep" {
					return nil
				}
				ran = true
				require.Equal(t, "open", command.Args[0])
				parsed, err := url.Parse(command.Args[1])
				require.NoError(t, err)
				require.Equal(t, "dbx", parsed.Scheme)
				require.Equal(t, "connection", parsed.Host)
				require.Equal(t, "/new", parsed.Path)
				params := parsed.Query()
				require.Equal(t, "true", params.Get("one_time"))
				source := profile
				if source == "" {
					source = "local"
				}
				require.Equal(t, "mx2 · "+source+" · "+params.Get("database"), params.Get("name"))
				if profile == "" {
					require.Equal(t, "mx2", params.Get("database"))
					require.Empty(t, params.Get("password"))
					require.NotContains(t, strings.Join(command.Args, " "), "local-password")
				} else {
					require.Equal(t, "db name", params.Get("database"))
					require.Empty(t, params.Get("password"))
					require.NotContains(t, strings.Join(command.Args, " "), "secret")
					require.Equal(t, "::1", params.Get("host"))
					require.Equal(t, "sslmode=require", params.Get("url_params"))
				}
				return nil
			}
			command := newRootCommand("test", runtime)
			args := []string{"open", "database", "--app", "dbx"}
			if profile != "" {
				args = append(args, "--connection", profile)
			}
			command.SetArgs(args)
			require.NoError(t, command.Execute())
			require.True(t, ran)
			require.Contains(t, output.String(), "password directly in DBX")
			require.NotContains(t, output.String(), "local-password")
			require.NotContains(t, output.String(), "secret&+='")
		})
	}
}

func TestOpenRejectsInvalidAppsAndRedactsLaunchErrors(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	runtime.RunEditor = func(*exec.Cmd) error { t.Fatal("must not open editor"); return nil }
	runtime.RunOpen = func(*exec.Cmd) error { t.Fatal("must not launch"); return nil }
	require.Error(t, runtime.openConfig("unsupported"))
	require.Error(t, runtime.openDatabase(context.Background(), "unsupported", "", ""))
	require.Error(t, runtime.openDatabase(context.Background(), "dbx", "missing", ""))
	require.Error(t, runtime.runConfigSet("config-app", "unsupported", ""))
	require.Error(t, runtime.runConfigSet("database-app", "unsupported", ""))
	runtime.RunOpen = func(command *exec.Cmd) error {
		if command.Args[0] == "pgrep" {
			return nil
		}
		return errors.New(command.Args[1])
	}
	err := runtime.openDatabase(context.Background(), "", "", "")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "local-password")
	require.NotContains(t, err.Error(), "dbx://connection/new")
}

func TestOpenDatabaseColdAndWarmLaunch(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(fmt.Sprint(running), func(t *testing.T) {
			root, _ := configuredLaravelProject(t)
			runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
			runtime.Getwd = func() (string, error) { return root, nil }
			calls := 0
			runtime.RunOpen = func(command *exec.Cmd) error {
				calls++
				if calls == 1 {
					require.Equal(t, []string{"pgrep", "-x", "dbx"}, command.Args)
					if !running {
						return exec.Command("/bin/sh", "-c", "exit 1").Run()
					}
					return nil
				}
				require.Equal(t, "open", command.Args[0])
				if running {
					require.Len(t, command.Args, 2)
				} else {
					require.Equal(t, []string{"-a", "DBX", "--args"}, command.Args[1:4])
				}
				link, err := url.Parse(command.Args[len(command.Args)-1])
				require.NoError(t, err)
				require.Equal(t, "MX2 teste", link.Query().Get("name"))
				require.Equal(t, "mx2", link.Query().Get("database"))
				require.Empty(t, link.Query().Get("password"))
				require.NotContains(t, strings.Join(command.Args, " "), "local-password")
				return nil
			}
			command := newRootCommand("test", runtime)
			command.SetArgs([]string{"open", "database", "--name", "MX2 teste"})
			require.NoError(t, command.Execute())
			require.Equal(t, 2, calls)
		})
	}
}

func TestOpenConfigCanRepairInvalidGlobalYAML(t *testing.T) {
	for _, prefix := range [][]string{{"open", "config"}, {"config", "open"}} {
		for _, app := range []string{"", "zed"} {
			t.Run(strings.Join(prefix, "/")+"/"+app, func(t *testing.T) {
				t.Setenv("XDG_CONFIG_HOME", t.TempDir())
				path, err := config.GlobalPath()
				require.NoError(t, err)
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
				invalid := []byte("apps: [invalid yaml\n")
				require.NoError(t, os.WriteFile(path, invalid, 0o600))
				out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
				runtime := NewRuntime(strings.NewReader(""), out, errOut)
				opened := false
				runtime.RunEditor = func(command *exec.Cmd) error {
					opened = true
					want := "code"
					if app != "" {
						want = app
					}
					require.Equal(t, []string{want, "--wait", path}, command.Args)
					return nil
				}
				args := append([]string{}, prefix...)
				if app != "" {
					args = append(args, "--app", app)
				}
				command := newRootCommand("test", runtime)
				command.SetArgs(args)
				require.NoError(t, command.Execute())
				require.True(t, opened)
				current, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Equal(t, invalid, current)
				require.Equal(t, app == "", strings.Contains(errOut.String(), "using VS Code"))
			})
		}
	}
}

func TestOpenDatabaseDoesNotForwardSecretsInURLQueryOptions(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(fmt.Sprint(running), func(t *testing.T) {
			root, _ := configuredLaravelProject(t)
			out := &bytes.Buffer{}
			runtime := NewRuntime(strings.NewReader(""), out, &bytes.Buffer{})
			runtime.Getwd = func() (string, error) { return root, nil }
			global, path, err := runtime.loadGlobalConfig()
			require.NoError(t, err)
			entry := global.Projects["mx2"]
			entry.Connections = map[string]config.ConnectionProfile{"production": {URL: "postgres://user:credential-canary@db.internal:5432/app?password=query-canary&token=token-canary&options=option-canary&sslmode=require"}}
			global.Projects["mx2"] = entry
			require.NoError(t, config.WriteGlobal(path, global))
			launched := false
			runtime.RunOpen = func(command *exec.Cmd) error {
				if command.Args[0] == "pgrep" {
					if running {
						return nil
					}
					return exec.Command("/bin/sh", "-c", "exit 1").Run()
				}
				launched = true
				arguments := strings.Join(command.Args, " ")
				require.NotContains(t, arguments, "canary")
				link, err := url.Parse(command.Args[len(command.Args)-1])
				require.NoError(t, err)
				require.False(t, link.Query().Has("password"))
				require.Equal(t, "sslmode=require", link.Query().Get("url_params"))
				return nil
			}
			require.NoError(t, runtime.openDatabase(context.Background(), "", "production", ""))
			require.True(t, launched)
			require.Contains(t, out.String(), "options must be configured directly in DBX")
			require.NotContains(t, out.String(), "canary")
		})
	}
}

func TestOpenDatabaseRejectsUnsafeTLSOptionsWithoutLaunching(t *testing.T) {
	for _, query := range []string{"sslmode=tls-secret-canary", "sslmode=require&sslmode=disable", "sslmode=%invalid"} {
		t.Run(query, func(t *testing.T) {
			root, _ := configuredLaravelProject(t)
			runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
			runtime.Getwd = func() (string, error) { return root, nil }
			global, path, err := runtime.loadGlobalConfig()
			require.NoError(t, err)
			entry := global.Projects["mx2"]
			entry.Connections = map[string]config.ConnectionProfile{"production": {URL: "postgres://user:secret@db.internal/app?" + query}}
			global.Projects["mx2"] = entry
			require.NoError(t, config.WriteGlobal(path, global))
			runtime.RunOpen = func(*exec.Cmd) error { t.Fatal("invalid TLS options must not launch DBX"); return nil }
			err = runtime.openDatabase(context.Background(), "", "production", "")
			require.Error(t, err)
			require.NotContains(t, err.Error(), "canary")
		})
	}
}
