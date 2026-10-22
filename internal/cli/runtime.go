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

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/operations"
	"github.com/LuisFWS/dbsnap-cli/internal/project"
	"github.com/LuisFWS/dbsnap-cli/internal/secrets"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"golang.org/x/term"
)

type Runtime struct {
	In                 io.Reader
	Out                io.Writer
	ErrOut             io.Writer
	Getwd              func() (string, error)
	LookPath           func(string) (string, error)
	RunEditor          func(*exec.Cmd) error
	RunOpen            func(*exec.Cmd) error
	RunProjectCommand  func(*exec.Cmd) error
	Choose             func(string, []ui.Choice) (string, error)
	PromptValue        func(string) (string, error)
	Clients            operations.ClientFactory
	OpenTunnel         func(context.Context, connection.Connection) (connection.Connection, func(), error)
	activeProject      string
	reader             *bufio.Reader
	resultOutput       io.Writer
	resultWriter       *ui.ResultWriter
	directCommand      string
	directCommandHelp  string
	directCommandFlags []string
}

type environment struct {
	context   *project.Context
	effective config.Effective
	store     snapshot.Store
}

func NewRuntime(in io.Reader, out, errOut io.Writer) *Runtime {
	return &Runtime{
		In: in, Out: out, ErrOut: errOut, Getwd: os.Getwd, LookPath: exec.LookPath,
		RunEditor: (*exec.Cmd).Run, RunOpen: (*exec.Cmd).Run, RunProjectCommand: (*exec.Cmd).Run,
		PromptValue: ui.Prompt,
	}
}

func (runtime *Runtime) hasInteractiveInput() bool {
	if runtime.Choose != nil {
		return true
	}
	input, ok := runtime.In.(*os.File)
	return ok && term.IsTerminal(int(input.Fd()))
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
	snapshotsDir, err := resolveSnapshotsDir(effective.SnapshotsDir)
	if err != nil {
		return environment{}, err
	}
	return environment{context: contextValue, effective: effective, store: snapshot.Store{Root: snapshotsDir}}, nil
}

func (runtime *Runtime) environmentForProject(projectIDValue string) (environment, error) {
	env, err := runtime.load(false)
	if err != nil {
		return environment{}, err
	}
	if projectIDValue == "" || projectIDValue == env.effective.ProjectID {
		if _, err := selectProject(&env, projectIDValue); err != nil {
			return environment{}, err
		}
		return env, nil
	}
	projectEntry, exists := env.effective.Global.Projects[projectIDValue]
	if !exists {
		return environment{}, fmt.Errorf("project %q was not found", projectIDValue)
	}
	projectPath := ""
	if projectEntry.Directory != "" {
		directory, err := expandUserPath(projectEntry.Directory)
		if err != nil {
			return environment{}, err
		}
		projectPath = filepath.Join(directory, ".dbsync.yml")
	}
	effective, err := config.Load("", projectPath)
	if err != nil {
		return environment{}, err
	}
	effective.ProjectID = projectIDValue
	effective.DefaultSource = projectEntry.DefaultSource
	effective.Connections = config.MergeConnections(effective.Global.ConnectionsForProject(projectIDValue), effective.Project.Connections)
	snapshotsDir, err := resolveSnapshotsDir(effective.SnapshotsDir)
	if err != nil {
		return environment{}, err
	}
	return environment{effective: effective, store: snapshot.Store{Root: snapshotsDir}}, nil
}

func resolveSnapshotsDir(value string) (string, error) {
	if value == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("snapshot directory is not configured")
		}
		value = filepath.Join(home, "BACKUPS_DB")
	}
	return expandUserPath(value)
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
	resolved, err := connection.Parse(value)
	if err != nil {
		return connection.Connection{}, err
	}
	resolved.SSH = profile.SSH
	if resolved.SSH != nil {
		if _, err := resolved.ForwardAddress(); err != nil {
			return connection.Connection{}, err
		}
	}
	return resolved, nil
}

func (runtime *Runtime) resolveLocal(env environment) (connection.Connection, error) {
	if env.context == nil {
		return connection.Connection{}, errors.New("a local project database is required")
	}
	return project.ResolveLocal(*env.context, env.effective.Local)
}

func (runtime *Runtime) engine(env environment, profile string) operations.Engine {
	clients := runtime.Clients
	if clients == nil {
		clients = operations.DefaultClientFactory
	}
	projectID := env.effective.ProjectID
	return operations.Engine{
		Clients: clients,
		Store:   env.store,
		Metadata: snapshot.Metadata{
			Profile: profile, Project: projectID, ClientVersion: "unknown",
		},
		SafetyMetadata: snapshot.Metadata{
			Profile: "local-before-restore", Project: projectID, ClientVersion: "unknown",
		},
		OnSafetyBackup: func(record snapshot.Record) {
			fmt.Fprintf(runtime.Out, "Safety backup saved: %s\n", record.Path)
		},
	}
}

func (runtime *Runtime) policy(ctx context.Context, assumeYes bool) operations.Policy {
	return operations.Policy{
		AssumeYes: assumeYes,
		Confirm: func(message string) (bool, error) {
			return runtime.confirmContext(ctx, message)
		},
		PromptText: func(message string) (string, error) { return runtime.promptContext(ctx, message) },
	}
}

