package operations

import (
	"context"
	"errors"
	"fmt"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
)

type RestoreOptions struct {
	Remote    bool
	ToProfile string
}

func (engine Engine) Restore(ctx context.Context, path string, destination connection.Connection, options RestoreOptions, policy Policy) error {
	record, err := snapshot.Load(path)
	if err != nil {
		return err
	}
	if record.Metadata.Driver != destination.Driver {
		return errors.New("snapshot and destination database drivers do not match")
	}
	if options.Remote {
		if options.ToProfile == "" {
			return errors.New("remote restore requires an explicit --to profile")
		}
		if policy.Confirm == nil || policy.PromptText == nil {
			return errors.New("remote restore requires confirmation and typed database name")
		}
		confirmed, err := policy.Confirm("Restore this snapshot to the remote database?")
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("remote restore was cancelled")
		}
		typed, err := policy.PromptText("Type the exact destination database name")
		if err != nil {
			return err
		}
		if typed != destination.Database {
			return errors.New("typed database name does not match the remote destination")
		}
	} else {
		confirmed, err := confirmLocal(policy, "Create a safety backup, then stop local app/workers, recreate the detected database, and restore this snapshot?")
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("local restore was cancelled")
		}
	}
	client, err := engine.restoreClient(destination.Driver)
	if err != nil {
		return err
	}
	if options.Remote {
		return client.Restore(ctx, destination, record.Path, database.RestoreOptions{
			RecreateDatabase: false, SourceServerVersion: record.Metadata.ServerVersion,
		})
	}
	safetyClient, err := engine.safetyClient(destination.Driver)
	if err != nil {
		return err
	}
	safety, err := engine.createSafetySnapshot(ctx, destination, safetyClient)
	if err != nil {
		return fmt.Errorf("local database was not changed because its safety backup failed: %w", err)
	}
	if err := client.Restore(ctx, destination, record.Path, database.RestoreOptions{
		RecreateDatabase: !options.Remote, SourceServerVersion: record.Metadata.ServerVersion,
	}); err != nil {
		return engine.recoverLocal(ctx, safetyClient, destination, safety, err)
	}
	return nil
}
