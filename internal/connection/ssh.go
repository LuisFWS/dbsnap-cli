package connection

import (
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type SSHConfig struct {
	Host         string `yaml:"host"`
	Port         int    `yaml:"port,omitempty"`
	User         string `yaml:"user,omitempty"`
	IdentityFile string `yaml:"identity_file,omitempty"`
	InternalHost string `yaml:"internal_host,omitempty"`
	// Docker treats the database host as a Swarm service or container name,
	// whose current address is looked up on the SSH server.
	Docker bool `yaml:"docker,omitempty"`
}

var dockerNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func ValidateDockerName(name string) error {
	if !dockerNamePattern.MatchString(name) || net.ParseIP(name) != nil || name == "localhost" {
		return errors.New("with Docker enabled, the database host must be a Docker service or container name")
	}
	return nil
}

func (ssh SSHConfig) Validate() error {
	if ssh.Host == "" || strings.HasPrefix(ssh.Host, "-") || strings.ContainsAny(ssh.Host, "@/[]") ||
		strings.ContainsFunc(ssh.Host, unicode.IsSpace) || strings.ContainsFunc(ssh.Host, unicode.IsControl) {
		return errors.New("SSH host must be a hostname, IP address, or ~/.ssh/config alias")
	}
	if strings.Contains(ssh.Host, ":") && net.ParseIP(ssh.Host) == nil {
		return errors.New("specify the SSH port separately from the host")
	}
	if ssh.Port < 0 || ssh.Port > 65535 {
		return errors.New("SSH port must be between 1 and 65535, or omitted")
	}
	if strings.ContainsFunc(ssh.User, unicode.IsControl) || strings.ContainsFunc(ssh.IdentityFile, unicode.IsControl) {
		return errors.New("SSH user and identity file must not contain control characters")
	}
	if ssh.InternalHost != "" {
		if _, err := (Connection{Host: ssh.InternalHost, Port: "1"}).ForwardAddress(); err != nil {
			return err
		}
		if ssh.Docker {
			return ValidateDockerName(ssh.InternalHost)
		}
	}
	return nil
}

func (connection Connection) ForwardAddress() (string, error) {
	host := connection.Host
	if connection.SSH != nil && connection.SSH.InternalHost != "" {
		host = connection.SSH.InternalHost
	}
	port := connection.Port
	if port == "" {
		switch connection.Driver {
		case DriverPostgres:
			port = "5432"
		case DriverMySQL, DriverMariaDB:
			port = "3306"
		}
	}
	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return "", errors.New("database port must be between 1 and 65535 for an SSH tunnel")
	}
	if host == "" || strings.ContainsAny(host, "[]@/") ||
		(strings.Contains(host, ":") && net.ParseIP(host) == nil) ||
		strings.ContainsFunc(host, unicode.IsSpace) || strings.ContainsFunc(host, unicode.IsControl) {
		return "", errors.New("database host is invalid for an SSH tunnel")
	}
	if connection.SSH != nil && connection.SSH.Docker {
		if err := ValidateDockerName(host); err != nil {
			return "", err
		}
	}
	return net.JoinHostPort(host, port), nil
}
