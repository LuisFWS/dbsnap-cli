package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/LuisFWS/dbs/internal/connection"
	"github.com/LuisFWS/dbs/internal/secrets"
	"github.com/spf13/cobra"
)

var connectionNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func newConnectionsCommand(runtime *Runtime) *cobra.Command {
	command := &cobra.Command{
		Use:   "connections",
		Short: "Manage global connection profiles",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return runtime.runConnections() },
	}
	command.AddCommand(&cobra.Command{
		Use: "list", Short: "List configured connection profiles without resolving secrets", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConnections() },
	})
	command.AddCommand(&cobra.Command{
		Use: "add <name>", Short: "Add a connection profile", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConnectionAdd(args[0]) },
	})
	command.AddCommand(&cobra.Command{
		Use: "edit <name>", Short: "Replace a connection profile value", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConnectionEdit(args[0]) },
	})
	var assumeYes bool
	remove := &cobra.Command{
		Use: "remove <name>", Short: "Remove a connection profile", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConnectionRemove(args[0], assumeYes) },
	}
	remove.Flags().BoolVarP(&assumeYes, "yes", "y", false, "remove without confirmation")
	command.AddCommand(remove)
	command.AddCommand(&cobra.Command{
		Use: "test <name>", Short: "Resolve and validate a profile without connecting to the database", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runtime.runConnectionTest(args[0]) },
	})
	return command
}

func (runtime *Runtime) runConnections() error {
	global, _, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	names := sortedProfileNames(global)
	if len(names) == 0 {
		fmt.Fprintln(runtime.Out, "No global connection profiles configured")
		return nil
	}
	for _, name := range names {
		value := strings.TrimSpace(global.Connections[name].URL)
		if strings.HasPrefix(value, "op://") {
			fmt.Fprintf(runtime.Out, "%s: 1password reference\n", name)
			continue
		}
		resolved, err := connection.Parse(value)
		if err != nil {
			fmt.Fprintf(runtime.Out, "%s: invalid configuration\n", name)
			continue
		}
		fmt.Fprintf(runtime.Out, "%s: %s://%s/%s\n", name, resolved.Driver, resolved.MaskedHost(), resolved.Database)
	}
	return nil
}

func (runtime *Runtime) runConnectionAdd(name string) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	global, path, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	if _, exists := global.Connections[name]; exists {
		return fmt.Errorf("connection profile %q already exists; use connections edit", name)
	}
	value, err := runtime.promptSensitive("Connection URL or op:// reference")
	if err != nil {
		return err
	}
	if err := validateStoredConnection(value); err != nil {
		return err
	}
	if global.Connections == nil {
		global.Connections = make(map[string]config.ConnectionProfile)
	}
	global.Connections[name] = config.ConnectionProfile{URL: value}
	if err := config.WriteGlobal(path, global); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Connection profile %s saved\n", name)
	return nil
}

func (runtime *Runtime) runConnectionEdit(name string) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	global, path, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	if _, exists := global.Connections[name]; !exists {
		return fmt.Errorf("connection profile %q was not found", name)
	}
	value, err := runtime.promptSensitive("New connection URL or op:// reference")
	if err != nil {
		return err
	}
	if err := validateStoredConnection(value); err != nil {
		return err
	}
	global.Connections[name] = config.ConnectionProfile{URL: value}
	if err := config.WriteGlobal(path, global); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Connection profile %s updated\n", name)
	return nil
}

func (runtime *Runtime) runConnectionRemove(name string, assumeYes bool) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	global, path, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	if _, exists := global.Connections[name]; !exists {
		return fmt.Errorf("connection profile %q was not found", name)
	}
	if !assumeYes {
		confirmed, err := runtime.confirm(fmt.Sprintf("Remove connection profile %s?", name))
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("connection removal was cancelled")
		}
	}
	delete(global.Connections, name)
	if err := config.WriteGlobal(path, global); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Connection profile %s removed\n", name)
	return nil
}

func (runtime *Runtime) runConnectionTest(name string) error {
	if err := validateConnectionName(name); err != nil {
		return err
	}
	global, _, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	profile, exists := global.Connections[name]
	if !exists {
		return fmt.Errorf("connection profile %q was not found", name)
	}
	value, err := (secrets.Resolver{}).Resolve(profile.URL)
	if err != nil {
		return err
	}
	resolved, err := connection.Parse(value)
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "%s: valid %s profile for %s/%s (database connectivity was not attempted)\n", name, resolved.Driver, resolved.MaskedHost(), resolved.Database)
	return nil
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
