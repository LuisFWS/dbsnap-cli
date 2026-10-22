package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/database"
	"github.com/LuisFWS/dbsnap-cli/internal/operations"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/spf13/cobra"
)

func newListCommand(runtime *Runtime) *cobra.Command {
	var projectIDValue string
	command := &cobra.Command{Use: "list", Short: "List available snapshots", Example: "  dbs list\n  dbs list --project my-app", Args: cobra.NoArgs,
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
	if record.Metadata.ServerVersion != "" {
		fmt.Fprintln(runtime.Out, ui.RenderField("Server", record.Metadata.ServerVersion))
	}
	if record.Metadata.ClientVersion != "" {
		fmt.Fprintln(runtime.Out, ui.RenderField("Dump client", record.Metadata.ClientVersion))
	}
	if record.Metadata.ClientPath != "" {
		fmt.Fprintln(runtime.Out, ui.RenderField("Dump path", record.Metadata.ClientPath))
	}
	fmt.Fprintln(runtime.Out, ui.RenderField("Size", humanizeBytes(record.Metadata.Size)))
	fmt.Fprintln(runtime.Out, ui.RenderField("File", abbreviateHome(record.Path)))
	fmt.Fprintln(runtime.Out, ui.RenderCommandField("Restore", "dbs restore "+shellArgument(record.Path)+" --yes"))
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
	command := &cobra.Command{Use: "config", Short: "Inspect and update DBSnap CLI configuration", Example: "  dbs config show\n  dbs config set snapshots-dir ~/BACKUPS_DB",
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.hasInteractiveInput() {
				return runtime.interactiveConfigLoop()
			}
			return cmd.Help()
		}}
	command.AddCommand(&cobra.Command{Use: "show", Short: "Show effective configuration with secrets masked", Example: "  dbs config show", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConfigShow() }})
	open := newOpenConfigCommand(runtime)
	open.Use = "open"
	open.Example = "  dbs config open\n  dbs config open --app zed"
	command.AddCommand(open)
	var projectIDValue string
	setCommand := &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a supported global or project configuration value",
		Example: `  dbs config set snapshots-dir ~/BACKUPS_DB
  dbs config set default-source production
  dbs config set default-source production --project my-app`,
		Args: cobra.ExactArgs(2),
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
	fmt.Fprintf(runtime.Out, "apps.config: %s\napps.database: %s\n", configApp(env.effective.Global.Apps.Config), databaseApp(env.effective.Global.Apps.Database))
	if len(env.effective.Global.Clients.Postgres.BinDirs) > 0 {
		fmt.Fprintf(runtime.Out, "postgres_bin_dirs: %s\n", strings.Join(env.effective.Global.Clients.Postgres.BinDirs, string(os.PathListSeparator)))
	} else {
		fmt.Fprintln(runtime.Out, "postgres_bin_dirs: auto")
	}
	mode, modeErr := postgresToolsMode(env.effective.Global.Clients.Postgres.Mode)
	if modeErr != nil {
		mode = "invalid"
	}
	fmt.Fprintf(runtime.Out, "postgres_tools_mode: %s\n", mode)
	fmt.Fprintf(runtime.Out, "postgres_docker_image: %s\n", postgresDockerImagePattern(env.effective.Global.Clients.Postgres.DockerImage))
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
	if len(env.effective.Commands) > 0 {
		commands := make([]string, 0, len(env.effective.Commands))
		for _, name := range sortedCommandNames(env.effective.Commands) {
			commands = append(commands, fmt.Sprintf("%s (%s)", name, commandScopeLabel(commandOrigin(env, name))))
		}
		fmt.Fprintf(runtime.Out, "commands: %s\n", strings.Join(commands, ", "))
	}
	projectNames := sortedProjectNames(env.effective.Global.Projects)
	fmt.Fprintf(runtime.Out, "projects: %s\n", strings.Join(projectNames, ", "))
	if len(env.effective.Global.LegacyConnections) > 0 {
		fmt.Fprintf(runtime.Out, "unassigned_connections: %s\n", strings.Join(sortedProfileNames(env.effective.Global.LegacyConnections), ", "))
	}
	return nil
}

func newDoctorCommand(runtime *Runtime) *cobra.Command {
	return &cobra.Command{Use: "doctor", Short: "Validate database clients and DBSnap CLI configuration", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runDoctor(cmd.Context()) }}
}

func (runtime *Runtime) runDoctor(ctx context.Context) error {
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
	toolchains, discoveryErr := database.DiscoverPostgresToolchains(ctx, env.effective.Global.Clients.Postgres.BinDirs)
	toolsMode, toolsModeErr := postgresToolsMode(env.effective.Global.Clients.Postgres.Mode)
	if toolsModeErr != nil {
		fmt.Fprintf(runtime.Out, "PostgreSQL tools mode: invalid (%v)\n", toolsModeErr)
	} else {
		fmt.Fprintf(runtime.Out, "PostgreSQL tools mode: %s\n", toolsMode)
	}
	if discoveryErr != nil {
		fmt.Fprintf(runtime.Out, "PostgreSQL installations: unavailable (%v)\n", discoveryErr)
	} else {
		fmt.Fprintln(runtime.Out, "PostgreSQL installations:")
		for _, toolchain := range toolchains {
			configured := ""
			if toolchain.Configured {
				configured = " (configured)"
			}
			fmt.Fprintf(runtime.Out, "  PostgreSQL %d%s\n    directory: %s\n    version: %s\n", toolchain.Major, configured, toolchain.BinDir, toolchain.Version)
		}
		if selected, lookupErr := lookup("pg_dump"); lookupErr == nil {
			fmt.Fprintf(runtime.Out, "PATH default pg_dump: %s\n", selected)
		}
		fmt.Fprintln(runtime.Out, "DBSnap CLI selection: dump/archive major on host, with Docker fallback when needed")
	}
	if dockerPath, dockerErr := exec.LookPath("docker"); dockerErr == nil {
		fmt.Fprintf(runtime.Out, "PostgreSQL Docker fallback: available (%s, image pattern %s)\n", dockerPath, postgresDockerImagePattern(env.effective.Global.Clients.Postgres.DockerImage))
	} else {
		fmt.Fprintln(runtime.Out, "PostgreSQL Docker fallback: unavailable")
	}
	for _, projectIDValue := range sortedProjectNames(env.effective.Global.Projects) {
		projectEnv, err := runtime.environmentForProject(projectIDValue)
		if err != nil {
			fmt.Fprintf(runtime.Out, "Project %s: unavailable (%v)\n", projectIDValue, err)
			continue
		}
		for _, name := range sortedProfileNames(projectEnv.effective.Connections) {
			if _, err := runtime.resolveProfile(projectEnv.effective, name); err != nil {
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
