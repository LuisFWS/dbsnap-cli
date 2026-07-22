package config

type ConnectionProfile struct {
	URL string `yaml:"url"`
}

type Local struct {
	Resolver  string `yaml:"resolver"`
	URLVar    string `yaml:"url_var"`
	DriverVar string `yaml:"driver_var"`
}

type Project struct {
	Directory     string `yaml:"directory"`
	DefaultSource string `yaml:"default_source"`
	Local         Local  `yaml:"local"`
}

type Global struct {
	Storage struct {
		SnapshotsDir string `yaml:"snapshots_dir"`
	} `yaml:"storage"`
	Connections map[string]ConnectionProfile `yaml:"connections"`
	Projects    map[string]Project           `yaml:"projects"`
}

type ProjectFile struct {
	Project      string `yaml:"project"`
	Local        *Local `yaml:"local"`
	SnapshotsDir string `yaml:"snapshots_dir"`
}

type Effective struct {
	Global        Global
	Project       ProjectFile
	ProjectID     string
	SnapshotsDir  string
	DefaultSource string
	Local         Local
}
