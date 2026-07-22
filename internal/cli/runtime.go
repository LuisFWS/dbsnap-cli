package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/LuisFWS/dbs/internal/connection"
	"github.com/LuisFWS/dbs/internal/operations"
	"github.com/LuisFWS/dbs/internal/project"
	"github.com/LuisFWS/dbs/internal/secrets"
	"github.com/LuisFWS/dbs/internal/snapshot"
	"github.com/LuisFWS/dbs/internal/ui"
	"golang.org/x/term"
)

type Runtime struct {
	In       io.Reader
	Out      io.Writer
	ErrOut   io.Writer
	Getwd    func() (string, error)
	LookPath func(string) (string, error)
	reader   *bufio.Reader
}

type environment struct {
	context   *project.Context
	effective config.Effective
	store     snapshot.Store
}

func NewRuntime(in io.Reader, out, errOut io.Writer) *Runtime {
	return &Runtime{In: in, Out: out, ErrOut: errOut, Getwd: os.Getwd, LookPath: exec.LookPath}
}

func (runtime *Runtime) load(requireProject bool) (environment, error) {
	workingDirectory, err := runtime.Getwd()
	if err != nil {
		return environment{}, errors.New("could not determine the current directory")
	}
	var contextValue *project.Context
	projectPath := ""
	discovered, discoverErr := project.Discover(workingDirectory)
	if discoverErr == nil {
		contextValue = &discovered
		projectPath = discovered.ProjectFile
	} else if requireProject {
		return environment{}, discoverErr
	}
	effective, err := config.Load("", projectPath)
	if err != nil {
		return environment{}, err
	}
	snapshotsDir := effective.SnapshotsDir
	if snapshotsDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return environment{}, errors.New("snapshot directory is not configured")
		}
		snapshotsDir = filepath.Join(home, "DatabaseBackups")
	}
	snapshotsDir, err = expandUserPath(snapshotsDir)
	if err != nil {
		return environment{}, err
	}
	return environment{context: contextValue, effective: effective, store: snapshot.Store{Root: snapshotsDir}}, nil
}

func (runtime *Runtime) resolveProfile(effective config.Effective, name string) (connection.Connection, error) {
	profile, ok := effective.Connections[name]
	if !ok || profile.URL == "" {
		if effective.ProjectID == "" {
			return connection.Connection{}, errors.New("a project is required to select a connection profile")
		}
		return connection.Connection{}, fmt.Errorf("connection profile %q was not found in project %q", name, effective.ProjectID)
	}
	value, err := (secrets.Resolver{}).Resolve(profile.URL)
	if err != nil {
		return connection.Connection{}, err
	}
	return connection.Parse(value)
}

func (runtime *Runtime) resolveLocal(env environment) (connection.Connection, error) {
	if env.context == nil {
		return connection.Connection{}, errors.New("a local project database is required")
	}
	return project.ResolveLocal(*env.context, env.effective.Local)
}

func (runtime *Runtime) engine(env environment, profile string) operations.Engine {
	projectID := env.effective.ProjectID
	return operations.Engine{
		Clients: operations.DefaultClientFactory,
		Store:   env.store,
		Metadata: snapshot.Metadata{
			Profile: profile, Project: projectID, ClientVersion: "unknown",
		},
	}
}

func (runtime *Runtime) policy(assumeYes bool) operations.Policy {
	return operations.Policy{AssumeYes: assumeYes, Confirm: runtime.confirm, PromptText: runtime.prompt}
}

func (runtime *Runtime) confirm(message string) (bool, error) {
	value, err := runtime.prompt(message + " [y/N]")
	if err != nil {
		return false, err
	}
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "y" || value == "yes", nil
}

func (runtime *Runtime) prompt(message string) (string, error) {
	fmt.Fprintf(runtime.Out, "%s: ", message)
	if runtime.reader == nil {
		runtime.reader = bufio.NewReader(runtime.In)
	}
	value, err := runtime.reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.New("could not read confirmation")
	}
	return strings.TrimSpace(value), nil
}

func (runtime *Runtime) promptSensitive(message string) (string, error) {
	fmt.Fprintf(runtime.Out, "%s: ", message)
	if input, ok := runtime.In.(*os.File); ok && term.IsTerminal(int(input.Fd())) {
		value, err := term.ReadPassword(int(input.Fd()))
		fmt.Fprintln(runtime.Out)
		if err != nil {
			return "", errors.New("could not read the connection value")
		}
		return strings.TrimSpace(string(value)), nil
	}
	if runtime.reader == nil {
		runtime.reader = bufio.NewReader(runtime.In)
	}
	value, err := runtime.reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.New("could not read the connection value")
	}
	return strings.TrimSpace(value), nil
}

