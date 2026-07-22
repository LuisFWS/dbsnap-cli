package secrets

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type fakeRunner struct {
	called bool
	value  string
}

func (f *fakeRunner) Run(_ context.Context, _ string, _ ...string) (string, error) {
	f.called = true
	return f.value, nil
}

func TestResolverReturnsPlainValuesWithoutCallingOP(t *testing.T) {
	runner := &fakeRunner{}
	resolver := Resolver{Runner: runner}

	value, err := resolver.Resolve("postgres://host/database")

	require.NoError(t, err)
	require.Equal(t, "postgres://host/database", value)
	require.False(t, runner.called)
}
