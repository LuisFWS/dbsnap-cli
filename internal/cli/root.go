package cli

import "github.com/spf13/cobra"

// NewRootCommand creates the DBS command tree.
func NewRootCommand(version string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dbs",
		Short: "Database snapshots and safe synchronization",
		RunE: func(cmd *cobra.Command, args []string) error {
			return nil
		},
	}
	cmd.Version = version
	return cmd
}
