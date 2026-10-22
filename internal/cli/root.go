package cli

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/spf13/cobra"
)

// NewRootCommand creates the DBSnap CLI command tree.
func NewRootCommand(version string) *cobra.Command {
	return newRootCommand(version, NewRuntime(os.Stdin, os.Stdout, os.Stderr))
}

func newRootCommand(version string, runtime *Runtime) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "dbs",
		Short:        "Database snapshots and safe synchronization",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !runtime.hasInteractiveInput() {
				return nil
			}
			firstMenu := true
			for {
				var action ui.Action
				var err error
				if firstMenu {
					action, err = ui.Run(runtime.interactiveSummary(), runtime.interactiveNeedsConfiguration())
					firstMenu = false
				} else {
					action, err = ui.RunCompact(runtime.interactiveProjectName(), runtime.interactiveNeedsConfiguration())
				}
				if err != nil {
					return err
				}
				if action == "" {
					return nil
				}
				if err := runtime.runInteractiveAction(cmd.Context(), string(action)); errors.Is(err, errInteractiveExit) || errors.Is(err, context.Canceled) {
					return nil
				} else if err != nil {
					fmt.Fprintln(runtime.ErrOut, ui.ErrorMessage(err.Error()))
					fmt.Fprintln(runtime.ErrOut)
				}
			}
		},
	}
	cmd.Version = version
	cmd.SetIn(runtime.In)
	cmd.SetOut(runtime.Out)
	cmd.SetErr(runtime.ErrOut)
	cmd.AddCommand(
		newInitCommand(runtime), newPullCommand(runtime), newSnapshotCommand(runtime),
		newRestoreCommand(runtime), newListCommand(runtime), newDeleteCommand(runtime), newConnectionsCommand(runtime),
		newRunCommand(runtime), newCommandsCommand(runtime), newConfigCommand(runtime), newOpenCommand(runtime), newDoctorCommand(runtime),
	)
	return cmd
}