func (runtime *Runtime) printPlan(title string, source, destination *connection.Connection, file string) {
	fmt.Fprintf(runtime.Out, "%s\n", title)
	if source != nil {
		fmt.Fprintf(runtime.Out, "  source: %s %s/%s\n", source.Driver, source.MaskedHost(), source.Database)
	}
	if destination != nil {
		fmt.Fprintf(runtime.Out, "  destination: %s %s/%s\n", destination.Driver, destination.MaskedHost(), destination.Database)
	}
	if file != "" {
		fmt.Fprintf(runtime.Out, "  snapshot: %s\n", file)
	}
}

func (runtime *Runtime) resolveSnapshot(store snapshot.Store, value string) (string, error) {
	if filepath.IsAbs(value) {
		return value, nil
	}
	if info, err := os.Stat(value); err == nil && !info.IsDir() {
		absolute, err := filepath.Abs(value)
		if err == nil {
			return absolute, nil
		}
	}
	records, err := store.List()
	if err != nil {
		return "", err
	}
	var matches []string
	for _, record := range records {
		base := filepath.Base(record.Path)
		if base == value || strings.TrimSuffix(base, filepath.Ext(base)) == value {
			matches = append(matches, record.Path)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return "", errors.New("snapshot name is ambiguous; use its full path")
	}
	return "", fmt.Errorf("snapshot %q was not found", value)
}

func sortedProfileNames(connections map[string]config.ConnectionProfile) []string {
	names := make([]string, 0, len(connections))
	for name := range connections {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func selectProject(env *environment, requested string) (config.Project, error) {
	projectIDValue := strings.TrimSpace(requested)
	if projectIDValue == "" {
		projectIDValue = env.effective.ProjectID
	}
	if projectIDValue == "" {
		return config.Project{}, errors.New("a project is required; run inside a configured project or pass --project")
	}
	projectEntry, exists := env.effective.Global.Projects[projectIDValue]
	if !exists {
		return config.Project{}, fmt.Errorf("project %q was not found", projectIDValue)
	}
	env.effective.ProjectID = projectIDValue
	env.effective.DefaultSource = projectEntry.DefaultSource
	env.effective.Connections = env.effective.Global.ConnectionsForProject(projectIDValue)
	return projectEntry, nil
}

func expandUserPath(value string) (string, error) {
	if value == "~" || strings.HasPrefix(value, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("could not expand the user directory")
		}
		if value == "~" {
			return home, nil
		}
		return filepath.Join(home, strings.TrimPrefix(value, "~/")), nil
	}
	return value, nil
}

func (runtime *Runtime) runInteractiveAction(ctx context.Context, action string) error {
	switch action {
	case "pull":
		profile, err := ui.Prompt("Source profile (leave blank for project default)")
		if err != nil {
			return err
		}
		return runtime.runPull(ctx, profile, false)
	case "snapshot":
		profile, err := ui.Prompt("Source profile (leave blank for project default)")
		if err != nil {
			return err
		}
		return runtime.runSnapshot(ctx, profile, "")
	case "restore":
		path, err := ui.Prompt("Snapshot path or name")
		if err != nil {
			return err
		}
		profile, err := ui.Prompt("Destination profile (leave blank for local)")
		if err != nil {
			return err
		}
		return runtime.runRestore(ctx, path, profile, "", false)
	case "list":
		return runtime.runList()
	case "connections":
		return runtime.runConnections("")
	case "init":
		return runtime.runInit()
	case "doctor":
		return runtime.runDoctor()
	default:
		return nil
	}
}

func (runtime *Runtime) interactiveSummary() string {
	env, err := runtime.load(false)
	if err != nil {
		return "Configuration unavailable: " + err.Error()
	}
	if env.context == nil {
		return "No project detected; pass --project to select a configured project."
	}
	projectName := env.effective.ProjectID
	if projectName == "" {
		projectName = filepath.Base(env.context.Root)
	}
	local, err := runtime.resolveLocal(env)
	if err != nil {
		return fmt.Sprintf("Project: %s\nLocal database: unavailable", projectName)
	}
	return fmt.Sprintf("Project: %s\nLocal database: %s %s/%s", projectName, local.Driver, local.MaskedHost(), local.Database)
}
