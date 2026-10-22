package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

type DockerPostgresRunner struct {
	DockerCommand string
	Image         string
}

func (runner DockerPostgresRunner) Run(ctx context.Context, name string, args, environment []string, stdin io.Reader) error {
	dockerCommand := runner.DockerCommand
	if dockerCommand == "" {
		dockerCommand = "docker"
	}
	if runner.Image == "" {
		return errors.New("PostgreSQL Docker image is required")
	}
	dockerArgs, err := dockerPostgresArgs(runner.Image, filepath.Base(name), args, environment)
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, dockerCommand, dockerArgs...)
	command.Env = mergeEnvironment(os.Environ(), environment)
	command.Stdin = stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("database client %s in Docker image %s failed: %w", filepath.Base(name), runner.Image, err)
	}
	return nil
}

func InspectDockerPostgresToolchain(ctx context.Context, dockerCommand, image string) (PostgresToolchain, error) {
	if dockerCommand == "" {
		dockerCommand = "docker"
	}
	output, err := exec.CommandContext(ctx, dockerCommand, "run", "--rm", image, "pg_dump", "--version").CombinedOutput()
	if err != nil {
		return PostgresToolchain{}, dockerCommandError("inspect PostgreSQL Docker image", image, output, err)
	}
	version := strings.TrimSpace(string(output))
	major, ok := ParsePostgresMajor(version)
	if !ok {
		return PostgresToolchain{}, fmt.Errorf("Docker image %s returned an invalid pg_dump version", image)
	}
	restoreOutput, err := exec.CommandContext(ctx, dockerCommand, "run", "--rm", image, "pg_restore", "--version").CombinedOutput()
	if err != nil {
		return PostgresToolchain{}, dockerCommandError("inspect PostgreSQL Docker image", image, restoreOutput, err)
	}
	psqlOutput, err := exec.CommandContext(ctx, dockerCommand, "run", "--rm", image, "psql", "--version").CombinedOutput()
	if err != nil {
		return PostgresToolchain{}, dockerCommandError("inspect PostgreSQL Docker image", image, psqlOutput, err)
	}
	restoreVersion := strings.TrimSpace(string(restoreOutput))
	psqlVersion := strings.TrimSpace(string(psqlOutput))
	restoreMajor, restoreOK := ParsePostgresMajor(restoreVersion)
	psqlMajor, psqlOK := ParsePostgresMajor(psqlVersion)
	if !restoreOK || !psqlOK || restoreMajor != major || psqlMajor != major {
		return PostgresToolchain{}, fmt.Errorf("Docker image %s does not provide a consistent PostgreSQL client toolchain", image)
	}
	return PostgresToolchain{
		BinDir: "docker:" + image, PgDump: "pg_dump", PgRestore: "pg_restore", Psql: "psql",
		Version: version, RestoreVersion: restoreVersion, PsqlVersion: psqlVersion, Major: major,
	}, nil
}

func QueryPostgresServerVersionDocker(ctx context.Context, value connection.Connection, dockerCommand, image string) (PostgresServerVersion, error) {
	environment, err := postgresEnvironment(value)
	if err != nil {
		return PostgresServerVersion{}, err
	}
	if dockerCommand == "" {
		dockerCommand = "docker"
	}
	args := []string{"--no-psqlrc", "--tuples-only", "--no-align", "--set=ON_ERROR_STOP=1"}
	args = appendConnectionArgs(args, value)
	args = append(args, "--dbname="+value.Database, "--command=SHOW server_version_num")
	dockerArgs, err := dockerPostgresArgs(image, "psql", args, environment)
	if err != nil {
		return PostgresServerVersion{}, err
	}
	command := exec.CommandContext(ctx, dockerCommand, dockerArgs...)
	command.Env = mergeEnvironment(os.Environ(), environment)
	output, err := command.CombinedOutput()
	if err != nil {
		return PostgresServerVersion{}, dockerCommandError("read PostgreSQL server version", image, output, err)
	}
	return parsePostgresServerVersionOutput(output)
}

