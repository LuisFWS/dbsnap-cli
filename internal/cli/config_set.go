package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LuisFWS/dbs/internal/config"
)

func (runtime *Runtime) runConfigSet(key, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("configuration value cannot be empty")
	}
	switch key {
	case "snapshots-dir":
		global, path, err := runtime.loadGlobalConfig()
		if err != nil {
			return err
		}
		global.Storage.SnapshotsDir = value
		if err := config.WriteGlobal(path, global); err != nil {
			return err
		}
		fmt.Fprintf(runtime.Out, "Global snapshot directory set to %s\n", value)
		return nil
	case "project-snapshots-dir":
		env, err := runtime.load(true)
		if err != nil {
			return err
		}
		projectFile := env.effective.Project
		if projectFile.Project == "" {
			projectFile.Project = env.effective.ProjectID
		}
		if projectFile.Project == "" {
			projectFile.Project = projectID(filepath.Base(env.context.Root))
		}
		projectFile.SnapshotsDir = value
		if err := config.WriteProject(env.context.ProjectFile, projectFile); err != nil {
			return err
		}
		fmt.Fprintf(runtime.Out, "Project snapshot directory set to %s\n", value)
		return nil
	case "default-source":
		env, err := runtime.load(true)
		if err != nil {
			return err
		}
		if _, exists := env.effective.Global.Connections[value]; !exists {
			return fmt.Errorf("connection profile %q was not found", value)
		}
		projectIDValue := env.effective.ProjectID
		if projectIDValue == "" {
			projectIDValue = env.effective.Project.Project
		}
		if projectIDValue == "" {
			projectIDValue = projectID(filepath.Base(env.context.Root))
		}
		global := env.effective.Global
		if global.Projects == nil {
			global.Projects = make(map[string]config.Project)
		}
		projectEntry := global.Projects[projectIDValue]
		projectEntry.Directory = env.context.Root
		projectEntry.DefaultSource = value
		global.Projects[projectIDValue] = projectEntry
		path, err := config.GlobalPath()
		if err != nil {
			return err
		}
		if err := config.WriteGlobal(path, global); err != nil {
			return err
		}
		fmt.Fprintf(runtime.Out, "Default source for project %s set to %s\n", projectIDValue, value)
		return nil
	default:
		return errors.New("unsupported configuration key; use snapshots-dir, project-snapshots-dir, or default-source")
	}
}
