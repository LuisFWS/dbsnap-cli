package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/luisf/dbs/internal/connection"
)

type Runner interface {
	Run(context.Context, string, []string, []string, io.Reader) error
}

type Client interface {
	Dump(context.Context, connection.Connection, string) error
	Restore(context.Context, connection.Connection, string) error
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args, environment []string, stdin io.Reader) error {
	command := exec.CommandContext(ctx, name, args...)
	command.Env = append(os.Environ(), environment...)
	command.Stdin = stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("database client %s failed", name)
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
