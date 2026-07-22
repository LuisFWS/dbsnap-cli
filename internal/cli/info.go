package cli

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/LuisFWS/dbs/internal/operations"
	"github.com/spf13/cobra"
)

func newListCommand(runtime *Runtime) *cobra.Command {
	return &cobra.Command{Use: "list", Short: "List available snapshots", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runList() }}
}

func (runtime *Runtime) runList() error {
	env, err := runtime.load(false)
	if err != nil {
		return err
	}
	records, err := env.store.List()
	if err != nil {
		return err
	}
	if len(records) == 0 {
		fmt.Fprintln(runtime.Out, "No snapshots found")
		return nil
	}
	for _, record := range records {
		fmt.Fprintf(runtime.Out, "%s  %s  %s  %d bytes\n", record.Metadata.CreatedAt.Format("2006-01-02 15:04:05Z"), record.Metadata.Driver, record.Path, record.Metadata.Size)
	}
	return nil
}

func newConnectionsCommand(runtime *Runtime) *cobra.Command {
	return &cobra.Command{Use: "connections", Short: "Show resolved global connections with secrets masked", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConnections() }}
}

func (runtime *Runtime) runConnections() error {
	env, err := runtime.load(false)
	if err != nil {
		return err
	}
	names := sortedProfileNames(env.effective.Global)
	if len(names) == 0 {
		fmt.Fprintln(runtime.Out, "No global connection profiles configured")
		return nil
	}
	for _, name := range names {
		resolved, err := runtime.resolveProfile(env.effective, name)
		if err != nil {
			fmt.Fprintf(runtime.Out, "%s: unavailable (%v)\n", name, err)
			continue
		}
		fmt.Fprintf(runtime.Out, "%s: %s://%s/%s\n", name, resolved.Driver, resolved.MaskedHost(), resolved.Database)
	}
	return nil
}

func newConfigCommand(runtime *Runtime) *cobra.Command {
	command := &cobra.Command{Use: "config", Short: "Inspect DBS configuration"}
	command.AddCommand(&cobra.Command{Use: "show", Short: "Show effective configuration with secrets masked", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConfigShow() }})
	return command
}

func (runtime *Runtime) runConfigShow() error {
	env, err := runtime.load(false)
	if err != nil {
		return err
	}
	path, err := config.GlobalPath()
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "global_config: %s\nsnapshots_dir: %s\n", path, env.store.Root)
	if env.effective.ProjectID != "" {
		fmt.Fprintf(runtime.Out, "project: %s\n", env.effective.ProjectID)
	}
	if env.effective.DefaultSource != "" {
		fmt.Fprintf(runtime.Out, "default_source: %s\n", env.effective.DefaultSource)
	}
	fmt.Fprintf(runtime.Out, "connections: %s\n", strings.Join(sortedProfileNames(env.effective.Global), ", "))
	projectNames := make([]string, 0, len(env.effective.Global.Projects))
	for name := range env.effective.Global.Projects {
		projectNames = append(projectNames, name)
	}
	sort.Strings(projectNames)
	fmt.Fprintf(runtime.Out, "projects: %s\n", strings.Join(projectNames, ", "))
	return nil
}

func newDoctorCommand(runtime *Runtime) *cobra.Command {
	return &cobra.Command{Use: "doctor", Short: "Validate database clients and DBS configuration", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runDoctor() }}
}

func (runtime *Runtime) runDoctor() error {
	lookup := runtime.LookPath
	if lookup == nil {
		lookup = exec.LookPath
	}
	report := operations.Doctor(lookup)
	fmt.Fprintf(runtime.Out, "PostgreSQL clients: %s\nMySQL/MariaDB clients: %s\n1Password CLI: %s\n", ready(report.PostgresReady), ready(report.MySQLReady), ready(report.OnePasswordReady))
	if len(report.Missing) > 0 {
		fmt.Fprintf(runtime.Out, "Missing: %s\n", strings.Join(report.Missing, ", "))
	}

	path, err := config.GlobalPath()
	if err != nil {
		return err
	}
	info, statErr := os.Stat(path)
	switch {
	case statErr == nil:
		if info.Mode().Perm() != 0o600 {
			fmt.Fprintf(runtime.Out, "Global config permissions: unsafe (%04o, expected 0600)\n", info.Mode().Perm())
		} else {
			fmt.Fprintln(runtime.Out, "Global config permissions: ok")
		}
	case os.IsNotExist(statErr):
		fmt.Fprintln(runtime.Out, "Global config: not created yet")
	default:
		return fmt.Errorf("could not inspect global configuration: %w", statErr)
	}
	env, err := runtime.load(false)
	if err != nil {
		return err
	}
	for _, name := range sortedProfileNames(env.effective.Global) {
		if _, err := runtime.resolveProfile(env.effective, name); err != nil {
			fmt.Fprintf(runtime.Out, "Profile %s: unavailable (%v)\n", name, err)
		} else {
			fmt.Fprintf(runtime.Out, "Profile %s: ok\n", name)
		}
	}
	return nil
}

func ready(value bool) string {
	if value {
		return "ok"
	}
	return "missing"
}
