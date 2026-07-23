package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/LuisFWS/dbs/internal/connection"
)

type Runner interface {
	Run(context.Context, string, []string, []string, io.Reader) error
}

type Client interface {
	Dump(context.Context, connection.Connection, string) error
	Restore(context.Context, connection.Connection, string, RestoreOptions) error
}

type RestoreOptions struct {
	RecreateDatabase bool
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args, environment []string, stdin io.Reader) error {
	command := exec.CommandContext(ctx, name, args...)
	command.Env = append(os.Environ(), environment...)
	command.Stdin = stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("database client %s failed: %w", name, err)
	}
	return nil
}

func NewClient(driver connection.Driver, runner Runner) (Client, error) {
	if runner == nil {
		runner = ExecRunner{}
	}
	switch driver {
	case connection.DriverPostgres:
		return PostgresClient{Runner: runner}, nil
	case connection.DriverMySQL, connection.DriverMariaDB:
		return MySQLClient{Runner: runner, LookPath: exec.LookPath}, nil
	default:
		return nil, errors.New("database driver is not supported")
	}
}

func DumpClientVersion(ctx context.Context, driver connection.Driver) string {
	candidates := []string{"mariadb-dump", "mysqldump"}
	if driver == connection.DriverPostgres {
		candidates = []string{"pg_dump"}
	}
	for _, name := range candidates {
		if _, err := exec.LookPath(name); err != nil {
			continue
		}
		output, err := exec.CommandContext(ctx, name, "--version").Output()
		if err != nil {
			continue
		}
		version := strings.TrimSpace(string(output))
		if len(version) > 200 {
			version = version[:200]
		}
		if version != "" {
			return version
		}
	}
	return "unknown"
}
