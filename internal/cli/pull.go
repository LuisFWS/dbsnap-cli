package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/LuisFWS/dbs/internal/database"
	"github.com/spf13/cobra"
)

func newPullCommand(runtime *Runtime) *cobra.Command {
	var assumeYes bool
	command := &cobra.Command{
		Use:   "pull [profile]",
		Short: "Snapshot a remote profile and restore it locally",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profile := ""
			if len(args) == 1 {
				profile = args[0]
			}
			return runtime.runPull(cmd.Context(), profile, assumeYes)
		},
	}
	command.Flags().BoolVarP(&assumeYes, "yes", "y", false, "confirm local database recreation and restore")
	return command
}

func (runtime *Runtime) runPull(ctx context.Context, profile string, assumeYes bool) error {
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
	source, err := runtime.resolveProfile(env.effective, profile)
	if err != nil {
		return err
	}
	local, err := runtime.resolveLocal(env)
	if err != nil {
		return err
	}
	runtime.printPlan("Plan: remote snapshot followed by local database recreation and restore", &source, &local, "")
	engine := runtime.engine(env, profile)
	engine.Metadata.ClientVersion = database.DumpClientVersion(ctx, source.Driver)
	record, err := engine.Pull(ctx, source, local, runtime.policy(assumeYes))
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Snapshot saved and restored: %s\n", record.Path)
	return nil
}
