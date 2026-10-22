package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/spf13/pflag"
)

const (
	interactiveBack               = "__dbs_back__"
	interactiveNewProject         = "__dbs_new_project__"
	interactiveLocal              = "__dbs_local_snapshot__"
	interactiveExit               = "__dbs_exit__"
	interactiveRepeat             = "__dbs_repeat__"
	interactivePrevious           = "__dbs_previous__"
	interactiveRemoveSafetyBackup = "__dbs_remove_safety_backup__"
)

var errInteractiveExit = errors.New("interactive exit requested")
var errInteractivePrevious = errors.New("interactive previous step requested")
var errInteractiveRepeat = errors.New("interactive action repeat requested")
var errInteractiveRemoveSafetyBackup = errors.New("interactive safety backup removal requested")

type interactiveNextStepOptions struct {
	RepeatLabel              string
	PreviousLabel            string
	OfferSafetyBackupRemoval bool
}

func (runtime *Runtime) runInteractiveAction(ctx context.Context, action string) error {
	switch action {
	case "snapshots":
		return runtime.interactiveSnapshots(ctx)
	case "pull":
		return runtime.interactivePull(ctx)
	case "connections":
		return runtime.interactiveConnections()
	case "commands":
		return runtime.interactiveCommands(ctx)
	case "project":
		return runtime.interactiveSwitchProject()
	case "config":
		return runtime.interactiveConfigLoop()
	case "doctor":
		for {
			runtime.announceDirectCommand("dbs", "doctor")
			err := runtime.interactiveViewed("Diagnostics completed", func() error { return runtime.runDoctor(ctx) },
				interactiveNextStepOptions{RepeatLabel: "Run diagnostics again"})
			if errors.Is(err, errInteractiveRepeat) {
				continue
			}
			return err
		}
	default:
		return nil
	}
}

func (runtime *Runtime) editGlobalConfig() error {
	return runtime.openConfig("")
}

func (runtime *Runtime) editProjectConfig() error {
	env, err := runtime.load(true)
	if err != nil {
		return err
	}
	return runtime.editConfig(env.context.ProjectFile, "")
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
	for {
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
		err = runtime.interactiveNextStep(interactiveNextStepOptions{RepeatLabel: "Switch project again"})
		if errors.Is(err, errInteractiveRepeat) {
			continue
		}
		return err
	}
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
	action := ""
	for {
		if action == "" {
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
				ui.Choice{Label: "Delete all project snapshots", Value: "delete-all"},
				ui.Choice{Label: "Open backup folder in Finder", Value: "open-folder"},
				ui.Choice{Label: "← Back to main menu", Value: interactiveBack},
			)
			action, err = runtime.choose("Snapshots", choices)
			if err != nil || action == interactiveBack {
				return err
			}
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
			actionErr = runtime.interactiveNextStep(interactiveNextStepOptions{
				RepeatLabel: "Refresh snapshot list", PreviousLabel: "Back to snapshots",
			})
		case "create":
			actionErr = runtime.interactiveCreateSnapshot(ctx, projectIDValue)
		case "restore-local":
			actionErr = runtime.interactiveRestore(ctx, projectIDValue, false)
		case "restore-connection":
			actionErr = runtime.interactiveRestore(ctx, projectIDValue, true)
		case "delete":
			actionErr = runtime.interactiveDeleteSnapshot(projectIDValue)
		case "delete-all":
			actionErr = runtime.interactiveDeleteAllSnapshots(projectIDValue)
		case "open-folder":
			actionErr = runtime.interactiveOpenBackupFolder(projectIDValue)
		}
		if errors.Is(actionErr, errInteractiveRepeat) {
			continue
		}
		if errors.Is(actionErr, errInteractivePrevious) {
			action = ""
			continue
		}
		return actionErr
	}
}

