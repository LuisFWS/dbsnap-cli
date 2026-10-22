package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
)

func (runtime *Runtime) runConfigSet(key, value, requestedProject string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("configuration value cannot be empty")
	}
	if requestedProject != "" && key != "default-source" {
		return errors.New("--project is supported only when setting default-source")
	}
	switch key {
	case "config-app", "database-app":
		if key == "config-app" {
			if _, err := configEditor(value); err != nil {
				return err
			}
		} else if value != "dbx" {
			return errors.New("unsupported database app; currently only dbx is supported")
		}
		global, path, err := runtime.loadGlobalConfig()
		if err != nil {
			return err
		}
		if key == "config-app" {
			global.Apps.Config = value
		} else {
			global.Apps.Database = value
		}
		if err := config.WriteGlobal(path, global); err != nil {
			return err
		}
		fmt.Fprintf(runtime.Out, "Global %s set to %s\n", key, value)
		return nil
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
	case "postgres-bin-dirs":
		global, path, err := runtime.loadGlobalConfig()
		if err != nil {
			return err
		}
		directories := filepath.SplitList(value)
		if len(directories) == 0 {
			return errors.New("at least one PostgreSQL client directory is required")
		}
		global.Clients.Postgres.BinDirs = directories
		if err := config.WriteGlobal(path, global); err != nil {
			return err
		}
		fmt.Fprintf(runtime.Out, "PostgreSQL client directories set to %s\n", strings.Join(directories, string(os.PathListSeparator)))
		return nil
	case "postgres-tools-mode":
		mode, err := postgresToolsMode(value)
		if err != nil {
			return err
		}
		global, path, err := runtime.loadGlobalConfig()
		if err != nil {
			return err
		}
		global.Clients.Postgres.Mode = mode
		if err := config.WriteGlobal(path, global); err != nil {
			return err
		}
		fmt.Fprintf(runtime.Out, "PostgreSQL tools mode set to %s\n", mode)
		return nil
	case "postgres-docker-image":
		global, path, err := runtime.loadGlobalConfig()
		if err != nil {
			return err
		}
		global.Clients.Postgres.DockerImage = value
		if err := config.WriteGlobal(path, global); err != nil {
			return err
		}
		fmt.Fprintf(runtime.Out, "PostgreSQL Docker image set to %s\n", value)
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
	case "local-resolver", "local-url-var", "local-driver-var":
		env, err := runtime.load(true)
		if err != nil {
			return err
		}
		if key == "local-resolver" && value != "auto" {
			return errors.New("local-resolver currently supports only auto")
		}
		projectFile := env.effective.Project
		if projectFile.Project == "" {
			projectFile.Project = env.effective.ProjectID
		}
		if projectFile.Project == "" {
			projectFile.Project = projectID(filepath.Base(env.context.Root))
		}
		if projectFile.Local == nil {
			projectFile.Local = &config.Local{Resolver: "auto"}
		}
		switch key {
		case "local-resolver":
			projectFile.Local.Resolver = value
		case "local-url-var":
			projectFile.Local.URLVar = value
		case "local-driver-var":
			projectFile.Local.DriverVar = value
		}
		if err := config.WriteProject(env.context.ProjectFile, projectFile); err != nil {
			return err
		}
		fmt.Fprintf(runtime.Out, "Project setting %s set to %s\n", key, value)
		return nil
	case "default-source":
		global, path, projectIDValue, projectDirectory, err := runtime.configProject(requestedProject)
		if err != nil {
			return err
		}
		if global.Projects == nil {
			global.Projects = make(map[string]config.Project)
		}
		projectEntry := global.Projects[projectIDValue]
		migratedLegacy := false
		_, profileExists := projectEntry.Connections[value]
		if !profileExists {
			if projectEnv, loadErr := runtime.environmentForProject(projectIDValue); loadErr == nil {
				_, profileExists = projectEnv.effective.Project.Connections[value]
			}
		}
		if !profileExists {
			legacy, legacyExists := global.LegacyConnections[value]
			if !legacyExists {
				return fmt.Errorf("connection profile %q was not found in project %q", value, projectIDValue)
			}
			if projectEntry.Connections == nil {
				projectEntry.Connections = make(map[string]config.ConnectionProfile)
			}
			projectEntry.Connections[value] = legacy
			migratedLegacy = true
		}
		if projectDirectory != "" {
			projectEntry.Directory = projectDirectory
		}
		projectEntry.DefaultSource = value
		global.Projects[projectIDValue] = projectEntry
		if migratedLegacy && !legacyConnectionRequiredByAnotherProject(global, projectIDValue, value) {
			delete(global.LegacyConnections, value)
		}
		if err := config.WriteGlobal(path, global); err != nil {
			return err
		}
		fmt.Fprintf(runtime.Out, "Default source for project %s set to %s\n", projectIDValue, value)
		return nil
	default:
		return errors.New("unsupported configuration key; use config-app, database-app, snapshots-dir, postgres-tools-mode, postgres-docker-image, postgres-bin-dirs, project-snapshots-dir, default-source, local-resolver, local-url-var, or local-driver-var")
	}
}

func (runtime *Runtime) configProject(requested string) (config.Global, string, string, string, error) {
	if requested != "" {
		if err := validateProjectID(requested); err != nil {
			return config.Global{}, "", "", "", err
		}
		global, path, err := runtime.loadGlobalConfig()
		if err != nil {
			return config.Global{}, "", "", "", err
		}
		projectEntry, exists := global.Projects[requested]
		if !exists {
			return config.Global{}, "", "", "", fmt.Errorf("project %q was not found", requested)
		}
		return global, path, requested, projectEntry.Directory, nil
	}
	env, err := runtime.load(true)
	if err != nil {
		return config.Global{}, "", "", "", err
	}
	projectIDValue := env.effective.ProjectID
	if projectIDValue == "" {
		projectIDValue = env.effective.Project.Project
	}
	if projectIDValue == "" {
		projectIDValue = projectID(filepath.Base(env.context.Root))
	}
	path, err := config.GlobalPath()
	if err != nil {
		return config.Global{}, "", "", "", err
	}
	return env.effective.Global, path, projectIDValue, env.context.Root, nil
}

func legacyConnectionRequiredByAnotherProject(global config.Global, selectedProject, profile string) bool {
	for projectIDValue, projectEntry := range global.Projects {
		if projectIDValue == selectedProject || projectEntry.DefaultSource != profile {
			continue
		}
		if _, migrated := projectEntry.Connections[profile]; !migrated {
			return true
		}
	}
	return false
}
