package cli

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/spf13/cobra"
)

var connectionNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

const (
	connectionScopeProject       = "project"
	connectionScopeGlobalProject = "project-global"
)

func newConnectionsCommand(runtime *Runtime) *cobra.Command {
	var projectIDValue string
	command := &cobra.Command{
		Use:   "connections",
		Short: "Manage project connection profiles",
		Example: `  dbs connections list
  dbs connections list --project my-app
  dbs connections add production
  dbs connections add staging --scope project
  dbs connections test production`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.hasInteractiveInput() && !cmd.Flags().Changed("project") {
				return runtime.interactiveConnections()
			}
			return runtime.runConnections(projectIDValue)
		},
	}
	command.PersistentFlags().StringVar(&projectIDValue, "project", "", "project ID (inferred from the current directory when possible)")
	command.AddCommand(&cobra.Command{
		Use: "list", Short: "List configured connection profiles by project without resolving secrets", Example: "  dbs connections list --project my-app", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConnections(projectIDValue) },
	})
	var addScope string
	var addSSH connectionSSHOptions
	add := &cobra.Command{
		Use: "add <name>", Short: "Add a connection profile to a project", Example: "  dbs connections add production\n  dbs connections add staging --scope project\n  dbs connections add production --ssh-host bastion --ssh-user deploy", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runConnectionAddScoped(args[0], projectIDValue, addScope, addSSH)
		},
	}
	add.Flags().StringVar(&addScope, "scope", connectionScopeGlobalProject, "storage scope: project or project-global")
	addSSHFlags(add, &addSSH, false)
	command.AddCommand(add)
	var editScope string
	var editSSH connectionSSHOptions
	edit := &cobra.Command{
		Use: "edit <name>", Short: "Replace a project connection profile value", Example: "  dbs connections edit production\n  dbs connections edit staging --scope project\n  dbs connections edit production --ssh-host my-ssh-alias\n  dbs connections edit production --no-ssh", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runConnectionEditScoped(args[0], projectIDValue, editScope, editSSH)
		},
	}
	edit.Flags().StringVar(&editScope, "scope", connectionScopeGlobalProject, "storage scope: project or project-global")
	addSSHFlags(edit, &editSSH, true)
	command.AddCommand(edit)
	var assumeYes bool
	var removeScope string
	remove := &cobra.Command{
		Use: "remove <name>", Short: "Remove a connection profile from a project", Example: "  dbs connections remove production\n  dbs connections remove staging --scope project --yes", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runConnectionRemoveScoped(args[0], projectIDValue, removeScope, assumeYes)
		},
	}
	remove.Flags().BoolVarP(&assumeYes, "yes", "y", false, "remove without confirmation")
	remove.Flags().StringVar(&removeScope, "scope", connectionScopeGlobalProject, "storage scope: project or project-global")
	command.AddCommand(remove)
	command.AddCommand(&cobra.Command{
		Use: "test <name>", Short: "Resolve and validate a project profile without connecting to the database", Example: "  dbs connections test production\n  dbs connections test production --project my-app", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runConnectionTest(args[0], projectIDValue)
		},
	})
	return command
}

