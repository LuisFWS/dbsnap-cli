package config

import (
	"errors"
	"regexp"

	"gopkg.in/yaml.v3"
)

var commandNamePattern = regexp.MustCompile(`^[a-z0-9_-]+$`)

func ValidateCommandName(name string) error {
	if !commandNamePattern.MatchString(name) {
		return errors.New("command name may contain only lowercase letters, numbers, hyphens, and underscores")
	}
	return nil
}

type ConnectionProfile struct {
	URL string `yaml:"url"`
}

type Local struct {
	Resolver  string `yaml:"resolver,omitempty"`
	URLVar    string `yaml:"url_var,omitempty"`
	DriverVar string `yaml:"driver_var,omitempty"`
}

func (local *Local) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		if node.Value != "auto" {
			return errors.New("local resolver must be auto or a mapping")
		}
		*local = Local{Resolver: "auto"}
		return nil
	}
	if node.Kind != yaml.MappingNode {
		return errors.New("local configuration must be a mapping")
	}
	var result Local
	for index := 0; index+1 < len(node.Content); index += 2 {
		key := node.Content[index].Value
		value := node.Content[index+1]
		if value.Kind != yaml.ScalarNode {
			return errors.New("local configuration values must be strings")
		}
		switch key {
		case "resolver":
			result.Resolver = value.Value
		case "url_var":
			result.URLVar = value.Value
		case "driver_var":
			result.DriverVar = value.Value
		default:
			return errors.New("local configuration contains unsupported fields")
		}
	}
	*local = result
	return nil
}

type Project struct {
	Directory     string                       `yaml:"directory,omitempty"`
	DefaultSource string                       `yaml:"default_source,omitempty"`
	Connections   map[string]ConnectionProfile `yaml:"connections,omitempty"`
	Local         Local                        `yaml:"local,omitempty"`
	Commands      map[string]string            `yaml:"commands,omitempty"`
}

type DatabaseClients struct {
	Mode        string   `yaml:"mode,omitempty"`
	DockerImage string   `yaml:"docker_image,omitempty"`
	BinDirs     []string `yaml:"bin_dirs,omitempty"`
}

type Clients struct {
	Postgres DatabaseClients `yaml:"postgres,omitempty"`
}

type Global struct {
	Storage struct {
		SnapshotsDir string `yaml:"snapshots_dir"`
	} `yaml:"storage,omitempty"`
	LegacyConnections map[string]ConnectionProfile `yaml:"connections,omitempty"`
	Projects          map[string]Project           `yaml:"projects,omitempty"`
	Clients           Clients                      `yaml:"clients,omitempty"`
	Commands          map[string]string            `yaml:"commands,omitempty"`
}

type ProjectFile struct {
	Project      string                       `yaml:"project"`
	Local        *Local                       `yaml:"local,omitempty"`
	SnapshotsDir string                       `yaml:"snapshots_dir,omitempty"`
	Connections  map[string]ConnectionProfile `yaml:"connections,omitempty"`
	Commands     map[string]string            `yaml:"commands,omitempty"`
}

type Effective struct {
	Global        Global
	Project       ProjectFile
	ProjectID     string
	SnapshotsDir  string
	DefaultSource string
	Connections   map[string]ConnectionProfile
	Local         Local
	Commands      map[string]string
}

func (global Global) ConnectionsForProject(projectID string) map[string]ConnectionProfile {
	project, exists := global.Projects[projectID]
	if !exists {
		return nil
	}
	connections := project.Connections
	if project.DefaultSource == "" {
		return connections
	}
	if _, exists := connections[project.DefaultSource]; exists {
		return connections
	}
	legacy, exists := global.LegacyConnections[project.DefaultSource]
	if !exists {
		return connections
	}
	result := make(map[string]ConnectionProfile, len(connections)+1)
	for name, profile := range connections {
		result[name] = profile
	}
	result[project.DefaultSource] = legacy
	return result
}

func MergeConnections(base, override map[string]ConnectionProfile) map[string]ConnectionProfile {
	if len(base)+len(override) == 0 {
		return nil
	}
	result := make(map[string]ConnectionProfile, len(base)+len(override))
	for name, profile := range base {
		result[name] = profile
	}
	for name, profile := range override {
		result[name] = profile
	}
	return result
}
