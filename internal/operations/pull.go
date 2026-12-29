package operations

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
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
	SafetyClients  ClientFactory
	Store          snapshot.Store
	Metadata       snapshot.Metadata
	SafetyMetadata snapshot.Metadata
	OnSafetyBackup func(snapshot.Record)
}

func (engine Engine) Pull(ctx context.Context, source, local connection.Connection, policy Policy) (snapshot.Record, error) {
	if source.Driver != local.Driver {
		return snapshot.Record{}, errors.New("source and destination database drivers must match")
	}
	record, err := engine.createSnapshot(ctx, source)
	if err != nil {
		return snapshot.Record{}, err
	}
	confirmed, err := confirmLocal(policy, "Create a safety backup, then stop local app/workers, recreate the detected database, and restore this snapshot?")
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
	safetyClient, err := engine.safetyClient(local.Driver)
	if err != nil {
		return record, err
	}
	safety, err := engine.createSafetySnapshot(ctx, local, safetyClient)
	if err != nil {
		return record, fmt.Errorf("local database was not changed because its safety backup failed: %w", err)
	}
	if err := client.Restore(ctx, local, record.Path, database.RestoreOptions{
		RecreateDatabase: true, SourceServerVersion: record.Metadata.ServerVersion,
	}); err != nil {
		return record, engine.recoverLocal(ctx, safetyClient, local, safety, err)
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
	return engine.createSnapshotWithClient(ctx, source, client, engine.Metadata)
}

func (engine Engine) createSnapshotWithClient(ctx context.Context, source connection.Connection, client database.Client, metadata snapshot.Metadata) (snapshot.Record, error) {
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
	metadata.Driver = source.Driver
	metadata.Host = source.MaskedHost()
	metadata.Database = source.Database
	record, err := engine.Store.Save(temporaryPath, metadata)
	if err != nil {
		return snapshot.Record{}, err
	}
	return record, nil
}

func (engine Engine) createSafetySnapshot(ctx context.Context, local connection.Connection, client database.Client) (snapshot.Record, error) {
	metadata := engine.SafetyMetadata
	if metadata.Project == "" {
		metadata.Project = engine.Metadata.Project
	}
	if metadata.Profile == "" {
		metadata.Profile = "local-before-restore"
	}
	record, err := engine.createSnapshotWithClient(ctx, local, client, metadata)
	if err != nil {
		return snapshot.Record{}, err
	}
	if engine.OnSafetyBackup != nil {
		engine.OnSafetyBackup(record)
	}
	return record, nil
}

func (engine Engine) recoverLocal(ctx context.Context, client database.Client, local connection.Connection, safety snapshot.Record, restoreErr error) error {
	// An interrupted restore leaves the database incomplete; recovery must still run.
	recoveryErr := client.Restore(context.WithoutCancel(ctx), local, safety.Path, database.RestoreOptions{
		RecreateDatabase: true, SourceServerVersion: safety.Metadata.ServerVersion,
	})
	if recoveryErr != nil {
		return fmt.Errorf("restore failed and automatic recovery also failed; safety snapshot preserved at %s: restore error: %v; recovery error: %w", safety.Path, restoreErr, recoveryErr)
	}
	return fmt.Errorf("restore failed; the previous local database was recovered automatically from %s: %w", safety.Path, restoreErr)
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

func (engine Engine) safetyClient(driver connection.Driver) (database.Client, error) {
	if engine.SafetyClients != nil {
		return engine.SafetyClients(driver)
	}
	return engine.restoreClient(driver)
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
