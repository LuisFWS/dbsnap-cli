package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/LuisFWS/dbs/internal/connection"
)

type PostgresClient struct {
	Runner Runner
}

func (client PostgresClient) Dump(ctx context.Context, source connection.Connection, file string) error {
	if source.Driver != connection.DriverPostgres {
		return errors.New("PostgreSQL client received an incompatible connection")
	}
	return client.Runner.Run(ctx, "pg_dump", PostgresDumpArgs(source, file), passwordEnv("PGPASSWORD", source.Password), nil)
}

func (client PostgresClient) Restore(ctx context.Context, destination connection.Connection, file string) error {
	if destination.Driver != connection.DriverPostgres {
		return errors.New("PostgreSQL client received an incompatible connection")
	}
	return client.Runner.Run(ctx, "pg_restore", PostgresRestoreArgs(destination, file), passwordEnv("PGPASSWORD", destination.Password), nil)
}

func PostgresDumpArgs(source connection.Connection, file string) []string {
	args := []string{"-Fc", "--no-owner", "--no-acl"}
	args = appendConnectionArgs(args, source)
	return append(args, "--file="+file, source.Database)
}

func PostgresRestoreArgs(destination connection.Connection, file string) []string {
	args := []string{"--clean", "--if-exists", "--no-owner", "--no-acl"}
	args = appendConnectionArgs(args, destination)
	return append(args, "--dbname="+destination.Database, file)
}

func appendConnectionArgs(args []string, value connection.Connection) []string {
	args = append(args, "--host="+value.Host)
	if value.Port != "" {
		args = append(args, "--port="+value.Port)
	}
	if value.Username != "" {
		args = append(args, "--username="+value.Username)
	}
	return args
}

func passwordEnv(name, value string) []string {
	if value == "" {
		return nil
	}
	return []string{fmt.Sprintf("%s=%s", name, value)}
}
