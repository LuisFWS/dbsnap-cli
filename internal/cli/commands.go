package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/spf13/cobra"
)

const (
	commandScopeProject       = "project"
	commandScopeGlobalProject = "project-global"
	commandScopeGlobal        = "global"
)

func newRunCommand(runtime *Runtime) *cobra.Command {
	var assumeYes bool
	command := &cobra.Command{
		Use:   "run <name>",
		Short: "Run a command configured by the current project",
		Example: `  dbs run sync
  dbs run sync --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runProjectCommand(cmd.Context(), args[0], assumeYes)
		},
	}
	command.Flags().BoolVarP(&assumeYes, "yes", "y", false, "run without confirmation")
	return command
}

func newCommandsCommand(runtime *Runtime) *cobra.Command {
	command := &cobra.Command{
		Use:     "commands",
		Short:   "Manage custom commands",
		Example: "  dbs commands add sync --scope project-global\n  dbs commands remove sync --scope project-global --yes",
	}
	var addScope string
	add := &cobra.Command{
		Use: "add <name>", Short: "Add a custom command", Example: "  dbs commands add sync --scope project", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			shellCommand, err := runtime.promptUI("Shell command")
			if err != nil {
				return err
			}
			return runtime.runAddCommand(args[0], shellCommand, addScope)
		},
	}
	add.Flags().StringVar(&addScope, "scope", commandScopeProject, "storage scope: project, project-global, or global")
	command.AddCommand(add)
	var removeScope string
	var assumeYes bool
	remove := &cobra.Command{
		Use: "remove <name>", Short: "Remove a custom command", Example: "  dbs commands remove sync --scope project --yes", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runtime.runRemoveCommand(args[0], removeScope, assumeYes)
		},
	}
	remove.Flags().StringVar(&removeScope, "scope", commandScopeProject, "storage scope: project, project-global, or global")
	remove.Flags().BoolVarP(&assumeYes, "yes", "y", false, "remove without confirmation")
	command.AddCommand(remove)
	return command
}

func (runtime *Runtime) runAddCommand(name, shellCommand, scope string) error {
	if err := config.ValidateCommandName(name); err != nil {
		return err
	}
	shellCommand = strings.TrimSpace(shellCommand)
	if shellCommand == "" {
		return errors.New("command cannot be empty")
	}
	var commands map[string]string
	var save func() error
	switch scope {
	case commandScopeProject:
		env, err := runtime.load(true)
		if err != nil {
			return err
		}
		projectFile := env.effective.Project
		if projectFile.Project == "" {
			projectFile.Project = env.effective.ProjectID
		}
		if projectFile.Commands == nil {
			projectFile.Commands = make(map[string]string)
		}
		commands = projectFile.Commands
		save = func() error { return config.WriteProject(env.context.ProjectFile, projectFile) }
	case commandScopeGlobalProject:
		env, err := runtime.load(true)
		if err != nil {
			return err
		}
		global := env.effective.Global
		projectEntry, exists := global.Projects[env.effective.ProjectID]
		if !exists {
			return errors.New("initialize the current project before adding a command to its global configuration")
		}
		if projectEntry.Commands == nil {
			projectEntry.Commands = make(map[string]string)
		}
		commands = projectEntry.Commands
		projectEntry.Commands = commands
		global.Projects[env.effective.ProjectID] = projectEntry
		path, err := config.GlobalPath()
		if err != nil {
			return err
		}
		save = func() error { return config.WriteGlobal(path, global) }
	case commandScopeGlobal:
		global, path, err := runtime.loadGlobalConfig()
		if err != nil {
			return err
		}
		if global.Commands == nil {
			global.Commands = make(map[string]string)
		}
		commands = global.Commands
		save = func() error { return config.WriteGlobal(path, global) }
	default:
		return errors.New("command scope must be project, project-global, or global")
	}
	if _, exists := commands[name]; exists {
		return fmt.Errorf("command %q already exists", name)
	}
	commands[name] = shellCommand
	if err := save(); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Command added to %s: %s\n", commandScopeLabel(scope), name)
	return nil
}

func (runtime *Runtime) runRemoveCommand(name, scope string, assumeYes bool) error {
	var commands map[string]string
	var save func() error
	switch scope {
	case commandScopeProject:
		env, err := runtime.load(true)
		if err != nil {
			return err
		}
		projectFile := env.effective.Project
		commands = projectFile.Commands
		save = func() error { return config.WriteProject(env.context.ProjectFile, projectFile) }
	case commandScopeGlobalProject:
		env, err := runtime.load(true)
		if err != nil {
			return err
		}
		global := env.effective.Global
		projectEntry, exists := global.Projects[env.effective.ProjectID]
		if !exists {
			return fmt.Errorf("project %q was not found in global configuration", env.effective.ProjectID)
		}
		commands = projectEntry.Commands
		save = func() error {
			projectEntry.Commands = commands
			global.Projects[env.effective.ProjectID] = projectEntry
			path, err := config.GlobalPath()
			if err != nil {
				return err
			}
			return config.WriteGlobal(path, global)
		}
	case commandScopeGlobal:
		global, path, err := runtime.loadGlobalConfig()
		if err != nil {
			return err
		}
		commands = global.Commands
		save = func() error { return config.WriteGlobal(path, global) }
	default:
		return errors.New("command scope must be project, project-global, or global")
	}
	if _, exists := commands[name]; !exists {
		return fmt.Errorf("command %q was not found", name)
	}
	if !assumeYes {
		confirmed, err := runtime.confirm(fmt.Sprintf("Remove command %q from %s?", name, commandScopeLabel(scope)))
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("command removal was cancelled")
		}
	}
	delete(commands, name)
	if err := save(); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Command removed from %s: %s\n", commandScopeLabel(scope), name)
	return nil
}

func (runtime *Runtime) runProjectCommand(ctx context.Context, name string, assumeYes bool) error {
	if err := config.ValidateCommandName(name); err != nil {
		return err
	}
	env, err := runtime.load(true)
	if err != nil {
		return err
	}
	shellCommand, exists := env.effective.Commands[name]
	if !exists {
		return fmt.Errorf("command %q was not found", name)
	}
	directory := filepath.Dir(env.context.ProjectFile)
	origin := commandOrigin(env, name)
	fmt.Fprintln(runtime.Out, ui.RenderSectionTitle("Project command"))
	fmt.Fprintln(runtime.Out, ui.RenderField("Name", name))
	fmt.Fprintln(runtime.Out, ui.RenderField("Source", origin))
	fmt.Fprintln(runtime.Out, ui.RenderCommandField("Command", shellCommand))
	fmt.Fprintln(runtime.Out, ui.RenderField("Directory", directory))
	if !assumeYes {
		confirmed, err := runtime.confirm(fmt.Sprintf("Run project command %q?", name))
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("command execution was cancelled")
		}
	}
	command := exec.CommandContext(ctx, "/bin/sh", "-c", shellCommand)
	command.Dir = directory
	command.Stdin = runtime.In
	command.Stdout = runtime.Out
	command.Stderr = runtime.ErrOut
	if err := runtime.RunProjectCommand(command); err != nil {
		return fmt.Errorf("command %q failed: %w", name, err)
	}
	return nil
}

func (runtime *Runtime) interactiveCommands(ctx context.Context) error {
	for {
		env, err := runtime.load(true)
		if err != nil {
			return err
		}
		activeProject := runtime.interactiveProjectID()
		if activeProject != "" && activeProject != env.effective.ProjectID {
			return fmt.Errorf("active project is %q, but the current directory belongs to %q; switch back before running project commands", activeProject, env.effective.ProjectID)
		}
		names := sortedCommandNames(env.effective.Commands)
		choices := make([]ui.Choice, 0, len(names)+3)
		for _, name := range names {
			choices = append(choices, ui.Choice{Label: fmt.Sprintf("%s (%s)", name, commandScopeLabel(commandOrigin(env, name))), Value: "run:" + name})
		}
		choices = append(choices, ui.Choice{Label: "Add command", Value: "add"})
		if len(names) > 0 {
			choices = append(choices, ui.Choice{Label: "Remove command", Value: "remove"})
		}
		choices = append(choices, ui.Choice{Label: "← Back to main menu", Value: interactiveBack})
		selected, err := runtime.choose("Commands", choices)
		if err != nil || selected == interactiveBack {
			return err
		}

		var actionErr error
		switch {
		case strings.HasPrefix(selected, "run:"):
			name := strings.TrimPrefix(selected, "run:")
			runtime.announceConfirmedDirectCommand("dbs", "run", name)
			actionErr = runtime.interactiveChanged("Command completed: "+name, func() error {
				return runtime.runProjectCommand(ctx, name, false)
			}, interactiveNextStepOptions{PreviousLabel: "Back to commands"})
		case selected == "add":
			actionErr = runtime.interactiveAddProjectCommand()
		case selected == "remove":
			actionErr = runtime.interactiveRemoveProjectCommand(env)
		}
		if errors.Is(actionErr, errInteractivePrevious) {
			continue
		}
		return actionErr
	}
}

func (runtime *Runtime) interactiveAddProjectCommand() error {
	scope, err := runtime.choose("Save command in", []ui.Choice{
		{Label: "Current project (.dbsync.yml)", Value: commandScopeProject},
		{Label: "Current project in global configuration (config.yml)", Value: commandScopeGlobalProject},
		{Label: "Global for all projects (config.yml)", Value: commandScopeGlobal},
		{Label: "← Back", Value: interactiveBack},
	})
	if err != nil {
		return err
	}
	if scope == interactiveBack {
		return errInteractivePrevious
	}
	name, err := runtime.promptUI("Command name (lowercase letters, numbers, - and _)")
	if err != nil {
		return err
	}
	if err := config.ValidateCommandName(name); err != nil {
		return err
	}
	shellCommand, err := runtime.promptUI("Shell command")
	if err != nil {
		return err
	}
	runtime.announceDirectCommand("dbs", "commands", "add", name, "--scope", scope)
	return runtime.interactiveChanged("Command added to "+commandScopeLabel(scope)+": "+name, func() error {
		return runtime.runAddCommand(name, shellCommand, scope)
	}, interactiveNextStepOptions{PreviousLabel: "Back to commands"})
}

func (runtime *Runtime) interactiveRemoveProjectCommand(env environment) error {
	globalProjectCommands := env.effective.Global.Projects[env.effective.ProjectID].Commands
	choices := make([]ui.Choice, 0, len(env.effective.Project.Commands)+len(globalProjectCommands)+len(env.effective.Global.Commands)+1)
	for _, name := range sortedCommandNames(env.effective.Project.Commands) {
		choices = append(choices, ui.Choice{Label: name + " (project file)", Value: commandScopeProject + ":" + name})
	}
	for _, name := range sortedCommandNames(globalProjectCommands) {
		choices = append(choices, ui.Choice{Label: name + " (project in global config)", Value: commandScopeGlobalProject + ":" + name})
	}
	for _, name := range sortedCommandNames(env.effective.Global.Commands) {
		choices = append(choices, ui.Choice{Label: name + " (global)", Value: commandScopeGlobal + ":" + name})
	}
	choices = append(choices, ui.Choice{Label: "← Back", Value: interactiveBack})
	selected, err := runtime.choose("Select command to remove", choices)
	if err != nil {
		return err
	}
	if selected == interactiveBack {
		return errInteractivePrevious
	}
	scope, name, _ := strings.Cut(selected, ":")
	runtime.announceConfirmedDirectCommand("dbs", "commands", "remove", name, "--scope", scope)
	return runtime.interactiveChanged("Command removed from "+commandScopeLabel(scope)+": "+name, func() error {
		return runtime.runRemoveCommand(name, scope, false)
	}, interactiveNextStepOptions{PreviousLabel: "Back to commands"})
}

func commandOrigin(env environment, name string) string {
	if _, exists := env.effective.Project.Commands[name]; exists {
		return commandScopeProject
	}
	if _, exists := env.effective.Global.Projects[env.effective.ProjectID].Commands[name]; exists {
		return commandScopeGlobalProject
	}
	return commandScopeGlobal
}

func commandScopeLabel(scope string) string {
	switch scope {
	case commandScopeProject:
		return "project file"
	case commandScopeGlobalProject:
		return "project in global config"
	default:
		return "global config"
	}
}

func sortedCommandNames(commands map[string]string) []string {
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