func (runtime *Runtime) runConnections(projectFilter string) error {
	global, _, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	if projectFilter != "" {
		if err := validateProjectID(projectFilter); err != nil {
			return err
		}
		if _, exists := global.Projects[projectFilter]; !exists {
			return fmt.Errorf("project %q was not found", projectFilter)
		}
	}

	writer := tabwriter.NewWriter(runtime.Out, 0, 4, 2, ' ', 0)
	rows := 0
	projectNames := sortedProjectNames(global.Projects)
	if projectFilter == "" {
		if env, err := runtime.load(false); err == nil && env.effective.ProjectID != "" {
			projectNames = prioritizeName(projectNames, env.effective.ProjectID)
		}
	}
	for _, projectIDValue := range projectNames {
		if projectFilter != "" && projectIDValue != projectFilter {
			continue
		}
		env, envErr := runtime.environmentForProject(projectIDValue)
		if envErr != nil {
			if projectFilter != "" {
				return envErr
			}
			fmt.Fprintf(runtime.ErrOut, "Project %s: unavailable (%v)\n", projectIDValue, envErr)
			continue
		}
		projectEntry := global.Projects[projectIDValue]
		for _, name := range sortedProfileNames(env.effective.Connections) {
			origin, assigned := connectionOrigin(env, name)
			if !assigned && projectFilter == "" {
				continue
			}
			source := "legacy global"
			if assigned {
				source = connectionScopeLabel(origin)
			}
			if rows == 0 {
				fmt.Fprintln(writer, "PROJECT\tCONNECTION\tSOURCE\tDRIVER\tHOST\tDATABASE\tDEFAULT\tTRANSPORT")
			}
			printConnectionRow(writer, projectIDValue, name, source, env.effective.Connections[name], name == projectEntry.DefaultSource)
			rows++
		}
	}
	if projectFilter == "" {
		for _, name := range sortedProfileNames(global.LegacyConnections) {
			if rows == 0 {
				fmt.Fprintln(writer, "PROJECT\tCONNECTION\tSOURCE\tDRIVER\tHOST\tDATABASE\tDEFAULT\tTRANSPORT")
			}
			printConnectionRow(writer, "(unassigned)", name, "legacy global", global.LegacyConnections[name], false)
			rows++
		}
	}
	if err := writer.Flush(); err != nil {
		return errors.New("could not display connection profiles")
	}
	if rows == 0 {
		if projectFilter == "" {
			fmt.Fprintln(runtime.Out, "No project connection profiles configured")
		} else {
			fmt.Fprintf(runtime.Out, "No connection profiles configured for project %s\n", projectFilter)
		}
	}
	return nil
}

func printConnectionRow(writer *tabwriter.Writer, projectIDValue, name, source string, profile config.ConnectionProfile, isDefault bool) {
	value := strings.TrimSpace(profile.URL)
	defaultValue := ""
	if isDefault {
		defaultValue = "yes"
	}
	transport := "direct"
	if profile.SSH != nil {
		transport = "ssh"
	}
	if strings.HasPrefix(value, "op://") {
		fmt.Fprintf(writer, "%s\t%s\t%s\t1Password\t-\t-\t%s\t%s\n", projectIDValue, name, source, defaultValue, transport)
		return
	}
	resolved, err := connection.Parse(value)
	if err != nil {
		fmt.Fprintf(writer, "%s\t%s\t%s\tinvalid\t-\t-\t%s\t%s\n", projectIDValue, name, source, defaultValue, transport)
		return
	}
	host := resolved.MaskedHost()
	if resolved.Port != "" {
		host += ":" + resolved.Port
	}
	fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", projectIDValue, name, source, resolved.Driver, host, resolved.Database, defaultValue, transport)
}

func (runtime *Runtime) runConnectionAddScoped(name, requestedProject, scope string, sshOptions ...connectionSSHOptions) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	projectIDValue, err := runtime.connectionProjectID(requestedProject)
	if err != nil {
		return err
	}
	connections, defaultSource, save, err := runtime.connectionScope(requestedProject, scope)
	if err != nil {
		return err
	}
	if _, exists := connections[name]; exists {
		return fmt.Errorf("connection profile %q already exists in project %q; use connections edit", name, projectIDValue)
	}
	profile := config.ConnectionProfile{}
	if len(sshOptions) > 0 {
		profile, err = applyConnectionSSH(profile, sshOptions[0])
		if err != nil {
			return err
		}
	}
	runtime.printProjectConnectionWarning(scope)
	prompt := "Connection URL or op:// reference"
	if scope == connectionScopeProject {
		prompt = "1Password op:// reference"
	}
	value, err := runtime.promptSensitive(prompt)
	if err != nil {
		return err
	}
	if err := validateStoredConnection(value); err != nil {
		return err
	}
	if connections == nil {
		connections = make(map[string]config.ConnectionProfile)
	}
	profile.URL = value
	connections[name] = profile
	becameDefault := defaultSource == ""
	if becameDefault {
		defaultSource = name
	}
	if err := save(connections, defaultSource); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Connection profile %s/%s saved in %s", projectIDValue, name, connectionScopeLabel(scope))
	if becameDefault {
		fmt.Fprint(runtime.Out, " and set as the project default")
	}
	fmt.Fprintln(runtime.Out)
	return nil
}

