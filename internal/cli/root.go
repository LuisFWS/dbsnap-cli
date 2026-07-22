package cli

import (
	"context"
	"os"

	"github.com/LuisFWS/dbs/internal/ui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// NewRootCommand creates the DBS command tree.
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
			input, ok := runtime.In.(*os.File)
			if !ok || !term.IsTerminal(int(input.Fd())) {
				return nil
			}
			action, err := ui.Run(runtime.interactiveSummary())
			if err != nil {
				return err
			}
			return runtime.runInteractiveAction(context.Background(), string(action))
		},
	}
	cmd.Version = version
	cmd.SetIn(runtime.In)
	cmd.SetOut(runtime.Out)
	cmd.SetErr(runtime.ErrOut)
	cmd.AddCommand(
		newInitCommand(runtime), newPullCommand(runtime), newSnapshotCommand(runtime),
		newRestoreCommand(runtime), newListCommand(runtime), newConnectionsCommand(runtime),
		newConfigCommand(runtime), newDoctorCommand(runtime),
	)
	return cmd
}
