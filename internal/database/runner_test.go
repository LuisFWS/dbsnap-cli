package database

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMergeEnvironmentReplacesExistingSecretValue(t *testing.T) {
	result := mergeEnvironment([]string{"PATH=/bin", "PGPASSWORD=wrong"}, []string{"PGPASSWORD=correct"})

	require.Equal(t, []string{"PATH=/bin", "PGPASSWORD=correct"}, result)
}
