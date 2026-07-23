package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/LuisFWS/dbs/internal/config"
	"github.com/LuisFWS/dbs/internal/ui"
)

const (
	interactiveBack       = "__dbs_back__"
	interactiveNewProject = "__dbs_new_project__"
	interactiveLocal      = "__dbs_local_snapshot__"
	interactiveExit       = "__dbs_exit__"
)

var errInteractiveExit = errors.New("interactive exit requested")
var errInteractivePrevious = errors.New("interactive previous step requested")

func (runtime *Runtime) runInteractiveAction(ctx context.Context, action string) error {
	switch action {
	case "snapshots":
		return runtime.interactiveSnapshots(ctx)
	case "pull":
		return runtime.interactivePull(ctx)
	case "connections":
		return runtime.interactiveConnections()
	case "project":
		return runtime.interactiveSwitchProject()
	case "config":
		return runtime.interactiveConfigLoop()
	case "doctor":
		runtime.announceDirectCommand("dbs", "doctor")
		return runtime.interactiveViewed("Diagnostics completed", runtime.runDoctor)
	default:
		return nil
	}
}

func (runtime *Runtime) interactiveConfigLoop() error {
	for {
		err := runtime.interactiveConfig()
		if errors.Is(err, errInteractivePrevious) {
			continue
		}
		return err
	}
}

func (runtime *Runtime) interactiveSwitchProject() error {
	projectIDValue, back, err := runtime.chooseProject("Select the active project", true)
	if err != nil || back {
		return err
	}
	global, path, err := runtime.loadGlobalConfig()
	if err != nil {
		return err
	}
	if _, exists := global.Projects[projectIDValue]; !exists {
		if global.Projects == nil {
			global.Projects = make(map[string]config.Project)
		}
		global.Projects[projectIDValue] = config.Project{}
		if err := config.WriteGlobal(path, global); err != nil {
			return err
		}
	}
	runtime.activeProject = projectIDValue
	runtime.beginInteractiveResult()
	fmt.Fprintf(runtime.Out, "%s\n", ui.SuccessMessage("Active project changed to "+projectIDValue))
	fmt.Fprintf(runtime.Out, "%s\n", ui.InfoMessage("Direct commands can select it with --project "+projectIDValue))
	runtime.finishInteractiveResult()
	return nil
}

func (runtime *Runtime) interactiveProjectID() string {
	global, _, err := runtime.loadGlobalConfig()
	if err != nil {
		return ""
	}
	if runtime.activeProject != "" {
		if _, exists := global.Projects[runtime.activeProject]; exists {
			return runtime.activeProject
		}
		runtime.activeProject = ""
	}
	env, err := runtime.load(false)
	if err == nil && env.effective.ProjectID != "" {
		if _, exists := global.Projects[env.effective.ProjectID]; exists {
			runtime.activeProject = env.effective.ProjectID
			return runtime.activeProject
		}
	}
	return ""
}

func (runtime *Runtime) requireInteractiveProject() (string, error) {
	projectIDValue := runtime.interactiveProjectID()
	if projectIDValue == "" {
		return "", errors.New("no active project; initialize the current project or choose Switch project")
	}
	return projectIDValue, nil
}

func (runtime *Runtime) interactiveSnapshots(ctx context.Context) error {
	projectIDValue, err := runtime.requireInteractiveProject()
	if err != nil {
		return err
	}
	for {
		env, err := runtime.environmentForProject(projectIDValue)
		if err != nil {
			return err
		}
		choices := []ui.Choice{
			{Label: "List snapshots", Value: "list"},
			{Label: "Create snapshot", Value: "create"},
		}
		if env.context != nil {
			if _, err := runtime.resolveLocal(env); err == nil {
				choices = append(choices, ui.Choice{Label: "Restore to current local database", Value: "restore-local"})
			}
		}
		if len(env.effective.Connections) > 0 {
			choices = append(choices, ui.Choice{Label: "Restore to saved connection", Value: "restore-connection"})
		}
		choices = append(choices,
			ui.Choice{Label: "Delete snapshot", Value: "delete"},
			ui.Choice{Label: "← Back to main menu", Value: interactiveBack},
		)
		action, err := runtime.choose("Snapshots", choices)
		if err != nil || action == interactiveBack {
			return err
		}
		var actionErr error
		switch action {
		case "list":
			runtime.announceDirectCommand("dbs", "list", "--project", projectIDValue)
			if err := runtime.runList(projectIDValue); err != nil {
				runtime.finishInteractiveResult()
				return err
			}
			fmt.Fprintf(runtime.Out, "\n%s\n", ui.InfoMessage("Snapshots listed for "+projectIDValue))
			runtime.finishInteractiveResult()
			actionErr = runtime.interactiveNextStep()
		case "create":
			actionErr = runtime.interactiveCreateSnapshot(ctx, projectIDValue)
		case "restore-local":
			actionErr = runtime.interactiveRestore(ctx, projectIDValue, false)
		case "restore-connection":
			actionErr = runtime.interactiveRestore(ctx, projectIDValue, true)
		case "delete":
			actionErr = runtime.interactiveDeleteSnapshot(projectIDValue)
		}
		if errors.Is(actionErr, errInteractivePrevious) {
			continue
		}
		return actionErr
	}
}

