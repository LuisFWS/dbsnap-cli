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
	"github.com/LuisFWS/dbsnap-cli/internal/secrets"
	"github.com/spf13/cobra"
)

var connectionNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func newConnectionsCommand(runtime *Runtime) *cobra.Command {
	var projectIDValue string
	command := &cobra.Command{
		Use:   "connections",
		Short: "Manage project connection profiles",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return runtime.runConnections(projectIDValue) },
	}
	command.PersistentFlags().StringVar(&projectIDValue, "project", "", "project ID (inferred from the current directory when possible)")
	command.AddCommand(&cobra.Command{
		Use: "list", Short: "List configured connection profiles by project without resolving secrets", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConnections(projectIDValue) },
	})
	command.AddCommand(&cobra.Command{
		Use: "add <name>", Short: "Add a connection profile to a project", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runConnectionAdd(args[0], projectIDValue)
		},
	})
	command.AddCommand(&cobra.Command{
		Use: "edit <name>", Short: "Replace a project connection profile value", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runConnectionEdit(args[0], projectIDValue)
		},
	})
	var assumeYes bool
	remove := &cobra.Command{
		Use: "remove <name>", Short: "Remove a connection profile from a project", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runConnectionRemove(args[0], projectIDValue, assumeYes)
		},
	}
	remove.Flags().BoolVarP(&assumeYes, "yes", "y", false, "remove without confirmation")
	command.AddCommand(remove)
	command.AddCommand(&cobra.Command{
		Use: "test <name>", Short: "Resolve and validate a project profile without connecting to the database", Args: cobra.ExactArgs(1),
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
		projectEntry := global.Projects[projectIDValue]
		for _, name := range sortedProfileNames(projectEntry.Connections) {
			if rows == 0 {
				fmt.Fprintln(writer, "PROJECT\tCONNECTION\tDRIVER\tHOST\tDATABASE\tDEFAULT")
			}
			printConnectionRow(writer, projectIDValue, name, projectEntry.Connections[name], name == projectEntry.DefaultSource)
			rows++
		}
	}
	if projectFilter == "" {
		for _, name := range sortedProfileNames(global.LegacyConnections) {
			if rows == 0 {
				fmt.Fprintln(writer, "PROJECT\tCONNECTION\tDRIVER\tHOST\tDATABASE\tDEFAULT")
			}
			printConnectionRow(writer, "(unassigned)", name, global.LegacyConnections[name], false)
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

func printConnectionRow(writer *tabwriter.Writer, projectIDValue, name string, profile config.ConnectionProfile, isDefault bool) {
	value := strings.TrimSpace(profile.URL)
	defaultValue := ""
	if isDefault {
		defaultValue = "yes"
	}
	if strings.HasPrefix(value, "op://") {
		fmt.Fprintf(writer, "%s\t%s\t1Password\t-\t-\t%s\n", projectIDValue, name, defaultValue)
		return
	}
	resolved, err := connection.Parse(value)
	if err != nil {
		fmt.Fprintf(writer, "%s\t%s\tinvalid\t-\t-\t%s\n", projectIDValue, name, defaultValue)
		return
	}
	host := resolved.MaskedHost()
	if resolved.Port != "" {
		host += ":" + resolved.Port
	}
	fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n", projectIDValue, name, resolved.Driver, host, resolved.Database, defaultValue)
}

func (runtime *Runtime) runConnectionAdd(name, requestedProject string) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	projectIDValue, err := runtime.connectionProjectID(requestedProject)
	if err != nil {
		return err
	}
	global, path, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	if global.Projects == nil {
		global.Projects = make(map[string]config.Project)
	}
	projectEntry := global.Projects[projectIDValue]
	if _, exists := projectEntry.Connections[name]; exists {
		return fmt.Errorf("connection profile %q already exists in project %q; use connections edit", name, projectIDValue)
	}
	value, err := runtime.promptSensitive("Connection URL or op:// reference")
	if err != nil {
		return err
	}
	if err := validateStoredConnection(value); err != nil {
		return err
	}
	if projectEntry.Connections == nil {
		projectEntry.Connections = make(map[string]config.ConnectionProfile)
	}
	projectEntry.Connections[name] = config.ConnectionProfile{URL: value}
	becameDefault := projectEntry.DefaultSource == ""
	if becameDefault {
		projectEntry.DefaultSource = name
	}
	global.Projects[projectIDValue] = projectEntry
	if err := config.WriteGlobal(path, global); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Connection profile %s/%s saved", projectIDValue, name)
	if becameDefault {
		fmt.Fprint(runtime.Out, " and set as the project default")
	}
	fmt.Fprintln(runtime.Out)
	return nil
}

func (runtime *Runtime) runConnectionEdit(name, requestedProject string) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	projectIDValue, err := runtime.connectionProjectID(requestedProject)
	if err != nil {
		return err
	}
	global, path, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	projectEntry, exists := global.Projects[projectIDValue]
	if !exists {
		return fmt.Errorf("project %q was not found", projectIDValue)
	}
	if _, exists := projectEntry.Connections[name]; !exists {
		return fmt.Errorf("connection profile %q was not found in project %q", name, projectIDValue)
	}
	value, err := runtime.promptSensitive("New connection URL or op:// reference")
	if err != nil {
		return err
	}
	if err := validateStoredConnection(value); err != nil {
		return err
	}
	projectEntry.Connections[name] = config.ConnectionProfile{URL: value}
	global.Projects[projectIDValue] = projectEntry
	if err := config.WriteGlobal(path, global); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Connection profile %s/%s updated\n", projectIDValue, name)
	return nil
}

func (runtime *Runtime) runConnectionRemove(name, requestedProject string, assumeYes bool) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	projectIDValue, err := runtime.connectionProjectID(requestedProject)
	if err != nil {
		return err
	}
	global, path, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	projectEntry, exists := global.Projects[projectIDValue]
	if !exists {
		return fmt.Errorf("project %q was not found", projectIDValue)
	}
	if _, exists := projectEntry.Connections[name]; !exists {
		return fmt.Errorf("connection profile %q was not found in project %q", name, projectIDValue)
	}
	if !assumeYes {
		confirmed, err := runtime.confirm(fmt.Sprintf("Remove connection profile %s/%s?", projectIDValue, name))
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("connection removal was cancelled")
		}
	}
	delete(projectEntry.Connections, name)
	if projectEntry.DefaultSource == name {
		projectEntry.DefaultSource = ""
	}
	global.Projects[projectIDValue] = projectEntry
	if err := config.WriteGlobal(path, global); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Connection profile %s/%s removed\n", projectIDValue, name)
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
	global, _, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	projectEntry, exists := global.Projects[projectIDValue]
	if !exists {
		return fmt.Errorf("project %q was not found", projectIDValue)
	}
	profile, exists := projectEntry.Connections[name]
	if !exists {
		return fmt.Errorf("connection profile %q was not found in project %q", name, projectIDValue)
	}
	value, err := (secrets.Resolver{}).Resolve(profile.URL)
	if err != nil {
		return err
	}
	resolved, err := connection.Parse(value)
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "%s/%s: valid %s profile for %s/%s (database connectivity was not attempted)\n", projectIDValue, name, resolved.Driver, resolved.MaskedHost(), resolved.Database)
	return nil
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
