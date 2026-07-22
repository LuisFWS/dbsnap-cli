package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/LuisFWS/dbs/internal/database"
	"github.com/spf13/cobra"
)

func newSnapshotCommand(runtime *Runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "snapshot <profile>",
		Short: "Create a snapshot from a global connection profile",
		Args:  cobra.ExactArgs(1),
		RunE:  func(cmd *cobra.Command, args []string) error { return runtime.runSnapshot(cmd.Context(), args[0]) },
	}
}

func (runtime *Runtime) runSnapshot(ctx context.Context, profile string) error {
	if profile == "" {
		return errors.New("source profile is required")
	}
	env, err := runtime.load(false)
	if err != nil {
		return err
	}
	source, err := runtime.resolveProfile(env.effective, profile)
	if err != nil {
		return err
	}
	runtime.printPlan("Plan: read-only remote snapshot", &source, nil, "")
	engine := runtime.engine(env, profile)
	engine.Metadata.ClientVersion = database.DumpClientVersion(ctx, source.Driver)
	record, err := engine.Snapshot(ctx, source)
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Snapshot saved: %s\n", record.Path)
	return nil
}
