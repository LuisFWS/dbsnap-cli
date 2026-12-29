package sshtunnel

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDockerAddress(t *testing.T) {
	id, other := strings.Repeat("a", 64), strings.Repeat("b", 64)
	networks := `{"` + other + `":{"IPv4Address":"172.17.0.2/16"}}
{}
{"` + other + `":{"IPv4Address":"192.0.2.5/24"},"` + id + `":{"IPv4Address":"192.0.2.21/24"}}
`
	for _, test := range []struct {
		name, service, container, networks string
		psErr                              error
		want, wantErr                      string
	}{
		{name: "swarm service", service: id + "\n", networks: networks, want: "192.0.2.21"},
		{name: "plain container", container: id + "\n", networks: networks, want: "192.0.2.21"},
		{name: "not running", networks: networks, wantErr: "no running Docker"},
		{name: "several replicas", service: id + "\n" + other + "\n", networks: networks, wantErr: "more than one"},
		{name: "unexpected id", service: "$(reboot)\n", networks: networks, wantErr: "unexpected container ID"},
		{name: "overlay only", service: id + "\n", networks: "{}\n", wantErr: "no address reachable"},
		{name: "invalid address", service: id + "\n", networks: `{"` + id + `":{"IPv4Address":"-oProxyCommand"}}`, wantErr: "no address reachable"},
		{name: "invalid json", service: id + "\n", networks: "private-detail", wantErr: "unexpected network details"},
		{name: "docker denied", psErr: errors.New("private-detail"), wantErr: "must be able to run docker"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := dockerAddress(context.Background(), func(_ context.Context, command string) ([]byte, error) {
				switch {
				case strings.Contains(command, "'label=com.docker.swarm.service.name=app-db.1'"):
					return []byte(test.service), test.psErr
				case strings.Contains(command, `'name=^app-db\.1$'`):
					return []byte(test.container), nil
				case strings.HasPrefix(command, "docker network inspect"):
					return []byte(test.networks), nil
				}
				t.Fatalf("unexpected command: %s", command)
				return nil, nil
			}, "app-db.1")
			if test.wantErr != "" {
				require.ErrorContains(t, err, test.wantErr)
				require.NotContains(t, err.Error(), "private-detail")
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}

func TestDockerAddressRejectsUnsafeNamesBeforeRunningCommands(t *testing.T) {
	for _, name := range []string{"", "-q", "db'; reboot; '", "db name", "$(reboot)", "127.0.0.1", "::1", "localhost"} {
		_, err := dockerAddress(context.Background(), func(context.Context, string) ([]byte, error) {
			t.Fatal("no remote command may run for an invalid name")
			return nil, nil
		}, name)
		require.Error(t, err, name)
	}
}

func TestDockerAddressReportsInterruptionInsteadOfMissingPermission(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_, err := dockerAddress(ctx, func(context.Context, string) ([]byte, error) {
		cancel()
		return nil, errors.New("signal: killed")
	}, "app-db")
	require.ErrorContains(t, err, "cancelled or timed out")
}
