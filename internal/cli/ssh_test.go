package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/stretchr/testify/require"
)

func TestConnectionSSHFlagsAndEditingPreserveTransport(t *testing.T) {
	root, _ := configuredLaravelProject(t)
	runtime := NewRuntime(strings.NewReader("mysql://dbuser:secret@db.internal:3307/app\nmysql://dbuser:new-secret@db.internal:3307/app\n\n"), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	run := func(args ...string) {
		cmd := newRootCommand("test", runtime)
		cmd.SetArgs(args)
		require.NoError(t, cmd.Execute())
	}
	run("connections", "add", "production", "--ssh-host", "bastion", "--ssh-user", "deploy", "--ssh-port", "2222", "--ssh-key", "~/.ssh/key", "--ssh-internal-host", "app-db", "--ssh-docker")
	loadProfile := func() config.ConnectionProfile {
		effective, err := config.Load("", filepath.Join(root, ".dbsync.yml"))
		require.NoError(t, err)
		return effective.Connections["production"]
	}
	want := &connection.SSHConfig{Host: "bastion", Port: 2222, User: "deploy", IdentityFile: "~/.ssh/key", InternalHost: "app-db", Docker: true}
	require.Equal(t, want, loadProfile().SSH)
	run("connections", "edit", "production")
	require.Equal(t, want, loadProfile().SSH)
	require.Contains(t, loadProfile().URL, "new-secret")
	run("connections", "edit", "production", "--no-ssh")
	require.Nil(t, loadProfile().SSH)
	require.Contains(t, loadProfile().URL, "new-secret", "SSH-only edits must preserve the database URL")
}

type notifyingReader struct {
	io.Reader
	started chan struct{}
	once    sync.Once
}

func (reader *notifyingReader) Read(value []byte) (int, error) {
	reader.once.Do(func() { close(reader.started) })
	return reader.Reader.Read(value)
}

func TestSSHPromptCanBeInterruptedWhileWaitingForInput(t *testing.T) {
	input, writer := io.Pipe()
	defer input.Close()
	defer writer.Close()
	reader := &notifyingReader{Reader: input, started: make(chan struct{})}
	runtime := NewRuntime(reader, io.Discard, io.Discard)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() { _, err := runtime.promptContext(ctx, "Confirm"); finished <- err }()
	select {
	case <-reader.started:
	case <-time.After(time.Second):
		t.Fatal("confirmation prompt was not reached")
	}
	cancel()
	select {
	case err := <-finished:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("cancelled SSH command is still waiting for terminal input")
	}
}

func TestInvalidSSHFlagsFailBeforeReadingCredentials(t *testing.T) {
	for _, flags := range [][]string{
		{"--ssh-user", "deploy"}, {"--ssh-docker"}, {"--ssh-host", ""}, {"--ssh-host", "host", "--ssh-port", "0"},
		{"--ssh-host", "host", "--ssh-port", "65536"}, {"--ssh-host", "host", "--no-ssh"},
	} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			root, _ := configuredLaravelProject(t)
			configurePullSource(t, root)
			out := &bytes.Buffer{}
			runtime := NewRuntime(strings.NewReader(""), out, &bytes.Buffer{})
			runtime.Getwd = func() (string, error) { return root, nil }
			cmd := newRootCommand("test", runtime)
			cmd.SetArgs(append([]string{"connections", "edit", "production"}, flags...))
			require.Error(t, cmd.Execute())
			require.NotContains(t, out.String(), "New connection URL")
		})
	}
}

type sshTestClient struct {
	ping    func(connection.Connection) error
	dump    func(connection.Connection) error
	restore func(connection.Connection) error
}

func (client sshTestClient) Ping(_ context.Context, value connection.Connection) error {
	if client.ping != nil {
		return client.ping(value)
	}
	return nil
}

func (client sshTestClient) Dump(_ context.Context, value connection.Connection, path string) error {
	if client.dump != nil {
		if err := client.dump(value); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte("test snapshot"), 0o600)
}

