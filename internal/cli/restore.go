package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/operations"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/spf13/cobra"
)

func newRestoreCommand(runtime *Runtime) *cobra.Command {
	var toProfile string
	var projectIDValue string
	var assumeYes bool
	var deleteAfterRestore bool
	command := &cobra.Command{
		Use:   "restore <snapshot>",
		Short: "Restore a snapshot to a local or explicit remote destination",
		Example: `  dbs restore snapshot.dump
  dbs restore snapshot.dump --yes
  dbs restore snapshot.dump --to staging --project my-app`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runRestore(cmd.Context(), args[0], toProfile, projectIDValue, assumeYes, deleteAfterRestore)
		},
	}
	command.Flags().StringVar(&toProfile, "to", "", "explicit remote destination profile")
	command.Flags().StringVar(&projectIDValue, "project", "", "project ID for an explicit remote destination")
	command.Flags().BoolVarP(&assumeYes, "yes", "y", false, "confirm local database recreation and restore (never bypasses remote gates)")
	command.Flags().BoolVar(&deleteAfterRestore, "delete-after-restore", false, "move the snapshot to the Trash after a successful restore")
	return command
}

func setPostgresSafetyMetadata(metadata *snapshot.Metadata, prepared postgresPreparation) {
	metadata.Profile = "local-before-restore"
	setPostgresSnapshotMetadata(metadata, prepared)
}

func (runtime *Runtime) runRestore(ctx context.Context, value, toProfile, requestedProject string, assumeYes, deleteAfterRestore bool) error {
	if value == "" {
		return errors.New("snapshot is required")
	}
	env, err := runtime.load(toProfile == "")
	if err != nil {
		return err
	}
	path, err := runtime.resolveSnapshot(env.store, value)
	if err != nil {
		return err
	}
	remote := toProfile != ""
	var destinationConnection connection.Connection
	if remote {
		if _, err := selectProject(&env, requestedProject); err != nil {
			return err
		}
		destinationConnection, err = runtime.resolveProfile(env.effective, toProfile)
	} else {
		destinationConnection, err = runtime.resolveLocal(env)
	}
	if err != nil {
		return err
	}
	title := "Plan: protected local restore (safety backup, then recreates the destination database)"
	if remote {
		title = "Plan: DESTRUCTIVE REMOTE RESTORE"
	}
	runtime.printPlan(title, nil, &destinationConnection, path)
	ctx, destinationConnection, closeTunnel, err := runtime.openTunnel(ctx, destinationConnection)
	if err != nil {
		return err
	}
	defer closeTunnel()
	engine := runtime.engine(env, "")
	if destinationConnection.Driver == connection.DriverPostgres && runtime.Clients == nil {
		record, err := snapshot.Load(path)
		if err != nil {
			return err
		}
		prepared, err := runtime.preparePostgresRestore(ctx, env.effective, destinationConnection, record)
		if err != nil {
			return err
		}
		if record.Metadata.ServerVersion == "" {
			fmt.Fprintln(runtime.Out, "Warning: this legacy snapshot does not record its source PostgreSQL version; destination downgrade safety cannot be verified")
		}
		engine.RestoreClients = prepared.Factory
		if !remote {
			safetyPrepared, err := runtime.preparePostgresDump(ctx, env.effective, destinationConnection)
			if err != nil {
				return err
			}
			engine.SafetyClients = safetyPrepared.Factory
			setPostgresSafetyMetadata(&engine.SafetyMetadata, safetyPrepared)
			runtime.printLocalPostgresCompatibilityWarning(record, prepared.Server)
		}
	}
	if err := engine.Restore(ctx, path, destinationConnection, operations.RestoreOptions{Remote: remote, ToProfile: toProfile}, runtime.policy(ctx, assumeYes)); err != nil {
		return err
	}
	if deleteAfterRestore {
		record, err := snapshot.Load(path)
		if err != nil {
			return fmt.Errorf("restore completed, but the snapshot could not be loaded for cleanup: %w", err)
		}
		destination, err := moveSnapshotToTrash(record)
		if err != nil {
			return fmt.Errorf("restore completed, but the snapshot could not be moved to Trash: %w", err)
		}
		fmt.Fprintf(runtime.Out, "Restore completed; snapshot moved to Trash: %s\n", destination)
		return nil
	}
	fmt.Fprintln(runtime.Out, "Restore completed")
	return nil
}
