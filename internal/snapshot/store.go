package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

type Store struct {
	Root string
	Now  func() time.Time
}

func (store Store) Save(file string, metadata Metadata) (Record, error) {
	if store.Root == "" {
		return Record{}, errors.New("snapshot directory is required")
	}
	size, checksum, err := inspectDump(file)
	if err != nil {
		return Record{}, err
	}
	metadata.Size = size
	metadata.Checksum = checksum
	if metadata.CreatedAt.IsZero() {
		now := time.Now
		if store.Now != nil {
			now = store.Now
		}
		metadata.CreatedAt = now().UTC()
	}

	group := metadata.Project
	if group == "" {
		group = metadata.Profile
	}
	if group == "" {
		group = "snapshots"
	}
	directory := filepath.Join(store.Root, safeSegment(group))
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return Record{}, errors.New("could not create the snapshot directory")
	}
	extension := ".sql"
	if metadata.Driver == connection.DriverPostgres {
		extension = ".dump"
	}
	base := snapshotBaseName(metadata)
	destination, err := availablePath(directory, base, extension)
	if err != nil {
		return Record{}, err
	}
	if err := os.Rename(file, destination); err != nil {
		return Record{}, errors.New("could not move the validated snapshot")
	}
	if err := os.Chmod(destination, 0o600); err != nil {
		return Record{}, errors.New("could not secure the snapshot file")
	}
	metadataPath := destination + ".meta.json"
	if err := writeMetadata(metadataPath, metadata); err != nil {
		_ = os.Rename(destination, file)
		return Record{}, err
	}
	return Record{Path: destination, MetadataPath: metadataPath, Metadata: metadata}, nil
}

func (store Store) List() ([]Record, error) {
	var records []Record
	err := filepath.WalkDir(store.Root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".meta.json") {
			return nil
		}
		metadata, err := ReadMetadata(path)
		if err != nil {
			return err
		}
		records = append(records, Record{
			Path: strings.TrimSuffix(path, ".meta.json"), MetadataPath: path, Metadata: metadata,
		})
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return []Record{}, nil
	}
	return records, err
}

func ReadMetadata(path string) (Metadata, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Metadata{}, errors.New("could not read snapshot metadata")
	}
	var metadata Metadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return Metadata{}, errors.New("snapshot metadata is invalid")
	}
	return metadata, nil
}

func Load(path string) (Record, error) {
	metadataPath := path + ".meta.json"
	metadata, err := ReadMetadata(metadataPath)
	if err != nil {
		return Record{}, err
	}
	size, checksum, err := inspectDump(path)
	if err != nil {
		return Record{}, err
	}
	if size != metadata.Size || checksum != metadata.Checksum {
		return Record{}, errors.New("snapshot size or checksum does not match its metadata")
	}
	return Record{Path: path, MetadataPath: metadataPath, Metadata: metadata}, nil
}

func inspectDump(path string) (int64, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, "", errors.New("snapshot file could not be opened")
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return 0, "", errors.New("snapshot file could not be validated")
	}
	if size == 0 {
		return 0, "", errors.New("snapshot file is empty")
	}
	return size, hex.EncodeToString(hash.Sum(nil)), nil
}

func writeMetadata(path string, metadata Metadata) error {
	data, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return errors.New("could not encode snapshot metadata")
	}
	data = append(data, '\n')
	temporary, err := os.CreateTemp(filepath.Dir(path), ".metadata-*")
	if err != nil {
		return errors.New("could not create snapshot metadata")
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return errors.New("could not secure snapshot metadata")
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return errors.New("could not write snapshot metadata")
	}
	if err := temporary.Close(); err != nil {
		return errors.New("could not close snapshot metadata")
	}
	if err := os.Rename(temporaryName, path); err != nil {
		return errors.New("could not finalize snapshot metadata")
	}
	return nil
}

func snapshotBaseName(metadata Metadata) string {
	project := metadata.Project
	if strings.TrimSpace(project) == "" {
		project = "unassigned"
	}
	profile := metadata.Profile
	if strings.TrimSpace(profile) == "" {
		profile = "unknown"
	}
	return strings.Join([]string{
		metadata.CreatedAt.Format("20060102-150405"),
		safeSegment(project),
		safeSegment(profile),
		safeSegment(metadata.Database),
	}, "--")
}

func availablePath(directory, base, extension string) (string, error) {
	for index := 0; index < 1000; index++ {
		name := base + extension
		if index > 0 {
			name = fmt.Sprintf("%s-%d%s", base, index, extension)
		}
		path := filepath.Join(directory, name)
		_, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			return path, nil
		}
		if err != nil {
			return "", errors.New("could not inspect the snapshot destination")
		}
	}
	return "", errors.New("could not allocate a unique snapshot filename")
}

func safeSegment(value string) string {
	value = strings.TrimSpace(value)
	var builder strings.Builder
	for _, character := range value {
		if unicode.IsLetter(character) || unicode.IsDigit(character) || character == '-' || character == '_' || character == '.' {
			builder.WriteRune(character)
		} else {
			builder.WriteByte('-')
		}
	}
	result := strings.Trim(builder.String(), ".-")
	if result == "" {
		return "database"
	}
	return result
}
