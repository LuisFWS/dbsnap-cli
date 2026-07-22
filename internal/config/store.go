package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

func Load(globalPath, projectPath string) (Effective, error) {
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
			if err := yaml.Unmarshal(data, &project); err != nil {
				return Effective{}, fmt.Errorf("parse project configuration: %w", err)
			}
		}
	}

	effective := Effective{Global: global, Project: project, SnapshotsDir: global.Storage.SnapshotsDir}
	if project.SnapshotsDir != "" {
		effective.SnapshotsDir = project.SnapshotsDir
	}
	return effective, nil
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
	return yaml.Unmarshal(data, destination)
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
		return key == "url" || strings.HasPrefix(node.Value, "op://")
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
