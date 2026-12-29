package connection

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSSHConfigValidation(t *testing.T) {
	for _, host := range []string{"production", "192.0.2.1", "2001:db8::1"} {
		require.NoError(t, (SSHConfig{Host: host}).Validate())
	}
	for _, host := range []string{"", "-oProxyCommand=command", "user@host", "host:22", "host\nother", "ssh://host"} {
		require.Error(t, (SSHConfig{Host: host}).Validate(), host)
	}
	require.Error(t, (SSHConfig{Host: "host", Port: -1}).Validate())
	require.Error(t, (SSHConfig{Host: "host", Port: 65536}).Validate())
}

func TestSSHInternalHostOverridesOnlyTunnelDestination(t *testing.T) {
	value := Connection{Driver: DriverPostgres, Host: "public.example.com", Port: "5432", SSH: &SSHConfig{Host: "bastion", InternalHost: "127.0.0.1"}}
	require.NoError(t, value.SSH.Validate())
	address, err := value.ForwardAddress()
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:5432", address)
	require.Equal(t, "public.example.com", value.Host)
	value.SSH.InternalHost = "::1"
	address, err = value.ForwardAddress()
	require.NoError(t, err)
	require.Equal(t, "[::1]:5432", address)
	for _, host := range []string{"127.0.0.1:5432", "host\nother", "[::1]", "user@host"} {
		value.SSH.InternalHost = host
		require.Error(t, value.SSH.Validate(), host)
	}
}

func TestSSHDockerRequiresContainerName(t *testing.T) {
	require.NoError(t, (SSHConfig{Host: "server", Docker: true}).Validate())
	require.NoError(t, (SSHConfig{Host: "server", Docker: true, InternalHost: "app-mysql_1.db"}).Validate())
	require.Error(t, (SSHConfig{Host: "server", Docker: true, InternalHost: "127.0.0.1"}).Validate())
	require.Error(t, (SSHConfig{Host: "server", Docker: true, InternalHost: "db;reboot"}).Validate())
	// The URL host must fail when the profile is resolved, before opening SSH.
	_, err := (Connection{Driver: DriverMySQL, Host: "10.0.0.5", SSH: &SSHConfig{Host: "server", Docker: true}}).ForwardAddress()
	require.ErrorContains(t, err, "Docker service or container name")
	address, err := (Connection{Driver: DriverMySQL, Host: "db.example.com", SSH: &SSHConfig{Host: "server", Docker: true, InternalHost: "app-db"}}).ForwardAddress()
	require.NoError(t, err)
	require.Equal(t, "app-db:3306", address)
}

func TestSSHForwardAddressUsesDatabasePortAndIPv6(t *testing.T) {
	for _, test := range []struct {
		driver Driver
		host   string
		port   string
		want   string
	}{
		{DriverPostgres, "db.internal", "", "db.internal:5432"},
		{DriverMySQL, "127.0.0.1", "", "127.0.0.1:3306"},
		{DriverMariaDB, "::1", "3307", "[::1]:3307"},
	} {
		address, err := (Connection{Driver: test.driver, Host: test.host, Port: test.port}).ForwardAddress()
		require.NoError(t, err)
		require.Equal(t, test.want, address)
	}
	for _, port := range []string{"0", "65536", "-1", "abc"} {
		_, err := (Connection{Driver: DriverPostgres, Host: "host", Port: port}).ForwardAddress()
		require.Error(t, err)
	}
}
