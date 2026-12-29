package sshtunnel

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

// Open owns a separate OpenSSH master, sharing one authentication across all
// database connections. Closing it never affects the user's existing sessions.
func Open(ctx context.Context, value connection.Connection) (connection.Connection, func(), error) {
	if value.SSH == nil {
		return value, func() {}, nil
	}
	ssh := *value.SSH
	if err := ssh.Validate(); err != nil {
		return connection.Connection{}, nil, err
	}
	remote, err := value.ForwardAddress()
	if err != nil {
		return connection.Connection{}, nil, err
	}
	if strings.HasPrefix(ssh.IdentityFile, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return connection.Connection{}, nil, errors.New("could not expand SSH identity file path")
		}
		ssh.IdentityFile = filepath.Join(home, strings.TrimPrefix(ssh.IdentityFile, "~/"))
	}
	binary, err := exec.LookPath("ssh")
	if err != nil {
		return connection.Connection{}, nil, errors.New("SSH tunnels require OpenSSH (ssh) in PATH")
	}
	directory, err := os.MkdirTemp("", "dbs-ssh-")
	if err != nil {
		return connection.Connection{}, nil, errors.New("could not create private SSH control directory")
	}
	socket := filepath.Join(directory, "control")
	processContext, cancel := context.WithCancel(ctx)
	command := exec.CommandContext(processContext, binary, masterArgs(ssh, socket)...)
	if err := command.Start(); err != nil {
		cancel()
		os.RemoveAll(directory)
		return connection.Connection{}, nil, errors.New("could not start SSH tunnel")
	}
	done := make(chan struct{})
	go func() { _ = command.Wait(); close(done) }()
	var once sync.Once
	closeTunnel := func() {
		once.Do(func() {
			cancel()
			<-done
			os.RemoveAll(directory)
		})
	}
	ready, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ready.Done():
			closeTunnel()
			return connection.Connection{}, nil, errors.New("SSH tunnel cancelled or timed out; check the host, known_hosts, and SSH key/agent")
		case <-done:
			closeTunnel()
			return connection.Connection{}, nil, errors.New("SSH authentication failed or connection closed; check the host, known_hosts, and SSH key/agent")
		case <-ticker.C:
			if _, err := os.Stat(socket); err != nil {
				continue
			}
			if ssh.Docker {
				host, port, err := net.SplitHostPort(remote)
				if err == nil {
					host, err = dockerAddress(ready, controlRunner(binary, socket, ssh.Host), host)
				}
				if err != nil {
					closeTunnel()
					return connection.Connection{}, nil, err
				}
				remote = net.JoinHostPort(host, port)
			}
			// Reserve an ephemeral loopback port. If another process claims it
			// before OpenSSH, the control request fails instead of using its port.
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				closeTunnel()
				return connection.Connection{}, nil, errors.New("could not allocate local SSH tunnel port")
			}
			port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
			listener.Close()
			forward := exec.CommandContext(ready, binary, "-F", "/dev/null", "-S", socket,
				"-O", "forward", "-L", "127.0.0.1:"+port+":"+remote, "--", ssh.Host)
			if err := forward.Run(); err != nil {
				closeTunnel()
				return connection.Connection{}, nil, errors.New("could not establish SSH port forwarding")
			}
			value.OriginalHost = value.Host
			value.Host, value.Port = "127.0.0.1", port
			return value, closeTunnel, nil
		}
	}
}

// controlRunner reuses the authenticated master. Without its socket the command
// must fail instead of opening another connection.
func controlRunner(binary, socket, host string) remoteRunner {
	return func(ctx context.Context, command string) ([]byte, error) {
		return exec.CommandContext(ctx, binary, "-F", "/dev/null", "-S", socket, "-T",
			"-o", "ProxyCommand=false", "--", host, command).Output()
	}
}

func masterArgs(ssh connection.SSHConfig, socket string) []string {
	args := []string{"-M", "-N", "-T", "-S", socket,
		"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes",
		"-o", "ControlPersist=no", "-o", "ForkAfterAuthentication=no", "-o", "ClearAllForwardings=yes",
		"-o", "ConnectTimeout=15", "-o", "ServerAliveInterval=30",
		"-o", "ServerAliveCountMax=3", "-o", "ForwardAgent=no",
		"-o", "ForwardX11=no", "-o", "PermitLocalCommand=no"}
	if ssh.Port != 0 {
		args = append(args, "-p", strconv.Itoa(ssh.Port))
	}
	if ssh.User != "" {
		args = append(args, "-l", ssh.User)
	}
	if ssh.IdentityFile != "" {
		args = append(args, "-i", ssh.IdentityFile)
	}
	return append(args, "--", ssh.Host)
}
