package snapshot

import (
	"time"

	"github.com/LuisFWS/dbs/internal/connection"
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
	Checksum      string            `json:"sha256"`
}

type Record struct {
	Path         string   `json:"path"`
	MetadataPath string   `json:"metadata_path"`
	Metadata     Metadata `json:"metadata"`
}
