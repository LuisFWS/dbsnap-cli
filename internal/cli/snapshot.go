package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/spf13/cobra"
)

func newSnapshotCommand(runtime *Runtime) *cobra.Command {
	var projectIDValue string
	var local bool
	command := &cobra.Command{
		Use:   "snapshot [profile]",
		Short: "Create a snapshot from the local database or a project connection profile",
		Example: `  dbs snapshot
  dbs snapshot production
  dbs snapshot production --project my-app
  dbs snapshot --local`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profile := ""
			if len(args) == 1 {
				profile = args[0]
			}
			if local {
				if profile != "" {
					return errors.New("--local cannot be combined with a connection profile")
				}
				if projectIDValue != "" {
					return errors.New("--local cannot be combined with --project; run the command inside the project directory")
				}
				return runtime.runLocalSnapshot(cmd.Context())
			}
			return runtime.runSnapshot(cmd.Context(), profile, projectIDValue)
		},
	}
	command.Flags().StringVar(&projectIDValue, "project", "", "project ID (inferred from the current directory when possible)")
	command.Flags().BoolVar(&local, "local", false, "snapshot the database detected from the current project")
	return command
}

func (runtime *Runtime) runLocalSnapshot(ctx context.Context) error {
	env, err := runtime.load(true)
	if err != nil {
		return err
	}
	if env.effective.ProjectID == "" {
		return errors.New("current project is not initialized; run dbs init first")
	}
	source, err := runtime.resolveLocal(env)
	if err != nil {
		return err
	}
	runtime.printPlan("Plan: read-only local snapshot", &source, nil, "")
	engine := runtime.engine(env, "local")
	if source.Driver == connection.DriverPostgres && runtime.Clients == nil {
		prepared, err := runtime.preparePostgresDump(ctx, env.effective, source)
		if err != nil {
			return err
		}
		engine.DumpClients = prepared.Factory
		setPostgresSnapshotMetadata(&engine.Metadata, prepared)
	} else {
		engine.Metadata.ClientVersion = database.DumpClientVersion(ctx, source.Driver)
	}
	record, err := engine.Snapshot(ctx, source)
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Snapshot saved: %s\n", record.Path)
	return nil
}

func (runtime *Runtime) runSnapshot(ctx context.Context, profile, requestedProject string) error {
	env, err := runtime.environmentForProject(requestedProject)
	if err != nil {
		return err
	}
	if profile == "" {
		profile = env.effective.DefaultSource
	}
	if profile == "" {
		return errors.New("source profile is required; configure default_source or pass a profile")
	}
	source, err := runtime.resolveProfile(env.effective, profile)
	if err != nil {
		return err
	}
	runtime.printPlan("Plan: read-only remote snapshot", &source, nil, "")
	ctx, source, closeTunnel, err := runtime.openTunnel(ctx, source)
	if err != nil {
		return err
	}
	defer closeTunnel()
	engine := runtime.engine(env, profile)
	if source.Driver == connection.DriverPostgres && runtime.Clients == nil {
		prepared, err := runtime.preparePostgresDump(ctx, env.effective, source)
		if err != nil {
			return err
		}
		engine.DumpClients = prepared.Factory
		setPostgresSnapshotMetadata(&engine.Metadata, prepared)
	} else {
		engine.Metadata.ClientVersion = database.DumpClientVersion(ctx, source.Driver)
	}
	record, err := engine.Snapshot(ctx, source)
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Snapshot saved: %s\n", record.Path)
	return nil
}

func setPostgresSnapshotMetadata(metadata *snapshot.Metadata, prepared postgresPreparation) {
	metadata.ClientVersion = prepared.Tools.Version
	metadata.ClientPath = prepared.Tools.PgDump
	if prepared.Mode == "docker" {
		metadata.ClientPath = "docker:" + prepared.Image + "/pg_dump"
	}
	metadata.ServerVersion = prepared.Server.Number
	metadata.DumpFormat = "custom"
}