func (runtime *Runtime) interactiveConnections() error {
	for {
		action, err := runtime.choose("Connections", []ui.Choice{
			{Label: "List connections", Value: "list"},
			{Label: "Add connection", Value: "add"},
			{Label: "Edit connection", Value: "edit"},
			{Label: "Remove connection", Value: "remove"},
			{Label: "Validate connection", Value: "test"},
			{Label: "← Back to main menu", Value: interactiveBack},
		})
		if err != nil || action == interactiveBack {
			return err
		}
		projectIDValue, err := runtime.requireInteractiveProject()
		if err != nil {
			return err
		}
		if action == "list" {
			runtime.announceDirectCommand("dbs", "connections", "list", "--project", projectIDValue)
			return runtime.interactiveViewed("Connections listed for "+projectIDValue, func() error {
				return runtime.runConnections(projectIDValue)
			})
		}
		if action == "add" {
			name, err := runtime.promptUI("Connection name, for example production")
			if err != nil {
				return err
			}
			if err := validateConnectionName(name); err != nil {
				return err
			}
			runtime.announceDirectCommand("dbs", "connections", "add", name, "--project", projectIDValue)
			return runtime.interactiveChanged("Connection "+projectIDValue+"/"+name+" saved", func() error {
				return runtime.runConnectionAdd(name, projectIDValue)
			})
		}

		profile, back, err := runtime.chooseProfile(projectIDValue, "Select a connection", false)
		if err != nil {
			return err
		}
		if back {
			continue
		}
		switch action {
		case "edit":
			runtime.announceDirectCommand("dbs", "connections", "edit", profile, "--project", projectIDValue)
			return runtime.interactiveChanged("Connection "+projectIDValue+"/"+profile+" updated", func() error {
				return runtime.runConnectionEdit(profile, projectIDValue)
			})
		case "remove":
			runtime.announceDirectCommand("dbs", "connections", "remove", profile, "--project", projectIDValue)
			return runtime.interactiveChanged("Connection "+projectIDValue+"/"+profile+" removed", func() error {
				return runtime.runConnectionRemove(profile, projectIDValue, false)
			})
		case "test":
			runtime.announceDirectCommand("dbs", "connections", "test", profile, "--project", projectIDValue)
			return runtime.interactiveViewed("Connection "+projectIDValue+"/"+profile+" validated", func() error {
				return runtime.runConnectionTest(profile, projectIDValue)
			})
		}
	}
}

