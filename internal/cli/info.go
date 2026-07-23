package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/LuisFWS/dbs/internal/operations"
	"github.com/LuisFWS/dbs/internal/snapshot"
	"github.com/LuisFWS/dbs/internal/ui"
	"github.com/spf13/cobra"
)

func newListCommand(runtime *Runtime) *cobra.Command {
	var projectIDValue string
	command := &cobra.Command{Use: "list", Short: "List available snapshots", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runList(projectIDValue) }}
	command.Flags().StringVar(&projectIDValue, "project", "", "project ID (inferred from the current directory when possible)")
	return command
}

func (runtime *Runtime) runList(requestedProject string) error {
	env, err := runtime.load(false)
	if err != nil {
		return err
	}
	projectIDValue := requestedProject
	if requestedProject != "" {
		env, err = runtime.environmentForProject(requestedProject)
		if err != nil {
			return err
		}
	} else if env.effective.ProjectID != "" {
		projectIDValue = env.effective.ProjectID
	}
	records, err := env.store.List()
	if err != nil {
		return err
	}
	filtered := records[:0]
	for _, record := range records {
		if projectIDValue == "" || record.Metadata.Project == projectIDValue {
			filtered = append(filtered, record)
		}
	}
	records = filtered
	sortSnapshotsNewestFirst(records)
	projectLabel := projectIDValue
	if projectLabel == "" {
		projectLabel = "all projects"
	}
	fmt.Fprintf(runtime.Out, "%s\n", ui.RenderSectionTitle("Snapshots · "+projectLabel))
	if len(records) == 0 {
		fmt.Fprintln(runtime.Out, "No snapshots found.")
		return nil
	}
	fmt.Fprintf(runtime.Out, "%d %s found\n\n", len(records), pluralize("snapshot", len(records)))
	for index, record := range records {
		if index > 0 {
			fmt.Fprintln(runtime.Out)
		}
		printSnapshotRecord(runtime, record)
	}
	return nil
}

func sortSnapshotsNewestFirst(records []snapshot.Record) {
	sort.SliceStable(records, func(left, right int) bool {
		leftCreated := records[left].Metadata.CreatedAt
		rightCreated := records[right].Metadata.CreatedAt
		if leftCreated.Equal(rightCreated) {
			return records[left].Path > records[right].Path
		}
		return leftCreated.After(rightCreated)
	})
}

func printSnapshotRecord(runtime *Runtime, record snapshot.Record) {
	name := strings.TrimSuffix(filepath.Base(record.Path), filepath.Ext(record.Path))
	fmt.Fprintln(runtime.Out, ui.RenderListItem(name))
	fmt.Fprintln(runtime.Out, ui.RenderField("Created", record.Metadata.CreatedAt.Local().Format("02/01/2006 15:04:05")))
	if record.Metadata.Project != "" {
		fmt.Fprintln(runtime.Out, ui.RenderField("Project", record.Metadata.Project))
	}
	if record.Metadata.Profile != "" {
		fmt.Fprintln(runtime.Out, ui.RenderField("Connection", record.Metadata.Profile))
	}
	fmt.Fprintln(runtime.Out, ui.RenderField("Database", record.Metadata.Database))
	fmt.Fprintln(runtime.Out, ui.RenderField("Driver", strings.ToUpper(string(record.Metadata.Driver))))
	fmt.Fprintln(runtime.Out, ui.RenderField("Size", humanizeBytes(record.Metadata.Size)))
	fmt.Fprintln(runtime.Out, ui.RenderField("File", abbreviateHome(record.Path)))
	fmt.Fprintln(runtime.Out, ui.RenderCommandField("Restore", "dbs restore "+shellArgument(record.Path)))
}

func humanizeBytes(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	units := []string{"KB", "MB", "GB", "TB"}
	for _, unit := range units {
		value /= 1024
		if value < 1024 || unit == units[len(units)-1] {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%d B", size)
}

func abbreviateHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	prefix := home + string(filepath.Separator)
	if strings.HasPrefix(path, prefix) {
		return "~/" + strings.TrimPrefix(path, prefix)
	}
	return path
}

func pluralize(word string, count int) string {
	if count == 1 {
		return word
	}
	return word + "s"
}

func newConfigCommand(runtime *Runtime) *cobra.Command {
	command := &cobra.Command{Use: "config", Short: "Inspect and update DBS configuration"}
	command.AddCommand(&cobra.Command{Use: "show", Short: "Show effective configuration with secrets masked", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConfigShow() }})
	var projectIDValue string
	setCommand := &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a supported global or project configuration value",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runConfigSet(args[0], args[1], projectIDValue)
		},
	}
	setCommand.Flags().StringVar(&projectIDValue, "project", "", "project ID for default-source")
	command.AddCommand(setCommand)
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
	if env.effective.ProjectID != "" {
		fmt.Fprintf(runtime.Out, "connections: %s\n", strings.Join(sortedProfileNames(env.effective.Connections), ", "))
	} else {
		fmt.Fprintln(runtime.Out, "connections: select a project with --project where supported")
	}
	projectNames := sortedProjectNames(env.effective.Global.Projects)
	fmt.Fprintf(runtime.Out, "projects: %s\n", strings.Join(projectNames, ", "))
	if len(env.effective.Global.LegacyConnections) > 0 {
		fmt.Fprintf(runtime.Out, "unassigned_connections: %s\n", strings.Join(sortedProfileNames(env.effective.Global.LegacyConnections), ", "))
	}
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
	for _, projectIDValue := range sortedProjectNames(env.effective.Global.Projects) {
		projectEffective := env.effective
		projectEffective.ProjectID = projectIDValue
		projectEffective.Connections = env.effective.Global.ConnectionsForProject(projectIDValue)
		for _, name := range sortedProfileNames(projectEffective.Connections) {
			if _, err := runtime.resolveProfile(projectEffective, name); err != nil {
				fmt.Fprintf(runtime.Out, "Profile %s/%s: unavailable (%v)\n", projectIDValue, name, err)
			} else {
				fmt.Fprintf(runtime.Out, "Profile %s/%s: ok\n", projectIDValue, name)
			}
		}
	}
	for _, name := range sortedProfileNames(env.effective.Global.LegacyConnections) {
		fmt.Fprintf(runtime.Out, "Profile (unassigned)/%s: assign it to a project\n", name)
	}
	return nil
}

func ready(value bool) string {
	if value {
		return "ok"
	}
	return "missing"
}
