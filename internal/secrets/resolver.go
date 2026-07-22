package secrets

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

type CommandRunner interface {
	Run(context.Context, string, ...string) (string, error)
}

type Resolver struct {
	Runner CommandRunner
}

func (resolver Resolver) Resolve(value string) (string, error) {
	if !strings.HasPrefix(value, "op://") {
		return value, nil
	}
	runner := resolver.Runner
	if runner == nil {
		runner = execRunner{}
	}
	resolved, err := runner.Run(context.Background(), "op", "read", value)
	if err != nil {
		return "", errors.New("could not resolve the 1Password reference")
	}
	return strings.TrimSpace(resolved), nil
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	output, err := exec.CommandContext(ctx, name, args...).Output()
	return string(output), err
}
