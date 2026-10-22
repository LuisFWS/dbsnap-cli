package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
)

var postgresVersionPattern = regexp.MustCompile(`(?i)postgres(?:ql)?[^0-9]*(\d+)(?:\.(\d+))?`)
var numericVersionPattern = regexp.MustCompile(`^\s*(\d+)(?:\.\d+)?`)

type PostgresToolchain struct {
	BinDir         string
	PgDump         string
	PgRestore      string
	Psql           string
	Version        string
	RestoreVersion string
	PsqlVersion    string
	Major          int
	Configured     bool
}

type PostgresServerVersion struct {
	Number string
	Major  int
}

func DiscoverPostgresToolchains(ctx context.Context, configured []string) ([]PostgresToolchain, error) {
	directories := postgresCandidateDirectories(configured)
	toolchains := make([]PostgresToolchain, 0, len(directories))
	seenExecutables := map[string]bool{}
	seenExecutableFiles := []os.FileInfo{}
	configuredDirectories := make(map[string]struct{}, len(configured))
	for _, directory := range configured {
		if expanded := expandClientDirectory(directory); expanded != "" {
			configuredDirectories[filepath.Clean(expanded)] = struct{}{}
		}
	}
	for _, directory := range directories {
		toolchain, ok := inspectPostgresToolchain(ctx, directory)
		if !ok {
			continue
		}
		identity := canonicalExecutable(toolchain.PgDump)
		info, _ := os.Stat(toolchain.PgDump)
		if seenExecutables[identity] || sameExecutableFile(info, seenExecutableFiles) {
			continue
		}
		seenExecutables[identity] = true
		if info != nil {
			seenExecutableFiles = append(seenExecutableFiles, info)
		}
		_, toolchain.Configured = configuredDirectories[filepath.Clean(directory)]
		toolchains = append(toolchains, toolchain)
	}
	if len(toolchains) == 0 {
		return nil, errors.New("no complete PostgreSQL client installation was found (pg_dump, pg_restore, and psql must share one directory)")
	}
	return toolchains, nil
}

func sameExecutableFile(candidate os.FileInfo, seen []os.FileInfo) bool {
	if candidate == nil {
		return false
	}
	for _, existing := range seen {
		if os.SameFile(candidate, existing) {
			return true
		}
	}
	return false
}

func canonicalExecutable(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}

func SelectPostgresToolchain(toolchains []PostgresToolchain, serverMajor int) (PostgresToolchain, error) {
	for _, toolchain := range toolchains {
		if toolchain.Major == serverMajor {
			return toolchain, nil
		}
	}
	versions := make([]int, 0, len(toolchains))
	seen := map[int]bool{}
	for _, toolchain := range toolchains {
		if seen[toolchain.Major] {
			continue
		}
		seen[toolchain.Major] = true
		versions = append(versions, toolchain.Major)
	}
	sort.Ints(versions)
	labels := make([]string, 0, len(versions))
	for _, version := range versions {
		labels = append(labels, strconv.Itoa(version))
	}
	return PostgresToolchain{}, fmt.Errorf("PostgreSQL server %d requires client tools from major version %d; installed complete versions: %s", serverMajor, serverMajor, strings.Join(labels, ", "))
}

func QueryPostgresServerVersion(ctx context.Context, value connection.Connection, toolchains []PostgresToolchain) (PostgresServerVersion, error) {
	environment, err := postgresEnvironment(value)
	if err != nil {
		return PostgresServerVersion{}, err
	}
	if len(toolchains) == 0 {
		return PostgresServerVersion{}, errors.New("cannot inspect PostgreSQL server version without psql")
	}
	toolchain := newestPostgresToolchain(toolchains)
	args := []string{"--no-psqlrc", "--tuples-only", "--no-align", "--set=ON_ERROR_STOP=1"}
	args = appendConnectionArgs(args, value)
	args = append(args, "--dbname="+value.Database, "--command=SHOW server_version_num")
	command := exec.CommandContext(ctx, toolchain.Psql, args...)
	command.Env = mergeEnvironment(os.Environ(), environment)
	output, err := command.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if len(detail) > 500 {
			detail = detail[:500]
		}
		if detail != "" {
			return PostgresServerVersion{}, fmt.Errorf("could not read PostgreSQL server version with %s: %s", toolchain.Psql, detail)
		}
		return PostgresServerVersion{}, fmt.Errorf("could not read PostgreSQL server version with %s: %w", toolchain.Psql, err)
	}
	return parsePostgresServerVersionOutput(output)
}

