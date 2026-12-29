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

func newPullCommand(runtime *Runtime) *cobra.Command {
	var assumeYes bool
	var deleteAfterRestore bool
	var deleteLocalBackupAfterRestore bool
	command := &cobra.Command{
		Use:   "pull [profile]",
		Short: "Snapshot a remote profile and restore it locally",
		Example: "  dbs pull\n" +
			"  dbs pull production\n" +
			"  dbs pull production --delete-after-restore --delete-local-backup-after-restore --yes",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profile := ""
			if len(args) == 1 {
				profile = args[0]
			}
			return runtime.runPull(cmd.Context(), profile, assumeYes, deleteAfterRestore, deleteLocalBackupAfterRestore, nil)
		},
	}
	command.Flags().BoolVarP(&assumeYes, "yes", "y", false, "confirm local database recreation and restore")
	command.Flags().BoolVar(&deleteAfterRestore, "delete-after-restore", false, "move the snapshot to the Trash after a successful restore")
	command.Flags().BoolVar(&deleteLocalBackupAfterRestore, "delete-local-backup-after-restore", false, "move the local safety backup to the Trash after a successful restore")
	return command
}

func (runtime *Runtime) runPull(ctx context.Context, profile string, assumeYes, deleteAfterRestore, deleteLocalBackupAfterRestore bool, onSafetyBackup func(snapshot.Record)) error {
	env, err := runtime.load(true)
	if err != nil {
		return err
	}
	if profile == "" {
		profile = env.effective.DefaultSource
	}
	if profile == "" {
		return errors.New("source profile is required; configure default_source or pass a profile")
	}
	local, err := runtime.resolveLocal(env)
	if err != nil {
		return err
	}
	engine := runtime.engine(env, profile)
	fmt.Fprintln(runtime.Out, "Checking local database connection...")
	if local.Driver == connection.DriverPostgres && runtime.Clients == nil {
		safetyPrepared, err := runtime.preparePostgresDump(ctx, env.effective, local)
		if err != nil {
			return fmt.Errorf("could not verify the local database; check that its service is running and its configuration is correct before pulling: %w", err)
		}
		engine.SafetyClients = safetyPrepared.Factory
		setPostgresSafetyMetadata(&engine.SafetyMetadata, safetyPrepared)
	} else {
		client, err := engine.Clients(local.Driver)
		if err != nil {
			return fmt.Errorf("local database client is unavailable: %w", err)
		}
		if err := client.Ping(ctx, local); err != nil {
			return fmt.Errorf("could not verify the local database; check that its service is running and its configuration is correct before pulling: %w", err)
		}
	}
	fmt.Fprintln(runtime.Out, "Local database connection verified.")
	source, err := runtime.resolveProfile(env.effective, profile)
	if err != nil {
		return err
	}
	runtime.printPlan("Plan: remote snapshot followed by local safety backup, database recreation, and restore", &source, &local, "")
	ctx, source, closeTunnel, err := runtime.openTunnel(ctx, source)
	if err != nil {
		return err
	}
	defer closeTunnel()
	var safetyBackup snapshot.Record
	if onSafetyBackup != nil || deleteLocalBackupAfterRestore {
		announceSafetyBackup := engine.OnSafetyBackup
		engine.OnSafetyBackup = func(record snapshot.Record) {
			announceSafetyBackup(record)
			safetyBackup = record
			if onSafetyBackup != nil {
				onSafetyBackup(record)
			}
		}
	}
	if source.Driver == connection.DriverPostgres && local.Driver == connection.DriverPostgres && runtime.Clients == nil {
		dumpPrepared, err := runtime.preparePostgresDump(ctx, env.effective, source)
		if err != nil {
			return err
		}
		sourceMetadata := snapshot.Metadata{}
		setPostgresSnapshotMetadata(&sourceMetadata, dumpPrepared)
		restorePrepared, err := runtime.preparePostgresRestore(ctx, env.effective, local, snapshot.Record{Metadata: sourceMetadata})
		if err != nil {
			return err
		}
		engine.DumpClients = dumpPrepared.Factory
		engine.RestoreClients = restorePrepared.Factory
		setPostgresSnapshotMetadata(&engine.Metadata, dumpPrepared)
		runtime.printLocalPostgresCompatibilityWarning(snapshot.Record{Metadata: sourceMetadata}, restorePrepared.Server)
	} else {
		engine.Metadata.ClientVersion = database.DumpClientVersion(ctx, source.Driver)
	}
	record, err := engine.Pull(ctx, source, local, runtime.policy(ctx, assumeYes))
	if err != nil {
		return err
	}
	if deleteAfterRestore {
		destination, err := moveSnapshotToTrash(record)
		if err != nil {
			return fmt.Errorf("local restore completed, but the snapshot could not be moved to Trash: %w", err)
		}
		fmt.Fprintf(runtime.Out, "Snapshot restored and moved to Trash: %s\n", destination)
	} else {
		fmt.Fprintf(runtime.Out, "Snapshot saved and restored: %s\n", record.Path)
	}
	if deleteLocalBackupAfterRestore {
		destination, err := moveSnapshotToTrash(safetyBackup)
		if err != nil {
			return fmt.Errorf("local restore completed, but the local safety backup could not be moved to Trash: %w", err)
		}
		fmt.Fprintf(runtime.Out, "Local safety backup moved to Trash: %s\n", destination)
	}
	return nil
}