func (runtime *Runtime) interactiveConfig() error {
	env, loadErr := runtime.load(false)
	choices := make([]ui.Choice, 0, 10)
	defaultPrioritized := false
	if loadErr == nil && env.context != nil {
		if interactiveEnvironmentNeedsInitialization(env) {
			choices = append(choices, ui.Choice{Label: "Initialize current project", Value: "init"})
		} else {
			if len(env.effective.Connections) == 0 {
				choices = append(choices, ui.Choice{Label: "Add connection to current project", Value: "add-current-connection"})
			} else if env.effective.DefaultSource == "" {
				choices = append(choices, ui.Choice{Label: "Set current project default connection", Value: "default-source"})
				defaultPrioritized = true
			}
			if len(env.effective.Connections) > 0 {
				choices = append(choices, ui.Choice{Label: "Add another connection to current project", Value: "add-current-connection"})
			}
		}
	}
	choices = append(choices, ui.Choice{Label: "Show effective configuration", Value: "show"})
	if !defaultPrioritized {
		choices = append(choices, ui.Choice{Label: "Set project default connection", Value: "default-source"})
	}
	choices = append(choices,
		ui.Choice{Label: "Set global snapshot directory", Value: "snapshots-dir"},
		ui.Choice{Label: "Set project snapshot directory", Value: "project-snapshots-dir"},
		ui.Choice{Label: "Set local database URL variable", Value: "local-url-var"},
		ui.Choice{Label: "Set local database driver variable", Value: "local-driver-var"},
		ui.Choice{Label: "Set local resolver to auto", Value: "local-resolver"},
		ui.Choice{Label: "← Back to main menu", Value: interactiveBack},
	)
	action, err := runtime.choose("Configuration", choices)
	if err != nil || action == interactiveBack {
		return err
	}
	switch action {
	case "init":
		runtime.announceDirectCommand("dbs", "init")
		return runtime.interactiveChanged("Current project initialized", runtime.runInit)
	case "add-current-connection":
		if loadErr != nil || env.context == nil || env.effective.ProjectID == "" {
			return errors.New("initialize the current project before adding a connection")
		}
		name, err := runtime.promptUI("Connection name, for example production")
		if err != nil {
			return err
		}
		if err := validateConnectionName(name); err != nil {
			return err
		}
		runtime.announceDirectCommand("dbs", "connections", "add", name, "--project", env.effective.ProjectID)
		return runtime.interactiveChanged("Connection "+env.effective.ProjectID+"/"+name+" saved", func() error {
			return runtime.runConnectionAdd(name, env.effective.ProjectID)
		})
	case "show":
		runtime.announceDirectCommand("dbs", "config", "show")
		return runtime.interactiveViewed("Effective configuration displayed", runtime.runConfigShow)
	case "default-source":
		projectIDValue, err := runtime.requireInteractiveProject()
		if err != nil {
			return err
		}
		profile, back, err := runtime.chooseProfile(projectIDValue, "Select the default connection", true)
		if err != nil {
			return err
		}
		if back {
			return errInteractivePrevious
		}
		runtime.announceDirectCommand("dbs", "config", "set", "default-source", profile, "--project", projectIDValue)
		return runtime.interactiveChanged("Default connection for "+projectIDValue+" set to "+profile, func() error {
			return runtime.runConfigSet("default-source", profile, projectIDValue)
		})
	case "snapshots-dir":
		value, err := runtime.promptUI("Global snapshot directory")
		if err != nil {
			return err
		}
		runtime.announceDirectCommand("dbs", "config", "set", action, value)
		return runtime.interactiveChanged("Global snapshot directory updated", func() error {
			return runtime.runConfigSet(action, value, "")
		})
	case "project-snapshots-dir", "local-url-var", "local-driver-var":
		value, err := runtime.promptUI(interactiveConfigPrompt(action))
		if err != nil {
			return err
		}
		runtime.announceDirectCommand("dbs", "config", "set", action, value)
		return runtime.interactiveChanged("Project setting "+action+" updated", func() error {
			return runtime.runConfigSet(action, value, "")
		})
	case "local-resolver":
		runtime.announceDirectCommand("dbs", "config", "set", "local-resolver", "auto")
		return runtime.interactiveChanged("Local resolver set to auto", func() error {
			return runtime.runConfigSet("local-resolver", "auto", "")
		})
	default:
		return nil
	}
}

func interactiveConfigPrompt(key string) string {
	switch key {
	case "project-snapshots-dir":
		return "Project snapshot directory"
	case "local-url-var":
		return "Environment variable containing the local database URL"
	case "local-driver-var":
		return "Environment variable containing the local database driver"
	default:
		return "Configuration value"
	}
}

func (runtime *Runtime) interactivePull(ctx context.Context) error {
	env, err := runtime.load(true)
	if err != nil {
		return err
	}
	projectIDValue := env.effective.ProjectID
	activeProject := runtime.interactiveProjectID()
	if activeProject != "" && activeProject != projectIDValue {
		return fmt.Errorf("active project is %q, but the current directory belongs to %q; switch back before synchronizing the local database", activeProject, projectIDValue)
	}
	profile, back, err := runtime.chooseProfile(projectIDValue, "Select the remote source", false)
	if err != nil || back {
		return err
	}
	runtime.announceDirectCommand("dbs", "pull", profile)
	return runtime.interactiveChanged("Local database synchronized from "+projectIDValue+"/"+profile, func() error {
		return runtime.runPull(ctx, profile, false)
	})
}

