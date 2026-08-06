package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/LuisFWS/dbsnap-cli/internal/snapshot"
	"github.com/spf13/cobra"
)

func newDeleteCommand(runtime *Runtime) *cobra.Command {
	var projectIDValue string
	var assumeYes bool
	var deleteAll bool
	command := &cobra.Command{
		Use:   "delete [snapshot]",
		Short: "Move a snapshot and its metadata to the Trash",
		Example: `  dbs delete snapshot.dump
  dbs delete snapshot.dump --project my-app --yes
  dbs delete --all --project my-app --yes`,
		Args: func(command *cobra.Command, args []string) error {
			if deleteAll {
				return cobra.NoArgs(command, args)
			}
			return cobra.ExactArgs(1)(command, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if deleteAll {
				return runtime.runDeleteAll(projectIDValue, assumeYes)
			}
			return runtime.runDelete(args[0], projectIDValue, assumeYes)
		},
	}
	command.Flags().StringVar(&projectIDValue, "project", "", "project ID used to resolve the snapshot")
	command.Flags().BoolVarP(&assumeYes, "yes", "y", false, "move the snapshot without confirmation")
	command.Flags().BoolVar(&deleteAll, "all", false, "move every snapshot belonging to the selected project")
	return command
}

func (runtime *Runtime) runDelete(value, requestedProject string, assumeYes bool) error {
	env, err := runtime.load(false)
	if err != nil {
		return err
	}
	if requestedProject != "" {
		env, err = runtime.environmentForProject(requestedProject)
		if err != nil {
			return err
		}
	}
	path, err := runtime.resolveSnapshot(env.store, value)
	if err != nil {
		return err
	}
	record, err := snapshot.Load(path)
	if err != nil {
		return err
	}
	if requestedProject != "" && record.Metadata.Project != requestedProject {
		return fmt.Errorf("snapshot belongs to project %q, not %q", record.Metadata.Project, requestedProject)
	}
	if !assumeYes {
		confirmed, err := runtime.confirm(fmt.Sprintf("Move snapshot %s to the Trash?", filepath.Base(path)))
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("snapshot deletion was cancelled")
		}
	}
	destination, err := moveSnapshotToTrash(record)
	if err != nil {
		return err
	}
	fmt.Fprintf(runtime.Out, "Snapshot moved to Trash: %s\n", destination)
	return nil
}

func (runtime *Runtime) runDeleteAll(projectIDValue string, assumeYes bool) error {
	if projectIDValue == "" {
		return errors.New("--all requires --project to identify the exact deletion scope")
	}
	env, err := runtime.environmentForProject(projectIDValue)
	if err != nil {
		return err
	}
	records, err := env.store.List()
	if err != nil {
		return err
	}
	projectRecords := make([]snapshot.Record, 0, len(records))
	for _, record := range records {
		if record.Metadata.Project != projectIDValue {
			continue
		}
		validated, err := snapshot.Load(record.Path)
		if err != nil {
			return fmt.Errorf("could not validate snapshot %s: %w", filepath.Base(record.Path), err)
		}
		projectRecords = append(projectRecords, validated)
	}
	if len(projectRecords) == 0 {
		return fmt.Errorf("project %q has no snapshots to delete", projectIDValue)
	}
	if !assumeYes {
		confirmed, err := runtime.confirm(fmt.Sprintf("Move all %d snapshots for project %q to the Trash?", len(projectRecords), projectIDValue))
		if err != nil {
			return err
		}
		if !confirmed {
			return errors.New("snapshot deletion was cancelled")
		}
	}
	for index, record := range projectRecords {
		if _, err := moveSnapshotToTrash(record); err != nil {
			return fmt.Errorf("%d of %d snapshots were moved before the operation failed: %w", index, len(projectRecords), err)
		}
	}
	fmt.Fprintf(runtime.Out, "%d snapshots moved to Trash for project %s\n", len(projectRecords), projectIDValue)
	return nil
}

func moveSnapshotToTrash(record snapshot.Record) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("could not locate the Trash")
	}
	trashDirectory := filepath.Join(home, ".Trash", "dbs")
	if err := os.MkdirAll(trashDirectory, 0o700); err != nil {
		return "", errors.New("could not create the DBSnap CLI Trash directory")
	}
	destination, err := availableTrashPath(trashDirectory, filepath.Base(record.Path))
	if err != nil {
		return "", err
	}
	metadataDestination := destination + ".meta.json"
	if err := os.Rename(record.Path, destination); err != nil {
		return "", errors.New("could not move the snapshot to the Trash")
	}
	if err := os.Rename(record.MetadataPath, metadataDestination); err != nil {
		_ = os.Rename(destination, record.Path)
		return "", errors.New("could not move the snapshot metadata to the Trash")
	}
	return destination, nil
}

func availableTrashPath(directory, name string) (string, error) {
	extension := filepath.Ext(name)
	base := name[:len(name)-len(extension)]
	for index := 0; index < 1000; index++ {
		candidateName := name
		if index > 0 {
			candidateName = fmt.Sprintf("%s-%d%s", base, index, extension)
		}
		candidate := filepath.Join(directory, candidateName)
		dumpAvailable, err := trashPathAvailable(candidate)
		if err != nil {
			return "", err
		}
		metadataAvailable, err := trashPathAvailable(candidate + ".meta.json")
		if err != nil {
			return "", err
		}
		if dumpAvailable && metadataAvailable {
			return candidate, nil
		}
	}
	return "", errors.New("could not allocate a unique Trash destination")
}

func trashPathAvailable(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, errors.New("could not inspect the Trash destination")
	}
	return false, nil
}
