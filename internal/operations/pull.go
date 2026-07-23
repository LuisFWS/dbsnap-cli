package operations

import (
	"context"
	"errors"
	"os"

	"github.com/LuisFWS/dbs/internal/connection"
	"github.com/LuisFWS/dbs/internal/database"
	"github.com/LuisFWS/dbs/internal/snapshot"
)

type ClientFactory func(connection.Driver) (database.Client, error)

type Policy struct {
	Confirm    func(string) (bool, error)
	PromptText func(string) (string, error)
	AssumeYes  bool
}

type Engine struct {
	Clients        ClientFactory
	DumpClients    ClientFactory
	RestoreClients ClientFactory
	Store          snapshot.Store
	Metadata       snapshot.Metadata
}

func (engine Engine) Pull(ctx context.Context, source, local connection.Connection, policy Policy) (snapshot.Record, error) {
	if source.Driver != local.Driver {
		return snapshot.Record{}, errors.New("source and destination database drivers must match")
	}
	record, err := engine.createSnapshot(ctx, source)
	if err != nil {
		return snapshot.Record{}, err
	}
	confirmed, err := confirmLocal(policy, "Stop local app/workers, then drop and recreate the detected database and restore this snapshot?")
	if err != nil {
		return record, err
	}
	if !confirmed {
		return record, errors.New("local restore was cancelled; the snapshot was preserved")
	}
	client, err := engine.restoreClient(local.Driver)
	if err != nil {
		return record, err
	}
	if err := client.Restore(ctx, local, record.Path, database.RestoreOptions{
		RecreateDatabase: true, SourceServerVersion: record.Metadata.ServerVersion,
	}); err != nil {
		return record, err
	}
	return record, nil
}

func (engine Engine) Snapshot(ctx context.Context, source connection.Connection) (snapshot.Record, error) {
	record, err := engine.createSnapshot(ctx, source)
	return record, err
}

func (engine Engine) createSnapshot(ctx context.Context, source connection.Connection) (snapshot.Record, error) {
	clients := engine.DumpClients
	if clients == nil {
		clients = engine.Clients
	}
	if clients == nil {
		return snapshot.Record{}, errors.New("database client factory is required")
	}
	client, err := clients(source.Driver)
	if err != nil {
		return snapshot.Record{}, err
	}
	if engine.Store.Root == "" {
		return snapshot.Record{}, errors.New("snapshot directory is required")
	}
	if err := os.MkdirAll(engine.Store.Root, 0o700); err != nil {
		return snapshot.Record{}, errors.New("could not create the snapshot directory")
	}
	extension := ".sql"
	if source.Driver == connection.DriverPostgres {
		extension = ".dump"
	}
	temporary, err := os.CreateTemp(engine.Store.Root, ".dbs-*"+extension)
	if err != nil {
		return snapshot.Record{}, errors.New("could not allocate a temporary snapshot")
	}
	temporaryPath := temporary.Name()
	if err := temporary.Close(); err != nil {
		return snapshot.Record{}, errors.New("could not close the temporary snapshot")
	}
	if err := os.Remove(temporaryPath); err != nil {
		return snapshot.Record{}, errors.New("could not prepare the temporary snapshot")
	}
	defer os.Remove(temporaryPath)
	if err := client.Dump(ctx, source, temporaryPath); err != nil {
		return snapshot.Record{}, err
	}
	metadata := engine.Metadata
	metadata.Driver = source.Driver
	metadata.Host = source.MaskedHost()
	metadata.Database = source.Database
	record, err := engine.Store.Save(temporaryPath, metadata)
	if err != nil {
		return snapshot.Record{}, err
	}
	return record, nil
}

func (engine Engine) restoreClient(driver connection.Driver) (database.Client, error) {
	clients := engine.RestoreClients
	if clients == nil {
		clients = engine.Clients
	}
	if clients == nil {
		return nil, errors.New("database client factory is required")
	}
	return clients(driver)
}

func confirmLocal(policy Policy, message string) (bool, error) {
	if policy.AssumeYes {
		return true, nil
	}
	if policy.Confirm == nil {
		return false, errors.New("confirmation is required")
	}
	return policy.Confirm(message)
}

func DefaultClientFactory(driver connection.Driver) (database.Client, error) {
	return database.NewClient(driver, database.ExecRunner{})
}