func (runtime *Runtime) interactiveConnections() error {
	action := ""
	for {
		if action == "" {
			var err error
			action, err = runtime.choose("Connections", []ui.Choice{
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
		}
		projectIDValue, err := runtime.requireInteractiveProject()
		if err != nil {
			return err
		}
		var actionErr error
		if action == "list" {
			runtime.announceDirectCommand("dbs", "connections", "list", "--project", projectIDValue)
			actionErr = runtime.interactiveViewed("Connections listed for "+projectIDValue, func() error {
				return runtime.runConnections(projectIDValue)
			}, interactiveNextStepOptions{RepeatLabel: "Refresh connection list", PreviousLabel: "Back to connections"})
		} else if action == "add" {
			scope, err := runtime.choose("Save connection in", []ui.Choice{
				{Label: "Current project (.dbsync.yml; may be version-controlled)", Value: connectionScopeProject},
				{Label: "Current project in global configuration (config.yml)", Value: connectionScopeGlobalProject},
				{Label: "← Back", Value: interactiveBack},
			})
			if err != nil {
				return err
			}
			if scope == interactiveBack {
				action = ""
				continue
			}
			name, err := runtime.promptUI("Connection name, for example production")
			if err != nil {
				return err
			}
			if err := validateConnectionName(name); err != nil {
				return err
			}
			sshOptions, err := runtime.promptConnectionSSH(false)
			if errors.Is(err, errInteractivePrevious) {
				action = ""
				continue
			}
			if err != nil {
				return err
			}
			arguments := []string{"dbs", "connections", "add", name, "--project", projectIDValue, "--scope", scope}
			runtime.announceDirectCommand(append(arguments, sshOptions.arguments(false)...)...)
			actionErr = runtime.interactiveChanged("Connection "+projectIDValue+"/"+name+" saved", func() error {
				return runtime.runConnectionAddScoped(name, projectIDValue, scope, sshOptions)
			}, interactiveNextStepOptions{RepeatLabel: "Add another connection", PreviousLabel: "Back to connections"})
		} else if action == "test" {
			profile, back, err := runtime.chooseProfile(projectIDValue, "Select a connection", false)
			if err != nil {
				return err
			}
			if back {
				action = ""
				continue
			}
			runtime.announceDirectCommand("dbs", "connections", "test", profile, "--project", projectIDValue)
			actionErr = runtime.interactiveViewed("Connection "+projectIDValue+"/"+profile+" validated", func() error {
				return runtime.runConnectionTest(profile, projectIDValue)
			}, interactiveNextStepOptions{RepeatLabel: "Validate another connection", PreviousLabel: "Back to connections"})
		} else {
			profile, scope, back, err := runtime.chooseConnectionDefinition(projectIDValue, "Select a connection")
			if err != nil {
				return err
			}
			if back {
				action = ""
				continue
			}
			if action == "edit" {
				sshOptions, err := runtime.promptConnectionSSH(true)
				if errors.Is(err, errInteractivePrevious) {
					action = ""
					continue
				}
				if err != nil {
					return err
				}
				arguments := []string{"dbs", "connections", "edit", profile, "--project", projectIDValue, "--scope", scope}
				runtime.announceDirectCommand(append(arguments, sshOptions.arguments(true)...)...)
				actionErr = runtime.interactiveChanged("Connection "+projectIDValue+"/"+profile+" updated", func() error {
					return runtime.runConnectionEditScoped(profile, projectIDValue, scope, sshOptions)
				}, interactiveNextStepOptions{RepeatLabel: "Edit another connection", PreviousLabel: "Back to connections"})
			} else {
				runtime.announceConfirmedDirectCommand("dbs", "connections", "remove", profile, "--project", projectIDValue, "--scope", scope)
				actionErr = runtime.interactiveChanged("Connection "+projectIDValue+"/"+profile+" removed", func() error {
					return runtime.runConnectionRemoveScoped(profile, projectIDValue, scope, false)
				}, interactiveNextStepOptions{RepeatLabel: "Remove another connection", PreviousLabel: "Back to connections"})
			}
		}
		if errors.Is(actionErr, errInteractiveRepeat) {
			continue
		}
		if errors.Is(actionErr, errInteractivePrevious) {
			action = ""
			continue
		}
		return actionErr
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
	choices = append(choices,
		ui.Choice{Label: "Show effective configuration", Value: "show"},
	)
	if loadErr == nil && env.context != nil && !interactiveEnvironmentNeedsInitialization(env) {
		choices = append(choices, ui.Choice{Label: "Open project configuration in editor", Value: "edit-project-config"})
	}
	choices = append(choices, ui.Choice{Label: "Open global configuration in editor", Value: "edit-config"})
	if !defaultPrioritized {
		choices = append(choices, ui.Choice{Label: "Project · Set default connection", Value: "default-source"})
	}
	choices = append(choices,
		ui.Choice{Label: "Project · Set snapshot directory", Value: "project-snapshots-dir"},
		ui.Choice{Label: "Project · Set database URL environment variable", Value: "local-url-var"},
		ui.Choice{Label: "Project · Set database driver environment variable", Value: "local-driver-var"},
		ui.Choice{Label: "Project · Detect local database automatically", Value: "local-resolver"},
		ui.Choice{Label: "Global · Set default snapshot directory", Value: "snapshots-dir"},
		ui.Choice{Label: "PostgreSQL · Set tools mode", Value: "postgres-tools-mode"},
		ui.Choice{Label: "PostgreSQL · Set Docker image", Value: "postgres-docker-image"},
		ui.Choice{Label: "PostgreSQL · Set host client directories", Value: "postgres-bin-dirs"},
		ui.Choice{Label: "← Back to main menu", Value: interactiveBack},
	)
	action, err := runtime.choose("Configuration", choices)
	if err != nil || action == interactiveBack {
		return err
	}
	switch action {
	case "edit-config":
		return runtime.editGlobalConfig()
	case "edit-project-config":
		return runtime.editProjectConfig()
	case "init":
		runtime.announceDirectCommand("dbs", "init")
		return runtime.interactiveChanged("Current project initialized", runtime.runInit,
			interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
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
			return runtime.runConnectionAddScoped(name, env.effective.ProjectID, connectionScopeGlobalProject)
		}, interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
	case "show":
		runtime.announceDirectCommand("dbs", "config", "show")
		return runtime.interactiveViewed("Effective configuration displayed", runtime.runConfigShow,
			interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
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
		}, interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
	case "snapshots-dir":
		value, err := runtime.promptUI("Global snapshot directory")
		if err != nil {
			return err
		}
		runtime.announceDirectCommand("dbs", "config", "set", action, value)
		return runtime.interactiveChanged("Global snapshot directory updated", func() error {
			return runtime.runConfigSet(action, value, "")
		}, interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
	case "postgres-bin-dirs":
		value, err := runtime.promptUI("PostgreSQL client directories separated by " + string(os.PathListSeparator))
		if err != nil {
			return err
		}
		runtime.announceDirectCommand("dbs", "config", "set", action, value)
		return runtime.interactiveChanged("PostgreSQL client directories updated", func() error {
			return runtime.runConfigSet(action, value, "")
		}, interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
	case "postgres-tools-mode":
		value, err := runtime.choose("Select PostgreSQL tools mode", []ui.Choice{
			{Label: "Auto — compatible host tools, then Docker", Value: "auto"},
			{Label: "Docker", Value: "docker"},
			{Label: "Host only", Value: "host"},
			{Label: "← Back", Value: interactiveBack},
		})
		if err != nil || value == interactiveBack {
			return err
		}
		runtime.announceDirectCommand("dbs", "config", "set", action, value)
		return runtime.interactiveChanged("PostgreSQL tools mode updated", func() error {
			return runtime.runConfigSet(action, value, "")
		}, interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
	case "postgres-docker-image":
		value, err := runtime.promptUI("PostgreSQL Docker image, use {major} for the required version")
		if err != nil {
			return err
		}
		runtime.announceDirectCommand("dbs", "config", "set", action, value)
		return runtime.interactiveChanged("PostgreSQL Docker image updated", func() error {
			return runtime.runConfigSet(action, value, "")
		}, interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
	case "project-snapshots-dir", "local-url-var", "local-driver-var":
		value, err := runtime.promptUI(interactiveConfigPrompt(action))
		if err != nil {
			return err
		}
		runtime.announceDirectCommand("dbs", "config", "set", action, value)
		return runtime.interactiveChanged("Project setting "+action+" updated", func() error {
			return runtime.runConfigSet(action, value, "")
		}, interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
	case "local-resolver":
		runtime.announceDirectCommand("dbs", "config", "set", "local-resolver", "auto")
		return runtime.interactiveChanged("Local resolver set to auto", func() error {
			return runtime.runConfigSet("local-resolver", "auto", "")
		}, interactiveNextStepOptions{PreviousLabel: "Back to configuration"})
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
	for {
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
		deleteAfterRestore, back, err := runtime.chooseRestoreRetention()
		if err != nil {
			return err
		}
		if back {
			continue
		}
		arguments := []string{"dbs", "pull", profile}
		if deleteAfterRestore {
			arguments = append(arguments, "--delete-after-restore")
		}
		runtime.announceConfirmedDirectCommand(arguments...)
		var safetyBackup snapshot.Record
		actionErr := runtime.interactiveChanged("Local database synchronized from "+projectIDValue+"/"+profile, func() error {
			return runtime.runPull(ctx, profile, false, deleteAfterRestore, false, func(record snapshot.Record) {
				safetyBackup = record
			})
		}, interactiveNextStepOptions{RepeatLabel: "Synchronize again", OfferSafetyBackupRemoval: true})
		if errors.Is(actionErr, errInteractiveRemoveSafetyBackup) {
			runtime.announceConfirmedDirectCommand("dbs", "delete", safetyBackup.Path, "--project", projectIDValue)
			actionErr = runtime.interactiveChanged("Temporary local backup moved to Trash", func() error {
				return runtime.runDelete(safetyBackup.Path, projectIDValue, true)
			}, interactiveNextStepOptions{RepeatLabel: "Synchronize again"})
		}
		if errors.Is(actionErr, errInteractiveRepeat) {
			continue
		}
		return actionErr
	}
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
		}, interactiveNextStepOptions{RepeatLabel: "Create another snapshot", PreviousLabel: "Back to snapshots"})
	}
	profile := strings.TrimPrefix(selected, "profile:")
	runtime.announceDirectCommand("dbs", "snapshot", profile, "--project", projectIDValue)
	return runtime.interactiveChanged("Snapshot created from "+projectIDValue+"/"+profile, func() error {
		return runtime.runSnapshot(ctx, profile, projectIDValue)
	}, interactiveNextStepOptions{RepeatLabel: "Create another snapshot", PreviousLabel: "Back to snapshots"})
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
		choices = append(choices, ui.Choice{Label: snapshotChoiceLabel(record), Value: record.Path})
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
			deleteAfterRestore, back, err := runtime.chooseRestoreRetention()
			if err != nil {
				return err
			}
			if back {
				continue
			}
			arguments := []string{"dbs", "restore", path}
			if deleteAfterRestore {
				arguments = append(arguments, "--delete-after-restore")
			}
			runtime.announceConfirmedDirectCommand(arguments...)
			return runtime.interactiveChanged("Snapshot restored to the local database", func() error {
				return runtime.runRestore(ctx, path, "", "", false, deleteAfterRestore)
			}, interactiveNextStepOptions{RepeatLabel: "Restore another snapshot", PreviousLabel: "Back to snapshots"})
		}
		profile, back, err := runtime.chooseProfile(projectIDValue, "Select the destination connection", false)
		if err != nil {
			return err
		}
		if back {
			continue
		}
		deleteAfterRestore, back, err := runtime.chooseRestoreRetention()
		if err != nil {
			return err
		}
		if back {
			continue
		}
		arguments := []string{"dbs", "restore", path, "--to", profile, "--project", projectIDValue}
		if deleteAfterRestore {
			arguments = append(arguments, "--delete-after-restore")
		}
		runtime.announceDirectCommand(arguments...)
		return runtime.interactiveChanged("Snapshot restored to "+projectIDValue+"/"+profile, func() error {
			return runtime.runRestore(ctx, path, profile, projectIDValue, false, deleteAfterRestore)
		}, interactiveNextStepOptions{RepeatLabel: "Restore another snapshot", PreviousLabel: "Back to snapshots"})
	}
}

func (runtime *Runtime) chooseRestoreRetention() (bool, bool, error) {
	selected, err := runtime.choose("After a successful restore", []ui.Choice{
		{Label: "Keep snapshot", Value: "keep"},
		{Label: "Move snapshot to Trash", Value: "delete"},
		{Label: "← Back", Value: interactiveBack},
	})
	if err != nil {
		return false, false, err
	}
	if selected == interactiveBack {
		return false, true, nil
	}
	return selected == "delete", false, nil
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
		choices = append(choices, ui.Choice{Label: snapshotChoiceLabel(record), Value: record.Path})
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
	runtime.announceConfirmedDirectCommand("dbs", "delete", path, "--project", projectIDValue)
	return runtime.interactiveChanged("Snapshot moved to Trash", func() error {
		return runtime.runDelete(path, projectIDValue, false)
	}, interactiveNextStepOptions{RepeatLabel: "Delete another snapshot", PreviousLabel: "Back to snapshots"})
}

func (runtime *Runtime) interactiveDeleteAllSnapshots(projectIDValue string) error {
	runtime.announceConfirmedDirectCommand("dbs", "delete", "--all", "--project", projectIDValue)
	return runtime.interactiveChanged("All project snapshots moved to Trash", func() error {
		return runtime.runDeleteAll(projectIDValue, false)
	}, interactiveNextStepOptions{PreviousLabel: "Back to snapshots"})
}

func (runtime *Runtime) interactiveOpenBackupFolder(projectIDValue string) error {
	env, err := runtime.environmentForProject(projectIDValue)
	if err != nil {
		return err
	}
	runtime.announceDirectCommand("open", env.store.Root)
	return runtime.interactiveChanged("Backup folder opened in Finder", func() error {
		if err := os.MkdirAll(env.store.Root, 0o700); err != nil {
			return errors.New("could not create the backup directory")
		}
		return runtime.RunOpen(exec.Command("open", env.store.Root))
	}, interactiveNextStepOptions{PreviousLabel: "Back to snapshots"})
}

func snapshotChoiceLabel(record snapshot.Record) string {
	project := record.Metadata.Project
	if project == "" {
		project = "unassigned"
	}
	profile := record.Metadata.Profile
	if profile == "" {
		profile = "unknown"
	}
	return fmt.Sprintf("%s · %s · %s · %s",
		project,
		profile,
		record.Metadata.Database,
		record.Metadata.CreatedAt.Local().Format("02/01 15:04"),
	)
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
	env, err := runtime.environmentForProject(projectIDValue)
	if err != nil {
		return "", false, err
	}
	global := env.effective.Global
	projectEntry, exists := global.Projects[projectIDValue]
	if !exists {
		return "", false, fmt.Errorf("project %q was not found", projectIDValue)
	}
	connections := env.effective.Connections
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

func (runtime *Runtime) chooseConnectionDefinition(projectIDValue, title string) (string, string, bool, error) {
	env, err := runtime.environmentForProject(projectIDValue)
	if err != nil {
		return "", "", false, err
	}
	globalConnections := env.effective.Global.Projects[projectIDValue].Connections
	choices := make([]ui.Choice, 0, len(env.effective.Project.Connections)+len(globalConnections)+1)
	for _, name := range sortedProfileNames(env.effective.Project.Connections) {
		choices = append(choices, ui.Choice{Label: name + " (project file)", Value: connectionScopeProject + ":" + name})
	}
	for _, name := range sortedProfileNames(globalConnections) {
		choices = append(choices, ui.Choice{Label: name + " (project in global config)", Value: connectionScopeGlobalProject + ":" + name})
	}
	if len(choices) == 0 {
		return "", "", false, fmt.Errorf("project %q has no connection profiles", projectIDValue)
	}
	choices = append(choices, ui.Choice{Label: "← Back", Value: interactiveBack})
	selected, err := runtime.choose(title, choices)
	if err != nil {
		return "", "", false, err
	}
	if selected == interactiveBack {
		return "", "", true, nil
	}
	scope, name, _ := strings.Cut(selected, ":")
	return name, scope, false, nil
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
	runtime.directCommandHelp, runtime.directCommandFlags = runtime.directCommandHelpAndFlags(arguments)
}

func (runtime *Runtime) announceConfirmedDirectCommand(arguments ...string) {
	runtime.announceDirectCommand(append(arguments, "--yes")...)
}

func (runtime *Runtime) directCommandHelpAndFlags(arguments []string) (string, []string) {
	if len(arguments) < 2 || arguments[0] != "dbs" {
		return "", nil
	}
	command, _, err := newRootCommand("", runtime).Find(arguments[1:])
	if err != nil {
		return "", nil
	}
	command.InitDefaultHelpFlag()
	flags := make([]string, 0, command.Flags().NFlag()+command.InheritedFlags().NFlag()+1)
	seen := make(map[string]bool)
	appendFlag := func(flag *pflag.Flag) {
		if seen[flag.Name] {
			return
		}
		seen[flag.Name] = true
		name := "    --" + flag.Name
		if flag.Shorthand != "" {
			name = "-" + flag.Shorthand + ", --" + flag.Name
		}
		if flag.Value.Type() != "bool" {
			name += " <value>"
		}
		flags = append(flags, name)
	}
	command.Flags().VisitAll(appendFlag)
	command.InheritedFlags().VisitAll(appendFlag)
	return command.CommandPath() + " --help", flags
}

func (runtime *Runtime) interactiveChanged(message string, operation func() error, options ...interactiveNextStepOptions) error {
	if err := operation(); err != nil {
		runtime.finishInteractiveResult()
		return err
	}
	fmt.Fprintf(runtime.Out, "\n%s\n", ui.SuccessMessage(message))
	runtime.finishInteractiveResult()
	return runtime.interactiveNextStep(options...)
}

func (runtime *Runtime) interactiveViewed(message string, operation func() error, options ...interactiveNextStepOptions) error {
	if err := operation(); err != nil {
		runtime.finishInteractiveResult()
		return err
	}
	fmt.Fprintf(runtime.Out, "\n%s\n", ui.InfoMessage(message))
	runtime.finishInteractiveResult()
	return runtime.interactiveNextStep(options...)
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

func (runtime *Runtime) interactiveNextStep(options ...interactiveNextStepOptions) error {
	note := ""
	if runtime.directCommand != "" {
		note = ui.CommandMessage(runtime.directCommand, runtime.directCommandHelp, runtime.directCommandFlags)
		runtime.directCommand = ""
		runtime.directCommandHelp = ""
		runtime.directCommandFlags = nil
	}
	choices := make([]ui.Choice, 0, 4)
	if len(options) > 0 {
		if options[0].OfferSafetyBackupRemoval {
			choices = append(choices, ui.Choice{Label: "Move temporary local backup to Trash", Value: interactiveRemoveSafetyBackup})
		}
		if options[0].RepeatLabel != "" {
			choices = append(choices, ui.Choice{Label: options[0].RepeatLabel, Value: interactiveRepeat})
		}
		if options[0].PreviousLabel != "" {
			choices = append(choices, ui.Choice{Label: options[0].PreviousLabel, Value: interactivePrevious})
		}
	}
	choices = append(choices,
		ui.Choice{Label: "Back to main menu", Value: interactiveBack},
		ui.Choice{Label: "Exit DBSnap CLI", Value: interactiveExit},
	)
	selected, err := runtime.chooseWithNote("Next step", choices, note)
	if err != nil {
		return err
	}
	switch selected {
	case interactiveExit:
		return errInteractiveExit
	case interactiveRepeat:
		return errInteractiveRepeat
	case interactivePrevious:
		return errInteractivePrevious
	case interactiveRemoveSafetyBackup:
		return errInteractiveRemoveSafetyBackup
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
