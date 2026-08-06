package snapshot

import (
	"time"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

type Metadata struct {
	Driver        connection.Driver `json:"driver"`
	Host          string            `json:"host"`
	Database      string            `json:"database"`
	Profile       string            `json:"profile,omitempty"`
	Project       string            `json:"project,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	Size          int64             `json:"size"`
	ClientVersion string            `json:"client_version,omitempty"`
	ClientPath    string            `json:"client_path,omitempty"`
	ServerVersion string            `json:"source_server_version,omitempty"`
	DumpFormat    string            `json:"dump_format,omitempty"`
	Checksum      string            `json:"sha256"`
}

type Record struct {
	Path         string   `json:"path"`
	MetadataPath string   `json:"metadata_path"`
	Metadata     Metadata `json:"metadata"`
}
