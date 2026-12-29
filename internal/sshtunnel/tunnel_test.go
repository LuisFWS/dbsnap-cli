package sshtunnel

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestOpenDirectConnectionDoesNotRequireSSH(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	value := connection.Connection{Driver: connection.DriverMySQL, Host: "direct", Database: "app"}
	got, closeTunnel, err := Open(context.Background(), value)
	require.NoError(t, err)
	require.Equal(t, value, got)
	closeTunnel()
}

func TestTunnelStartupFailureIsPrivateAndRemovesControlDirectory(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("TMPDIR", directory)
	t.Setenv("PATH", directory)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "ssh"), []byte("#!/bin/sh\necho private-detail >&2\nexit 1\n"), 0o700))
	_, _, err := Open(context.Background(), connection.Connection{
		Driver: connection.DriverPostgres, Host: "db.internal", Password: "database-secret",
		SSH: &connection.SSHConfig{Host: "ssh.internal"},
	})
	require.ErrorContains(t, err, "SSH")
	require.NotContains(t, err.Error(), "private-detail")
	require.NotContains(t, err.Error(), "database-secret")
	files, err := filepath.Glob(filepath.Join(directory, "dbs-ssh-*"))
	require.NoError(t, err)
	require.Empty(t, files)
}

// Opt in to the real, loopback-only OpenSSH fixture with DBS_TEST_SSHD=1.
func TestOpenSSHForwardingAndCleanup(t *testing.T) {
	if os.Getenv("DBS_TEST_SSHD") != "1" {
		t.Skip("set DBS_TEST_SSHD=1 to test with a local OpenSSH server")
	}
	sshd, err := exec.LookPath("sshd")
	require.NoError(t, err)
	current, err := user.Current()
	require.NoError(t, err)
	directory := t.TempDir()
	// Unix control socket paths must stay below the platform's length limit.
	t.Setenv("TMPDIR", "/tmp")
	key := filepath.Join(directory, "key")
	output, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput()
	require.NoError(t, err, string(output))
	hostKey := filepath.Join(directory, "host")
	output, err = exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", hostKey).CombinedOutput()
	require.NoError(t, err, string(output))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	sshPort := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	configuration := fmt.Sprintf("Port %d\nListenAddress 127.0.0.1\nHostKey %s\nPidFile %s\nAuthorizedKeysFile %s.pub\nStrictModes no\nPasswordAuthentication no\nKbdInteractiveAuthentication no\nUsePAM no\nPermitRootLogin yes\nAllowTcpForwarding yes\nSetEnv PATH=%s:/usr/bin:/bin\n", sshPort, hostKey, filepath.Join(directory, "pid"), key, directory)
	configPath := filepath.Join(directory, "sshd_config")
	require.NoError(t, os.WriteFile(configPath, []byte(configuration), 0o600))
	log, err := os.Create(filepath.Join(directory, "sshd.log"))
	require.NoError(t, err)
	defer log.Close()
	server := exec.Command(sshd, "-D", "-e", "-f", configPath)
	server.Stderr = log
	require.NoError(t, server.Start())
	t.Cleanup(func() { _ = server.Process.Kill(); _ = server.Wait() })
	sshAddress := net.JoinHostPort("127.0.0.1", strconv.Itoa(sshPort))
	require.Eventually(t, func() bool {
		probe, err := net.DialTimeout("tcp", sshAddress, 100*time.Millisecond)
		if err != nil {
			return false
		}
		probe.Close()
		return true
	}, 5*time.Second, 50*time.Millisecond)
	publicKey, err := os.ReadFile(hostKey + ".pub")
	require.NoError(t, err)
	knownHosts := filepath.Join(directory, "known_hosts")
	require.NoError(t, os.WriteFile(knownHosts, append([]byte("[127.0.0.1]:"+strconv.Itoa(sshPort)+" "), publicKey...), 0o600))
	// A wrapper supplies fixture-specific trust without touching ~/.ssh/config.
	sshBinary, err := exec.LookPath("ssh")
	require.NoError(t, err)
	wrapperDir := filepath.Join(directory, "bin")
	require.NoError(t, os.Mkdir(wrapperDir, 0o700))
	// Values are environment variables rather than shell-interpolated paths.
	t.Setenv("DBS_TEST_SSH_BINARY", sshBinary)
	t.Setenv("DBS_TEST_KNOWN_HOSTS", knownHosts)
	require.NoError(t, os.WriteFile(filepath.Join(wrapperDir, "ssh"), []byte("#!/bin/sh\nexec \"$DBS_TEST_SSH_BINARY\" -F /dev/null -o \"UserKnownHostsFile=$DBS_TEST_KNOWN_HOSTS\" \"$@\"\n"), 0o700))
	t.Setenv("PATH", wrapperDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	echo, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer echo.Close()
	go func() {
		for {
			client, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { defer client.Close(); _, _ = io.Copy(client, client) }()
		}
	}()
	value := connection.Connection{
		Driver: connection.DriverPostgres, Host: "localhost", Port: strconv.Itoa(echo.Addr().(*net.TCPAddr).Port),
		SSH: &connection.SSHConfig{Host: "127.0.0.1", Port: sshPort, User: current.Username, IdentityFile: key},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	forwarded, closeTunnel, err := Open(ctx, value)
	if err != nil {
		detail, _ := os.ReadFile(log.Name())
		t.Fatalf("%v; local sshd: %s", err, detail)
	}
	defer closeTunnel()
	require.NotEqual(t, value.Port, forwarded.Port)
	require.Equal(t, value.MaskedHost(), forwarded.MaskedHost())
	address := net.JoinHostPort(forwarded.Host, forwarded.Port)
	for i := 0; i < 2; i++ {
		client, err := net.DialTimeout("tcp", address, time.Second)
		require.NoError(t, err)
		require.NoError(t, client.SetDeadline(time.Now().Add(3*time.Second)))
		_, err = client.Write([]byte("through SSH"))
		require.NoError(t, err)
		data := make([]byte, len("through SSH"))
		_, err = io.ReadFull(client, data)
		require.NoError(t, err)
		require.Equal(t, "through SSH", string(data))
		client.Close()
	}
	// Docker lookup runs over the same authenticated master before forwarding.
	fakeDocker := filepath.Join(directory, "docker")
	id := strings.Repeat("a", 64)
	require.NoError(t, os.WriteFile(fakeDocker, []byte("#!/bin/sh\ncase \"$1 $2\" in\n'ps -q') echo "+id+";;\n'network ls') echo net;;\n'network inspect') echo '{\""+id+"\":{\"IPv4Address\":\"127.0.0.1/8\"}}';;\nesac\n"), 0o700))
	dockerValue := value
	dockerConfig := *value.SSH
	dockerConfig.Docker = true
	dockerValue.SSH, dockerValue.Host = &dockerConfig, "app-db"
	dockerForwarded, closeDocker, err := Open(ctx, dockerValue)
	require.NoError(t, err)
	client, err := net.DialTimeout("tcp", net.JoinHostPort(dockerForwarded.Host, dockerForwarded.Port), time.Second)
	require.NoError(t, err)
	require.NoError(t, client.SetDeadline(time.Now().Add(3*time.Second)))
	_, err = client.Write([]byte("docker"))
	require.NoError(t, err)
	data := make([]byte, len("docker"))
	_, err = io.ReadFull(client, data)
	require.NoError(t, err)
	client.Close()
	closeDocker()
	cancel()
	closeTunnel()
	closeTunnel()
	client, err = net.DialTimeout("tcp", address, time.Second)
	if client != nil {
		client.Close()
	}
	require.Error(t, err)
	// Authenticate a second master through SSH_AUTH_SOCK, without an identity file.
	agentDirectory, err := os.MkdirTemp("/tmp", "dbs-agent-test-")
	require.NoError(t, err)
	defer os.RemoveAll(agentDirectory)
	agentSocket := filepath.Join(agentDirectory, "agent")
	agent := exec.Command("ssh-agent", "-D", "-a", agentSocket)
	require.NoError(t, agent.Start())
	t.Cleanup(func() { _ = agent.Process.Kill(); _ = agent.Wait() })
	require.Eventually(t, func() bool { _, err := os.Stat(agentSocket); return err == nil }, time.Second, 10*time.Millisecond)
	t.Setenv("SSH_AUTH_SOCK", agentSocket)
	output, err = exec.Command("ssh-add", key).CombinedOutput()
	require.NoError(t, err, string(output))
	agentConfig := *value.SSH
	agentConfig.IdentityFile = ""
	value.SSH = &agentConfig
	_, closeAgentTunnel, err := Open(context.Background(), value)
	require.NoError(t, err)
	closeAgentTunnel()
	// An unknown host key must fail even with a valid user key.
	require.NoError(t, os.WriteFile(knownHosts, nil, 0o600))
	_, _, err = Open(context.Background(), value)
	require.Error(t, err)
}