func (client sshTestClient) Restore(_ context.Context, value connection.Connection, _ string, _ database.RestoreOptions) error {
	if client.restore != nil {
		return client.restore(value)
	}
	return nil
}

func sshRuntime(t *testing.T, input string) (*Runtime, *bytes.Buffer, string) {
	t.Helper()
	root, storeRoot := configuredLaravelProject(t)
	out := &bytes.Buffer{}
	runtime := NewRuntime(strings.NewReader(input), out, &bytes.Buffer{})
	runtime.Getwd = func() (string, error) { return root, nil }
	global, path, err := runtime.loadGlobalConfig()
	require.NoError(t, err)
	entry := global.Projects["mx2"]
	entry.DefaultSource = "production"
	entry.Connections = map[string]config.ConnectionProfile{"production": {
		URL: "mysql://dbuser:database-secret@db.internal:3307/app",
		SSH: &connection.SSHConfig{Host: "bastion", User: "deploy"},
	}}
	global.Projects["mx2"] = entry
	require.NoError(t, config.WriteGlobal(path, global))
	return runtime, out, storeRoot
}

func TestTunnelLifecycleForSnapshotPullAndRemoteRestore(t *testing.T) {
	for _, operation := range []string{"snapshot", "snapshot-fails", "pull", "restore", "restore-wrong-name"} {
		t.Run(operation, func(t *testing.T) {
			input := "y\napp\n"
			if operation == "restore-wrong-name" {
				input = "y\nwrong\n"
			}
			runtime, out, storeRoot := sshRuntime(t, input)
			opened, closed, remoteRestored := false, false, false
			runtime.OpenTunnel = func(_ context.Context, value connection.Connection) (connection.Connection, func(), error) {
				require.Equal(t, "db.internal", value.Host)
				require.Equal(t, "3307", value.Port)
				require.Equal(t, "bastion", value.SSH.Host)
				opened = true
				value.Host, value.Port = "127.0.0.1", "15432"
				return value, func() { closed = true }, nil
			}
			client := sshTestClient{
				dump: func(value connection.Connection) error {
					require.False(t, closed)
					if value.SSH != nil {
						require.True(t, opened)
						require.Equal(t, "15432", value.Port)
						require.Equal(t, "dbuser", value.Username)
					} else {
						require.Equal(t, "3306", value.Port)
					}
					if operation == "snapshot-fails" {
						return errors.New("dump failed")
					}
					return nil
				},
				restore: func(value connection.Connection) error {
					require.False(t, closed)
					if value.SSH != nil {
						remoteRestored = true
						require.Equal(t, "15432", value.Port)
					} else {
						require.Equal(t, "3306", value.Port)
					}
					return nil
				},
			}
			runtime.Clients = func(connection.Driver) (database.Client, error) { return client, nil }
			var err error
			switch operation {
			case "snapshot", "snapshot-fails":
				err = runtime.runSnapshot(context.Background(), "production", "")
			case "pull":
				err = runtime.runPull(context.Background(), "production", true, false, false, nil)
			default:
				file := filepath.Join(t.TempDir(), "snapshot.sql")
				require.NoError(t, os.WriteFile(file, []byte("test snapshot"), 0o600))
				record, saveErr := (snapshot.Store{Root: storeRoot}).Save(file, snapshot.Metadata{Driver: connection.DriverMySQL, Database: "app"})
				require.NoError(t, saveErr)
				err = runtime.runRestore(context.Background(), record.Path, "production", "", true, false)
			}
			if operation == "snapshot-fails" || operation == "restore-wrong-name" {
				require.Error(t, err)
				require.False(t, remoteRestored)
			} else {
				require.NoError(t, err)
			}
			if operation == "restore" {
				require.True(t, remoteRestored)
			}
			require.True(t, opened)
			require.True(t, closed)
			require.NotContains(t, out.String(), "database-secret")
		})
	}
}