func (runtime *Runtime) interactiveCreateSnapshot(ctx context.Context, projectIDValue string) error {
	env, err := runtime.environmentForProject(projectIDValue)
	if err != nil {
		return err
	}
	choices := make([]ui.Choice, 0, len(env.effective.Connections)+2)
	if env.context != nil {
		if local, err := runtime.resolveLocal(env); err == nil {
			label := fmt.Sprintf("Current local database — %s %s/%s", local.Driver, local.MaskedHost(), local.Database)
			choices = append(choices, ui.Choice{Label: label, Value: interactiveLocal})
		}
	}
	for _, profile := range sortedProfileNames(env.effective.Connections) {
		label := profile
		if profile == env.effective.DefaultSource {
			label += " (default connection)"
		}
		choices = append(choices, ui.Choice{Label: label, Value: "profile:" + profile})
	}
	if len(choices) == 0 {
		return fmt.Errorf("project %q has no available snapshot sources; configure its local database or add a connection profile", projectIDValue)
	}
	choices = append(choices, ui.Choice{Label: "← Back", Value: interactiveBack})
	selected, err := runtime.choose("Select the snapshot source", choices)
	if err != nil {
		return err
	}
	if selected == interactiveBack {
		return errInteractivePrevious
	}
	if selected == interactiveLocal {
		runtime.announceDirectCommand("dbs", "snapshot", "--local")
		return runtime.interactiveChanged("Snapshot created from "+projectIDValue+" local database", func() error {
			return runtime.runLocalSnapshot(ctx)
		})
	}
	profile := strings.TrimPrefix(selected, "profile:")
	runtime.announceDirectCommand("dbs", "snapshot", profile, "--project", projectIDValue)
	return runtime.interactiveChanged("Snapshot created from "+projectIDValue+"/"+profile, func() error {
		return runtime.runSnapshot(ctx, profile, projectIDValue)
	})
}

func (runtime *Runtime) interactiveRestore(ctx context.Context, projectIDValue string, toConnection bool) error {
	env, err := runtime.environmentForProject(projectIDValue)
	if err != nil {
		return err
	}
	records, err := env.store.List()
	if err != nil {
		return err
	}
	sortSnapshotsNewestFirst(records)
	if len(records) == 0 {
		return errors.New("no snapshots are available to restore")
	}
	choices := make([]ui.Choice, 0, len(records)+1)
	for _, record := range records {
		if record.Metadata.Project != projectIDValue {
			continue
		}
		label := fmt.Sprintf("%s — %s — %s", filepath.Base(record.Path), record.Metadata.Driver, record.Metadata.CreatedAt.Format("2006-01-02 15:04"))
		choices = append(choices, ui.Choice{Label: label, Value: record.Path})
	}
	if len(choices) == 0 {
		return fmt.Errorf("project %q has no snapshots to restore", projectIDValue)
	}
	choices = append(choices, ui.Choice{Label: "← Back", Value: interactiveBack})
	for {
		path, err := runtime.choose("Select the snapshot", choices)
		if err != nil {
			return err
		}
		if path == interactiveBack {
			return errInteractivePrevious
		}
		if !toConnection {
			if env.context == nil {
				return fmt.Errorf("project %q is not the current local project", projectIDValue)
			}
			runtime.announceDirectCommand("dbs", "restore", path)
			return runtime.interactiveChanged("Snapshot restored to the local database", func() error {
				return runtime.runRestore(ctx, path, "", "", false)
			})
		}
		profile, back, err := runtime.chooseProfile(projectIDValue, "Select the destination connection", false)
		if err != nil {
			return err
		}
		if back {
			continue
		}
		runtime.announceDirectCommand("dbs", "restore", path, "--to", profile, "--project", projectIDValue)
		return runtime.interactiveChanged("Snapshot restored to "+projectIDValue+"/"+profile, func() error {
			return runtime.runRestore(ctx, path, profile, projectIDValue, false)
		})
	}
}

