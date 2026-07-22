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
		}
	}

	effective := Effective{
		Global: global, Project: project, ProjectID: project.Project,
		SnapshotsDir: global.Storage.SnapshotsDir,
	}
	if globalProject, ok := global.Projects[project.Project]; ok {
		effective.DefaultSource = globalProject.DefaultSource
		effective.Local = globalProject.Local
	}
	if project.Local != nil {
		effective.Local = mergeLocal(effective.Local, *project.Local)
	}
	if project.SnapshotsDir != "" {
		effective.SnapshotsDir = project.SnapshotsDir
	}
	return effective, nil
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
		return errors.New("project configuration cannot contain remote URLs or 1Password references")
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
			if hasProjectSecret(node.Content[index+1], node.Content[index].Value) {
				return true
			}
		}
	}
	for _, child := range node.Content {
		if hasProjectSecret(child, key) {
			return true
		}
	}
	return false
}
