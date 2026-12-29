package database

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

type PostgresClient struct {
	Runner    Runner
	PgDump    string
	PgRestore string
	Psql      string
}

func (client PostgresClient) Ping(ctx context.Context, value connection.Connection) error {
	if value.Driver != connection.DriverPostgres {
		return errors.New("PostgreSQL client received an incompatible connection")
	}
	environment, err := postgresEnvironment(value)
	if err != nil {
		return err
	}
	args := []string{"--no-psqlrc", "--no-password", "--set=ON_ERROR_STOP=1"}
	args = appendConnectionArgs(args, value)
	args = append(args, "--dbname="+value.Database, "--command=SELECT 1")
	return client.Runner.Run(ctx, client.command(client.Psql, "psql"), args, environment, nil)
}

func (client PostgresClient) Dump(ctx context.Context, source connection.Connection, file string) error {
	if source.Driver != connection.DriverPostgres {
		return errors.New("PostgreSQL client received an incompatible connection")
	}
	environment, err := postgresEnvironment(source)
	if err != nil {
		return err
	}
	return client.Runner.Run(ctx, client.command(client.PgDump, "pg_dump"), PostgresDumpArgs(source, file), environment, nil)
}

func (client PostgresClient) Restore(ctx context.Context, destination connection.Connection, file string, options RestoreOptions) error {
	if destination.Driver != connection.DriverPostgres {
		return errors.New("PostgreSQL client received an incompatible connection")
	}
	environment, err := postgresEnvironment(destination)
	if err != nil {
		return err
	}
	if options.RecreateDatabase {
		if err := client.Runner.Run(ctx, client.command(client.Psql, "psql"), PostgresResetArgs(destination), environment, nil); err != nil {
			return fmt.Errorf("could not recreate local PostgreSQL database %q: %w", destination.Database, err)
		}
	}
	if err := client.Runner.Run(ctx, client.command(client.PgRestore, "pg_restore"), PostgresRestoreArgs(destination, file, options), environment, nil); err != nil {
		return fmt.Errorf("could not restore PostgreSQL snapshot into database %q: %w", destination.Database, err)
	}
	return nil
}

func (client PostgresClient) command(configured, fallback string) string {
	if configured != "" {
		return configured
	}
	return fallback
}

func PostgresDumpArgs(source connection.Connection, file string) []string {
	args := []string{"-Fc", "--no-owner", "--no-acl"}
	args = appendConnectionArgs(args, source)
	return append(args, "--file="+file, source.Database)
}

func PostgresRestoreArgs(destination connection.Connection, file string, options RestoreOptions) []string {
	args := []string{"--no-owner", "--no-acl", "--exit-on-error", "--single-transaction"}
	if !options.RecreateDatabase {
		args = append(args, "--clean", "--if-exists")
	}
	args = appendConnectionArgs(args, destination)
	return append(args, "--dbname="+destination.Database, file)
}

func PostgresResetArgs(destination connection.Connection) []string {
	maintenanceDatabase := "postgres"
	if destination.Database == maintenanceDatabase {
		maintenanceDatabase = "template1"
	}
	identifier := postgresIdentifier(destination.Database)
	args := []string{"--no-psqlrc", "--set=ON_ERROR_STOP=1"}
	args = appendConnectionArgs(args, destination)
	args = append(args,
		"--dbname="+maintenanceDatabase,
		"--command=DROP DATABASE IF EXISTS "+identifier+" WITH (FORCE)",
	)
	create := "CREATE DATABASE " + identifier
	if destination.Username != "" {
		create += " OWNER " + postgresIdentifier(destination.Username)
	}
	return append(args, "--command="+create)
}

func postgresIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func appendConnectionArgs(args []string, value connection.Connection) []string {
	host := value.Host
	if value.OriginalHost != "" {
		host = value.OriginalHost
	}
	args = append(args, "--host="+host)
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