func (runtime *Runtime) interactiveDeleteSnapshot(projectIDValue string) error {
	env, err := runtime.environmentForProject(projectIDValue)
	if err != nil {
		return err
	}
	records, err := env.store.List()
	if err != nil {
		return err
	}
	sortSnapshotsNewestFirst(records)
	choices := make([]ui.Choice, 0, len(records)+1)
	for _, record := range records {
		if record.Metadata.Project != projectIDValue {
			continue
		}
		label := fmt.Sprintf("%s — %s — %s", filepath.Base(record.Path), record.Metadata.Driver, record.Metadata.CreatedAt.Format("2006-01-02 15:04"))
		choices = append(choices, ui.Choice{Label: label, Value: record.Path})
	}
	if len(choices) == 0 {
		return fmt.Errorf("project %q has no snapshots to delete", projectIDValue)
	}
	choices = append(choices, ui.Choice{Label: "← Back", Value: interactiveBack})
	path, err := runtime.choose("Select the snapshot to move to Trash", choices)
	if err != nil {
		return err
	}
	if path == interactiveBack {
		return errInteractivePrevious
	}
	runtime.announceDirectCommand("dbs", "delete", path, "--project", projectIDValue)
	return runtime.interactiveChanged("Snapshot moved to Trash", func() error {
		return runtime.runDelete(path, projectIDValue, false)
	})
}

func (runtime *Runtime) chooseProject(title string, allowCreate bool) (string, bool, error) {
	global, _, err := runtime.loadGlobalConfig()
	if err != nil {
		return "", false, err
	}
	currentProject := ""
	if env, err := runtime.load(false); err == nil {
		currentProject = env.effective.ProjectID
	}
	activeProject := runtime.interactiveProjectID()
	choices := make([]ui.Choice, 0, len(global.Projects)+2)
	if _, exists := global.Projects[activeProject]; activeProject != "" && exists {
		label := activeProject + " (active project)"
		if activeProject == currentProject {
			label = activeProject + " (active, current directory)"
		}
		choices = append(choices, ui.Choice{Label: label, Value: "project:" + activeProject})
	}
	if _, exists := global.Projects[currentProject]; currentProject != "" && currentProject != activeProject && exists {
		choices = append(choices, ui.Choice{Label: currentProject + " (current directory)", Value: "project:" + currentProject})
	}
	for _, projectIDValue := range sortedProjectNames(global.Projects) {
		if projectIDValue == activeProject || projectIDValue == currentProject {
			continue
		}
		choices = append(choices, ui.Choice{Label: projectIDValue, Value: "project:" + projectIDValue})
	}
	if allowCreate {
		choices = append(choices, ui.Choice{Label: "Create project without a directory", Value: interactiveNewProject})
	}
	choices = append(choices, ui.Choice{Label: "← Back to main menu", Value: interactiveBack})
	selected, err := runtime.choose(title, choices)
	if err != nil {
		return "", false, err
	}
	if selected == interactiveBack {
		return "", true, nil
	}
	if selected == interactiveNewProject {
		value, err := runtime.promptUI("New project ID")
		if err != nil {
			return "", false, err
		}
		if err := validateProjectID(value); err != nil {
			return "", false, err
		}
		return value, false, nil
	}
	return strings.TrimPrefix(selected, "project:"), false, nil
}

func (runtime *Runtime) chooseProfile(projectIDValue, title string, includeLegacy bool) (string, bool, error) {
	global, _, err := runtime.loadGlobalConfig()
	if err != nil {
		return "", false, err
	}
	projectEntry, exists := global.Projects[projectIDValue]
	if !exists {
		return "", false, fmt.Errorf("project %q was not found", projectIDValue)
	}
	connections := global.ConnectionsForProject(projectIDValue)
	choices := make([]ui.Choice, 0, len(connections)+len(global.LegacyConnections)+1)
	for _, name := range sortedProfileNames(connections) {
		label := name
		if name == projectEntry.DefaultSource {
			label += " (default)"
		}
		choices = append(choices, ui.Choice{Label: label, Value: "profile:" + name})
	}
	if includeLegacy {
		for _, name := range sortedProfileNames(global.LegacyConnections) {
			if _, exists := connections[name]; exists {
				continue
			}
			choices = append(choices, ui.Choice{Label: name + " (unassigned; will migrate)", Value: "profile:" + name})
		}
	}
	if len(choices) == 0 {
		return "", false, fmt.Errorf("project %q has no connection profiles", projectIDValue)
	}
	choices = append(choices, ui.Choice{Label: "← Back", Value: interactiveBack})
	selected, err := runtime.choose(title, choices)
	if err != nil {
		return "", false, err
	}
	if selected == interactiveBack {
		return "", true, nil
	}
	return strings.TrimPrefix(selected, "profile:"), false, nil
}

