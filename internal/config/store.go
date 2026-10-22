package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

func Load(globalPath, projectPath string) (Effective, error) {
	if globalPath == "" {
		var err error
		globalPath, err = GlobalPath()
		if err != nil {
			return Effective{}, err
		}
	}
	var global Global
	if err := readYAML(globalPath, &global); err != nil {
		return Effective{}, fmt.Errorf("read global configuration: %w", err)
	}
	if err := validateGlobalSSH(global); err != nil {
		return Effective{}, err
	}
	if err := validateCommands(global.Commands); err != nil {
		return Effective{}, fmt.Errorf("global configuration: %w", err)
	}
	for projectIDValue, project := range global.Projects {
		if err := validateCommands(project.Commands); err != nil {
			return Effective{}, fmt.Errorf("global project %q: %w", projectIDValue, err)
		}
	}

	var project ProjectFile
	if projectPath != "" {
		data, err := os.ReadFile(projectPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Effective{}, fmt.Errorf("read project configuration: %w", err)
		}
		if err == nil {
			if err := rejectProjectSecrets(data); err != nil {
				return Effective{}, err
			}
			decoder := yaml.NewDecoder(bytes.NewReader(data))
			decoder.KnownFields(true)
			if err := decoder.Decode(&project); err != nil {
				return Effective{}, errors.New("project configuration YAML is invalid or contains unsupported fields")
			}
			if err := validateProjectConnections(project.Connections); err != nil {
				return Effective{}, err
			}
			if err := validateCommands(project.Commands); err != nil {
				return Effective{}, err
			}
		}
	}

	effective := Effective{
		Global: global, Project: project, ProjectID: project.Project,
		SnapshotsDir: global.Storage.SnapshotsDir,
	}
	globalProject, found := global.Projects[effective.ProjectID]
	if !found && projectPath != "" {
		effective.ProjectID, globalProject, found = findProjectByDirectory(global.Projects, filepath.Dir(projectPath))
	}
	if found {
		effective.DefaultSource = globalProject.DefaultSource
		effective.Connections = MergeConnections(global.ConnectionsForProject(effective.ProjectID), project.Connections)
		effective.Local = globalProject.Local
	} else {
		effective.Connections = MergeConnections(nil, project.Connections)
	}
	commandCount := len(global.Commands) + len(globalProject.Commands) + len(project.Commands)
	if commandCount > 0 {
		effective.Commands = make(map[string]string, commandCount)
		for name, command := range global.Commands {
			effective.Commands[name] = command
		}
		if found {
			for name, command := range globalProject.Commands {
				effective.Commands[name] = command
			}
		}
		for name, command := range project.Commands {
			effective.Commands[name] = command
		}
	}
	if project.Local != nil {
		effective.Local = mergeLocal(effective.Local, *project.Local)
	}
	if project.SnapshotsDir != "" {
		effective.SnapshotsDir = project.SnapshotsDir
	}
	return effective, nil
}

func findProjectByDirectory(projects map[string]Project, directory string) (string, Project, bool) {
	target, err := filepath.Abs(directory)
	if err != nil {
		return "", Project{}, false
	}
	for id, project := range projects {
		candidate := project.Directory
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		if candidate == "~" || strings.HasPrefix(candidate, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				continue
			}
			candidate = filepath.Join(home, strings.TrimPrefix(candidate, "~/"))
		}
		candidate, err = filepath.Abs(candidate)
		if err == nil && filepath.Clean(candidate) == filepath.Clean(target) {
			return id, project, true
		}
	}
	return "", Project{}, false
}

func GlobalPath() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base != "" {
		return filepath.Join(base, "dbs", "config.yml"), nil
	}
	home, err := os.UserHomeDir()
	if err == nil {
		return filepath.Join(home, ".config", "dbs", "config.yml"), nil
	}
	base, err = os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user configuration directory: %w", err)
	}
	return filepath.Join(base, "dbs", "config.yml"), nil
}

func mergeLocal(base, override Local) Local {
	if override.Resolver != "" {
		base.Resolver = override.Resolver
	}
	if override.URLVar != "" {
		base.URLVar = override.URLVar
	}
	if override.DriverVar != "" {
		base.DriverVar = override.DriverVar
	}
	return base
}