func TestSSHTunnelFailurePreventsDatabaseOperations(t *testing.T) {
	runtime, _, _ := sshRuntime(t, "")
	runtime.OpenTunnel = func(context.Context, connection.Connection) (connection.Connection, func(), error) {
		return connection.Connection{}, nil, errors.New("SSH unavailable")
	}
	runtime.Clients = func(connection.Driver) (database.Client, error) {
		return sshTestClient{
			ping: func(value connection.Connection) error {
				require.Nil(t, value.SSH, "only the local database may be checked before SSH")
				return nil
			},
			dump: func(connection.Connection) error {
				t.Fatal("must not dump database after SSH failure")
				return nil
			},
			restore: func(connection.Connection) error {
				t.Fatal("must not restore database after SSH failure")
				return nil
			},
		}, nil
	}
	require.ErrorContains(t, runtime.runSnapshot(context.Background(), "production", ""), "SSH unavailable")
	require.ErrorContains(t, runtime.runPull(context.Background(), "production", true, false, false, nil), "SSH unavailable")
}

func TestSSHListingAndValidationDoNotConnect(t *testing.T) {
	runtime, out, _ := sshRuntime(t, "")
	runtime.OpenTunnel = func(context.Context, connection.Connection) (connection.Connection, func(), error) {
		t.Fatal("validation must not open SSH")
		return connection.Connection{}, nil, nil
	}
	require.NoError(t, runtime.runConnections("mx2"))
	require.Contains(t, out.String(), "TRANSPORT")
	require.Contains(t, out.String(), "ssh")
	require.NoError(t, runtime.runConnectionTest("production", "mx2"))
	require.Contains(t, out.String(), "SSH connectivity was not attempted")
	require.NotContains(t, out.String(), "database-secret")
	require.NotContains(t, out.String(), "bastion")
}

func TestPostgresPreflightAndDumpUseTunnel(t *testing.T) {
	runtime, _, storeRoot := sshRuntime(t, "")
	global, path, err := runtime.loadGlobalConfig()
	require.NoError(t, err)
	entry := global.Projects["mx2"]
	profile := entry.Connections["production"]
	profile.URL = "postgres://dbuser:database-secret@db.internal:5432/app"
	entry.Connections["production"] = profile
	global.Projects["mx2"] = entry
	directory := writeCLIFakePostgresToolchain(t, "99.4", "990003")
	global.Clients.Postgres = config.DatabaseClients{Mode: "host", BinDirs: []string{directory}}
	require.NoError(t, config.WriteGlobal(path, global))
	log := filepath.Join(t.TempDir(), "clients.log")
	t.Setenv("DBS_TEST_CLIENT_LOG", log)
	psql := `#!/bin/sh
if [ "$1" = "--version" ]; then echo 'psql (PostgreSQL) 99.4'; exit; fi
printf '%s\n' "$@" "PGHOSTADDR=$PGHOSTADDR" >> "$DBS_TEST_CLIENT_LOG"
echo 990003
`
	dump := `#!/bin/sh
if [ "$1" = "--version" ]; then echo 'pg_dump (PostgreSQL) 99.4'; exit; fi
printf '%s\n' "$@" "PGHOSTADDR=$PGHOSTADDR" >> "$DBS_TEST_CLIENT_LOG"
for argument do
  case "$argument" in --file=*) printf snapshot > "${argument#--file=}" ;; esac
done
`
	require.NoError(t, os.WriteFile(filepath.Join(directory, "psql"), []byte(psql), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(directory, "pg_dump"), []byte(dump), 0o700))
	closed := false
	runtime.OpenTunnel = func(_ context.Context, value connection.Connection) (connection.Connection, func(), error) {
		require.NoFileExists(t, log, "SSH must open before the PostgreSQL version probe")
		value.OriginalHost = value.Host
		value.Host, value.Port = "127.0.0.1", "15432"
		return value, func() { closed = true }, nil
	}
	require.NoError(t, runtime.runSnapshot(context.Background(), "production", ""))
	require.True(t, closed)
	data, err := os.ReadFile(log)
	require.NoError(t, err)
	require.Equal(t, 2, strings.Count(string(data), "--host=db.internal"))
	require.Equal(t, 2, strings.Count(string(data), "PGHOSTADDR=127.0.0.1"))
	require.Equal(t, 2, strings.Count(string(data), "--port=15432"))
	require.NotContains(t, string(data), "database-secret")
	records, err := (snapshot.Store{Root: storeRoot}).List()
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, "db…al", records[0].Metadata.Host)
}