func (runtime *Runtime) choose(title string, choices []ui.Choice) (string, error) {
	var selected string
	var err error
	if runtime.Choose == nil {
		selected, err = ui.Choose(title, choices)
	} else {
		selected, err = runtime.Choose(title, choices)
	}
	if errors.Is(err, ui.ErrBack) {
		return interactiveBack, nil
	}
	if errors.Is(err, ui.ErrExit) {
		return "", errInteractiveExit
	}
	return selected, err
}

func (runtime *Runtime) promptUI(title string) (string, error) {
	var value string
	var err error
	if runtime.PromptValue == nil {
		value, err = ui.Prompt(title)
	} else {
		value, err = runtime.PromptValue(title)
	}
	if errors.Is(err, ui.ErrExit) {
		return "", errInteractiveExit
	}
	return value, err
}

func (runtime *Runtime) announceDirectCommand(arguments ...string) {
	runtime.beginInteractiveResult()
	parts := make([]string, 0, len(arguments))
	for _, argument := range arguments {
		parts = append(parts, shellArgument(argument))
	}
	runtime.directCommand = strings.Join(parts, " ")
}

func (runtime *Runtime) interactiveChanged(message string, operation func() error) error {
	if err := operation(); err != nil {
		runtime.finishInteractiveResult()
		return err
	}
	fmt.Fprintf(runtime.Out, "\n%s\n", ui.SuccessMessage(message))
	runtime.finishInteractiveResult()
	return runtime.interactiveNextStep()
}

func (runtime *Runtime) interactiveViewed(message string, operation func() error) error {
	if err := operation(); err != nil {
		runtime.finishInteractiveResult()
		return err
	}
	fmt.Fprintf(runtime.Out, "\n%s\n", ui.InfoMessage(message))
	runtime.finishInteractiveResult()
	return runtime.interactiveNextStep()
}

func (runtime *Runtime) beginInteractiveResult() {
	if runtime.resultWriter != nil {
		return
	}
	runtime.resultOutput = runtime.Out
	runtime.resultWriter = ui.NewResultWriter(runtime.Out)
	runtime.Out = runtime.resultWriter
}

func (runtime *Runtime) finishInteractiveResult() {
	if runtime.resultWriter == nil {
		return
	}
	writer := runtime.resultWriter
	runtime.Out = runtime.resultOutput
	runtime.resultOutput = nil
	runtime.resultWriter = nil
	_ = writer.Close()
}

func (runtime *Runtime) interactiveNextStep() error {
	note := ""
	if runtime.directCommand != "" {
		note = ui.CommandMessage(runtime.directCommand)
		runtime.directCommand = ""
	}
	selected, err := runtime.chooseWithNote("Next step", []ui.Choice{
		{Label: "Back to main menu", Value: interactiveBack},
		{Label: "Exit DBS", Value: interactiveExit},
	}, note)
	if err != nil {
		return err
	}
	if selected == interactiveExit {
		return errInteractiveExit
	}
	return nil
}

func (runtime *Runtime) chooseWithNote(title string, choices []ui.Choice, note string) (string, error) {
	if runtime.Choose != nil {
		if note != "" {
			fmt.Fprintf(runtime.Out, "%s\n\n", note)
		}
		return runtime.choose(title, choices)
	}
	selected, err := ui.ChooseWithNote(title, choices, note)
	if errors.Is(err, ui.ErrBack) {
		return interactiveBack, nil
	}
	if errors.Is(err, ui.ErrExit) {
		return "", errInteractiveExit
	}
	return selected, err
}

func shellArgument(value string) string {
	if value != "" && strings.IndexFunc(value, func(character rune) bool {
		return !unicode.IsLetter(character) && !unicode.IsDigit(character) && !strings.ContainsRune("_-./:@%+=,", character)
	}) == -1 {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}
