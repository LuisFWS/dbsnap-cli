package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRootCommandHasInteractiveDefault(t *testing.T) {
	cmd := NewRootCommand("test")
	cmd.SetArgs(nil)

	require.NoError(t, cmd.Execute())
}
