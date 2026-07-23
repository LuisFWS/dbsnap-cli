package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/LuisFWS/dbs/internal/connection"
	"github.com/LuisFWS/dbs/internal/database"
	"github.com/LuisFWS/dbs/internal/operations"
	"github.com/LuisFWS/dbs/internal/snapshot"
)

type postgresPreparation struct {
	Factory operations.ClientFactory
	Server  database.PostgresServerVersion
	Tools   database.PostgresToolchain
}

func (runtime *Runtime) preparePostgres(ctx context.Context, effective config.Effective, value connection.Connection, operation string) (postgresPreparation, error) {
	manager := database.PostgresToolchainManager{BinDirs: effective.Global.Clients.Postgres.BinDirs}
	toolchains, err := manager.Toolchains(ctx)
	if err != nil {
		return postgresPreparation{}, err
	}
	server, err := manager.ServerVersion(ctx, value, toolchains)
	if err != nil {
		return postgresPreparation{}, err
	}
	selected, err := database.SelectPostgresToolchain(toolchains, server.Major)
	if err != nil {
		return postgresPreparation{}, fmt.Errorf("%w; install that PostgreSQL client major or configure its directory with dbs config set postgres-bin-dirs <directory>", err)
	}
	client := database.NewPostgresClient(selected, database.ExecRunner{})
	factory := func(driver connection.Driver) (database.Client, error) {
		if driver != connection.DriverPostgres {
			return nil, errors.New("prepared PostgreSQL client received an incompatible driver")
		}
		return client, nil
	}
	fmt.Fprintf(runtime.Out, "PostgreSQL preflight\n  server: %s\n  %s: %s\n  path: %s\n  compatibility: ok\n",
		server.Number, operation, selected.Version, postgresOperationPath(selected, operation))
	return postgresPreparation{Factory: factory, Server: server, Tools: selected}, nil
}

func validatePostgresRestoreCompatibility(record snapshot.Record, destination database.PostgresServerVersion) error {
	if record.Metadata.ServerVersion == "" {
		return nil
	}
	sourceMajor, ok := database.ParsePostgresMajor(record.Metadata.ServerVersion)
	if !ok {
		return fmt.Errorf("snapshot contains an invalid PostgreSQL source version %q", record.Metadata.ServerVersion)
	}
	if sourceMajor > destination.Major {
		return fmt.Errorf("unsafe PostgreSQL restore blocked: snapshot source is major version %d but destination is major version %d; use a destination on PostgreSQL %d or newer", sourceMajor, destination.Major, sourceMajor)
	}
	return nil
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
