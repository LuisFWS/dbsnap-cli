package sshtunnel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"regexp"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

var dockerIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

var errDockerInterrupted = errors.New("the Docker lookup over SSH was cancelled or timed out")

// remoteRunner executes a command on the SSH server and returns its stdout.
type remoteRunner func(ctx context.Context, command string) ([]byte, error)

// dockerAddress finds the current address of a running Swarm service or
// container. Overlay addresses are unreachable from the Docker host, so only
// bridge networks count; Swarm attaches its tasks to docker_gwbridge.
func dockerAddress(ctx context.Context, run remoteRunner, name string) (string, error) {
	// The name is part of a remote shell command; never skip this validation.
	if err := connection.ValidateDockerName(name); err != nil {
		return "", err
	}
	id := ""
	for _, filter := range []string{
		"label=com.docker.swarm.service.name=" + name,
		"name=^" + regexp.QuoteMeta(name) + "$",
	} {
		output, err := run(ctx, "docker ps -q --no-trunc --filter status=running --filter '"+filter+"'")
		if ctx.Err() != nil {
			return "", errDockerInterrupted
		}
		if err != nil {
			return "", errors.New("could not query Docker over SSH; the SSH user must be able to run docker on that server")
		}
		ids := strings.Fields(string(output))
		if len(ids) > 1 {
			return "", errors.New("more than one running container matches the Docker database service")
		}
		if len(ids) == 1 {
			id = ids[0]
			break
		}
	}
	if id == "" {
		return "", errors.New("no running Docker service or container matches the database host on the SSH server")
	}
	if !dockerIDPattern.MatchString(id) {
		return "", errors.New("Docker returned an unexpected container ID")
	}
	output, err := run(ctx, "docker network inspect --format '{{json .Containers}}' $(docker network ls -q --filter driver=bridge)")
	if ctx.Err() != nil {
		return "", errDockerInterrupted
	}
	if err != nil {
		return "", errors.New("could not inspect Docker networks over SSH")
	}
	decoder := json.NewDecoder(bytes.NewReader(output))
	for {
		var containers map[string]struct{ IPv4Address string }
		if err := decoder.Decode(&containers); errors.Is(err, io.EOF) {
			return "", errors.New("the Docker database has no address reachable from the SSH server")
		} else if err != nil {
			return "", errors.New("Docker returned unexpected network details")
		}
		if prefix, err := netip.ParsePrefix(containers[id].IPv4Address); err == nil {
			return prefix.Addr().String(), nil
		}
	}
}