func parsePostgresServerVersionOutput(output []byte) (PostgresServerVersion, error) {
	number := strings.TrimSpace(string(output))
	parsed, err := strconv.Atoi(number)
	if err != nil || parsed < 90000 {
		return PostgresServerVersion{}, errors.New("PostgreSQL returned an invalid server version")
	}
	return PostgresServerVersion{Number: postgresVersionNumber(number), Major: parsed / 10000}, nil
}

func postgresVersionNumber(value string) string {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return value
	}
	major := parsed / 10000
	if major >= 10 {
		return fmt.Sprintf("%d.%d", major, parsed%10000)
	}
	minor := (parsed / 100) % 100
	patch := parsed % 100
	return fmt.Sprintf("%d.%d.%d", major, minor, patch)
}

func postgresCandidateDirectories(configured []string) []string {
	directories := make([]string, 0, len(configured)+16)
	for _, directory := range configured {
		directories = append(directories, expandClientDirectory(directory))
	}
	directories = append(directories, filepath.SplitList(os.Getenv("PATH"))...)
	patterns := []string{}
	switch runtime.GOOS {
	case "darwin":
		patterns = []string{
			"/opt/homebrew/opt/libpq/bin",
			"/usr/local/opt/libpq/bin",
			"/opt/homebrew/opt/postgresql@*/bin",
			"/usr/local/opt/postgresql@*/bin",
			"/Applications/Postgres.app/Contents/Versions/*/bin",
			"/Library/PostgreSQL/*/bin",
			"/Users/Shared/Herd/services/postgresql/*/bin",
		}
	case "linux":
		patterns = []string{"/usr/lib/postgresql/*/bin", "/usr/pgsql-*/bin"}
	}
	for _, pattern := range patterns {
		matches, _ := filepath.Glob(pattern)
		directories = append(directories, matches...)
	}
	return uniqueDirectories(directories)
}

func inspectPostgresToolchain(ctx context.Context, directory string) (PostgresToolchain, bool) {
	pgDump := clientExecutable(directory, "pg_dump")
	pgRestore := clientExecutable(directory, "pg_restore")
	psql := clientExecutable(directory, "psql")
	if pgDump == "" || pgRestore == "" || psql == "" {
		return PostgresToolchain{}, false
	}
	output, err := exec.CommandContext(ctx, pgDump, "--version").Output()
	if err != nil {
		return PostgresToolchain{}, false
	}
	version := strings.TrimSpace(string(output))
	major, ok := parsePostgresMajor(version)
	if !ok {
		return PostgresToolchain{}, false
	}
	restoreOutput, err := exec.CommandContext(ctx, pgRestore, "--version").Output()
	if err != nil {
		return PostgresToolchain{}, false
	}
	psqlOutput, err := exec.CommandContext(ctx, psql, "--version").Output()
	if err != nil {
		return PostgresToolchain{}, false
	}
	restoreVersion := strings.TrimSpace(string(restoreOutput))
	psqlVersion := strings.TrimSpace(string(psqlOutput))
	restoreMajor, restoreOK := parsePostgresMajor(restoreVersion)
	psqlMajor, psqlOK := parsePostgresMajor(psqlVersion)
	if !restoreOK || !psqlOK || restoreMajor != major || psqlMajor != major {
		return PostgresToolchain{}, false
	}
	return PostgresToolchain{
		BinDir: directory, PgDump: pgDump, PgRestore: pgRestore, Psql: psql,
		Version: version, RestoreVersion: restoreVersion, PsqlVersion: psqlVersion, Major: major,
	}, true
}

func parsePostgresMajor(value string) (int, bool) {
	match := postgresVersionPattern.FindStringSubmatch(value)
	if len(match) < 2 {
		match = numericVersionPattern.FindStringSubmatch(value)
	}
	if len(match) < 2 {
		return 0, false
	}
	major, err := strconv.Atoi(match[1])
	return major, err == nil
}

func ParsePostgresMajor(value string) (int, bool) {
	return parsePostgresMajor(value)
}

func newestPostgresToolchain(toolchains []PostgresToolchain) PostgresToolchain {
	result := toolchains[0]
	for _, candidate := range toolchains[1:] {
		if candidate.Major > result.Major {
			result = candidate
		}
	}
	return result
}

func clientExecutable(directory, name string) string {
	candidates := []string{filepath.Join(directory, name)}
	if runtime.GOOS == "windows" {
		candidates = append(candidates, filepath.Join(directory, name+".exe"))
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func expandClientDirectory(value string) string {
	value = strings.TrimSpace(value)
	if value == "~" || strings.HasPrefix(value, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		return filepath.Join(home, strings.TrimPrefix(value, "~/"))
	}
	return value
}

func uniqueDirectories(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		clean := filepath.Clean(value)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		result = append(result, clean)
	}
	return result
}
