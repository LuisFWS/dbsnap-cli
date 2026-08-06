package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/operations"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
)

const defaultPostgresDockerImage = "postgres:{major}-alpine"
const defaultPostgresProbeMajor = 18

type postgresPreparation struct {
	Factory operations.ClientFactory
	Server  database.PostgresServerVersion
	Tools   database.PostgresToolchain
	Mode    string
	Image   string
}

func (runtime *Runtime) preparePostgresDump(ctx context.Context, effective config.Effective, value connection.Connection) (postgresPreparation, error) {
	settings := effective.Global.Clients.Postgres
	mode, err := postgresToolsMode(settings.Mode)
	if err != nil {
		return postgresPreparation{}, err
	}
	toolchains, discoveryErr := database.DiscoverPostgresToolchains(ctx, settings.BinDirs)
	server, err := queryPostgresServer(ctx, value, settings, mode, toolchains, discoveryErr, defaultPostgresProbeMajor)
	if err != nil {
		return postgresPreparation{}, err
	}
	return runtime.preparePostgresMajor(ctx, settings, mode, toolchains, discoveryErr, server, server.Major, "pg_dump")
}

func (runtime *Runtime) preparePostgresRestore(ctx context.Context, effective config.Effective, value connection.Connection, record snapshot.Record) (postgresPreparation, error) {
	settings := effective.Global.Clients.Postgres
	mode, err := postgresToolsMode(settings.Mode)
	if err != nil {
		return postgresPreparation{}, err
	}
	toolchains, discoveryErr := database.DiscoverPostgresToolchains(ctx, settings.BinDirs)
	restoreMajor := snapshotPostgresMajor(record)
	queryMajor := restoreMajor
	if queryMajor == 0 {
		queryMajor = defaultPostgresProbeMajor
	}
	server, err := queryPostgresServer(ctx, value, settings, mode, toolchains, discoveryErr, queryMajor)
	if err != nil {
		return postgresPreparation{}, err
	}
	if restoreMajor == 0 {
		restoreMajor = legacyPostgresRestoreMajor(toolchains, server.Major, mode)
	}
	prepared, err := runtime.preparePostgresMajor(ctx, settings, mode, toolchains, discoveryErr, server, restoreMajor, "psql/pg_restore")
	if err != nil {
		return postgresPreparation{}, err
	}
	return prepared, nil
}

func legacyPostgresRestoreMajor(toolchains []database.PostgresToolchain, serverMajor int, mode string) int {
	major := serverMajor
	for _, toolchain := range toolchains {
		if toolchain.Major > major {
			major = toolchain.Major
		}
	}
	if mode != "host" && major < defaultPostgresProbeMajor {
		return defaultPostgresProbeMajor
	}
	return major
}

func (runtime *Runtime) printLocalPostgresCompatibilityWarning(record snapshot.Record, server database.PostgresServerVersion) {
	if sourceMajor, ok := database.ParsePostgresMajor(record.Metadata.ServerVersion); ok && sourceMajor > server.Major {
		fmt.Fprintf(runtime.Out, "  compatibility warning: snapshot source is PostgreSQL %d; destination is PostgreSQL %d\n", sourceMajor, server.Major)
		fmt.Fprintln(runtime.Out, "  restore will continue with automatic local backup and recovery on failure")
	}
}

func (runtime *Runtime) preparePostgresMajor(
	ctx context.Context,
	settings config.DatabaseClients,
	mode string,
	toolchains []database.PostgresToolchain,
	discoveryErr error,
	server database.PostgresServerVersion,
	requiredMajor int,
	operation string,
) (postgresPreparation, error) {
	if mode != "docker" {
		if selected, err := database.SelectPostgresToolchain(toolchains, requiredMajor); err == nil {
			client := database.NewPostgresClient(selected, database.ExecRunner{})
			prepared := postgresPreparation{
				Factory: postgresClientFactory(client), Server: server, Tools: selected, Mode: "host",
			}
			runtime.printPostgresPreflight(prepared, operation)
			return prepared, nil
		} else if mode == "host" {
			if discoveryErr != nil {
				return postgresPreparation{}, discoveryErr
			}
			return postgresPreparation{}, fmt.Errorf("%w; configure its directory with dbs config set postgres-bin-dirs <directory>", err)
		}
	}
	if mode == "host" {
		return postgresPreparation{}, errors.New("PostgreSQL host tools are required by clients.postgres.mode=host")
	}
	dockerCommand, err := exec.LookPath("docker")
	if err != nil {
		if discoveryErr != nil {
			return postgresPreparation{}, fmt.Errorf("no compatible PostgreSQL %d host tools were found and Docker is unavailable", requiredMajor)
		}
		return postgresPreparation{}, fmt.Errorf("PostgreSQL %d tools are not installed and Docker is unavailable", requiredMajor)
	}
	image := postgresDockerImage(settings.DockerImage, requiredMajor)
	selected, err := database.InspectDockerPostgresToolchain(ctx, dockerCommand, image)
	if err != nil {
		return postgresPreparation{}, err
	}
	if selected.Major != requiredMajor {
		return postgresPreparation{}, fmt.Errorf("PostgreSQL Docker image %s provides major version %d, but version %d is required", image, selected.Major, requiredMajor)
	}
	runner := database.DockerPostgresRunner{DockerCommand: dockerCommand, Image: image}
	client := database.NewPostgresClient(selected, runner)
	prepared := postgresPreparation{
		Factory: postgresClientFactory(client), Server: server, Tools: selected, Mode: "docker", Image: image,
	}
	runtime.printPostgresPreflight(prepared, operation)
	return prepared, nil
}

