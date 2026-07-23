package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/LuisFWS/dbs/internal/connection"
	"github.com/LuisFWS/dbs/internal/operations"
	"github.com/spf13/cobra"
)

func newRestoreCommand(runtime *Runtime) *cobra.Command {
	var toProfile string
	var projectIDValue string
	var assumeYes bool
	command := &cobra.Command{
		Use:   "restore <snapshot>",
		Short: "Restore a snapshot to a local or explicit remote destination",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runRestore(cmd.Context(), args[0], toProfile, projectIDValue, assumeYes)
		},
	}
	command.Flags().StringVar(&toProfile, "to", "", "explicit remote destination profile")
	command.Flags().StringVar(&projectIDValue, "project", "", "project ID for an explicit remote destination")
	command.Flags().BoolVarP(&assumeYes, "yes", "y", false, "confirm local database recreation and restore (never bypasses remote gates)")
	return command
}

func (runtime *Runtime) runRestore(ctx context.Context, value, toProfile, requestedProject string, assumeYes bool) error {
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
	title := "Plan: destructive local restore (recreates the destination database)"
	if remote {
		title = "Plan: DESTRUCTIVE REMOTE RESTORE"
	}
	runtime.printPlan(title, nil, &destinationConnection, path)
	engine := runtime.engine(env, "")
	if err := engine.Restore(ctx, path, destinationConnection, operations.RestoreOptions{Remote: remote, ToProfile: toProfile}, runtime.policy(assumeYes)); err != nil {
		return err
	}
	fmt.Fprintln(runtime.Out, "Restore completed")
	return nil
}
