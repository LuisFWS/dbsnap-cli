package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/spf13/cobra"
)

func newInitCommand(runtime *Runtime) *cobra.Command {
	return &cobra.Command{
		Use:     "init",
		Short:   "Configure the current project",
		Example: "  dbs init",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runtime.runInit() },
	}
}

func (runtime *Runtime) runInit() error {
	env, err := runtime.load(true)
	if err != nil {
		return err
	}
	projectFile := env.effective.Project
	if projectFile.Project == "" {
		projectFile.Project = env.effective.ProjectID
		if projectFile.Project == "" {
			projectFile.Project = projectID(filepath.Base(env.context.Root))
		}
	}
	if projectFile.Local == nil {
		projectFile.Local = &config.Local{Resolver: "auto"}
	} else if projectFile.Local.Resolver == "" {
		projectFile.Local.Resolver = "auto"
	}
	if projectFile.Project == "" {
		return errors.New("could not derive a project identifier")
	}
	projectPath := env.context.ProjectFile
	if err := config.WriteProject(projectPath, projectFile); err != nil {
		return err
	}
	global := env.effective.Global
	if global.Projects == nil {
		global.Projects = make(map[string]config.Project)
	}
	entry := global.Projects[projectFile.Project]
	entry.Directory = env.context.Root
	global.Projects[projectFile.Project] = entry
	globalPath, err := config.GlobalPath()
	if err != nil {
		return err
	}
	if err := config.WriteGlobal(globalPath, global); err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Configured project %s\n  project: %s\n  global: %s\n", projectFile.Project, projectPath, globalPath)
	return nil
}

func projectID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "_", "-")
	value = strings.ReplaceAll(value, " ", "-")
	return strings.Trim(value, "-")
}