func WriteGlobal(path string, global Global) error {
	if path == "" {
		return errors.New("global configuration path is required")
	}
	if err := validateGlobalSSH(global); err != nil {
		return err
	}
	if err := validateCommands(global.Commands); err != nil {
		return err
	}
	for projectIDValue, project := range global.Projects {
		if err := validateCommands(project.Commands); err != nil {
			return fmt.Errorf("global project %q: %w", projectIDValue, err)
		}
	}
	data, err := yaml.Marshal(global)
	if err != nil {
		return fmt.Errorf("encode global configuration: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create configuration directory: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return fmt.Errorf("create temporary configuration: %w", err)
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return fmt.Errorf("secure temporary configuration: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return fmt.Errorf("write global configuration: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close global configuration: %w", err)
	}
	if err := os.Rename(temporaryName, path); err != nil {
		return fmt.Errorf("replace global configuration: %w", err)
	}
	return os.Chmod(path, 0o600)
}

func WriteProject(path string, project ProjectFile) error {
	if path == "" {
		return errors.New("project configuration path is required")
	}
	if err := validateCommands(project.Commands); err != nil {
		return err
	}
	if err := validateProjectConnections(project.Connections); err != nil {
		return err
	}
	data, err := yaml.Marshal(project)
	if err != nil {
		return errors.New("could not encode project configuration")
	}
	if err := rejectProjectSecrets(data); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return errors.New("could not create the project configuration directory")
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".dbsync-*")
	if err != nil {
		return errors.New("could not create temporary project configuration")
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(0o644); err != nil {
		temporary.Close()
		return errors.New("could not set project configuration permissions")
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return errors.New("could not write project configuration")
	}
	if err := temporary.Close(); err != nil {
		return errors.New("could not close project configuration")
	}
	if err := os.Rename(temporaryName, path); err != nil {
		return errors.New("could not finalize project configuration")
	}
	return nil
}

func validateProjectConnections(connections map[string]ConnectionProfile) error {
	if err := validateSSH(connections); err != nil {
		return err
	}
	for _, profile := range connections {
		if !strings.HasPrefix(strings.TrimSpace(profile.URL), "op://") {
			return errors.New("project connections may contain only op:// references; store direct URLs in the global project configuration")
		}
	}
	return nil
}

func validateGlobalSSH(global Global) error {
	if err := validateSSH(global.LegacyConnections); err != nil {
		return err
	}
	for _, project := range global.Projects {
		if err := validateSSH(project.Connections); err != nil {
			return err
		}
	}
	return nil
}

func validateSSH(profiles map[string]ConnectionProfile) error {
	for _, profile := range profiles {
		if profile.SSH != nil {
			if err := profile.SSH.Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCommands(commands map[string]string) error {
	for name, command := range commands {
		if err := ValidateCommandName(name); err != nil {
			return fmt.Errorf("invalid project command %q: %w", name, err)
		}
		if strings.TrimSpace(command) == "" {
			return fmt.Errorf("project command %q cannot be empty", name)
		}
	}
	return nil
}

func readYAML(path string, destination any) error {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(destination); err != nil {
		return errors.New("configuration YAML is invalid or contains unsupported fields")
	}
	return nil
}

func rejectProjectSecrets(data []byte) error {
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return fmt.Errorf("parse project configuration: %w", err)
	}
	if hasProjectSecret(&node, "") {
		return errors.New("project configuration contains a connection value outside the connections mapping")
	}
	return nil
}

func hasProjectSecret(node *yaml.Node, key string) bool {
	if node.Kind == yaml.ScalarNode {
		value := strings.ToLower(strings.TrimSpace(node.Value))
		return strings.EqualFold(key, "url") || strings.HasPrefix(value, "op://") ||
			strings.HasPrefix(value, "postgres://") || strings.HasPrefix(value, "postgresql://") ||
			strings.HasPrefix(value, "mysql://") || strings.HasPrefix(value, "mariadb://")
	}
	if node.Kind == yaml.MappingNode {
		for index := 0; index+1 < len(node.Content); index += 2 {
			if node.Content[index].Value == "connections" {
				continue
			}
			if hasProjectSecret(node.Content[index+1], node.Content[index].Value) {
				return true
			}
		}
		return false
	}
	for _, child := range node.Content {
		if hasProjectSecret(child, key) {
			return true
		}
	}
	return false
}
