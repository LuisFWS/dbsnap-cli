package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/LuisFWS/dbs/internal/database"
	"github.com/spf13/cobra"
)

func newSnapshotCommand(runtime *Runtime) *cobra.Command {
	var projectIDValue string
	command := &cobra.Command{
		Use:   "snapshot [profile]",
		Short: "Create a snapshot from a project connection profile",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profile := ""
			if len(args) == 1 {
				profile = args[0]
			}
			return runtime.runSnapshot(cmd.Context(), profile, projectIDValue)
		},
	}
	command.Flags().StringVar(&projectIDValue, "project", "", "project ID (inferred from the current directory when possible)")
	return command
}

func (runtime *Runtime) runSnapshot(ctx context.Context, profile, requestedProject string) error {
	env, err := runtime.load(false)
	if err != nil {
		return err
	}
	if _, err := selectProject(&env, requestedProject); err != nil {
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
	engine := runtime.engine(env, profile)
	engine.Metadata.ClientVersion = database.DumpClientVersion(ctx, source.Driver)
	record, err := engine.Snapshot(ctx, source)
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Snapshot saved: %s\n", record.Path)
	return nil
}