func (runtime *Runtime) promptContext(ctx context.Context, message string) (string, error) {
	if ctx.Done() == nil {
		return runtime.prompt(message)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	type result struct {
		value string
		err   error
	}
	finished := make(chan result, 1)
	go func() { value, err := runtime.prompt(message); finished <- result{value, err} }()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case read := <-finished:
		return read.value, read.err
	}
}

func (runtime *Runtime) confirm(message string) (bool, error) {
	return runtime.confirmContext(context.Background(), message)
}

func (runtime *Runtime) confirmContext(ctx context.Context, message string) (bool, error) {
	if runtime.resultWriter != nil {
		fmt.Fprintf(runtime.Out, "\n%s\n", ui.RenderSectionTitle("Confirmation"))
	}
	value, err := runtime.promptContext(ctx, message+" [y/N]")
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
	fmt.Fprintln(runtime.Out, ui.RenderSectionTitle("Plan"))
	fmt.Fprintln(runtime.Out, ui.RenderField("Action", strings.TrimPrefix(title, "Plan: ")))
	if source != nil {
		fmt.Fprintln(runtime.Out, ui.RenderField("Source", fmt.Sprintf("%s %s/%s", source.Driver, source.MaskedHost(), source.Database)))
	}
	if destination != nil {
		fmt.Fprintln(runtime.Out, ui.RenderField("Destination", fmt.Sprintf("%s %s/%s", destination.Driver, destination.MaskedHost(), destination.Database)))
	}
	if file != "" {
		fmt.Fprintln(runtime.Out, ui.RenderField("Snapshot", file))
	}
	fmt.Fprintln(runtime.Out)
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
	currentProjectID := env.effective.ProjectID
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
	if projectIDValue != currentProjectID {
		env.effective.Connections = env.effective.Global.ConnectionsForProject(projectIDValue)
	}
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

func (runtime *Runtime) interactiveSummary() string {
	current, err := runtime.load(false)
	if err != nil {
		return "Configuration unavailable: " + err.Error()
	}
	activeProject := runtime.interactiveProjectID()
	if activeProject == "" {
		if current.context == nil {
			return "Active project: none\nDirectory: no project detected\nConfiguration: choose Switch project or initialize a project"
		}
		projectName := current.effective.ProjectID
		if projectName == "" {
			projectName = filepath.Base(current.context.Root)
		}
		return fmt.Sprintf(
			"Detected project: %s\nDirectory: %s\nConfiguration: required\nLocal database: %s",
			projectName,
			current.context.Root,
			interactiveLocalSummary(runtime, current),
		)
	}
	active, err := runtime.environmentForProject(activeProject)
	if err != nil {
		return fmt.Sprintf("Active project: %s\nConfiguration unavailable: %s", activeProject, err)
	}
	projectEntry := active.effective.Global.Projects[activeProject]
	directory := projectEntry.Directory
	if directory == "" {
		directory = "not associated with a directory"
	}
	projectLabel := activeProject
	isCurrent := current.context != nil && current.effective.ProjectID == activeProject
	if isCurrent {
		projectLabel += " (current directory)"
	}

	remoteSummary := "not configured"
	if active.effective.DefaultSource != "" {
		remoteSummary = active.effective.DefaultSource
	}
	connections := sortedProfileNames(active.effective.Connections)
	connectionSummary := "none"
	if len(connections) > 0 {
		connectionSummary = strings.Join(connections, ", ")
	}
	localSummary := "not inspected outside its project directory"
	if isCurrent {
		localSummary = interactiveLocalSummary(runtime, current)
	}
	snapshotSummary := "unavailable"
	if records, err := active.store.List(); err == nil {
		count := 0
		for _, record := range records {
			if record.Metadata.Project == activeProject {
				count++
			}
		}
		snapshotSummary = fmt.Sprintf("%d", count)
	}
	return fmt.Sprintf(
		"Active project: %s\nDirectory: %s\nDefault saved connection: %s\nSaved connections: %s\nLocal database: %s\nSnapshots: %s",
		projectLabel,
		directory,
		remoteSummary,
		connectionSummary,
		localSummary,
		snapshotSummary,
	)
}

func interactiveLocalSummary(runtime *Runtime, env environment) string {
	local, err := runtime.resolveLocal(env)
	if err != nil {
		return "unavailable"
	}
	return fmt.Sprintf("%s %s/%s", local.Driver, local.MaskedHost(), local.Database)
}

func (runtime *Runtime) interactiveProjectName() string {
	if activeProject := runtime.interactiveProjectID(); activeProject != "" {
		return activeProject
	}
	env, err := runtime.load(false)
	if err != nil || env.context == nil {
		return "none"
	}
	if env.effective.ProjectID != "" {
		return env.effective.ProjectID
	}
	return filepath.Base(env.context.Root)
}

func (runtime *Runtime) interactiveNeedsConfiguration() bool {
	env, err := runtime.load(false)
	if err != nil || env.context == nil {
		return false
	}
	return interactiveEnvironmentNeedsInitialization(env)
}

func interactiveEnvironmentNeedsInitialization(env environment) bool {
	if env.context == nil || env.effective.Project.Project == "" {
		return env.context != nil
	}
	_, registered := env.effective.Global.Projects[env.effective.Project.Project]
	return !registered
}