func TestInteractiveSSHConfiguration(t *testing.T) {
	runtime := NewRuntime(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	runtime.Choose = func(title string, _ []ui.Choice) (string, error) {
		require.Equal(t, "Connection transport", title)
		return "ssh", nil
	}
	answers := []string{"bastion", "deploy", "2222", "~/.ssh/key", "127.0.0.1"}
	runtime.PromptValue = func(string) (string, error) {
		value := answers[0]
		answers = answers[1:]
		return value, nil
	}
	options, err := runtime.promptConnectionSSH(false)
	require.NoError(t, err)
	require.Equal(t, connection.SSHConfig{Host: "bastion", User: "deploy", Port: 2222, IdentityFile: "~/.ssh/key", InternalHost: "127.0.0.1"}, options.SSH)
	require.Contains(t, options.arguments(false), "--ssh-host")
	require.NotContains(t, options.arguments(false), "--ssh-docker")

	runtime.Choose = func(string, []ui.Choice) (string, error) { return "ssh-docker", nil }
	answers = []string{"bastion", "", "", "", ""}
	options, err = runtime.promptConnectionSSH(false)
	require.NoError(t, err)
	require.Equal(t, []string{"--ssh-host", "bastion", "--ssh-docker"}, options.arguments(false))
}

func TestOpenDatabaseKeepsSSHTunnelUntilTerminalInput(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			runtime, _, _ := sshRuntime(t, "\n")
			opened, closed := false, false
			runtime.OpenTunnel = func(_ context.Context, value connection.Connection) (connection.Connection, func(), error) {
				opened = true
				value.Host, value.Port = "127.0.0.1", "15432"
				return value, func() { closed = true }, nil
			}
			require.ErrorContains(t, runtime.openDatabase(context.Background(), "", "production", ""), "interactive terminal")
			require.False(t, opened)
			runtime.Choose = func(string, []ui.Choice) (string, error) { return "", nil }
			runtime.RunOpen = func(cmd *exec.Cmd) error {
				if cmd.Args[0] == "pgrep" {
					return nil
				}
				require.False(t, closed)
				require.True(t, opened)
				link, err := url.Parse(cmd.Args[1])
				require.NoError(t, err)
				require.Equal(t, "127.0.0.1", link.Query().Get("host"))
				require.Equal(t, "15432", link.Query().Get("port"))
				if fail {
					return errors.New("launch failed")
				}
				return nil
			}
			err := runtime.openDatabase(context.Background(), "", "production", "")
			if fail {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.True(t, closed)
		})
	}
}

func TestDatabaseOperationsAreCancelledBySignals(t *testing.T) {
	for _, ssh := range []*connection.SSHConfig{nil, {Host: "bastion"}} {
		for _, received := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP} {
			t.Run(fmt.Sprintf("ssh=%t/%s", ssh != nil, received), func(t *testing.T) {
				if signal.Ignored(received) {
					t.Skip("signal is ignored in this environment")
				}
				runtime := NewRuntime(strings.NewReader(""), io.Discard, io.Discard)
				runtime.OpenTunnel = func(_ context.Context, value connection.Connection) (connection.Connection, func(), error) {
					return value, func() {}, nil
				}
				ctx, _, closeTunnel, err := runtime.openTunnel(context.Background(), connection.Connection{Host: "localhost", SSH: ssh})
				require.NoError(t, err)
				defer closeTunnel()
				process, err := os.FindProcess(os.Getpid())
				require.NoError(t, err)
				require.NoError(t, process.Signal(received))
				select {
				case <-ctx.Done():
				case <-time.After(3 * time.Second):
					t.Fatal("signal must cancel the operation so that it can clean up")
				}
			})
		}
	}
}