func (runtime *Runtime) runConnectionEditScoped(name, requestedProject, scope string, sshOptions ...connectionSSHOptions) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	projectIDValue, err := runtime.connectionProjectID(requestedProject)
	if err != nil {
		return err
	}
	connections, defaultSource, save, err := runtime.connectionScope(requestedProject, scope)
	if err != nil {
		return err
	}
	if _, exists := connections[name]; !exists {
		return fmt.Errorf("connection profile %q was not found in project %q", name, projectIDValue)
	}
	profile := connections[name]
	if len(sshOptions) > 0 {
		profile, err = applyConnectionSSH(profile, sshOptions[0])
		if err != nil {
			return err
		}
	}
	runtime.printProjectConnectionWarning(scope)
	prompt := "New connection URL or op:// reference (empty: keep current)"
	if scope == connectionScopeProject {
		prompt = "New 1Password op:// reference (empty: keep current)"
	}
	value, err := runtime.promptSensitive(prompt)
	if err != nil {
		return err
	}
	if value == "" {
		value = profile.URL
	}
	if err := validateStoredConnection(value); err != nil {
		return err
	}
	profile.URL = value
	connections[name] = profile
	if err := save(connections, defaultSource); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Connection profile %s/%s updated in %s\n", projectIDValue, name, connectionScopeLabel(scope))
	return nil
}

func (runtime *Runtime) runConnectionRemoveScoped(name, requestedProject, scope string, assumeYes bool) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	projectIDValue, err := runtime.connectionProjectID(requestedProject)
	if err != nil {
		return err
	}
	connections, defaultSource, save, err := runtime.connectionScope(requestedProject, scope)
	if err != nil {
		return err
	}
	if _, exists := connections[name]; !exists {
		return fmt.Errorf("connection profile %q was not found in project %q", name, projectIDValue)
	}
	if !assumeYes {
		confirmed, err := runtime.confirm(fmt.Sprintf("Remove connection profile %s/%s from %s?", projectIDValue, name, connectionScopeLabel(scope)))
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("connection removal was cancelled")
		}
	}
	delete(connections, name)
	if defaultSource == name {
		env, loadErr := runtime.environmentForProject(projectIDValue)
		keepDefault := false
		if loadErr == nil && scope == connectionScopeProject {
			_, keepDefault = env.effective.Global.ConnectionsForProject(projectIDValue)[name]
		} else if loadErr == nil {
			_, keepDefault = env.effective.Project.Connections[name]
		}
		if !keepDefault {
			defaultSource = ""
		}
	}
	if err := save(connections, defaultSource); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Connection profile %s/%s removed from %s\n", projectIDValue, name, connectionScopeLabel(scope))
	return nil
}

func (runtime *Runtime) runConnectionTest(name, requestedProject string) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	projectIDValue, err := runtime.connectionProjectID(requestedProject)
	if err != nil {
		return err
	}
	env, err := runtime.environmentForProject(projectIDValue)
	if err != nil {
		return err
	}
	resolved, err := runtime.resolveProfile(env.effective, name)
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "%s/%s: valid %s profile for %s/%s (database connectivity was not attempted)\n", projectIDValue, name, resolved.Driver, resolved.MaskedHost(), resolved.Database)
	if resolved.SSH != nil {
		fmt.Fprintln(runtime.Out, "SSH tunnel configured (SSH connectivity was not attempted)")
	}
	return nil
}

