package operations

import (
	"context"
	"errors"

	"github.com/LuisFWS/dbs/internal/connection"
	"github.com/LuisFWS/dbs/internal/database"
	"github.com/LuisFWS/dbs/internal/snapshot"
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
		confirmed, err := confirmLocal(policy, "Stop local app/workers, then drop and recreate the detected database and restore this snapshot?")
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("local restore was cancelled")
		}
	}
	if engine.Clients == nil {
		return errors.New("database client factory is required")
	}
	client, err := engine.Clients(destination.Driver)
	if err != nil {
		return err
	}
	return client.Restore(ctx, destination, record.Path, database.RestoreOptions{RecreateDatabase: !options.Remote})
}