func queryPostgresServer(
	ctx context.Context,
	value connection.Connection,
	settings config.DatabaseClients,
	mode string,
	toolchains []database.PostgresToolchain,
	discoveryErr error,
	dockerMajor int,
) (database.PostgresServerVersion, error) {
	if mode != "docker" && discoveryErr == nil && len(toolchains) > 0 {
		return database.QueryPostgresServerVersion(ctx, value, toolchains)
	}
	if mode == "host" {
		if discoveryErr != nil {
			return database.PostgresServerVersion{}, discoveryErr
		}
		return database.PostgresServerVersion{}, errors.New("PostgreSQL host tools are unavailable")
	}
	dockerCommand, err := exec.LookPath("docker")
	if err != nil {
		return database.PostgresServerVersion{}, errors.New("Docker is required to inspect the PostgreSQL server version")
	}
	image := postgresDockerImage(settings.DockerImage, dockerMajor)
	return database.QueryPostgresServerVersionDocker(ctx, value, dockerCommand, image)
}

func postgresClientFactory(client database.Client) operations.ClientFactory {
	return func(driver connection.Driver) (database.Client, error) {
		if driver != connection.DriverPostgres {
			return nil, errors.New("prepared PostgreSQL client received an incompatible driver")
		}
		return client, nil
	}
}

func snapshotPostgresMajor(record snapshot.Record) int {
	if major, ok := database.ParsePostgresMajor(record.Metadata.ClientVersion); ok {
		return major
	}
	if major, ok := database.ParsePostgresMajor(record.Metadata.ServerVersion); ok {
		return major
	}
	return 0
}

func postgresToolsMode(value string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(value))
	if mode == "" {
		return "auto", nil
	}
	if mode != "auto" && mode != "docker" && mode != "host" {
		return "", errors.New("PostgreSQL tools mode must be auto, docker, or host")
	}
	return mode, nil
}

func postgresDockerImage(pattern string, major int) string {
	pattern = postgresDockerImagePattern(pattern)
	return strings.ReplaceAll(pattern, "{major}", strconv.Itoa(major))
}

func postgresDockerImagePattern(value string) string {
	if strings.TrimSpace(value) == "" {
		return defaultPostgresDockerImage
	}
	return value
}

func (runtime *Runtime) printPostgresPreflight(prepared postgresPreparation, operation string) {
	location := postgresOperationPath(prepared.Tools, operation)
	if prepared.Mode == "docker" {
		location = "Docker image " + prepared.Image
	}
	fmt.Fprintln(runtime.Out, ui.RenderSectionTitle("PostgreSQL preflight"))
	fmt.Fprintln(runtime.Out, ui.RenderField("server", prepared.Server.Number))
	fmt.Fprintln(runtime.Out, ui.RenderField("tools mode", prepared.Mode))
	if operation == "psql/pg_restore" {
		fmt.Fprintln(runtime.Out, ui.RenderField("psql", prepared.Tools.PsqlVersion))
		fmt.Fprintln(runtime.Out, ui.RenderField("pg_restore", prepared.Tools.RestoreVersion))
	} else {
		fmt.Fprintln(runtime.Out, ui.RenderField("pg_dump", prepared.Tools.Version))
	}
	fmt.Fprintln(runtime.Out, ui.RenderField("location", location))
	fmt.Fprintln(runtime.Out, ui.RenderField("compatibility", "executable"))
	fmt.Fprintln(runtime.Out)
}

func postgresOperationPath(toolchain database.PostgresToolchain, operation string) string {
	switch operation {
	case "pg_restore":
		return filepath.Clean(toolchain.PgRestore)
	case "psql/pg_restore":
		return filepath.Clean(toolchain.BinDir)
	default:
		return filepath.Clean(toolchain.PgDump)
	}
}