func dockerPostgresArgs(image, tool string, args, environment []string) ([]string, error) {
	settings := make(map[string]string, len(environment))
	for _, setting := range environment {
		key, value, _ := strings.Cut(setting, "=")
		settings[key] = value
	}
	for _, name := range []string{"PGSSLROOTCERT", "PGSSLCERT", "PGSSLKEY", "PGSSLCRL"} {
		value := settings[name]
		if value != "" && !(name == "PGSSLROOTCERT" && value == "system") {
			return nil, errors.New("PostgreSQL certificate files require host client tools; select clients.postgres.mode=host")
		}
	}
	// Docker's host gateway changes the connection address. Never replace the
	// identity required by verify-full with the container's gateway hostname.
	args = append([]string(nil), args...)
	for index, argument := range args {
		if !strings.HasPrefix(argument, "--host=") {
			continue
		}
		host := strings.TrimPrefix(argument, "--host=")
		if settings["PGSSLMODE"] == "verify-full" && (settings["PGHOSTADDR"] != "" || isDockerLocalHost(host)) {
			return nil, errors.New("PostgreSQL TLS hostname verification through a local gateway requires host client tools; select clients.postgres.mode=host")
		}
		if address := settings["PGHOSTADDR"]; address != "" {
			args[index] = "--host=" + address
		}
	}
	dockerArgs := []string{"run", "--rm"}
	if runtime.GOOS != "windows" {
		dockerArgs = append(dockerArgs, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()))
	}
	if runtime.GOOS == "linux" {
		dockerArgs = append(dockerArgs, "--add-host", "host.docker.internal:host-gateway")
	}
	for _, value := range environment {
		if index := strings.IndexByte(value, '='); index > 0 {
			if value[:index] == "PGHOSTADDR" {
				continue
			}
			dockerArgs = append(dockerArgs, "--env", value[:index])
		}
	}
	transformed, bindDirectory, err := dockerPostgresToolArgs(args)
	if err != nil {
		return nil, err
	}
	if bindDirectory != "" {
		mount := bindDirectory + ":/backups"
		if tool == "pg_restore" {
			mount += ":ro"
		}
		dockerArgs = append(dockerArgs, "--volume", mount)
	}
	dockerArgs = append(dockerArgs, image, tool)
	return append(dockerArgs, transformed...), nil
}

func dockerPostgresToolArgs(args []string) ([]string, string, error) {
	result := make([]string, 0, len(args))
	bindDirectory := ""
	for _, argument := range args {
		if strings.HasPrefix(argument, "--host=") {
			host := strings.TrimPrefix(argument, "--host=")
			if isDockerLocalHost(host) {
				argument = "--host=host.docker.internal"
			}
		}
		if strings.HasPrefix(argument, "--file=") {
			hostPath := strings.TrimPrefix(argument, "--file=")
			mapped, directory, err := dockerBackupPath(hostPath, bindDirectory)
			if err != nil {
				return nil, "", err
			}
			bindDirectory = directory
			argument = "--file=" + mapped
		} else if isSnapshotFileArgument(argument) {
			mapped, directory, err := dockerBackupPath(argument, bindDirectory)
			if err != nil {
				return nil, "", err
			}
			bindDirectory = directory
			argument = mapped
		}
		result = append(result, argument)
	}
	return result, bindDirectory, nil
}

func dockerBackupPath(hostPath, currentDirectory string) (string, string, error) {
	if !filepath.IsAbs(hostPath) {
		return hostPath, currentDirectory, nil
	}
	directory := filepath.Clean(filepath.Dir(hostPath))
	if currentDirectory != "" && currentDirectory != directory {
		return "", "", errors.New("Docker PostgreSQL operation cannot mount snapshot files from different directories")
	}
	return "/backups/" + filepath.Base(hostPath), directory, nil
}

func isSnapshotFileArgument(value string) bool {
	if !filepath.IsAbs(value) {
		return false
	}
	extension := strings.ToLower(filepath.Ext(value))
	return extension == ".dump" || extension == ".sql"
}

func isDockerLocalHost(value string) bool {
	value = strings.ToLower(strings.Trim(value, "[]"))
	if value == "localhost" || value == "::1" || value == "host.docker.internal" {
		return true
	}
	parts := strings.Split(value, ".")
	if len(parts) != 4 || parts[0] != "127" {
		return false
	}
	for _, part := range parts[1:] {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 || number > 255 {
			return false
		}
	}
	return true
}

func dockerCommandError(action, image string, output []byte, err error) error {
	detail := strings.TrimSpace(string(output))
	if len(detail) > 500 {
		detail = detail[:500]
	}
	if detail != "" {
		return fmt.Errorf("could not %s with Docker image %s: %s", action, image, detail)
	}
	return fmt.Errorf("could not %s with Docker image %s: %w", action, image, err)
}
