package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/spf13/cobra"
)

func newOpenCommand(runtime *Runtime) *cobra.Command {
	command := &cobra.Command{Use: "open", Short: "Open configuration or the project database", Args: cobra.NoArgs}
	command.AddCommand(newOpenConfigCommand(runtime))
	var app, profile, name string
	database := &cobra.Command{
		Use: "database", Short: "Open the local project database in its desktop manager", Args: cobra.NoArgs,
		Example: "  dbs open database\n  dbs open database --connection staging\n  dbs open database --app dbx",
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("connection") && profile == "" {
				return errors.New("connection name cannot be empty")
			}
			return runtime.openDatabase(cmd.Context(), app, profile, name)
		},
	}
	database.Flags().StringVar(&app, "app", "", "override the database app for this invocation (dbx)")
	database.Flags().StringVar(&profile, "connection", "", "saved project connection to open instead of the local database")
	database.Flags().StringVar(&name, "name", "", "display name in the database app (default: project · local/profile · database)")
	command.AddCommand(database)
	return command
}

func newOpenConfigCommand(runtime *Runtime) *cobra.Command {
	var app string
	command := &cobra.Command{
		Use: "config", Short: "Open the global configuration in its editor", Args: cobra.NoArgs,
		Example: "  dbs open config\n  dbs open config --app zed",
		RunE:    func(cmd *cobra.Command, args []string) error { return runtime.openConfig(app) },
	}
	command.Flags().StringVar(&app, "app", "", "override the config editor for this invocation (vscode, cursor, zed)")
	return command
}

func configApp(app string) string {
	if app == "" {
		return "vscode"
	}
	return app
}

func databaseApp(app string) string {
	if app == "" {
		return "dbx"
	}
	return app
}

func configEditor(app string) (string, error) {
	switch app {
	case "vscode":
		return "code", nil
	case "cursor", "zed":
		return app, nil
	default:
		return "", errors.New("unsupported config app; choose vscode, cursor, or zed")
	}
}

func (runtime *Runtime) openConfig(app string) error {
	path, err := config.GlobalPath()
	if err != nil {
		return err
	}
	return runtime.editConfig(path, app)
}

func (runtime *Runtime) editConfig(path, app string) error {
	if app == "" {
		global, _, err := runtime.loadGlobalConfig()
		if err != nil {
			app = configApp("")
			fmt.Fprintln(runtime.ErrOut, "Could not read editor preferences; using VS Code. Use --app to choose another editor.")
		} else {
			app = configApp(global.Apps.Config)
		}
	}
	editor, err := configEditor(app)
	if err != nil {
		return err
	}
	command := exec.Command(editor, "--wait", path)
	command.Stdin, command.Stdout, command.Stderr = runtime.In, runtime.Out, runtime.ErrOut
	if err := runtime.RunEditor(command); err != nil {
		return fmt.Errorf("could not open config in %s; ensure its CLI is installed and available in PATH", app)
	}
	return nil
}

func (runtime *Runtime) openDatabase(ctx context.Context, app, profile, name string) error {
	env, err := runtime.load(true)
	if err != nil {
		return err
	}
	if app == "" {
		app = databaseApp(env.effective.Global.Apps.Database)
	}
	if app != "dbx" {
		return errors.New("unsupported database app; currently only dbx is supported")
	}
	var database connection.Connection
	if profile != "" {
		database, err = runtime.resolveProfile(env.effective, profile)
	} else {
		database, err = runtime.resolveLocal(env)
	}
	if err != nil {
		return err
	}
	if database.SSH != nil && !runtime.hasInteractiveInput() {
		return errors.New("opening DBX through SSH requires an interactive terminal to keep the tunnel open")
	}
	urlParams, omittedOptions, err := dbxSafeURLParams(database.URLParams)
	if err != nil {
		return err
	}
	if name == "" {
		source := profile
		if source == "" {
			source = "local"
		}
		name = fmt.Sprintf("%s · %s · %s", env.effective.ProjectID, source, database.Database)
	}
	ctx, database, closeTunnel, err := runtime.openTunnel(ctx, database)
	if err != nil {
		return err
	}
	defer closeTunnel()
	parameters := url.Values{
		"type": {string(database.Driver)}, "host": {database.Host},
		"database": {database.Database}, "user": {database.Username},
		"name":     {name},
		"one_time": {"true"},
	}
	if database.Port != "" {
		parameters.Set("port", database.Port)
	}
	if urlParams != "" {
		parameters.Set("url_params", urlParams)
	}
	if database.Driver == connection.DriverMariaDB {
		parameters.Set("type", "mysql")
	}
	arguments := []string{"dbx://connection/new?" + parameters.Encode()}
	if err := runtime.RunOpen(exec.CommandContext(ctx, "pgrep", "-x", "dbx")); err != nil {
		var exitError *exec.ExitError
		if !errors.As(err, &exitError) || exitError.ExitCode() != 1 {
			return errors.New("could not determine whether DBX is running")
		}
		// DBX queues startup argument links until its frontend listener is ready.
		arguments = append([]string{"-a", "DBX", "--args"}, arguments...)
	}
	command := exec.CommandContext(ctx, "open", arguments...)
	// Do not forward the launcher output or include its arguments in errors.
	if err := runtime.RunOpen(command); err != nil {
		return errors.New("could not open database in DBX; ensure DBX Desktop is installed and its dbx:// scheme is registered")
	}
	fmt.Fprintln(runtime.Out, "Database opened in DBX")
	fmt.Fprintln(runtime.Out, "Enter the database password directly in DBX if requested.")
	if omittedOptions {
		fmt.Fprintln(runtime.Out, "Additional connection URL options must be configured directly in DBX.")
	}
	if database.SSH != nil {
		fmt.Fprintln(runtime.Out, "Keep this terminal open while using the SSH connection in DBX.")
		_, err := runtime.promptContext(ctx, "Press Enter to close the SSH tunnel")
		return err
	}
	return nil
}

// Only forward a known, non-secret TLS mode. Other URL options can contain
// credentials, including passwords or tokens, and must never enter launch args.
func dbxSafeURLParams(raw string) (string, bool, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return "", false, errors.New("connection URL options are invalid")
	}
	result := url.Values{}
	if modes, exists := values["sslmode"]; exists {
		if len(modes) != 1 {
			return "", false, errors.New("connection URL must specify a single sslmode")
		}
		switch modes[0] {
		case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
			result.Set("sslmode", modes[0])
		default:
			return "", false, errors.New("connection URL sslmode is invalid")
		}
		values.Del("sslmode")
	}
	return result.Encode(), len(values) > 0, nil
}