func (runtime *Runtime) connectionScope(requestedProject, scope string) (map[string]config.ConnectionProfile, string, func(map[string]config.ConnectionProfile, string) error, error) {
	projectIDValue, err := runtime.connectionProjectID(requestedProject)
	if err != nil {
		return nil, "", nil, err
	}
	switch scope {
	case connectionScopeProject:
		env, err := runtime.load(true)
		if err != nil {
			return nil, "", nil, err
		}
		if env.effective.ProjectID != projectIDValue {
			return nil, "", nil, errors.New("project scope requires running inside the selected project")
		}
		projectFile := env.effective.Project
		return projectFile.Connections, env.effective.DefaultSource, func(connections map[string]config.ConnectionProfile, defaultSource string) error {
			projectFile.Connections = connections
			if err := config.WriteProject(env.context.ProjectFile, projectFile); err != nil {
				return err
			}
			if defaultSource == env.effective.DefaultSource {
				return nil
			}
			global := env.effective.Global
			if global.Projects == nil {
				global.Projects = make(map[string]config.Project)
			}
			projectEntry := global.Projects[projectIDValue]
			projectEntry.DefaultSource = defaultSource
			global.Projects[projectIDValue] = projectEntry
			path, err := config.GlobalPath()
			if err != nil {
				return err
			}
			return config.WriteGlobal(path, global)
		}, nil
	case connectionScopeGlobalProject:
		global, path, err := runtime.loadGlobalConfig()
		if err != nil {
			return nil, "", nil, err
		}
		if global.Projects == nil {
			global.Projects = make(map[string]config.Project)
		}
		projectEntry := global.Projects[projectIDValue]
		return projectEntry.Connections, projectEntry.DefaultSource, func(connections map[string]config.ConnectionProfile, defaultSource string) error {
			projectEntry.Connections = connections
			projectEntry.DefaultSource = defaultSource
			global.Projects[projectIDValue] = projectEntry
			return config.WriteGlobal(path, global)
		}, nil
	default:
		return nil, "", nil, errors.New("connection scope must be project or project-global")
	}
}

func (runtime *Runtime) printProjectConnectionWarning(scope string) {
	if scope == connectionScopeProject {
		fmt.Fprintln(runtime.Out, "Note: .dbsync.yml may be version-controlled; project connections accept only op:// references.")
	}
}

func connectionOrigin(env environment, name string) (string, bool) {
	if _, exists := env.effective.Project.Connections[name]; exists {
		return connectionScopeProject, true
	}
	if _, exists := env.effective.Global.Projects[env.effective.ProjectID].Connections[name]; exists {
		return connectionScopeGlobalProject, true
	}
	return "", false
}

func connectionScopeLabel(scope string) string {
	if scope == connectionScopeProject {
		return "project file"
	}
	return "project in global config"
}

func (runtime *Runtime) connectionProjectID(requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested != "" {
		if err := validateProjectID(requested); err != nil {
			return "", err
		}
		return requested, nil
	}
	env, err := runtime.load(false)
	if err != nil {
		return "", err
	}
	if env.effective.ProjectID == "" {
		return "", errors.New("a project is required; run inside a configured project or pass --project")
	}
	return env.effective.ProjectID, nil
}

func (runtime *Runtime) loadGlobalConfig() (config.Global, string, error) {
	path, err := config.GlobalPath()
	if err != nil {
		return config.Global{}, "", err
	}
	effective, err := config.Load(path, "")
	if err != nil {
		return config.Global{}, "", err
	}
	return effective.Global, path, nil
}

func sortedProjectNames(projects map[string]config.Project) []string {
	names := make([]string, 0, len(projects))
	for name := range projects {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func prioritizeName(names []string, selected string) []string {
	for index, name := range names {
		if name != selected {
			continue
		}
		result := make([]string, 0, len(names))
		result = append(result, selected)
		result = append(result, names[:index]...)
		result = append(result, names[index+1:]...)
		return result
	}
	return names
}

func validateProjectID(value string) error {
	if !connectionNamePattern.MatchString(value) {
		return errors.New("project ID must start with a letter or number and contain only letters, numbers, dots, underscores, or hyphens")
	}
	return nil
}

func validateConnectionName(name string) error {
	if !connectionNamePattern.MatchString(name) {
		return errors.New("connection name must start with a letter or number and contain only letters, numbers, dots, underscores, or hyphens")
	}
	return nil
}

func validateStoredConnection(value string) error {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "op://") {
		parts := strings.Split(strings.TrimPrefix(value, "op://"), "/")
		if len(parts) < 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
			return errors.New("1Password reference must use op://vault/item/field")
		}
		return nil
	}
	_, err := connection.Parse(value)
	return err
}
